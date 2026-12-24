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

var (
	_ app.GoneRepository        = (*JobRepository)(nil)
	_ app.CompanyGoneRepository = (*JobRepository)(nil)
)

const (
	resetSourceMissesQuery = `UPDATE job SET missed_runs = 0
		WHERE source_name = ? AND gone_at IS NULL AND fingerprint IN (SELECT fingerprint FROM seen_job)`
	addSourceMissesQuery = `UPDATE job SET missed_runs = missed_runs + 1
		WHERE source_name = ? AND gone_at IS NULL AND fingerprint NOT IN (SELECT fingerprint FROM seen_job)
		RETURNING fingerprint, missed_runs`
	resetCompanyMissesQuery = `UPDATE job SET missed_runs = 0
		WHERE source_name = ? AND company = ? AND gone_at IS NULL AND fingerprint IN (SELECT fingerprint FROM seen_job)`
	addCompanyMissesQuery = `UPDATE job SET missed_runs = missed_runs + 1
		WHERE source_name = ? AND company = ? AND gone_at IS NULL AND fingerprint NOT IN (SELECT fingerprint FROM seen_job)
		RETURNING fingerprint, missed_runs`
)

func exec(_ sql.Result, err error) error { return err }

func (r *JobRepository) IsGone(ctx context.Context, fingerprint domain.Fingerprint) (bool, error) {
	var gone bool
	err := r.db.QueryRowContext(ctx,
		"SELECT EXISTS (SELECT 1 FROM job WHERE fingerprint = ? AND gone_at IS NOT NULL)",
		string(fingerprint)).Scan(&gone)
	if err != nil {
		return false, fmt.Errorf("check gone job: %w", err)
	}
	return gone, nil
}

func (r *JobRepository) MarkGone(ctx context.Context, fingerprint domain.Fingerprint, at time.Time) error {
	if err := exec(r.db.ExecContext(ctx, `UPDATE job
		SET gone_at = ?,
			action_state = CASE WHEN thread_id IS NOT NULL THEN 'pending' END
		WHERE fingerprint = ? AND gone_at IS NULL`,
		at.Unix(), string(fingerprint))); err != nil {
		return fmt.Errorf("mark job gone: %w", err)
	}
	return nil
}

func unixOrNull(at time.Time) sql.NullInt64 {
	return sql.NullInt64{Int64: at.Unix(), Valid: !at.IsZero()}
}

func stringOrNull(s string) sql.NullString {
	return sql.NullString{String: s, Valid: s != ""}
}

func (r *JobRepository) RecordExpiry(ctx context.Context, job domain.Job) error {
	if err := exec(r.db.ExecContext(ctx, `UPDATE job SET expires_at = ?
		WHERE fingerprint = ? AND source_name = ? AND gone_at IS NULL`,
		unixOrNull(job.ExpiresAt()), string(job.Fingerprint()), job.SourceName())); err != nil {
		return fmt.Errorf("record expiry: %w", err)
	}
	return nil
}

func (r *JobRepository) ExpiredJobs(
	ctx context.Context, source string, now time.Time,
) ([]domain.Fingerprint, error) {
	values, err := childValues(ctx, r.db, `SELECT fingerprint FROM job
		WHERE source_name = ? AND gone_at IS NULL AND expires_at <= ?
		ORDER BY fingerprint`, source, now.Unix())
	if err != nil {
		return nil, fmt.Errorf("list expired jobs: %w", err)
	}
	expired := make([]domain.Fingerprint, len(values))
	for i, value := range values {
		expired[i] = domain.Fingerprint(value)
	}
	return expired, nil
}

func (r *JobRepository) OpenJobs(ctx context.Context, source string) ([]app.OpenJob, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT fingerprint, source_url FROM job
		WHERE source_name = ? AND gone_at IS NULL
		ORDER BY fingerprint`, source)
	if err != nil {
		return nil, fmt.Errorf("list open jobs: %w", err)
	}
	var open []app.OpenJob
	for rows.Next() {
		var fingerprint, sourceURL string
		if err := rows.Scan(&fingerprint, &sourceURL); err != nil {
			return nil, errors.Join(fmt.Errorf("list open jobs: scan: %w", err), rows.Close())
		}
		open = append(open, app.OpenJob{Fingerprint: domain.Fingerprint(fingerprint), SourceURL: sourceURL})
	}
	if err := rows.Err(); err != nil {
		return nil, errors.Join(fmt.Errorf("list open jobs: rows: %w", err), rows.Close())
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("list open jobs: close: %w", err)
	}
	return open, nil
}

func (r *JobRepository) RecordCollection(
	ctx context.Context, source string, seen []domain.Fingerprint,
) ([]app.MissedJob, error) {
	return r.recordCollectionTx(ctx, resetSourceMissesQuery, addSourceMissesQuery, []any{source}, seen)
}

func (r *JobRepository) RecordCompanyCollection(
	ctx context.Context, source, company string, seen []domain.Fingerprint,
) ([]app.MissedJob, error) {
	return r.recordCollectionTx(
		ctx, resetCompanyMissesQuery, addCompanyMissesQuery, []any{source, company}, seen)
}

func (r *JobRepository) recordCollectionTx(
	ctx context.Context, resetQuery, addQuery string, args []any, seen []domain.Fingerprint,
) ([]app.MissedJob, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("record collection: begin: %w", err)
	}
	missed, err := recordCollection(ctx, tx, resetQuery, addQuery, args, seen)
	if err != nil {
		return nil, errors.Join(err, rollback(tx))
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("record collection: commit: %w", err)
	}
	return missed, nil
}

func recordCollection(
	ctx context.Context, tx *sql.Tx, resetQuery, addQuery string, args []any, seen []domain.Fingerprint,
) ([]app.MissedJob, error) {
	if err := exec(tx.ExecContext(ctx,
		"CREATE TEMP TABLE IF NOT EXISTS seen_job (fingerprint TEXT PRIMARY KEY) WITHOUT ROWID")); err != nil {
		return nil, fmt.Errorf("record collection: seen table: %w", err)
	}
	if err := exec(tx.ExecContext(ctx, "DELETE FROM seen_job")); err != nil {
		return nil, fmt.Errorf("record collection: clear seen: %w", err)
	}
	for _, fingerprint := range seen {
		if err := exec(tx.ExecContext(ctx,
			"INSERT OR IGNORE INTO seen_job (fingerprint) VALUES (?)", string(fingerprint))); err != nil {
			return nil, fmt.Errorf("record collection: seen job: %w", err)
		}
	}
	if err := exec(tx.ExecContext(ctx, resetQuery, args...)); err != nil {
		return nil, fmt.Errorf("record collection: reset misses: %w", err)
	}
	rows, err := tx.QueryContext(ctx, addQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("record collection: add misses: %w", err)
	}
	var missed []app.MissedJob
	for rows.Next() {
		var fingerprint string
		var misses int
		if err := rows.Scan(&fingerprint, &misses); err != nil {
			return nil, errors.Join(fmt.Errorf("record collection: scan: %w", err), rows.Close())
		}
		missed = append(missed, app.MissedJob{Fingerprint: domain.Fingerprint(fingerprint), Misses: misses})
	}
	if err := rows.Err(); err != nil {
		return nil, errors.Join(fmt.Errorf("record collection: rows: %w", err), rows.Close())
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("record collection: close: %w", err)
	}
	return missed, nil
}

func (r *JobRepository) PendingGoneActions(ctx context.Context, source string) ([]app.GoneJob, error) {
	stored, err := r.pendingRows(ctx, source)
	if err != nil {
		return nil, err
	}
	pending := make([]app.GoneJob, 0, len(stored))
	for _, row := range stored {
		job, err := rebuildJob(ctx, r.db, row)
		if err != nil {
			return nil, fmt.Errorf("list gone posts: rebuild %s: %w", row.fingerprint, err)
		}
		pending = append(pending, app.GoneJob{
			Job: job, ThreadID: row.threadID.String, ClassicPost: row.classicPost, Attempts: row.attempts,
		})
	}
	return pending, nil
}

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

const storedJobColumns = `fingerprint, title, company, source_name, source_url,
	apply_link, summary, contract_type, work_model, area, level, salary_kind, language,
	thread_id, salary_currency, salary_period, country, remote_scope, remote_region,
	salary_min, salary_max, published_at, expires_at`

type storedJob struct {
	fingerprint, title, company, sourceName, sourceURL, applyLink, summary string
	area, salaryKind, language                                             string
	contractType, workModel, level                                         sql.NullString
	threadID, salaryCurrency, salaryPeriod, country, remoteScope           sql.NullString
	remoteRegion                                                           sql.NullString
	salaryMin, salaryMax, expiresAt                                        sql.NullInt64
	publishedAt                                                            int64
	attempts                                                               int
	classicPost                                                            bool
}

func (s *storedJob) scanColumns(extra ...any) []any {
	cols := []any{
		&s.fingerprint, &s.title, &s.company, &s.sourceName, &s.sourceURL,
		&s.applyLink, &s.summary, &s.contractType, &s.workModel, &s.area, &s.level, &s.salaryKind,
		&s.language, &s.threadID, &s.salaryCurrency, &s.salaryPeriod, &s.country, &s.remoteScope,
		&s.remoteRegion, &s.salaryMin, &s.salaryMax, &s.publishedAt, &s.expiresAt,
	}
	return append(cols, extra...)
}

func (r *JobRepository) pendingRows(ctx context.Context, source string) ([]storedJob, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+storedJobColumns+`, action_attempts, classic_post
		FROM job
		WHERE source_name = ? AND action_state = 'pending'
		ORDER BY gone_at, fingerprint`, source)
	if err != nil {
		return nil, fmt.Errorf("list gone posts: %w", err)
	}
	var stored []storedJob
	for rows.Next() {
		var s storedJob
		if err := rows.Scan(s.scanColumns(&s.attempts, &s.classicPost)...); err != nil {
			return nil, errors.Join(fmt.Errorf("list gone posts: scan: %w", err), rows.Close())
		}
		stored = append(stored, s)
	}
	if err := rows.Err(); err != nil {
		return nil, errors.Join(fmt.Errorf("list gone posts: rows: %w", err), rows.Close())
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("list gone posts: close: %w", err)
	}
	return stored, nil
}

func rebuildJob(ctx context.Context, q querier, s storedJob) (domain.Job, error) {
	salary, err := rebuildSalary(s)
	if err != nil {
		return domain.Job{}, err
	}
	location, err := rebuildLocation(ctx, q, s)
	if err != nil {
		return domain.Job{}, err
	}
	language, err := domain.NewContentLanguage(s.language)
	if err != nil {
		return domain.Job{}, fmt.Errorf("language: %w", err)
	}
	stack, err := childValues(ctx, q, stackLanguageQuery, s.fingerprint)
	if err != nil {
		return domain.Job{}, err
	}
	var languages []domain.ProgrammingLanguage
	for _, name := range stack {
		parsed, err := domain.ParseProgrammingLanguage(name)
		if err != nil {
			return domain.Job{}, fmt.Errorf("stack language: %w", err)
		}
		languages = append(languages, parsed)
	}
	var expiresAt time.Time
	if s.expiresAt.Valid {
		expiresAt = time.Unix(s.expiresAt.Int64, 0).UTC()
	}
	job, err := domain.NewJobKeepingApplyLink(domain.JobCandidate{
		Title:          s.title,
		Company:        s.company,
		SourceName:     s.sourceName,
		SourceURL:      s.sourceURL,
		ApplyLink:      s.applyLink,
		Summary:        s.summary,
		ContractType:   domain.ContractType(s.contractType.String),
		WorkModel:      domain.WorkModel(s.workModel.String),
		Area:           domain.Area(s.area),
		Level:          domain.Level(s.level.String),
		Salary:         salary,
		Location:       location,
		Language:       language,
		StackLanguages: languages,
		PublishedAt:    time.Unix(s.publishedAt, 0).UTC(),
		ExpiresAt:      expiresAt,
	})
	if err != nil {
		return domain.Job{}, fmt.Errorf("job: %w", err)
	}
	return job, nil
}

func rebuildSalary(s storedJob) (domain.Salary, error) {
	if domain.SalaryKind(s.salaryKind) == domain.SalaryNone {
		return domain.Salary{}, nil
	}
	currency, err := domain.NewCurrency(s.salaryCurrency.String)
	if err != nil {
		return domain.Salary{}, fmt.Errorf("salary currency: %w", err)
	}
	lower, err := domain.NewMoney(s.salaryMin.Int64, currency)
	if err != nil {
		return domain.Salary{}, fmt.Errorf("salary minimum: %w", err)
	}
	upper, err := domain.NewMoney(s.salaryMax.Int64, currency)
	if err != nil {
		return domain.Salary{}, fmt.Errorf("salary maximum: %w", err)
	}
	salary, err := domain.NewSalary(lower, upper, domain.Period(s.salaryPeriod.String))
	if err != nil {
		return domain.Salary{}, fmt.Errorf("salary: %w", err)
	}
	return salary, nil
}

func rebuildLocation(ctx context.Context, q querier, s storedJob) (domain.Location, error) {
	if s.country.Valid {
		country, err := domain.NewCountry(s.country.String)
		if err != nil {
			return domain.Location{}, fmt.Errorf("country: %w", err)
		}
		return domain.CountryLocation(country), nil
	}
	if !s.remoteScope.Valid {
		return domain.Location{}, nil
	}
	var scope domain.RemoteScope
	switch domain.ScopeKind(s.remoteScope.String) {
	case domain.ScopeRegion:
		region, err := domain.ParseRegion(s.remoteRegion.String)
		if err != nil {
			return domain.Location{}, fmt.Errorf("remote region: %w", err)
		}
		if scope, err = domain.RegionScope(region); err != nil {
			return domain.Location{}, fmt.Errorf("remote region scope: %w", err)
		}
	case domain.ScopeCountries:
		codes, err := childValues(ctx, q, remoteCountryQuery, s.fingerprint)
		if err != nil {
			return domain.Location{}, err
		}
		countries := make([]domain.Country, 0, len(codes))
		for _, code := range codes {
			country, err := domain.NewCountry(code)
			if err != nil {
				return domain.Location{}, fmt.Errorf("remote country: %w", err)
			}
			countries = append(countries, country)
		}
		if scope, err = domain.CountriesScope(countries...); err != nil {
			return domain.Location{}, fmt.Errorf("remote countries scope: %w", err)
		}
	default:
		scope = domain.WorldwideScope()
	}
	return domain.RemoteLocation(scope), nil
}

const (
	stackLanguageQuery = "SELECT language FROM stack_language WHERE fingerprint = ? ORDER BY language"
	remoteCountryQuery = "SELECT country FROM remote_country WHERE fingerprint = ? ORDER BY country"
)

func childValues(ctx context.Context, q querier, query string, args ...any) ([]string, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("read child rows: %w", err)
	}
	var values []string
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, errors.Join(fmt.Errorf("read child rows: scan: %w", err), rows.Close())
		}
		values = append(values, value)
	}
	if err := rows.Err(); err != nil {
		return nil, errors.Join(fmt.Errorf("read child rows: %w", err), rows.Close())
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("read child rows: close: %w", err)
	}
	return values, nil
}

func (r *JobRepository) RecordGoneAction(
	ctx context.Context, fingerprint domain.Fingerprint, state app.GoneActionState, attempts int,
) error {
	if err := exec(r.db.ExecContext(ctx, `UPDATE job SET action_state = ?, action_attempts = ?
		WHERE fingerprint = ? AND action_state IS NOT NULL`,
		string(state), attempts, string(fingerprint))); err != nil {
		return fmt.Errorf("record gone action: %w", err)
	}
	return nil
}
