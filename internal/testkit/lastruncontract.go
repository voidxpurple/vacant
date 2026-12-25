package testkit

import (
	"context"
	"testing"
	"time"

	"vacant/internal/app"
)

type LastRunHarness struct {
	Runs   app.LastRunStore
	Reopen func(tb testing.TB) LastRunHarness
}

func assertLastRun(tb testing.TB, runs app.LastRunStore, source string, want time.Time) {
	tb.Helper()
	got, found, err := runs.ReadLastRun(context.Background(), source)
	mustNil(tb, "ReadLastRun", err)
	if !found || got != want {
		tb.Fatalf("ReadLastRun(%s) = %v found %v, want %v", source, got, found, want)
	}
}

func assertNoLastRun(tb testing.TB, runs app.LastRunStore, source string) {
	tb.Helper()
	got, found, err := runs.ReadLastRun(context.Background(), source)
	mustNil(tb, "ReadLastRun", err)
	if found || !got.IsZero() {
		tb.Fatalf("ReadLastRun(%s) = %v found %v, want it absent", source, got, found)
	}
}

func RunLastRunContract(t *testing.T, open func(tb testing.TB) LastRunHarness) {
	t.Helper()
	ctx := context.Background()
	first := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	later := first.Add(time.Hour)

	t.Run("a source with no record is absent", func(t *testing.T) {
		h := open(t)
		assertNoLastRun(t, h.Runs, "lever")
	})

	t.Run("a recorded moment is the same after a reopen", func(t *testing.T) {
		h := open(t)
		mustNil(t, "RecordLastRun", h.Runs.RecordLastRun(ctx, "lever", first))
		assertLastRun(t, h.Runs, "lever", first)
		assertLastRun(t, h.Reopen(t).Runs, "lever", first)
	})

	t.Run("recording again replaces the moment", func(t *testing.T) {
		h := open(t)
		mustNil(t, "first RecordLastRun", h.Runs.RecordLastRun(ctx, "lever", first))
		mustNil(t, "second RecordLastRun", h.Runs.RecordLastRun(ctx, "lever", later))
		reopened := h.Reopen(t)
		assertLastRun(t, reopened.Runs, "lever", later)
		mustNil(t, "third RecordLastRun", reopened.Runs.RecordLastRun(ctx, "lever", first))
		assertLastRun(t, reopened.Runs, "lever", first)
	})

	t.Run("each source has its own moment", func(t *testing.T) {
		h := open(t)
		mustNil(t, "RecordLastRun lever", h.Runs.RecordLastRun(ctx, "lever", first))
		mustNil(t, "RecordLastRun github", h.Runs.RecordLastRun(ctx, "github", later))
		assertLastRun(t, h.Runs, "lever", first)
		assertLastRun(t, h.Runs, "github", later)
		assertNoLastRun(t, h.Runs, "jobicy")
	})

	t.Run("a moment is kept to the second and read in UTC", func(t *testing.T) {
		h := open(t)
		at := first.Add(900 * time.Millisecond).In(time.FixedZone("offset", -3*60*60))
		mustNil(t, "RecordLastRun", h.Runs.RecordLastRun(ctx, "lever", at))
		assertLastRun(t, h.Runs, "lever", first)
	})

	t.Run("a source with no name is refused", func(t *testing.T) {
		h := open(t)
		if err := h.Runs.RecordLastRun(ctx, "", first); err == nil {
			t.Fatal("RecordLastRun accepted a source with no name")
		}
		assertNoLastRun(t, h.Runs, "")
	})
}
