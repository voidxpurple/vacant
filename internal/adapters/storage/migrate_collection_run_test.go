package storage

import (
	"slices"
	"testing"
)

func TestMigrateCreatesTheCollectionRunTableInANewDatabase(t *testing.T) {
	db := foreignKeyDB(t)
	if err := Migrate(t.Context(), db); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if !tableExists(t, db, "collection_run") {
		t.Fatal("no collection_run table")
	}
}

func TestMigrateAddsTheCollectionRunTableAndKeepsTheStoredData(t *testing.T) {
	db := foreignKeyDB(t)
	ctx := t.Context()
	if err := applyMigrations(ctx, db, migrationsBefore(t, "0021_collection_run.sql")); err != nil {
		t.Fatalf("applyMigrations before 21: %v", err)
	}
	execAll(t, db,
		`INSERT INTO job (fingerprint, title, company, source_name, source_url, area,
			salary_kind, language, published_at, state, thread_id)
		VALUES ('fp-pub', 'Go', 'Acme', 'lever', 'https://jobs.example/pub', 'backend',
			'none', 'en', 1700000000, 'published', 'thread-pub')`,
		`INSERT INTO log_post (source_name, thread_id) VALUES ('lever', 'log-1')`,
	)

	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	if got := textRows(t, db, "SELECT fingerprint || ' ' || thread_id FROM job"); !slices.Equal(got, []string{"fp-pub thread-pub"}) {
		t.Fatalf("jobs = %v, want the stored job", got)
	}
	if got := textRows(t, db, "SELECT source_name || ' ' || thread_id FROM log_post"); !slices.Equal(got, []string{"lever log-1"}) {
		t.Fatalf("log posts = %v, want the stored post", got)
	}
	execAll(t, db, `INSERT INTO collection_run (source_name, ran_at) VALUES ('lever', 1700000000)`)
	for _, statement := range []string{
		`INSERT INTO collection_run (source_name, ran_at) VALUES ('lever', 1700000001)`,
		`INSERT INTO collection_run (source_name, ran_at) VALUES ('', 1700000000)`,
		`INSERT INTO collection_run (source_name) VALUES ('github')`,
	} {
		if result, err := db.ExecContext(ctx, statement); err == nil {
			t.Fatalf("%s = %v, want it refused", statement, result)
		}
	}
}
