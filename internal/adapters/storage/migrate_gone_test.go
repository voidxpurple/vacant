package storage

import (
	"context"
	"slices"
	"testing"
)

func TestMigrateKeepsExistingJobsOpenWithZeroMisses(t *testing.T) {
	db := foreignKeyDB(t)
	ctx := context.Background()
	if err := applyMigrations(ctx, db, firstMigrationOnly(t)); err != nil {
		t.Fatalf("first version: %v", err)
	}
	execAll(t, db,
		oldJob("one", "1", "onsite", "'BR'", "NULL", "NULL", ""),
		oldJob("two", "2", "remote", "NULL", "'worldwide'", "NULL", "Go"),
	)
	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	query := "SELECT fingerprint || '=' || missed_runs || '/' || ifnull(gone_at, 'open') || '/' ||" +
		" ifnull(action_state, 'none') || '/' || action_attempts || '/' || action_steps FROM job ORDER BY 1"
	want := []string{"one=0/open/none/0/0", "two=0/open/none/0/0"}
	if got := textRows(t, db, query); !slices.Equal(got, want) {
		t.Fatalf("jobs %v, want %v", got, want)
	}
}

func TestGoneColumnsRefuseWhatTheDataModelForbids(t *testing.T) {
	cases := []struct {
		name   string
		update string
	}{
		{"negative misses", "UPDATE job SET missed_runs = -1"},
		{"unknown action state", "UPDATE job SET gone_at = 1, action_state = 'lost'"},
		{"action state on an open job", "UPDATE job SET action_state = 'pending'"},
		{"gone job with a post and no action state", "UPDATE job SET gone_at = 1"},
		{"more than five attempts", "UPDATE job SET action_attempts = 6"},
		{"more than three steps", "UPDATE job SET action_steps = 4"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := foreignKeyDB(t)
			ctx := context.Background()
			if err := Migrate(ctx, db); err != nil {
				t.Fatalf("Migrate: %v", err)
			}
			execAll(t, db, "INSERT INTO job (fingerprint, title, company, source_name, source_url, contract_type,"+
				" work_model, area, level, salary_kind, country, language, published_at, state, thread_id)"+
				" VALUES ('one', 'Backend Engineer', 'Acme', 'fixture', 'http://127.0.0.1/1', 'employee',"+
				" 'onsite', 'backend', 'mid', 'none', 'BR', 'pt', 1797000000, 'published', '1')")
			if result, err := db.ExecContext(ctx, tc.update); err == nil {
				t.Fatalf("%q was accepted: %v", tc.update, result)
			}
		})
	}
}

func TestGoneColumnsAcceptAGoneJobWithAPost(t *testing.T) {
	db := foreignKeyDB(t)
	ctx := context.Background()
	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	execAll(t, db, "INSERT INTO job (fingerprint, title, company, source_name, source_url, contract_type,"+
		" work_model, area, level, salary_kind, country, language, published_at, state, thread_id)"+
		" VALUES ('one', 'Backend Engineer', 'Acme', 'fixture', 'http://127.0.0.1/1', 'employee',"+
		" 'onsite', 'backend', 'mid', 'none', 'BR', 'pt', 1797000000, 'published', '1')",
		"UPDATE job SET gone_at = 1, action_state = 'given-up', action_attempts = 5, action_steps = 3")
}
