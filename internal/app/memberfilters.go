package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"vacant/internal/domain"
)

const PendingDMRetention = 24 * time.Hour

type NotifyLocation string

const (
	NotifyLocationBrazil        NotifyLocation = "brazil"
	NotifyLocationInternational NotifyLocation = "international"
)

func NotifyLocationsCatalog() []NotifyLocation {
	return []NotifyLocation{NotifyLocationBrazil, NotifyLocationInternational}
}

func ParseNotifyLocation(raw string) (NotifyLocation, error) {
	switch NotifyLocation(raw) {
	case NotifyLocationBrazil:
		return NotifyLocationBrazil, nil
	case NotifyLocationInternational:
		return NotifyLocationInternational, nil
	default:
		return "", fmt.Errorf("%w: unknown location %q", ErrInvalidMemberFilter, raw)
	}
}

func JobNotifyLocation(job domain.Job) NotifyLocation {
	if job.Location().IsZero() {
		return ""
	}
	if country, ok := job.Location().Country(); ok {
		if country.Code() == "BR" {
			return NotifyLocationBrazil
		}
		return NotifyLocationInternational
	}
	if scope, ok := job.Location().Scope(); ok && scope.Kind() == domain.ScopeCountries {
		countries := scope.Countries()
		if len(countries) == 1 && countries[0].Code() == "BR" {
			return NotifyLocationBrazil
		}
	}
	return NotifyLocationInternational
}

var (
	ErrInvalidMemberFilter = errors.New("invalid member filter")
	ErrDMsNotQueued        = errors.New("DMs not queued")
)

type MemberFilter struct {
	UserID         string
	Stacks         []domain.ProgrammingLanguage
	Areas          []domain.Area
	Levels         []domain.Level
	WorkModels     []domain.WorkModel
	ContractTypes  []domain.ContractType
	Locations      []NotifyLocation
	MutedSources   []string
	IncludeNoStack bool

	IncludeMissingData bool
}

func NewMemberFilter(userID string) MemberFilter {
	return MemberFilter{UserID: userID, IncludeNoStack: true, IncludeMissingData: true}
}

func (f MemberFilter) IsEmpty() bool {
	return len(f.Stacks) == 0 &&
		len(f.Areas) == 0 &&
		len(f.Levels) == 0 &&
		len(f.WorkModels) == 0 &&
		len(f.ContractTypes) == 0 &&
		len(f.Locations) == 0
}

func (f MemberFilter) Matches(job domain.Job) bool {
	if f.IsEmpty() || slices.Contains(f.MutedSources, job.SourceName()) {
		return false
	}
	if !f.IncludeMissingData && job.HasMissingData() {
		return false
	}
	if !matchesStacks(f.Stacks, f.IncludeNoStack, job) {
		return false
	}
	if len(f.Areas) > 0 && !slices.Contains(f.Areas, job.Area()) {
		return false
	}
	return matchesInformed(f.Levels, job.Level()) &&
		matchesInformed(f.WorkModels, job.WorkModel()) &&
		matchesInformed(f.ContractTypes, job.ContractType()) &&
		matchesInformed(f.Locations, JobNotifyLocation(job))
}

func matchesInformed[T ~string](allowed []T, value T) bool {
	return len(allowed) == 0 || value == "" || slices.Contains(allowed, value)
}

func matchesStacks(
	allowed []domain.ProgrammingLanguage,
	includeNoStack bool,
	job domain.Job,
) bool {
	if len(allowed) == 0 {
		return true
	}
	if len(job.StackLanguages()) == 0 {
		return includeNoStack
	}
	return slices.ContainsFunc(filterableStacks(job), func(s domain.ProgrammingLanguage) bool {
		return slices.Contains(allowed, s)
	})
}

func filterableStacks(job domain.Job) []domain.ProgrammingLanguage {
	stacks := job.StackLanguages()
	if len(stacks) < 2 || isSQLJob(job) {
		return stacks
	}
	return slices.DeleteFunc(stacks, func(s domain.ProgrammingLanguage) bool {
		return s == domain.LanguageSQL
	})
}

func isSQLJob(job domain.Job) bool {
	switch job.Area() {
	case domain.AreaData, domain.AreaAI, domain.AreaDBA:
		return true
	default:
		return domain.IsSQLTitle(job.Title())
	}
}

type MatchedFilter struct {
	Filter NotifyDimension
	Value  string
}

func (f MemberFilter) MatchedFilters(job domain.Job) []MatchedFilter {
	return slices.Concat(
		matchedValues(NotifyStacks, f.Stacks, filterableStacks(job)...),
		matchedValues(NotifyAreas, f.Areas, job.Area()),
		matchedValues(NotifyLevels, f.Levels, job.Level()),
		matchedValues(NotifyWorkModels, f.WorkModels, job.WorkModel()),
		matchedValues(NotifyContractTypes, f.ContractTypes, job.ContractType()),
		matchedValues(NotifyLocations, f.Locations, JobNotifyLocation(job)),
	)
}

func matchedValues[T ~string](filter NotifyDimension, saved []T, jobValues ...T) []MatchedFilter {
	if len(saved) == 0 {
		return nil
	}
	var out []MatchedFilter
	for _, value := range jobValues {
		if slices.Contains(saved, value) {
			out = append(out, MatchedFilter{Filter: filter, Value: string(value)})
		}
	}
	if len(out) == 0 {
		return []MatchedFilter{{Filter: filter}}
	}
	return out
}

func MatchingMembers(job domain.Job, filters []MemberFilter) []MemberFilter {
	var out []MemberFilter
	for _, f := range filters {
		if f.Matches(job) {
			out = append(out, f)
		}
	}
	slices.SortFunc(out, func(a, b MemberFilter) int { return cmp.Compare(a.UserID, b.UserID) })
	return out
}

func ValidateUserID(userID string) error {
	if userID == "" {
		return fmt.Errorf("%w: empty user id", ErrInvalidMemberFilter)
	}
	return nil
}

type MemberFilterStore interface {
	ReadFilter(ctx context.Context, userID string) (MemberFilter, bool, error)
	ListFilters(ctx context.Context) ([]MemberFilter, error)
	SetIncludeNoStack(ctx context.Context, userID string, include bool) error
	SetIncludeMissingData(ctx context.Context, userID string, include bool) error
	ReplaceStacks(ctx context.Context, userID string, stacks []domain.ProgrammingLanguage) error
	ReplaceAreas(ctx context.Context, userID string, areas []domain.Area) error
	ReplaceLevels(ctx context.Context, userID string, levels []domain.Level) error
	ReplaceWorkModels(ctx context.Context, userID string, workModels []domain.WorkModel) error
	ReplaceContractTypes(ctx context.Context, userID string, contractTypes []domain.ContractType) error
	ReplaceLocations(ctx context.Context, userID string, locations []NotifyLocation) error
	ReplaceMutedSources(ctx context.Context, userID string, sourceNames []string) error
	DeleteFilter(ctx context.Context, userID string) error
}

type PendingDM struct {
	UserID        string
	Fingerprint   domain.Fingerprint
	Title         string
	ThreadID      string
	CreatedAt     time.Time
	MissingFields int
	Listed        bool
	SourceName    string
	SourceURL     string
	Matched       []MatchedFilter
}

type PendingDMStore interface {
	PendingDMs(ctx context.Context) ([]PendingDM, error)
	RemovePendingDM(ctx context.Context, userID string, fingerprint domain.Fingerprint) error
	SettlePendingDM(ctx context.Context, userID string, fingerprint domain.Fingerprint, outcome DMOutcome) error
}
