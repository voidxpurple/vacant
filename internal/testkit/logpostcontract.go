package testkit

import (
	"context"
	"testing"

	"vacant/internal/app"
)

type LogPostHarness struct {
	Posts  app.LogPostStore
	Reopen func(tb testing.TB) LogPostHarness
}

func assertLogPost(tb testing.TB, posts app.LogPostStore, source, want string) {
	tb.Helper()
	got, found, err := posts.LogPostThread(context.Background(), source)
	mustNil(tb, "LogPostThread", err)
	if got != want || found != (want != "") {
		tb.Fatalf("log post of %q = %q found %v, want %q", source, got, found, want)
	}
}

func RunLogPostContract(t *testing.T, open func(tb testing.TB) LogPostHarness) {
	t.Helper()
	ctx := context.Background()

	t.Run("a source with no recorded post has none", func(t *testing.T) {
		h := open(t)
		assertLogPost(t, h.Posts, "lever", "")
	})

	t.Run("the post of each source is the same after a reopen", func(t *testing.T) {
		h := open(t)
		mustNil(t, "record lever", h.Posts.RecordLogPostThread(ctx, "lever", "thread-1"))
		mustNil(t, "record himalayas", h.Posts.RecordLogPostThread(ctx, "himalayas", "thread-2"))
		reopened := h.Reopen(t).Posts
		assertLogPost(t, reopened, "lever", "thread-1")
		assertLogPost(t, reopened, "himalayas", "thread-2")
	})

	t.Run("recording another post of a source replaces the first", func(t *testing.T) {
		h := open(t)
		mustNil(t, "first record", h.Posts.RecordLogPostThread(ctx, "lever", "thread-1"))
		mustNil(t, "second record", h.Posts.RecordLogPostThread(ctx, "lever", "thread-2"))
		assertLogPost(t, h.Posts, "lever", "thread-2")
	})

	t.Run("an empty source or thread id is refused", func(t *testing.T) {
		h := open(t)
		if err := h.Posts.RecordLogPostThread(ctx, "", "thread-1"); err == nil {
			t.Fatal("RecordLogPostThread accepted an empty source")
		}
		if err := h.Posts.RecordLogPostThread(ctx, "lever", ""); err == nil {
			t.Fatal("RecordLogPostThread accepted an empty thread id")
		}
		assertLogPost(t, h.Posts, "lever", "")
	})

	t.Run("one thread is not the post of two sources", func(t *testing.T) {
		h := open(t)
		mustNil(t, "record lever", h.Posts.RecordLogPostThread(ctx, "lever", "thread-1"))
		if err := h.Posts.RecordLogPostThread(ctx, "himalayas", "thread-1"); err == nil {
			t.Fatal("RecordLogPostThread gave one thread to two sources")
		}
		assertLogPost(t, h.Posts, "lever", "thread-1")
		assertLogPost(t, h.Posts, "himalayas", "")
	})
}
