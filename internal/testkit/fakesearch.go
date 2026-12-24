package testkit

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"vacant/internal/app"
	"vacant/internal/domain"
)

var _ app.SearchRepository = (*FakeRepository)(nil)

func (r *FakeRepository) SearchJobs(ctx context.Context, query app.Query) (app.SearchResult, error) {
	if err := ctx.Err(); err != nil {
		return app.SearchResult{}, fmt.Errorf("search jobs: %w", err)
	}
	if r.err != nil {
		return app.SearchResult{}, r.err
	}
	if err := query.Validate(); err != nil {
		return app.SearchResult{}, fmt.Errorf("search jobs: %w", err)
	}
	keyword := app.NormalizeSearchText(query.Keyword)
	var matches []app.SearchHit
	for fp, job := range r.jobs {
		threadID := r.threads[fp]
		if threadID == "" && !r.listed[fp] {
			continue
		}
		if _, gone := r.gone[fp]; gone {
			continue
		}
		if matchesQuery(job, query, keyword) {
			matches = append(matches, app.SearchHit{Job: job, ThreadID: threadID, Listed: threadID == ""})
		}
	}
	slices.SortFunc(matches, compareSearchHits)
	total := len(matches)
	start := (query.Page - 1) * app.SearchPageSize
	if start >= total {
		return app.SearchResult{Total: total, Page: query.Page}, nil
	}
	end := min(start+app.SearchPageSize, total)
	return app.SearchResult{
		Hits:  slices.Clone(matches[start:end]),
		Total: total,
		Page:  query.Page,
	}, nil
}

func matchesQuery(job domain.Job, query app.Query, keyword string) bool {
	if query.Area != "" && job.Area() != query.Area {
		return false
	}
	if query.ExcludeMissingData && job.HasMissingData() {
		return false
	}
	if query.Level != "" && job.Level() != "" && job.Level() != query.Level {
		return false
	}
	if query.WorkModel != "" && job.WorkModel() != "" && job.WorkModel() != query.WorkModel {
		return false
	}
	if query.ContractType != "" && job.ContractType() != "" && job.ContractType() != query.ContractType {
		return false
	}
	if query.Language != "" && !slices.Contains(job.StackLanguages(), query.Language) {
		return false
	}
	if !matchesSalary(job.Salary(), query) {
		return false
	}
	if query.Country != (domain.Country{}) && !job.Location().IsZero() && !matchesCountry(job.Location(), query.Country) {
		return false
	}
	if keyword != "" && !matchesKeyword(job, keyword) {
		return false
	}
	return true
}

func matchesSalary(salary domain.Salary, query app.Query) bool {
	if query.Currency != (domain.Currency{}) {
		if salary.Kind() == domain.SalaryNone || salary.Min().Currency() != query.Currency {
			return false
		}
	}
	if query.MinSalary > 0 {
		if salary.Kind() == domain.SalaryNone ||
			salary.Min().Currency() != query.Currency ||
			salary.Period() != query.Period ||
			salary.Max().Amount() < query.MinSalary {
			return false
		}
	}
	return true
}

func matchesCountry(location domain.Location, want domain.Country) bool {
	if c, ok := location.Country(); ok {
		return c == want
	}
	scope, ok := location.Scope()
	if !ok {
		return false
	}
	switch scope.Kind() {
	case domain.ScopeWorldwide:
		return true
	case domain.ScopeRegion:
		return slices.Contains(scope.Region().Countries(), want)
	case domain.ScopeCountries:
		return slices.Contains(scope.Countries(), want)
	default:
		return false
	}
}

func matchesKeyword(job domain.Job, keyword string) bool {
	for _, text := range []string{job.Title(), job.Company(), job.Summary()} {
		if strings.Contains(app.NormalizeSearchText(text), keyword) {
			return true
		}
	}
	return false
}

func hasPriorityLanguage(job domain.Job) bool {
	priority := domain.PriorityLanguages()
	for _, lang := range job.StackLanguages() {
		if slices.Contains(priority, lang) {
			return true
		}
	}
	return false
}

func compareSearchHits(a, b app.SearchHit) int {
	pa, pb := hasPriorityLanguage(a.Job), hasPriorityLanguage(b.Job)
	if pa != pb {
		if pa {
			return -1
		}
		return 1
	}
	if missingDiff := cmp.Compare(a.Job.MissingFields(), b.Job.MissingFields()); missingDiff != 0 {
		return missingDiff
	}
	if rankDiff := cmp.Compare(
		app.SalaryKindRank(a.Job.Salary().Kind()),
		app.SalaryKindRank(b.Job.Salary().Kind()),
	); rankDiff != 0 {
		return rankDiff
	}
	if dateDiff := b.Job.PublishedAt().Compare(a.Job.PublishedAt()); dateDiff != 0 {
		return dateDiff
	}
	return cmp.Compare(a.Job.Fingerprint(), b.Job.Fingerprint())
}
