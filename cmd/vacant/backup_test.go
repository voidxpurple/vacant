package main

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"vacant/internal/adapters/storage"
	"vacant/internal/app"
)

type backupRig struct {
	deps    backupDeps
	ctx     context.Context
	cancel  context.CancelFunc
	clock   *fixedClock
	logs    *bytes.Buffer
	sleeps  []time.Duration
	allowed int
}

func newBackupRig(t *testing.T, allowed int) *backupRig {
	t.Helper()
	dir := t.TempDir()
	db, err := storage.Open(context.Background(), storage.DSN(filepath.Join(dir, "vacant.db")))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close: %v", err)
		}
	})
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	writeSetupRecord(t, db, "guild")
	rig := &backupRig{
		ctx:     ctx,
		cancel:  cancel,
		clock:   &fixedClock{now: time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)},
		logs:    &bytes.Buffer{},
		allowed: allowed,
	}
	rig.deps = backupDeps{
		DB:       db,
		Dir:      backupDir(filepath.Join(dir, "vacant.db")),
		Interval: backupInterval,
		Keep:     backupKeep,
		Clock:    rig.clock,
		Sleep:    rig.sleep,
		Log:      slog.New(slog.NewTextHandler(rig.logs, nil)),
	}
	return rig
}

func writeSetupRecord(t *testing.T, db *sql.DB, guild string) {
	t.Helper()
	err := storage.NewSetupRecords(db).WriteSetup(context.Background(), app.SetupRecord{
		GuildID: guild, ForumID: "forum", Locale: app.LocaleEnglish,
	})
	if err != nil {
		t.Fatalf("WriteSetup: %v", err)
	}
}

func seedSetupFile(t *testing.T, path, guild string) {
	t.Helper()
	db, err := storage.Open(context.Background(), storage.DSN(path))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	writeSetupRecord(t, db, guild)
	if err := db.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
}

func TestRunBackupsSkipsADatabaseWithNoSetupRecordAndNoJob(t *testing.T) {
	rig := newBackupRig(t, 1)
	result, err := rig.deps.DB.ExecContext(context.Background(), "DELETE FROM setup")
	if err != nil || result == nil {
		t.Fatalf("delete: %v, %v", result, err)
	}
	uploads := 0
	rig.deps.Upload = func(context.Context, string) error {
		uploads++
		return nil
	}

	if err := runBackups(rig.ctx, rig.deps); !errors.Is(err, context.Canceled) {
		t.Fatalf("runBackups: %v", err)
	}

	if got := backupNames(t, rig.deps.Dir); len(got) != 0 || uploads != 0 {
		t.Fatalf("snapshots = %v, uploads = %d; want none", got, uploads)
	}
	if strings.Contains(rig.logs.String(), "level=ERROR") {
		t.Fatalf("logs = %s, want no error", rig.logs)
	}
}

func (r *backupRig) sleep(_ context.Context, d time.Duration) error {
	if len(r.sleeps) >= r.allowed {
		r.cancel()
		return context.Canceled
	}
	r.sleeps = append(r.sleeps, d)
	r.clock.advance(d)
	return nil
}

func backupNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func TestBackupDirIsBackupsNextToTheDatabase(t *testing.T) {
	if got := backupDir("/data/vacant.db"); got != "/data/backups" {
		t.Fatalf("backupDir = %q, want /data/backups", got)
	}
	if got := backupDir("vacant.db"); got != "backups" {
		t.Fatalf("backupDir = %q, want backups", got)
	}
}

func TestRunBackupsWritesSnapshotAtStartupAndPerInterval(t *testing.T) {
	rig := newBackupRig(t, 2)

	if err := runBackups(rig.ctx, rig.deps); !errors.Is(err, context.Canceled) {
		t.Fatalf("runBackups: %v", err)
	}

	want := []string{
		"vacant-20261201T030000Z.db",
		"vacant-20261202T030000Z.db",
		"vacant-20261203T030000Z.db",
	}
	if got := backupNames(t, rig.deps.Dir); !reflect.DeepEqual(got, want) {
		t.Fatalf("snapshots = %v, want %v", got, want)
	}
	if !reflect.DeepEqual(rig.sleeps, []time.Duration{backupInterval, backupInterval}) {
		t.Fatalf("sleeps = %v", rig.sleeps)
	}
	info, err := os.Stat(rig.deps.Dir)
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("folder = %v, %v; want mode 0700", info, err)
	}
}

func TestRunBackupsWritesASnapshotAtStartup(t *testing.T) {
	rig := newBackupRig(t, 0)

	if err := runBackups(rig.ctx, rig.deps); !errors.Is(err, context.Canceled) {
		t.Fatalf("runBackups: %v", err)
	}

	want := []string{"vacant-20261201T030000Z.db"}
	if got := backupNames(t, rig.deps.Dir); !reflect.DeepEqual(got, want) {
		t.Fatalf("snapshots = %v, want %v", got, want)
	}
}

func TestRunBackupsKeepsSevenAndNeverDeletesOtherFiles(t *testing.T) {
	rig := newBackupRig(t, 8)
	if err := os.MkdirAll(rig.deps.Dir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(rig.deps.Dir, "notes.txt"), []byte("x"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	if err := runBackups(rig.ctx, rig.deps); !errors.Is(err, context.Canceled) {
		t.Fatalf("runBackups: %v", err)
	}

	var want []string
	for day := 3; day <= 9; day++ {
		want = append(want, fmt.Sprintf("vacant-202612%02dT030000Z.db", day))
	}
	want = append([]string{"notes.txt"}, want...)
	if got := backupNames(t, rig.deps.Dir); !reflect.DeepEqual(got, want) {
		t.Fatalf("folder = %v, want %v", got, want)
	}
}

func TestRunBackupsLogsAFailureKeepsRunningAndDeletesNothing(t *testing.T) {
	rig := newBackupRig(t, 2)
	if err := os.MkdirAll(rig.deps.Dir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	old := "vacant-20261101T030000Z.db"
	if err := os.WriteFile(filepath.Join(rig.deps.Dir, old), []byte("x"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	rig.deps.Keep = 0
	if err := rig.deps.DB.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	if err := runBackups(rig.ctx, rig.deps); !errors.Is(err, context.Canceled) {
		t.Fatalf("runBackups: %v", err)
	}

	if got := backupNames(t, rig.deps.Dir); !reflect.DeepEqual(got, []string{old}) {
		t.Fatalf("folder = %v, want only %s", got, old)
	}
	if got := strings.Count(rig.logs.String(), "backup failed"); got != 3 {
		t.Fatalf("failure logs = %d, want 3; logs: %s", got, rig.logs)
	}
	if len(rig.sleeps) != 2 {
		t.Fatalf("sleeps = %d, want 2: the loop stopped", len(rig.sleeps))
	}
}

func TestRunBackupsUploadsEachNewSnapshot(t *testing.T) {
	rig := newBackupRig(t, 1)
	var uploaded []string
	rig.deps.Upload = func(_ context.Context, path string) error {
		uploaded = append(uploaded, filepath.Base(path))
		return nil
	}

	if err := runBackups(rig.ctx, rig.deps); !errors.Is(err, context.Canceled) {
		t.Fatalf("runBackups: %v", err)
	}

	want := []string{"vacant-20261201T030000Z.db", "vacant-20261202T030000Z.db"}
	if !reflect.DeepEqual(uploaded, want) {
		t.Fatalf("uploaded = %v, want %v", uploaded, want)
	}
	if !strings.Contains(rig.logs.String(), "backup uploaded") {
		t.Fatalf("logs = %s, want backup uploaded", rig.logs)
	}
}

func TestRunBackupsLogsUploadFailureKeepsSnapshotAndKeepsRunning(t *testing.T) {
	rig := newBackupRig(t, 1)
	rig.deps.Upload = func(context.Context, string) error {
		return errors.New("upload failed")
	}

	if err := runBackups(rig.ctx, rig.deps); !errors.Is(err, context.Canceled) {
		t.Fatalf("runBackups: %v", err)
	}

	want := []string{"vacant-20261201T030000Z.db", "vacant-20261202T030000Z.db"}
	if got := backupNames(t, rig.deps.Dir); !reflect.DeepEqual(got, want) {
		t.Fatalf("snapshots = %v, want %v kept locally", got, want)
	}
	if got := strings.Count(rig.logs.String(), "backup upload failed"); got != 2 {
		t.Fatalf("upload failure logs = %d, want 2; logs: %s", got, rig.logs)
	}
}

func TestRunBackupsLogsAPruneFailure(t *testing.T) {
	rig := newBackupRig(t, 1)
	rig.deps.Keep = -1

	if err := runBackups(rig.ctx, rig.deps); !errors.Is(err, context.Canceled) {
		t.Fatalf("runBackups: %v", err)
	}

	if !strings.Contains(rig.logs.String(), "backup pruning failed") {
		t.Fatalf("logs = %s", rig.logs)
	}
}

func TestRunBackupsStopsWhenTheContextIsCancelled(t *testing.T) {
	rig := newBackupRig(t, 0)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	rig.deps.Sleep = func(ctx context.Context, _ time.Duration) error { return ctx.Err() }

	if err := runBackups(ctx, rig.deps); !errors.Is(err, context.Canceled) {
		t.Fatalf("runBackups: %v", err)
	}
}

func TestRunBackupsReportsAWaitFailure(t *testing.T) {
	rig := newBackupRig(t, 0)
	rig.deps.Sleep = func(context.Context, time.Duration) error { return errBoom }

	if err := runBackups(context.Background(), rig.deps); !errors.Is(err, errBoom) {
		t.Fatalf("runBackups = %v, want %v", err, errBoom)
	}
}

func TestRunBackupsReportsAFolderThatCannotBeCreated(t *testing.T) {
	rig := newBackupRig(t, 0)
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	rig.deps.Dir = filepath.Join(blocker, "backups")

	if err := runBackups(context.Background(), rig.deps); err == nil {
		t.Fatal("runBackups = nil, want an error")
	}
}

func TestReportBackupStopLogsOnlyRealFailures(t *testing.T) {
	rig := newBackupRig(t, 0)

	reportBackupStop(context.Background(), rig.deps.Log, fmt.Errorf("wait: %w", context.Canceled))
	if rig.logs.Len() != 0 {
		t.Fatalf("logs = %s, want none for a cancellation", rig.logs)
	}

	reportBackupStop(context.Background(), rig.deps.Log, errBoom)
	if !strings.Contains(rig.logs.String(), "backups stopped") {
		t.Fatalf("logs = %s", rig.logs)
	}
}
