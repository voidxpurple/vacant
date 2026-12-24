package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"vacant/internal/domain"
)

func (r *JobRepository) RecordListed(ctx context.Context, fingerprint domain.Fingerprint) (int, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("record listed: begin: %w", err)
	}
	var row storedJob
	var state string
	err = tx.QueryRowContext(ctx,
		`SELECT `+storedJobColumns+`, state FROM job WHERE fingerprint = ?`,
		string(fingerprint)).Scan(append(row.scanColumns(), &state)...)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, errors.Join(fmt.Errorf("record listed: %w: %s", ErrJobNotFound, fingerprint), rollback(tx))
	}
	if err != nil {
		return 0, errors.Join(fmt.Errorf("record listed: read: %w", err), rollback(tx))
	}
	if state != "pending" {
		return 0, rollback(tx)
	}
	if err := insertOne(tx.ExecContext(ctx,
		"UPDATE job SET state = 'listed' WHERE fingerprint = ?", string(fingerprint))); err != nil {
		return 0, errors.Join(fmt.Errorf("record listed: %w", err), rollback(tx))
	}
	queued, queueErr := queueWithSavepoint(ctx, tx, row, r.clock.Now().Unix())
	if err := tx.Commit(); err != nil {
		return 0, errors.Join(fmt.Errorf("record listed: commit: %w", err), queueErr)
	}
	return queued, queueErr
}
