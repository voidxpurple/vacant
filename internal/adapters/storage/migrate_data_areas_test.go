package storage

import (
	"io/fs"
	"testing"
	"testing/fstest"
)

func migrationsUpToFifteen(t *testing.T) fs.FS {
	t.Helper()
	files, err := fs.Sub(embeddedMigrations, "migrations")
	if err != nil {
		t.Fatalf("sub migrations: %v", err)
	}
	entries, err := fs.ReadDir(files, ".")
	if err != nil {
		t.Fatalf("read migrations: %v", err)
	}
	out := fstest.MapFS{}
	for _, entry := range entries[:15] {
		data, err := fs.ReadFile(files, entry.Name())
		if err != nil {
			t.Fatalf("read %s: %v", entry.Name(), err)
		}
		out[entry.Name()] = &fstest.MapFile{Data: data}
	}
	return out
}

func TestMigrateDataAreasKeepsStoredJobsAndFiltersAndAcceptsTheNewAreas(t *testing.T) {
	db := foreignKeyDB(t)
	ctx := t.Context()
	if err := applyMigrations(ctx, db, migrationsUpToFifteen(t)); err != nil {
		t.Fatalf("applyMigrations up to 15: %v", err)
	}
	execAll(t, db,
		`INSERT INTO job (fingerprint, title, company, source_name, source_url, area,
			salary_kind, language, published_at, state, thread_id)
		VALUES ('fp-pub', 'Ops', 'Acme', 'fixture', 'https://jobs.example/pub', 'cloud',
			'none', 'en', 1700000000, 'published', 'thread-pub')`,
		`INSERT INTO job (fingerprint, title, company, source_name, source_url, area,
			salary_kind, language, published_at, state)
		VALUES ('fp-listed', 'Go', 'Acme', 'fixture', 'https://jobs.example/listed', 'infra-sre',
			'none', 'en', 1700000000, 'listed')`,
		`INSERT INTO stack_language (fingerprint, language) VALUES ('fp-pub', 'Go')`,
		`INSERT INTO remote_country (fingerprint, country) VALUES ('fp-pub', 'BR')`,
		`INSERT INTO job_framework (fingerprint, framework) VALUES ('fp-pub', 'Nest.js')`,
		`INSERT INTO member_filter (user_id, include_no_stack, include_missing_data) VALUES ('member-1', 0, 0)`,
		`INSERT INTO member_filter_area (user_id, area) VALUES ('member-1', 'devops')`,
		`INSERT INTO pending_dm (user_id, fingerprint, created_at) VALUES ('member-1', 'fp-pub', 1700000000)`,
	)

	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	for query, want := range map[string]int{
		`SELECT COUNT(*) FROM job WHERE area = 'cloud' AND state = 'published' AND thread_id = 'thread-pub'`: 1,
		`SELECT COUNT(*) FROM job WHERE area = 'infra-sre' AND state = 'listed'`:                             1,
		`SELECT COUNT(*) FROM stack_language`:                                                                1,
		`SELECT COUNT(*) FROM remote_country`:                                                                1,
		`SELECT COUNT(*) FROM job_framework`:                                                                 1,
		`SELECT COUNT(*) FROM member_filter_area WHERE area = 'devops'`:                                      1,
		`SELECT COUNT(*) FROM member_filter WHERE include_no_stack = 0`:                                      1,
		`SELECT COUNT(*) FROM pending_dm`:                                                                    1,
		`SELECT COUNT(*) FROM sqlite_schema WHERE name LIKE '%\_old' ESCAPE '\'`:                             0,
	} {
		var got int
		if err := db.QueryRowContext(ctx, query).Scan(&got); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		if got != want {
			t.Fatalf("%s = %d, want %d", query, got, want)
		}
	}
	for _, area := range []string{"data", "ai", "dba"} {
		execAll(t, db,
			`INSERT INTO job (fingerprint, title, company, source_name, source_url, area,
				salary_kind, language, published_at, state)
			VALUES ('fp-`+area+`', 'New', 'Acme', 'fixture', 'https://jobs.example/`+area+`', '`+area+`',
				'none', 'en', 1700000000, 'pending')`,
			`INSERT INTO member_filter_area (user_id, area) VALUES ('member-1', '`+area+`')`,
		)
	}
	execAll(t, db, `DELETE FROM member_filter WHERE user_id = 'member-1'`)
	var left int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM member_filter_area`).Scan(&left); err != nil || left != 0 {
		t.Fatalf("areas left = %d, %v; want the delete to cascade", left, err)
	}
}
