package storage_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"vacant/internal/adapters/storage"
	"vacant/internal/testkit"
)

func TestSetupRecordsPassTheContract(t *testing.T) {
	testkit.RunSetupRoleContract(t, func(tb testing.TB) testkit.SetupRoleHarness {
		path := filepath.Join(tb.TempDir(), "vacant.db")
		current := openFile(tb, path)
		records := storage.NewSetupRecords(current)
		return testkit.SetupRoleHarness{
			Setup: records,
			Roles: records,
			Reopen: func(tb testing.TB) testkit.SetupRoleHarness {
				if err := current.Close(); err != nil {
					tb.Fatalf("close: %v", err)
				}
				current = openFile(tb, path)
				reopened := storage.NewSetupRecords(current)
				return testkit.SetupRoleHarness{Setup: reopened, Roles: reopened}
			},
		}
	})
}

func TestSetupRecordsPassTheLogPostContract(t *testing.T) {
	testkit.RunLogPostContract(t, func(tb testing.TB) testkit.LogPostHarness {
		path := filepath.Join(tb.TempDir(), "vacant.db")
		current := openFile(tb, path)
		return testkit.LogPostHarness{
			Posts: storage.NewSetupRecords(current),
			Reopen: func(tb testing.TB) testkit.LogPostHarness {
				if err := current.Close(); err != nil {
					tb.Fatalf("close: %v", err)
				}
				current = openFile(tb, path)
				return testkit.LogPostHarness{Posts: storage.NewSetupRecords(current)}
			},
		}
	})
}

func TestSetupRecordsReportAClosedDatabaseForLogPosts(t *testing.T) {
	db := openFile(t, filepath.Join(t.TempDir(), "vacant.db"))
	records := storage.NewSetupRecords(db)
	if err := db.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if got, found, err := records.LogPostThread(t.Context(), "lever"); err == nil || found || got != "" {
		t.Fatalf("LogPostThread = %q %v %v, want an error", got, found, err)
	}
	if err := records.RecordLogPostThread(t.Context(), "lever", "thread-1"); err == nil {
		t.Fatal("RecordLogPostThread on a closed database gave no error")
	}
}

func TestSetupTableRefusesASecondRow(t *testing.T) {
	db := openFile(t, filepath.Join(t.TempDir(), "vacant.db"))
	result, err := db.ExecContext(context.Background(),
		"INSERT INTO setup (guild_id, forum_id, locale) VALUES ('g1', 'f1', 'en')")
	if err != nil {
		t.Fatalf("first setup row: %v", err)
	}
	if rows, err := result.RowsAffected(); err != nil || rows != 1 {
		t.Fatalf("first setup row: %d rows, %v", rows, err)
	}
	assertRefused(t, db, "INSERT INTO setup (guild_id, forum_id, locale) VALUES ('g2', 'f2', 'en')")
}

func TestSetupTableRefusesAnUnknownLocale(t *testing.T) {
	db := openFile(t, filepath.Join(t.TempDir(), "vacant.db"))
	assertRefused(t, db, "INSERT INTO setup (guild_id, forum_id, locale) VALUES ('g1', 'f1', 'fr')")
}

func TestSetupTableRefusesAnEmptyLogChannelID(t *testing.T) {
	db := openFile(t, filepath.Join(t.TempDir(), "vacant.db"))
	assertRefused(t, db, "INSERT INTO setup (guild_id, forum_id, locale, log_channel_id) VALUES ('g1', 'f1', 'en', '')")
}

func TestSetupTableRefusesAnEmptyGuideThreadIDOrTextHash(t *testing.T) {
	db := openFile(t, filepath.Join(t.TempDir(), "vacant.db"))
	assertRefused(t, db, "INSERT INTO setup (guild_id, forum_id, locale, guide_thread_id) VALUES ('g1', 'f1', 'en', '')")
	assertRefused(t, db, "INSERT INTO setup (guild_id, forum_id, locale, guide_text_hash) VALUES ('g1', 'f1', 'en', '')")
}

func TestRoleTableRefusesAValueOfTheOtherKind(t *testing.T) {
	db := openFile(t, filepath.Join(t.TempDir(), "vacant.db"))
	for _, statement := range []string{
		"INSERT INTO role (kind, value, role_id) VALUES ('area', 'senior', 'r1')",
		"INSERT INTO role (kind, value, role_id) VALUES ('level', 'backend', 'r2')",
		"INSERT INTO role (kind, value, role_id) VALUES ('team', 'backend', 'r3')",
	} {
		assertRefused(t, db, statement)
	}
}

func assertRefused(t *testing.T, db *sql.DB, statement string) {
	t.Helper()
	result, err := db.ExecContext(context.Background(), statement)
	if err == nil {
		rows, countErr := result.RowsAffected()
		t.Fatalf("%q was accepted: %d rows, %v", statement, rows, countErr)
	}
}
