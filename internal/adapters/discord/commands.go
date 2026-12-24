package discord

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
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

	maxAutocompleteChoices = 25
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
	Locale        string
	Options       map[string]string
}

type Reply struct {
	Key        string
	Values     map[string]string
	Localized  map[string]string
	Text       string
	Components []discord.LayoutComponent
	Extra      []Reply
	Followups  []Reply
	Layout     bool
}

type Handler func(ctx context.Context, call Call) (Reply, error)

type ComponentCall struct {
	InteractionID snowflake.ID
	Token         string
	CustomID      string
	GuildID       string
	UserID        string
	Locale        string
	Values        []string
}

type ComponentHandler func(ctx context.Context, call ComponentCall) (Reply, error)

type AutocompleteFunc func(query string) []string

type Option struct {
	Name         string
	Kind         discord.ApplicationCommandOptionType
	ChannelTypes []discord.ChannelType
	Choices      []string
	Autocomplete AutocompleteFunc
	MinValue     *int
}

type AutocompleteCall struct {
	InteractionID snowflake.ID
	Token         string
	Root          string
	Group         string
	Subcommand    string
	Option        string
	Query         string
}

type Command struct {
	Root             string
	Group            string
	Name             string
	Options          []Option
	Handler          Handler
	ComponentPrefix  string
	ComponentHandler ComponentHandler
	Public           bool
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
	if messages[rootMessageNameKey(c.root())] != root {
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
	prefixes := make(map[string]bool, len(commands))
	for _, command := range commands {
		key := command.root() + "\x00" + command.path()
		switch {
		case !subcommandName.MatchString(command.Name):
			return nil, fmt.Errorf("command name %q must be 1 to 32 lower-case letters, digits, - or _", command.Name)
		case command.Group != "" && !subcommandName.MatchString(command.Group):
			return nil, fmt.Errorf("group name %q must be 1 to 32 lower-case letters, digits, - or _", command.Group)
		case seen[key]:
			return nil, fmt.Errorf("command %q is declared twice", command.path())
		case command.Handler == nil:
			return nil, fmt.Errorf("command %q has no handler", command.path())
		case (command.ComponentPrefix == "") != (command.ComponentHandler == nil):
			return nil, fmt.Errorf("command %q must set both component prefix and handler", command.path())
		case command.ComponentPrefix != "" && prefixes[command.ComponentPrefix]:
			return nil, fmt.Errorf("component prefix %q is declared twice", command.ComponentPrefix)
		}
		if command.ComponentPrefix != "" {
			prefixes[command.ComponentPrefix] = true
		}
		if err := checkOptions(command); err != nil {
			return nil, err
		}
		seen[key] = true
	}
	for _, command := range commands {
		if command.Group != "" && seen[command.root()+"\x00"+command.Group] {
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
		if err := validateOption(command.Name, option); err != nil {
			return err
		}
		if seen[option.Name] {
			return fmt.Errorf("option %q of command %q is declared twice", option.Name, command.Name)
		}
		seen[option.Name] = true
	}
	return nil
}

func validateOption(command string, option Option) error {
	if !subcommandName.MatchString(option.Name) {
		return fmt.Errorf("option %q of command %q must be 1 to 32 lower-case letters, digits, - or _", option.Name, command)
	}
	hasChannel := len(option.ChannelTypes) > 0
	hasChoices := len(option.Choices) > 0
	hasAutocomplete := option.Autocomplete != nil
	switch option.Kind {
	case 0:
		modes := 0
		for _, active := range []bool{hasChannel, hasChoices, hasAutocomplete} {
			if active {
				modes++
			}
		}
		if modes != 1 || option.MinValue != nil {
			return fmt.Errorf("option %q of command %q needs one option kind", option.Name, command)
		}
		return nil
	case discord.ApplicationCommandOptionTypeChannel:
		if !hasChannel || hasChoices || hasAutocomplete || option.MinValue != nil {
			return fmt.Errorf("option %q of command %q is not a valid channel option", option.Name, command)
		}
		return nil
	case discord.ApplicationCommandOptionTypeString:
		if hasChannel || option.MinValue != nil || (hasChoices && hasAutocomplete) {
			return fmt.Errorf("option %q of command %q is not a valid string option", option.Name, command)
		}
		return nil
	case discord.ApplicationCommandOptionTypeInt:
		if hasChannel || hasChoices || hasAutocomplete {
			return fmt.Errorf("option %q of command %q is not a valid int option", option.Name, command)
		}
		return nil
	case discord.ApplicationCommandOptionTypeBool:
		if hasChannel || hasChoices || hasAutocomplete || option.MinValue != nil {
			return fmt.Errorf("option %q of command %q is not a valid bool option", option.Name, command)
		}
		return nil
	default:
		return fmt.Errorf("option %q of command %q has unsupported kind %d", option.Name, command, option.Kind)
	}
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

func (c *Commands) state() (string, app.Messages) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.locale, c.bundles[c.locale]
}

func (c *Commands) Roots() []string {
	roots := make([]string, 0, len(c.commands))
	for _, command := range c.commands {
		root := command.root()
		if !slices.Contains(roots, root) {
			roots = append(roots, root)
		}
	}
	return roots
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
		switch {
		case len(option.ChannelTypes) > 0:
			options[i] = discord.ApplicationCommandOptionChannel{
				Name: name, Description: description, ChannelTypes: slices.Clone(option.ChannelTypes),
			}
		case option.Kind == discord.ApplicationCommandOptionTypeInt:
			options[i] = discord.ApplicationCommandOptionInt{
				Name: name, Description: description, MinValue: option.MinValue,
			}
		case option.Kind == discord.ApplicationCommandOptionTypeBool:
			options[i] = discord.ApplicationCommandOptionBool{
				Name: name, Description: description,
			}
		case option.Autocomplete != nil:
			options[i] = discord.ApplicationCommandOptionString{
				Name: name, Description: description, Autocomplete: true,
			}
		case len(option.Choices) > 0:
			choices := make([]discord.ApplicationCommandOptionChoiceString, len(option.Choices))
			for j, choice := range option.Choices {
				choices[j] = discord.ApplicationCommandOptionChoiceString{
					Name: messages[choiceKey(command.root(), command.path(), option.Name, choice)], Value: choice,
				}
			}
			options[i] = discord.ApplicationCommandOptionString{Name: name, Description: description, Choices: choices}
		default:
			options[i] = discord.ApplicationCommandOptionString{Name: name, Description: description}
		}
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
	locale, messages := c.state()
	index := slices.IndexFunc(c.commands, func(command Command) bool {
		return command.matches(messages, call)
	})
	if index < 0 {
		return c.respond(ctx, call.InteractionID, call.Token, messages[MessageUnknown])
	}
	command := c.commands[index]
	if !command.Public && !call.Administrator {
		return c.respond(ctx, call.InteractionID, call.Token, messages[MessageRefused])
	}
	if err := c.deferResponse(ctx, call.InteractionID, call.Token); err != nil {
		return err
	}
	name := command.path()
	call.Locale = locale
	call.Options = canonicalOptions(command, messages, call.Options)
	reply, err := command.Handler(ctx, call)
	if err != nil {
		return c.failed(ctx, call.InteractionID, call.Token, messages, fmt.Errorf("command %s: %w", name, err))
	}
	text, err := renderReplyText(messages, reply)
	if err != nil {
		return c.failed(ctx, call.InteractionID, call.Token, messages, fmt.Errorf("command %s: %w", name, err))
	}
	followups, err := renderFollowups(messages, reply.Followups)
	if err != nil {
		return c.failed(ctx, call.InteractionID, call.Token, messages, fmt.Errorf("command %s: %w", name, err))
	}
	if reply.Layout {
		return c.replaceWithLayout(ctx, call.InteractionID, call.Token, text)
	}
	if err := c.replace(ctx, call.InteractionID, call.Token, text, reply.Components); err != nil {
		return err
	}
	return c.sendFollowups(ctx, call.InteractionID, call.Token, followups)
}

func (c *Commands) HandleComponent(ctx context.Context, call ComponentCall) error {
	locale, messages := c.state()
	index := slices.IndexFunc(c.commands, func(command Command) bool {
		return command.ComponentPrefix != "" && strings.HasPrefix(call.CustomID, command.ComponentPrefix)
	})
	if index < 0 {
		return c.respond(ctx, call.InteractionID, call.Token, messages[MessageUnknown])
	}
	if err := c.deferComponentUpdate(ctx, call.InteractionID, call.Token); err != nil {
		return err
	}
	call.Locale = locale
	reply, err := c.commands[index].ComponentHandler(ctx, call)
	if err != nil {
		return c.failed(ctx, call.InteractionID, call.Token, messages, fmt.Errorf("component %s: %w", call.CustomID, err))
	}
	text, err := renderReplyText(messages, reply)
	if err != nil {
		return c.failed(ctx, call.InteractionID, call.Token, messages, fmt.Errorf("component %s: %w", call.CustomID, err))
	}
	return c.replace(ctx, call.InteractionID, call.Token, text, reply.Components)
}

type renderedFollowup struct {
	text       string
	components []discord.LayoutComponent
}

func renderFollowups(messages app.Messages, replies []Reply) ([]renderedFollowup, error) {
	if len(replies) == 0 {
		return nil, nil
	}
	out := make([]renderedFollowup, len(replies))
	for i, reply := range replies {
		text, err := renderReplyText(messages, reply)
		if err != nil {
			return nil, err
		}
		out[i] = renderedFollowup{text: text, components: reply.Components}
	}
	return out, nil
}

func (c *Commands) sendFollowups(
	ctx context.Context,
	id snowflake.ID,
	token string,
	followups []renderedFollowup,
) error {
	for _, followup := range followups {
		msg := discord.MessageCreate{
			Content:    followup.text,
			Components: followup.components,
			Flags:      discord.MessageFlagEphemeral,
		}
		created, err := c.responder.CreateFollowupMessage(c.applicationID, token, msg, rest.WithCtx(ctx))
		if err != nil {
			return fmt.Errorf("send followup to interaction %s: %w", id, err)
		}
		if created == nil {
			return fmt.Errorf("send followup to interaction %s: discord returned no message", id)
		}
	}
	return nil
}

func renderReplyText(messages app.Messages, reply Reply) (string, error) {
	mainText, err := renderSingleReply(messages, reply)
	if err != nil {
		return "", err
	}
	if len(reply.Extra) == 0 {
		return mainText, nil
	}
	parts := make([]string, 0, 1+len(reply.Extra))
	parts = append(parts, mainText)
	for _, extra := range reply.Extra {
		text, err := renderSingleReply(messages, extra)
		if err != nil {
			return "", err
		}
		parts = append(parts, text)
	}
	return strings.Join(parts, "\n"), nil
}

func renderSingleReply(messages app.Messages, reply Reply) (string, error) {
	if reply.Key == "" && reply.Text != "" {
		return reply.Text, nil
	}
	if messages[reply.Key] == "" {
		return "", fmt.Errorf("%w: %s", app.ErrMissingMessage, reply.Key)
	}
	values := maps.Clone(reply.Values)
	if values == nil {
		values = make(map[string]string, len(reply.Localized))
	}
	for placeholder, key := range reply.Localized {
		if messages[key] == "" {
			return "", fmt.Errorf("%w: %s", app.ErrMissingMessage, key)
		}
		values[placeholder] = messages[key]
	}
	return fill(messages[reply.Key], values), nil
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

func (c *Commands) deferResponse(ctx context.Context, id snowflake.ID, token string) error {
	response := discord.InteractionResponse{
		Type: discord.InteractionResponseTypeDeferredCreateMessage,
		Data: discord.MessageCreate{Flags: discord.MessageFlagEphemeral},
	}
	if err := c.responder.CreateInteractionResponse(id, token, response, rest.WithCtx(ctx)); err != nil {
		return fmt.Errorf("defer interaction %s: %w", id, err)
	}
	return nil
}

func (c *Commands) deferComponentUpdate(ctx context.Context, id snowflake.ID, token string) error {
	response := discord.InteractionResponse{
		Type: discord.InteractionResponseTypeDeferredUpdateMessage,
	}
	if err := c.responder.CreateInteractionResponse(id, token, response, rest.WithCtx(ctx)); err != nil {
		return fmt.Errorf("defer component interaction %s: %w", id, err)
	}
	return nil
}

func (c *Commands) replace(
	ctx context.Context,
	id snowflake.ID,
	token, text string,
	components []discord.LayoutComponent,
) error {
	update := discord.MessageUpdate{Content: &text}
	if components != nil {
		update.Components = &components
	}
	return c.update(ctx, id, token, update)
}

func (c *Commands) replaceWithLayout(ctx context.Context, id snowflake.ID, token, text string) error {
	flags := discord.MessageFlagIsComponentsV2
	components := []discord.LayoutComponent{discord.NewTextDisplay(text)}
	return c.update(ctx, id, token, discord.MessageUpdate{Components: &components, Flags: &flags})
}

func (c *Commands) update(ctx context.Context, id snowflake.ID, token string, update discord.MessageUpdate) error {
	message, err := c.responder.UpdateInteractionResponse(c.applicationID, token, update, rest.WithCtx(ctx))
	if err != nil {
		return fmt.Errorf("replace the response to interaction %s: %w", id, err)
	}
	if message == nil {
		return fmt.Errorf("replace the response to interaction %s: discord returned no message", id)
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

func (c *Commands) failed(ctx context.Context, id snowflake.ID, token string, messages app.Messages, cause error) error {
	if err := c.replace(ctx, id, token, messages[MessageFailed], nil); err != nil {
		return errors.Join(cause, err)
	}
	return cause
}

func (c *Commands) respond(ctx context.Context, id snowflake.ID, token, text string) error {
	response := discord.InteractionResponse{
		Type: discord.InteractionResponseTypeCreateMessage,
		Data: discord.MessageCreate{Content: text, Flags: discord.MessageFlagEphemeral},
	}
	if err := c.responder.CreateInteractionResponse(id, token, response, rest.WithCtx(ctx)); err != nil {
		return fmt.Errorf("reply to interaction %s: %w", id, err)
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
		case discord.ApplicationCommandOptionTypeInt:
			var value int64
			if err := json.Unmarshal(option.Value, &value); err == nil {
				options[name] = strconv.FormatInt(value, 10)
			}
		case discord.ApplicationCommandOptionTypeBool:
			options[name] = strconv.FormatBool(option.Bool())
		}
	}
	return options
}

func isKnownRoot(name string) bool {
	switch name {
	case CommandRoot, NotifyRoot, NotifyRootPortuguese, SearchRoot, SearchRootPortuguese:
		return true
	}
	return false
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
	if !isKnownRoot(slash.CommandName()) {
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

func ComponentFromEvent(data gateway.EventData) (ComponentCall, bool) {
	var interaction discord.Interaction
	switch event := data.(type) {
	case gateway.EventInteractionCreate:
		interaction = event.Interaction
	case *gateway.EventInteractionCreate:
		interaction = event.Interaction
	default:
		return ComponentCall{}, false
	}
	comp, ok := interaction.(discord.ComponentInteraction)
	if !ok {
		return ComponentCall{}, false
	}
	selectData, ok := comp.Data.(discord.StringSelectMenuInteractionData)
	if !ok {
		return ComponentCall{}, false
	}
	call := ComponentCall{
		InteractionID: comp.ID(),
		Token:         comp.Token(),
		CustomID:      selectData.CustomID(),
		Values:        slices.Clone(selectData.Values),
		UserID:        comp.User().ID.String(),
	}
	if guild := comp.GuildID(); guild != nil {
		call.GuildID = guild.String()
	}
	return call, true
}

func (c *Commands) HandleAutocomplete(ctx context.Context, call AutocompleteCall) error {
	messages := c.messages()
	choices := c.autocompleteChoices(messages, call)
	result := make([]discord.AutocompleteChoice, 0, min(len(choices), maxAutocompleteChoices))
	for _, choice := range choices {
		if len(result) >= maxAutocompleteChoices {
			break
		}
		result = append(result, discord.AutocompleteChoiceString{Name: choice, Value: choice})
	}
	response := discord.InteractionResponse{
		Type: discord.InteractionResponseTypeAutocompleteResult,
		Data: discord.AutocompleteResult{Choices: result},
	}
	if err := c.responder.CreateInteractionResponse(call.InteractionID, call.Token, response, rest.WithCtx(ctx)); err != nil {
		return fmt.Errorf("respond to autocomplete %s: %w", call.InteractionID, err)
	}
	return nil
}

func (c *Commands) autocompleteChoices(messages app.Messages, call AutocompleteCall) []string {
	match := Call{Root: call.Root, Group: call.Group, Subcommand: call.Subcommand}
	index := slices.IndexFunc(c.commands, func(command Command) bool {
		return command.matches(messages, match)
	})
	if index < 0 {
		return nil
	}
	command := c.commands[index]
	for _, option := range command.Options {
		if option.Autocomplete == nil {
			continue
		}
		if messages[optionNameKey(command.root(), command.path(), option.Name)] == call.Option {
			return option.Autocomplete(call.Query)
		}
	}
	return nil
}

func AutocompleteFromEvent(data gateway.EventData) (AutocompleteCall, bool) {
	var interaction discord.Interaction
	switch event := data.(type) {
	case gateway.EventInteractionCreate:
		interaction = event.Interaction
	case *gateway.EventInteractionCreate:
		interaction = event.Interaction
	default:
		return AutocompleteCall{}, false
	}
	auto, ok := interaction.(discord.AutocompleteInteraction)
	if !ok {
		return AutocompleteCall{}, false
	}
	payload := auto.Data
	if payload.SubCommandName == nil || !isKnownRoot(payload.CommandName) {
		return AutocompleteCall{}, false
	}
	focused := payload.Focused()
	if focused.Name == "" || focused.Type != discord.ApplicationCommandOptionTypeString {
		return AutocompleteCall{}, false
	}
	var query string
	if len(focused.Value) > 0 {
		if err := json.Unmarshal(focused.Value, &query); err != nil {
			return AutocompleteCall{}, false
		}
	}
	call := AutocompleteCall{
		InteractionID: auto.ID(),
		Token:         auto.Token(),
		Root:          payload.CommandName,
		Subcommand:    *payload.SubCommandName,
		Option:        focused.Name,
		Query:         query,
	}
	if payload.SubCommandGroupName != nil {
		call.Group = *payload.SubCommandGroupName
	}
	return call, true
}
