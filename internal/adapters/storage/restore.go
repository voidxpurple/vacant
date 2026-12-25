package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"vacant/internal/app"
)

const (
	uploadBlockSuffix = ".upload-block"
	restoreTempSuffix = ".restore-"
	backupPrefix      = "vacant-"
)

func RestoreAtStart(
	ctx context.Context,
	path string,
	cfg B2Config,
	clock app.Clock,
	log *slog.Logger,
) (uploadsAllowed bool) {
	block := path + uploadBlockSuffix
	if needsRestore(path) {
		temp := path + restoreTempSuffix + clock.Now().UTC().Format(backupNameLayout)
		name, err := restoreNewest(ctx, NewB2Uploader(cfg), path, temp, log)
		switch {
		case err != nil:
			log.ErrorContext(ctx, "restore failed; starting with an empty database", "error", err)
			if err := createUploadBlock(block); err != nil {
				log.ErrorContext(ctx, "cannot create the upload block; no upload until the bot stops", "error", err)
				return false
			}
		case name == "":
			log.ErrorContext(ctx, "no copy to restore; starting with an empty database")
		default:
			log.InfoContext(ctx, "database restored", "file", name)
			if err := os.Remove(block); err != nil && !errors.Is(err, fs.ErrNotExist) {
				log.ErrorContext(ctx, "cannot delete the upload block", "error", err)
			}
		}
	}
	if mayExist(block) {
		log.WarnContext(ctx, "backup uploads are blocked until this file is deleted", "file", block)
		return false
	}
	return true
}

func needsRestore(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return errors.Is(err, fs.ErrNotExist)
	}
	return info.Size() == 0
}

func mayExist(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return !errors.Is(err, fs.ErrNotExist)
	}
	return info != nil
}

func createUploadBlock(block string) (retErr error) {
	dir, err := os.OpenRoot(filepath.Dir(block))
	if err != nil {
		return fmt.Errorf("upload block: %w", err)
	}
	defer func() { retErr = errors.Join(retErr, dir.Close()) }()
	file, err := dir.OpenFile(filepath.Base(block), os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("upload block: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("upload block: %w", err)
	}
	return nil
}

func restoreNewest(
	ctx context.Context,
	client *B2Uploader,
	path, temp string,
	log *slog.Logger,
) (restored string, retErr error) {
	auth, err := client.authorize(ctx)
	if err != nil {
		return "", err
	}
	names, err := client.listFileNames(ctx, auth, backupPrefix)
	if err != nil {
		return "", err
	}
	dir, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return "", fmt.Errorf("restore: %w", err)
	}
	defer func() { retErr = errors.Join(retErr, dir.Close()) }()

	slices.Sort(names)
	for _, name := range slices.Backward(names) {
		if err := downloadCopy(ctx, client, auth, name, dir, filepath.Base(temp)); err != nil {
			return "", errors.Join(err, removeIfPresent(dir, filepath.Base(temp)))
		}
		good, err := qualifies(ctx, temp)
		if err != nil {
			err = fmt.Errorf("restore: check %s: %w", name, err)
			return "", errors.Join(err, removeIfPresent(dir, filepath.Base(temp)))
		}
		if good {
			return name, publishCopy(dir, filepath.Base(temp), filepath.Base(path))
		}
		log.WarnContext(ctx, "copy skipped; it does not qualify", "file", name)
		if err := removeIfPresent(dir, filepath.Base(temp)); err != nil {
			return "", err
		}
		if err := ctx.Err(); err != nil {
			return "", fmt.Errorf("restore: %w", err)
		}
	}
	return "", nil
}

func downloadCopy(
	ctx context.Context,
	client *B2Uploader,
	auth b2Auth,
	name string,
	dir *os.Root,
	temp string,
) (retErr error) {
	file, err := dir.OpenFile(temp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("restore: create temporary file: %w", err)
	}
	defer func() { retErr = errors.Join(retErr, file.Close()) }()
	if err := client.download(ctx, auth, name, file); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return fmt.Errorf("restore: write temporary file: %w", err)
	}
	return nil
}

func qualifies(ctx context.Context, path string) (bool, error) {
	db, err := sql.Open("sqlite", DSN(path)+"?immutable=1")
	if err != nil {
		return false, fmt.Errorf("open: %w", err)
	}
	holds, checkErr := soundWithData(ctx, db)
	if provenBad(checkErr) {
		holds, checkErr = false, nil
	}
	if err := errors.Join(checkErr, db.Close()); err != nil {
		return false, err
	}
	return holds, nil
}

func soundWithData(ctx context.Context, db *sql.DB) (bool, error) {
	var integrity string
	if err := db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&integrity); err != nil {
		return false, fmt.Errorf("integrity check: %w", err)
	}
	if integrity != "ok" {
		return false, nil
	}
	return holdsData(ctx, db)
}

func provenBad(err error) bool {
	var sqliteErr *sqlite.Error
	if !errors.As(err, &sqliteErr) {
		return false
	}
	code := sqliteErr.Code() & 0xff
	return code == sqlite3.SQLITE_CORRUPT || code == sqlite3.SQLITE_NOTADB
}

func publishCopy(dir *os.Root, temp, database string) error {
	for _, suffix := range []string{"-journal", "-wal", "-shm"} {
		if err := removeIfPresent(dir, database+suffix); err != nil {
			return errors.Join(err, removeIfPresent(dir, temp))
		}
	}
	if err := dir.Rename(temp, database); err != nil {
		return errors.Join(fmt.Errorf("restore: %w", err), removeIfPresent(dir, temp))
	}
	return nil
}

func removeIfPresent(dir *os.Root, name string) error {
	if err := dir.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("restore: %w", err)
	}
	return nil
}
