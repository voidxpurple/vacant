package discord_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/gateway"

	adapter "vacant/internal/adapters/discord"
	"vacant/internal/app"
	"vacant/internal/testkit"
)

type optionsHarness struct {
	commands  *adapter.Commands
	registrar *fakeRegistrar
	recorder  *discordRecorder
	seen      []adapter.Call
}

func newOptionsHarness(t *testing.T, locale string) *optionsHarness {
	t.Helper()
	h := &optionsHarness{registrar: &fakeRegistrar{t: t}, recorder: &discordRecorder{t: t}}
	srv := testkit.NewServer(t, h.recorder)
	setup := adapter.Command{
		Name:    adapter.SetupName,
		Options: newSetupCommandHarness(t, testkit.NewFakeForumInspector()).command.Options,
		Handler: func(_ context.Context, call adapter.Call) (adapter.Reply, error) {
			h.seen = append(h.seen, call)
			return adapter.Reply{Key: adapter.MessageSetupDone}, nil
		},
	}
	preview := adapter.Command{Name: adapter.PreviewName, Handler: func(context.Context, adapter.Call) (adapter.Reply, error) {
		return adapter.Reply{Key: adapter.MessagePreviewDone}, nil
	}}
	built, err := adapter.NewCommands(applicationID, locale, bundles(t), h.registrar, clientFor(srv.URL), setup, preview)
	if err != nil {
		t.Fatalf("NewCommands: %v", err)
	}
	h.commands = built
	return h
}

func setupOptions(t *testing.T, h *optionsHarness) []discord.ApplicationCommandOption {
	t.Helper()
	slash, ok := h.registrar.global[0].(discord.SlashCommand)
	if !ok {
		t.Fatalf("command %v is not a slash command", h.registrar.global[0])
	}
	setup, ok := slash.Options[0].(discord.ApplicationCommandOptionSubCommand)
	if !ok {
		t.Fatalf("option %v is not a subcommand", slash.Options[0])
	}
	return setup.Options
}

func TestSetupRegistersTheForumAndLocaleOptionsAsOptional(t *testing.T) {
	h := newOptionsHarness(t, app.LocaleEnglish)
	if err := h.commands.Register(t.Context(), app.LocaleEnglish, ""); err != nil {
		t.Fatalf("Register: %v", err)
	}

	options := setupOptions(t, h)

	if len(options) != 2 {
		t.Fatalf("options = %v, want forum and locale", options)
	}
	forum, ok := options[0].(discord.ApplicationCommandOptionChannel)
	if !ok || forum.Name != "forum" || forum.Required || forum.Description == "" ||
		!slices.Equal(forum.ChannelTypes, []discord.ChannelType{discord.ChannelTypeGuildForum}) {
		t.Fatalf("forum option = %+v, want an optional channel option of the forum type only", options[0])
	}
	locale, ok := options[1].(discord.ApplicationCommandOptionString)
	if !ok || locale.Name != "locale" || locale.Required || locale.Description == "" || len(locale.Choices) != 2 {
		t.Fatalf("locale option = %+v, want an optional string option with two choices", options[1])
	}
	values := []string{locale.Choices[0].Value, locale.Choices[1].Value}
	if !slices.Equal(values, []string{app.LocalePortuguese, app.LocaleEnglish}) || locale.Choices[0].Name == "" {
		t.Fatalf("choices = %+v, want the values pt-BR and en with names", locale.Choices)
	}
}

func TestTheOptionsAreNamedInTheRegisteredLocale(t *testing.T) {
	h := newOptionsHarness(t, app.LocaleEnglish)
	if err := h.commands.Register(t.Context(), app.LocalePortuguese, ""); err != nil {
		t.Fatalf("Register: %v", err)
	}

	options := setupOptions(t, h)

	if names := []string{options[0].OptionName(), options[1].OptionName()}; !slices.Equal(names, []string{"forum", "idioma"}) {
		t.Fatalf("option names = %v, want the pt-BR names", names)
	}
}

func TestOnlySetupDeclaresOptions(t *testing.T) {
	h := newOptionsHarness(t, app.LocaleEnglish)
	if err := h.commands.Register(t.Context(), app.LocaleEnglish, ""); err != nil {
		t.Fatalf("Register: %v", err)
	}

	slash, _ := h.registrar.global[0].(discord.SlashCommand)
	preview, ok := slash.Options[1].(discord.ApplicationCommandOptionSubCommand)

	if !ok || len(preview.Options) != 0 {
		t.Fatalf("preview = %+v, want no options", slash.Options[1])
	}
}

func TestAHandlerReceivesTheOptionsUnderTheirCanonicalNames(t *testing.T) {
	h := newOptionsHarness(t, app.LocalePortuguese)
	call := adapter.Call{
		InteractionID: interactionID, Token: interactionTok, Subcommand: "configurar", Administrator: true,
		GuildID: "1", Options: map[string]string{"forum": "1000", "idioma": "en", "stray": "x"},
	}

	if err := h.commands.Handle(t.Context(), call); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if len(h.seen) != 1 {
		t.Fatalf("handler ran %d times, want 1", len(h.seen))
	}
	got := h.seen[0]
	if got.GuildID != "1" || len(got.Options) != 2 || got.Options["forum"] != "1000" || got.Options["locale"] != "en" {
		t.Fatalf("call = %+v, want the guild and the forum and locale options only", got)
	}
}

const (
	sentOptionsJSON = `"options": [
             {"type": 7, "name": "forum", "value": "1000"},
             {"type": 3, "name": "locale", "value": "pt-BR"}]`
	resolvedForumJSON = `"resolved": {"channels": {"1000": {"id": "1000", "name": "jobs", "type": 15, "permissions": "0"}}},
           "options": [{"type": 1, "name": "setup", `
)

func TestACallCarriesTheGuildAndTheOptionsOfTheInteraction(t *testing.T) {
	payload := strings.Replace(interactionPayload, `"options": [{"type": 1, "name": "setup", `, resolvedForumJSON, 1)
	payload = strings.Replace(payload, `"options": []`, sentOptionsJSON, 1)
	var event gateway.EventInteractionCreate
	if err := json.Unmarshal([]byte(payload), &event); err != nil {
		t.Fatalf("decode the event: %v", err)
	}

	call, ok := adapter.CallFromEvent(event)

	if !ok || call.GuildID != "1" || call.Options["forum"] != "1000" || call.Options["locale"] != "pt-BR" || len(call.Options) != 2 {
		t.Fatalf("CallFromEvent = %+v, %v; want guild 1 and both options", call, ok)
	}
}

func TestACallWithoutOptionsHasNoneAndAGuildlessCallHasNoGuild(t *testing.T) {
	payload := strings.Replace(interactionPayload, `"guild_id": "1", `, "", 1)
	var event gateway.EventInteractionCreate
	if err := json.Unmarshal([]byte(payload), &event); err != nil {
		t.Fatalf("decode the event: %v", err)
	}

	call, ok := adapter.CallFromEvent(event)

	if !ok || call.GuildID != "" || len(call.Options) != 0 {
		t.Fatalf("CallFromEvent = %+v, %v; want no guild and no options", call, ok)
	}
}

func TestNewCommandsRefusesAnOptionOfNoKind(t *testing.T) {
	client := clientFor("http://127.0.0.1:1")
	handler := func(context.Context, adapter.Call) (adapter.Reply, error) { return adapter.Reply{}, nil }
	minOne := 1
	auto := func(string) []string { return nil }
	cases := map[string]adapter.Option{
		"no kind":                  {Name: "forum"},
		"two kinds":                {Name: "forum", ChannelTypes: []discord.ChannelType{discord.ChannelTypeGuildForum}, Choices: []string{"en"}},
		"bad name":                 {Name: "Forum", Choices: []string{"en"}},
		"choices and autocomplete": {Name: "forum", Choices: []string{"en"}, Autocomplete: auto},
		"int with choices":         {Name: "forum", Kind: discord.ApplicationCommandOptionTypeInt, Choices: []string{"en"}},
		"int with autocomplete":    {Name: "forum", Kind: discord.ApplicationCommandOptionTypeInt, Autocomplete: auto},
		"channel with min value":   {Name: "forum", ChannelTypes: []discord.ChannelType{discord.ChannelTypeGuildForum}, MinValue: &minOne},
		"string with min value":    {Name: "forum", Kind: discord.ApplicationCommandOptionTypeString, MinValue: &minOne},
	}
	for name, option := range cases {
		t.Run(name, func(t *testing.T) {
			command := adapter.Command{Name: "setup", Handler: handler, Options: []adapter.Option{option}}

			built, err := adapter.NewCommands(applicationID, app.LocaleEnglish, englishOnly(commandMessages()), client, client, command)

			if err == nil {
				t.Fatalf("NewCommands = %v, want an error", built)
			}
		})
	}
}
