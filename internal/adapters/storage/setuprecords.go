package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"vacant/internal/app"
)

var (
	_ app.SetupStore = (*SetupRecords)(nil)
	_ app.RoleStore  = (*SetupRecords)(nil)
)

type SetupRecords struct {
	db *sql.DB
}

func NewSetupRecords(db *sql.DB) *SetupRecords {
	return &SetupRecords{db: db}
}

func (r *SetupRecords) ReadSetup(ctx context.Context) (app.SetupRecord, bool, error) {
	var record app.SetupRecord
	var logChannelID, guideThreadID, guideTextHash sql.NullString
	err := r.db.QueryRowContext(ctx,
		"SELECT guild_id, forum_id, locale, log_channel_id, guide_thread_id, guide_text_hash FROM setup").
		Scan(&record.GuildID, &record.ForumID, &record.Locale, &logChannelID, &guideThreadID, &guideTextHash)
	if errors.Is(err, sql.ErrNoRows) {
		return app.SetupRecord{}, false, nil
	}
	if err != nil {
		return app.SetupRecord{}, false, fmt.Errorf("read setup: %w", err)
	}
	record.LogChannelID = logChannelID.String
	record.GuideThreadID = guideThreadID.String
	record.GuideTextHash = guideTextHash.String
	return record, true, nil
}

func (r *SetupRecords) WriteSetup(ctx context.Context, record app.SetupRecord) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("write setup: begin: %w", err)
	}
	if err := execOnly(tx.ExecContext(ctx, "DELETE FROM setup")); err != nil {
		return errors.Join(fmt.Errorf("write setup: clear: %w", err), rollback(tx))
	}
	if err := insertOne(tx.ExecContext(ctx,
		"INSERT INTO setup (guild_id, forum_id, locale, log_channel_id, guide_thread_id, guide_text_hash) VALUES (?, ?, ?, ?, ?, ?)",
		record.GuildID, record.ForumID, record.Locale,
		nullText(record.LogChannelID), nullText(record.GuideThreadID), nullText(record.GuideTextHash))); err != nil {
		return errors.Join(fmt.Errorf("write setup: insert: %w", err), rollback(tx))
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("write setup: commit: %w", err)
	}
	return nil
}

func nullText(value string) sql.NullString {
	if value == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: value, Valid: true}
}

func (r *SetupRecords) ListRoles(ctx context.Context) ([]app.RoleRecord, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT kind, value, role_id FROM role ORDER BY kind, value")
	if err != nil {
		return nil, fmt.Errorf("list roles: %w", err)
	}
	var records []app.RoleRecord
	for rows.Next() {
		var record app.RoleRecord
		if err := rows.Scan(&record.Kind, &record.Value, &record.ID); err != nil {
			return nil, errors.Join(fmt.Errorf("list roles: scan: %w", err), rows.Close())
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, errors.Join(fmt.Errorf("list roles: %w", err), rows.Close())
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("list roles: close: %w", err)
	}
	return records, nil
}

func (r *SetupRecords) AddRole(ctx context.Context, record app.RoleRecord) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("add role: begin: %w", err)
	}
	var taken bool
	if err := tx.QueryRowContext(ctx,
		"SELECT EXISTS (SELECT 1 FROM role WHERE (kind = ? AND value = ?) OR role_id = ?)",
		string(record.Kind), record.Value, record.ID).Scan(&taken); err != nil {
		return errors.Join(fmt.Errorf("add role: check: %w", err), rollback(tx))
	}
	if taken {
		return errors.Join(
			fmt.Errorf("add role %s %s: %w", record.Kind, record.Value, app.ErrRoleRecordExists),
			rollback(tx))
	}
	if err := insertOne(tx.ExecContext(ctx,
		"INSERT INTO role (kind, value, role_id) VALUES (?, ?, ?)",
		string(record.Kind), record.Value, record.ID)); err != nil {
		return errors.Join(fmt.Errorf("add role %s %s: %w", record.Kind, record.Value, err), rollback(tx))
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("add role: commit: %w", err)
	}
	return nil
}

func (r *SetupRecords) DeleteRole(ctx context.Context, kind app.RoleKind, value string) error {
	if err := execOnly(r.db.ExecContext(ctx,
		"DELETE FROM role WHERE kind = ? AND value = ?", string(kind), value)); err != nil {
		return fmt.Errorf("delete role %s %s: %w", kind, value, err)
	}
	return nil
}

func execOnly(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	if result == nil {
		return errors.New("no result")
	}
	return nil
}
