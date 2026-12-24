package testkit_test

import (
	"errors"
	"testing"
	"time"

	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

func TestFakeRepositoryMarksOnlyStoredJobsGoneOnce(t *testing.T) {
	ctx := t.Context()
	repository := testkit.NewFakeRepository()
	job := newJob(t)
	first := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)

	if err := repository.MarkGone(ctx, job.Fingerprint(), first); err != nil || repository.Gone(job.Fingerprint()) {
		t.Fatalf("MarkGone of an unknown job: %v, gone = %v; want a no-op", err, repository.Gone(job.Fingerprint()))
	}
	if err := repository.SaveJob(ctx, job); err != nil {
		t.Fatalf("SaveJob: %v", err)
	}
	if err := repository.MarkGone(ctx, job.Fingerprint(), first); err != nil {
		t.Fatalf("MarkGone: %v", err)
	}
	if err := repository.MarkGone(ctx, job.Fingerprint(), first.Add(time.Hour)); err != nil {
		t.Fatalf("second MarkGone: %v", err)
	}

	gone, err := repository.IsGone(ctx, job.Fingerprint())
	if err != nil || !gone || !repository.GoneAt(job.Fingerprint()).Equal(first) {
		t.Fatalf("IsGone = %v, %v at %v; want gone at the first time", gone, err, repository.GoneAt(job.Fingerprint()))
	}
}

func TestFakeRepositoryListsOnlyPostedPendingGoneActions(t *testing.T) {
	ctx := t.Context()
	repository := testkit.NewFakeRepository()
	job := newJob(t)
	if err := repository.SaveJob(ctx, job); err != nil {
		t.Fatalf("SaveJob: %v", err)
	}
	if err := repository.MarkGone(ctx, job.Fingerprint(), time.Time{}); err != nil {
		t.Fatalf("MarkGone: %v", err)
	}
	if pending, err := repository.PendingGoneActions(ctx, job.SourceName()); err != nil || len(pending) != 0 {
		t.Fatalf("pending without a post = %v, %v; want none", pending, err)
	}
	testkit.MustRecordThread(t, repository, job.Fingerprint(), "thread-9")

	pending, err := repository.PendingGoneActions(ctx, job.SourceName())
	if err != nil || len(pending) != 1 || pending[0].ThreadID != "thread-9" {
		t.Fatalf("pending = %+v, %v; want the posted job", pending, err)
	}
	other, err := repository.PendingGoneActions(ctx, "other")
	if err != nil || len(other) != 0 {
		t.Fatalf("pending of another source = %v, %v; want none", other, err)
	}
	if err := repository.RecordGoneAction(ctx, job.Fingerprint(), app.GoneActionDone, 1); err != nil {
		t.Fatalf("RecordGoneAction: %v", err)
	}
	pending, err = repository.PendingGoneActions(ctx, job.SourceName())
	if err != nil || len(pending) != 0 {
		t.Fatalf("pending after done = %v, %v; want none", pending, err)
	}
	if state, attempts := repository.GoneAction(job.Fingerprint()); state != app.GoneActionDone || attempts != 1 {
		t.Fatalf("action = %s after %d, want done after 1", state, attempts)
	}
}

func TestFakeRepositoryRecordsRecordGoneActionOfAnUnknownJobAsANoOp(t *testing.T) {
	repository := testkit.NewFakeRepository()

	err := repository.RecordGoneAction(t.Context(), newJob(t).Fingerprint(), app.GoneActionDone, 1)

	if err != nil {
		t.Fatalf("RecordGoneAction: %v", err)
	}
}

func TestFakeRepositoryCountsMissesPerSourceAndSkipsGoneJobs(t *testing.T) {
	ctx := t.Context()
	repository := testkit.NewFakeRepository()
	job := newJob(t)
	if err := repository.SaveJob(ctx, job); err != nil {
		t.Fatalf("SaveJob: %v", err)
	}

	missed, err := repository.RecordCollection(ctx, "other", nil)
	if err != nil || len(missed) != 0 {
		t.Fatalf("collection of another source = %v, %v; want none", missed, err)
	}
	missed, err = repository.RecordCollection(ctx, job.SourceName(), nil)
	if err != nil || len(missed) != 1 || missed[0].Misses != 1 {
		t.Fatalf("collection = %v, %v; want one miss", missed, err)
	}
	missed, err = repository.RecordCollection(ctx, job.SourceName(), []domain.Fingerprint{job.Fingerprint()})
	if err != nil || len(missed) != 0 || repository.Misses(job.Fingerprint()) != 0 {
		t.Fatalf("after a sighting: %v, %v, misses = %d; want none", missed, err, repository.Misses(job.Fingerprint()))
	}
	if err := repository.MarkGone(ctx, job.Fingerprint(), time.Time{}); err != nil {
		t.Fatalf("MarkGone: %v", err)
	}
	missed, err = repository.RecordCollection(ctx, job.SourceName(), nil)
	if err != nil || len(missed) != 0 {
		t.Fatalf("a gone job counted a miss: %v, %v", missed, err)
	}
}

func TestFakeRepositoryFailsEveryGoneOperationWithItsError(t *testing.T) {
	ctx := t.Context()
	repository := testkit.NewFakeRepository()
	repository.FailGoneWith(errBoom)
	fingerprint := newJob(t).Fingerprint()

	gone, isGone := repository.IsGone(ctx, fingerprint)
	missed, record := repository.RecordCollection(ctx, "x", nil)
	pending, list := repository.PendingGoneActions(ctx, "x")
	open, listOpen := repository.OpenJobs(ctx, "x")
	errs := []error{
		isGone, record, list, listOpen,
		repository.MarkGone(ctx, fingerprint, time.Time{}),
		repository.RecordGoneAction(ctx, fingerprint, app.GoneActionDone, 1),
	}

	for i, err := range errs {
		if !errors.Is(err, errBoom) {
			t.Fatalf("operation %d error = %v, want boom", i, err)
		}
	}
	if gone || len(missed) != 0 || len(pending) != 0 || len(open) != 0 {
		t.Fatalf("a failed operation returned data: %v, %v, %v, %v", gone, missed, pending, open)
	}
}

func TestFakeGonePosterRecordsCallsAndFailsOnDemand(t *testing.T) {
	poster := testkit.NewFakeGonePoster()
	post := app.GonePost{Job: newJob(t), ThreadID: "t", Action: app.GoneActionClose}
	poster.FailOnce(errBoom)

	first := poster.Apply(t.Context(), post)
	second := poster.Apply(t.Context(), post)
	poster.FailWith(errBoom)
	third := poster.Apply(t.Context(), post)

	if !errors.Is(first, errBoom) || second != nil || !errors.Is(third, errBoom) || len(poster.Calls()) != 3 {
		t.Fatalf("errors = %v, %v, %v with %d calls", first, second, third, len(poster.Calls()))
	}
}

func TestFakeSourceCanChangeItsJobsAndFailures(t *testing.T) {
	source := testkit.NewFakeSource("s", nil, nil)
	source.SetJobs([]app.RawJob{{SourceURL: "u"}})
	if jobs, err := source.Fetch(t.Context()); err != nil || len(jobs) != 1 {
		t.Fatalf("Fetch = %v, %v; want one job", jobs, err)
	}

	source.FailWith(errBoom)

	jobs, err := source.Fetch(t.Context())
	if !errors.Is(err, errBoom) || len(jobs) != 0 {
		t.Fatalf("Fetch = %v, %v; want no jobs and boom", jobs, err)
	}
}
