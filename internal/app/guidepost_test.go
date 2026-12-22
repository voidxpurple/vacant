package app_test

import (
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"vacant/internal/app"
	"vacant/internal/testkit"
)

type guideHarness struct {
	store *testkit.FakeSetupRecords
	forum *testkit.FakeGuideForum
	logs  *strings.Builder
	guide *app.GuidePost
}

func guideBundles(enTitle, enBody, ptTitle, ptBody string) map[string]app.Messages {
	en := testkit.TagMessages()
	en[app.ForumNameKey] = forumNameEnglish
	en[app.LogChannelNameKey] = "vacant-log"
	en[app.GuideTitleKey] = enTitle
	en[app.GuideBodyKey] = enBody

	pt := testkit.PrefixedTagMessages("pt-")
	pt[app.ForumNameKey] = forumNamePortuguese
	pt[app.LogChannelNameKey] = "log-vacant"
	pt[app.GuideTitleKey] = ptTitle
	pt[app.GuideBodyKey] = ptBody

	return map[string]app.Messages{
		app.LocaleEnglish:    en,
		app.LocalePortuguese: pt,
	}
}

func newGuideHarness(t *testing.T, bundles map[string]app.Messages) *guideHarness {
	t.Helper()
	store := testkit.NewFakeSetupRecords()
	forum := testkit.NewFakeGuideForum()
	logs := &strings.Builder{}
	log := slog.New(slog.NewTextHandler(logs, nil))
	guide, err := app.NewGuidePost(store, forum, bundles, log)
	if err != nil {
		t.Fatalf("NewGuidePost: %v", err)
	}
	return &guideHarness{store: store, forum: forum, logs: logs, guide: guide}
}

func seedSetup(t *testing.T, store *testkit.FakeSetupRecords, locale, guideThreadID, guideTextHash string) {
	t.Helper()
	record, err := app.NewSetupRecord(guildOne, forumOne, locale)
	if err != nil {
		t.Fatalf("NewSetupRecord: %v", err)
	}
	record.GuideThreadID = guideThreadID
	record.GuideTextHash = guideTextHash
	if err := store.WriteSetup(t.Context(), record); err != nil {
		t.Fatalf("WriteSetup: %v", err)
	}
}

func mustReadSetup(t *testing.T, store *testkit.FakeSetupRecords) app.SetupRecord {
	t.Helper()
	record, found, err := store.ReadSetup(t.Context())
	if err != nil || !found {
		t.Fatalf("ReadSetup = (%+v, %v, %v), want found record", record, found, err)
	}
	return record
}

func mustGuidePost(t *testing.T, forum *testkit.FakeGuideForum, id string) testkit.FakeGuidePost {
	t.Helper()
	post, ok := forum.Post(id)
	if !ok {
		t.Fatalf("expected guide post %q to exist", id)
	}
	return post
}

func assertNoGuidePost(t *testing.T, forum *testkit.FakeGuideForum, id string) {
	t.Helper()
	if post, ok := forum.Post(id); ok {
		t.Fatalf("unexpected guide post %q: %+v", id, post)
	}
}

func TestNewGuidePostValidatesDependenciesAndMessages(t *testing.T) {
	valid := guideBundles("Guide", "Body", "Guia", "Corpo")
	store := testkit.NewFakeSetupRecords()
	forum := testkit.NewFakeGuideForum()

	if g, err := app.NewGuidePost(nil, forum, valid, nil); err == nil || g != nil {
		t.Fatalf("NewGuidePost(nil store) = (%v, %v), want error", g, err)
	}
	if g, err := app.NewGuidePost(store, nil, valid, nil); err == nil || g != nil {
		t.Fatalf("NewGuidePost(nil forum) = (%v, %v), want error", g, err)
	}
	for _, missing := range []string{app.GuideTitleKey, app.GuideBodyKey} {
		broken := guideBundles("Guide", "Body", "Guia", "Corpo")
		delete(broken[app.LocalePortuguese], missing)
		if g, err := app.NewGuidePost(store, forum, broken, nil); !errors.Is(err, app.ErrMissingMessage) || g != nil {
			t.Fatalf("missing %s: got (%v, %v), want ErrMissingMessage", missing, g, err)
		}
	}
}

func TestGuidePostDoesNothingWithoutSetupRecord(t *testing.T) {
	h := newGuideHarness(t, guideBundles("Guide", "Body", "Guia", "Corpo"))

	h.guide.Ensure(t.Context())

	if calls := h.forum.Calls(); len(calls) != 0 {
		t.Fatalf("calls = %v, want none without setup record", calls)
	}
}

func TestGuidePostCreatesPinsAndRecordsGuide(t *testing.T) {
	bundles := guideBundles("How Vacant works", "Guide body", "Como funciona", "Corpo do guia")
	h := newGuideHarness(t, bundles)
	seedSetup(t, h.store, app.LocaleEnglish, "", "")

	h.guide.Ensure(t.Context())

	post := mustGuidePost(t, h.forum, "guide-1")
	if post.ForumID != forumOne || post.Title != "How Vacant works" || post.Body != "Guide body" || !post.Pinned {
		t.Fatalf("post = %+v, want created and pinned in %s", post, forumOne)
	}
	record := mustReadSetup(t, h.store)
	wantHash := app.GuideTextHash("How Vacant works", "Guide body")
	if record.GuideThreadID != "guide-1" || record.GuideTextHash != wantHash {
		t.Fatalf("record = %+v, want guide-1 and hash %s", record, wantHash)
	}
}

func TestGuidePostDoesNotCreateOrEditOnRestartWhenHashMatches(t *testing.T) {
	bundles := guideBundles("How Vacant works", "Guide body", "Como funciona", "Corpo do guia")
	h := newGuideHarness(t, bundles)
	h.forum.SetReadMessageHistory(true)
	h.forum.Seed("guide-1", testkit.FakeGuidePost{ForumID: forumOne, Title: "How Vacant works", Body: "Guide body", Pinned: true})
	seedSetup(t, h.store, app.LocaleEnglish, "guide-1", app.GuideTextHash("How Vacant works", "Guide body"))

	h.guide.Ensure(t.Context())

	wantCalls := []string{"read-thread:guide-1", "has-history:11", "read-message:guide-1"}
	if got := h.forum.Calls(); !slices.Equal(got, wantCalls) {
		t.Fatalf("calls = %v, want %v", got, wantCalls)
	}
}

func TestGuidePostWithoutReadMessageHistorySkipsMessageReadAndKeepsUnchangedGuide(t *testing.T) {
	bundles := guideBundles("How Vacant works", "Guide body", "Como funciona", "Corpo do guia")
	h := newGuideHarness(t, bundles)
	h.forum.SetReadMessageHistory(false)
	h.forum.Seed("guide-1", testkit.FakeGuidePost{
		ForumID: forumOne,
		Title:   "How Vacant works",
		Body:    "Guide body",
		Pinned:  true,
		Missing: true,
	})
	seedSetup(t, h.store, app.LocaleEnglish, "guide-1", app.GuideTextHash("How Vacant works", "Guide body"))

	h.guide.Ensure(t.Context())

	wantCalls := []string{"read-thread:guide-1", "has-history:11"}
	if got := h.forum.Calls(); !slices.Equal(got, wantCalls) {
		t.Fatalf("calls = %v, want %v (no read-message, no create, no edit)", got, wantCalls)
	}
	if h.logs.Len() != 0 {
		t.Fatalf("unexpected logs: %s", h.logs.String())
	}
}

func TestGuidePostWithReadMessageHistoryReplacesDeletedMessageEvenWhenHashMatches(t *testing.T) {
	bundles := guideBundles("How Vacant works", "Guide body", "Como funciona", "Corpo do guia")
	h := newGuideHarness(t, bundles)
	h.forum.SetReadMessageHistory(true)
	h.forum.Seed("guide-1", testkit.FakeGuidePost{
		ForumID: forumOne,
		Title:   "How Vacant works",
		Body:    "Guide body",
		Pinned:  true,
		Missing: true,
	})
	seedSetup(t, h.store, app.LocaleEnglish, "guide-1", app.GuideTextHash("How Vacant works", "Guide body"))

	h.guide.Ensure(t.Context())

	oldPost := mustGuidePost(t, h.forum, "guide-1")
	if oldPost.Pinned {
		t.Fatal("former guide should be unpinned before replacement")
	}
	newPost := mustGuidePost(t, h.forum, "guide-2")
	if !newPost.Pinned || newPost.Title != "How Vacant works" {
		t.Fatalf("new guide = %+v, want guide-2 created and pinned", newPost)
	}
	record := mustReadSetup(t, h.store)
	if record.GuideThreadID != "guide-2" {
		t.Fatalf("record = %+v, want GuideThreadID guide-2", record)
	}
}

func TestGuidePostEditsSameThreadWhenTextOrLocaleChanges(t *testing.T) {
	h := newGuideHarness(t, guideBundles("New Title", "New Body", "Novo Titulo", "Novo Corpo"))
	h.forum.Seed("guide-1", testkit.FakeGuidePost{ForumID: forumOne, Title: "Old Title", Body: "Old Body", Pinned: true})
	seedSetup(t, h.store, app.LocalePortuguese, "guide-1", app.GuideTextHash("Old Title", "Old Body"))

	h.guide.Ensure(t.Context())

	post := mustGuidePost(t, h.forum, "guide-1")
	if post.Title != "Novo Titulo" || post.Body != "Novo Corpo" || !post.Pinned {
		t.Fatalf("post = %+v, want edited in pt-BR and still pinned", post)
	}
	assertNoGuidePost(t, h.forum, "guide-2")
	record := mustReadSetup(t, h.store)
	wantHash := app.GuideTextHash("Novo Titulo", "Novo Corpo")
	if record.GuideThreadID != "guide-1" || record.GuideTextHash != wantHash {
		t.Fatalf("record = %+v, want guide-1 and hash %s", record, wantHash)
	}
}

func TestGuidePostUnarchivesBeforeEditingAndPinning(t *testing.T) {
	h := newGuideHarness(t, guideBundles("New Title", "New Body", "Guia", "Corpo"))
	h.forum.Seed("guide-1", testkit.FakeGuidePost{
		ForumID:  forumOne,
		Title:    "Old Title",
		Body:     "Old Body",
		Archived: true,
		Pinned:   false,
	})
	seedSetup(t, h.store, app.LocaleEnglish, "guide-1", app.GuideTextHash("Old Title", "Old Body"))

	h.guide.Ensure(t.Context())

	wantCalls := []string{"read-thread:guide-1", "has-history:11", "unarchive:guide-1", "edit:guide-1", "pin:guide-1"}
	if got := h.forum.Calls(); !slices.Equal(got, wantCalls) {
		t.Fatalf("calls = %v, want %v", got, wantCalls)
	}
	post := mustGuidePost(t, h.forum, "guide-1")
	if post.Archived || !post.Pinned || post.Title != "New Title" || post.Body != "New Body" {
		t.Fatalf("post = %+v, want unarchived, edited and pinned", post)
	}
}

func TestGuidePostLogsPinLimit30047AndPinsLaterWhenSlotIsFree(t *testing.T) {
	h := newGuideHarness(t, guideBundles("Guide", "Body", "Guia", "Corpo"))
	h.forum.FailPinWith(&app.GuideDiscordError{Kind: app.GuideErrorPinLimit, Status: 400, Code: 30047})
	seedSetup(t, h.store, app.LocaleEnglish, "", "")

	h.guide.Ensure(t.Context())

	post := mustGuidePost(t, h.forum, "guide-1")
	if post.Pinned {
		t.Fatalf("post = %+v, want published unpinned", post)
	}
	if !strings.Contains(h.logs.String(), "30047") || !strings.Contains(h.logs.String(), "level=WARN") {
		t.Fatalf("logs = %q, want WARN naming 30047", h.logs.String())
	}
	record := mustReadSetup(t, h.store)
	if record.GuideThreadID != "guide-1" {
		t.Fatalf("record = %+v, want guide-1 recorded", record)
	}

	h.forum.FailPinWith(nil)
	h.guide.Ensure(t.Context())

	post = mustGuidePost(t, h.forum, "guide-1")
	if !post.Pinned {
		t.Fatal("expected guide-1 to be pinned once pin slot is free")
	}
	assertNoGuidePost(t, h.forum, "guide-2")
}

func TestGuidePostCreatesNewGuideWhenThreadWasDeleted10003(t *testing.T) {
	h := newGuideHarness(t, guideBundles("Guide", "Body", "Guia", "Corpo"))
	seedSetup(t, h.store, app.LocaleEnglish, "missing-thread", app.GuideTextHash("Guide", "Body"))

	h.guide.Ensure(t.Context())

	post := mustGuidePost(t, h.forum, "guide-1")
	if !post.Pinned {
		t.Fatalf("post = %+v, want new guide-1 created and pinned", post)
	}
	record := mustReadSetup(t, h.store)
	if record.GuideThreadID != "guide-1" {
		t.Fatalf("record = %+v, want GuideThreadID guide-1", record)
	}
}

func TestGuidePostReplacesWhenEditReturns10008(t *testing.T) {
	h := newGuideHarness(t, guideBundles("New Title", "New Body", "Guia", "Corpo"))
	h.forum.SetReadMessageHistory(false)
	h.forum.Seed("guide-1", testkit.FakeGuidePost{
		ForumID: forumOne,
		Title:   "Old Title",
		Body:    "Old Body",
		Pinned:  true,
		Missing: true,
	})
	seedSetup(t, h.store, app.LocaleEnglish, "guide-1", app.GuideTextHash("Old Title", "Old Body"))

	h.guide.Ensure(t.Context())

	oldPost := mustGuidePost(t, h.forum, "guide-1")
	newPost := mustGuidePost(t, h.forum, "guide-2")
	if oldPost.Pinned || !newPost.Pinned || newPost.Title != "New Title" {
		t.Fatalf("old = %+v, new = %+v; want old unpinned and guide-2 created and pinned", oldPost, newPost)
	}
	record := mustReadSetup(t, h.store)
	if record.GuideThreadID != "guide-2" || record.GuideTextHash != app.GuideTextHash("New Title", "New Body") {
		t.Fatalf("record = %+v, want guide-2 with new hash", record)
	}
}

func TestGuidePostDoesNotCreateReplacementIfUnpinFails(t *testing.T) {
	h := newGuideHarness(t, guideBundles("Guide", "Body", "Guia", "Corpo"))
	h.forum.SetReadMessageHistory(true)
	h.forum.Seed("guide-1", testkit.FakeGuidePost{
		ForumID: forumOne,
		Title:   "Guide",
		Body:    "Body",
		Pinned:  true,
		Missing: true,
	})
	h.forum.FailUnpinWith(&app.GuideDiscordError{Kind: app.GuideErrorOther, Status: 403, Code: 50013})
	wantHash := app.GuideTextHash("Guide", "Body")
	seedSetup(t, h.store, app.LocaleEnglish, "guide-1", wantHash)

	h.guide.Ensure(t.Context())

	assertNoGuidePost(t, h.forum, "guide-2")
	record := mustReadSetup(t, h.store)
	if record.GuideThreadID != "guide-1" || record.GuideTextHash != wantHash {
		t.Fatalf("record = %+v, want guide-1 preserved", record)
	}
	if !strings.Contains(h.logs.String(), "level=WARN") || !strings.Contains(h.logs.String(), "50013") {
		t.Fatalf("logs = %q, want WARN naming 50013", h.logs.String())
	}

	h.forum.FailUnpinWith(nil)
	h.guide.Ensure(t.Context())

	post := mustGuidePost(t, h.forum, "guide-2")
	if !post.Pinned {
		t.Fatalf("retry replacement = %+v, want guide-2 created and pinned", post)
	}
}

func TestGuidePostLogsWarnOnCreateFailureSuchAs40067AndRetriesLater(t *testing.T) {
	h := newGuideHarness(t, guideBundles("Guide", "Body", "Guia", "Corpo"))
	h.forum.FailCreateWith(&app.GuideDiscordError{Kind: app.GuideErrorOther, Status: 400, Code: 40067})
	seedSetup(t, h.store, app.LocaleEnglish, "", "")

	h.guide.Ensure(t.Context())

	if !strings.Contains(h.logs.String(), "level=WARN") || !strings.Contains(h.logs.String(), "40067") {
		t.Fatalf("logs = %q, want WARN naming 40067", h.logs.String())
	}
	record := mustReadSetup(t, h.store)
	if record.GuideThreadID != "" {
		t.Fatalf("record = %+v, want empty GuideThreadID", record)
	}

	h.forum.FailCreateWith(nil)
	h.guide.Ensure(t.Context())

	record = mustReadSetup(t, h.store)
	if record.GuideThreadID != "guide-1" {
		t.Fatalf("record after retry = %+v, want guide-1", record)
	}
}

func countCreateCalls(calls []string) int {
	n := 0
	for _, call := range calls {
		if strings.HasPrefix(call, "create:") {
			n++
		}
	}
	return n
}

func TestGuidePostPin10003CreatesAtMostOneGuide(t *testing.T) {
	unknownThread := &app.GuideDiscordError{Kind: app.GuideErrorUnknownThread, Status: 404, Code: 10003}

	t.Run("setup with no guide", func(t *testing.T) {
		h := newGuideHarness(t, guideBundles("Guide", "Body", "Guia", "Corpo"))
		h.forum.FailPinWith(unknownThread)
		seedSetup(t, h.store, app.LocaleEnglish, "", "")

		h.guide.Ensure(t.Context())

		if got := countCreateCalls(h.forum.Calls()); got != 1 {
			t.Fatalf("create calls = %d (all: %v), want 1", got, h.forum.Calls())
		}
		record := mustReadSetup(t, h.store)
		if record.GuideThreadID != "guide-1" {
			t.Fatalf("record = %+v, want guide-1", record)
		}
		if !strings.Contains(h.logs.String(), "level=WARN") || !strings.Contains(h.logs.String(), "10003") {
			t.Fatalf("logs = %q, want WARN naming 10003", h.logs.String())
		}
	})

	t.Run("setup with a recorded guide", func(t *testing.T) {
		h := newGuideHarness(t, guideBundles("Guide", "Body", "Guia", "Corpo"))
		h.forum.Seed("guide-1", testkit.FakeGuidePost{
			ForumID: forumOne,
			Title:   "Guide",
			Body:    "Body",
			Pinned:  false,
		})
		h.forum.FailPinWith(unknownThread)
		seedSetup(t, h.store, app.LocaleEnglish, "guide-1", app.GuideTextHash("Guide", "Body"))

		h.guide.Ensure(t.Context())

		if got := countCreateCalls(h.forum.Calls()); got != 1 {
			t.Fatalf("create calls = %d (all: %v), want 1", got, h.forum.Calls())
		}
		record := mustReadSetup(t, h.store)
		if record.GuideThreadID != "guide-2" {
			t.Fatalf("record = %+v, want guide-2", record)
		}
		if !strings.Contains(h.logs.String(), "level=WARN") || !strings.Contains(h.logs.String(), "10003") {
			t.Fatalf("logs = %q, want WARN naming 10003", h.logs.String())
		}
	})
}
