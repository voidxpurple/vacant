package discord_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"testing"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	adapter "vacant/internal/adapters/discord"
	"vacant/internal/adapters/locale"
	"vacant/internal/app"
	"vacant/internal/testkit"
)

const registeredGuild = "1"

type fakeRegistrar struct {
	t       *testing.T
	global  []discord.ApplicationCommand
	guild   []discord.ApplicationCommand
	sent    []discord.ApplicationCommandCreate
	extra   *discord.SlashCommand
	deleted []string
	nextID  snowflake.ID
	failing bool
}

func (f *fakeRegistrar) overwrite(
	current []discord.ApplicationCommand,
	creates []discord.ApplicationCommandCreate,
) []discord.ApplicationCommand {
	result := make([]discord.ApplicationCommand, 0, len(creates))
	for _, create := range creates {
		slash, ok := create.(discord.SlashCommandCreate)
		if !ok {
			continue
		}
		id := f.nextID + 1
		for _, kept := range current {
			if kept.Name() == slash.Name {
				id = kept.ID()
			}
		}
		f.nextID = max(f.nextID, id)
		command := commandFrom(f.t, id, slash.Name)
		command.Options = slash.Options
		result = append(result, command)
	}
	return result
}

func (f *fakeRegistrar) SetGlobalCommands(
	_ snowflake.ID, creates []discord.ApplicationCommandCreate, _ ...rest.RequestOpt,
) ([]discord.ApplicationCommand, error) {
	if f.failing {
		return nil, errBoom
	}
	if len(creates) > 0 {
		f.sent = creates
	}
	f.global = f.overwrite(f.global, creates)
	return slices.Clone(f.global), nil
}

func (f *fakeRegistrar) SetGuildCommands(
	_ snowflake.ID, _ snowflake.ID, creates []discord.ApplicationCommandCreate, _ ...rest.RequestOpt,
) ([]discord.ApplicationCommand, error) {
	if f.failing {
		return nil, errBoom
	}
	f.sent = creates
	f.guild = f.overwrite(f.guild, creates)
	returned := slices.Clone(f.guild)
	if f.extra != nil {
		returned = append(returned, *f.extra)
		f.guild = returned
	}
	return returned, nil
}

func (f *fakeRegistrar) DeleteGlobalCommand(_ snowflake.ID, id snowflake.ID, _ ...rest.RequestOpt) error {
	f.deleted = append(f.deleted, "global:"+strconv.FormatUint(uint64(id), 10))
	f.global = slices.DeleteFunc(f.global, func(c discord.ApplicationCommand) bool { return c.ID() == id })
	return nil
}

func (f *fakeRegistrar) DeleteGuildCommand(_ snowflake.ID, _ snowflake.ID, id snowflake.ID, _ ...rest.RequestOpt) error {
	f.deleted = append(f.deleted, "guild:"+strconv.FormatUint(uint64(id), 10))
	f.guild = slices.DeleteFunc(f.guild, func(c discord.ApplicationCommand) bool { return c.ID() == id })
	return nil
}

func commandFrom(t *testing.T, id snowflake.ID, name string) discord.SlashCommand {
	t.Helper()
	var command discord.SlashCommand
	payload := fmt.Sprintf(`{"id": "%d", "application_id": "%d", "type": 1, "name": %q, "description": "d", "version": "1"}`, id, applicationID, name)
	if err := json.Unmarshal([]byte(payload), &command); err != nil {
		t.Fatalf("decode the command: %v", err)
	}
	return command
}

func names(commands []discord.ApplicationCommand) []string {
	result := make([]string, len(commands))
	for i, command := range commands {
		result[i] = command.Name()
	}
	return result
}

func subcommandNames(t *testing.T, command discord.ApplicationCommand) []string {
	t.Helper()
	slash, ok := command.(discord.SlashCommand)
	if !ok {
		t.Fatalf("command %v is not a slash command", command)
	}
	var result []string
	for _, option := range slash.Options {
		sub, isSub := option.(discord.ApplicationCommandOptionSubCommand)
		if !isSub {
			t.Fatalf("option %v is not a subcommand", option)
		}
		result = append(result, sub.Name)
	}
	return result
}

func bundles(t *testing.T) map[string]app.Messages {
	t.Helper()
	result := map[string]app.Messages{}
	for _, name := range []string{app.LocaleEnglish, app.LocalePortuguese} {
		messages, err := locale.Load(name)
		if err != nil {
			t.Fatalf("Load %s: %v", name, err)
		}
		result[name] = messages
	}
	return result
}

type registrationHarness struct {
	commands  *adapter.Commands
	registrar *fakeRegistrar
	recorder  *discordRecorder
	ran       []string
}

func newRegistrationHarness(t *testing.T) *registrationHarness {
	t.Helper()
	h := &registrationHarness{registrar: &fakeRegistrar{t: t}, recorder: &discordRecorder{t: t}}
	srv := testkit.NewServer(t, h.recorder)
	var commands []adapter.Command
	for _, name := range []string{"setup", "preview"} {
		commands = append(commands, adapter.Command{Name: name, Handler: h.recordingHandler(name)})
	}
	built, err := adapter.NewCommands(applicationID, app.LocaleEnglish, bundles(t), h.registrar, clientFor(srv.URL), commands...)
	if err != nil {
		t.Fatalf("NewCommands: %v", err)
	}
	h.commands = built
	return h
}

func (h *registrationHarness) recordingHandler(name string) adapter.Handler {
	return func(context.Context, adapter.Call) (adapter.Reply, error) {
		h.ran = append(h.ran, name)
		return adapter.Reply{Key: "command." + name + ".description"}, nil
	}
}

func TestWithoutARecordTheCommandsAreGlobalInEnglish(t *testing.T) {
	h := newRegistrationHarness(t)

	if err := h.commands.Register(t.Context(), app.LocaleEnglish, ""); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if got := names(h.registrar.global); !slices.Equal(got, []string{"vacant"}) {
		t.Fatalf("global commands = %v, want vacant", got)
	}
	if got := subcommandNames(t, h.registrar.global[0]); !slices.Equal(got, []string{"setup", "preview"}) {
		t.Fatalf("subcommands = %v, want the en names", got)
	}
	if len(h.registrar.guild) != 0 {
		t.Fatalf("guild commands = %v, want none", names(h.registrar.guild))
	}
}

func TestARecordInPortugueseRegistersTheGuildAndEmptiesTheGlobalList(t *testing.T) {
	h := newRegistrationHarness(t)
	if err := h.commands.Register(t.Context(), app.LocaleEnglish, ""); err != nil {
		t.Fatalf("Register without a record: %v", err)
	}

	if err := h.commands.Register(t.Context(), app.LocalePortuguese, registeredGuild); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if got := names(h.registrar.guild); !slices.Equal(got, []string{"vacant"}) {
		t.Fatalf("guild commands = %v, want vacant", got)
	}
	if got := subcommandNames(t, h.registrar.guild[0]); !slices.Equal(got, []string{"configurar", "previa"}) {
		t.Fatalf("subcommands = %v, want the pt-BR names", got)
	}
	if len(h.registrar.global) != 0 {
		t.Fatalf("global commands = %v, want none", names(h.registrar.global))
	}
}

func TestNoCommandSetsLocalizations(t *testing.T) {
	h := newRegistrationHarness(t)

	if err := h.commands.Register(t.Context(), app.LocalePortuguese, registeredGuild); err != nil {
		t.Fatalf("Register: %v", err)
	}

	for _, create := range h.registrar.sent {
		slash, ok := create.(discord.SlashCommandCreate)
		if !ok {
			t.Fatalf("sent %v, want slash commands", create)
		}
		if slash.NameLocalizations != nil || slash.DescriptionLocalizations != nil {
			t.Fatalf("%s sets localizations", slash.Name)
		}
		for _, option := range slash.Options {
			sub, _ := option.(discord.ApplicationCommandOptionSubCommand)
			if sub.NameLocalizations != nil || sub.DescriptionLocalizations != nil {
				t.Fatalf("%s sets localizations", sub.Name)
			}
		}
	}
}

func TestTheRootIsRegisteredForAdministrators(t *testing.T) {
	h := newRegistrationHarness(t)

	if err := h.commands.Register(t.Context(), app.LocaleEnglish, registeredGuild); err != nil {
		t.Fatalf("Register: %v", err)
	}

	body, err := json.Marshal(h.registrar.sent[0])
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if root["default_member_permissions"] != "8" {
		t.Fatalf("default_member_permissions = %v, want \"8\"", root["default_member_permissions"])
	}
}

func TestAChangeOfLocaleKeepsTheRootIdAndAnswersAnOldNameWithUnknown(t *testing.T) {
	h := newRegistrationHarness(t)
	if err := h.commands.Register(t.Context(), app.LocalePortuguese, registeredGuild); err != nil {
		t.Fatalf("Register pt-BR: %v", err)
	}
	rootID := h.registrar.guild[0].ID()

	if err := h.commands.Register(t.Context(), app.LocaleEnglish, registeredGuild); err != nil {
		t.Fatalf("Register en: %v", err)
	}

	if len(h.registrar.guild) != 1 || h.registrar.guild[0].ID() != rootID {
		t.Fatalf("guild commands = %v, want the root with id %d", names(h.registrar.guild), rootID)
	}
	if got := subcommandNames(t, h.registrar.guild[0]); !slices.Equal(got, []string{"setup", "preview"}) {
		t.Fatalf("subcommands = %v, want the en names", got)
	}
	if err := h.commands.Handle(t.Context(), callBy("configurar", true)); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if len(h.ran) != 0 {
		t.Fatalf("ran %v, want nothing", h.ran)
	}
	if got := h.recorder.replyText(t); got != bundles(t)[app.LocaleEnglish][adapter.MessageUnknown] {
		t.Fatalf("reply = %q, want command.unknown in en", got)
	}
}

func TestACommandLeftOverAfterTheOverwriteIsDeletedById(t *testing.T) {
	h := newRegistrationHarness(t)
	leftover := commandFrom(t, 999, "notificar")
	h.registrar.extra = &leftover

	if err := h.commands.Register(t.Context(), app.LocaleEnglish, registeredGuild); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if !slices.Equal(h.registrar.deleted, []string{"guild:999"}) {
		t.Fatalf("deleted = %v, want guild:999", h.registrar.deleted)
	}
	if got := names(h.registrar.guild); !slices.Equal(got, []string{"vacant"}) {
		t.Fatalf("guild commands = %v, want only vacant", got)
	}
}

func TestTheRecordedLocaleDecidesTheReplyNotTheLocaleOfTheInteraction(t *testing.T) {
	cases := map[string]string{
		app.LocalePortuguese: "preview",
		app.LocaleEnglish:    "preview",
	}
	for recorded, subcommand := range cases {
		t.Run(recorded, func(t *testing.T) {
			h := newRegistrationHarness(t)
			if err := h.commands.Register(t.Context(), recorded, registeredGuild); err != nil {
				t.Fatalf("Register: %v", err)
			}
			if recorded == app.LocalePortuguese {
				subcommand = "previa"
			}

			if err := h.commands.Handle(t.Context(), callBy(subcommand, false)); err != nil {
				t.Fatalf("Handle: %v", err)
			}

			if got := h.recorder.replyText(t); got != bundles(t)[recorded][adapter.MessageRefused] {
				t.Fatalf("reply = %q, want command.refused in %s", got, recorded)
			}
		})
	}
}

func TestARegistrationFailureIsReturnedAndKeepsTheLocale(t *testing.T) {
	h := newRegistrationHarness(t)
	h.registrar.failing = true

	err := h.commands.Register(t.Context(), app.LocalePortuguese, registeredGuild)

	if !errors.Is(err, errBoom) {
		t.Fatalf("Register = %v, want the registrar failure", err)
	}
	if err := h.commands.Handle(t.Context(), callBy("setup", false)); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if got := h.recorder.replyText(t); got != bundles(t)[app.LocaleEnglish][adapter.MessageRefused] {
		t.Fatalf("reply = %q, want the en text: the locale changes only after a registration", got)
	}
}

func TestRegisterRefusesAnUnknownLocaleAndABadGuildId(t *testing.T) {
	h := newRegistrationHarness(t)

	for _, tc := range []struct{ locale, guild string }{
		{"es", ""},
		{app.LocaleEnglish, "not-an-id"},
	} {
		if err := h.commands.Register(t.Context(), tc.locale, tc.guild); err == nil {
			t.Fatalf("Register(%q, %q) succeeded, want an error", tc.locale, tc.guild)
		}
	}
	if h.registrar.nextID != 0 {
		t.Fatalf("the registrar created %d commands, want none", h.registrar.nextID)
	}
}
