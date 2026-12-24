package storage_test

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"vacant/internal/adapters/storage"
	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

func TestPendingDMKeepsTheFiltersThatMatchedWhenItWasQueued(t *testing.T) {
	ctx := t.Context()
	clock := testkit.NewFakeClock(time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC))
	path := filepath.Join(t.TempDir(), "vacant.db")
	db := openFile(t, path)
	jobs := storage.NewJobRepository(db, clock)
	filters := storage.NewMemberFilterRepository(db, clock)
	listed := testkit.SparseJob(t, "fixture", "Backend Developer", "https://jobs.example/sparse")
	posted := testkit.ContractJob(t, "Backend Engineer", "https://jobs.example/1")
	filter := app.NewMemberFilter("member-1")
	filter.Stacks = posted.StackLanguages()
	filter.Areas = []domain.Area{posted.Area()}
	filter.WorkModels = []domain.WorkModel{posted.WorkModel()}
	filter.Locations = []app.NotifyLocation{app.JobNotifyLocation(posted)}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(jobs.SaveJob(ctx, listed))
	must(jobs.SaveJob(ctx, posted))
	must(filters.ReplaceStacks(ctx, "member-1", filter.Stacks))
	must(filters.ReplaceAreas(ctx, "member-1", filter.Areas))
	must(filters.ReplaceWorkModels(ctx, "member-1", filter.WorkModels))
	must(filters.ReplaceLocations(ctx, "member-1", filter.Locations))
	testkit.MustRecordThread(t, jobs, posted.Fingerprint(), "thread-1")
	queued, err := jobs.RecordListed(ctx, listed.Fingerprint())
	if err != nil || queued != 1 {
		t.Fatalf("RecordListed = %d, %v, want 1", queued, err)
	}

	must(filters.ReplaceStacks(ctx, "member-1", []domain.ProgrammingLanguage{domain.LanguageJava}))
	must(filters.ReplaceAreas(ctx, "member-1", nil))
	must(db.Close())

	pending, err := storage.NewMemberFilterRepository(openFile(t, path), clock).PendingDMs(ctx)
	if err != nil || len(pending) != 2 {
		t.Fatalf("PendingDMs = (%+v, %v), want 2 deliveries", pending, err)
	}
	if want := filter.MatchedFilters(posted); !slices.Equal(pending[0].Matched, want) {
		t.Fatalf("Matched of the posted job = %+v, want %+v", pending[0].Matched, want)
	}
	want := []app.MatchedFilter{
		{Filter: app.NotifyStacks},
		{Filter: app.NotifyAreas, Value: string(domain.AreaBackend)},
		{Filter: app.NotifyWorkModels},
		{Filter: app.NotifyLocations},
	}
	if !slices.Equal(pending[1].Matched, want) {
		t.Fatalf("Matched of the listed job = %+v, want %+v", pending[1].Matched, want)
	}
}
