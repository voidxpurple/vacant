package main

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"vacant/internal/app"
	"vacant/internal/domain"
)

type goneRepository struct{ noRepository }

func (goneRepository) IsGone(context.Context, domain.Fingerprint) (bool, error) { return false, nil }
func (goneRepository) MarkGone(context.Context, domain.Fingerprint, time.Time) error {
	return nil
}
func (goneRepository) RecordCollection(context.Context, string, []domain.Fingerprint) ([]app.MissedJob, error) {
	return nil, nil
}
func (goneRepository) PendingGoneActions(context.Context, string) ([]app.GoneJob, error) {
	return nil, nil
}
func (goneRepository) RecordGoneAction(context.Context, domain.Fingerprint, app.GoneActionState, int) error {
	return nil
}

type nopPoster struct{}

func (nopPoster) Apply(context.Context, app.GonePost) error { return nil }

func goneDeps(runs int, withPoster bool) collectionDeps {
	deps := collectionDeps{
		Repository:          goneRepository{},
		Clock:               systemClock{},
		Log:                 slog.New(slog.NewTextHandler(io.Discard, nil)),
		GoneAfterMissedRuns: runs,
	}
	if withPoster {
		deps.GonePoster = nopPoster{}
	}
	return deps
}

func TestGoneJobsAreBuiltWithTheConfiguredRuns(t *testing.T) {
	gone, err := newGoneJobs(goneDeps(5, true))

	if err != nil || gone == nil {
		t.Fatalf("newGoneJobs = %v, %v; want a use case", gone, err)
	}
}

func TestGoneJobsStayOffWithoutAPostPort(t *testing.T) {
	gone, err := newGoneJobs(goneDeps(3, false))

	if err != nil || gone != nil {
		t.Fatalf("newGoneJobs = %v, %v; want none and no error", gone, err)
	}
}

func TestGoneJobsStayOffWhenTheRepositoryCannotStoreThem(t *testing.T) {
	deps := goneDeps(3, true)
	deps.Repository = noRepository{}

	gone, err := newGoneJobs(deps)

	if err != nil || gone != nil {
		t.Fatalf("newGoneJobs = %v, %v; want none and no error", gone, err)
	}
}

func TestGoneJobsRejectANonPositiveNumberOfRuns(t *testing.T) {
	gone, err := newGoneJobs(goneDeps(0, true))
	if err == nil || gone != nil {
		t.Fatal("newGoneJobs accepted 0 runs")
	}
}
