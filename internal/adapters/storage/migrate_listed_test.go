package storage

import (
	"io/fs"
	"testing"
	"testing/fstest"
)

func TestMigrateListedJobsKeepsStoredJobsFiltersAndDMs(t *testing.T) {
	db := foreignKeyDB(t)
	ctx := t.Context()
	files, err := fs.Sub(embeddedMigrations, "migrations")
	if err != nil {
		t.Fatalf("sub migrations: %v", err)
	}
	before := fstest.MapFS{}
	entries, err := fs.ReadDir(files, ".")
	if err != nil {
		t.Fatalf("read migrations: %v", err)
	}
	for _, entry := range entries[:12] {
		data, err := fs.ReadFile(files, entry.Name())
		if err != nil {
			t.Fatalf("read %s: %v", entry.Name(), err)
		}
		before[entry.Name()] = &fstest.MapFile{Data: data}
	}
	if err := applyMigrations(ctx, db, before); err != nil {
		t.Fatalf("applyMigrations up to 12: %v", err)
	}
	execAll(t, db,
		`INSERT INTO job (fingerprint, title, company, source_name, source_url, area,
			salary_kind, language, published_at, state, thread_id)
		VALUES ('fp-pub', 'Go', 'Acme', 'fixture', 'https://jobs.example/pub', 'backend',
			'none', 'en', 1700000000, 'published', 'thread-pub')`,
		`INSERT INTO job (fingerprint, title, company, source_name, source_url, area,
			salary_kind, language, published_at, state)
		VALUES ('fp-pending', 'Go', 'Acme', 'fixture', 'https://jobs.example/pending', 'backend',
			'none', 'en', 1700000000, 'pending')`,
		`INSERT INTO stack_language (fingerprint, language) VALUES ('fp-pub', 'Go')`,
		`INSERT INTO remote_country (fingerprint, country) VALUES ('fp-pub', 'BR')`,
		`INSERT INTO job_framework (fingerprint, framework) VALUES ('fp-pub', 'Nest.js')`,
		`INSERT INTO member_filter (user_id, include_no_stack) VALUES ('member-1', 0)`,
		`INSERT INTO member_filter_area (user_id, area) VALUES ('member-1', 'backend')`,
		`INSERT INTO pending_dm (user_id, fingerprint, created_at) VALUES ('member-1', 'fp-pub', 1700000000)`,
	)

	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	for query, want := range map[string]int{
		`SELECT COUNT(*) FROM job WHERE state = 'published' AND thread_id = 'thread-pub'`:            1,
		`SELECT COUNT(*) FROM job WHERE state = 'pending' AND thread_id IS NULL`:                     1,
		`SELECT COUNT(*) FROM stack_language`:                                                        1,
		`SELECT COUNT(*) FROM remote_country`:                                                        1,
		`SELECT COUNT(*) FROM job_framework`:                                                         1,
		`SELECT COUNT(*) FROM member_filter_area`:                                                    1,
		`SELECT COUNT(*) FROM pending_dm`:                                                            1,
		`SELECT COUNT(*) FROM member_filter WHERE include_no_stack = 0 AND include_missing_data = 1`: 1,
	} {
		var got int
		if err := db.QueryRowContext(ctx, query).Scan(&got); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		if got != want {
			t.Fatalf("%s = %d, want %d", query, got, want)
		}
	}
	execAll(t, db, `UPDATE job SET state = 'listed' WHERE fingerprint = 'fp-pending'`)
}
