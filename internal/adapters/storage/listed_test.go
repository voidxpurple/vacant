package storage_test

import (
	"path/filepath"
	"testing"
	"time"

	"vacant/internal/adapters/storage"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

func TestListedJobsAndMissingDataChoiceInStorage(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "vacant.db")
	clock := testkit.NewFakeClock(time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC))
	db, err := storage.Open(ctx, path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	if err := storage.Migrate(ctx, db); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	jobs := storage.NewJobRepository(db, clock)
	filters := storage.NewMemberFilterRepository(db, clock)

	for _, member := range []string{"member-1", "member-2"} {
		if err := filters.ReplaceAreas(ctx, member, []domain.Area{domain.AreaBackend}); err != nil {
			t.Fatalf("ReplaceAreas %s: %v", member, err)
		}
	}
	if err := filters.SetIncludeMissingData(ctx, "member-2", false); err != nil {
		t.Fatalf("SetIncludeMissingData: %v", err)
	}
	for member, want := range map[string]bool{"member-1": true, "member-2": false} {
		got, found, err := filters.ReadFilter(ctx, member)
		if err != nil || !found || got.IncludeMissingData != want || !got.IncludeNoStack {
			t.Fatalf("ReadFilter(%s) = (%+v, %v, %v)", member, got, found, err)
		}
	}

	job := testkit.SparseJob(t, "fixture", "Backend Engineer", "https://jobs.example/sparse")
	if err := jobs.SaveJob(ctx, job); err != nil {
		t.Fatalf("SaveJob: %v", err)
	}
	for i, want := range []int{1, 0} {
		queued, err := jobs.RecordListed(ctx, job.Fingerprint())
		if err != nil || queued != want {
			t.Fatalf("RecordListed %d = (%d, %v), want %d", i, queued, err, want)
		}
	}
	pending, err := filters.PendingDMs(ctx)
	if err != nil || len(pending) != 1 || pending[0].UserID != "member-1" || !pending[0].Listed ||
		pending[0].ThreadID != "" || pending[0].SourceName != "fixture" || pending[0].SourceURL != job.SourceURL() {
		t.Fatalf("PendingDMs = (%+v, %v)", pending, err)
	}
	queued, err := jobs.RecordListed(ctx, "unknown")
	if err == nil || queued != 0 {
		t.Fatalf("RecordListed of an unknown job = (%d, %v), want an error", queued, err)
	}
}
