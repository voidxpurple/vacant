package discord

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"vacant/internal/app"
)

const (
	CommandRoot = "vacant"

	MessageRootDescription = "command.root.description"
	MessageRefused         = "command.refused"
	MessageUnknown         = "command.unknown"
	MessageFailed          = "command.failed"
)

var subcommandName = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)

type Call struct {
	InteractionID snowflake.ID
	Token         string
	Subcommand    string
	MemberRoles   []snowflake.ID
}

type Reply struct {
	Key    string
	Values map[string]string
}

type Handler func(ctx context.Context, call Call) (Reply, error)

type Command struct {
	Name    string
	Handler Handler
}

type CommandRegistrar interface {
	SetGlobalCommands(applicationID snowflake.ID, commands []discord.ApplicationCommandCreate, opts ...rest.RequestOpt) ([]discord.ApplicationCommand, error)
}

type InteractionResponder interface {
	CreateInteractionResponse(interactionID snowflake.ID, token string, response discord.InteractionResponse, opts ...rest.RequestOpt) error
}

type Commands struct {
	applicationID  snowflake.ID
	maintainerRole snowflake.ID
	messages       app.Messages
	registrar      CommandRegistrar
	responder      InteractionResponder
	commands       []Command
}

func NewCommands(
	applicationID snowflake.ID,
	maintainerRole snowflake.ID,
	messages app.Messages,
	registrar CommandRegistrar,
	responder InteractionResponder,
	commands ...Command,
) (*Commands, error) {
	switch {
	case registrar == nil:
		return nil, errors.New("commands need a registrar")
	case responder == nil:
		return nil, errors.New("commands need a responder")
	case len(commands) == 0:
		return nil, errors.New("commands need at least one command")
	}
	required := []string{MessageRootDescription, MessageRefused, MessageUnknown, MessageFailed}
	seen := make(map[string]bool, len(commands))
	for _, command := range commands {
		switch {
		case !subcommandName.MatchString(command.Name):
			return nil, fmt.Errorf("command name %q must be 1 to 32 lower-case letters, digits, - or _", command.Name)
		case seen[command.Name]:
			return nil, fmt.Errorf("command %q is declared twice", command.Name)
		case command.Handler == nil:
			return nil, fmt.Errorf("command %q has no handler", command.Name)
		}
		seen[command.Name] = true
		required = append(required, descriptionKey(command.Name))
	}
	for _, key := range required {
		if messages[key] == "" {
			return nil, fmt.Errorf("%w: %s", app.ErrMissingMessage, key)
		}
	}
	return &Commands{
		applicationID:  applicationID,
		maintainerRole: maintainerRole,
		messages:       messages,
		registrar:      registrar,
		responder:      responder,
		commands:       slices.Clone(commands),
	}, nil
}

func descriptionKey(name string) string { return "command." + name + ".description" }

func (c *Commands) Register(ctx context.Context) error {
	options := make([]discord.ApplicationCommandOption, len(c.commands))
	for i, command := range c.commands {
		options[i] = discord.ApplicationCommandOptionSubCommand{
			Name:        command.Name,
			Description: c.messages[descriptionKey(command.Name)],
		}
	}
	root := discord.SlashCommandCreate{
		Name:        CommandRoot,
		Description: c.messages[MessageRootDescription],
		Options:     options,
	}
	created, err := c.registrar.SetGlobalCommands(c.applicationID, []discord.ApplicationCommandCreate{root}, rest.WithCtx(ctx))
	if err != nil {
		return fmt.Errorf("register the %s command: %w", CommandRoot, err)
	}
	if len(created) != 1 {
		return fmt.Errorf("register the %s command: discord kept %d commands, want 1", CommandRoot, len(created))
	}
	return nil
}

func (c *Commands) Handle(ctx context.Context, call Call) error {
	if !slices.Contains(call.MemberRoles, c.maintainerRole) {
		return c.reply(ctx, call, MessageRefused)
	}
	index := slices.IndexFunc(c.commands, func(command Command) bool { return command.Name == call.Subcommand })
	if index < 0 {
		return c.reply(ctx, call, MessageUnknown)
	}
	reply, err := c.commands[index].Handler(ctx, call)
	if err != nil {
		return c.failed(ctx, call, fmt.Errorf("command %s: %w", call.Subcommand, err))
	}
	if c.messages[reply.Key] == "" {
		return c.failed(ctx, call, fmt.Errorf("command %s: %w: %s", call.Subcommand, app.ErrMissingMessage, reply.Key))
	}
	return c.respond(ctx, call, fill(c.messages[reply.Key], reply.Values))
}

func fill(text string, values map[string]string) string {
	pairs := make([]string, 0, 2*len(values))
	for _, name := range slices.Sorted(maps.Keys(values)) {
		pairs = append(pairs, "{"+name+"}", values[name])
	}
	return strings.NewReplacer(pairs...).Replace(text)
}

func (c *Commands) failed(ctx context.Context, call Call, cause error) error {
	if err := c.reply(ctx, call, MessageFailed); err != nil {
		return errors.Join(cause, err)
	}
	return cause
}

func (c *Commands) reply(ctx context.Context, call Call, key string) error {
	return c.respond(ctx, call, c.messages[key])
}

func (c *Commands) respond(ctx context.Context, call Call, text string) error {
	response := discord.InteractionResponse{
		Type: discord.InteractionResponseTypeCreateMessage,
		Data: discord.MessageCreate{Content: text, Flags: discord.MessageFlagEphemeral},
	}
	if err := c.responder.CreateInteractionResponse(call.InteractionID, call.Token, response, rest.WithCtx(ctx)); err != nil {
		return fmt.Errorf("reply to interaction %s: %w", call.InteractionID, err)
	}
	return nil
}

func CallFromEvent(data gateway.EventData) (Call, bool) {
	var interaction discord.Interaction
	switch event := data.(type) {
	case gateway.EventInteractionCreate:
		interaction = event.Interaction
	case *gateway.EventInteractionCreate:
		interaction = event.Interaction
	default:
		return Call{}, false
	}
	command, ok := interaction.(discord.ApplicationCommandInteraction)
	if !ok {
		return Call{}, false
	}
	slash, ok := command.Data.(discord.SlashCommandInteractionData)
	if !ok || slash.CommandName() != CommandRoot || slash.SubCommandName == nil {
		return Call{}, false
	}
	call := Call{
		InteractionID: command.ID(),
		Token:         command.Token(),
		Subcommand:    *slash.SubCommandName,
	}
	if member := command.Member(); member != nil {
		call.MemberRoles = slices.Clone(member.RoleIDs)
	}
	return call, true
}
