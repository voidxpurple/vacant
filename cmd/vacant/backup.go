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
	backupFolder    = "backups"
	backupInterval  = 24 * time.Hour
	backupKeep      = 7
	backupGap       = 5 * time.Minute
	backupStopBound = 8 * time.Second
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
	Requests snapshotRequests
	Signal   <-chan struct{}
}

type secondLater struct{ app.Clock }

func (c secondLater) Now() time.Time { return c.Clock.Now().Add(time.Second) }

func backupDir(databasePath string) string {
	return filepath.Join(filepath.Dir(databasePath), backupFolder)
}

func runBackups(ctx context.Context, deps backupDeps) error {
	if err := os.MkdirAll(deps.Dir, 0o700); err != nil {
		return fmt.Errorf("backup folder: %w", err)
	}
	daily := deps.Clock.Now().Add(deps.Interval)
	var last time.Time
	pending := true
	for {
		if err := ctx.Err(); err != nil {
			backupOnStop(ctx, deps)
			return fmt.Errorf("backup wait: %w", err)
		}
		now := deps.Clock.Now()
		for !now.Before(daily) {
			daily = daily.Add(deps.Interval)
			pending = true
		}
		wait := daily.Sub(now)
		if pending {
			held := last.Add(backupGap).Sub(now)
			if last.IsZero() || held <= 0 {
				deps.Requests.discard()
				if backupOnce(ctx, deps) {
					last = now
				}
				pending = false
				continue
			}
			wait = min(wait, held)
		}
		requested, err := scheduler.SleepUnlessWoken(ctx, deps.Sleep, wait, deps.Requests)
		if err != nil && ctx.Err() == nil {
			return fmt.Errorf("backup wait: %w", err)
		}
		pending = pending || requested
	}
}

func backupOnStop(ctx context.Context, deps backupDeps) {
	select {
	case <-deps.Signal:
	default:
		return
	}
	err := scheduler.RunWithin(context.WithoutCancel(ctx), deps.Sleep, backupStopBound, func(ctx context.Context) {
		backupOnce(ctx, deps)
	})
	if err != nil {
		deps.Log.ErrorContext(ctx, "backup on stop abandoned", "bound", backupStopBound, "error", err)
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

func backupOnce(ctx context.Context, deps backupDeps) bool {
	path, err := storage.Backup(ctx, deps.DB, deps.Clock, deps.Dir)
	if errors.Is(err, storage.ErrBackupTargetExists) {
		path, err = storage.Backup(ctx, deps.DB, secondLater{deps.Clock}, deps.Dir)
	}
	if errors.Is(err, storage.ErrEmptyDatabase) {
		return false
	}
	if err != nil {
		logBackupFailure(ctx, deps.Log, "backup failed", "error", err)
		return true
	}
	deps.Log.InfoContext(ctx, "backup written", "file", filepath.Base(path))
	if deps.Upload != nil {
		if err := deps.Upload(ctx, path); err != nil {
			logBackupFailure(ctx, deps.Log, "backup upload failed", "file", filepath.Base(path), "error", err)
		} else {
			deps.Log.InfoContext(ctx, "backup uploaded", "file", filepath.Base(path))
		}
	}
	if ctx.Err() != nil {
		return true
	}
	if err := storage.PruneBackups(deps.Dir, deps.Keep); err != nil {
		deps.Log.ErrorContext(ctx, "backup pruning failed", "error", err)
	}
	return true
}

func logBackupFailure(ctx context.Context, log *slog.Logger, message string, args ...any) {
	if ctx.Err() == nil {
		log.ErrorContext(ctx, message, args...)
	}
}
