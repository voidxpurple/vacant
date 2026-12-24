package storage_test

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"vacant/internal/adapters/storage"
	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

func readStoredFilter(t *testing.T, filters *storage.MemberFilterRepository, userID string) app.MemberFilter {
	t.Helper()
	filter, found, err := filters.ReadFilter(t.Context(), userID)
	if err != nil || !found {
		t.Fatalf("ReadFilter(%s) = (%+v, %v, %v), want a record", userID, filter, found, err)
	}
	return filter
}

func muteSources(t *testing.T, filters *storage.MemberFilterRepository, userID string, names ...string) {
	t.Helper()
	if err := filters.ReplaceMutedSources(t.Context(), userID, names); err != nil {
		t.Fatalf("ReplaceMutedSources(%s, %v): %v", userID, names, err)
	}
}

func filterByBackend(t *testing.T, filters *storage.MemberFilterRepository, userID string) {
	t.Helper()
	if err := filters.ReplaceAreas(t.Context(), userID, []domain.Area{domain.AreaBackend}); err != nil {
		t.Fatalf("ReplaceAreas(%s): %v", userID, err)
	}
}

func TestMutedSourcesSurviveARestartAndAreReplacedOnTheirOwn(t *testing.T) {
	clock := testkit.NewFakeClock(time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC))
	path := filepath.Join(t.TempDir(), "vacant.db")
	db := openFile(t, path)
	filters := storage.NewMemberFilterRepository(db, clock)
	filterByBackend(t, filters, "member-1")
	muteSources(t, filters, "member-1", "lever", "himalayas", "lever")
	if err := db.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	filters = storage.NewMemberFilterRepository(openFile(t, path), clock)
	got := readStoredFilter(t, filters, "member-1")
	if !slices.Equal(got.MutedSources, []string{"himalayas", "lever"}) ||
		!slices.Equal(got.Areas, []domain.Area{domain.AreaBackend}) {
		t.Fatalf("after a restart = %+v, want both mutes and the area", got)
	}

	muteSources(t, filters, "member-1")
	if got := readStoredFilter(t, filters, "member-1"); len(got.MutedSources) != 0 || len(got.Areas) != 1 {
		t.Fatalf("after unmuting = %+v, want only the area", got)
	}
}

func TestDeleteFilterDeletesTheMutedSources(t *testing.T) {
	clock := testkit.NewFakeClock(time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC))
	filters := storage.NewMemberFilterRepository(openFile(t, filepath.Join(t.TempDir(), "vacant.db")), clock)
	muteSources(t, filters, "member-1", "lever")

	if err := filters.DeleteFilter(t.Context(), "member-1"); err != nil {
		t.Fatalf("DeleteFilter: %v", err)
	}

	filterByBackend(t, filters, "member-1")
	if got := readStoredFilter(t, filters, "member-1"); len(got.MutedSources) != 0 {
		t.Fatalf("after delete = %+v, want no muted source", got)
	}
}

func TestMutedSourcesNeedAMember(t *testing.T) {
	clock := testkit.NewFakeClock(time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC))
	filters := storage.NewMemberFilterRepository(openFile(t, filepath.Join(t.TempDir(), "vacant.db")), clock)

	if err := filters.ReplaceMutedSources(t.Context(), "", []string{"lever"}); !errors.Is(err, app.ErrInvalidMemberFilter) {
		t.Fatalf("ReplaceMutedSources('') = %v, want ErrInvalidMemberFilter", err)
	}
}

func TestAJobOfAMutedSourceQueuesADMOnlyForTheOtherMatchingMembers(t *testing.T) {
	clock := testkit.NewFakeClock(time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC))
	db := openFile(t, filepath.Join(t.TempDir(), "vacant.db"))
	jobs := storage.NewJobRepository(db, clock)
	filters := storage.NewMemberFilterRepository(db, clock)
	filterByBackend(t, filters, "member-1")
	filterByBackend(t, filters, "member-2")
	muteSources(t, filters, "member-1", "lever")
	muteSources(t, filters, "only-muted", "himalayas")

	muted := testkit.ContractJobFrom(t, "lever", "Backend Engineer", "https://jobs.example/muted")
	other := testkit.ContractJobFrom(t, "jobicy", "Backend Developer", "https://jobs.example/other")
	for thread, job := range map[string]domain.Job{"thread-1": muted, "thread-2": other} {
		if err := jobs.SaveJob(t.Context(), job); err != nil {
			t.Fatalf("SaveJob: %v", err)
		}
		testkit.MustRecordThread(t, jobs, job.Fingerprint(), thread)
	}

	pending, err := filters.PendingDMs(t.Context())
	if err != nil {
		t.Fatalf("PendingDMs: %v", err)
	}
	receivers := map[domain.Fingerprint][]string{}
	for _, dm := range pending {
		receivers[dm.Fingerprint] = append(receivers[dm.Fingerprint], dm.UserID)
	}
	if got := receivers[muted.Fingerprint()]; !slices.Equal(got, []string{"member-2"}) {
		t.Fatalf("receivers of the muted source = %v, want only member-2", got)
	}
	if got := receivers[other.Fingerprint()]; !slices.Equal(got, []string{"member-1", "member-2"}) {
		t.Fatalf("receivers of the other source = %v, want both members", got)
	}
}
