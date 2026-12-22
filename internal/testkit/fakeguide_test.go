package testkit_test

import (
	"errors"
	"testing"

	"vacant/internal/app"
	"vacant/internal/testkit"
)

func TestFakeGuideForumLifecycleAndFailures(t *testing.T) {
	ctx := t.Context()
	forum := testkit.NewFakeGuideForum()

	id, err := forum.CreateGuide(ctx, "f1", "Title", "Body")
	if err != nil || id != "guide-1" {
		t.Fatalf("CreateGuide = %q, %v", id, err)
	}
	if err := forum.PinThread(ctx, id); err != nil {
		t.Fatalf("PinThread: %v", err)
	}
	thread, err := forum.ReadThread(ctx, id)
	if err != nil || !thread.Pinned || thread.Archived {
		t.Fatalf("ReadThread = %+v, %v", thread, err)
	}
	if err := forum.EditGuide(ctx, id, "Title 2", "Body 2"); err != nil {
		t.Fatalf("EditGuide: %v", err)
	}
	if post, ok := forum.Post(id); !ok || post.Title != "Title 2" || post.Body != "Body 2" {
		t.Fatalf("Post = %+v, %v", post, ok)
	}
	if missingPost, ok := forum.Post("missing"); ok || missingPost != (testkit.FakeGuidePost{}) {
		t.Fatalf("expected missing post to return false, got %+v", missingPost)
	}

	forum.Seed("seeded", testkit.FakeGuidePost{ForumID: "f1", Archived: true, Pinned: true, Missing: true})
	if err := forum.UnarchiveThread(ctx, "seeded"); err != nil {
		t.Fatalf("UnarchiveThread: %v", err)
	}
	if err := forum.UnpinThread(ctx, "seeded"); err != nil {
		t.Fatalf("UnpinThread: %v", err)
	}
	exists, err := forum.StarterMessageExists(ctx, "seeded")
	if err != nil || exists {
		t.Fatalf("StarterMessageExists = %v, %v; want false, nil", exists, err)
	}
	if err := forum.EditGuide(ctx, "seeded", "t", "b"); err == nil {
		t.Fatal("expected EditGuide on missing message to fail")
	}

	forum.SetReadMessageHistory(true)
	if has, err := forum.HasReadMessageHistory(ctx, "f1"); err != nil || !has {
		t.Fatalf("HasReadMessageHistory = %v, %v", has, err)
	}
	if len(forum.Calls()) == 0 {
		t.Fatal("expected recorded calls")
	}

	forum.FailReadHistoryWith(errBoom)
	forum.FailReadThreadWith(errBoom)
	forum.FailStarterWith(errBoom)
	forum.FailCreateWith(errBoom)
	forum.FailUnarchiveWith(errBoom)
	forum.FailEditWith(errBoom)
	forum.FailPinWith(errBoom)
	forum.FailUnpinWith(errBoom)

	hasHistory, hErr := forum.HasReadMessageHistory(ctx, "f1")
	readThread, rErr := forum.ReadThread(ctx, id)
	starterExists, sErr := forum.StarterMessageExists(ctx, id)
	createdID, cErr := forum.CreateGuide(ctx, "f1", "t", "b")
	if hasHistory || readThread != (app.GuideThread{}) || starterExists || createdID != "" {
		t.Fatalf("failed calls returned non-zero values: %v %+v %v %q", hasHistory, readThread, starterExists, createdID)
	}
	for _, got := range []error{
		hErr, rErr, sErr, cErr,
		forum.UnarchiveThread(ctx, id),
		forum.EditGuide(ctx, id, "t", "b"),
		forum.PinThread(ctx, id),
		forum.UnpinThread(ctx, id),
	} {
		if !errors.Is(got, errBoom) {
			t.Fatalf("err = %v, want boom", got)
		}
	}

	clean := testkit.NewFakeGuideForum()
	th, rNoneErr := clean.ReadThread(ctx, "none")
	ex, sNoneErr := clean.StarterMessageExists(ctx, "none")
	if th != (app.GuideThread{}) || ex {
		t.Fatalf("missing thread returned non-zero values: %+v %v", th, ex)
	}
	for _, got := range []error{
		rNoneErr,
		sNoneErr,
		clean.UnarchiveThread(ctx, "none"),
		clean.EditGuide(ctx, "none", "t", "b"),
		clean.PinThread(ctx, "none"),
		clean.UnpinThread(ctx, "none"),
	} {
		var gErr *app.GuideDiscordError
		if !errors.As(got, &gErr) || gErr.Kind != app.GuideErrorUnknownThread {
			t.Fatalf("missing thread err = %v, want GuideErrorUnknownThread", got)
		}
	}
}
