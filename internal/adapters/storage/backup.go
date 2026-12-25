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

var (
	ErrBackupTargetExists = errors.New("backup target already exists")
	ErrEmptyDatabase      = errors.New("database has no setup record and no job")
)

func holdsData(ctx context.Context, db *sql.DB) (bool, error) {
	tables := []struct{ name, query string }{
		{name: "setup", query: "SELECT EXISTS (SELECT 1 FROM setup)"},
		{name: "job", query: "SELECT EXISTS (SELECT 1 FROM job)"},
	}
	for _, table := range tables {
		var exists, holds bool
		if err := db.QueryRowContext(ctx,
			"SELECT EXISTS (SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = ?)",
			table.name).Scan(&exists); err != nil {
			return false, fmt.Errorf("find table %s: %w", table.name, err)
		}
		if !exists {
			continue
		}
		if err := db.QueryRowContext(ctx, table.query).Scan(&holds); err != nil {
			return false, fmt.Errorf("read table %s: %w", table.name, err)
		}
		if holds {
			return true, nil
		}
	}
	return false, nil
}

func Backup(ctx context.Context, db *sql.DB, clock app.Clock, dir string) (string, error) {
	holds, err := holdsData(ctx, db)
	if err != nil {
		return "", fmt.Errorf("backup: %w", err)
	}
	if !holds {
		return "", ErrEmptyDatabase
	}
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
