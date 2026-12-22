package storage_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"vacant/internal/adapters/storage"
	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

func TestMemberFilterRepositoryPassesTheContract(t *testing.T) {
	testkit.RunMemberFilterContract(t, func(tb testing.TB) testkit.MemberFilterHarness {
		clock := testkit.NewFakeClock(time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC))
		path := filepath.Join(tb.TempDir(), "vacant.db")
		current := openFile(tb, path)

		makeHarness := func() testkit.MemberFilterHarness {
			repo := storage.NewJobRepository(current, clock)
			filters := storage.NewMemberFilterRepository(current, clock)
			return testkit.MemberFilterHarness{
				Jobs:       repo,
				Filters:    filters,
				Deliveries: filters,
				Clock:      clock,
				Reopen: func(tb testing.TB) testkit.MemberFilterHarness {
					if err := current.Close(); err != nil {
						tb.Fatalf("close: %v", err)
					}
					current = openFile(tb, path)
					repo := storage.NewJobRepository(current, clock)
					filters := storage.NewMemberFilterRepository(current, clock)
					return testkit.MemberFilterHarness{
						Jobs:       repo,
						Filters:    filters,
						Deliveries: filters,
						Clock:      clock,
					}
				},
			}
		}
		return makeHarness()
	})
}

func TestMemberFilterRepositoryEdgeCases(t *testing.T) {
	ctx := context.Background()
	clock := testkit.NewFakeClock(time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC))
	db := openFile(t, filepath.Join(t.TempDir(), "vacant.db"))
	repo := storage.NewMemberFilterRepository(db, clock)

	if got, found, err := repo.ReadFilter(ctx, "unknown"); err != nil || found || !got.IsEmpty() {
		t.Fatalf("ReadFilter(unknown) = (%+v, %v, %v), want (empty, false, nil)", got, found, err)
	}
	if got, found, err := repo.ReadFilter(ctx, ""); !errors.Is(err, app.ErrInvalidMemberFilter) || found || !got.IsEmpty() {
		t.Fatalf("ReadFilter('') = (%+v, %v, %v), want ErrInvalidMemberFilter", got, found, err)
	}
	if err := repo.SetIncludeNoStack(ctx, "", true); !errors.Is(err, app.ErrInvalidMemberFilter) {
		t.Fatalf("SetIncludeNoStack('') = %v, want ErrInvalidMemberFilter", err)
	}
	if err := repo.DeleteFilter(ctx, ""); !errors.Is(err, app.ErrInvalidMemberFilter) {
		t.Fatalf("DeleteFilter('') = %v, want ErrInvalidMemberFilter", err)
	}
	if err := repo.RemovePendingDM(ctx, "", "fp"); !errors.Is(err, app.ErrInvalidMemberFilter) {
		t.Fatalf("RemovePendingDM('') = %v, want ErrInvalidMemberFilter", err)
	}
	if err := repo.ReplaceAreas(ctx, "", nil); !errors.Is(err, app.ErrInvalidMemberFilter) {
		t.Fatalf("ReplaceAreas('') = %v, want ErrInvalidMemberFilter", err)
	}
	if err := repo.ReplaceAreas(ctx, "m1", []domain.Area{"not-an-area"}); !errors.Is(err, app.ErrInvalidMemberFilter) {
		t.Fatalf("ReplaceAreas(invalid) = %v, want ErrInvalidMemberFilter", err)
	}
	if err := repo.ReplaceLocations(ctx, "", nil); !errors.Is(err, app.ErrInvalidMemberFilter) {
		t.Fatalf("ReplaceLocations('') = %v, want ErrInvalidMemberFilter", err)
	}
	if err := repo.ReplaceLocations(ctx, "m1", []app.NotifyLocation{"mars"}); !errors.Is(err, app.ErrInvalidMemberFilter) {
		t.Fatalf("ReplaceLocations(invalid) = %v, want ErrInvalidMemberFilter", err)
	}

	if err := repo.ReplaceStacks(ctx, "m2", []domain.ProgrammingLanguage{domain.LanguageGo, domain.LanguageGo}); err != nil {
		t.Fatalf("ReplaceStacks: %v", err)
	}
	if err := repo.ReplaceAreas(ctx, "m1", []domain.Area{domain.AreaBackend}); err != nil {
		t.Fatalf("ReplaceAreas: %v", err)
	}
	all, err := repo.ListFilters(ctx)
	if err != nil {
		t.Fatalf("ListFilters: %v", err)
	}
	if len(all) != 2 || all[0].UserID != "m1" || all[1].UserID != "m2" || len(all[1].Stacks) != 1 {
		t.Fatalf("ListFilters = %+v", all)
	}
	if err := repo.DeleteFilter(ctx, "nonexistent"); err != nil {
		t.Fatalf("DeleteFilter(nonexistent): %v", err)
	}
	if err := repo.RemovePendingDM(ctx, "m1", "nonexistent"); err != nil {
		t.Fatalf("RemovePendingDM(nonexistent): %v", err)
	}
}

func TestRecordThreadCommitsThreadWhenDMQueuingFails(t *testing.T) {
	ctx := context.Background()
	clock := testkit.NewFakeClock(time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC))
	path := filepath.Join(t.TempDir(), "vacant.db")
	db := openFile(t, path)
	jobs := storage.NewJobRepository(db, clock)
	filters := storage.NewMemberFilterRepository(db, clock)

	if err := filters.ReplaceAreas(ctx, "member-1", []domain.Area{domain.AreaBackend}); err != nil {
		t.Fatalf("ReplaceAreas: %v", err)
	}
	job := testkit.ContractJob(t, "Backend Engineer", "https://jobs.example/savepoint")
	if err := jobs.SaveJob(ctx, job); err != nil {
		t.Fatalf("SaveJob: %v", err)
	}
	execSQL(t, db, `CREATE TRIGGER fail_pending_dm BEFORE INSERT ON pending_dm
		BEGIN
			SELECT RAISE(ABORT, 'queue boom');
		END`)

	err := jobs.RecordThread(ctx, job.Fingerprint(), "thread-sp")
	if !errors.Is(err, app.ErrDMsNotQueued) {
		t.Fatalf("RecordThread = %v, want ErrDMsNotQueued", err)
	}

	published, err := jobs.IsPublished(ctx, job.Fingerprint())
	if err != nil || !published {
		t.Fatalf("IsPublished = (%v, %v), want (true, nil)", published, err)
	}
	pending, err := filters.PendingDMs(ctx)
	if err != nil || len(pending) != 0 {
		t.Fatalf("PendingDMs = (%+v, %v), want empty", pending, err)
	}
}

func TestRecordThreadDoesNotWrapErrDMsNotQueuedWhenCommitFails(t *testing.T) {
	ctx := context.Background()
	clock := testkit.NewFakeClock(time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC))
	db := openFile(t, filepath.Join(t.TempDir(), "vacant.db"))
	jobs := storage.NewJobRepository(db, clock)
	filters := storage.NewMemberFilterRepository(db, clock)

	if err := filters.ReplaceAreas(ctx, "member-1", []domain.Area{domain.AreaBackend}); err != nil {
		t.Fatalf("ReplaceAreas: %v", err)
	}
	job := testkit.ContractJob(t, "Backend Engineer", "https://jobs.example/rollback")
	if err := jobs.SaveJob(ctx, job); err != nil {
		t.Fatalf("SaveJob: %v", err)
	}
	execSQL(t, db, `CREATE TRIGGER rollback_pending_dm BEFORE INSERT ON pending_dm
		BEGIN
			SELECT RAISE(ROLLBACK, 'tx boom');
		END`)

	err := jobs.RecordThread(ctx, job.Fingerprint(), "thread-rb")
	if err == nil {
		t.Fatal("RecordThread = nil, want error")
	}
	if errors.Is(err, app.ErrDMsNotQueued) {
		t.Fatalf("RecordThread = %v, must not wrap ErrDMsNotQueued when commit fails", err)
	}

	published, err := jobs.IsPublished(ctx, job.Fingerprint())
	if err != nil || published {
		t.Fatalf("IsPublished = (%v, %v), want (false, nil)", published, err)
	}
}

func TestUnknownStoredFilterValueIsSkippedWithoutFailingOthers(t *testing.T) {
	ctx := context.Background()
	clock := testkit.NewFakeClock(time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC))
	db := openFile(t, filepath.Join(t.TempDir(), "vacant.db"))
	jobs := storage.NewJobRepository(db, clock)
	filters := storage.NewMemberFilterRepository(db, clock)

	if err := filters.ReplaceAreas(ctx, "member-good", []domain.Area{domain.AreaBackend}); err != nil {
		t.Fatalf("ReplaceAreas: %v", err)
	}
	execSQL(t, db, "INSERT INTO member_filter (user_id, include_no_stack) VALUES ('member-bad', 1)")
	execSQL(t, db, "INSERT INTO member_filter_stack (user_id, language) VALUES ('member-bad', 'COBOL')")

	listed, err := filters.ListFilters(ctx)
	if err != nil {
		t.Fatalf("ListFilters: %v", err)
	}
	if len(listed) != 1 || listed[0].UserID != "member-good" {
		t.Fatalf("ListFilters = %+v, want only member-good", listed)
	}

	job := testkit.ContractJob(t, "Backend Engineer", "https://jobs.example/unknown-filter")
	if err := jobs.SaveJob(ctx, job); err != nil {
		t.Fatalf("SaveJob: %v", err)
	}
	if err := jobs.RecordThread(ctx, job.Fingerprint(), "thread-ok"); err != nil {
		t.Fatalf("RecordThread: %v", err)
	}
	pending, err := filters.PendingDMs(ctx)
	if err != nil {
		t.Fatalf("PendingDMs: %v", err)
	}
	if len(pending) != 1 || pending[0].UserID != "member-good" {
		t.Fatalf("PendingDMs = %+v, want only member-good", pending)
	}
}

func execSQL(tb testing.TB, db *sql.DB, query string) {
	tb.Helper()
	result, err := db.ExecContext(context.Background(), query)
	if err != nil {
		tb.Fatalf("exec %q: %v", query, err)
	}
	if n, err := result.RowsAffected(); err != nil || n < 0 {
		tb.Fatalf("rows affected %q: (%d, %v)", query, n, err)
	}
}
