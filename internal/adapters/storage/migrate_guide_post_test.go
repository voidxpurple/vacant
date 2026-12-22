package storage

import (
	"io/fs"
	"testing"
	"testing/fstest"
)

func migrationsUpToEight(t *testing.T) fs.FS {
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
	} {
		data, err := fs.ReadFile(files, name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		out[name] = &fstest.MapFile{Data: data}
	}
	return out
}

func TestMigrateAddsGuidePostColumnsAndKeepsExistingSetup(t *testing.T) {
	db := foreignKeyDB(t)
	ctx := t.Context()
	if err := applyMigrations(ctx, db, migrationsUpToEight(t)); err != nil {
		t.Fatalf("applyMigrations up to 8: %v", err)
	}
	execAll(t, db,
		`INSERT INTO setup (guild_id, forum_id, locale, log_channel_id) VALUES ('guild-1', 'forum-1', 'pt-BR', 'log-1')`,
	)

	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	records := NewSetupRecords(db)
	got, found, err := records.ReadSetup(ctx)
	if err != nil {
		t.Fatalf("ReadSetup: %v", err)
	}
	if !found || got.GuildID != "guild-1" || got.ForumID != "forum-1" || got.Locale != "pt-BR" ||
		got.LogChannelID != "log-1" || got.GuideThreadID != "" || got.GuideTextHash != "" {
		t.Fatalf("ReadSetup = %+v, %v; want existing row kept with empty guide fields", got, found)
	}
}
