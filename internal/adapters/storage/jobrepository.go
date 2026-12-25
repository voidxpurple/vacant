package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"vacant/internal/app"
	"vacant/internal/domain"
)

var ErrJobNotFound = errors.New("job not found")

var _ app.JobRepository = (*JobRepository)(nil)

type JobRepository struct {
	db    *sql.DB
	clock app.Clock
}

func NewJobRepository(db *sql.DB, clock app.Clock) *JobRepository {
	return &JobRepository{db: db, clock: clock}
}

func (r *JobRepository) IsDuplicate(ctx context.Context, fingerprint domain.Fingerprint) (bool, error) {
	var duplicate bool
	err := r.db.QueryRowContext(ctx,
		"SELECT EXISTS (SELECT 1 FROM job WHERE fingerprint = ? AND state IN ('published', 'listed'))",
		string(fingerprint)).Scan(&duplicate)
	if err != nil {
		return false, fmt.Errorf("check duplicate job: %w", err)
	}
	return duplicate, nil
}

func (r *JobRepository) CountJobs(ctx context.Context) (int, error) {
	var count int
	if err := r.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM job").Scan(&count); err != nil {
		return 0, fmt.Errorf("count jobs: %w", err)
	}
	return count, nil
}

func (r *JobRepository) SaveJob(ctx context.Context, job domain.Job) error {
	return r.SavePending(ctx, job, nil)
}

func (r *JobRepository) SavePending(ctx context.Context, job domain.Job, frameworks []domain.Framework) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("save job: begin: %w", err)
	}
	if err := insertJob(ctx, tx, job, frameworks); err != nil {
		return errors.Join(err, rollback(tx))
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("save job: commit: %w", err)
	}
	return nil
}

const frameworkQuery = "SELECT framework FROM job_framework WHERE fingerprint = ? ORDER BY framework"

func (r *JobRepository) PendingJobs(ctx context.Context, source string) ([]app.PendingJob, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("list pending jobs: begin: %w", err)
	}
	pending, err := listPendingJobs(ctx, tx, source)
	if err != nil {
		return nil, errors.Join(err, rollback(tx))
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("list pending jobs: commit: %w", err)
	}
	return pending, nil
}

func listPendingJobs(ctx context.Context, q querier, source string) ([]app.PendingJob, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+storedJobColumns+`
		FROM job j
		WHERE j.source_name = ?
			AND j.state = 'pending'
			AND j.gone_at IS NULL
			AND NOT EXISTS (
				SELECT 1 FROM rejection r
				WHERE r.source_name = j.source_name
					AND r.source_url = j.source_url
					AND r.reason IN ('stale', 'too-old')
			)
		ORDER BY j.published_at DESC, j.fingerprint ASC`, source)
	if err != nil {
		return nil, fmt.Errorf("list pending jobs: %w", err)
	}
	var stored []storedJob
	for rows.Next() {
		var s storedJob
		if err := rows.Scan(s.scanColumns()...); err != nil {
			return nil, errors.Join(fmt.Errorf("list pending jobs: scan: %w", err), rows.Close())
		}
		stored = append(stored, s)
	}
	if err := rows.Err(); err != nil {
		return nil, errors.Join(fmt.Errorf("list pending jobs: rows: %w", err), rows.Close())
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("list pending jobs: close: %w", err)
	}
	pending := make([]app.PendingJob, 0, len(stored))
	for _, row := range stored {
		job, err := rebuildJob(ctx, q, row)
		if err != nil {
			return nil, fmt.Errorf("list pending jobs: rebuild %s: %w", row.fingerprint, err)
		}
		frameworks, err := rebuildFrameworks(ctx, q, row.fingerprint)
		if err != nil {
			return nil, fmt.Errorf("list pending jobs: frameworks %s: %w", row.fingerprint, err)
		}
		pending = append(pending, app.PendingJob{Job: job, Frameworks: frameworks})
	}
	return pending, nil
}

func rebuildFrameworks(ctx context.Context, q querier, fingerprint string) ([]domain.Framework, error) {
	names, err := childValues(ctx, q, frameworkQuery, fingerprint)
	if err != nil {
		return nil, err
	}
	frameworks := make([]domain.Framework, 0, len(names))
	for _, name := range names {
		fw, err := domain.ParseFramework(name)
		if err != nil {
			return nil, fmt.Errorf("framework: %w", err)
		}
		frameworks = append(frameworks, fw)
	}
	return frameworks, nil
}

func insertJob(ctx context.Context, tx *sql.Tx, job domain.Job, frameworks []domain.Framework) error {
	fingerprint := string(job.Fingerprint())
	salary := job.Salary()
	var currency, period any
	var lower, upper any
	if salary.Kind() != domain.SalaryNone {
		currency = salary.Min().Currency().Code()
		period = string(salary.Period())
		lower = salary.Min().Amount()
		upper = salary.Max().Amount()
	}
	var country, scopeKind, region any
	var countries []domain.Country
	if c, ok := job.Location().Country(); ok {
		country = c.Code()
	}
	if scope, ok := job.Location().Scope(); ok {
		scopeKind = string(scope.Kind())
		if scope.Kind() == domain.ScopeRegion {
			region = string(scope.Region())
		}
		countries = scope.Countries()
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO job (
		fingerprint, title, company, source_name, source_url, apply_link, summary,
		contract_type, work_model, area, level, salary_kind, salary_currency,
		salary_min, salary_max, salary_period, country, remote_scope,
		remote_region, language, published_at, expires_at, state
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'pending')
	ON CONFLICT (fingerprint) DO NOTHING`,
		fingerprint, job.Title(), job.Company(), job.SourceName(), job.SourceURL(),
		job.ApplyLink(), job.Summary(),
		stringOrNull(string(job.ContractType())), stringOrNull(string(job.WorkModel())),
		string(job.Area()), stringOrNull(string(job.Level())), string(salary.Kind()), currency,
		lower, upper, period, country, scopeKind, region,
		job.Language().Primary(), job.PublishedAt().Unix(), unixOrNull(job.ExpiresAt()))
	if err != nil {
		return fmt.Errorf("save job: insert: %w", err)
	}
	inserted, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("save job: count rows: %w", err)
	}
	if inserted == 0 {
		return nil
	}
	for _, language := range job.StackLanguages() {
		if err := insertOne(tx.ExecContext(ctx,
			"INSERT INTO stack_language (fingerprint, language) VALUES (?, ?)",
			fingerprint, string(language))); err != nil {
			return fmt.Errorf("save job: stack language: %w", err)
		}
	}
	for _, c := range countries {
		if err := insertOne(tx.ExecContext(ctx,
			"INSERT INTO remote_country (fingerprint, country) VALUES (?, ?)",
			fingerprint, c.Code())); err != nil {
			return fmt.Errorf("save job: remote country: %w", err)
		}
	}
	for _, fw := range frameworks {
		if err := insertOne(tx.ExecContext(ctx,
			"INSERT INTO job_framework (fingerprint, framework) VALUES (?, ?)",
			fingerprint, string(fw))); err != nil {
			return fmt.Errorf("save job: framework: %w", err)
		}
	}
	return nil
}

func affected(result sql.Result, err error) (int64, error) {
	if err != nil {
		return 0, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("count rows: %w", err)
	}
	return n, nil
}

func insertOne(result sql.Result, err error) error {
	n, err := affected(result, err)
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("%d rows affected, want 1", n)
	}
	return nil
}

func (r *JobRepository) SaveRejection(ctx context.Context, raw app.RawJob, reason domain.RejectionReason) (bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("save rejection: begin: %w", err)
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO rejection (source_name, source_url, reason, rejected_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT (source_name, source_url, reason) DO NOTHING`,
		raw.SourceName, raw.SourceURL, string(reason), r.clock.Now().Unix())
	if err != nil {
		return false, errors.Join(fmt.Errorf("save rejection: %w", err), rollback(tx))
	}
	inserted, err := res.RowsAffected()
	if err != nil {
		return false, errors.Join(fmt.Errorf("save rejection: count rows: %w", err), rollback(tx))
	}
	if inserted == 0 {
		if err := insertOne(tx.ExecContext(ctx, `UPDATE rejection SET rejected_at = ?
			WHERE source_name = ? AND source_url = ? AND reason = ?`,
			r.clock.Now().Unix(), raw.SourceName, raw.SourceURL, string(reason))); err != nil {
			return false, errors.Join(fmt.Errorf("save rejection: %w", err), rollback(tx))
		}
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("save rejection: commit: %w", err)
	}
	return inserted == 1, nil
}

func (r *JobRepository) RecordThread(ctx context.Context, fingerprint domain.Fingerprint, threadID string) (int, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("record thread: begin: %w", err)
	}
	var row storedJob
	err = tx.QueryRowContext(ctx,
		`SELECT `+storedJobColumns+` FROM job WHERE fingerprint = ?`,
		string(fingerprint)).Scan(row.scanColumns()...)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, errors.Join(fmt.Errorf("record thread: %w: %s", ErrJobNotFound, fingerprint), rollback(tx))
	}
	if err != nil {
		return 0, errors.Join(fmt.Errorf("record thread: read: %w", err), rollback(tx))
	}
	if err := insertOne(tx.ExecContext(ctx,
		"UPDATE job SET state = 'published', thread_id = ? WHERE fingerprint = ?",
		threadID, string(fingerprint))); err != nil {
		return 0, errors.Join(fmt.Errorf("record thread: %w", err), rollback(tx))
	}
	queued := 0
	if !row.threadID.Valid {
		var queueErr error
		queued, queueErr = queueWithSavepoint(ctx, tx, row, r.clock.Now().Unix())
		if queueErr != nil {
			if commitErr := tx.Commit(); commitErr != nil {
				return 0, fmt.Errorf("record thread: commit (%s): %w", queueErr.Error(), commitErr)
			}
			return 0, queueErr
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("record thread: commit: %w", err)
	}
	return queued, nil
}

func queueWithSavepoint(ctx context.Context, tx *sql.Tx, row storedJob, now int64) (int, error) {
	if err := execOnly(tx.ExecContext(ctx, "SAVEPOINT queue_dms")); err != nil {
		return 0, fmt.Errorf("%w: savepoint: %w", app.ErrDMsNotQueued, err)
	}
	queued, err := queueMatchingDMs(ctx, tx, row, now)
	if err != nil {
		rbErr := execOnly(tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT queue_dms"))
		relErr := execOnly(tx.ExecContext(ctx, "RELEASE SAVEPOINT queue_dms"))
		return 0, errors.Join(fmt.Errorf("%w: %w", app.ErrDMsNotQueued, err), rbErr, relErr)
	}
	if err := execOnly(tx.ExecContext(ctx, "RELEASE SAVEPOINT queue_dms")); err != nil {
		return 0, fmt.Errorf("%w: release savepoint: %w", app.ErrDMsNotQueued, err)
	}
	return queued, nil
}

func queueMatchingDMs(ctx context.Context, tx *sql.Tx, row storedJob, now int64) (int, error) {
	job, err := rebuildJob(ctx, tx, row)
	if err != nil {
		return 0, fmt.Errorf("record thread: rebuild job: %w", err)
	}
	filters, err := listFiltersTx(ctx, tx)
	if err != nil {
		return 0, fmt.Errorf("record thread: list member filters: %w", err)
	}
	queued := 0
	for _, member := range app.MatchingMembers(job, filters) {
		res, err := tx.ExecContext(ctx,
			`INSERT INTO pending_dm (user_id, fingerprint, created_at)
			VALUES (?, ?, ?)
			ON CONFLICT (user_id, fingerprint) DO NOTHING`,
			member.UserID, row.fingerprint, now)
		if err != nil {
			return 0, fmt.Errorf("record thread: queue pending DM: %w", err)
		}
		inserted, err := res.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("record thread: count queued DMs: %w", err)
		}
		if inserted == 0 {
			continue
		}
		if err := insertMatchedFilters(ctx, tx, member.UserID, row.fingerprint, member.MatchedFilters(job)); err != nil {
			return 0, fmt.Errorf("record thread: %w", err)
		}
		queued++
	}
	if queued == 0 {
		return 0, nil
	}
	day := app.CountDay(time.Unix(now, 0))
	if err := addToDay(ctx, tx, app.NotificationCounts{Day: day, Queued: queued}); err != nil {
		return 0, fmt.Errorf("record thread: %w", err)
	}
	return queued, nil
}
