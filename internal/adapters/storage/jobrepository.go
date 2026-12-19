package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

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

func (r *JobRepository) IsPublished(ctx context.Context, fingerprint domain.Fingerprint) (bool, error) {
	var published bool
	err := r.db.QueryRowContext(ctx,
		"SELECT EXISTS (SELECT 1 FROM job WHERE fingerprint = ? AND state = 'published')",
		string(fingerprint)).Scan(&published)
	if err != nil {
		return false, fmt.Errorf("check published job: %w", err)
	}
	return published, nil
}

func (r *JobRepository) SaveJob(ctx context.Context, job domain.Job) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("save job: begin: %w", err)
	}
	if err := insertJob(ctx, tx, job); err != nil {
		return errors.Join(err, rollback(tx))
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("save job: commit: %w", err)
	}
	return nil
}

func insertJob(ctx context.Context, tx *sql.Tx, job domain.Job) error {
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
		remote_region, language, published_at, state
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'pending')
	ON CONFLICT (fingerprint) DO NOTHING`,
		fingerprint, job.Title(), job.Company(), job.SourceName(), job.SourceURL(),
		job.ApplyLink(), job.Summary(), string(job.ContractType()), string(job.WorkModel()),
		string(job.Area()), string(job.Level()), string(salary.Kind()), currency,
		lower, upper, period, country, scopeKind, region,
		job.Language().Primary(), job.PublishedAt().Unix())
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

func (r *JobRepository) SaveRejection(ctx context.Context, raw app.RawJob, reason domain.RejectionReason) error {
	if err := insertOne(r.db.ExecContext(ctx, `INSERT INTO rejection (source_name, source_url, reason, rejected_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT (source_name, source_url, reason) DO UPDATE SET rejected_at = excluded.rejected_at`,
		raw.SourceName, raw.SourceURL, string(reason), r.clock.Now().Unix())); err != nil {
		return fmt.Errorf("save rejection: %w", err)
	}
	return nil
}

func (r *JobRepository) RecordThread(ctx context.Context, fingerprint domain.Fingerprint, threadID string) error {
	updated, err := affected(r.db.ExecContext(ctx,
		"UPDATE job SET state = 'published', thread_id = ? WHERE fingerprint = ?",
		threadID, string(fingerprint)))
	if err != nil {
		return fmt.Errorf("record thread: %w", err)
	}
	if updated == 0 {
		return fmt.Errorf("record thread: %w: %s", ErrJobNotFound, fingerprint)
	}
	return nil
}
