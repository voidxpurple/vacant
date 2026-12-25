package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"vacant/internal/adapters/config"
	"vacant/internal/adapters/scheduler"
	"vacant/internal/adapters/storage"
	"vacant/internal/app"
)

const (
	backupFolder   = "backups"
	backupInterval = 24 * time.Hour
	backupKeep     = 7
)

type backupDeps struct {
	DB       *sql.DB
	Dir      string
	Interval time.Duration
	Keep     int
	Clock    app.Clock
	Sleep    scheduler.Sleep
	Log      *slog.Logger
	Upload   func(context.Context, string) error
}

func backupDir(databasePath string) string {
	return filepath.Join(filepath.Dir(databasePath), backupFolder)
}

func runBackups(ctx context.Context, deps backupDeps) error {
	if err := os.MkdirAll(deps.Dir, 0o700); err != nil {
		return fmt.Errorf("backup folder: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("backup wait: %w", err)
	}
	backupOnce(ctx, deps)
	for {
		if err := deps.Sleep(ctx, deps.Interval); err != nil {
			return fmt.Errorf("backup wait: %w", err)
		}
		backupOnce(ctx, deps)
	}
}

func reportBackupStop(ctx context.Context, log *slog.Logger, err error) {
	if errors.Is(err, context.Canceled) {
		return
	}
	log.ErrorContext(ctx, "backups stopped", "error", err)
}

func prepareOffHostBackups(
	ctx context.Context,
	cfg config.Config,
	runtime collectionRuntime,
	clock app.Clock,
	log *slog.Logger,
) func(context.Context, string) error {
	if cfg.B2Bucket == "" {
		log.WarnContext(ctx, "off-host backups disabled; B2 variables are not set")
		return nil
	}
	b2 := storage.B2Config{
		KeyID:          cfg.B2KeyID.Reveal(),
		ApplicationKey: cfg.B2ApplicationKey.Reveal(),
		Bucket:         cfg.B2Bucket,
		AuthURL:        runtime.B2AuthURL,
		Transport:      runtime.B2Transport,
	}
	if !storage.RestoreAtStart(ctx, cfg.DatabasePath, b2, clock, log) {
		return nil
	}
	return storage.NewB2Uploader(b2).Upload
}

func backupOnce(ctx context.Context, deps backupDeps) {
	path, err := storage.Backup(ctx, deps.DB, deps.Clock, deps.Dir)
	if errors.Is(err, storage.ErrEmptyDatabase) {
		return
	}
	if err != nil {
		deps.Log.ErrorContext(ctx, "backup failed", "error", err)
		return
	}
	deps.Log.InfoContext(ctx, "backup written", "file", filepath.Base(path))
	if deps.Upload != nil {
		if err := deps.Upload(ctx, path); err != nil {
			deps.Log.ErrorContext(ctx, "backup upload failed", "file", filepath.Base(path), "error", err)
		} else {
			deps.Log.InfoContext(ctx, "backup uploaded", "file", filepath.Base(path))
		}
	}
	if err := storage.PruneBackups(deps.Dir, deps.Keep); err != nil {
		deps.Log.ErrorContext(ctx, "backup pruning failed", "error", err)
	}
}
