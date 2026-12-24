package testkit

import (
	"context"
	"testing"
	"time"

	"vacant/internal/app"
	"vacant/internal/domain"
)

func SparseJob(tb testing.TB, source, title, sourceURL string) domain.Job {
	tb.Helper()
	language, err := domain.NewContentLanguage("en")
	if err != nil {
		tb.Fatalf("NewContentLanguage: %v", err)
	}
	job, err := domain.NewJob(domain.JobCandidate{
		Title:       title,
		Company:     "Acme",
		SourceName:  source,
		SourceURL:   sourceURL,
		Area:        domain.AreaBackend,
		Level:       domain.LevelSenior,
		Language:    language,
		PublishedAt: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC),
	})
	if err != nil {
		tb.Fatalf("NewJob: %v", err)
	}
	return job
}

func runListedContract(t *testing.T, open func(tb testing.TB) RepositoryHarness) {
	t.Helper()
	ctx := context.Background()

	t.Run("a listed job is a duplicate, is not pending and is found by search after a reopen", func(t *testing.T) {
		h := open(t)
		job := SparseJob(t, "fixture", "Backend Developer", "https://jobs.example/sparse")
		mustNil(t, "SaveJob", h.Repository.SaveJob(ctx, job))
		queued, err := h.Repository.RecordListed(ctx, job.Fingerprint())
		mustNil(t, "RecordListed", err)
		if queued != 0 {
			t.Fatalf("queued = %d with no member filter, want 0", queued)
		}

		reopened := h.Reopen(t)
		mustNil(t, "SaveJob again", reopened.SaveJob(ctx, job))
		duplicate, err := reopened.IsDuplicate(ctx, job.Fingerprint())
		mustNil(t, "IsDuplicate", err)
		if !duplicate {
			t.Fatal("IsDuplicate = false for a listed job")
		}
		pending, err := reopened.PendingJobs(ctx, "fixture")
		mustNil(t, "PendingJobs", err)
		if len(pending) != 0 {
			t.Fatalf("PendingJobs = %+v, want none", pending)
		}
		result, err := reopened.SearchJobs(ctx, app.Query{Page: 1})
		mustNil(t, "SearchJobs", err)
		if len(result.Hits) != 1 || !result.Hits[0].Listed || result.Hits[0].ThreadID != "" {
			t.Fatalf("SearchJobs = %+v, want the listed job with no thread", result)
		}
	})

	t.Run("a search with missing data passes unknown fields unless it excludes them", func(t *testing.T) {
		h := open(t)
		full := ContractJob(t, "Full Developer", "https://jobs.example/full")
		mustNil(t, "SaveJob full", h.Repository.SaveJob(ctx, full))
		MustRecordThread(t, h.Repository, full.Fingerprint(), "thread-full")
		sparse := SparseJob(t, "fixture", "Sparse Developer", "https://jobs.example/sparse")
		mustNil(t, "SaveJob sparse", h.Repository.SaveJob(ctx, sparse))
		queued, err := h.Repository.RecordListed(ctx, sparse.Fingerprint())
		mustNil(t, "RecordListed", err)
		if queued != 0 {
			t.Fatalf("queued = %d with no member filter, want 0", queued)
		}

		country := mustContractCountry(t, "BR")
		for name, query := range map[string]app.Query{
			"level":         {Page: 1, Level: domain.LevelSenior},
			"work model":    {Page: 1, WorkModel: domain.WorkModelRemote},
			"contract type": {Page: 1, ContractType: domain.ContractEmployee},
			"country":       {Page: 1, Country: country},
		} {
			with, err := h.Repository.SearchJobs(ctx, query)
			mustNil(t, name, err)
			assertSearchHits(t, with, 2, 1, []domain.Fingerprint{full.Fingerprint(), sparse.Fingerprint()})
			query.ExcludeMissingData = true
			without, err := h.Repository.SearchJobs(ctx, query)
			mustNil(t, name+" excluding", err)
			assertSearchHits(t, without, 1, 1, []domain.Fingerprint{full.Fingerprint()})
		}
	})
}
