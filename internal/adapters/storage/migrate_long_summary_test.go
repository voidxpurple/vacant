package storage

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

type stillClock struct{}

func (stillClock) Now() time.Time { return time.Unix(1700000000, 0) }

func migrationsUpToSixteen(t *testing.T) fs.FS {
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
	for _, entry := range entries[:16] {
		data, err := fs.ReadFile(files, entry.Name())
		if err != nil {
			t.Fatalf("read %s: %v", entry.Name(), err)
		}
		out[entry.Name()] = &fstest.MapFile{Data: data}
	}
	return out
}

func TestMigrateLongSummaryKeepsEveryStoredJobAndMarksTheOlderPostsAsClassic(t *testing.T) {
	db := foreignKeyDB(t)
	ctx := t.Context()
	if err := applyMigrations(ctx, db, migrationsUpToSixteen(t)); err != nil {
		t.Fatalf("applyMigrations up to 16: %v", err)
	}
	execAll(t, db,
		`INSERT INTO job (fingerprint, title, company, source_name, source_url, apply_link, summary,
			contract_type, work_model, area, level, salary_kind, salary_currency, salary_min, salary_max,
			salary_period, country, language, published_at, expires_at, state, thread_id,
			missed_runs, gone_at, action_state, action_attempts, action_steps)
		VALUES ('fp-gone', 'Ops', 'Acme', 'fixture', 'https://jobs.example/gone', 'https://jobs.example/apply',
			'Run it', 'employee', 'onsite', 'dba', 'mid', 'range', 'BRL', 100, 200, 'month', 'BR', 'en',
			1700000000, 1700000500, 'published', 'thread-gone', 2, 1700000400, 'pending', 3, 1)`,
		`INSERT INTO job (fingerprint, title, company, source_name, source_url, area,
			salary_kind, remote_scope, work_model, language, published_at, state)
		VALUES ('fp-pending', 'Go', 'Acme', 'fixture', 'https://jobs.example/pending', 'ai',
			'none', 'countries', 'remote', 'en', 1700000000, 'pending')`,
		`INSERT INTO job (fingerprint, title, company, source_name, source_url, area,
			salary_kind, language, published_at, state)
		VALUES ('fp-listed', 'Go', 'Acme', 'fixture', 'https://jobs.example/listed', 'data',
			'none', 'en', 1700000000, 'listed')`,
		`INSERT INTO stack_language (fingerprint, language) VALUES ('fp-gone', 'Go')`,
		`INSERT INTO remote_country (fingerprint, country) VALUES ('fp-pending', 'BR')`,
		`INSERT INTO job_framework (fingerprint, framework) VALUES ('fp-pending', 'Nest.js')`,
		`INSERT INTO member_filter (user_id, include_no_stack, include_missing_data) VALUES ('member-1', 0, 0)`,
		`INSERT INTO pending_dm (user_id, fingerprint, created_at) VALUES ('member-1', 'fp-gone', 1700000000)`,
	)

	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	for query, want := range map[string]int{
		`SELECT COUNT(*) FROM job`: 3,
		`SELECT COUNT(*) FROM job WHERE fingerprint = 'fp-gone' AND title = 'Ops' AND company = 'Acme'
			AND source_name = 'fixture' AND source_url = 'https://jobs.example/gone'
			AND apply_link = 'https://jobs.example/apply' AND summary = 'Run it'
			AND contract_type = 'employee' AND work_model = 'onsite' AND area = 'dba' AND level = 'mid'
			AND salary_kind = 'range' AND salary_currency = 'BRL' AND salary_min = 100 AND salary_max = 200
			AND salary_period = 'month' AND country = 'BR' AND language = 'en'
			AND published_at = 1700000000 AND expires_at = 1700000500 AND state = 'published'
			AND thread_id = 'thread-gone' AND missed_runs = 2 AND gone_at = 1700000400
			AND action_state = 'pending' AND action_attempts = 3 AND action_steps = 1`: 1,
		`SELECT COUNT(*) FROM job WHERE fingerprint = 'fp-gone' AND classic_post = 1`:              1,
		`SELECT COUNT(*) FROM job WHERE classic_post = 0 AND state IN ('pending', 'listed')`:       2,
		`SELECT COUNT(*) FROM job WHERE fingerprint = 'fp-pending' AND remote_scope = 'countries'`: 1,
		`SELECT COUNT(*) FROM stack_language WHERE fingerprint = 'fp-gone'`:                        1,
		`SELECT COUNT(*) FROM remote_country WHERE fingerprint = 'fp-pending'`:                     1,
		`SELECT COUNT(*) FROM job_framework WHERE fingerprint = 'fp-pending'`:                      1,
		`SELECT COUNT(*) FROM pending_dm WHERE fingerprint = 'fp-gone'`:                            1,
		`SELECT COUNT(*) FROM sqlite_schema WHERE name LIKE '%\_old' ESCAPE '\'`:                   0,
	} {
		var got int
		if err := db.QueryRowContext(ctx, query).Scan(&got); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		if got != want {
			t.Fatalf("%s = %d, want %d", query, got, want)
		}
	}
	execAll(t, db, `UPDATE job SET summary = '`+strings.Repeat("a", 1500)+`' WHERE fingerprint = 'fp-pending'`)
}

func TestMigrateLongSummaryKeepsTheIndexesOfTheJobTables(t *testing.T) {
	const indexes = `SELECT COALESCE(group_concat(name || ':' || sql, ';'), '')
		FROM (SELECT name, sql FROM sqlite_schema WHERE type = 'index' AND sql IS NOT NULL ORDER BY name)`
	before, after := foreignKeyDB(t), foreignKeyDB(t)
	if err := applyMigrations(t.Context(), before, migrationsUpToSixteen(t)); err != nil {
		t.Fatalf("applyMigrations up to 16: %v", err)
	}
	if err := Migrate(t.Context(), after); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	var want, got string
	if err := before.QueryRowContext(t.Context(), indexes).Scan(&want); err != nil {
		t.Fatalf("indexes before: %v", err)
	}
	if err := after.QueryRowContext(t.Context(), indexes).Scan(&got); err != nil {
		t.Fatalf("indexes after: %v", err)
	}

	if want == "" || got != want {
		t.Fatalf("indexes = %s\nwant %s", got, want)
	}
}

func TestPendingGoneActionsTellAClassicPostFromANewerOne(t *testing.T) {
	db := foreignKeyDB(t)
	ctx := t.Context()
	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	insert := func(fingerprint, classic string) {
		execAll(t, db, `INSERT INTO job (fingerprint, title, company, source_name, source_url, area,
				salary_kind, language, published_at, state, thread_id, gone_at, action_state, classic_post)
			VALUES ('`+fingerprint+`', 'Go', 'Acme', 'fixture', 'https://jobs.example/`+fingerprint+`', 'backend',
				'none', 'en', 1700000000, 'published', 'thread-`+fingerprint+`', 1700000400, 'pending', `+classic+`)`)
	}
	insert("older", "1")
	insert("newer", "0")

	pending, err := NewJobRepository(db, stillClock{}).PendingGoneActions(ctx, "fixture")
	if err != nil {
		t.Fatalf("PendingGoneActions: %v", err)
	}

	got := map[string]bool{}
	for _, gone := range pending {
		got[gone.ThreadID] = gone.ClassicPost
	}
	if len(got) != 2 || !got["thread-older"] || got["thread-newer"] {
		t.Fatalf("classic posts = %v, want only thread-older", got)
	}
}
