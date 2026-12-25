package testkit

import (
	"context"
	"errors"
	"time"

	"vacant/internal/app"
)

var _ app.LastRunStore = (*FakeLastRuns)(nil)

type FakeLastRuns struct {
	runs map[string]time.Time
}

func NewFakeLastRuns() *FakeLastRuns {
	return &FakeLastRuns{runs: map[string]time.Time{}}
}

func (f *FakeLastRuns) ReadLastRun(_ context.Context, source string) (time.Time, bool, error) {
	at, found := f.runs[source]
	return at, found, nil
}

func (f *FakeLastRuns) RecordLastRun(_ context.Context, source string, at time.Time) error {
	if source == "" {
		return errors.New("a last run needs a source")
	}
	f.runs[source] = time.Unix(at.Unix(), 0).UTC()
	return nil
}
