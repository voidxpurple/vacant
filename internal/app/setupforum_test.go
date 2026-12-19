package app_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"vacant/internal/app"
	"vacant/internal/testkit"
)

const (
	guildOne  = "100"
	guildTwo  = "200"
	forumOne  = "11"
	forumTwo  = "22"
	forumMiss = "33"
)

type setupHarness struct {
	store  *testkit.FakeSetupRecords
	opener *testkit.FakeForumOpener
	forum  *testkit.FakeTagForum
	setup  *app.SetupForum
}

func newSetupHarness(t *testing.T, tags ...string) *setupHarness {
	t.Helper()
	h := &setupHarness{
		store:  testkit.NewFakeSetupRecords(),
		opener: testkit.NewFakeForumOpener(),
		forum:  testkit.NewFakeTagForum(tags...),
	}
	h.opener.Add(forumOne, testkit.NewFakeForumInspector(), h.forum)
	bundles := map[string]app.Messages{
		app.LocaleEnglish:    testkit.TagMessages(),
		app.LocalePortuguese: testkit.PrefixedTagMessages("pt-"),
	}
	setup, err := app.NewSetupForum(h.store, h.opener, bundles, testkit.TagEmoji(t))
	if err != nil {
		t.Fatalf("NewSetupForum: %v", err)
	}
	h.setup = setup
	return h
}

func (h *setupHarness) record(t *testing.T) (app.SetupRecord, bool) {
	t.Helper()
	record, found, err := h.store.ReadSetup(t.Context())
	if err != nil {
		t.Fatalf("ReadSetup: %v", err)
	}
	return record, found
}

func (h *setupHarness) recorded(t *testing.T) app.SetupRecord {
	t.Helper()
	record, found := h.record(t)
	if !found {
		return app.SetupRecord{}
	}
	return record
}

func (h *setupHarness) hasRecord(t *testing.T) bool {
	t.Helper()
	record, found := h.record(t)
	return found && record.GuildID != ""
}

func (h *setupHarness) mustRun(t *testing.T, request app.SetupRequest) {
	t.Helper()
	report, err := h.setup.Run(t.Context(), request)
	if err != nil {
		t.Fatalf("Run = %+v, %v", report, err)
	}
}

func (h *setupHarness) fails(t *testing.T, request app.SetupRequest) error {
	t.Helper()
	report, err := h.setup.Run(t.Context(), request)
	if len(report.Tags.Created) != 0 || len(report.Missing) != 0 {
		t.Fatalf("a failed run reported %+v", report)
	}
	if err != nil {
		return fmt.Errorf("run setup: %w", err)
	}
	return nil
}

func TestNewSetupForumNeedsATagBundleForEachLocale(t *testing.T) {
	bundles := map[string]app.Messages{app.LocaleEnglish: {}}

	setup, err := app.NewSetupForum(testkit.NewFakeSetupRecords(), testkit.NewFakeForumOpener(), bundles, testkit.TagEmoji(t))

	if !errors.Is(err, app.ErrMissingMessage) || setup != nil {
		t.Fatalf("NewSetupForum = %v, %v; want ErrMissingMessage", setup, err)
	}
}

func TestSetupForumWithAGivenForumCreatesTheTagsAndRecordsTheChoice(t *testing.T) {
	h := newSetupHarness(t)

	report, err := h.setup.Run(t.Context(), app.SetupRequest{GuildID: guildOne, ForumID: forumOne})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if len(report.Tags.Created) != 20 || len(h.forum.TagNames()) != 20 {
		t.Fatalf("created %d, forum has %d, want 20 and 20", len(report.Tags.Created), len(h.forum.TagNames()))
	}
	record, found := h.record(t)
	want := app.SetupRecord{GuildID: guildOne, ForumID: forumOne, Locale: app.LocaleEnglish}
	if !found || record != want {
		t.Fatalf("record = %+v, %v; want %+v", record, found, want)
	}
}

func TestSetupForumCreatesTheTagsInTheLocaleGivenOnTheFirstSetup(t *testing.T) {
	h := newSetupHarness(t)

	h.mustRun(t, app.SetupRequest{GuildID: guildOne, ForumID: forumOne, Locale: app.LocalePortuguese})

	if !slices.Contains(h.forum.TagNames(), "pt-"+testkit.TagName("backend")) {
		t.Fatalf("tags = %v, want the pt-BR names", h.forum.TagNames())
	}
	if record := h.recorded(t); record.Locale != app.LocalePortuguese {
		t.Fatalf("record locale = %q, want pt-BR", record.Locale)
	}
}

func TestSetupForumWithARecordAndNoOptionKeepsTheRecordedForumAndLocale(t *testing.T) {
	h := newSetupHarness(t)
	h.mustRun(t, app.SetupRequest{GuildID: guildOne, ForumID: forumOne, Locale: app.LocalePortuguese})

	report, err := h.setup.Run(t.Context(), app.SetupRequest{GuildID: guildOne})
	if err != nil {
		t.Fatalf("second Run: %v", err)
	}

	if len(report.Tags.Created) != 0 || h.forum.AddCalls() != 1 || len(h.forum.TagNames()) != 20 {
		t.Fatalf("second run created %v with %d adds, want nothing new", report.Tags.Created, h.forum.AddCalls())
	}
	record := h.recorded(t)
	want := app.SetupRecord{GuildID: guildOne, ForumID: forumOne, Locale: app.LocalePortuguese}
	if record != want {
		t.Fatalf("record = %+v, want %+v", record, want)
	}
}

func TestSetupForumWithAForumGivenReplacesTheRecordedForum(t *testing.T) {
	h := newSetupHarness(t)
	second := testkit.NewFakeTagForum()
	h.opener.Add(forumTwo, testkit.NewFakeForumInspector(), second)
	h.mustRun(t, app.SetupRequest{GuildID: guildOne, ForumID: forumOne})

	h.mustRun(t, app.SetupRequest{GuildID: guildOne, ForumID: forumTwo})

	if record := h.recorded(t); record.ForumID != forumTwo || len(second.TagNames()) != 20 {
		t.Fatalf("record = %+v and %d tags in the new forum, want it to hold the new forum", record, len(second.TagNames()))
	}
}

func TestSetupForumWithNoForumAndNoRecordRecordsNothing(t *testing.T) {
	h := newSetupHarness(t)

	report, err := h.setup.Run(t.Context(), app.SetupRequest{GuildID: guildOne})

	if !errors.Is(err, app.ErrNoForum) || len(report.Tags.Created) != 0 {
		t.Fatalf("Run = %+v, %v; want ErrNoForum", report, err)
	}
	if h.hasRecord(t) || len(h.opener.Opened()) != 0 {
		t.Fatalf("setup recorded or opened a forum: %v", h.opener.Opened())
	}
}

func TestSetupForumInAnotherGuildChangesNothing(t *testing.T) {
	h := newSetupHarness(t)
	other := testkit.NewFakeTagForum()
	h.opener.Add(forumTwo, testkit.NewFakeForumInspector(), other)
	h.mustRun(t, app.SetupRequest{GuildID: guildOne, ForumID: forumOne})

	err := h.fails(t, app.SetupRequest{GuildID: guildTwo, ForumID: forumTwo, Locale: app.LocalePortuguese})

	if !errors.Is(err, app.ErrOtherGuild) {
		t.Fatalf("Run error = %v, want ErrOtherGuild", err)
	}
	record := h.recorded(t)
	want := app.SetupRecord{GuildID: guildOne, ForumID: forumOne, Locale: app.LocaleEnglish}
	if record != want || len(other.TagNames()) != 0 || other.AddCalls() != 0 {
		t.Fatalf("record = %+v and %v tags in the other forum, want no change", record, other.TagNames())
	}
}

func TestSetupForumListsEveryMissingPermissionAndRecordsNothing(t *testing.T) {
	h := newSetupHarness(t)
	h.opener.Add(forumOne, testkit.NewFakeForumInspector("ManageChannels", "ViewChannel"), h.forum)

	report, err := h.setup.Run(t.Context(), app.SetupRequest{GuildID: guildOne, ForumID: forumOne})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if !slices.Equal(report.Missing, []string{"ManageChannels", "ViewChannel"}) {
		t.Fatalf("missing = %v, want both permissions", report.Missing)
	}
	if h.hasRecord(t) || h.forum.AddCalls() != 0 {
		t.Fatalf("setup recorded or added tags after a failed check")
	}
}

func TestSetupForumNamesTheExtraTagsAndRecordsNothing(t *testing.T) {
	h := newSetupHarness(t, "legacy")

	err := h.fails(t, app.SetupRequest{GuildID: guildOne, ForumID: forumOne})

	var tooMany *app.TooManyTagsError
	if !errors.As(err, &tooMany) || !slices.Equal(tooMany.Extra, []string{"legacy"}) {
		t.Fatalf("Run error = %v, want a TooManyTagsError naming legacy", err)
	}
	if h.hasRecord(t) || h.forum.AddCalls() != 0 {
		t.Fatalf("setup recorded or added tags after a failed check")
	}
}

func TestSetupForumNamesTheCLTAndPJTagsOfAnOldForum(t *testing.T) {
	h := newSetupHarness(t, tagsBeforeTheContractTypesChanged()...)

	err := h.fails(t, app.SetupRequest{GuildID: guildOne, ForumID: forumOne})

	var tooMany *app.TooManyTagsError
	if !errors.As(err, &tooMany) || !slices.Equal(tooMany.Extra, []string{"CLT", "PJ"}) {
		t.Fatalf("Run error = %v, want a TooManyTagsError naming CLT and PJ", err)
	}
	if h.forum.AddCalls() != 0 || len(h.forum.TagNames()) != 19 {
		t.Fatalf("setup changed the forum: %v", h.forum.TagNames())
	}
}

func TestSetupForumReportsAnInspectionFailureAndRecordsNothing(t *testing.T) {
	boom := errors.New("boom")
	h := newSetupHarness(t)
	failing := testkit.NewFakeForumInspector()
	failing.FailWith(boom)
	h.opener.Add(forumOne, failing, h.forum)

	err := h.fails(t, app.SetupRequest{GuildID: guildOne, ForumID: forumOne})

	if !errors.Is(err, boom) {
		t.Fatalf("Run error = %v, want the inspection failure", err)
	}
	if h.hasRecord(t) {
		t.Fatal("setup recorded after a failed inspection")
	}
}

func TestSetupForumReportsAFailureToOpenTheForum(t *testing.T) {
	h := newSetupHarness(t)

	err := h.fails(t, app.SetupRequest{GuildID: guildOne, ForumID: forumMiss})

	if err == nil {
		t.Fatal("Run succeeded for a forum that cannot be opened")
	}
	if h.hasRecord(t) {
		t.Fatal("setup recorded a forum that cannot be opened")
	}
}

func TestSetupForumRefusesAnUnknownLocaleAndChangesNothing(t *testing.T) {
	h := newSetupHarness(t)

	err := h.fails(t, app.SetupRequest{GuildID: guildOne, ForumID: forumOne, Locale: "fr"})

	if !errors.Is(err, app.ErrInvalidSetupRecord) {
		t.Fatalf("Run error = %v, want ErrInvalidSetupRecord", err)
	}
	if h.forum.AddCalls() != 0 {
		t.Fatal("setup changed the forum for an unknown locale")
	}
}

func TestSetupForumReportsAStoreFailure(t *testing.T) {
	boom := errors.New("boom")
	h := newSetupHarness(t)
	h.store.FailWith(boom)

	err := h.fails(t, app.SetupRequest{GuildID: guildOne, ForumID: forumOne})

	if !errors.Is(err, boom) {
		t.Fatalf("Run error = %v, want the store failure", err)
	}
}
