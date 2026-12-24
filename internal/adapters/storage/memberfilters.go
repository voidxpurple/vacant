package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"vacant/internal/app"
	"vacant/internal/domain"
)

var (
	_ app.MemberFilterStore = (*MemberFilterRepository)(nil)
	_ app.PendingDMStore    = (*MemberFilterRepository)(nil)
)

type MemberFilterRepository struct {
	db    *sql.DB
	clock app.Clock
}

func NewMemberFilterRepository(db *sql.DB, clock app.Clock) *MemberFilterRepository {
	return &MemberFilterRepository{db: db, clock: clock}
}

func (r *MemberFilterRepository) ReadFilter(ctx context.Context, userID string) (app.MemberFilter, bool, error) {
	if err := app.ValidateUserID(userID); err != nil {
		return app.MemberFilter{}, false, fmt.Errorf("read member filter: %w", err)
	}
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return app.MemberFilter{}, false, fmt.Errorf("read member filter: begin: %w", err)
	}
	var includeNoStack, includeMissingData bool
	err = tx.QueryRowContext(ctx,
		"SELECT include_no_stack, include_missing_data FROM member_filter WHERE user_id = ?", userID).
		Scan(&includeNoStack, &includeMissingData)
	if errors.Is(err, sql.ErrNoRows) {
		return app.MemberFilter{}, false, rollback(tx)
	}
	if err != nil {
		return app.MemberFilter{}, false, errors.Join(fmt.Errorf("read member filter: %w", err), rollback(tx))
	}
	filter, err := loadMemberFilter(ctx, tx, app.MemberFilter{
		UserID: userID, IncludeNoStack: includeNoStack, IncludeMissingData: includeMissingData,
	})
	if err != nil {
		return app.MemberFilter{}, false, errors.Join(err, rollback(tx))
	}
	if err := tx.Commit(); err != nil {
		return app.MemberFilter{}, false, fmt.Errorf("read member filter: commit: %w", err)
	}
	return filter, true, nil
}

func (r *MemberFilterRepository) ListFilters(ctx context.Context) ([]app.MemberFilter, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("list member filters: begin: %w", err)
	}
	filters, err := listFiltersTx(ctx, tx)
	if err != nil {
		return nil, errors.Join(err, rollback(tx))
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("list member filters: commit: %w", err)
	}
	return filters, nil
}

func (r *MemberFilterRepository) SetIncludeNoStack(ctx context.Context, userID string, include bool) error {
	if err := app.ValidateUserID(userID); err != nil {
		return fmt.Errorf("set include_no_stack: %w", err)
	}
	val := 0
	if include {
		val = 1
	}
	if err := insertOne(r.db.ExecContext(ctx, `INSERT INTO member_filter (user_id, include_no_stack)
		VALUES (?, ?)
		ON CONFLICT (user_id) DO UPDATE SET include_no_stack = excluded.include_no_stack`,
		userID, val)); err != nil {
		return fmt.Errorf("set include_no_stack: %w", err)
	}
	return nil
}

func (r *MemberFilterRepository) SetIncludeMissingData(ctx context.Context, userID string, include bool) error {
	if err := app.ValidateUserID(userID); err != nil {
		return fmt.Errorf("set include_missing_data: %w", err)
	}
	if err := insertOne(r.db.ExecContext(ctx, `INSERT INTO member_filter (user_id, include_missing_data)
		VALUES (?, ?)
		ON CONFLICT (user_id) DO UPDATE SET include_missing_data = excluded.include_missing_data`,
		userID, include)); err != nil {
		return fmt.Errorf("set include_missing_data: %w", err)
	}
	return nil
}

func (r *MemberFilterRepository) ReplaceStacks(ctx context.Context, userID string, stacks []domain.ProgrammingLanguage) error {
	return replaceDimension(ctx, r.db, userID, "member_filter_stack", "language", stacks, domain.ProgrammingLanguages())
}

func (r *MemberFilterRepository) ReplaceAreas(ctx context.Context, userID string, areas []domain.Area) error {
	return replaceDimension(ctx, r.db, userID, "member_filter_area", "area", areas, domain.Areas())
}

func (r *MemberFilterRepository) ReplaceLevels(ctx context.Context, userID string, levels []domain.Level) error {
	return replaceDimension(ctx, r.db, userID, "member_filter_level", "level", levels, domain.Levels())
}

func (r *MemberFilterRepository) ReplaceWorkModels(ctx context.Context, userID string, workModels []domain.WorkModel) error {
	return replaceDimension(ctx, r.db, userID, "member_filter_work_model", "work_model", workModels, domain.WorkModels())
}

func (r *MemberFilterRepository) ReplaceContractTypes(ctx context.Context, userID string, contractTypes []domain.ContractType) error {
	return replaceDimension(ctx, r.db, userID, "member_filter_contract_type", "contract_type", contractTypes, domain.ContractTypes())
}

func (r *MemberFilterRepository) ReplaceLocations(ctx context.Context, userID string, locations []app.NotifyLocation) error {
	return replaceDimension(ctx, r.db, userID, "member_filter_location", "location", locations, app.NotifyLocationsCatalog())
}

func (r *MemberFilterRepository) ReplaceMutedSources(ctx context.Context, userID string, sourceNames []string) error {
	return replaceChildValues(ctx, r.db, userID, "member_filter_muted_source", "source_name", sourceNames)
}

func (r *MemberFilterRepository) DeleteFilter(ctx context.Context, userID string) error {
	if err := app.ValidateUserID(userID); err != nil {
		return fmt.Errorf("delete member filter: %w", err)
	}
	if err := execOnly(r.db.ExecContext(ctx, "DELETE FROM member_filter WHERE user_id = ?", userID)); err != nil {
		return fmt.Errorf("delete member filter: %w", err)
	}
	return nil
}

func (r *MemberFilterRepository) PendingDMs(ctx context.Context) ([]app.PendingDM, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("list pending DMs: begin: %w", err)
	}
	cutoff := r.clock.Now().Add(-app.PendingDMRetention).Unix()
	if err := execOnly(tx.ExecContext(ctx, "DELETE FROM pending_dm WHERE created_at <= ?", cutoff)); err != nil {
		return nil, errors.Join(fmt.Errorf("prune expired pending DMs: %w", err), rollback(tx))
	}
	rows, err := tx.QueryContext(ctx, `SELECT d.user_id, d.fingerprint, j.title, COALESCE(j.thread_id, ''),
		j.state = 'listed', j.source_name, j.source_url, d.created_at,
		((j.contract_type IS NULL) +
		 (j.level IS NULL) +
		 (j.work_model IS NULL) +
		 (j.country IS NULL AND j.remote_scope IS NULL) +
		 (j.salary_kind = 'none')) AS missing_fields
		FROM pending_dm d
		JOIN job j ON j.fingerprint = d.fingerprint
		WHERE j.state IN ('published', 'listed')
		ORDER BY missing_fields ASC, d.created_at ASC, d.user_id ASC, d.fingerprint ASC`)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("list pending DMs: %w", err), rollback(tx))
	}
	var out []app.PendingDM
	for rows.Next() {
		var (
			dm        app.PendingDM
			createdAt int64
		)
		if err := rows.Scan(&dm.UserID, &dm.Fingerprint, &dm.Title, &dm.ThreadID,
			&dm.Listed, &dm.SourceName, &dm.SourceURL, &createdAt, &dm.MissingFields); err != nil {
			return nil, errors.Join(fmt.Errorf("list pending DMs: scan: %w", err), rows.Close(), rollback(tx))
		}
		dm.CreatedAt = time.Unix(createdAt, 0).UTC()
		out = append(out, dm)
	}
	if err := rows.Err(); err != nil {
		return nil, errors.Join(fmt.Errorf("list pending DMs: rows: %w", err), rows.Close(), rollback(tx))
	}
	if err := rows.Close(); err != nil {
		return nil, errors.Join(fmt.Errorf("list pending DMs: close: %w", err), rollback(tx))
	}
	matched, err := listMatchedFilters(ctx, tx)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("list pending DMs: %w", err), rollback(tx))
	}
	for i, dm := range out {
		out[i].Matched = matched[pendingDMKey{userID: dm.UserID, fingerprint: dm.Fingerprint}]
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("list pending DMs: commit: %w", err)
	}
	return out, nil
}

type pendingDMKey struct {
	userID      string
	fingerprint domain.Fingerprint
}

func insertMatchedFilters(
	ctx context.Context, tx *sql.Tx, userID, fingerprint string, matched []app.MatchedFilter,
) error {
	for position, match := range matched {
		if err := insertOne(tx.ExecContext(ctx,
			`INSERT INTO pending_dm_match (user_id, fingerprint, position, filter, value)
			VALUES (?, ?, ?, ?, NULLIF(?, ''))`,
			userID, fingerprint, position, string(match.Filter), match.Value)); err != nil {
			return fmt.Errorf("insert matched filter: %w", err)
		}
	}
	return nil
}

func listMatchedFilters(ctx context.Context, q querier) (map[pendingDMKey][]app.MatchedFilter, error) {
	rows, err := q.QueryContext(ctx, `SELECT user_id, fingerprint, filter, COALESCE(value, '')
		FROM pending_dm_match
		ORDER BY user_id, fingerprint, position`)
	if err != nil {
		return nil, fmt.Errorf("list matched filters: %w", err)
	}
	matched := map[pendingDMKey][]app.MatchedFilter{}
	for rows.Next() {
		var (
			key   pendingDMKey
			match app.MatchedFilter
		)
		if err := rows.Scan(&key.userID, &key.fingerprint, &match.Filter, &match.Value); err != nil {
			return nil, errors.Join(fmt.Errorf("list matched filters: scan: %w", err), rows.Close())
		}
		matched[key] = append(matched[key], match)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, fmt.Errorf("list matched filters: %w", err)
	}
	return matched, nil
}

func (r *MemberFilterRepository) RemovePendingDM(ctx context.Context, userID string, fingerprint domain.Fingerprint) error {
	if err := app.ValidateUserID(userID); err != nil {
		return fmt.Errorf("remove pending DM: %w", err)
	}
	if err := execOnly(r.db.ExecContext(ctx,
		"DELETE FROM pending_dm WHERE user_id = ? AND fingerprint = ?",
		userID, string(fingerprint))); err != nil {
		return fmt.Errorf("remove pending DM: %w", err)
	}
	return nil
}

func replaceDimension[T ~string](
	ctx context.Context,
	db *sql.DB,
	userID, table, column string,
	values []T,
	allowed []T,
) error {
	for _, v := range values {
		if !slices.Contains(allowed, v) {
			return fmt.Errorf("%w: unknown %s %q", app.ErrInvalidMemberFilter, column, v)
		}
	}
	return replaceChildValues(ctx, db, userID, table, column, values)
}

func replaceChildValues[T ~string](
	ctx context.Context,
	db *sql.DB,
	userID, table, column string,
	values []T,
) error {
	if err := app.ValidateUserID(userID); err != nil {
		return fmt.Errorf("replace %s: %w", table, err)
	}
	unique := make([]T, 0, len(values))
	for _, v := range values {
		if !slices.Contains(unique, v) {
			unique = append(unique, v)
		}
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("replace %s: begin: %w", table, err)
	}
	if err := execOnly(tx.ExecContext(ctx,
		"INSERT INTO member_filter (user_id) VALUES (?) ON CONFLICT (user_id) DO NOTHING",
		userID)); err != nil {
		return errors.Join(fmt.Errorf("replace %s: ensure member: %w", table, err), rollback(tx))
	}
	if err := execOnly(tx.ExecContext(ctx,
		"DELETE FROM "+table+" WHERE user_id = ?", userID)); err != nil {
		return errors.Join(fmt.Errorf("replace %s: clear: %w", table, err), rollback(tx))
	}
	for _, v := range unique {
		if err := insertOne(tx.ExecContext(ctx,
			"INSERT INTO "+table+" (user_id, "+column+") VALUES (?, ?)",
			userID, string(v))); err != nil {
			return errors.Join(fmt.Errorf("replace %s: insert: %w", table, err), rollback(tx))
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("replace %s: commit: %w", table, err)
	}
	return nil
}

func listFiltersTx(ctx context.Context, q querier) ([]app.MemberFilter, error) {
	rows, err := q.QueryContext(ctx,
		"SELECT user_id, include_no_stack, include_missing_data FROM member_filter ORDER BY user_id")
	if err != nil {
		return nil, fmt.Errorf("list member filters: %w", err)
	}
	var members []app.MemberFilter
	for rows.Next() {
		var member app.MemberFilter
		if err := rows.Scan(&member.UserID, &member.IncludeNoStack, &member.IncludeMissingData); err != nil {
			return nil, errors.Join(fmt.Errorf("list member filters: scan: %w", err), rows.Close())
		}
		members = append(members, member)
	}
	if err := rows.Err(); err != nil {
		return nil, errors.Join(fmt.Errorf("list member filters: rows: %w", err), rows.Close())
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("list member filters: close: %w", err)
	}
	out := make([]app.MemberFilter, 0, len(members))
	for _, m := range members {
		filter, err := loadMemberFilter(ctx, q, m)
		if err != nil {
			if errors.Is(err, domain.ErrUnknownCatalogValue) {
				continue
			}
			return nil, err
		}
		out = append(out, filter)
	}
	return out, nil
}

func loadMemberFilter(ctx context.Context, q querier, filter app.MemberFilter) (app.MemberFilter, error) {
	userID := filter.UserID
	var err error
	if filter.Stacks, err = loadDimension(ctx, q,
		"SELECT language FROM member_filter_stack WHERE user_id = ? ORDER BY language",
		userID, domain.ParseProgrammingLanguage); err != nil {
		return app.MemberFilter{}, err
	}
	filter.Stacks = domain.OrderLanguages(filter.Stacks)
	if filter.Areas, err = loadDimension(ctx, q,
		"SELECT area FROM member_filter_area WHERE user_id = ? ORDER BY area",
		userID, domain.ParseArea); err != nil {
		return app.MemberFilter{}, err
	}
	if filter.Levels, err = loadDimension(ctx, q,
		"SELECT level FROM member_filter_level WHERE user_id = ? ORDER BY level",
		userID, domain.ParseLevel); err != nil {
		return app.MemberFilter{}, err
	}
	if filter.WorkModels, err = loadDimension(ctx, q,
		"SELECT work_model FROM member_filter_work_model WHERE user_id = ? ORDER BY work_model",
		userID, domain.ParseWorkModel); err != nil {
		return app.MemberFilter{}, err
	}
	if filter.ContractTypes, err = loadDimension(ctx, q,
		"SELECT contract_type FROM member_filter_contract_type WHERE user_id = ? ORDER BY contract_type",
		userID, domain.ParseContractType); err != nil {
		return app.MemberFilter{}, err
	}
	if filter.Locations, err = loadDimension(ctx, q,
		"SELECT location FROM member_filter_location WHERE user_id = ? ORDER BY location",
		userID, app.ParseNotifyLocation); err != nil {
		return app.MemberFilter{}, err
	}
	if filter.MutedSources, err = childValues(ctx, q,
		"SELECT source_name FROM member_filter_muted_source WHERE user_id = ? ORDER BY source_name",
		userID); err != nil {
		return app.MemberFilter{}, err
	}
	return filter, nil
}

func loadDimension[T any](
	ctx context.Context,
	q querier,
	query string,
	userID string,
	parse func(string) (T, error),
) ([]T, error) {
	values, err := childValues(ctx, q, query, userID)
	if err != nil {
		return nil, err
	}
	out := make([]T, 0, len(values))
	for _, v := range values {
		parsed, err := parse(v)
		if err != nil {
			return nil, fmt.Errorf("parse stored filter value: %w", err)
		}
		out = append(out, parsed)
	}
	return out, nil
}
