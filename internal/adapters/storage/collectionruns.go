package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"vacant/internal/app"
)

var _ app.LastRunStore = (*CollectionRuns)(nil)

type CollectionRuns struct {
	db *sql.DB
}

func NewCollectionRuns(db *sql.DB) *CollectionRuns {
	return &CollectionRuns{db: db}
}

func (r *CollectionRuns) ReadLastRun(ctx context.Context, source string) (time.Time, bool, error) {
	var ranAt int64
	err := r.db.QueryRowContext(ctx,
		"SELECT ran_at FROM collection_run WHERE source_name = ?", source).Scan(&ranAt)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, fmt.Errorf("read last run of %s: %w", source, err)
	}
	return time.Unix(ranAt, 0).UTC(), true, nil
}

func (r *CollectionRuns) RecordLastRun(ctx context.Context, source string, at time.Time) error {
	if err := insertOne(r.db.ExecContext(ctx,
		`INSERT INTO collection_run (source_name, ran_at) VALUES (?, ?)
		ON CONFLICT (source_name) DO UPDATE SET ran_at = excluded.ran_at`,
		source, at.Unix())); err != nil {
		return fmt.Errorf("record last run of %s: %w", source, err)
	}
	return nil
}
