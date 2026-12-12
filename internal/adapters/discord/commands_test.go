package discord_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/snowflake/v2"
	"go.yaml.in/yaml/v4"

	"vacant/internal/adapters/discord"
	"vacant/internal/app"
	"vacant/internal/testkit"
)

const (
	applicationID   = snowflake.ID(500)
	maintainerRole  = snowflake.ID(900)
	otherRole       = snowflake.ID(901)
	interactionID   = snowflake.ID(7000)
	interactionTok  = "interaction-token"
	discordRootName = discord.CommandRoot
)

type discordRecorder struct {
	t         *testing.T
	mu        sync.Mutex
	registers []map[string]any
	callbacks []map[string]any
}

func (d *discordRecorder) check(err error) {
	if err != nil {
		d.t.Errorf("fake discord: %v", err)
	}
}

func (d *discordRecorder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	defer d.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, fmt.Sprintf("/applications/%d/commands", applicationID)):
		var body []map[string]any
		d.check(json.NewDecoder(r.Body).Decode(&body))
		d.registers = append(d.registers, body...)
		d.check(json.NewEncoder(w).Encode([]map[string]any{{
			"id": "600", "application_id": fmt.Sprint(applicationID), "version": "1",
			"type": 1, "name": discordRootName, "description": "kept",
		}}))
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, fmt.Sprintf("/interactions/%d/%s/callback", interactionID, interactionTok)):
		var body map[string]any
		d.check(json.NewDecoder(r.Body).Decode(&body))
		d.callbacks = append(d.callbacks, body)
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusNotFound)
		d.check(json.NewEncoder(w).Encode(map[string]any{"message": "not found", "code": 0}))
	}
}

func (d *discordRecorder) registered() []map[string]any {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.registers)
}

func (d *discordRecorder) replies() []map[string]any {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.callbacks)
}

func (d *discordRecorder) replyText(t *testing.T) string {
	t.Helper()
	replies := d.replies()
	if len(replies) != 1 {
		t.Fatalf("got %d replies, want exactly 1", len(replies))
	}
	data, ok := replies[0]["data"].(map[string]any)
	if !ok {
		t.Fatalf("the reply has no data: %v", replies[0])
	}
	text, ok := data["content"].(string)
	if !ok {
		t.Fatalf("the reply has no content: %v", data)
	}
	return text
}

func commandMessages() app.Messages {
	return app.Messages{
		discord.MessageRootDescription: "Vacant administration",
		discord.MessageRefused:         "Only maintainers can use this command.",
		discord.MessageUnknown:         "Unknown command.",
		discord.MessageFailed:          "The command failed.",
		"command.setup.description":    "Create the forum tags",
		"command.setup.done":           "Tags are ready.",
		"command.preview.description":  "Preview a post",
		"command.preview.done":         "Preview sent.",
	}
}

type commandHarness struct {
	commands *discord.Commands
	recorder *discordRecorder
	ran      []string
}

func newCommandHarness(t *testing.T, messages app.Messages, handlers map[string]discord.Handler) *commandHarness {
	t.Helper()
	h := &commandHarness{recorder: &discordRecorder{t: t}}
	srv := testkit.NewServer(t, h.recorder)
	client := clientFor(srv.URL)
	var commands []discord.Command
	for _, name := range []string{"setup", "preview"} {
		handler := handlers[name]
		if handler == nil {
			handler = h.recordingHandler(name, "command."+name+".done")
		}
		commands = append(commands, discord.Command{Name: name, Handler: handler})
	}
	built, err := discord.NewCommands(applicationID, maintainerRole, messages, client, client, commands...)
	if err != nil {
		t.Fatalf("NewCommands: %v", err)
	}
	h.commands = built
	return h
}

func (h *commandHarness) recordingHandler(name, key string) discord.Handler {
	return func(context.Context, discord.Call) (discord.Reply, error) {
		h.ran = append(h.ran, name)
		return discord.Reply{Key: key}, nil
	}
}

func callBy(subcommand string, roles ...snowflake.ID) discord.Call {
	return discord.Call{
		InteractionID: interactionID,
		Token:         interactionTok,
		Subcommand:    subcommand,
		MemberRoles:   roles,
	}
}

func TestCommandsAreRegisteredAtStartUnderTheRootCommand(t *testing.T) {
	h := newCommandHarness(t, commandMessages(), nil)

	if err := h.commands.Register(t.Context()); err != nil {
		t.Fatalf("Register: %v", err)
	}

	registered := h.recorder.registered()
	if len(registered) != 1 {
		t.Fatalf("registered %d commands, want 1: %v", len(registered), registered)
	}
	root := registered[0]
	if root["name"] != discord.CommandRoot || root["description"] != "Vacant administration" {
		t.Fatalf("root = %v, want vacant with the bundle description", root)
	}
	options, ok := root["options"].([]any)
	if !ok || len(options) != 2 {
		t.Fatalf("options = %v, want 2 subcommands", root["options"])
	}
	descriptions := map[string]string{}
	for _, raw := range options {
		option, isMap := raw.(map[string]any)
		if !isMap {
			t.Fatalf("option = %v, want an object", raw)
		}
		descriptions[fmt.Sprint(option["name"])] = fmt.Sprint(option["description"])
	}
	want := map[string]string{"setup": "Create the forum tags", "preview": "Preview a post"}
	if fmt.Sprint(descriptions) != fmt.Sprint(want) {
		t.Fatalf("subcommands = %v, want %v", descriptions, want)
	}
}

func TestACommandIsRoutedByNameAndRepliesFromTheBundle(t *testing.T) {
	h := newCommandHarness(t, commandMessages(), nil)

	if err := h.commands.Handle(t.Context(), callBy("preview", maintainerRole)); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if !slices.Equal(h.ran, []string{"preview"}) {
		t.Fatalf("ran %v, want only preview", h.ran)
	}
	if got := h.recorder.replyText(t); got != "Preview sent." {
		t.Fatalf("reply = %q, want the bundle text", got)
	}
	if flags := h.recorder.replies()[0]["data"].(map[string]any)["flags"]; flags != float64(64) {
		t.Fatalf("flags = %v, want ephemeral (64)", flags)
	}
}

func TestAReplyFillsItsPlaceholdersFromTheBundleText(t *testing.T) {
	messages := commandMessages()
	messages["command.setup.done"] = "Created {created} tags: {names} ({created} again {missing})"
	handlers := map[string]discord.Handler{
		"setup": func(context.Context, discord.Call) (discord.Reply, error) {
			values := map[string]string{"created": "3", "names": "{created}", "missing": "{missing}"}
			return discord.Reply{Key: "command.setup.done", Values: values}, nil
		},
	}
	h := newCommandHarness(t, messages, handlers)

	if err := h.commands.Handle(t.Context(), callBy("setup", maintainerRole)); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	want := "Created 3 tags: {created} (3 again {missing})"
	if got := h.recorder.replyText(t); got != want {
		t.Fatalf("reply = %q, want %q", got, want)
	}
}

func TestAMemberWithoutTheMaintainerRoleIsRefusedAndNothingRuns(t *testing.T) {
	for name, roles := range map[string][]snowflake.ID{
		"another role": {otherRole},
		"no role":      nil,
	} {
		t.Run(name, func(t *testing.T) {
			h := newCommandHarness(t, commandMessages(), nil)

			if err := h.commands.Handle(t.Context(), callBy("setup", roles...)); err != nil {
				t.Fatalf("Handle: %v", err)
			}

			if len(h.ran) != 0 {
				t.Fatalf("ran %v, want nothing", h.ran)
			}
			if got := h.recorder.replyText(t); got != "Only maintainers can use this command." {
				t.Fatalf("reply = %q, want the refusal from the bundle", got)
			}
		})
	}
}

func TestAnUnknownSubcommandRepliesUnknown(t *testing.T) {
	h := newCommandHarness(t, commandMessages(), nil)

	if err := h.commands.Handle(t.Context(), callBy("nope", maintainerRole)); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if len(h.ran) != 0 {
		t.Fatalf("ran %v, want nothing", h.ran)
	}
	if got := h.recorder.replyText(t); got != "Unknown command." {
		t.Fatalf("reply = %q, want the unknown text", got)
	}
}

func TestAFailingHandlerRepliesFailedAndReturnsTheError(t *testing.T) {
	boom := errors.New("boom")
	handlers := map[string]discord.Handler{
		"setup": func(context.Context, discord.Call) (discord.Reply, error) { return discord.Reply{}, boom },
	}
	h := newCommandHarness(t, commandMessages(), handlers)

	err := h.commands.Handle(t.Context(), callBy("setup", maintainerRole))

	if !errors.Is(err, boom) {
		t.Fatalf("error = %v, want the handler failure", err)
	}
	if got := h.recorder.replyText(t); got != "The command failed." {
		t.Fatalf("reply = %q, want the failure text", got)
	}
}

func TestAHandlerKeyMissingFromTheBundleRepliesFailed(t *testing.T) {
	handlers := map[string]discord.Handler{
		"setup": func(context.Context, discord.Call) (discord.Reply, error) {
			return discord.Reply{Key: "command.setup.nowhere"}, nil
		},
	}
	h := newCommandHarness(t, commandMessages(), handlers)

	err := h.commands.Handle(t.Context(), callBy("setup", maintainerRole))

	if !errors.Is(err, app.ErrMissingMessage) {
		t.Fatalf("error = %v, want ErrMissingMessage", err)
	}
	if got := h.recorder.replyText(t); got != "The command failed." {
		t.Fatalf("reply = %q, want the failure text", got)
	}
}

func TestNewCommandsRejectsAnInvalidSetup(t *testing.T) {
	client := clientFor("http://127.0.0.1:1")
	handler := func(context.Context, discord.Call) (discord.Reply, error) {
		return discord.Reply{Key: "command.setup.done"}, nil
	}
	without := func(key string) app.Messages {
		messages := commandMessages()
		delete(messages, key)
		return messages
	}
	cases := map[string]struct {
		messages app.Messages
		commands []discord.Command
		missing  bool
	}{
		"no refusal text":          {without(discord.MessageRefused), []discord.Command{{Name: "setup", Handler: handler}}, true},
		"no root description":      {without(discord.MessageRootDescription), []discord.Command{{Name: "setup", Handler: handler}}, true},
		"no unknown text":          {without(discord.MessageUnknown), []discord.Command{{Name: "setup", Handler: handler}}, true},
		"no failure text":          {without(discord.MessageFailed), []discord.Command{{Name: "setup", Handler: handler}}, true},
		"no command description":   {without("command.setup.description"), []discord.Command{{Name: "setup", Handler: handler}}, true},
		"empty name":               {commandMessages(), []discord.Command{{Name: "", Handler: handler}}, false},
		"duplicate name":           {commandMessages(), []discord.Command{{Name: "setup", Handler: handler}, {Name: "setup", Handler: handler}}, false},
		"no handler":               {commandMessages(), []discord.Command{{Name: "setup"}}, false},
		"no command at all":        {commandMessages(), nil, false},
		"name with an upper-case":  {commandMessages(), []discord.Command{{Name: "Setup", Handler: handler}}, false},
		"name with a space inside": {commandMessages(), []discord.Command{{Name: "set up", Handler: handler}}, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			built, err := discord.NewCommands(applicationID, maintainerRole, tc.messages, client, client, tc.commands...)
			if err == nil {
				t.Fatalf("NewCommands = %v, want an error", built)
			}
			if tc.missing && !errors.Is(err, app.ErrMissingMessage) {
				t.Fatalf("error = %v, want ErrMissingMessage", err)
			}
		})
	}
}

func TestNewCommandsNeedsItsClients(t *testing.T) {
	client := clientFor("http://127.0.0.1:1")
	handler := func(context.Context, discord.Call) (discord.Reply, error) {
		return discord.Reply{Key: "command.setup.done"}, nil
	}
	command := discord.Command{Name: "setup", Handler: handler}
	if built, err := discord.NewCommands(applicationID, maintainerRole, commandMessages(), nil, client, command); err == nil {
		t.Fatalf("no registrar: NewCommands = %v, want an error", built)
	}
	if built, err := discord.NewCommands(applicationID, maintainerRole, commandMessages(), client, nil, command); err == nil {
		t.Fatalf("no responder: NewCommands = %v, want an error", built)
	}
}

func TestTheLocaleBundlesHoldTheFrameworkMessages(t *testing.T) {
	keys := []string{
		discord.MessageRootDescription, discord.MessageRefused,
		discord.MessageUnknown, discord.MessageFailed,
		discord.MessageSetupDescription, discord.MessageSetupDone, discord.MessageSetupDoneExtra,
		discord.MessageSetupMissing, discord.MessageSetupTooMany, discord.MessageSetupNotForum,
		discord.MessagePreviewDescription, discord.MessagePreviewDone,
	}
	for _, locale := range []string{"pt-BR", "en"} {
		path := "../../../specs/004-publish-jobs/contracts/messages/" + locale + ".yaml"
		data, err := os.ReadFile(filepath.Clean(path))
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		var bundle map[string]string
		if err := yaml.Unmarshal(data, &bundle); err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		for _, key := range keys {
			if strings.TrimSpace(bundle[key]) == "" {
				t.Errorf("%s has no text for %s", locale, key)
			}
		}
		placeholders := map[string][]string{
			discord.MessageSetupDone:      {"{created}", "{total}"},
			discord.MessageSetupDoneExtra: {"{created}", "{extra}"},
			discord.MessageSetupMissing:   {"{permissions}"},
			discord.MessageSetupTooMany:   {"{extra}"},
			discord.MessagePreviewDone:    {"{title}", "{tags}", "{body}"},
		}
		for key, tokens := range placeholders {
			for _, token := range tokens {
				if !strings.Contains(bundle[key], token) {
					t.Errorf("%s text for %s has no %s", locale, key, token)
				}
			}
		}
	}
}

const interactionPayload = `{
  "id": "7000", "application_id": "500", "type": 2, "token": "interaction-token",
  "version": 1, "guild_id": "1", "channel_id": "2", "locale": "pt-BR",
  "member": {"user": {"id": "42", "username": "dan", "discriminator": "0"}, "roles": ["900", "901"]},
  "data": {"id": "600", "name": "vacant", "type": 1,
           "options": [{"type": 1, "name": "setup", "options": []}]}
}`

func TestACallIsReadFromAnInteractionEvent(t *testing.T) {
	var event gateway.EventInteractionCreate
	if err := json.Unmarshal([]byte(interactionPayload), &event); err != nil {
		t.Fatalf("decode the event: %v", err)
	}

	call, ok := discord.CallFromEvent(event)

	if !ok {
		t.Fatal("CallFromEvent = false, want a call")
	}
	if call.InteractionID != interactionID || call.Token != interactionTok || call.Subcommand != "setup" {
		t.Fatalf("call = %+v, want interaction %d, its token and setup", call, interactionID)
	}
	if !slices.Equal(call.MemberRoles, []snowflake.ID{maintainerRole, otherRole}) {
		t.Fatalf("roles = %v, want the member roles", call.MemberRoles)
	}
}

func TestOtherEventsAndOtherCommandsAreNotCalls(t *testing.T) {
	if call, ok := discord.CallFromEvent(gateway.EventReady{}); ok {
		t.Fatalf("CallFromEvent(ready) = %+v, want none", call)
	}
	other := strings.Replace(interactionPayload, `"name": "vacant"`, `"name": "other"`, 1)
	var event gateway.EventInteractionCreate
	if err := json.Unmarshal([]byte(other), &event); err != nil {
		t.Fatalf("decode the event: %v", err)
	}
	if call, ok := discord.CallFromEvent(event); ok {
		t.Fatalf("CallFromEvent(other) = %+v, want none", call)
	}
}
