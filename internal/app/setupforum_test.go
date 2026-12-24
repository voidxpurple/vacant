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
	store   *testkit.FakeSetupRecords
	opener  *testkit.FakeForumOpener
	creator *testkit.FakeForumCreator
	forum   *testkit.FakeTagForum
	setup   *app.SetupForum
}

const (
	forumNameEnglish    = "jobs"
	forumNamePortuguese = "vagas"
	createdForum        = "77"
)

func newSetupHarness(t *testing.T, tags ...string) *setupHarness {
	t.Helper()
	h := &setupHarness{
		store:  testkit.NewFakeSetupRecords(),
		opener: testkit.NewFakeForumOpener(),
		forum:  testkit.NewFakeTagForum(tags...),
	}
	h.opener.Add(forumOne, testkit.NewFakeForumInspector(), h.forum)
	h.creator = testkit.NewFakeForumCreator(h.opener, createdForum)
	english := testkit.TagMessages()
	english[app.ForumNameKey] = forumNameEnglish
	english[app.LogForumNameKey] = "vacant-log"
	portuguese := testkit.PrefixedTagMessages("pt-")
	portuguese[app.ForumNameKey] = forumNamePortuguese
	portuguese[app.LogForumNameKey] = "log-vacant"
	bundles := map[string]app.Messages{app.LocaleEnglish: english, app.LocalePortuguese: portuguese}
	setup, err := app.NewSetupForum(h.store, h.opener, h.creator, bundles, testkit.TagEmoji(t))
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

	setup, err := app.NewSetupForum(testkit.NewFakeSetupRecords(), testkit.NewFakeForumOpener(), testkit.NewFakeForumCreator(nil, createdForum), bundles, testkit.TagEmoji(t))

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

func TestSetupForumWithNoForumAndNoRecordCreatesTheForumAndRecordsIt(t *testing.T) {
	h := newSetupHarness(t)

	report, err := h.setup.Run(t.Context(), app.SetupRequest{GuildID: guildOne})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	want := []testkit.CreatedForum{{GuildID: guildOne, Name: forumNameEnglish}}
	if got := h.creator.Created(); !slices.Equal(got, want) {
		t.Fatalf("created forums = %v, want %v", got, want)
	}
	if len(report.Tags.Created) != 20 {
		t.Fatalf("created %d tags in the new forum, want 20", len(report.Tags.Created))
	}
	record := h.recorded(t)
	if record != (app.SetupRecord{GuildID: guildOne, ForumID: createdForum, Locale: app.LocaleEnglish}) {
		t.Fatalf("record = %+v, want the created forum", record)
	}
}

func TestSetupForumNamesTheNewForumByTheChosenLocale(t *testing.T) {
	h := newSetupHarness(t)

	h.mustRun(t, app.SetupRequest{GuildID: guildOne, Locale: app.LocalePortuguese})

	want := []testkit.CreatedForum{{GuildID: guildOne, Name: forumNamePortuguese}}
	if got := h.creator.Created(); !slices.Equal(got, want) {
		t.Fatalf("created forums = %v, want %v", got, want)
	}
}

func TestSetupForumWithAForumGivenCreatesNoForum(t *testing.T) {
	h := newSetupHarness(t)

	h.mustRun(t, app.SetupRequest{GuildID: guildOne, ForumID: forumOne})

	if got := h.creator.Created(); len(got) != 0 {
		t.Fatalf("created forums = %v, want none", got)
	}
}

func TestSetupForumWithARecordCreatesNoForum(t *testing.T) {
	h := newSetupHarness(t)
	h.mustRun(t, app.SetupRequest{GuildID: guildOne, ForumID: forumOne})

	h.mustRun(t, app.SetupRequest{GuildID: guildOne})

	if got := h.creator.Created(); len(got) != 0 {
		t.Fatalf("created forums = %v, want none", got)
	}
}

func TestSetupForumWhenDiscordRefusesTheForumRecordsNothing(t *testing.T) {
	refusals := map[string]*app.ForumRefusedError{
		"missing permission": {Code: 50013, Message: "Missing Permissions"},
		"not a community":    {NotCommunity: true},
	}
	for name, refusal := range refusals {
		t.Run(name, func(t *testing.T) {
			h := newSetupHarness(t)
			h.creator.FailWith(refusal)

			err := h.fails(t, app.SetupRequest{GuildID: guildOne})

			var got *app.ForumRefusedError
			if !errors.As(err, &got) || *got != *refusal {
				t.Fatalf("Run error = %v, want %v", err, refusal)
			}
			if h.hasRecord(t) || len(h.forum.TagNames()) != 0 {
				t.Fatal("setup recorded or tagged a forum after the refusal")
			}
		})
	}
}

func TestSetupForumNeedsTheForumNameInTheBundle(t *testing.T) {
	h := newSetupHarness(t)
	bundles := map[string]app.Messages{app.LocaleEnglish: testkit.TagMessages()}
	setup, err := app.NewSetupForum(h.store, h.opener, h.creator, bundles, testkit.TagEmoji(t))
	if err != nil {
		t.Fatalf("NewSetupForum: %v", err)
	}

	report, err := setup.Run(t.Context(), app.SetupRequest{GuildID: guildOne})

	if !errors.Is(err, app.ErrMissingMessage) || len(h.creator.Created()) != 0 || h.hasRecord(t) ||
		len(report.Tags.Created) != 0 {
		t.Fatalf("Run = %+v, %v, created %v; want ErrMissingMessage and nothing created",
			report, err, h.creator.Created())
	}
}

func TestSetupForumReportsAFailureToCreateTheForum(t *testing.T) {
	h := newSetupHarness(t)
	h.creator.FailWith(errors.New("boom"))

	err := h.fails(t, app.SetupRequest{GuildID: guildOne})

	var refused *app.ForumRefusedError
	if err == nil || errors.As(err, &refused) || h.hasRecord(t) {
		t.Fatalf("Run error = %v, want a plain failure and no record", err)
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

func TestSetupForumRenamesTheDevOpsTagAndNamesTheTagsThatTakeTheSlotsOfDataAndAI(t *testing.T) {
	old := append(tagsOfTheOldAreaCatalog(),
		testkit.TagName("employee"), testkit.TagName("contractor"), testkit.TagName("internship"))
	h := newSetupHarness(t, old...)

	err := h.fails(t, app.SetupRequest{GuildID: guildOne, ForumID: forumOne})

	var tooMany *app.TooManyTagsError
	want := []string{testkit.TagName("cloud"), testkit.TagName("infra-sre")}
	if !errors.As(err, &tooMany) || !slices.Equal(tooMany.Extra, want) {
		t.Fatalf("Run error = %v, want a TooManyTagsError naming %v", err, want)
	}
	if h.forum.AddCalls() != 0 || !slices.Contains(h.forum.TagNames(), testkit.TagName("operations")) ||
		slices.Contains(h.forum.TagNames(), testkit.TagName("devops")) {
		t.Fatalf("forum tags = %v after %d adds, want devops renamed and nothing created",
			h.forum.TagNames(), h.forum.AddCalls())
	}

	kept := slices.DeleteFunc(h.forum.TagNames(), func(name string) bool { return slices.Contains(want, name) })
	removed := newSetupHarness(t, kept...)

	removed.mustRun(t, app.SetupRequest{GuildID: guildOne, ForumID: forumOne})

	names := removed.forum.TagNames()
	if len(names) != 20 || !slices.Contains(names, testkit.TagName("data")) || !slices.Contains(names, testkit.TagName("ai")) {
		t.Fatalf("forum tags = %v, want 20 with data and ai", names)
	}
}

func TestSetupForumNamesEveryTagLeftFromTheNineteenTagForum(t *testing.T) {
	h := newSetupHarness(t, append(tagsOfTheOldAreaCatalog(), "CLT", "PJ")...)

	err := h.fails(t, app.SetupRequest{GuildID: guildOne, ForumID: forumOne})

	var tooMany *app.TooManyTagsError
	want := []string{testkit.TagName("cloud"), testkit.TagName("infra-sre"), "CLT", "PJ"}
	if !errors.As(err, &tooMany) || !slices.Equal(tooMany.Extra, want) {
		t.Fatalf("Run error = %v, want a TooManyTagsError naming %v", err, want)
	}
	if h.forum.AddCalls() != 0 || len(h.forum.TagNames()) != 19 {
		t.Fatalf("setup added or deleted tags: %v", h.forum.TagNames())
	}
}

func TestSetupForumRenamesTheDevOpsTagBeforeItRenamesForANewLocale(t *testing.T) {
	h := newSetupHarness(t)
	tags := portugueseTags(t, "pt-"+testkit.TagName("operations"))
	tags = slices.DeleteFunc(tags, func(tag app.ForumTag) bool { return tag.Name == "pt-"+testkit.TagName("ai") })
	tags = append(tags, app.ForumTag{Name: "pt-" + testkit.TagName("devops"), Emoji: "x", HasEmoji: true})
	h.recordPortuguese(t, tags...)

	report, err := h.setup.Run(t.Context(), app.SetupRequest{GuildID: guildOne, Locale: app.LocaleEnglish})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if !slices.Equal(report.Tags.Created, []string{testkit.TagName("ai")}) || len(h.forum.TagNames()) != 20 {
		t.Fatalf("created %v, forum has %v; want only ai and 20", report.Tags.Created, h.forum.TagNames())
	}
	want := app.ForumTag{Name: testkit.TagName("operations"), Emoji: "x", HasEmoji: true}
	if !slices.Contains(h.forum.ForumTags(), want) {
		t.Fatalf("tags = %v, want %+v", h.forum.ForumTags(), want)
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

func portugueseTags(t *testing.T, skip string) []app.ForumTag {
	t.Helper()
	var tags []app.ForumTag
	for _, tag := range mustTagNames(t, testkit.PrefixedTagMessages("pt-")).Tags(testkit.TagEmoji(t)) {
		if tag.Name == skip {
			continue
		}
		tag.HasEmoji = true
		tags = append(tags, tag)
	}
	return tags
}

func mustTagNames(t *testing.T, messages app.Messages) app.TagNames {
	t.Helper()
	names, err := app.NewTagNames(messages)
	if err != nil {
		t.Fatalf("NewTagNames: %v", err)
	}
	return names
}

func (h *setupHarness) recordPortuguese(t *testing.T, tags ...app.ForumTag) {
	t.Helper()
	h.forum = testkit.NewFakeTagForumWith(tags...)
	h.opener.Add(forumOne, testkit.NewFakeForumInspector(), h.forum)
	record, err := app.NewSetupRecord(guildOne, forumOne, app.LocalePortuguese)
	if err != nil {
		t.Fatalf("NewSetupRecord: %v", err)
	}
	if err := h.store.WriteSetup(t.Context(), record); err != nil {
		t.Fatalf("WriteSetup: %v", err)
	}
}

func TestSetupForumRenamesTheTagsWhenTheLocaleChanges(t *testing.T) {
	h := newSetupHarness(t)
	before := portugueseTags(t, "")
	h.recordPortuguese(t, before...)

	report, err := h.setup.Run(t.Context(), app.SetupRequest{GuildID: guildOne, Locale: app.LocaleEnglish})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	after := h.forum.ForumTags()
	if len(after) != 20 || len(report.Tags.Created) != 0 {
		t.Fatalf("forum has %d tags, created %v; want 20 and none", len(after), report.Tags.Created)
	}
	for i, tag := range after {
		want := app.ForumTag{Name: before[i].Name[len("pt-"):], Emoji: before[i].Emoji, HasEmoji: true}
		if tag != want {
			t.Fatalf("tag %d = %+v, want %+v", i, tag, want)
		}
	}
	if record := h.recorded(t); record.Locale != app.LocaleEnglish {
		t.Fatalf("record locale = %q, want en", record.Locale)
	}
}

func TestSetupForumWithNoRoomForAMissingTagRenamesNothingForTheNewLocale(t *testing.T) {
	h := newSetupHarness(t)
	tags := append(portugueseTags(t, "pt-"+testkit.TagName("ai")), app.ForumTag{Name: "legacy"})
	h.recordPortuguese(t, tags...)
	before := h.recorded(t)

	err := h.fails(t, app.SetupRequest{GuildID: guildOne, Locale: app.LocaleEnglish})

	var tooMany *app.TooManyTagsError
	if !errors.As(err, &tooMany) || !slices.Equal(tooMany.Extra, []string{"legacy"}) {
		t.Fatalf("Run error = %v, want a TooManyTagsError naming legacy", err)
	}
	if h.forum.RenameCalls() != 0 || !slices.Equal(h.forum.ForumTags(), tags) {
		t.Fatalf("forum tags = %v after %d renames, want them unchanged", h.forum.TagNames(), h.forum.RenameCalls())
	}
	if record := h.recorded(t); record != before {
		t.Fatalf("record = %+v, want %+v", record, before)
	}
}

func TestSetupForumWithRoomForAMissingTagRenamesCreatesAndRecordsTheNewLocale(t *testing.T) {
	h := newSetupHarness(t)
	h.recordPortuguese(t, portugueseTags(t, "pt-"+testkit.TagName("ai"))...)

	report, err := h.setup.Run(t.Context(), app.SetupRequest{GuildID: guildOne, Locale: app.LocaleEnglish})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if !slices.Equal(report.Tags.Created, []string{testkit.TagName("ai")}) {
		t.Fatalf("created %v, want only ai", report.Tags.Created)
	}
	got, want := h.forum.TagNames(), mustTagNames(t, testkit.TagMessages()).All()
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("forum tags = %v, want %v", got, want)
	}
	if record := h.recorded(t); record.Locale != app.LocaleEnglish {
		t.Fatalf("record locale = %q, want en", record.Locale)
	}
}

func TestSetupForumNamesTheTagsThatWouldGetTheSameNameAndChangesNothing(t *testing.T) {
	h := newSetupHarness(t)
	tags := append(portugueseTags(t, ""), app.ForumTag{Name: testkit.TagName("backend")})
	h.recordPortuguese(t, tags...)

	err := h.fails(t, app.SetupRequest{GuildID: guildOne, Locale: app.LocaleEnglish})

	var collision *app.TagNameCollisionError
	if !errors.As(err, &collision) || !slices.Equal(collision.Names, []string{testkit.TagName("backend")}) {
		t.Fatalf("Run error = %v, want a TagNameCollisionError naming %s", err, testkit.TagName("backend"))
	}
	if h.forum.RenameCalls() != 0 || h.forum.AddCalls() != 0 || !slices.Equal(h.forum.ForumTags(), tags) {
		t.Fatalf("setup changed the forum: %v", h.forum.TagNames())
	}
	if record := h.recorded(t); record.Locale != app.LocalePortuguese {
		t.Fatalf("record locale = %q, want pt-BR", record.Locale)
	}
}

func TestSetupForumCreatesATagMissingUnderTheRecordedName(t *testing.T) {
	h := newSetupHarness(t)
	h.recordPortuguese(t, portugueseTags(t, "pt-"+testkit.TagName("backend"))...)

	report, err := h.setup.Run(t.Context(), app.SetupRequest{GuildID: guildOne, Locale: app.LocaleEnglish})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if !slices.Equal(report.Tags.Created, []string{testkit.TagName("backend")}) || len(h.forum.TagNames()) != 20 {
		t.Fatalf("created %v, forum has %d tags; want backend and 20", report.Tags.Created, len(h.forum.TagNames()))
	}
}

func TestSetupForumKeepsATagThatAlreadyHasTheNewName(t *testing.T) {
	h := newSetupHarness(t)
	tags := portugueseTags(t, "pt-"+testkit.TagName("backend"))
	tags = append(tags, app.ForumTag{Name: testkit.TagName("backend"), Emoji: "x", HasEmoji: true})
	h.recordPortuguese(t, tags...)

	h.mustRun(t, app.SetupRequest{GuildID: guildOne, Locale: app.LocaleEnglish})

	if last := h.forum.ForumTags()[19]; last.Name != testkit.TagName("backend") || last.Emoji != "x" || len(h.forum.TagNames()) != 20 {
		t.Fatalf("tags = %v, want the existing backend kept", h.forum.ForumTags())
	}
}

func TestSetupForumDoesNotRenameWhenTheLocaleStays(t *testing.T) {
	h := newSetupHarness(t)
	h.recordPortuguese(t, portugueseTags(t, "")...)

	h.mustRun(t, app.SetupRequest{GuildID: guildOne, Locale: app.LocalePortuguese})

	if h.forum.RenameCalls() != 0 {
		t.Fatalf("rename calls = %d, want 0", h.forum.RenameCalls())
	}
}

func TestSetupForumRenamesOldPortugueseContractTagsEvenWhenLocaleStaysPortuguese(t *testing.T) {
	h := newSetupHarness(t)
	tags := portugueseTags(t, "")
	for i := range tags {
		switch tags[i].Name {
		case "pt-T-employee":
			tags[i].Name = "Empregado"
		case "pt-T-contractor":
			tags[i].Name = "Contratado"
		}
	}
	h.recordPortuguese(t, tags...)

	h.mustRun(t, app.SetupRequest{GuildID: guildOne, Locale: app.LocalePortuguese})

	if got := h.forum.TagNames(); slices.Contains(got, "Empregado") || slices.Contains(got, "Contratado") {
		t.Fatalf("forum tags = %v, want old contract tags renamed", got)
	}
	if got := h.forum.TagNames(); !slices.Contains(got, "pt-T-employee") || !slices.Contains(got, "pt-T-contractor") {
		t.Fatalf("forum tags = %v, want pt-T-employee and pt-T-contractor", got)
	}
}

func TestSetupForumReportsARenameFailureAndRecordsNothing(t *testing.T) {
	boom := errors.New("boom")
	h := newSetupHarness(t)
	h.recordPortuguese(t, portugueseTags(t, "")...)
	h.forum.FailRenameWith(boom)

	err := h.fails(t, app.SetupRequest{GuildID: guildOne, Locale: app.LocaleEnglish})

	if !errors.Is(err, boom) {
		t.Fatalf("Run error = %v, want boom", err)
	}
	if record := h.recorded(t); record.Locale != app.LocalePortuguese {
		t.Fatalf("record locale = %q, want pt-BR", record.Locale)
	}
}

func newSetupWithLog(t *testing.T, h *setupHarness, logSetup app.LogForumSetup) *app.SetupForum {
	t.Helper()
	english := testkit.TagMessages()
	english[app.ForumNameKey] = forumNameEnglish
	english[app.LogForumNameKey] = "vacant-log"
	portuguese := testkit.PrefixedTagMessages("pt-")
	portuguese[app.ForumNameKey] = forumNamePortuguese
	portuguese[app.LogForumNameKey] = "log-vacant"
	bundles := map[string]app.Messages{app.LocaleEnglish: english, app.LocalePortuguese: portuguese}
	setup, err := app.NewSetupForum(h.store, h.opener, h.creator, bundles, testkit.TagEmoji(t),
		app.WithLogForumSetup(logSetup))
	if err != nil {
		t.Fatalf("NewSetupForum: %v", err)
	}
	return setup
}

func TestSetupForumCreatesAndRecordsTheLogForumForAConfiguredServer(t *testing.T) {
	h := newSetupHarness(t)
	h.mustRun(t, app.SetupRequest{GuildID: guildOne, ForumID: forumOne})
	logSetup := testkit.NewFakeLogForumSetup("log-99")
	setup := newSetupWithLog(t, h, logSetup)

	report, err := setup.Run(t.Context(), app.SetupRequest{GuildID: guildOne})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(report.LogMissing) != 0 || report.LogRefused != "" {
		t.Fatalf("report = %+v, want no log warning", report)
	}
	wantCreated := []testkit.CreatedLogForum{{GuildID: guildOne, Name: "vacant-log"}}
	if got := logSetup.Created(); !slices.Equal(got, wantCreated) {
		t.Fatalf("created log forums = %v, want %v", got, wantCreated)
	}
	if got := h.recorded(t); got.LogForumID != "log-99" || got.ForumID != forumOne {
		t.Fatalf("record = %+v, want LogForumID log-99 and ForumID %s", got, forumOne)
	}
	if len(h.creator.Created()) != 0 {
		t.Fatalf("created forums = %v, want forum unchanged", h.creator.Created())
	}
}

func TestSetupForumDoesNotCreateOrRenameAnExistingLogForum(t *testing.T) {
	h := newSetupHarness(t)
	logSetup := testkit.NewFakeLogForumSetup("log-1", "log-2")
	setup := newSetupWithLog(t, h, logSetup)
	report, err := setup.Run(t.Context(), app.SetupRequest{GuildID: guildOne, ForumID: forumOne})
	if err != nil || len(report.LogMissing) != 0 || report.LogRefused != "" {
		t.Fatalf("first Run = %+v, %v", report, err)
	}
	if err := h.forum.RenameTags(t.Context(), nil); err != nil {
		t.Fatalf("RenameTags: %v", err)
	}

	report, err = setup.Run(t.Context(), app.SetupRequest{GuildID: guildOne, Locale: app.LocalePortuguese})
	if err != nil || report.Locale != app.LocalePortuguese {
		t.Fatalf("second Run = %+v, %v", report, err)
	}
	if got := logSetup.Created(); len(got) != 1 {
		t.Fatalf("created = %v, want only the first log forum", got)
	}
	if got := h.recorded(t); got.LogForumID != "log-1" || got.Locale != app.LocalePortuguese {
		t.Fatalf("record = %+v, want LogForumID log-1 and Locale pt-BR", got)
	}
}

func TestSetupForumRecreatesTheLogForumWhenDiscordDoesNotHaveIt(t *testing.T) {
	h := newSetupHarness(t)
	logSetup := testkit.NewFakeLogForumSetup("log-1", "log-2")
	setup := newSetupWithLog(t, h, logSetup)
	report, err := setup.Run(t.Context(), app.SetupRequest{GuildID: guildOne, ForumID: forumOne})
	if err != nil || len(report.LogMissing) != 0 || report.LogRefused != "" {
		t.Fatalf("first Run = %+v, %v", report, err)
	}
	logSetup.RemoveForum("log-1")

	report, err = setup.Run(t.Context(), app.SetupRequest{GuildID: guildOne})
	if err != nil || report.LogRefused != "" {
		t.Fatalf("second Run = %+v, %v", report, err)
	}
	if got := h.recorded(t).LogForumID; got != "log-2" {
		t.Fatalf("LogForumID = %q, want log-2", got)
	}
}

func TestSetupForumKeepsForumRecordAndReportsLogMissingPermissions(t *testing.T) {
	h := newSetupHarness(t)
	logSetup := testkit.NewFakeLogForumSetup("log-1")
	logSetup.SetMissingPermissions("ManageChannels")
	setup := newSetupWithLog(t, h, logSetup)

	report, err := setup.Run(t.Context(), app.SetupRequest{GuildID: guildOne, ForumID: forumOne})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !slices.Equal(report.LogMissing, []string{"ManageChannels"}) {
		t.Fatalf("LogMissing = %v, want [ManageChannels]", report.LogMissing)
	}
	if len(logSetup.Created()) != 0 {
		t.Fatalf("created = %v, want none", logSetup.Created())
	}
	if got := h.recorded(t); got.GuildID != guildOne || got.ForumID != forumOne || got.LogForumID != "" {
		t.Fatalf("record = %+v, want guild/forum saved and empty LogForumID", got)
	}
}

func TestSetupForumKeepsExistingLogForumOnNon10003Error(t *testing.T) {
	h := newSetupHarness(t)
	logSetup := testkit.NewFakeLogForumSetup("log-1")
	setup := newSetupWithLog(t, h, logSetup)
	report, err := setup.Run(t.Context(), app.SetupRequest{GuildID: guildOne, ForumID: forumOne})
	if err != nil || len(report.LogMissing) != 0 || report.LogRefused != "" {
		t.Fatalf("first Run = %+v, %v", report, err)
	}
	logSetup.FailForum("log-1", errors.New("50001 Missing Access"))

	report, err = setup.Run(t.Context(), app.SetupRequest{GuildID: guildOne})
	if err != nil {
		t.Fatalf("second Run: %v", err)
	}
	if report.LogRefused != "50001 Missing Access" {
		t.Fatalf("LogRefused = %q, want 50001 Missing Access", report.LogRefused)
	}
	if len(logSetup.Created()) != 1 || h.recorded(t).LogForumID != "log-1" {
		t.Fatalf("created = %v, record = %+v; want log-1 kept", logSetup.Created(), h.recorded(t))
	}
}

func TestSetupForumReportsLogCreateRefusalAndSavesForumAndLocale(t *testing.T) {
	h := newSetupHarness(t)
	logSetup := testkit.NewFakeLogForumSetup("log-1")
	logSetup.FailCreateWith(errors.New("50013 Missing Permissions"))
	setup := newSetupWithLog(t, h, logSetup)

	report, err := setup.Run(t.Context(), app.SetupRequest{GuildID: guildOne, ForumID: forumOne, Locale: app.LocalePortuguese})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if report.LogRefused != "50013 Missing Permissions" {
		t.Fatalf("LogRefused = %q, want 50013 Missing Permissions", report.LogRefused)
	}
	if got := h.recorded(t); got.ForumID != forumOne || got.Locale != app.LocalePortuguese || got.LogForumID != "" {
		t.Fatalf("record = %+v, want forumOne/pt-BR with empty LogForumID", got)
	}
}

func newSetupWithGuide(t *testing.T, h *setupHarness, guideForum app.GuideForum) (*app.SetupForum, *app.GuidePost) {
	t.Helper()
	bundles := guideBundles("Guide", "Body", "Guia", "Corpo")
	guide, err := app.NewGuidePost(h.store, guideForum, bundles, nil)
	if err != nil {
		t.Fatalf("NewGuidePost: %v", err)
	}
	setup, err := app.NewSetupForum(h.store, h.opener, h.creator, bundles, testkit.TagEmoji(t),
		app.WithGuidePost(guide))
	if err != nil {
		t.Fatalf("NewSetupForum: %v", err)
	}
	return setup, guide
}

func TestSetupForumCreatesGuideWhenSetupEndsWellAndUpdatesOnLocaleAndForumChange(t *testing.T) {
	h := newSetupHarness(t)
	h.opener.Add(forumTwo, testkit.NewFakeForumInspector(), testkit.NewFakeTagForum())
	guideForum := testkit.NewFakeGuideForum()
	setup, guide := newSetupWithGuide(t, h, guideForum)
	if guide == nil {
		t.Fatal("expected guide post helper")
	}

	firstReport, err := setup.Run(t.Context(), app.SetupRequest{GuildID: guildOne, ForumID: forumOne})
	if err != nil || firstReport.Locale != app.LocaleEnglish {
		t.Fatalf("first Run = (%+v, %v)", firstReport, err)
	}
	firstPost := mustGuidePost(t, guideForum, "guide-1")
	if !firstPost.Pinned || firstPost.Title != "Guide" || h.recorded(t).GuideThreadID != "guide-1" {
		t.Fatalf("after first setup: post=%+v, record=%+v", firstPost, h.recorded(t))
	}

	localeReport, err := setup.Run(t.Context(), app.SetupRequest{GuildID: guildOne, Locale: app.LocalePortuguese})
	if err != nil || localeReport.Locale != app.LocalePortuguese {
		t.Fatalf("locale change Run = (%+v, %v)", localeReport, err)
	}
	editedPost := mustGuidePost(t, guideForum, "guide-1")
	if editedPost.Title != "Guia" || h.recorded(t).GuideThreadID != "guide-1" {
		t.Fatalf("after locale change: post=%+v, record=%+v; want guide-1 edited", editedPost, h.recorded(t))
	}

	forumReport, err := setup.Run(t.Context(), app.SetupRequest{GuildID: guildOne, ForumID: forumTwo, Locale: app.LocaleEnglish})
	if err != nil || forumReport.Locale != app.LocaleEnglish {
		t.Fatalf("new forum Run = (%+v, %v)", forumReport, err)
	}
	newPost := mustGuidePost(t, guideForum, "guide-2")
	if newPost.ForumID != forumTwo || !newPost.Pinned || h.recorded(t).GuideThreadID != "guide-2" {
		t.Fatalf("after new forum: post=%+v, record=%+v", newPost, h.recorded(t))
	}
	keptOld := mustGuidePost(t, guideForum, "guide-1")
	if !keptOld.Pinned || keptOld.Title != "Guia" {
		t.Fatalf("former guide was modified: %+v", keptOld)
	}
}

func TestSetupForumStillEndsWellWhenGuideCreationFails(t *testing.T) {
	h := newSetupHarness(t)
	guideForum := testkit.NewFakeGuideForum()
	guideForum.FailCreateWith(&app.GuideDiscordError{Kind: app.GuideErrorOther, Status: 400, Code: 40067})
	setup, guide := newSetupWithGuide(t, h, guideForum)

	report, err := setup.Run(t.Context(), app.SetupRequest{GuildID: guildOne, ForumID: forumOne})
	if err != nil || report.Locale != app.LocaleEnglish {
		t.Fatalf("Run = %+v, %v; want setup to succeed despite guide failure", report, err)
	}
	if record := h.recorded(t); record.ForumID != forumOne || record.GuideThreadID != "" {
		t.Fatalf("record = %+v, want forum recorded and empty GuideThreadID", record)
	}

	guideForum.FailCreateWith(nil)
	guide.Ensure(t.Context())
	if record := h.recorded(t); record.GuideThreadID != "guide-1" {
		t.Fatalf("record after retry = %+v, want guide-1", record)
	}
}
