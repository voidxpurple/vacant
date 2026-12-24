package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

	"vacant/internal/app"
	"vacant/internal/domain"
)

var _ app.SearchRepository = (*JobRepository)(nil)

func (r *JobRepository) SearchJobs(ctx context.Context, query app.Query) (app.SearchResult, error) {
	if err := ctx.Err(); err != nil {
		return app.SearchResult{}, fmt.Errorf("search jobs: %w", err)
	}
	if err := query.Validate(); err != nil {
		return app.SearchResult{}, fmt.Errorf("search jobs: %w", err)
	}
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return app.SearchResult{}, fmt.Errorf("search jobs: begin: %w", err)
	}
	result, err := searchJobsTx(ctx, tx, query)
	if err != nil {
		return app.SearchResult{}, errors.Join(err, rollback(tx))
	}
	if err := tx.Commit(); err != nil {
		return app.SearchResult{}, fmt.Errorf("search jobs: commit: %w", err)
	}
	return result, nil
}

func searchJobsTx(ctx context.Context, tx *sql.Tx, query app.Query) (app.SearchResult, error) {
	where, whereArgs := buildSearchWhere(query)
	var total int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM job j WHERE "+where, whereArgs...).Scan(&total); err != nil {
		return app.SearchResult{}, fmt.Errorf("search jobs: count: %w", err)
	}
	if total == 0 || query.Page-1 > (total-1)/app.SearchPageSize {
		return app.SearchResult{Total: total, Page: query.Page}, nil
	}

	offset := (query.Page - 1) * app.SearchPageSize
	selectQuery, selectArgs := buildSearchSelect(where, whereArgs, offset)
	stored, err := readSearchRows(ctx, tx, selectQuery, selectArgs)
	if err != nil {
		return app.SearchResult{}, err
	}

	hits := make([]app.SearchHit, 0, len(stored))
	for _, row := range stored {
		job, err := rebuildJob(ctx, tx, row)
		if err != nil {
			return app.SearchResult{}, fmt.Errorf("search jobs: rebuild %s: %w", row.fingerprint, err)
		}
		hits = append(hits, app.SearchHit{Job: job, ThreadID: row.threadID.String, Listed: !row.threadID.Valid})
	}
	return app.SearchResult{Hits: hits, Total: total, Page: query.Page}, nil
}

func readSearchRows(ctx context.Context, q querier, query string, args []any) ([]storedJob, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("search jobs: query: %w", err)
	}
	var stored []storedJob
	for rows.Next() {
		var s storedJob
		if err := rows.Scan(s.scanColumns()...); err != nil {
			return nil, errors.Join(fmt.Errorf("search jobs: scan: %w", err), rows.Close())
		}
		stored = append(stored, s)
	}
	if err := rows.Err(); err != nil {
		return nil, errors.Join(fmt.Errorf("search jobs: rows: %w", err), rows.Close())
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("search jobs: close: %w", err)
	}
	return stored, nil
}

func buildSearchSelect(where string, whereArgs []any, offset int) (string, []any) {
	priority := domain.PriorityLanguages()
	query := "SELECT " + storedJobColumns + ` FROM job j WHERE ` + where + `
		ORDER BY CASE WHEN EXISTS (
			SELECT 1 FROM stack_language pl
			WHERE pl.fingerprint = j.fingerprint AND pl.language IN (` + placeholders(len(priority)) + `)
		) THEN 0 ELSE 1 END,
		((j.contract_type IS NULL) +
		 (j.level IS NULL) +
		 (j.work_model IS NULL) +
		 (j.country IS NULL AND j.remote_scope IS NULL) +
		 (j.salary_kind = 'none')),
		CASE j.salary_kind WHEN 'fixed' THEN 0 WHEN 'range' THEN 1 ELSE 2 END,
		j.published_at DESC,
		j.fingerprint ASC
		LIMIT ? OFFSET ?`
	args := make([]any, 0, len(whereArgs)+len(priority)+2)
	args = append(args, whereArgs...)
	for _, lang := range priority {
		args = append(args, string(lang))
	}
	args = append(args, app.SearchPageSize, offset)
	return query, args
}

func buildSearchWhere(query app.Query) (string, []any) {
	clauses := []string{"j.state IN ('published', 'listed')", "j.gone_at IS NULL"}
	var args []any
	if query.ExcludeMissingData {
		clauses = append(clauses,
			"j.contract_type IS NOT NULL AND j.level IS NOT NULL AND j.work_model IS NOT NULL "+
				"AND (j.country IS NOT NULL OR j.remote_scope IS NOT NULL)")
	}

	for _, eq := range []struct {
		column string
		value  string
	}{
		{"j.area", string(query.Area)},
		{"j.level", string(query.Level)},
		{"j.work_model", string(query.WorkModel)},
		{"j.contract_type", string(query.ContractType)},
	} {
		if eq.value != "" {
			if eq.column == "j.area" {
				clauses = append(clauses, eq.column+" = ?")
			} else {
				clauses = append(clauses, "("+eq.column+" = ? OR "+eq.column+" IS NULL)")
			}
			args = append(args, eq.value)
		}
	}

	if query.Language != "" {
		clauses = append(clauses,
			"EXISTS (SELECT 1 FROM stack_language sl WHERE sl.fingerprint = j.fingerprint AND sl.language = ?)")
		args = append(args, string(query.Language))
	}

	clauses, args = appendSalaryFilter(clauses, args, query)
	clauses, args = appendCountryFilter(clauses, args, query.Country)

	if keyword := app.NormalizeSearchText(query.Keyword); keyword != "" {
		clauses = append(clauses,
			"(instr("+foldSQL("j.title")+", ?) > 0 OR instr("+foldSQL("j.company")+", ?) > 0 OR instr("+foldSQL("j.summary")+", ?) > 0)")
		args = append(args, keyword, keyword, keyword)
	}

	return strings.Join(clauses, " AND "), args
}

func appendSalaryFilter(clauses []string, args []any, query app.Query) ([]string, []any) {
	if query.MinSalary > 0 {
		clauses = append(clauses,
			"j.salary_kind <> 'none' AND j.salary_currency = ? AND j.salary_period = ? AND j.salary_max >= ?")
		return clauses, append(args, query.Currency.Code(), string(query.Period), query.MinSalary)
	}
	if query.Currency != (domain.Currency{}) {
		clauses = append(clauses, "j.salary_kind <> 'none' AND j.salary_currency = ?")
		return clauses, append(args, query.Currency.Code())
	}
	return clauses, args
}

func appendCountryFilter(clauses []string, args []any, country domain.Country) ([]string, []any) {
	if country == (domain.Country{}) {
		return clauses, args
	}
	code := country.Code()
	branches := []string{
		"(j.country IS NULL AND j.remote_scope IS NULL)",
		"(j.country IS NOT NULL AND j.country = ?)",
		"j.remote_scope = 'worldwide'",
		"(j.remote_scope = 'countries' AND j.fingerprint IN (SELECT rc.fingerprint FROM remote_country rc WHERE rc.country = ?))",
	}
	branchArgs := []any{code, code}
	if regions := matchingRegions(country); len(regions) > 0 {
		branches = append(branches,
			"(j.remote_scope = 'region' AND j.remote_region IN ("+placeholders(len(regions))+"))")
		for _, region := range regions {
			branchArgs = append(branchArgs, region)
		}
	}
	clauses = append(clauses, "("+strings.Join(branches, " OR ")+")")
	return clauses, append(args, branchArgs...)
}

func matchingRegions(country domain.Country) []string {
	var regions []string
	for _, region := range domain.Regions() {
		if slices.Contains(region.Countries(), country) {
			regions = append(regions, string(region))
		}
	}
	return regions
}

func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	return "?" + strings.Repeat(", ?", n-1)
}

func foldSQL(expr string) string {
	type foldPair struct {
		code int
		to   string
	}
	pairs := []foldPair{
		{0xc0, "a"}, {0xc1, "a"}, {0xc2, "a"}, {0xc3, "a"}, {0xc4, "a"}, {0xc5, "a"},
		{0xc7, "c"},
		{0xc8, "e"}, {0xc9, "e"}, {0xca, "e"}, {0xcb, "e"},
		{0xcc, "i"}, {0xcd, "i"}, {0xce, "i"}, {0xcf, "i"},
		{0xd1, "n"},
		{0xd2, "o"}, {0xd3, "o"}, {0xd4, "o"}, {0xd5, "o"}, {0xd6, "o"},
		{0xd9, "u"}, {0xda, "u"}, {0xdb, "u"}, {0xdc, "u"},
		{0xdd, "y"},
		{0xe0, "a"}, {0xe1, "a"}, {0xe2, "a"}, {0xe3, "a"}, {0xe4, "a"}, {0xe5, "a"},
		{0xe7, "c"},
		{0xe8, "e"}, {0xe9, "e"}, {0xea, "e"}, {0xeb, "e"},
		{0xec, "i"}, {0xed, "i"}, {0xee, "i"}, {0xef, "i"},
		{0xf1, "n"},
		{0xf2, "o"}, {0xf3, "o"}, {0xf4, "o"}, {0xf5, "o"}, {0xf6, "o"},
		{0xf9, "u"}, {0xfa, "u"}, {0xfb, "u"}, {0xfc, "u"},
		{0xfd, "y"}, {0xff, "y"},
		{0x178, "y"},
	}
	out := "lower(" + expr + ")"
	for _, p := range pairs {
		out = fmt.Sprintf("replace(%s, char(%d), '%s')", out, p.code, p.to)
	}
	return out
}
