package discord_test

import (
	"strings"
	"testing"

	"vacant/internal/adapters/discord"
	"vacant/internal/app"
	"vacant/internal/testkit"
)

func previewCommand(t *testing.T) discord.Command {
	t.Helper()
	return discord.NewPreviewCommand(app.NewPreviewPost(rendererForPreview(t)))
}

func rendererForPreview(t *testing.T) app.PostRenderer {
	t.Helper()
	renderer, err := app.NewPostRenderer(app.Messages{
		app.MessageCompany:         "Company",
		app.MessageLevel:           "Level",
		app.MessageArea:            "Area",
		app.MessageContract:        "Contract",
		app.MessageWorkModel:       "Work model",
		app.MessageSalary:          "Salary",
		app.MessageCountryLanguage: "Country and language",
		app.MessageStack:           "Stack",
		app.MessageSourceDate:      "Source and date",
		app.MessageApplyLink:       "Apply link",
		app.MessageSummary:         "Summary",
		app.MessageLanguageWarning: "Warning: {languages}",
	})
	if err != nil {
		t.Fatalf("NewPostRenderer: %v", err)
	}
	return renderer
}

func TestPreviewCommandIsNamedPreview(t *testing.T) {
	command := previewCommand(t)

	if command.Name != "preview" || command.Handler == nil {
		t.Fatalf("command = %+v, want preview with a handler", command)
	}
}

func TestPreviewCommandRepliesWithTheTitleBodyAndTagsOfTheSample(t *testing.T) {
	reply, err := previewCommand(t).Handler(t.Context(), discord.Call{})
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}

	if reply.Key != discord.MessagePreviewDone {
		t.Fatalf("reply key = %q, want %q", reply.Key, discord.MessagePreviewDone)
	}
	if reply.Values["title"] != "[senior] backend · Java, Go — Acme" {
		t.Fatalf("title = %q, want the sample title", reply.Values["title"])
	}
	if reply.Values["tags"] != "backend, remote, CLT" {
		t.Fatalf("tags = %q, want the sample tags", reply.Values["tags"])
	}
	if !strings.HasPrefix(reply.Values["body"], "Company: Acme\n") {
		t.Fatalf("body = %q, want the sample body", reply.Values["body"])
	}
}

func previewHarness(t *testing.T) *commandHarness {
	t.Helper()
	messages := commandMessages()
	messages[discord.MessagePreviewDone] = "Preview only.\n{title}\nTags: {tags}\n{body}"
	messages[discord.MessagePreviewDescription] = "Preview a sample post"
	h := &commandHarness{recorder: &discordRecorder{t: t}}
	srv := testkit.NewServer(t, h.recorder)
	client := clientFor(srv.URL)
	built, err := discord.NewCommands(applicationID, maintainerRole, messages, client, client, previewCommand(t))
	if err != nil {
		t.Fatalf("NewCommands: %v", err)
	}
	h.commands = built
	return h
}

func TestAMaintainerGetsOneEphemeralPreviewAndNothingElseHappens(t *testing.T) {
	h := previewHarness(t)

	if err := h.commands.Handle(t.Context(), callBy("preview", maintainerRole)); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	text := h.recorder.replyText(t)
	for _, want := range []string{"Preview only.", "[senior] backend · Java, Go — Acme", "Tags: backend, remote, CLT", "Apply link: https://jobs.example/sample/apply"} {
		if !strings.Contains(text, want) {
			t.Errorf("reply %q does not contain %q", text, want)
		}
	}
	if flags := h.recorder.replies()[0]["data"].(map[string]any)["flags"]; flags != float64(64) {
		t.Fatalf("flags = %v, want ephemeral (64)", flags)
	}
}

func TestAMemberWithoutTheRoleIsRefusedTheSamplePreview(t *testing.T) {
	h := previewHarness(t)

	if err := h.commands.Handle(t.Context(), callBy("preview", otherRole)); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if got := h.recorder.replyText(t); got != "Only maintainers can use this command." {
		t.Fatalf("reply = %q, want the refusal from the bundle", got)
	}
}
