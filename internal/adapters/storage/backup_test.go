package storage_test

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"vacant/internal/adapters/storage"
	"vacant/internal/testkit"
)

func TestBackupWritesASnapshotWithTheSameJobs(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	clock := testkit.NewFakeClock(time.Date(2026, 12, 2, 8, 30, 15, 0, time.UTC))
	db := openFile(t, filepath.Join(dir, "vacant.db"))
	repo := storage.NewJobRepository(db, clock)
	for _, link := range []string{"https://jobs.example/1", "https://jobs.example/2"} {
		if err := repo.SaveJob(ctx, testkit.ContractJob(t, "Backend Developer", link)); err != nil {
			t.Fatalf("SaveJob: %v", err)
		}
	}
	backups := filepath.Join(dir, "backups")
	if err := os.Mkdir(backups, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	path, err := storage.Backup(ctx, db, clock, backups)
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}

	want := filepath.Join(backups, "vacant-20261202T083015Z.db")
	if path != want {
		t.Fatalf("path = %q, want %q", path, want)
	}
	snapshot := openFile(t, path)
	if got := countRows(t, snapshot, "job"); got != 2 {
		t.Fatalf("snapshot job rows = %d, want 2", got)
	}
}

func TestRestoredSnapshotIsIntactAndNeedsNoMigration(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	clock := testkit.NewFakeClock(time.Date(2026, 12, 2, 8, 30, 15, 0, time.UTC))
	db := openFile(t, filepath.Join(dir, "vacant.db"))
	repo := storage.NewJobRepository(db, clock)
	for _, link := range []string{"https://jobs.example/1", "https://jobs.example/2"} {
		if err := repo.SaveJob(ctx, testkit.ContractJob(t, "Backend Developer", link)); err != nil {
			t.Fatalf("SaveJob: %v", err)
		}
	}
	snapshot, err := storage.Backup(ctx, db, clock, dir)
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	content, err := fs.ReadFile(os.DirFS(dir), filepath.Base(snapshot))
	if err != nil {
		t.Fatalf("read snapshot: %v", err)
	}
	volume := t.TempDir()
	restored := filepath.Join(volume, "vacant.db")
	if err := os.WriteFile(restored, content, 0o600); err != nil {
		t.Fatalf("copy snapshot: %v", err)
	}

	raw, err := sql.Open("sqlite", "file:"+restored)
	if err != nil {
		t.Fatalf("open restored file: %v", err)
	}
	versionBefore := userVersion(t, raw)
	if err := raw.Close(); err != nil {
		t.Fatalf("close restored file: %v", err)
	}
	opened := openFile(t, restored)

	var integrity string
	if err := opened.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&integrity); err != nil {
		t.Fatalf("integrity_check: %v", err)
	}
	if integrity != "ok" {
		t.Fatalf("integrity_check = %q, want ok", integrity)
	}
	wantVersion := len(migrationFiles(t))
	if versionBefore != wantVersion {
		t.Fatalf("user_version before open = %d, want %d", versionBefore, wantVersion)
	}
	if got := userVersion(t, opened); got != versionBefore {
		t.Fatalf("user_version after open = %d, want %d: a migration ran", got, versionBefore)
	}
	if got := countRows(t, opened, "job"); got != 2 {
		t.Fatalf("restored job rows = %d, want 2", got)
	}
}

func openWithData(t *testing.T) *sql.DB {
	t.Helper()
	db := openMemory(t)
	repo := storage.NewJobRepository(db, testkit.NewFakeClock(time.Unix(1, 0)))
	job := testkit.ContractJob(t, "Backend Developer", "https://jobs.example/1")
	if err := repo.SaveJob(context.Background(), job); err != nil {
		t.Fatalf("SaveJob: %v", err)
	}
	return db
}

func TestBackupSkipsADatabaseWithNoSetupRecordAndNoJob(t *testing.T) {
	dir := t.TempDir()

	path, err := storage.Backup(context.Background(), openMemory(t), testkit.NewFakeClock(time.Unix(1, 0)), dir)

	if !errors.Is(err, storage.ErrEmptyDatabase) || path != "" {
		t.Fatalf("Backup = %q, %v; want ErrEmptyDatabase", path, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("folder = %v, %v; want empty", entries, err)
	}
}

func TestBackupNameFollowsTheInjectedClock(t *testing.T) {
	ctx := context.Background()
	db := openWithData(t)
	dir := t.TempDir()
	first, err := storage.Backup(ctx, db, testkit.NewFakeClock(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)), dir)
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	second, err := storage.Backup(ctx, db, testkit.NewFakeClock(time.Date(2026, 1, 3, 3, 4, 5, 0, time.UTC)), dir)
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	if filepath.Base(first) != "vacant-20260102T030405Z.db" || filepath.Base(second) != "vacant-20260103T030405Z.db" {
		t.Fatalf("names = %q and %q", filepath.Base(first), filepath.Base(second))
	}
}

func TestBackupFailsWhenTheTargetExistsAndIsNotEmpty(t *testing.T) {
	ctx := context.Background()
	db := openWithData(t)
	dir := t.TempDir()
	clock := testkit.NewFakeClock(time.Date(2026, 12, 2, 8, 30, 15, 0, time.UTC))
	target := filepath.Join(dir, "vacant-20261202T083015Z.db")
	if err := os.WriteFile(target, []byte("existing"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	path, err := storage.Backup(ctx, db, clock, dir)

	if err == nil {
		t.Fatalf("Backup = %q, want an error", path)
	}
	info, statErr := os.Stat(target)
	if statErr != nil {
		t.Fatalf("stat: %v", statErr)
	}
	if info.Size() != int64(len("existing")) {
		t.Fatalf("target size = %d, want %d", info.Size(), len("existing"))
	}
}

func TestBackupFailsOnAMissingDirectory(t *testing.T) {
	clock := testkit.NewFakeClock(time.Unix(1, 0))
	missing := filepath.Join(t.TempDir(), "missing")
	path, err := storage.Backup(context.Background(), openWithData(t), clock, missing)
	if err == nil {
		t.Fatalf("Backup = %q, want an error", path)
	}
}
