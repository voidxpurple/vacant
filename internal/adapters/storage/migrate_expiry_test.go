package storage

import (
	"io/fs"
	"slices"
	"testing"
	"testing/fstest"
)

func migrationsBeforeExpiry(t *testing.T) fs.FS {
	t.Helper()
	files, err := fs.Sub(embeddedMigrations, "migrations")
	if err != nil {
		t.Fatalf("sub migrations: %v", err)
	}
	names, err := fs.Glob(files, "000[1-9]_*.sql")
	if err != nil || len(names) != 9 {
		t.Fatalf("glob = %v, %v; want nine migrations", names, err)
	}
	out := fstest.MapFS{}
	for _, name := range names {
		data, err := fs.ReadFile(files, name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		out[name] = &fstest.MapFile{Data: data}
	}
	return out
}

func TestMigrateAddsTheExpiryDateAndKeepsEveryStoredJob(t *testing.T) {
	db := foreignKeyDB(t)
	ctx := t.Context()
	if err := applyMigrations(ctx, db, migrationsBeforeExpiry(t)); err != nil {
		t.Fatalf("applyMigrations up to 9: %v", err)
	}
	execAll(t, db,
		`INSERT INTO job (fingerprint, title, company, source_name, source_url, apply_link, contract_type,
			work_model, area, level, salary_kind, remote_scope, language, published_at, state, thread_id)
		VALUES ('fp-1', 'Backend Engineer', 'Acme', 'fixture', 'https://jobs.example/1',
			'https://jobs.example/apply/1', 'employee', 'remote', 'backend', 'mid', 'none', 'worldwide', 'pt',
			1797000000, 'published', 'thread-1')`,
		`INSERT INTO stack_language (fingerprint, language) VALUES ('fp-1', 'Go')`,
	)

	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	got := textRows(t, db, `SELECT fingerprint || ' ' || apply_link || ' ' || thread_id || ' ' ||
		(expires_at IS NULL) FROM job`)
	if want := []string{"fp-1 https://jobs.example/apply/1 thread-1 1"}; !slices.Equal(got, want) {
		t.Fatalf("jobs = %v, want %v", got, want)
	}
	if languages := textRows(t, db, "SELECT language FROM stack_language"); !slices.Equal(languages, []string{"Go"}) {
		t.Fatalf("stack = %v, want Go", languages)
	}
}
