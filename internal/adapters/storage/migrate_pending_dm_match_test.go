package storage

import (
	"io/fs"
	"testing"
	"testing/fstest"
	"time"
)

func migrationsBeforePendingDMMatch(t *testing.T) fs.FS {
	t.Helper()
	files, err := fs.Sub(embeddedMigrations, "migrations")
	if err != nil {
		t.Fatalf("sub migrations: %v", err)
	}
	entries, err := fs.ReadDir(files, ".")
	if err != nil {
		t.Fatalf("read migrations: %v", err)
	}
	before := fstest.MapFS{}
	for _, entry := range entries[:19] {
		data, err := fs.ReadFile(files, entry.Name())
		if err != nil {
			t.Fatalf("read %s: %v", entry.Name(), err)
		}
		before[entry.Name()] = &fstest.MapFile{Data: data}
	}
	return before
}

func TestMigratePendingDMMatchKeepsPendingDMsWithNoMatchedFilter(t *testing.T) {
	db := foreignKeyDB(t)
	ctx := t.Context()
	if err := applyMigrations(ctx, db, migrationsBeforePendingDMMatch(t)); err != nil {
		t.Fatalf("applyMigrations up to 19: %v", err)
	}
	execAll(t, db,
		`INSERT INTO job (fingerprint, title, company, source_name, source_url, area,
			salary_kind, language, published_at, state, thread_id)
		VALUES ('fp-pub', 'Go', 'Acme', 'lever', 'https://jobs.example/pub', 'backend',
			'none', 'en', 1700000000, 'published', 'thread-pub')`,
		`INSERT INTO member_filter (user_id) VALUES ('member-1')`,
		`INSERT INTO member_filter_area (user_id, area) VALUES ('member-1', 'backend')`,
		`INSERT INTO pending_dm (user_id, fingerprint, created_at) VALUES ('member-1', 'fp-pub', 1700000000)`,
	)

	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	repo := NewMemberFilterRepository(db, fixedClock(time.Unix(1700000100, 0).UTC()))
	pending, err := repo.PendingDMs(ctx)
	if err != nil || len(pending) != 1 || pending[0].ThreadID != "thread-pub" || len(pending[0].Matched) != 0 {
		t.Fatalf("PendingDMs = (%+v, %v), want the stored delivery with no matched filter", pending, err)
	}
	for _, statement := range []string{
		`INSERT INTO pending_dm_match (user_id, fingerprint, position, filter) VALUES ('member-1', 'fp-pub', 0, 'muted_sources')`,
		`INSERT INTO pending_dm_match (user_id, fingerprint, position, filter, value) VALUES ('member-1', 'fp-pub', 0, 'areas', '')`,
		`INSERT INTO pending_dm_match (user_id, fingerprint, position, filter) VALUES ('member-1', 'fp-pub', -1, 'areas')`,
		`INSERT INTO pending_dm_match (user_id, fingerprint, position, filter) VALUES ('member-2', 'fp-pub', 0, 'areas')`,
	} {
		if result, err := db.ExecContext(ctx, statement); err == nil {
			t.Fatalf("%s = %v, want it refused", statement, result)
		}
	}
}

func TestRemovingAPendingDMRemovesItsMatchedFilters(t *testing.T) {
	db := foreignKeyDB(t)
	ctx := t.Context()
	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	execAll(t, db,
		`INSERT INTO job (fingerprint, title, company, source_name, source_url, area,
			salary_kind, language, published_at, state, thread_id)
		VALUES ('fp-pub', 'Go', 'Acme', 'lever', 'https://jobs.example/pub', 'backend',
			'none', 'en', 1700000000, 'published', 'thread-pub')`,
		`INSERT INTO member_filter (user_id) VALUES ('member-1')`,
		`INSERT INTO pending_dm (user_id, fingerprint, created_at) VALUES ('member-1', 'fp-pub', 1700000000)`,
		`INSERT INTO pending_dm_match (user_id, fingerprint, position, filter) VALUES ('member-1', 'fp-pub', 0, 'areas')`,
	)

	repo := NewMemberFilterRepository(db, fixedClock(time.Unix(1700000100, 0).UTC()))
	if err := repo.RemovePendingDM(ctx, "member-1", "fp-pub"); err != nil {
		t.Fatalf("RemovePendingDM: %v", err)
	}

	if left := textRows(t, db, "SELECT filter FROM pending_dm_match"); len(left) != 0 {
		t.Fatalf("matched filters left = %v, want none", left)
	}
}
