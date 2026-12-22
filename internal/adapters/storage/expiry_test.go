package storage_test

import (
	"slices"
	"testing"
	"time"

	"vacant/internal/adapters/storage"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

const keptLink = "https://jobs.example/apply/1?utm_source=api"

var expiryDate = time.Date(2027, time.January, 18, 0, 0, 0, 0, time.UTC)

func expiringJob(t *testing.T, url string, expiresAt time.Time) domain.Job {
	t.Helper()
	language, err := domain.NewContentLanguage("en")
	if err != nil {
		t.Fatalf("NewContentLanguage: %v", err)
	}
	job, err := domain.NewJobKeepingApplyLink(domain.JobCandidate{
		Title:        "Platform Engineer",
		Company:      "Globex",
		SourceName:   "fixture",
		SourceURL:    url,
		ApplyLink:    keptLink,
		ExpiresAt:    expiresAt,
		ContractType: domain.ContractContractor,
		WorkModel:    domain.WorkModelRemote,
		Area:         domain.AreaDevops,
		Level:        domain.LevelMid,
		Location:     domain.RemoteLocation(domain.WorldwideScope()),
		Language:     language,
		PublishedAt:  time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	return job
}

func expiredFingerprints(t *testing.T, repo *storage.JobRepository, now time.Time) []domain.Fingerprint {
	t.Helper()
	got, err := repo.ExpiredJobs(t.Context(), "fixture", now)
	if err != nil {
		t.Fatalf("ExpiredJobs: %v", err)
	}
	return got
}

func TestAStoredJobKeepsItsApplyLinkAndExpiryDate(t *testing.T) {
	ctx := t.Context()
	repo := storage.NewJobRepository(openMemory(t), testkit.NewFakeClock(time.Unix(1, 0)))
	job := expiringJob(t, "https://jobs.example/1", expiryDate)
	if err := repo.SaveJob(ctx, job); err != nil {
		t.Fatalf("SaveJob: %v", err)
	}

	pending, err := repo.PendingJobs(ctx, "fixture")
	if err != nil || len(pending) != 1 {
		t.Fatalf("PendingJobs = %+v, %v; want one job", pending, err)
	}

	got := pending[0].Job
	if got.ApplyLink() != keptLink || !got.ExpiresAt().Equal(expiryDate) {
		t.Fatalf("stored link = %q, expiry = %v; want %q and %v",
			got.ApplyLink(), got.ExpiresAt(), keptLink, expiryDate)
	}
}

func TestExpiredJobsListsOnlyOpenJobsOfTheSourceWhoseDateHasPassed(t *testing.T) {
	ctx := t.Context()
	repo := storage.NewJobRepository(openMemory(t), testkit.NewFakeClock(time.Unix(1, 0)))
	passed := expiringJob(t, "https://jobs.example/1", expiryDate)
	later := expiringJob(t, "https://jobs.example/2", expiryDate.Add(time.Hour))
	undated := expiringJob(t, "https://jobs.example/3", time.Time{})
	gone := expiringJob(t, "https://jobs.example/4", expiryDate)
	for _, job := range []domain.Job{passed, later, undated, gone} {
		if err := repo.SaveJob(ctx, job); err != nil {
			t.Fatalf("SaveJob: %v", err)
		}
	}
	if err := repo.MarkGone(ctx, gone.Fingerprint(), expiryDate); err != nil {
		t.Fatalf("MarkGone: %v", err)
	}

	got := expiredFingerprints(t, repo, expiryDate)

	if !slices.Equal(got, []domain.Fingerprint{passed.Fingerprint()}) {
		t.Fatalf("expired = %v, want only %s", got, passed.Fingerprint())
	}
	if other, err := repo.ExpiredJobs(ctx, "other", expiryDate); err != nil || len(other) != 0 {
		t.Fatalf("other source = %v, %v; want none", other, err)
	}
}

func TestRecordExpiryReplacesTheStoredDate(t *testing.T) {
	ctx := t.Context()
	repo := storage.NewJobRepository(openMemory(t), testkit.NewFakeClock(time.Unix(1, 0)))
	if err := repo.SaveJob(ctx, expiringJob(t, "https://jobs.example/1", time.Time{})); err != nil {
		t.Fatalf("SaveJob: %v", err)
	}

	if err := repo.RecordExpiry(ctx, expiringJob(t, "https://jobs.example/1", expiryDate)); err != nil {
		t.Fatalf("RecordExpiry: %v", err)
	}
	if got := expiredFingerprints(t, repo, expiryDate); len(got) != 1 {
		t.Fatalf("expired = %v, want the job", got)
	}

	renewed := expiringJob(t, "https://jobs.example/1", expiryDate.Add(time.Hour))
	if err := repo.RecordExpiry(ctx, renewed); err != nil {
		t.Fatalf("RecordExpiry: %v", err)
	}
	if got := expiredFingerprints(t, repo, expiryDate); len(got) != 0 {
		t.Fatalf("expired = %v, want none after the date moved", got)
	}
}

func TestExpiryOperationsReportAClosedDatabase(t *testing.T) {
	db := openMemory(t)
	repo := storage.NewJobRepository(db, testkit.NewFakeClock(time.Unix(1, 0)))
	if err := db.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	if err := repo.RecordExpiry(t.Context(), expiringJob(t, "https://jobs.example/1", expiryDate)); err == nil {
		t.Error("RecordExpiry on a closed database succeeded")
	}
	if got, err := repo.ExpiredJobs(t.Context(), "fixture", expiryDate); err == nil || got != nil {
		t.Errorf("ExpiredJobs on a closed database = %v, %v; want no job and an error", got, err)
	}
}
