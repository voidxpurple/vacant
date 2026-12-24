package app_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"vacant/internal/app"
)

type checkingSource struct {
	goneSource
	closed []string
	asked  [][]string
	err    error
}

func (s *checkingSource) ClosedURLs(_ context.Context, sourceURLs []string) ([]string, error) {
	s.asked = append(s.asked, slices.Clone(sourceURLs))
	if s.err != nil {
		return nil, s.err
	}
	return s.closed, nil
}

func newCheckingHarness(t *testing.T, urls ...string) (goneHarness, *checkingSource) {
	t.Helper()
	checking := &checkingSource{}
	wrap := func(source goneSource) app.JobSource {
		checking.goneSource = source
		return checking
	}
	return newGoneHarnessWith(t, wrap, byStatusClose, 3, urls...), checking
}

const otherURL = "https://jobs.example/2"

func TestAStoredJobThatLeftTheFeedAndIsClosedAtTheSourceHasItsPostClosed(t *testing.T) {
	g, source := newCheckingHarness(t, jobURL, otherURL)
	run(t, g.harness)
	g.list()
	source.closed = []string{jobURL}

	report := run(t, g.harness)

	if !g.repository.Gone(g.fingerprint(t, jobURL)) || g.repository.Gone(g.fingerprint(t, otherURL)) {
		t.Fatal("want only the job closed at the source to be gone")
	}
	calls := g.poster.Calls()
	if len(calls) != 1 || calls[0].Action != app.GoneActionClose || calls[0].Job.SourceURL() != jobURL {
		t.Fatalf("poster calls = %+v, want one close of the closed job", calls)
	}
	if report.Sources[0].Err != nil {
		t.Fatalf("source error = %v, want none", report.Sources[0].Err)
	}
}

func TestOnlyTheStoredOpenJobsThatTheSourceDidNotListAreChecked(t *testing.T) {
	g, source := newCheckingHarness(t, jobURL, otherURL)
	run(t, g.harness)
	if len(source.asked) != 0 {
		t.Fatalf("asked = %v, want no check of jobs the source just listed", source.asked)
	}

	g.list(otherURL)
	source.closed = []string{jobURL}
	run(t, g.harness)
	run(t, g.harness)

	if len(source.asked) != 1 || !slices.Equal(source.asked[0], []string{jobURL}) {
		t.Fatalf("asked = %v, want one check of %s and none after it is gone", source.asked, jobURL)
	}
}

func TestAStoredPendingJobClosedAtTheSourceIsNotPublished(t *testing.T) {
	g, source := newCheckingHarness(t, jobURL)
	mustSave(t, g, jobURL)
	g.list()
	source.closed = []string{jobURL}

	run(t, g.harness)

	if !g.repository.Gone(g.fingerprint(t, jobURL)) || len(g.publisher.Published()) != 0 {
		t.Fatalf("gone = %v, published = %d; want gone and no post",
			g.repository.Gone(g.fingerprint(t, jobURL)), len(g.publisher.Published()))
	}
}

func TestAFailedCheckOfTheStoredJobsIsAFailureOfTheSourceThatStillPublishes(t *testing.T) {
	g, source := newCheckingHarness(t, jobURL, otherURL)
	g.list(jobURL)
	run(t, g.harness)
	g.list(otherURL)
	source.err = errBoom

	report := run(t, g.harness).Sources[0]

	if !errors.Is(report.Err, errBoom) || report.Published != 1 {
		t.Fatalf("report = %+v, want the check error and one published job", report)
	}
	if g.repository.Gone(g.fingerprint(t, jobURL)) {
		t.Fatal("a failed check made a job gone")
	}
}

func TestAFailedFetchChecksNoStoredJob(t *testing.T) {
	g, source := newCheckingHarness(t, jobURL)
	run(t, g.harness)
	g.source.FailWith(errBoom)
	source.closed = []string{jobURL}

	run(t, g.harness)

	if len(source.asked) != 0 || g.repository.Gone(g.fingerprint(t, jobURL)) {
		t.Fatalf("asked = %v, want no check after a failed fetch", source.asked)
	}
}

func TestStoredJobsThatCannotBeListedAreAFailureOfTheSource(t *testing.T) {
	g, source := newCheckingHarness(t, jobURL)
	run(t, g.harness)
	g.list()
	g.repository.FailGoneWith(errBoom)

	report := run(t, g.harness).Sources[0]

	if !errors.Is(report.Err, errBoom) || !strings.Contains(report.Err.Error(), "open jobs") || len(source.asked) != 0 {
		t.Fatalf("err = %v, asked = %v; want the storage error and no check", report.Err, source.asked)
	}
}
