package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"vacant/internal/app"
)

const backupNameLayout = "20060102T150405Z"

var ErrBackupTargetExists = errors.New("backup target already exists")

func Backup(ctx context.Context, db *sql.DB, clock app.Clock, dir string) (string, error) {
	path := filepath.Join(dir, "vacant-"+clock.Now().UTC().Format(backupNameLayout)+".db")
	if info, err := os.Stat(path); err == nil && info.Size() > 0 {
		return "", fmt.Errorf("backup %s: %w", filepath.Base(path), ErrBackupTargetExists)
	}
	rows, err := db.QueryContext(ctx, "VACUUM INTO ?", path)
	if err != nil {
		return "", fmt.Errorf("backup %s: %w", filepath.Base(path), err)
	}
	if err := rows.Close(); err != nil {
		return "", fmt.Errorf("backup %s: close: %w", filepath.Base(path), err)
	}
	return path, nil
}
