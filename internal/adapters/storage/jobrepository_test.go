package storage_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"vacant/internal/adapters/storage"
	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

func TestJobRepositoryPassesTheContract(t *testing.T) {
	testkit.RunJobRepositoryContract(t, func(tb testing.TB) testkit.RepositoryHarness {
		clock := testkit.NewFakeClock(time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC))
		path := filepath.Join(tb.TempDir(), "vacant.db")
		db := openFile(tb, path)
		current := db
		return testkit.RepositoryHarness{
			Repository: storage.NewJobRepository(db, clock),
			Clock:      clock,
			Rejections: func(tb testing.TB) []testkit.StoredRejection {
				return storedRejections(tb, current)
			},
			GoneAt: func(tb testing.TB, fingerprint domain.Fingerprint) time.Time {
				return storedGoneAt(tb, current, fingerprint)
			},
			Reopen: func(tb testing.TB) testkit.ContractRepository {
				if err := current.Close(); err != nil {
					tb.Fatalf("close: %v", err)
				}
				current = openFile(tb, path)
				return storage.NewJobRepository(current, clock)
			},
		}
	})
}

func TestCountJobsCountsTheStoredJobsAndReportsAFailure(t *testing.T) {
	db := openFile(t, filepath.Join(t.TempDir(), "vacant.db"))
	repository := storage.NewJobRepository(db, testkit.NewFakeClock(time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC)))
	before, err := repository.CountJobs(t.Context())
	if err != nil || before != 0 {
		t.Fatalf("CountJobs = %d, %v; want 0", before, err)
	}
	job := testkit.ContractJob(t, "Go Engineer", "https://jobs.example/1")
	if err := repository.SaveJob(t.Context(), job); err != nil {
		t.Fatalf("SaveJob: %v", err)
	}

	after, err := repository.CountJobs(t.Context())

	if err != nil || after != 1 {
		t.Fatalf("CountJobs = %d, %v; want 1", after, err)
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if got, err := repository.CountJobs(canceled); err == nil || got != 0 {
		t.Fatalf("CountJobs = %d, %v; want an error", got, err)
	}
}

func storedGoneAt(tb testing.TB, db *sql.DB, fingerprint domain.Fingerprint) time.Time {
	tb.Helper()
	var at sql.NullInt64
	err := db.QueryRowContext(context.Background(),
		"SELECT gone_at FROM job WHERE fingerprint = ?", string(fingerprint)).Scan(&at)
	if err != nil || !at.Valid {
		tb.Fatalf("read gone_at: %v (valid %v)", err, at.Valid)
	}
	return time.Unix(at.Int64, 0).UTC()
}

func openFile(tb testing.TB, path string) *sql.DB {
	tb.Helper()
	db, err := storage.Open(context.Background(), "file:"+path)
	if err != nil {
		tb.Fatalf("Open: %v", err)
	}
	tb.Cleanup(func() {
		if err := db.Close(); err != nil {
			tb.Errorf("close: %v", err)
		}
	})
	return db
}

func storedRejections(tb testing.TB, db *sql.DB) []testkit.StoredRejection {
	tb.Helper()
	rows, err := db.QueryContext(context.Background(),
		"SELECT source_name, source_url, reason, rejected_at FROM rejection ORDER BY source_name, source_url, reason")
	if err != nil {
		tb.Fatalf("query rejections: %v", err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			tb.Errorf("close rows: %v", err)
		}
	}()
	var out []testkit.StoredRejection
	for rows.Next() {
		var name, link, reason string
		var at int64
		if err := rows.Scan(&name, &link, &reason, &at); err != nil {
			tb.Fatalf("scan rejection: %v", err)
		}
		out = append(out, testkit.StoredRejection{
			Raw:    app.RawJob{SourceName: name, SourceURL: link},
			Reason: domain.RejectionReason(reason),
			At:     time.Unix(at, 0).UTC(),
		})
	}
	if err := rows.Err(); err != nil {
		tb.Fatalf("rows: %v", err)
	}
	return out
}

func TestJobRepositoryStoresTheJobFields(t *testing.T) {
	ctx := context.Background()
	db := openMemory(t)
	repo := storage.NewJobRepository(db, testkit.NewFakeClock(time.Unix(1, 0)))
	job := testkit.ContractJob(t, "Backend Developer", "https://jobs.example/1")
	if err := repo.SaveJob(ctx, job); err != nil {
		t.Fatalf("SaveJob: %v", err)
	}
	if got := countRows(t, db, "job"); got != 1 {
		t.Fatalf("job rows = %d, want 1", got)
	}
	if got := countRows(t, db, "stack_language"); got != 1 {
		t.Fatalf("stack_language rows = %d, want 1", got)
	}
	if got := countRows(t, db, "remote_country"); got != 1 {
		t.Fatalf("remote_country rows = %d, want 1", got)
	}
	var kind, lower, state string
	err := db.QueryRowContext(ctx,
		"SELECT salary_kind, salary_min, state FROM job WHERE fingerprint = ?", string(job.Fingerprint())).
		Scan(&kind, &lower, &state)
	if err != nil {
		t.Fatalf("read job: %v", err)
	}
	if kind != "range" || lower != "800000" || state != "pending" {
		t.Fatalf("stored kind=%q lower=%q state=%q", kind, lower, state)
	}
}

func TestJobRepositoryFailsOnAClosedDatabase(t *testing.T) {
	ctx := context.Background()
	db := openMemory(t)
	repo := storage.NewJobRepository(db, testkit.NewFakeClock(time.Unix(1, 0)))
	if err := db.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	job := testkit.ContractJob(t, "Backend Developer", "https://jobs.example/1")
	if published, err := repo.IsDuplicate(ctx, job.Fingerprint()); err == nil || published {
		t.Fatalf("IsPublished = %v, %v, want an error", published, err)
	}
	if err := repo.SaveJob(ctx, job); err == nil {
		t.Fatal("SaveJob: want an error")
	}
	if queued, err := repo.RecordThread(ctx, job.Fingerprint(), "t"); err == nil || queued != 0 {
		t.Fatal("RecordThread: want an error")
	}
	if inserted, err := repo.SaveRejection(ctx, app.RawJob{SourceName: "a", SourceURL: "b"}, domain.ReasonTitleMissing); err == nil || inserted {
		t.Fatalf("SaveRejection = %v, %v; want false, error", inserted, err)
	}
}

func TestJobRepositoryRecordThreadOfAnUnknownJobFails(t *testing.T) {
	repo := storage.NewJobRepository(openMemory(t), testkit.NewFakeClock(time.Unix(1, 0)))
	job := testkit.ContractJob(t, "Backend Developer", "https://jobs.example/1")
	if queued, err := repo.RecordThread(context.Background(), job.Fingerprint(), "t"); err == nil || queued != 0 {
		t.Fatal("RecordThread of an unknown job: want an error")
	}
}
