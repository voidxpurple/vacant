package storage

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"
)

//go:embed migrations/*.sql
var embeddedMigrations embed.FS

var (
	ErrInvalidMigrations = errors.New("invalid migrations")
	ErrMigrationFailed   = errors.New("migration failed")
	ErrDatabaseNewer     = errors.New("database is newer than this build")
)

type migration struct {
	version int
	name    string
	sql     string
}

func Migrate(ctx context.Context, db *sql.DB) error {
	files, err := fs.Sub(embeddedMigrations, "migrations")
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidMigrations, err)
	}
	return applyMigrations(ctx, db, files)
}

func applyMigrations(ctx context.Context, db *sql.DB, files fs.FS) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	migrations, err := loadMigrations(files)
	if err != nil {
		return err
	}
	current, err := schemaVersion(ctx, db)
	if err != nil {
		return err
	}
	if current > len(migrations) {
		return fmt.Errorf("%w: schema version %d, newest migration %d", ErrDatabaseNewer, current, len(migrations))
	}
	for _, m := range migrations[current:] {
		if err := applyMigration(ctx, db, m); err != nil {
			return err
		}
	}
	return nil
}

func loadMigrations(files fs.FS) ([]migration, error) {
	entries, err := fs.ReadDir(files, ".")
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidMigrations, err)
	}
	var migrations []migration
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		version, ok := migrationVersion(entry.Name())
		if !ok {
			return nil, fmt.Errorf("%w: %q is not named NNNN_description.sql", ErrInvalidMigrations, entry.Name())
		}
		data, err := fs.ReadFile(files, entry.Name())
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalidMigrations, err)
		}
		if strings.TrimSpace(string(data)) == "" {
			return nil, fmt.Errorf("%w: %q is empty", ErrInvalidMigrations, entry.Name())
		}
		migrations = append(migrations, migration{version: version, name: entry.Name(), sql: string(data)})
	}
	if len(migrations) == 0 {
		return nil, fmt.Errorf("%w: no migration file", ErrInvalidMigrations)
	}
	slices.SortFunc(migrations, func(a, b migration) int { return a.version - b.version })
	for i, m := range migrations {
		if m.version != i+1 {
			return nil, fmt.Errorf("%w: %q is number %d, want %d", ErrInvalidMigrations, m.name, m.version, i+1)
		}
	}
	return migrations, nil
}

func migrationVersion(name string) (int, bool) {
	number, description, found := strings.Cut(strings.TrimSuffix(name, ".sql"), "_")
	if !found || len(number) != 4 || description == "" {
		return 0, false
	}
	if strings.ContainsFunc(number, func(r rune) bool { return r < '0' || r > '9' }) {
		return 0, false
	}
	if strings.ContainsFunc(description, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '_'
	}) {
		return 0, false
	}
	version, err := strconv.Atoi(number)
	return version, err == nil
}

func schemaVersion(ctx context.Context, db *sql.DB) (int, error) {
	var version int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return 0, fmt.Errorf("read schema version: %w", err)
	}
	return version, nil
}

func applyMigration(ctx context.Context, db *sql.DB, m migration) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("%w: %s: begin: %w", ErrMigrationFailed, m.name, err)
	}
	if err := execute(ctx, tx, m.sql); err != nil {
		return errors.Join(fmt.Errorf("%w: %s: %w", ErrMigrationFailed, m.name, err), rollback(tx))
	}
	if err := checkForeignKeys(ctx, tx); err != nil {
		return errors.Join(fmt.Errorf("%w: %s: %w", ErrMigrationFailed, m.name, err), rollback(tx))
	}
	if err := execute(ctx, tx, fmt.Sprintf("PRAGMA user_version = %d", m.version)); err != nil {
		return errors.Join(fmt.Errorf("%w: %s: set version: %w", ErrMigrationFailed, m.name, err), rollback(tx))
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("%w: %s: commit: %w", ErrMigrationFailed, m.name, err)
	}
	return nil
}

func checkForeignKeys(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return fmt.Errorf("check foreign keys: %w", err)
	}
	violations := 0
	for rows.Next() {
		violations++
	}
	err = errors.Join(rows.Err(), rows.Close())
	if err != nil {
		return fmt.Errorf("check foreign keys: %w", err)
	}
	if violations > 0 {
		return fmt.Errorf("%d foreign key violations", violations)
	}
	return nil
}

func execute(ctx context.Context, tx *sql.Tx, query string) error {
	result, err := tx.ExecContext(ctx, query)
	if err != nil {
		return fmt.Errorf("exec: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("count rows: %w", err)
	}
	if affected < 0 {
		return fmt.Errorf("negative row count %d", affected)
	}
	return nil
}

func rollback(tx *sql.Tx) error {
	if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		return fmt.Errorf("roll back: %w", err)
	}
	return nil
}
