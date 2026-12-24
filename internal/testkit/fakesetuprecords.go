package testkit

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"vacant/internal/app"
)

var _ app.RecordStore = (*FakeSetupRecords)(nil)

type FakeSetupRecords struct {
	setup     app.SetupRecord
	hasSetup  bool
	roles     []app.RoleRecord
	logPosts  map[string]string
	err       error
	recordErr error
}

func NewFakeSetupRecords() *FakeSetupRecords {
	return &FakeSetupRecords{logPosts: map[string]string{}}
}

func (s *FakeSetupRecords) FailWith(err error) { s.err = err }

func (s *FakeSetupRecords) FailRecordLogPostWith(err error) { s.recordErr = err }

func (s *FakeSetupRecords) LogPostThread(_ context.Context, source string) (string, bool, error) {
	if s.err != nil {
		return "", false, s.err
	}
	threadID, found := s.logPosts[source]
	return threadID, found, nil
}

func (s *FakeSetupRecords) RecordLogPostThread(_ context.Context, source, threadID string) error {
	if err := errors.Join(s.err, s.recordErr); err != nil {
		return err
	}
	if source == "" || threadID == "" {
		return errors.New("a log post needs a source and a thread id")
	}
	for other, stored := range s.logPosts {
		if other != source && stored == threadID {
			return fmt.Errorf("thread %s is the log post of %s", threadID, other)
		}
	}
	s.logPosts[source] = threadID
	return nil
}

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
