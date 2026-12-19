package discord_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	disgo "github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/gateway"

	adapter "vacant/internal/adapters/discord"
	"vacant/internal/app"
	"vacant/internal/testkit"
)

func groupMessages(root string, names map[string]string) app.Messages {
	messages := app.Messages{
		adapter.MessageRootName:        root,
		adapter.MessageRootDescription: "Vacant administration",
		adapter.MessageRefused:         "Refused.",
		adapter.MessageUnknown:         "Unknown command.",
		adapter.MessageFailed:          "Failed.",
		"command.group.done":           "Group done.",
		"command.top.done":             "Top done.",
	}
	for path, name := range names {
		messages["command.name.vacant."+path] = name
		messages["command.description.vacant."+path] = "About " + path
	}
	return messages
}

func englishGroupMessages() app.Messages {
	return groupMessages("vacant", map[string]string{
		"setup": "setup", "roles": "roles", "roles.setup": "setup", "roles.delete": "delete",
	})
}

type groupHarness struct {
	commands  *adapter.Commands
	recorder  *discordRecorder
	registrar *fakeRegistrar
	ran       []string
}

func (h *groupHarness) handler(name string) adapter.Handler {
	return func(context.Context, adapter.Call) (adapter.Reply, error) {
		h.ran = append(h.ran, name)
		return adapter.Reply{Key: "command.group.done"}, nil
	}
}

func newGroupHarness(t *testing.T) *groupHarness {
	t.Helper()
	h := &groupHarness{recorder: &discordRecorder{t: t}, registrar: &fakeRegistrar{t: t}}
	srv := testkit.NewServer(t, h.recorder)
	portuguese := groupMessages("vacant", map[string]string{
		"setup": "configurar", "roles": "cargos", "roles.setup": "configurar", "roles.delete": "apagar",
	})
	built, err := adapter.NewCommands(applicationID, app.LocaleEnglish,
		map[string]app.Messages{app.LocaleEnglish: englishGroupMessages(), app.LocalePortuguese: portuguese},
		h.registrar, clientFor(srv.URL),
		adapter.Command{Name: "setup", Handler: h.handler("setup")},
		adapter.Command{Group: "roles", Name: "setup", Handler: h.handler("roles setup")},
		adapter.Command{Group: "roles", Name: "delete", Handler: h.handler("roles delete")},
	)
	if err != nil {
		t.Fatalf("NewCommands: %v", err)
	}
	h.commands = built
	return h
}

func groupCall(group, subcommand string) adapter.Call {
	call := callBy(subcommand, true)
	call.Group = group
	return call
}

func TestAGroupIsRegisteredWithItsSubcommandsInTheNamesOfTheLocale(t *testing.T) {
	h := newGroupHarness(t)
	cases := map[string][]string{app.LocaleEnglish: {"roles", "setup", "delete"}, app.LocalePortuguese: {"cargos", "configurar", "apagar"}}
	for locale, want := range cases {
		t.Run(locale, func(t *testing.T) {
			if err := h.commands.Register(t.Context(), locale, ""); err != nil {
				t.Fatalf("Register: %v", err)
			}

			slash, ok := h.registrar.global[0].(disgo.SlashCommand)
			if !ok || len(slash.Options) != 2 {
				t.Fatalf("command = %#v, want a slash command with a subcommand and a group", h.registrar.global[0])
			}
			group, isGroup := slash.Options[1].(disgo.ApplicationCommandOptionSubCommandGroup)
			if !isGroup || group.Name != want[0] || len(group.Options) != 2 ||
				group.Options[0].Name != want[1] || group.Options[1].Name != want[2] {
				t.Fatalf("group = %#v, want %s with %s and %s", slash.Options[1], want[0], want[1], want[2])
			}
		})
	}
}

func TestAGroupSubcommandRunsOnlyWithItsGroupAndItsName(t *testing.T) {
	h := newGroupHarness(t)

	for _, call := range []adapter.Call{groupCall("roles", "delete"), groupCall("roles", "setup"), groupCall("", "setup")} {
		if err := h.commands.Handle(t.Context(), call); err != nil {
			t.Fatalf("Handle %+v: %v", call, err)
		}
	}

	if want := []string{"roles delete", "roles setup", "setup"}; !slices.Equal(h.ran, want) {
		t.Fatalf("ran %v, want %v", h.ran, want)
	}
}

func TestACallWithTheWrongGroupOrNoGroupRepliesUnknown(t *testing.T) {
	for _, call := range []adapter.Call{groupCall("", "delete"), groupCall("other", "delete"), groupCall("roles", "preview")} {
		h := newGroupHarness(t)

		if err := h.commands.Handle(t.Context(), call); err != nil {
			t.Fatalf("Handle %+v: %v", call, err)
		}

		if len(h.ran) != 0 || h.recorder.replyText(t) != "Unknown command." {
			t.Fatalf("call %+v ran %v and replied %q, want nothing run and the unknown text", call, h.ran, h.recorder.replyText(t))
		}
	}
}

func TestAGroupCommandIsRefusedForAMemberWhoIsNotAnAdministrator(t *testing.T) {
	h := newGroupHarness(t)
	call := groupCall("roles", "delete")
	call.Administrator = false

	if err := h.commands.Handle(t.Context(), call); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if len(h.ran) != 0 || h.recorder.replyText(t) != "Refused." {
		t.Fatalf("ran %v and replied %q, want nothing run and the refusal", h.ran, h.recorder.replyText(t))
	}
}

const groupInteractionPayload = `{
  "id": "7000", "application_id": "500", "type": 2, "token": "interaction-token",
  "version": 1, "guild_id": "1", "channel_id": "2", "locale": "en",
  "member": {"user": {"id": "42", "username": "dan", "discriminator": "0"}, "roles": [], "permissions": "8"},
  "data": {"id": "600", "name": "vacant", "type": 1,
           "options": [{"type": 2, "name": "roles", "options": [{"type": 1, "name": "delete", "options": []}]}]}
}`

func TestACallReadsTheGroupOfTheSubcommand(t *testing.T) {
	var event gateway.EventInteractionCreate
	if err := json.Unmarshal([]byte(groupInteractionPayload), &event); err != nil {
		t.Fatalf("decode the event: %v", err)
	}

	call, ok := adapter.CallFromEvent(event)

	if !ok || call.Group != "roles" || call.Subcommand != "delete" {
		t.Fatalf("call = %+v, %v; want group roles and subcommand delete", call, ok)
	}
}

func TestNewCommandsRejectsAnInvalidGroup(t *testing.T) {
	client := clientFor("http://127.0.0.1:1")
	handler := func(context.Context, adapter.Call) (adapter.Reply, error) {
		return adapter.Reply{Key: "command.group.done"}, nil
	}
	without := func(key string) app.Messages {
		messages := englishGroupMessages()
		delete(messages, key)
		return messages
	}
	cases := map[string]struct {
		messages app.Messages
		commands []adapter.Command
		missing  bool
	}{
		"no group name": {without("command.name.vacant.roles"), []adapter.Command{
			{Group: "roles", Name: "setup", Handler: handler}}, true},
		"no group description": {without("command.description.vacant.roles"), []adapter.Command{
			{Group: "roles", Name: "setup", Handler: handler}}, true},
		"no name in the group": {without("command.name.vacant.roles.setup"), []adapter.Command{
			{Group: "roles", Name: "setup", Handler: handler}}, true},
		"bad group name": {englishGroupMessages(), []adapter.Command{
			{Group: "Roles", Name: "setup", Handler: handler}}, false},
		"duplicate in a group": {englishGroupMessages(), []adapter.Command{
			{Group: "roles", Name: "setup", Handler: handler}, {Group: "roles", Name: "setup", Handler: handler}}, false},
		"group named like a command": {englishGroupMessages(), []adapter.Command{
			{Name: "roles", Handler: handler}, {Group: "roles", Name: "setup", Handler: handler}}, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			built, err := adapter.NewCommands(applicationID, app.LocaleEnglish, englishOnly(tc.messages), client, client, tc.commands...)

			if err == nil {
				t.Fatalf("NewCommands = %v, want an error", built)
			}
			if tc.missing && !errors.Is(err, app.ErrMissingMessage) {
				t.Fatalf("error = %v, want ErrMissingMessage", err)
			}
		})
	}
}
