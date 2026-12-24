package storage

import (
	"io/fs"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	"vacant/internal/domain"
)

func migrationsBeforeMutedSources(t *testing.T) fs.FS {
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
	for _, entry := range entries[:18] {
		data, err := fs.ReadFile(files, entry.Name())
		if err != nil {
			t.Fatalf("read %s: %v", entry.Name(), err)
		}
		before[entry.Name()] = &fstest.MapFile{Data: data}
	}
	return before
}

func TestMigrateMutedSourcesKeepsFiltersAndPendingDMsWithNoMutedSource(t *testing.T) {
	db := foreignKeyDB(t)
	ctx := t.Context()
	if err := applyMigrations(ctx, db, migrationsBeforeMutedSources(t)); err != nil {
		t.Fatalf("applyMigrations up to 18: %v", err)
	}
	execAll(t, db,
		`INSERT INTO job (fingerprint, title, company, source_name, source_url, area,
			salary_kind, language, published_at, state, thread_id)
		VALUES ('fp-pub', 'Go', 'Acme', 'lever', 'https://jobs.example/pub', 'backend',
			'none', 'en', 1700000000, 'published', 'thread-pub')`,
		`INSERT INTO member_filter (user_id, include_no_stack) VALUES ('member-1', 0)`,
		`INSERT INTO member_filter_area (user_id, area) VALUES ('member-1', 'backend')`,
		`INSERT INTO pending_dm (user_id, fingerprint, created_at) VALUES ('member-1', 'fp-pub', 1700000000)`,
	)

	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	repo := NewMemberFilterRepository(db, fixedClock(time.Unix(1700000100, 0).UTC()))
	got, found, err := repo.ReadFilter(ctx, "member-1")
	if err != nil || !found || got.IncludeNoStack || len(got.MutedSources) != 0 ||
		!slices.Equal(got.Areas, []domain.Area{domain.AreaBackend}) {
		t.Fatalf("ReadFilter = (%+v, %v, %v), want the stored filter with no muted source", got, found, err)
	}
	pending, err := repo.PendingDMs(ctx)
	if err != nil || len(pending) != 1 || pending[0].Fingerprint != "fp-pub" {
		t.Fatalf("PendingDMs = (%+v, %v), want the stored delivery", pending, err)
	}
	if result, err := db.ExecContext(ctx,
		`INSERT INTO member_filter_muted_source (user_id, source_name) VALUES ('member-1', '')`); err == nil {
		t.Fatalf("empty source name = %v, want it refused", result)
	}
}
