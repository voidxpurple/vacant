package storage

import (
	"io/fs"
	"testing"
	"testing/fstest"

	"vacant/internal/app"
)

func migrationsUpToSeven(t *testing.T) fs.FS {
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
	} {
		data, err := fs.ReadFile(files, name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		out[name] = &fstest.MapFile{Data: data}
	}
	return out
}

func TestMigrateAddsLogChannelColumnAndKeepsExistingSetup(t *testing.T) {
	db := foreignKeyDB(t)
	ctx := t.Context()
	if err := applyMigrations(ctx, db, migrationsUpToSeven(t)); err != nil {
		t.Fatalf("applyMigrations up to 7: %v", err)
	}
	execAll(t, db,
		`INSERT INTO setup (guild_id, forum_id, locale) VALUES ('guild-1', 'forum-1', 'pt-BR')`,
	)

	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	records := NewSetupRecords(db)
	got, found, err := records.ReadSetup(ctx)
	if err != nil {
		t.Fatalf("ReadSetup: %v", err)
	}
	if !found || got.GuildID != "guild-1" || got.ForumID != "forum-1" || got.Locale != "pt-BR" || got.LogForumID != "" {
		t.Fatalf("ReadSetup = %+v, %v; want guild-1/forum-1/pt-BR with no log forum", got, found)
	}
}

func migrationsBefore(t *testing.T, stop string) fs.FS {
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
	for _, entry := range entries {
		if entry.Name() == stop {
			return out
		}
		data, err := fs.ReadFile(files, entry.Name())
		if err != nil {
			t.Fatalf("read %s: %v", entry.Name(), err)
		}
		out[entry.Name()] = &fstest.MapFile{Data: data}
	}
	t.Fatalf("no migration named %s", stop)
	return nil
}

func TestMigrateForgetsTheLogTextChannelAndKeepsTheRestOfTheSetup(t *testing.T) {
	db := foreignKeyDB(t)
	ctx := t.Context()
	if err := applyMigrations(ctx, db, migrationsBefore(t, "0015_setup_log_forum.sql")); err != nil {
		t.Fatalf("applyMigrations before 15: %v", err)
	}
	execAll(t, db,
		`INSERT INTO setup (guild_id, forum_id, locale, log_channel_id, guide_thread_id, guide_text_hash) `+
			`VALUES ('guild-1', 'forum-1', 'en', 'text-channel-1', 'guide-1', 'hash-1')`,
	)

	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	got, found, err := NewSetupRecords(db).ReadSetup(ctx)
	if err != nil {
		t.Fatalf("ReadSetup: %v", err)
	}
	want := app.SetupRecord{
		GuildID: "guild-1", ForumID: "forum-1", Locale: "en",
		GuideThreadID: "guide-1", GuideTextHash: "hash-1",
	}
	if !found || got != want {
		t.Fatalf("ReadSetup = %+v, %v; want %+v", got, found, want)
	}
}
