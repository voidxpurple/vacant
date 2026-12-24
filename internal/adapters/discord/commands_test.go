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

	disgo "github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/snowflake/v2"
	"go.yaml.in/yaml/v4"

	"vacant/internal/adapters/discord"
	"vacant/internal/app"
	"vacant/internal/testkit"
)

const (
	applicationID   = snowflake.ID(500)
	interactionID   = snowflake.ID(7000)
	interactionTok  = "interaction-token"
	discordRootName = discord.CommandRoot
)

type discordRecorder struct {
	t         *testing.T
	mu        sync.Mutex
	registers []map[string]any

	guildRegisters []map[string]any
	callbacks      []map[string]any
	edits          []map[string]any
	followups      []map[string]any
	failing        map[string]bool

	applicationReads int
}

func (d *discordRecorder) failApplication() { d.fail("application") }

func (d *discordRecorder) applicationRead() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.applicationReads
}

func (d *discordRecorder) failCallbacks() { d.fail("callback") }

func (d *discordRecorder) failEdits() { d.fail("edit") }

func (d *discordRecorder) failFollowups() { d.fail("followup") }

func (d *discordRecorder) failPuts() { d.fail("put") }

func (d *discordRecorder) fail(kind string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.failing == nil {
		d.failing = map[string]bool{}
	}
	d.failing[kind] = true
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
	case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/applications/@me"):
		d.applicationReads++
		if d.failing["application"] {
			w.WriteHeader(http.StatusUnauthorized)
			d.check(json.NewEncoder(w).Encode(map[string]any{"message": "401: Unauthorized", "code": 0}))
			return
		}
		d.check(json.NewEncoder(w).Encode(map[string]any{"id": fmt.Sprint(applicationID), "name": "vacant"}))
	case d.failing["callback"] && r.Method == http.MethodPost:
		w.WriteHeader(http.StatusInternalServerError)
		d.check(json.NewEncoder(w).Encode(map[string]any{"message": "boom", "code": 0}))
	case d.failing["put"] && r.Method == http.MethodPut:
		w.WriteHeader(http.StatusForbidden)
		d.check(json.NewEncoder(w).Encode(map[string]any{"message": "boom", "code": 0}))
	case d.failing["edit"] && r.Method == http.MethodPatch:
		w.WriteHeader(http.StatusInternalServerError)
		d.check(json.NewEncoder(w).Encode(map[string]any{"message": "boom", "code": 0}))
	case r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, fmt.Sprintf("/applications/%d/guilds/1/commands", applicationID)):
		var body []map[string]any
		d.check(json.NewDecoder(r.Body).Decode(&body))
		d.guildRegisters = append(d.guildRegisters, body...)
		out := make([]map[string]any, 0, len(body))
		for i, cmd := range body {
			name, _ := cmd["name"].(string)
			if name == "" {
				name = discordRootName
			}
			out = append(out, map[string]any{
				"id": fmt.Sprintf("%d", 601+i), "application_id": fmt.Sprint(applicationID), "version": "1",
				"type": 1, "name": name, "description": "kept", "guild_id": "1",
			})
		}
		d.check(json.NewEncoder(w).Encode(out))
	case r.Method == http.MethodDelete && strings.Contains(r.URL.Path, "/commands/"):
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, fmt.Sprintf("/applications/%d/commands", applicationID)):
		var body []map[string]any
		d.check(json.NewDecoder(r.Body).Decode(&body))
		d.registers = append(d.registers, body...)
		out := make([]map[string]any, 0, len(body))
		for i, cmd := range body {
			name, _ := cmd["name"].(string)
			if name == "" {
				name = discordRootName
			}
			out = append(out, map[string]any{
				"id": fmt.Sprintf("%d", 600+i), "application_id": fmt.Sprint(applicationID), "version": "1",
				"type": 1, "name": name, "description": "kept",
			})
		}
		d.check(json.NewEncoder(w).Encode(out))
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, fmt.Sprintf("/interactions/%d/%s/callback", interactionID, interactionTok)):
		var body map[string]any
		d.check(json.NewDecoder(r.Body).Decode(&body))
		d.callbacks = append(d.callbacks, body)
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPatch && strings.HasSuffix(r.URL.Path, fmt.Sprintf("/webhooks/%d/%s/messages/@original", applicationID, interactionTok)):
		var body map[string]any
		d.check(json.NewDecoder(r.Body).Decode(&body))
		d.edits = append(d.edits, body)
		d.check(json.NewEncoder(w).Encode(map[string]any{"id": "800", "channel_id": "2", "content": body["content"]}))
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, fmt.Sprintf("/webhooks/%d/%s", applicationID, interactionTok)):
		if d.failing["followup"] {
			w.WriteHeader(http.StatusInternalServerError)
			d.check(json.NewEncoder(w).Encode(map[string]any{"message": "followup boom", "code": 0}))
			return
		}
		var body map[string]any
		d.check(json.NewDecoder(r.Body).Decode(&body))
		d.followups = append(d.followups, body)
		d.check(json.NewEncoder(w).Encode(map[string]any{"id": "801", "channel_id": "2", "content": body["content"]}))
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

func (d *discordRecorder) guildRegistered() []map[string]any {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.guildRegisters)
}

func (d *discordRecorder) replies() []map[string]any {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.callbacks)
}

func (d *discordRecorder) edited() []map[string]any {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.edits)
}

func (d *discordRecorder) sentFollowups() []map[string]any {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.followups)
}

const (
	callbackCreateMessage   = float64(4)
	callbackDeferredMessage = float64(5)
)

func (d *discordRecorder) replyText(t *testing.T) string {
	t.Helper()
	replies, edits := d.replies(), d.edited()
	if len(replies) != 1 {
		t.Fatalf("got %d callbacks, want exactly 1", len(replies))
	}
	var message map[string]any
	switch replies[0]["type"] {
	case callbackCreateMessage:
		if len(edits) != 0 {
			t.Fatalf("a direct reply was also edited: %v", edits)
		}
		data, ok := replies[0]["data"].(map[string]any)
		if !ok {
			t.Fatalf("the reply has no data: %v", replies[0])
		}
		message = data
	case callbackDeferredMessage:
		if len(edits) != 1 {
			t.Fatalf("got %d edits of the deferred reply, want exactly 1", len(edits))
		}
		message = edits[0]
	default:
		t.Fatalf("unexpected callback type: %v", replies[0]["type"])
	}
	text, ok := messageText(t, message)
	if !ok {
		t.Fatalf("the reply has no content: %v", message)
	}
	return text
}

func messageText(t *testing.T, message map[string]any) (string, bool) {
	t.Helper()
	text, ok := message["content"].(string)
	components, layout := message["components"].([]any)
	if ok || !layout || len(components) != 1 {
		return text, ok
	}
	if message["flags"] != float64(disgo.MessageFlagIsComponentsV2) {
		t.Fatalf("a layout reply needs the Components V2 flag: %v", message)
	}
	display, _ := components[0].(map[string]any)
	text, ok = display["content"].(string)
	return text, ok
}

func (d *discordRecorder) deferredReply(t *testing.T, index int) string {
	t.Helper()
	replies, edits := d.replies(), d.edited()
	if len(replies) <= index || len(edits) <= index {
		t.Fatalf("got %d callbacks and %d edits, want index %d", len(replies), len(edits), index)
	}
	if replies[index]["type"] != callbackDeferredMessage {
		t.Fatalf("callback %d type = %v, want deferred (%v)", index, replies[index]["type"], callbackDeferredMessage)
	}
	data, ok := replies[index]["data"].(map[string]any)
	if !ok {
		t.Fatalf("callback %d has no data: %v", index, replies[index])
	}
	if flags, _ := data["flags"].(float64); int(flags)&64 == 0 {
		t.Fatalf("callback %d flags = %v, want ephemeral", index, data["flags"])
	}
	text, ok := messageText(t, edits[index])
	if !ok {
		t.Fatalf("edit %d has no content: %v", index, edits[index])
	}
	return text
}

func commandMessages() app.Messages {
	return app.Messages{
		discord.MessageRootName:              "vacant",
		discord.MessageRootDescription:       "Vacant administration",
		discord.MessageRefused:               "Only administrators can use this command.",
		discord.MessageUnknown:               "Unknown command.",
		discord.MessageFailed:                "The command failed.",
		"command.name.vacant.setup":          "setup",
		"command.description.vacant.setup":   "Create the forum tags",
		"command.setup.done":                 "Tags are ready.",
		"command.name.vacant.preview":        "preview",
		"command.description.vacant.preview": "Preview a post",
		"command.preview.done":               "Preview sent.",
	}
}

func englishOnly(messages app.Messages) map[string]app.Messages {
	return map[string]app.Messages{app.LocaleEnglish: messages}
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
	built, err := discord.NewCommands(applicationID, app.LocaleEnglish, englishOnly(messages), client, client, commands...)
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

func callBy(subcommand string, administrator bool) discord.Call {
	return discord.Call{
		InteractionID: interactionID,
		Token:         interactionTok,
		Subcommand:    subcommand,
		Administrator: administrator,
	}
}

func TestACommandIsRoutedByNameAndRepliesFromTheBundle(t *testing.T) {
	h := newCommandHarness(t, commandMessages(), nil)

	if err := h.commands.Handle(t.Context(), callBy("preview", true)); err != nil {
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

	if err := h.commands.Handle(t.Context(), callBy("setup", true)); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	want := "Created 3 tags: {created} (3 again {missing})"
	if got := h.recorder.replyText(t); got != want {
		t.Fatalf("reply = %q, want %q", got, want)
	}
}

func TestAMemberWithoutTheAdministratorPermissionIsRefusedAndNothingRuns(t *testing.T) {
	h := newCommandHarness(t, commandMessages(), nil)

	if err := h.commands.Handle(t.Context(), callBy("setup", false)); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if len(h.ran) != 0 {
		t.Fatalf("ran %v, want nothing", h.ran)
	}
	if got := h.recorder.replyText(t); got != "Only administrators can use this command." {
		t.Fatalf("reply = %q, want the refusal from the bundle", got)
	}
}

func TestAnAdministratorRunsTheCommand(t *testing.T) {
	h := newCommandHarness(t, commandMessages(), nil)

	if err := h.commands.Handle(t.Context(), callBy("setup", true)); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if !slices.Equal(h.ran, []string{"setup"}) {
		t.Fatalf("ran %v, want setup", h.ran)
	}
}

func TestAnUnknownSubcommandRepliesUnknown(t *testing.T) {
	h := newCommandHarness(t, commandMessages(), nil)

	if err := h.commands.Handle(t.Context(), callBy("nope", true)); err != nil {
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

	err := h.commands.Handle(t.Context(), callBy("setup", true))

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

	err := h.commands.Handle(t.Context(), callBy("setup", true))

	if !errors.Is(err, app.ErrMissingMessage) {
		t.Fatalf("error = %v, want ErrMissingMessage", err)
	}
	if got := h.recorder.replyText(t); got != "The command failed." {
		t.Fatalf("reply = %q, want the failure text", got)
	}
}

func TestTheDeferredResponseIsSentBeforeTheHandlerFinishesAndTheResultReplacesIt(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	handlers := map[string]discord.Handler{
		"setup": func(context.Context, discord.Call) (discord.Reply, error) {
			close(started)
			<-release
			return discord.Reply{Key: "command.setup.done"}, nil
		},
	}
	h := newCommandHarness(t, commandMessages(), handlers)
	done := make(chan error, 1)

	go func() { done <- h.commands.Handle(t.Context(), callBy("setup", true)) }()
	<-started

	callbacks := h.recorder.replies()
	if len(callbacks) != 1 || callbacks[0]["type"] != callbackDeferredMessage {
		t.Fatalf("callbacks = %v, want one deferred response while the handler runs", callbacks)
	}
	if flags := callbacks[0]["data"].(map[string]any)["flags"]; flags != float64(64) {
		t.Fatalf("deferred flags = %v, want ephemeral (64)", flags)
	}
	if edits := h.recorder.edited(); len(edits) != 0 {
		t.Fatalf("edits = %v, want none before the handler finishes", edits)
	}

	close(release)
	if err := <-done; err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if got := h.recorder.replyText(t); got != "Tags are ready." {
		t.Fatalf("result = %q, want the bundle text in place of the deferral", got)
	}
}

func TestARefusalAndAnUnknownCommandReplyAtOnceWithoutDeferring(t *testing.T) {
	for name, call := range map[string]discord.Call{
		"refusal": callBy("setup", false),
		"unknown": callBy("nope", true),
	} {
		t.Run(name, func(t *testing.T) {
			h := newCommandHarness(t, commandMessages(), nil)

			if err := h.commands.Handle(t.Context(), call); err != nil {
				t.Fatalf("Handle: %v", err)
			}

			callbacks := h.recorder.replies()
			if len(callbacks) != 1 || callbacks[0]["type"] != callbackCreateMessage {
				t.Fatalf("callbacks = %v, want one direct reply", callbacks)
			}
			if flags := callbacks[0]["data"].(map[string]any)["flags"]; flags != float64(64) {
				t.Fatalf("flags = %v, want ephemeral (64)", flags)
			}
			if edits := h.recorder.edited(); len(edits) != 0 {
				t.Fatalf("edits = %v, want none", edits)
			}
		})
	}
}

func TestAFailedDeferralStopsTheCommandBeforeTheHandlerRuns(t *testing.T) {
	h := newCommandHarness(t, commandMessages(), nil)
	h.recorder.failCallbacks()

	err := h.commands.Handle(t.Context(), callBy("setup", true))

	if err == nil {
		t.Fatal("Handle succeeded, want the deferral failure")
	}
	if len(h.ran) != 0 {
		t.Fatalf("ran %v, want nothing", h.ran)
	}
}

func TestAFailingEditOfTheDeferredResponseIsReturned(t *testing.T) {
	h := newCommandHarness(t, commandMessages(), nil)
	h.recorder.failEdits()

	if err := h.commands.Handle(t.Context(), callBy("setup", true)); err == nil {
		t.Fatal("Handle succeeded, want the edit failure")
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
		"no root name":             {without(discord.MessageRootName), []discord.Command{{Name: "setup", Handler: handler}}, true},
		"no command name":          {without("command.name.vacant.setup"), []discord.Command{{Name: "setup", Handler: handler}}, true},
		"no command description":   {without("command.description.vacant.setup"), []discord.Command{{Name: "setup", Handler: handler}}, true},
		"empty name":               {commandMessages(), []discord.Command{{Name: "", Handler: handler}}, false},
		"duplicate name":           {commandMessages(), []discord.Command{{Name: "setup", Handler: handler}, {Name: "setup", Handler: handler}}, false},
		"no handler":               {commandMessages(), []discord.Command{{Name: "setup"}}, false},
		"no command at all":        {commandMessages(), nil, false},
		"name with an upper-case":  {commandMessages(), []discord.Command{{Name: "Setup", Handler: handler}}, false},
		"name with a space inside": {commandMessages(), []discord.Command{{Name: "set up", Handler: handler}}, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			built, err := discord.NewCommands(applicationID, app.LocaleEnglish, englishOnly(tc.messages), client, client, tc.commands...)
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
	bundles := englishOnly(commandMessages())
	if built, err := discord.NewCommands(applicationID, app.LocaleEnglish, bundles, nil, client, command); err == nil {
		t.Fatalf("no registrar: NewCommands = %v, want an error", built)
	}
	if built, err := discord.NewCommands(applicationID, app.LocaleEnglish, bundles, client, nil, command); err == nil {
		t.Fatalf("no responder: NewCommands = %v, want an error", built)
	}
	if built, err := discord.NewCommands(applicationID, app.LocalePortuguese, bundles, client, client, command); err == nil {
		t.Fatalf("no bundle for the locale: NewCommands = %v, want an error", built)
	}
}

func TestTheLocaleBundlesHoldTheFrameworkMessages(t *testing.T) {
	keys := []string{
		discord.MessageRootName, discord.MessageRootDescription, discord.MessageRefused,
		discord.MessageUnknown, discord.MessageFailed,
		discord.MessageSetupDescription, discord.MessageSetupDone, discord.MessageSetupDoneExtra,
		discord.MessageSetupMissing, discord.MessageSetupTooMany, discord.MessageSetupNotForum,
		discord.MessageSetupForumRefused, discord.MessageSetupOtherGuild, discord.MessageSetupNeeded,
		discord.MessageSetupReasonCommunity, app.ForumNameKey,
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
  "member": {"user": {"id": "42", "username": "dan", "discriminator": "0"}, "roles": ["900", "901"], "permissions": "8"},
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
	if !call.Administrator {
		t.Fatal("Administrator = false, want true for a member with the Administrator bit")
	}
}

func TestOnlyTheAdministratorBitMakesACallAdministrative(t *testing.T) {
	cases := map[string]struct {
		permissions string
		want        bool
	}{
		"administrator bit alone":    {"8", true},
		"all permissions (owner)":    {"2251799813685247", true},
		"roles but no administrator": {"1024", false},
		"no permission at all":       {"0", false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			payload := strings.Replace(interactionPayload, `"permissions": "8"`, `"permissions": "`+tc.permissions+`"`, 1)
			var event gateway.EventInteractionCreate
			if err := json.Unmarshal([]byte(payload), &event); err != nil {
				t.Fatalf("decode the event: %v", err)
			}

			call, ok := discord.CallFromEvent(event)

			if !ok || call.Administrator != tc.want {
				t.Fatalf("CallFromEvent = %+v, %v; want Administrator %v", call, ok, tc.want)
			}
		})
	}
}

func TestACallWithNoMemberIsNotAdministrative(t *testing.T) {
	payload := strings.Replace(interactionPayload, `"member"`, `"user"`, 1)
	payload = strings.Replace(payload, `, "roles": ["900", "901"], "permissions": "8"`, "", 1)
	var event gateway.EventInteractionCreate
	if err := json.Unmarshal([]byte(payload), &event); err != nil {
		t.Fatalf("decode the event: %v", err)
	}

	call, ok := discord.CallFromEvent(event)

	if !ok || call.Administrator {
		t.Fatalf("CallFromEvent = %+v, %v; want a call that is not administrative", call, ok)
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

func interactionWithRootAndIntOption(t *testing.T, root, sub, optName string, optVal int) gateway.EventInteractionCreate {
	t.Helper()
	payload := fmt.Sprintf(`{
	  "id": "%d", "application_id": "%d", "type": 2, "token": "%s",
	  "version": 1, "guild_id": "1", "channel_id": "2", "locale": "en-US",
	  "member": {"user": {"id": "42", "username": "dan", "discriminator": "0"}, "roles": [], "permissions": "0"},
	  "data": {"id": "600", "name": %q, "type": 1,
	           "options": [{"type": 1, "name": %q, "options": [{"type": 4, "name": %q, "value": %d}]}]}
	}`, interactionID, applicationID, interactionTok, root, sub, optName, optVal)
	var event gateway.EventInteractionCreate
	if err := json.Unmarshal([]byte(payload), &event); err != nil {
		t.Fatalf("decode event: %v", err)
	}
	return event
}

func TestCallFromEventAcceptsLocalizedRootsAndIntOptions(t *testing.T) {
	for _, tc := range []struct {
		root string
		sub  string
	}{
		{"vacant", "setup"},
		{"notify", "set"},
		{"notificar", "definir"},
		{"jobs", "search"},
		{"vagas", "buscar"},
	} {
		t.Run(tc.root, func(t *testing.T) {
			event := interactionWithRootAndIntOption(t, tc.root, tc.sub, "pagina", 3)

			call, ok := discord.CallFromEvent(event)

			if !ok || call.Root != tc.root || call.Subcommand != tc.sub || call.Options["pagina"] != "3" {
				t.Fatalf("CallFromEvent = %+v, %v", call, ok)
			}
		})
	}
}

func TestCallFromEventReadsBoolOptions(t *testing.T) {
	payload := fmt.Sprintf(`{
	  "id": "%d", "application_id": "%d", "type": 2, "token": "%s",
	  "version": 1, "guild_id": "1", "channel_id": "2", "locale": "en-US",
	  "member": {"user": {"id": "42", "username": "dan", "discriminator": "0"}, "roles": [], "permissions": "0"},
	  "data": {"id": "600", "name": "notificar", "type": 1,
	           "options": [{"type": 1, "name": "definir", "options": [{"type": 5, "name": "incluir_sem_stack", "value": false}]}]}
	}`, interactionID, applicationID, interactionTok)
	var event gateway.EventInteractionCreate
	if err := json.Unmarshal([]byte(payload), &event); err != nil {
		t.Fatalf("decode event: %v", err)
	}

	call, ok := discord.CallFromEvent(event)

	if !ok || call.Root != "notificar" || call.Subcommand != "definir" || call.Options["incluir_sem_stack"] != "false" {
		t.Fatalf("CallFromEvent = %+v, %v", call, ok)
	}
}

func TestComponentFromEventReadsStringSelectMenu(t *testing.T) {
	payload := fmt.Sprintf(`{
	  "id": "%d", "application_id": "%d", "type": 3, "token": "%s",
	  "version": 1, "guild_id": "1", "channel_id": "2", "locale": "en-US",
	  "member": {"user": {"id": "42", "username": "dan", "discriminator": "0"}, "roles": [], "permissions": "0"},
	  "data": {"component_type": 3, "custom_id": "notify:set:areas", "values": ["backend", "devops"]}
	}`, interactionID, applicationID, interactionTok)
	var event gateway.EventInteractionCreate
	if err := json.Unmarshal([]byte(payload), &event); err != nil {
		t.Fatalf("decode event: %v", err)
	}

	call, ok := discord.ComponentFromEvent(event)

	if !ok || call.CustomID != "notify:set:areas" || call.UserID != "42" || call.GuildID != "1" ||
		!slices.Equal(call.Values, []string{"backend", "devops"}) {
		t.Fatalf("ComponentFromEvent = %+v, %v", call, ok)
	}

	if other, ok := discord.ComponentFromEvent(gateway.EventReady{}); ok {
		t.Fatalf("ComponentFromEvent(ready) = %+v, want false", other)
	}
}

func TestCommandsMatchLocalizedRootNames(t *testing.T) {
	recorder := &discordRecorder{t: t}
	srv := testkit.NewServer(t, recorder)
	allBundles := bundles(t)
	store := testkit.NewFakeMemberFilterStore()
	notify, err := app.NewNotify(store, &fakeNotifySender{}, allBundles, testNotifyPolicy(t), nil)
	if err != nil {
		t.Fatalf("NewNotify: %v", err)
	}
	notifyCmds, err := discord.NewNotifyCommands(notify, allBundles)
	if err != nil {
		t.Fatalf("NewNotifyCommands: %v", err)
	}
	commands, err := discord.NewCommands(applicationID, app.LocalePortuguese, allBundles, clientFor(srv.URL), clientFor(srv.URL), notifyCmds...)
	if err != nil {
		t.Fatalf("NewCommands: %v", err)
	}

	payload := strings.Replace(interactionPayload, `"name": "vacant"`, `"name": "notificar"`, 1)
	payload = strings.Replace(payload, `"name": "setup"`, `"name": "limpar"`, 1)
	var event gateway.EventInteractionCreate
	if err := json.Unmarshal([]byte(payload), &event); err != nil {
		t.Fatalf("decode event: %v", err)
	}
	call, ok := discord.CallFromEvent(event)
	if !ok {
		t.Fatal("CallFromEvent(notificar) = false")
	}
	if err := commands.Handle(t.Context(), call); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if got := recorder.replyText(t); got != allBundles[app.LocalePortuguese][discord.MessageNotifyCleared] {
		t.Fatalf("reply = %q, want %q", got, allBundles[app.LocalePortuguese][discord.MessageNotifyCleared])
	}
}

func TestHandleComponentRepliesUnknownAndHandlesErrors(t *testing.T) {
	recorder := &discordRecorder{t: t}
	srv := testkit.NewServer(t, recorder)
	allBundles := bundles(t)
	boom := errors.New("boom")
	commands, err := discord.NewCommands(applicationID, app.LocaleEnglish, allBundles, clientFor(srv.URL), clientFor(srv.URL),
		discord.Command{
			Name:            "setup",
			ComponentPrefix: "test:",
			Handler: func(context.Context, discord.Call) (discord.Reply, error) {
				return discord.Reply{Key: discord.MessageSetupDone}, nil
			},
			ComponentHandler: func(context.Context, discord.ComponentCall) (discord.Reply, error) {
				return discord.Reply{}, boom
			},
		},
	)
	if err != nil {
		t.Fatalf("NewCommands: %v", err)
	}

	if err := commands.HandleComponent(t.Context(), discord.ComponentCall{
		InteractionID: interactionID, Token: interactionTok, CustomID: "other:id",
	}); err != nil {
		t.Fatalf("HandleComponent unknown: %v", err)
	}
	if got := recorder.replyText(t); got != allBundles[app.LocaleEnglish][discord.MessageUnknown] {
		t.Fatalf("unknown reply = %q", got)
	}

	err = commands.HandleComponent(t.Context(), discord.ComponentCall{
		InteractionID: interactionID, Token: interactionTok, CustomID: "test:x",
	})
	if !errors.Is(err, boom) {
		t.Fatalf("HandleComponent err = %v, want boom", err)
	}
	if got := recorder.edited()[0]["content"]; got != allBundles[app.LocaleEnglish][discord.MessageFailed] {
		t.Fatalf("failed reply = %q", got)
	}
}

func TestNewCommandsRejectsInvalidComponentConfig(t *testing.T) {
	client := clientFor("http://127.0.0.1:1")
	handler := func(context.Context, discord.Call) (discord.Reply, error) { return discord.Reply{}, nil }
	compHandler := func(context.Context, discord.ComponentCall) (discord.Reply, error) { return discord.Reply{}, nil }
	if cmds, err := discord.NewCommands(applicationID, app.LocaleEnglish, englishOnly(commandMessages()), client, client,
		discord.Command{Name: "setup", Handler: handler, ComponentPrefix: "p:"},
	); err == nil || cmds != nil {
		t.Fatalf("expected error when ComponentHandler is missing, got %v", cmds)
	}
	if cmds, err := discord.NewCommands(applicationID, app.LocaleEnglish, englishOnly(commandMessages()), client, client,
		discord.Command{Name: "setup", Handler: handler, ComponentPrefix: "p:", ComponentHandler: compHandler},
		discord.Command{Name: "preview", Handler: handler, ComponentPrefix: "p:", ComponentHandler: compHandler},
	); err == nil || cmds != nil {
		t.Fatalf("expected error for duplicate ComponentPrefix, got %v", cmds)
	}
}

func TestHandleAppendsExtraRepliesInTheBotLocale(t *testing.T) {
	messages := commandMessages()
	messages["command.setup.log_missing"] = "Missing: {permissions}."
	h := newCommandHarness(t, messages, map[string]discord.Handler{
		"setup": func(context.Context, discord.Call) (discord.Reply, error) {
			return discord.Reply{
				Key: discord.MessageSetupDone,
				Extra: []discord.Reply{
					{Key: "command.setup.log_missing", Values: map[string]string{"permissions": "ManageChannels"}},
				},
			}, nil
		},
	})

	if err := h.commands.Handle(t.Context(), discord.Call{
		InteractionID: interactionID, Token: interactionTok, Subcommand: "setup", Administrator: true,
	}); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if got, want := h.recorder.replyText(t), "Tags are ready.\nMissing: ManageChannels."; got != want {
		t.Fatalf("reply = %q, want %q", got, want)
	}
}

func TestHandleSendsEphemeralFollowupsAndHandlesErrors(t *testing.T) {
	messages := commandMessages()
	messages["command.setup.followup"] = "Followup {item}."
	h := newCommandHarness(t, messages, map[string]discord.Handler{
		"setup": func(context.Context, discord.Call) (discord.Reply, error) {
			return discord.Reply{
				Key: discord.MessageSetupDone,
				Followups: []discord.Reply{
					{Key: "command.setup.followup", Values: map[string]string{"item": "menu"}},
				},
			}, nil
		},
	})
	if err := h.commands.Handle(t.Context(), callBy("setup", true)); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if got := h.recorder.replyText(t); got != "Tags are ready." {
		t.Fatalf("reply = %q", got)
	}
	followups := h.recorder.sentFollowups()
	if len(followups) != 1 || followups[0]["content"] != "Followup menu." {
		t.Fatalf("followups = %+v", followups)
	}
	if flags, _ := followups[0]["flags"].(float64); int(flags)&64 == 0 {
		t.Fatalf("followup flags = %v, want ephemeral (64)", followups[0]["flags"])
	}

	hFail := newCommandHarness(t, messages, map[string]discord.Handler{
		"setup": func(context.Context, discord.Call) (discord.Reply, error) {
			return discord.Reply{
				Key:       discord.MessageSetupDone,
				Followups: []discord.Reply{{Key: "command.setup.followup", Values: map[string]string{"item": "menu"}}},
			}, nil
		},
	})
	hFail.recorder.failFollowups()
	if err := hFail.commands.Handle(t.Context(), callBy("setup", true)); err == nil {
		t.Fatal("expected followup error")
	}

	hBadKey := newCommandHarness(t, messages, map[string]discord.Handler{
		"setup": func(context.Context, discord.Call) (discord.Reply, error) {
			return discord.Reply{
				Key:       discord.MessageSetupDone,
				Followups: []discord.Reply{{Key: "command.setup.missing_key"}},
			}, nil
		},
	})
	if err := hBadKey.commands.Handle(t.Context(), callBy("setup", true)); !errors.Is(err, app.ErrMissingMessage) {
		t.Fatalf("err = %v, want ErrMissingMessage", err)
	}
	if got := hBadKey.recorder.replyText(t); got != "The command failed." {
		t.Fatalf("reply = %q, want failure text", got)
	}
}
