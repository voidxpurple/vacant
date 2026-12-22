package storage

import (
	"io/fs"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	"vacant/internal/app"
	"vacant/internal/domain"
)

func migrationsUpToTen(t *testing.T) fs.FS {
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
		"0007_member_filters.sql",
		"0008_setup_log_channel.sql",
		"0009_setup_guide_post.sql",
		"0010_job_expiry.sql",
	} {
		data, err := fs.ReadFile(files, name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		out[name] = &fstest.MapFile{Data: data}
	}
	return out
}

func TestMigrateAddsMemberFilterLocationAndKeepsStoredFiltersAndPendingDMs(t *testing.T) {
	db := foreignKeyDB(t)
	ctx := t.Context()
	if err := applyMigrations(ctx, db, migrationsUpToTen(t)); err != nil {
		t.Fatalf("applyMigrations up to 10: %v", err)
	}
	execAll(t, db,
		`INSERT INTO job (
			fingerprint, title, company, source_name, source_url, apply_link, summary,
			contract_type, work_model, area, level, salary_kind, salary_currency,
			salary_min, salary_max, salary_period, country, remote_scope,
			remote_region, language, published_at, state, thread_id
		) VALUES (
			'fp-1', 'Backend Engineer', 'Acme', 'fixture',
			'https://jobs.example/1', '', '', 'employee', 'remote', 'backend',
			'senior', 'none', NULL, NULL, NULL, NULL, NULL, 'worldwide',
			NULL, 'en', 1700000000, 'published', 'thread-1'
		)`,
		`INSERT INTO member_filter (user_id, include_no_stack) VALUES ('member-1', 0)`,
		`INSERT INTO member_filter_stack (user_id, language) VALUES ('member-1', 'Go')`,
		`INSERT INTO member_filter_area (user_id, area) VALUES ('member-1', 'backend')`,
		`INSERT INTO member_filter_level (user_id, level) VALUES ('member-1', 'senior')`,
		`INSERT INTO member_filter_work_model (user_id, work_model) VALUES ('member-1', 'remote')`,
		`INSERT INTO member_filter_contract_type (user_id, contract_type) VALUES ('member-1', 'employee')`,
		`INSERT INTO pending_dm (user_id, fingerprint, created_at) VALUES ('member-1', 'fp-1', 1700000100)`,
	)

	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if !tableExists(t, db, "member_filter_location") {
		t.Fatal("expected table member_filter_location to exist")
	}

	clock := fixedClock(time.Unix(1700000200, 0).UTC())
	repo := NewMemberFilterRepository(db, clock)
	got, found, err := repo.ReadFilter(ctx, "member-1")
	if err != nil || !found {
		t.Fatalf("ReadFilter = (%+v, %v, %v)", got, found, err)
	}
	if got.IncludeNoStack ||
		!slices.Equal(got.Stacks, []domain.ProgrammingLanguage{domain.LanguageGo}) ||
		!slices.Equal(got.Areas, []domain.Area{domain.AreaBackend}) ||
		!slices.Equal(got.Levels, []domain.Level{domain.LevelSenior}) ||
		!slices.Equal(got.WorkModels, []domain.WorkModel{domain.WorkModelRemote}) ||
		!slices.Equal(got.ContractTypes, []domain.ContractType{domain.ContractEmployee}) ||
		len(got.Locations) != 0 {
		t.Fatalf("migrated filter = %+v", got)
	}

	pending, err := repo.PendingDMs(ctx)
	if err != nil || len(pending) != 1 || pending[0].UserID != "member-1" || pending[0].Fingerprint != "fp-1" {
		t.Fatalf("PendingDMs = (%+v, %v), want preserved pending DM", pending, err)
	}

	if err := repo.ReplaceLocations(ctx, "member-1", []app.NotifyLocation{app.NotifyLocationBrazil}); err != nil {
		t.Fatalf("ReplaceLocations: %v", err)
	}
	updated, found, err := repo.ReadFilter(ctx, "member-1")
	if err != nil || !found || !slices.Equal(updated.Locations, []app.NotifyLocation{app.NotifyLocationBrazil}) {
		t.Fatalf("after ReplaceLocations = (%+v, %v, %v)", updated, found, err)
	}
}
