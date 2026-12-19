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
	Root          string
	Group         string
	Subcommand    string
	Administrator bool
	GuildID       string
	UserID        string
	Options       map[string]string
}

type Reply struct {
	Key       string
	Values    map[string]string
	Localized map[string]string
}

type Handler func(ctx context.Context, call Call) (Reply, error)

type Option struct {
	Name         string
	ChannelTypes []discord.ChannelType
	Choices      []string
}

type Command struct {
	Root    string
	Group   string
	Name    string
	Options []Option
	Handler Handler
	Public  bool
}

func (c Command) root() string {
	if c.Root == "" {
		return CommandRoot
	}
	return c.Root
}

func (c Command) path() string {
	if c.Group == "" {
		return c.Name
	}
	return c.Group + "." + c.Name
}

func (c Command) matches(messages app.Messages, call Call) bool {
	root := call.Root
	if root == "" {
		root = CommandRoot
	}
	if root != c.root() {
		return false
	}
	if messages[rootNameKey(c.root(), c.path())] != call.Subcommand {
		return false
	}
	if c.Group == "" {
		return call.Group == ""
	}
	return messages[rootNameKey(c.root(), c.Group)] == call.Group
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
		case command.Group != "" && !subcommandName.MatchString(command.Group):
			return nil, fmt.Errorf("group name %q must be 1 to 32 lower-case letters, digits, - or _", command.Group)
		case seen[command.path()]:
			return nil, fmt.Errorf("command %q is declared twice", command.path())
		case command.Handler == nil:
			return nil, fmt.Errorf("command %q has no handler", command.path())
		}
		if err := checkOptions(command); err != nil {
			return nil, err
		}
		seen[command.path()] = true
	}
	for _, command := range commands {
		if command.Group != "" && seen[command.Group] {
			return nil, fmt.Errorf("group %q has the name of a command", command.Group)
		}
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

func checkOptions(command Command) error {
	seen := make(map[string]bool, len(command.Options))
	for _, option := range command.Options {
		isChannel, isString := len(option.ChannelTypes) > 0, len(option.Choices) > 0
		switch {
		case !subcommandName.MatchString(option.Name):
			return fmt.Errorf("option %q of command %q must be 1 to 32 lower-case letters, digits, - or _", option.Name, command.Name)
		case seen[option.Name]:
			return fmt.Errorf("option %q of command %q is declared twice", option.Name, command.Name)
		case isChannel == isString:
			return fmt.Errorf("option %q of command %q needs channel types or choices, and not both", option.Name, command.Name)
		}
		seen[option.Name] = true
	}
	return nil
}

func optionNameKey(root, command, option string) string {
	return rootNameKey(root, command) + "." + option
}

func optionDescriptionKey(root, command, option string) string {
	return rootDescriptionKey(root, command) + "." + option
}

func choiceKey(root, command, option, choice string) string {
	return "command.choice." + root + "." + command + "." + option + "." + choice
}

func checkBundle(messages app.Messages, commands []Command) error {
	required := []string{MessageRefused, MessageUnknown, MessageFailed}
	roots := map[string]bool{}
	for _, command := range commands {
		root := command.root()
		if !roots[root] {
			required = append(required, rootMessageNameKey(root), rootMessageDescriptionKey(root))
			roots[root] = true
		}
		path := command.path()
		if command.Group != "" {
			required = append(required, rootNameKey(root, command.Group), rootDescriptionKey(root, command.Group))
		}
		required = append(required, rootNameKey(root, path), rootDescriptionKey(root, path))
		for _, option := range command.Options {
			required = append(required, optionNameKey(root, path, option.Name), optionDescriptionKey(root, path, option.Name))
			for _, choice := range option.Choices {
				required = append(required, choiceKey(root, path, option.Name, choice))
			}
		}
	}
	for _, key := range required {
		if messages[key] == "" {
			return fmt.Errorf("%w: %s", app.ErrMissingMessage, key)
		}
	}
	return nil
}

func rootMessageNameKey(root string) string        { return "command.name." + root }
func rootMessageDescriptionKey(root string) string { return "command.description." + root }

func rootNameKey(root, name string) string { return rootMessageNameKey(root) + "." + name }
func rootDescriptionKey(root, name string) string {
	return rootMessageDescriptionKey(root) + "." + name
}

func (c *Commands) messages() app.Messages {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.bundles[c.locale]
}

func (c *Commands) build(messages app.Messages) []discord.ApplicationCommandCreate {
	type rootBuild struct {
		root    string
		options []discord.ApplicationCommandOption
		admin   bool
	}
	roots := []string{}
	byRoot := map[string]*rootBuild{}
	for _, command := range c.commands {
		root := command.root()
		b, ok := byRoot[root]
		if !ok {
			b = &rootBuild{root: root, admin: !command.Public}
			byRoot[root] = b
			roots = append(roots, root)
		}
		if !command.Public {
			b.admin = true
		}
	}
	groupAt := map[string]int{}
	for _, command := range c.commands {
		b := byRoot[command.root()]
		path := command.path()
		sub := discord.ApplicationCommandOptionSubCommand{
			Name:        messages[rootNameKey(command.root(), path)],
			Description: messages[rootDescriptionKey(command.root(), path)],
			Options:     buildOptions(command, messages),
		}
		if command.Group == "" {
			b.options = append(b.options, sub)
			continue
		}
		key := command.root() + "\x00" + command.Group
		index, found := groupAt[key]
		if !found {
			index = len(b.options)
			groupAt[key] = index
			b.options = append(b.options, discord.ApplicationCommandOptionSubCommandGroup{
				Name:        messages[rootNameKey(command.root(), command.Group)],
				Description: messages[rootDescriptionKey(command.root(), command.Group)],
			})
		}
		group := b.options[index].(discord.ApplicationCommandOptionSubCommandGroup)
		group.Options = append(group.Options, sub)
		b.options[index] = group
	}
	creates := make([]discord.ApplicationCommandCreate, 0, len(roots))
	for _, root := range roots {
		b := byRoot[root]
		create := discord.SlashCommandCreate{
			Name:        messages[rootMessageNameKey(root)],
			Description: messages[rootMessageDescriptionKey(root)],
			Options:     b.options,
		}
		if b.admin {
			administrators := discord.PermissionAdministrator
			create.DefaultMemberPermissions = omit.NewPtr(administrators)
		}
		creates = append(creates, create)
	}
	return creates
}

func buildOptions(command Command, messages app.Messages) []discord.ApplicationCommandOption {
	options := make([]discord.ApplicationCommandOption, len(command.Options))
	for i, option := range command.Options {
		name := messages[optionNameKey(command.root(), command.path(), option.Name)]
		description := messages[optionDescriptionKey(command.root(), command.path(), option.Name)]
		if len(option.ChannelTypes) > 0 {
			options[i] = discord.ApplicationCommandOptionChannel{
				Name: name, Description: description, ChannelTypes: slices.Clone(option.ChannelTypes),
			}
			continue
		}
		choices := make([]discord.ApplicationCommandOptionChoiceString, len(option.Choices))
		for j, choice := range option.Choices {
			choices[j] = discord.ApplicationCommandOptionChoiceString{
				Name: messages[choiceKey(command.root(), command.path(), option.Name, choice)], Value: choice,
			}
		}
		options[i] = discord.ApplicationCommandOptionString{Name: name, Description: description, Choices: choices}
	}
	return options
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
	index := slices.IndexFunc(c.commands, func(command Command) bool {
		return command.matches(messages, call)
	})
	if index < 0 {
		return c.respond(ctx, call, messages[MessageUnknown])
	}
	command := c.commands[index]
	if !command.Public && !call.Administrator {
		return c.respond(ctx, call, messages[MessageRefused])
	}
	if err := c.deferResponse(ctx, call); err != nil {
		return err
	}
	name := command.path()
	call.Options = canonicalOptions(command, messages, call.Options)
	reply, err := command.Handler(ctx, call)
	if err != nil {
		return c.failed(ctx, call, messages, fmt.Errorf("command %s: %w", name, err))
	}
	if messages[reply.Key] == "" {
		return c.failed(ctx, call, messages, fmt.Errorf("command %s: %w: %s", name, app.ErrMissingMessage, reply.Key))
	}
	values := maps.Clone(reply.Values)
	if values == nil {
		values = make(map[string]string, len(reply.Localized))
	}
	for name, key := range reply.Localized {
		if messages[key] == "" {
			return c.failed(ctx, call, messages, fmt.Errorf("command %s: %w: %s", name, app.ErrMissingMessage, key))
		}
		values[name] = messages[key]
	}
	return c.replace(ctx, call, fill(messages[reply.Key], values))
}

func canonicalOptions(command Command, messages app.Messages, sent map[string]string) map[string]string {
	options := make(map[string]string, len(command.Options))
	for _, option := range command.Options {
		if value, ok := sent[messages[optionNameKey(command.root(), command.path(), option.Name)]]; ok {
			options[option.Name] = value
		}
	}
	return options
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

func sentOptions(slash discord.SlashCommandInteractionData) map[string]string {
	options := make(map[string]string, len(slash.Options))
	for name, option := range slash.Options {
		switch option.Type {
		case discord.ApplicationCommandOptionTypeString:
			options[name] = option.String()
		case discord.ApplicationCommandOptionTypeChannel:
			options[name] = option.Snowflake().String()
		}
	}
	return options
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
	if !ok || slash.SubCommandName == nil {
		return Call{}, false
	}
	if slash.CommandName() != CommandRoot && slash.CommandName() != NotifyRoot {
		return Call{}, false
	}
	call := Call{
		InteractionID: command.ID(),
		Token:         command.Token(),
		Root:          slash.CommandName(),
		Subcommand:    *slash.SubCommandName,
		Options:       sentOptions(slash),
	}
	if slash.SubCommandGroupName != nil {
		call.Group = *slash.SubCommandGroupName
	}
	if guild := command.GuildID(); guild != nil {
		call.GuildID = guild.String()
	}
	if member := command.Member(); member != nil {
		call.Administrator = member.Permissions.Has(discord.PermissionAdministrator)
	}
	call.UserID = command.User().ID.String()
	return call, true
}
