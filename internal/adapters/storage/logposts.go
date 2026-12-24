package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

func (r *SetupRecords) LogPostThread(ctx context.Context, source string) (string, bool, error) {
	var threadID string
	err := r.db.QueryRowContext(ctx, "SELECT thread_id FROM log_post WHERE source_name = ?", source).
		Scan(&threadID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read the log post of %s: %w", source, err)
	}
	return threadID, true, nil
}

func (r *SetupRecords) RecordLogPostThread(ctx context.Context, source, threadID string) error {
	if err := insertOne(r.db.ExecContext(ctx,
		"INSERT INTO log_post (source_name, thread_id) VALUES (?, ?) "+
			"ON CONFLICT (source_name) DO UPDATE SET thread_id = excluded.thread_id",
		source, threadID)); err != nil {
		return fmt.Errorf("record the log post of %s: %w", source, err)
	}
	return nil
}
