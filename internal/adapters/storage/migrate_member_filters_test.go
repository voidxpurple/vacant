package storage

import (
	"context"
	"io/fs"
	"testing"
	"testing/fstest"
)

func migrationsUpToSix(t *testing.T) fs.FS {
	t.Helper()
	files, err := fs.Sub(embeddedMigrations, "migrations")
	if err != nil {
		t.Fatalf("sub migrations: %v", err)
	}
	out := fstest.MapFS{}
	for _, name := range []string{
		"0001_jobs_and_rejections.sql",
		"0002_data_model.sql",
		"0003_setup_and_role.sql",
		"0004_gone_jobs.sql",
		"0005_search_indexes.sql",
		"0006_job_framework.sql",
	} {
		data, err := fs.ReadFile(files, name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		out[name] = &fstest.MapFile{Data: data}
	}
	return out
}

func TestMigrateAddsMemberFiltersAndKeepsExistingRows(t *testing.T) {
	db := foreignKeyDB(t)
	ctx := context.Background()
	if err := applyMigrations(ctx, db, migrationsUpToSix(t)); err != nil {
		t.Fatalf("applyMigrations up to 6: %v", err)
	}
	execAll(t, db,
		`INSERT INTO job (
			fingerprint, title, company, source_name, source_url, apply_link, summary,
			contract_type, work_model, area, level, salary_kind, salary_currency,
			salary_min, salary_max, salary_period, country, remote_scope,
			remote_region, language, published_at, state, thread_id
		) VALUES (
			'fp-existing', 'Backend Engineer', 'Acme', 'fixture',
			'https://jobs.example/1', '', '', 'employee', 'remote', 'backend',
			'senior', 'none', NULL, NULL, NULL, NULL, NULL, 'worldwide',
			NULL, 'en', 1700000000, 'published', 'thread-1'
		)`,
		`INSERT INTO stack_language (fingerprint, language) VALUES ('fp-existing', 'Go')`,
		`INSERT INTO job_framework (fingerprint, framework) VALUES ('fp-existing', 'Nest.js')`,
		`INSERT INTO setup (guild_id, forum_id, locale) VALUES ('guild-1', 'forum-1', 'en')`,
		`INSERT INTO role (kind, value, role_id) VALUES ('area', 'backend', 'role-1')`,
	)

	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	for _, table := range []string{
		"member_filter",
		"member_filter_stack",
		"member_filter_area",
		"member_filter_level",
		"member_filter_work_model",
		"member_filter_contract_type",
		"pending_dm",
	} {
		if !tableExists(t, db, table) {
			t.Fatalf("expected table %s to exist", table)
		}
	}

	if got := textRows(t, db, "SELECT fingerprint FROM job"); len(got) != 1 || got[0] != "fp-existing" {
		t.Fatalf("job rows = %v, want [fp-existing]", got)
	}
	if got := textRows(t, db, "SELECT language FROM stack_language"); len(got) != 1 || got[0] != "Go" {
		t.Fatalf("stack_language rows = %v, want [Go]", got)
	}
	if got := textRows(t, db, "SELECT framework FROM job_framework"); len(got) != 1 || got[0] != "Nest.js" {
		t.Fatalf("job_framework rows = %v, want [Nest.js]", got)
	}
	if got := textRows(t, db, "SELECT guild_id FROM setup"); len(got) != 1 || got[0] != "guild-1" {
		t.Fatalf("setup rows = %v, want [guild-1]", got)
	}
	if got := textRows(t, db, "SELECT role_id FROM role"); len(got) != 1 || got[0] != "role-1" {
		t.Fatalf("role rows = %v, want [role-1]", got)
	}
}
