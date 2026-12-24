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

func recordThread(t *testing.T, repo app.JobRepository, fingerprint domain.Fingerprint, threadID string) int {
	t.Helper()
	queued, err := repo.RecordThread(t.Context(), fingerprint, threadID)
	if err != nil {
		t.Fatalf("RecordThread(%s): %v", threadID, err)
	}
	return queued
}

func migrationsUpToEleven(t *testing.T) fs.FS {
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
		"0011_member_filter_location.sql",
	} {
		data, err := fs.ReadFile(files, name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		out[name] = &fstest.MapFile{Data: data}
	}
	return out
}

func TestMigrateOptionalJobFieldsPreservesStoredJobsFiltersAndDMs(t *testing.T) {
	db := foreignKeyDB(t)
	ctx := t.Context()
	if err := applyMigrations(ctx, db, migrationsUpToEleven(t)); err != nil {
		t.Fatalf("applyMigrations up to 11: %v", err)
	}
	execAll(t, db,
		`INSERT INTO job (
			fingerprint, title, company, source_name, source_url, apply_link, summary,
			contract_type, work_model, area, level, salary_kind, salary_currency,
			salary_min, salary_max, salary_period, country, remote_scope,
			remote_region, language, published_at, expires_at, state, thread_id
		) VALUES (
			'fp-pub', 'Go Backend', 'Acme', 'fixture',
			'https://jobs.example/pub', '', 'Summary', 'employee', 'remote', 'backend',
			'senior', 'fixed', 'USD', 5000, 5000, 'hour', NULL, 'countries',
			NULL, 'en', 1700000000, 1700086400, 'published', 'thread-pub'
		)`,
		`INSERT INTO stack_language (fingerprint, language) VALUES ('fp-pub', 'Go')`,
		`INSERT INTO remote_country (fingerprint, country) VALUES ('fp-pub', 'BR')`,
		`INSERT INTO job (
			fingerprint, title, company, source_name, source_url, apply_link, summary,
			contract_type, work_model, area, level, salary_kind, salary_currency,
			salary_min, salary_max, salary_period, country, remote_scope,
			remote_region, language, published_at, expires_at, state, thread_id
		) VALUES (
			'fp-pend', 'Nest Backend', 'Beta', 'fixture',
			'https://jobs.example/pend', '', '', 'contractor', 'onsite', 'backend',
			'mid', 'none', NULL, NULL, NULL, NULL, 'BR', NULL,
			NULL, 'pt', 1700000050, NULL, 'pending', NULL
		)`,
		`INSERT INTO job_framework (fingerprint, framework) VALUES ('fp-pend', 'Nest.js')`,
		`INSERT INTO member_filter (user_id, include_no_stack) VALUES ('member-1', 1)`,
		`INSERT INTO member_filter_area (user_id, area) VALUES ('member-1', 'backend')`,
		`INSERT INTO member_filter_location (user_id, location) VALUES ('member-1', 'brazil')`,
		`INSERT INTO pending_dm (user_id, fingerprint, created_at) VALUES ('member-1', 'fp-pub', 1700000100)`,
	)

	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	clock := fixedClock(time.Unix(1700000200, 0).UTC())
	jobs := NewJobRepository(db, clock)
	filters := NewMemberFilterRepository(db, clock)

	published, err := jobs.IsPublished(ctx, "fp-pub")
	if err != nil || !published {
		t.Fatalf("IsPublished(fp-pub) = (%v, %v), want (true, nil)", published, err)
	}
	pending, err := jobs.PendingJobs(ctx, "fixture")
	if err != nil || len(pending) != 1 || pending[0].Job.SourceURL() != "https://jobs.example/pend" ||
		!slices.Equal(pending[0].Frameworks, []domain.Framework{domain.FrameworkNestJS}) {
		t.Fatalf("PendingJobs = (%+v, %v)", pending, err)
	}
	filter, found, err := filters.ReadFilter(ctx, "member-1")
	if err != nil || !found || !slices.Equal(filter.Areas, []domain.Area{domain.AreaBackend}) ||
		!slices.Equal(filter.Locations, []app.NotifyLocation{app.NotifyLocationBrazil}) {
		t.Fatalf("ReadFilter = (%+v, %v, %v)", filter, found, err)
	}

	lang, err := domain.NewContentLanguage("en")
	if err != nil {
		t.Fatalf("NewContentLanguage: %v", err)
	}
	minimal, err := domain.NewJob(domain.JobCandidate{
		Title:       "Backend Minimal",
		Company:     "Gamma",
		SourceName:  "fixture",
		SourceURL:   "https://jobs.example/minimal",
		Area:        domain.AreaBackend,
		Language:    lang,
		PublishedAt: time.Unix(1700000150, 0).UTC(),
	})
	if err != nil {
		t.Fatalf("NewJob minimal: %v", err)
	}
	if err := jobs.SavePending(ctx, minimal, nil); err != nil {
		t.Fatalf("SavePending minimal: %v", err)
	}

	pendingAfter, err := jobs.PendingJobs(ctx, "fixture")
	if err != nil || len(pendingAfter) != 2 || pendingAfter[0].Job.Fingerprint() != minimal.Fingerprint() {
		t.Fatalf("PendingJobs after minimal = (%+v, %v)", pendingAfter, err)
	}
	gotMinimal := pendingAfter[0].Job
	if gotMinimal.ContractType() != "" || gotMinimal.WorkModel() != "" ||
		gotMinimal.Level() != "" || !gotMinimal.Location().IsZero() || gotMinimal.MissingFields() != 5 {
		t.Fatalf("rebuilt minimal = %+v (missing=%d)", gotMinimal, gotMinimal.MissingFields())
	}

	if err := filters.ReplaceLocations(ctx, "member-1", nil); err != nil {
		t.Fatalf("ReplaceLocations: %v", err)
	}
	recordThread(t, jobs, minimal.Fingerprint(), "thread-min")

	dms, err := filters.PendingDMs(ctx)
	if err != nil || len(dms) != 2 {
		t.Fatalf("PendingDMs = (%+v, %v), want 2", dms, err)
	}
	if dms[0].Fingerprint != "fp-pub" || dms[0].MissingFields != 0 ||
		dms[1].Fingerprint != minimal.Fingerprint() || dms[1].MissingFields != 5 {
		t.Fatalf("PendingDMs order = %+v, want fp-pub (0 missing) then minimal (5 missing)", dms)
	}
}
