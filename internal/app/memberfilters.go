package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"vacant/internal/domain"
)

const PendingDMRetention = 24 * time.Hour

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
	IncludeNoStack bool
}

func (f MemberFilter) IsEmpty() bool {
	return len(f.Stacks) == 0 &&
		len(f.Areas) == 0 &&
		len(f.Levels) == 0 &&
		len(f.WorkModels) == 0 &&
		len(f.ContractTypes) == 0
}

func (f MemberFilter) Matches(job domain.Job) bool {
	if f.IsEmpty() {
		return false
	}
	if !matchesStacks(f.Stacks, f.IncludeNoStack, job.StackLanguages()) {
		return false
	}
	if len(f.Areas) > 0 && !slices.Contains(f.Areas, job.Area()) {
		return false
	}
	if len(f.Levels) > 0 && !slices.Contains(f.Levels, job.Level()) {
		return false
	}
	if len(f.WorkModels) > 0 && !slices.Contains(f.WorkModels, job.WorkModel()) {
		return false
	}
	if len(f.ContractTypes) > 0 && !slices.Contains(f.ContractTypes, job.ContractType()) {
		return false
	}
	return true
}

func matchesStacks(
	allowed []domain.ProgrammingLanguage,
	includeNoStack bool,
	jobStacks []domain.ProgrammingLanguage,
) bool {
	if len(allowed) == 0 {
		return true
	}
	if len(jobStacks) == 0 {
		return includeNoStack
	}
	for _, s := range jobStacks {
		if slices.Contains(allowed, s) {
			return true
		}
	}
	return false
}

func MatchingMembers(job domain.Job, filters []MemberFilter) []string {
	var out []string
	for _, f := range filters {
		if f.Matches(job) {
			out = append(out, f.UserID)
		}
	}
	slices.Sort(out)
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
	ReplaceStacks(ctx context.Context, userID string, stacks []domain.ProgrammingLanguage) error
	ReplaceAreas(ctx context.Context, userID string, areas []domain.Area) error
	ReplaceLevels(ctx context.Context, userID string, levels []domain.Level) error
	ReplaceWorkModels(ctx context.Context, userID string, workModels []domain.WorkModel) error
	ReplaceContractTypes(ctx context.Context, userID string, contractTypes []domain.ContractType) error
	DeleteFilter(ctx context.Context, userID string) error
}

type PendingDM struct {
	UserID      string
	Fingerprint domain.Fingerprint
	Title       string
	ThreadID    string
	CreatedAt   time.Time
}

type PendingDMStore interface {
	PendingDMs(ctx context.Context) ([]PendingDM, error)
	RemovePendingDM(ctx context.Context, userID string, fingerprint domain.Fingerprint) error
}
