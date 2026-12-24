package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"vacant/internal/domain"
)

const SearchPageSize = 10

var ErrInvalidQuery = errors.New("invalid query")

type QueryError struct {
	Field  string
	Reason string
}

func (e *QueryError) Error() string {
	return fmt.Sprintf("%s: %s: %s", ErrInvalidQuery, e.Field, e.Reason)
}

func (e *QueryError) Unwrap() error { return ErrInvalidQuery }

type Query struct {
	Area         domain.Area
	Level        domain.Level
	WorkModel    domain.WorkModel
	ContractType domain.ContractType
	Language     domain.ProgrammingLanguage
	Currency     domain.Currency
	Country      domain.Country
	MinSalary    int64
	Period       domain.Period
	Keyword      string
	Page         int

	ExcludeMissingData bool
}

func (q Query) Validate() error {
	if q.Page < 1 {
		return &QueryError{Field: "page", Reason: "must-be-positive"}
	}
	if q.MinSalary < 0 {
		return &QueryError{Field: "minimum_salary", Reason: "must-not-be-negative"}
	}
	if q.MinSalary > 0 && q.Currency == (domain.Currency{}) {
		return &QueryError{Field: "currency", Reason: "required-with-minimum-salary"}
	}
	if q.MinSalary > 0 && q.Period == "" {
		return &QueryError{Field: "period", Reason: "required-with-minimum-salary"}
	}
	for _, err := range []error{
		checkQueryCatalog("area", domain.Areas(), q.Area),
		checkQueryCatalog("level", domain.Levels(), q.Level),
		checkQueryCatalog("work_model", domain.WorkModels(), q.WorkModel),
		checkQueryCatalog("contract_type", domain.ContractTypes(), q.ContractType),
		checkQueryCatalog("language", domain.ProgrammingLanguages(), q.Language),
		checkQueryCatalog("period", domain.Periods(), q.Period),
	} {
		if err != nil {
			return err
		}
	}
	return nil
}

func checkQueryCatalog[T ~string](field string, valid []T, value T) error {
	if value == "" || slices.Contains(valid, value) {
		return nil
	}
	return &QueryError{Field: field, Reason: "unknown-value"}
}

type SearchHit struct {
	Job      domain.Job
	ThreadID string
	Listed   bool
}

type SearchResult struct {
	Hits  []SearchHit
	Total int
	Page  int
}

func NormalizeSearchText(s string) string {
	return foldAccents(strings.ToLower(strings.TrimSpace(s)))
}

type SearchJobs struct {
	repository SearchRepository
}

func NewSearchJobs(repository SearchRepository) *SearchJobs {
	return &SearchJobs{repository: repository}
}

func (s *SearchJobs) Run(ctx context.Context, query Query) (SearchResult, error) {
	if err := ctx.Err(); err != nil {
		return SearchResult{}, fmt.Errorf("search jobs: %w", err)
	}
	if err := query.Validate(); err != nil {
		return SearchResult{}, err
	}
	query.Keyword = strings.TrimSpace(query.Keyword)
	result, err := s.repository.SearchJobs(ctx, query)
	if err != nil {
		return SearchResult{}, fmt.Errorf("search jobs: %w", err)
	}
	return result, nil
}
