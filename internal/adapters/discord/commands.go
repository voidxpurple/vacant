package discord

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/omit"
	"github.com/disgoorg/snowflake/v2"

	"vacant/internal/app"
)

const (
	CommandRoot = "vacant"

	MessageRootName        = "command.name.vacant"
	MessageRootDescription = "command.description.vacant"
	MessageRefused         = "command.refused"
	MessageUnknown         = "command.unknown"
	MessageFailed          = "command.failed"
)

var subcommandName = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)

type Call struct {
	InteractionID snowflake.ID
	Token         string
	Subcommand    string
	Administrator bool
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

type Registrar interface {
	SetGlobalCommands(applicationID snowflake.ID, commands []discord.ApplicationCommandCreate, opts ...rest.RequestOpt) ([]discord.ApplicationCommand, error)
	SetGuildCommands(applicationID, guildID snowflake.ID, commands []discord.ApplicationCommandCreate, opts ...rest.RequestOpt) ([]discord.ApplicationCommand, error)
	DeleteGlobalCommand(applicationID, commandID snowflake.ID, opts ...rest.RequestOpt) error
	DeleteGuildCommand(applicationID, guildID, commandID snowflake.ID, opts ...rest.RequestOpt) error
}

type Commands struct {
	applicationID snowflake.ID
	bundles       map[string]app.Messages
	registrar     Registrar
	responder     rest.Interactions
	commands      []Command

	mu     sync.RWMutex
	locale string
}

func NewCommands(
	applicationID snowflake.ID,
	locale string,
	bundles map[string]app.Messages,
	registrar Registrar,
	responder rest.Interactions,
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
	if _, ok := bundles[locale]; !ok {
		return nil, fmt.Errorf("commands need a bundle for the locale %q", locale)
	}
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
	}
	for name, messages := range bundles {
		if err := checkBundle(messages, commands); err != nil {
			return nil, fmt.Errorf("bundle %s: %w", name, err)
		}
	}
	return &Commands{
		applicationID: applicationID,
		bundles:       bundles,
		registrar:     registrar,
		responder:     responder,
		commands:      slices.Clone(commands),
		locale:        locale,
	}, nil
}

func checkBundle(messages app.Messages, commands []Command) error {
	required := []string{
		MessageRootName, MessageRootDescription, MessageRefused, MessageUnknown, MessageFailed,
	}
	for _, command := range commands {
		required = append(required, nameKey(command.Name), descriptionKey(command.Name))
	}
	for _, key := range required {
		if messages[key] == "" {
			return fmt.Errorf("%w: %s", app.ErrMissingMessage, key)
		}
	}
	return nil
}

func nameKey(name string) string { return MessageRootName + "." + name }

func descriptionKey(name string) string { return MessageRootDescription + "." + name }

func (c *Commands) messages() app.Messages {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.bundles[c.locale]
}

func (c *Commands) build(messages app.Messages) []discord.ApplicationCommandCreate {
	options := make([]discord.ApplicationCommandOption, len(c.commands))
	for i, command := range c.commands {
		options[i] = discord.ApplicationCommandOptionSubCommand{
			Name:        messages[nameKey(command.Name)],
			Description: messages[descriptionKey(command.Name)],
		}
	}
	administrators := discord.PermissionAdministrator
	return []discord.ApplicationCommandCreate{discord.SlashCommandCreate{
		Name:                     messages[MessageRootName],
		Description:              messages[MessageRootDescription],
		Options:                  options,
		DefaultMemberPermissions: omit.NewPtr(administrators),
	}}
}

func (c *Commands) Register(ctx context.Context, locale, guildID string) error {
	messages, ok := c.bundles[locale]
	if !ok {
		return fmt.Errorf("register the commands: no bundle for the locale %q", locale)
	}
	sent := c.build(messages)
	if guildID == "" {
		if err := c.registerGlobal(ctx, sent); err != nil {
			return err
		}
	} else {
		guild, err := snowflake.Parse(guildID)
		if err != nil {
			return fmt.Errorf("register the commands: guild id %q: %w", guildID, err)
		}
		if err := c.registerGuild(ctx, guild, sent); err != nil {
			return err
		}
	}
	c.mu.Lock()
	c.locale = locale
	c.mu.Unlock()
	return nil
}

func (c *Commands) registerGlobal(ctx context.Context, sent []discord.ApplicationCommandCreate) error {
	returned, err := c.registrar.SetGlobalCommands(c.applicationID, sent, rest.WithCtx(ctx))
	if err != nil {
		return fmt.Errorf("register the global commands: %w", err)
	}
	for _, command := range unsent(returned, sent) {
		if err := c.registrar.DeleteGlobalCommand(c.applicationID, command.ID(), rest.WithCtx(ctx)); err != nil {
			return fmt.Errorf("delete the global command %s: %w", command.Name(), err)
		}
	}
	return nil
}

func (c *Commands) registerGuild(ctx context.Context, guild snowflake.ID, sent []discord.ApplicationCommandCreate) error {
	returned, err := c.registrar.SetGuildCommands(c.applicationID, guild, sent, rest.WithCtx(ctx))
	if err != nil {
		return fmt.Errorf("register the commands of guild %s: %w", guild, err)
	}
	for _, command := range unsent(returned, sent) {
		if err := c.registrar.DeleteGuildCommand(c.applicationID, guild, command.ID(), rest.WithCtx(ctx)); err != nil {
			return fmt.Errorf("delete the command %s of guild %s: %w", command.Name(), guild, err)
		}
	}
	return c.registerGlobal(ctx, nil)
}

func unsent(returned []discord.ApplicationCommand, sent []discord.ApplicationCommandCreate) []discord.ApplicationCommand {
	wanted := make([]string, len(sent))
	for i, command := range sent {
		wanted[i] = command.CommandName()
	}
	return slices.DeleteFunc(slices.Clone(returned), func(command discord.ApplicationCommand) bool {
		return slices.Contains(wanted, command.Name())
	})
}

func (c *Commands) Handle(ctx context.Context, call Call) error {
	messages := c.messages()
	if !call.Administrator {
		return c.respond(ctx, call, messages[MessageRefused])
	}
	index := slices.IndexFunc(c.commands, func(command Command) bool {
		return messages[nameKey(command.Name)] == call.Subcommand
	})
	if index < 0 {
		return c.respond(ctx, call, messages[MessageUnknown])
	}
	if err := c.deferResponse(ctx, call); err != nil {
		return err
	}
	name := c.commands[index].Name
	reply, err := c.commands[index].Handler(ctx, call)
	if err != nil {
		return c.failed(ctx, call, messages, fmt.Errorf("command %s: %w", name, err))
	}
	if messages[reply.Key] == "" {
		return c.failed(ctx, call, messages, fmt.Errorf("command %s: %w: %s", name, app.ErrMissingMessage, reply.Key))
	}
	return c.replace(ctx, call, fill(messages[reply.Key], reply.Values))
}

func (c *Commands) deferResponse(ctx context.Context, call Call) error {
	response := discord.InteractionResponse{
		Type: discord.InteractionResponseTypeDeferredCreateMessage,
		Data: discord.MessageCreate{Flags: discord.MessageFlagEphemeral},
	}
	if err := c.responder.CreateInteractionResponse(call.InteractionID, call.Token, response, rest.WithCtx(ctx)); err != nil {
		return fmt.Errorf("defer interaction %s: %w", call.InteractionID, err)
	}
	return nil
}

func (c *Commands) replace(ctx context.Context, call Call, text string) error {
	message, err := c.responder.UpdateInteractionResponse(c.applicationID, call.Token, discord.MessageUpdate{Content: &text}, rest.WithCtx(ctx))
	if err != nil {
		return fmt.Errorf("replace the response to interaction %s: %w", call.InteractionID, err)
	}
	if message == nil {
		return fmt.Errorf("replace the response to interaction %s: discord returned no message", call.InteractionID)
	}
	return nil
}

func fill(text string, values map[string]string) string {
	pairs := make([]string, 0, 2*len(values))
	for _, name := range slices.Sorted(maps.Keys(values)) {
		pairs = append(pairs, "{"+name+"}", values[name])
	}
	return strings.NewReplacer(pairs...).Replace(text)
}

func (c *Commands) failed(ctx context.Context, call Call, messages app.Messages, cause error) error {
	if err := c.replace(ctx, call, messages[MessageFailed]); err != nil {
		return errors.Join(cause, err)
	}
	return cause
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
		call.Administrator = member.Permissions.Has(discord.PermissionAdministrator)
	}
	return call, true
}
