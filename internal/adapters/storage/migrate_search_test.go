package storage

import (
	"context"
	"slices"
	"testing"
	"time"

	"vacant/internal/app"
	"vacant/internal/domain"
)

type fixedClock time.Time

func (c fixedClock) Now() time.Time { return time.Time(c) }

func TestMigrateAddsSearchIndexesAndFindsPreExistingJobs(t *testing.T) {
	db := foreignKeyDB(t)
	ctx := context.Background()
	if err := applyMigrations(ctx, db, firstMigrationOnly(t)); err != nil {
		t.Fatalf("first version: %v", err)
	}
	execAll(t, db,
		oldJob("open-go", "101", "remote", "NULL", "'countries'", "'BR'", "Go"),
		oldJob("other-ts", "102", "onsite", "'PT'", "NULL", "NULL", "TypeScript"),
	)
	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	gotIndexes := textRows(t, db,
		"SELECT name FROM sqlite_master WHERE type = 'index' AND name LIKE 'job_search_%' ORDER BY name")
	wantIndexes := []string{
		"job_search_area",
		"job_search_contract_type",
		"job_search_country",
		"job_search_level",
		"job_search_published_open",
		"job_search_remote_scope",
		"job_search_salary",
		"job_search_work_model",
	}
	if !slices.Equal(gotIndexes, wantIndexes) {
		t.Fatalf("search indexes = %v, want %v", gotIndexes, wantIndexes)
	}

	repo := NewJobRepository(db, fixedClock(time.Unix(1, 0)))
	country, err := domain.NewCountry("BR")
	if err != nil {
		t.Fatalf("NewCountry: %v", err)
	}
	res, err := repo.SearchJobs(ctx, app.Query{
		Language: domain.LanguageGo,
		Country:  country,
		Page:     1,
	})
	if err != nil {
		t.Fatalf("SearchJobs: %v", err)
	}
	if res.Total != 1 || len(res.Hits) != 1 || res.Hits[0].ThreadID != "101" {
		t.Fatalf("SearchJobs = %+v, want thread 101", res)
	}
}
