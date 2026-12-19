package testkit

import (
	"context"
	"slices"

	"vacant/internal/app"
)

var (
	_ app.SetupStore = (*FakeSetupRecords)(nil)
	_ app.RoleStore  = (*FakeSetupRecords)(nil)
)

type FakeSetupRecords struct {
	setup    app.SetupRecord
	hasSetup bool
	roles    []app.RoleRecord
	err      error
}

func NewFakeSetupRecords() *FakeSetupRecords { return &FakeSetupRecords{} }

func (s *FakeSetupRecords) FailWith(err error) { s.err = err }

func (s *FakeSetupRecords) ReadSetup(_ context.Context) (app.SetupRecord, bool, error) {
	if s.err != nil {
		return app.SetupRecord{}, false, s.err
	}
	return s.setup, s.hasSetup, nil
}

func (s *FakeSetupRecords) WriteSetup(_ context.Context, record app.SetupRecord) error {
	if s.err != nil {
		return s.err
	}
	s.setup = record
	s.hasSetup = true
	return nil
}

func (s *FakeSetupRecords) ListRoles(_ context.Context) ([]app.RoleRecord, error) {
	if s.err != nil {
		return nil, s.err
	}
	return slices.Clone(s.roles), nil
}

func (s *FakeSetupRecords) AddRole(_ context.Context, record app.RoleRecord) error {
	if s.err != nil {
		return s.err
	}
	for _, stored := range s.roles {
		if stored.ID == record.ID || (stored.Kind == record.Kind && stored.Value == record.Value) {
			return app.ErrRoleRecordExists
		}
	}
	s.roles = append(s.roles, record)
	return nil
}

func (s *FakeSetupRecords) DeleteRole(_ context.Context, kind app.RoleKind, value string) error {
	if s.err != nil {
		return s.err
	}
	s.roles = slices.DeleteFunc(s.roles, func(stored app.RoleRecord) bool {
		return stored.Kind == kind && stored.Value == value
	})
	return nil
}

func (s *FakeSetupRecords) DropMissingRoles(_ context.Context, existingIDs []string) error {
	if s.err != nil {
		return s.err
	}
	s.roles = slices.DeleteFunc(s.roles, func(stored app.RoleRecord) bool {
		return !slices.Contains(existingIDs, stored.ID)
	})
	return nil
}
