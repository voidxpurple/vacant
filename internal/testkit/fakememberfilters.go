package testkit

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"

	"vacant/internal/app"
	"vacant/internal/domain"
)

var _ app.MemberFilterStore = (*FakeMemberFilterStore)(nil)

type FakeMemberFilterStore struct {
	mu      sync.Mutex
	filters map[string]app.MemberFilter
	err     error
}

func NewFakeMemberFilterStore() *FakeMemberFilterStore {
	return &FakeMemberFilterStore{filters: map[string]app.MemberFilter{}}
}

func (s *FakeMemberFilterStore) FailWith(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.err = err
}

func (s *FakeMemberFilterStore) ReadFilter(_ context.Context, userID string) (app.MemberFilter, bool, error) {
	if err := app.ValidateUserID(userID); err != nil {
		return app.MemberFilter{}, false, fmt.Errorf("read filter: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return app.MemberFilter{}, false, s.err
	}
	filter, ok := s.filters[userID]
	if !ok {
		return app.MemberFilter{}, false, nil
	}
	return cloneFilter(filter), true, nil
}

func (s *FakeMemberFilterStore) ListFilters(_ context.Context) ([]app.MemberFilter, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return nil, s.err
	}
	out := make([]app.MemberFilter, 0, len(s.filters))
	for _, userID := range slices.Sorted(maps.Keys(s.filters)) {
		out = append(out, cloneFilter(s.filters[userID]))
	}
	return out, nil
}

func (s *FakeMemberFilterStore) SetIncludeNoStack(_ context.Context, userID string, include bool) error {
	if err := app.ValidateUserID(userID); err != nil {
		return fmt.Errorf("set include_no_stack: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return s.err
	}
	filter := s.ensureLocked(userID)
	filter.IncludeNoStack = include
	s.filters[userID] = filter
	return nil
}

func (s *FakeMemberFilterStore) SetIncludeMissingData(_ context.Context, userID string, include bool) error {
	return s.update(userID, func(f *app.MemberFilter) {
		f.IncludeMissingData = include
	})
}

func (s *FakeMemberFilterStore) ReplaceStacks(_ context.Context, userID string, stacks []domain.ProgrammingLanguage) error {
	return s.update(userID, func(f *app.MemberFilter) {
		f.Stacks = domain.OrderLanguages(slices.Clone(stacks))
	})
}

func (s *FakeMemberFilterStore) ReplaceAreas(_ context.Context, userID string, areas []domain.Area) error {
	return s.update(userID, func(f *app.MemberFilter) {
		f.Areas = slices.Clone(areas)
	})
}

func (s *FakeMemberFilterStore) ReplaceLevels(_ context.Context, userID string, levels []domain.Level) error {
	return s.update(userID, func(f *app.MemberFilter) {
		f.Levels = slices.Clone(levels)
	})
}

func (s *FakeMemberFilterStore) ReplaceWorkModels(_ context.Context, userID string, workModels []domain.WorkModel) error {
	return s.update(userID, func(f *app.MemberFilter) {
		f.WorkModels = slices.Clone(workModels)
	})
}

func (s *FakeMemberFilterStore) ReplaceContractTypes(_ context.Context, userID string, contractTypes []domain.ContractType) error {
	return s.update(userID, func(f *app.MemberFilter) {
		f.ContractTypes = slices.Clone(contractTypes)
	})
}

func (s *FakeMemberFilterStore) ReplaceLocations(_ context.Context, userID string, locations []app.NotifyLocation) error {
	return s.update(userID, func(f *app.MemberFilter) {
		f.Locations = slices.Clone(locations)
	})
}

func (s *FakeMemberFilterStore) ReplaceMutedSources(_ context.Context, userID string, sourceNames []string) error {
	return s.update(userID, func(f *app.MemberFilter) {
		f.MutedSources = slices.Clone(sourceNames)
	})
}

func (s *FakeMemberFilterStore) DeleteFilter(_ context.Context, userID string) error {
	if err := app.ValidateUserID(userID); err != nil {
		return fmt.Errorf("delete filter: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return s.err
	}
	delete(s.filters, userID)
	return nil
}

func (s *FakeMemberFilterStore) update(userID string, fn func(*app.MemberFilter)) error {
	if err := app.ValidateUserID(userID); err != nil {
		return fmt.Errorf("update filter: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return s.err
	}
	filter := s.ensureLocked(userID)
	fn(&filter)
	s.filters[userID] = filter
	return nil
}

func (s *FakeMemberFilterStore) ensureLocked(userID string) app.MemberFilter {
	filter, ok := s.filters[userID]
	if !ok {
		return app.NewMemberFilter(userID)
	}
	return filter
}

func cloneFilter(f app.MemberFilter) app.MemberFilter {
	f.Stacks = slices.Clone(f.Stacks)
	f.Areas = slices.Clone(f.Areas)
	f.Levels = slices.Clone(f.Levels)
	f.WorkModels = slices.Clone(f.WorkModels)
	f.ContractTypes = slices.Clone(f.ContractTypes)
	f.Locations = slices.Clone(f.Locations)
	f.MutedSources = slices.Clone(f.MutedSources)
	return f
}
