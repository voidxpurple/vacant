package discord_test

import (
	"maps"
	"strings"
	"testing"

	disgodiscord "github.com/disgoorg/disgo/discord"

	"vacant/internal/adapters/discord"
	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

func previewCommand(t *testing.T) discord.Command {
	t.Helper()
	return discord.NewPreviewCommand(app.NewPreviewPost(testkit.FixedRenderer(rendererForPreview(t))))
}

func rendererForPreview(t *testing.T) app.PostRenderer {
	t.Helper()
	messages := app.Messages{
		app.MessageRole:                   "Role",
		app.MessageCompany:                "Company",
		app.MessageLevel:                  "Level",
		app.MessageArea:                   "Area",
		app.MessageContract:               "Contract",
		app.MessageWorkModel:              "Work model",
		app.MessageSalary:                 "Salary",
		app.MessageLocation:               "Location",
		app.MessageLanguage:               "Posting language",
		app.MessageStack:                  "Stack",
		app.MessagePublished:              "Published",
		app.MessageApplyLink:              "Apply link",
		app.MessageSource:                 "Source",
		app.MessageSummary:                "Summary",
		app.MessageLanguageWarning:        "Warning: {languages}",
		app.MessageAbroadWarning:          "Outside Brazil: confirm visa or relocation.",
		app.MessageTitleWorldwide:         "Worldwide",
		app.MessagePostUnknown:            "Not informed",
		app.MessageSalaryNone:             "Not informed",
		app.MessageTitleClosed:            "[Closed]",
		app.MessageNoticeGone:             "This job is no longer available.",
		app.MessageDateFormat:             "01/02/2006",
		app.MessageLocale:                 "en",
		app.PeriodKey(domain.PeriodHour):  "Hour",
		app.PeriodKey(domain.PeriodMonth): "Month",
		app.PeriodKey(domain.PeriodYear):  "Year",
	}
	maps.Copy(messages, testkit.TagMessages())
	for _, level := range domain.Levels() {
		messages["role.level."+string(level)] = "L-" + string(level)
	}
	renderer, err := app.NewPostRenderer(messages)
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
	if reply.Values["title"] != "[PT · BR] L-senior · T-backend · Java, Go | Acme" {
		t.Fatalf("title = %q, want the sample title", reply.Values["title"])
	}
	if reply.Values["tags"] != "T-backend, T-remote, T-employee" {
		t.Fatalf("tags = %q, want the sample tags", reply.Values["tags"])
	}
	if !strings.HasPrefix(reply.Values["body"], "Role: Backend Developer\nCompany: Acme\n\nLevel: L-senior\n") {
		t.Fatalf("body = %q, want the sample body", reply.Values["body"])
	}
}

func previewHarness(t *testing.T) *commandHarness {
	t.Helper()
	messages := commandMessages()
	messages[discord.MessagePreviewDone] = "Preview only.\n{title}\nTags: {tags}\n{body}"
	messages["command.description.vacant.preview"] = "Preview a sample post"
	h := &commandHarness{recorder: &discordRecorder{t: t}}
	srv := testkit.NewServer(t, h.recorder)
	client := clientFor(srv.URL)
	built, err := discord.NewCommands(applicationID, app.LocaleEnglish, englishOnly(messages), client, client, previewCommand(t))
	if err != nil {
		t.Fatalf("NewCommands: %v", err)
	}
	h.commands = built
	return h
}

func TestAMaintainerGetsOneEphemeralPreviewAndNothingElseHappens(t *testing.T) {
	h := previewHarness(t)

	if err := h.commands.Handle(t.Context(), callBy("preview", true)); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	text := h.recorder.replyText(t)
	for _, want := range []string{"Preview only.", "[PT · BR] L-senior · T-backend · Java, Go | Acme", "Tags: T-backend, T-remote, T-employee", "[Apply link](https://jobs.example/sample/apply)"} {
		if !strings.Contains(text, want) {
			t.Errorf("reply %q does not contain %q", text, want)
		}
	}
	if flags := h.recorder.replies()[0]["data"].(map[string]any)["flags"]; flags != float64(64) {
		t.Fatalf("flags = %v, want ephemeral (64)", flags)
	}
	shown := h.recorder.edited()[0]
	if _, found := shown["content"]; found || shown["flags"] != float64(disgodiscord.MessageFlagIsComponentsV2) {
		t.Fatalf("preview = %v, want a Components V2 message like the forum post", shown)
	}
}

func TestAMemberWithoutTheRoleIsRefusedTheSamplePreview(t *testing.T) {
	h := previewHarness(t)

	if err := h.commands.Handle(t.Context(), callBy("preview", false)); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if got := h.recorder.replyText(t); got != "Only administrators can use this command." {
		t.Fatalf("reply = %q, want the refusal from the bundle", got)
	}
}
