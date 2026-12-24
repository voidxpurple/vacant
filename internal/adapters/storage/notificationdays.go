package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"vacant/internal/app"
	"vacant/internal/domain"
)

var _ app.NotificationCountStore = (*MemberFilterRepository)(nil)

func (r *MemberFilterRepository) SettlePendingDM(
	ctx context.Context, userID string, fingerprint domain.Fingerprint, outcome app.DMOutcome,
) error {
	if err := app.ValidateUserID(userID); err != nil {
		return fmt.Errorf("settle pending DM: %w", err)
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("settle pending DM: begin: %w", err)
	}
	if err := execOnly(tx.ExecContext(ctx,
		"DELETE FROM pending_dm WHERE user_id = ? AND fingerprint = ?",
		userID, string(fingerprint))); err != nil {
		return errors.Join(fmt.Errorf("settle pending DM: %w", err), rollback(tx))
	}
	if err := countOutcome(ctx, tx, app.CountDay(r.clock.Now()), outcome); err != nil {
		return errors.Join(fmt.Errorf("settle pending DM: %w", err), rollback(tx))
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("settle pending DM: commit: %w", err)
	}
	return nil
}

func countOutcome(ctx context.Context, tx *sql.Tx, day string, outcome app.DMOutcome) error {
	switch outcome {
	case app.DMDelivered:
		return addToDay(ctx, tx, app.NotificationCounts{Day: day, Delivered: 1})
	case app.DMRefused:
		return addToDay(ctx, tx, app.NotificationCounts{Day: day, Refused: 1})
	default:
		return fmt.Errorf("unknown DM outcome %q", outcome)
	}
}

func addToDay(ctx context.Context, tx *sql.Tx, added app.NotificationCounts) error {
	if err := insertOne(tx.ExecContext(ctx,
		`INSERT INTO notification_day (day, queued, delivered, refused) VALUES (?, ?, ?, ?)
		ON CONFLICT (day) DO UPDATE SET
			queued = queued + excluded.queued,
			delivered = delivered + excluded.delivered,
			refused = refused + excluded.refused`,
		added.Day, added.Queued, added.Delivered, added.Refused)); err != nil {
		return fmt.Errorf("count notifications of %s: %w", added.Day, err)
	}
	return nil
}

func (r *MemberFilterRepository) OpenCountDays(ctx context.Context, before string) ([]string, error) {
	days, err := childValues(ctx, r.db,
		"SELECT day FROM notification_day WHERE members IS NULL AND day < ? ORDER BY day", before)
	if err != nil {
		return nil, fmt.Errorf("list open count days: %w", err)
	}
	return days, nil
}

func (r *MemberFilterRepository) CloseCountDay(
	ctx context.Context, day string, members int,
) (app.NotificationCounts, bool, error) {
	counts := app.NotificationCounts{Day: day, Members: members}
	err := r.db.QueryRowContext(ctx,
		`INSERT INTO notification_day (day, members) VALUES (?, ?)
		ON CONFLICT (day) DO UPDATE SET members = excluded.members
			WHERE notification_day.members IS NULL
		RETURNING queued, delivered, refused`, day, members).
		Scan(&counts.Queued, &counts.Delivered, &counts.Refused)
	if errors.Is(err, sql.ErrNoRows) {
		return app.NotificationCounts{}, false, nil
	}
	if err != nil {
		return app.NotificationCounts{}, false, fmt.Errorf("close count day %s: %w", day, err)
	}
	return counts, true, nil
}
