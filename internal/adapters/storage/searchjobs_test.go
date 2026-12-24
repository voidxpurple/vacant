package storage_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"vacant/internal/adapters/storage"
	"vacant/internal/app"
	"vacant/internal/testkit"
)

func TestSearchMigrationCreatesExpectedIndexes(t *testing.T) {
	db := openMemory(t)
	indexes := scanStrings(t, db,
		"SELECT name FROM sqlite_master WHERE type = 'index' AND name LIKE 'job_search_%' ORDER BY name")
	want := []string{
		"job_search_area",
		"job_search_contract_type",
		"job_search_country",
		"job_search_level",
		"job_search_published_open",
		"job_search_remote_scope",
		"job_search_salary",
		"job_search_work_model",
	}
	if !slices.Equal(indexes, want) {
		t.Fatalf("search indexes = %v, want %v", indexes, want)
	}
}

func TestSearchQueriesUseIndexes(t *testing.T) {
	ctx := context.Background()
	db := openMemory(t)
	repo := storage.NewJobRepository(db, testkit.NewFakeClock(time.Unix(1, 0)))
	for i := range 30 {
		job := testkit.ContractJob(t, fmt.Sprintf("Go Backend %d", i), fmt.Sprintf("https://jobs.example/idx/%d", i))
		if err := repo.SaveJob(ctx, job); err != nil {
			t.Fatalf("SaveJob: %v", err)
		}
		testkit.MustRecordThread(t, repo, job.Fingerprint(), fmt.Sprintf("th-idx-%d", i))
	}

	cases := []struct {
		name      string
		query     string
		args      []any
		wantIndex string
	}{
		{
			name:      "open published browse",
			query:     "SELECT j.fingerprint FROM job j WHERE j.state IN ('published', 'listed') AND j.gone_at IS NULL ORDER BY j.published_at DESC, j.fingerprint ASC LIMIT 10",
			wantIndex: "job_search_published_open",
		},
		{
			name:      "area filter",
			query:     "SELECT COUNT(*) FROM job j WHERE j.state IN ('published', 'listed') AND j.gone_at IS NULL AND j.area = ?",
			args:      []any{"backend"},
			wantIndex: "job_search_area",
		},
		{
			name:      "level filter",
			query:     "SELECT COUNT(*) FROM job j WHERE j.state IN ('published', 'listed') AND j.gone_at IS NULL AND j.level = ?",
			args:      []any{"senior"},
			wantIndex: "job_search_level",
		},
		{
			name:      "work model filter",
			query:     "SELECT COUNT(*) FROM job j WHERE j.state IN ('published', 'listed') AND j.gone_at IS NULL AND j.work_model = ?",
			args:      []any{"remote"},
			wantIndex: "job_search_work_model",
		},
		{
			name:      "contract type filter",
			query:     "SELECT COUNT(*) FROM job j WHERE j.state IN ('published', 'listed') AND j.gone_at IS NULL AND j.contract_type = ?",
			args:      []any{"employee"},
			wantIndex: "job_search_contract_type",
		},
		{
			name: "salary filter",
			query: "SELECT COUNT(*) FROM job j WHERE j.state IN ('published', 'listed') AND j.gone_at IS NULL AND " +
				"j.salary_kind <> 'none' AND j.salary_currency = ? AND j.salary_period = ? AND j.salary_max >= ?",
			args:      []any{"BRL", "month", 800000},
			wantIndex: "job_search_salary",
		},
		{
			name:      "country index",
			query:     "SELECT COUNT(*) FROM job j WHERE j.state IN ('published', 'listed') AND j.gone_at IS NULL AND j.country IS NOT NULL AND j.country = ?",
			args:      []any{"BR"},
			wantIndex: "job_search_country",
		},
		{
			name:      "remote scope index",
			query:     "SELECT COUNT(*) FROM job j WHERE j.state IN ('published', 'listed') AND j.gone_at IS NULL AND j.remote_scope = 'region' AND j.remote_region = ?",
			args:      []any{"latam"},
			wantIndex: "job_search_remote_scope",
		},
		{
			name: "country filter",
			query: "SELECT COUNT(*) FROM job j WHERE j.state IN ('published', 'listed') AND j.gone_at IS NULL AND (" +
				"(j.country IS NOT NULL AND j.country = ?) OR " +
				"j.remote_scope = 'worldwide' OR " +
				"(j.remote_scope = 'countries' AND j.fingerprint IN (SELECT rc.fingerprint FROM remote_country rc WHERE rc.country = ?)) OR " +
				"(j.remote_scope = 'region' AND j.remote_region IN (?)))",
			args:      []any{"BR", "BR", "latam"},
			wantIndex: "remote_country_by_country",
		},
		{
			name: "language filter",
			query: "SELECT COUNT(*) FROM job j WHERE j.state IN ('published', 'listed') AND j.gone_at IS NULL AND " +
				"EXISTS (SELECT 1 FROM stack_language sl WHERE sl.fingerprint = j.fingerprint AND sl.language = ?)",
			args:      []any{"Go"},
			wantIndex: "stack_language_by_language",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rows, err := db.QueryContext(ctx, "EXPLAIN QUERY PLAN "+tc.query, tc.args...)
			if err != nil {
				t.Fatalf("EXPLAIN QUERY PLAN: %v", err)
			}
			var details []string
			for rows.Next() {
				var id, parent, notUsed int
				var detail string
				if err := rows.Scan(&id, &parent, &notUsed, &detail); err != nil {
					t.Fatalf("scan plan: %v", err)
				}
				details = append(details, detail)
			}
			if err := rows.Err(); err != nil {
				t.Fatalf("rows: %v", err)
			}
			if err := rows.Close(); err != nil {
				t.Fatalf("close rows: %v", err)
			}
			joined := strings.Join(details, " | ")
			if !strings.Contains(joined, tc.wantIndex) {
				t.Fatalf("plan = %q, want index %q", joined, tc.wantIndex)
			}
			if strings.Contains(joined, "SCAN j ") && !strings.Contains(joined, "USING INDEX") && !strings.Contains(joined, "USING COVERING INDEX") {
				t.Fatalf("plan = %q, unexpected full table scan", joined)
			}
		})
	}
}

func TestSearchJobsFailsOnAClosedDatabase(t *testing.T) {
	ctx := context.Background()
	db := openMemory(t)
	repo := storage.NewJobRepository(db, testkit.NewFakeClock(time.Unix(1, 0)))
	if err := db.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if res, err := repo.SearchJobs(ctx, app.Query{Page: 1}); err == nil || len(res.Hits) != 0 {
		t.Fatalf("SearchJobs = (%+v, %v), want an error", res, err)
	}
}

func TestSearchJobsFindsJobsMigratedFromEarlierSchema(t *testing.T) {
	ctx := context.Background()
	db := openMemory(t)
	repo := storage.NewJobRepository(db, testkit.NewFakeClock(time.Unix(1, 0)))
	job := testkit.ContractJob(t, "Backend Developer", "https://jobs.example/migrated")
	if err := repo.SaveJob(ctx, job); err != nil {
		t.Fatalf("SaveJob: %v", err)
	}
	testkit.MustRecordThread(t, repo, job.Fingerprint(), "thread-migrated")
	res, err := repo.SearchJobs(ctx, app.Query{Language: job.StackLanguages()[0], Page: 1})
	if err != nil {
		t.Fatalf("SearchJobs: %v", err)
	}
	if res.Total != 1 || len(res.Hits) != 1 || res.Hits[0].ThreadID != "thread-migrated" {
		t.Fatalf("res = %+v, want thread-migrated", res)
	}
}
