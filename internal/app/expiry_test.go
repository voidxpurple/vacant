package app_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

type linkSource struct {
	goneSource
	keeps bool
}

func (s linkSource) KeepsApplyLink() bool { return s.keeps }

type expiryHarness struct {
	harness
	source *testkit.FakeSource
	poster *testkit.FakeGonePoster
	gone   *app.GoneJobs
}

var byStatusDelete = app.GoneDeclaration{Mode: app.GoneByStatus, Action: app.GoneActionDelete}

func newExpiryHarness(
	t *testing.T, declaration app.GoneDeclaration, keepsLink bool, candidates map[string]app.Candidate,
) expiryHarness {
	t.Helper()
	fake := testkit.NewFakeSource(goneSourceName, nil, nil)
	clock := testkit.NewFakeClock(time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC))
	repository := testkit.NewFakeRepositoryWithClock(clock)
	publisher := testkit.NewFakePublisher()
	poster := testkit.NewFakeGonePoster()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	gone, err := app.NewGoneJobs(repository, poster, clock, 3, logger)
	if err != nil {
		t.Fatalf("NewGoneJobs: %v", err)
	}
	source := linkSource{goneSource: goneSource{FakeSource: fake, declaration: declaration}, keeps: keepsLink}
	useCase := app.NewCollectJobs(
		[]app.JobSource{source}, extractorFrom(candidates), newPolicy(t), repository,
		publishJobFor(t, repository, publisher), gone, clock, logger,
	)
	return expiryHarness{
		harness: harness{repository: repository, publisher: publisher, clock: clock, useCase: useCase},
		source:  fake, poster: poster, gone: gone,
	}
}

func (h expiryHarness) list(expiresAt time.Time, urls ...string) {
	raws := make([]app.RawJob, len(urls))
	for i, url := range urls {
		raws[i] = rawAt(url)
		raws[i].ExpiresAt = expiresAt
	}
	h.source.SetJobs(raws)
}

func fingerprintOf(t *testing.T, candidate app.Candidate) domain.Fingerprint {
	t.Helper()
	job, err := domain.NewJob(candidate.JobCandidate)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	return job.Fingerprint()
}

const trackedLink = "https://jobs.example/apply/1?utm_source=api"

func linkedCandidate(t *testing.T, url, link string) app.Candidate {
	t.Helper()
	candidate := candidateFor(t, url, domain.LanguageJava)
	candidate.ApplyLink = link
	return candidate
}

func TestASourceThatKeepsItsApplyLinkStoresAndPostsItUnchanged(t *testing.T) {
	candidate := linkedCandidate(t, jobURL, trackedLink)
	h := newExpiryHarness(t, byStatusDelete, true, map[string]app.Candidate{jobURL: candidate})
	h.publisher.FailWith(errBoom)
	h.list(time.Time{}, jobURL)

	run(t, h.harness)

	pending, err := h.repository.PendingJobs(t.Context(), goneSourceName)
	if err != nil || len(pending) != 1 || pending[0].Job.ApplyLink() != trackedLink {
		t.Fatalf("stored = %+v, %v; want the link %s", pending, err, trackedLink)
	}
	h.publisher.FailWith(nil)
	run(t, h.harness)
	published := h.publisher.Published()
	if len(published) != 1 || !strings.Contains(published[0].Post.Body, trackedLink) {
		t.Fatalf("published = %+v, want a post with %s", published, trackedLink)
	}
}

func TestASourceThatDoesNotAskLosesTheTrackingParameters(t *testing.T) {
	candidate := linkedCandidate(t, jobURL, trackedLink)
	h := newExpiryHarness(t, byStatusDelete, false, map[string]app.Candidate{jobURL: candidate})
	h.list(time.Time{}, jobURL)

	run(t, h.harness)

	published := h.publisher.Published()
	if len(published) != 1 || strings.Contains(published[0].Post.Body, "utm_source") ||
		!strings.Contains(published[0].Post.Body, "https://jobs.example/apply/1") {
		t.Fatalf("published = %+v, want a post without tracking parameters", published)
	}
}

func TestTwoKeptLinksThatDifferInTrackingAreOneJob(t *testing.T) {
	first := linkedCandidate(t, jobURL+"?utm_source=a", trackedLink)
	second := linkedCandidate(t, jobURL+"?utm_source=b", "https://jobs.example/apply/1?utm_source=other")
	if fingerprintOf(t, first) != fingerprintOf(t, second) {
		t.Fatal("tracking parameters changed the fingerprint")
	}
	h := newExpiryHarness(t, byStatusDelete, true, map[string]app.Candidate{
		first.SourceURL: first, second.SourceURL: second,
	})
	h.list(time.Time{}, first.SourceURL, second.SourceURL)

	run(t, h.harness)

	if got := len(h.publisher.Published()); got != 1 {
		t.Fatalf("posts = %d, want 1", got)
	}
}

func expiringHarness(t *testing.T, declaration app.GoneDeclaration) (expiryHarness, domain.Fingerprint, time.Time) {
	t.Helper()
	candidate := candidateFor(t, jobURL, domain.LanguageJava)
	h := newExpiryHarness(t, declaration, false, map[string]app.Candidate{jobURL: candidate})
	return h, fingerprintOf(t, candidate), h.clock.Now().Add(48 * time.Hour)
}

func TestAPublishedJobNoLongerListedBecomesGoneWhenItsExpiryPasses(t *testing.T) {
	h, fingerprint, expiry := expiringHarness(t, byStatusDelete)
	h.list(expiry, jobURL)
	run(t, h.harness)
	h.list(time.Time{})

	h.clock.Advance(47 * time.Hour)
	run(t, h.harness)
	if h.repository.Gone(fingerprint) {
		t.Fatal("gone before the expiry date")
	}

	h.clock.Advance(time.Hour)
	run(t, h.harness)

	if !h.repository.Gone(fingerprint) {
		t.Fatal("not gone at the expiry date")
	}
	if calls := h.poster.Calls(); len(calls) != 1 || calls[0].Action != app.GoneActionDelete {
		t.Fatalf("poster calls = %+v, want one delete", calls)
	}
}

func TestAJobStillListedBecomesGoneWhenItsStoredExpiryPasses(t *testing.T) {
	h, fingerprint, expiry := expiringHarness(t, byStatusDelete)
	h.list(expiry, jobURL)
	run(t, h.harness)

	h.clock.Advance(72 * time.Hour)
	run(t, h.harness)

	if !h.repository.Gone(fingerprint) {
		t.Fatal("not gone after the expiry date")
	}
}

func TestALaterExpiryDateOfAPublishedJobReplacesTheStoredOne(t *testing.T) {
	h, fingerprint, expiry := expiringHarness(t, byStatusDelete)
	h.list(expiry, jobURL)
	run(t, h.harness)
	h.list(expiry.Add(30*24*time.Hour), jobURL)
	run(t, h.harness)
	h.list(time.Time{})

	h.clock.Advance(72 * time.Hour)
	run(t, h.harness)

	if h.repository.Gone(fingerprint) {
		t.Fatal("gone by a date that the source replaced")
	}
}

func TestAJobWithoutAnExpiryDateStaysOpen(t *testing.T) {
	h, fingerprint, expiry := expiringHarness(t, byStatusDelete)
	h.list(time.Time{}, jobURL)
	run(t, h.harness)
	h.list(time.Time{})

	h.clock.Advance(expiry.Sub(h.clock.Now()) + 365*24*time.Hour)
	run(t, h.harness)

	if h.repository.Gone(fingerprint) || len(h.poster.Calls()) != 0 {
		t.Fatal("a job without an expiry date became gone")
	}
}

func TestAFailedFetchDoesNotExpireAJob(t *testing.T) {
	h, fingerprint, expiry := expiringHarness(t, byStatusDelete)
	h.list(expiry, jobURL)
	run(t, h.harness)
	h.source.FailWith(errBoom)

	h.clock.Advance(72 * time.Hour)
	run(t, h.harness)

	if h.repository.Gone(fingerprint) {
		t.Fatal("gone after a failed collection")
	}
}

func TestASourceThatDeclaresNothingDoesNotExpireAJob(t *testing.T) {
	h, fingerprint, expiry := expiringHarness(t, app.GoneDeclaration{})
	h.list(expiry, jobURL)
	run(t, h.harness)

	h.clock.Advance(72 * time.Hour)
	run(t, h.harness)

	if h.repository.Gone(fingerprint) {
		t.Fatal("a source that declares nothing made a job gone")
	}
}

func TestAnExpiredPendingJobIsGoneAndNeverPosted(t *testing.T) {
	h, fingerprint, expiry := expiringHarness(t, byStatusDelete)
	h.publisher.FailWith(errBoom)
	h.list(expiry, jobURL)
	run(t, h.harness)
	h.publisher.FailWith(nil)
	h.list(time.Time{})

	h.clock.Advance(48 * time.Hour)
	run(t, h.harness)

	if !h.repository.Gone(fingerprint) || len(h.publisher.Published()) != 0 || len(h.poster.Calls()) != 0 {
		t.Fatalf("gone = %v, posts = %d, actions = %d; want gone with no post and no action",
			h.repository.Gone(fingerprint), len(h.publisher.Published()), len(h.poster.Calls()))
	}
}

func TestAnExpiredPendingJobListedWithoutADateIsNeverPosted(t *testing.T) {
	h, fingerprint, expiry := expiringHarness(t, byStatusDelete)
	h.publisher.FailWith(errBoom)
	h.list(expiry, jobURL)
	run(t, h.harness)
	h.publisher.FailWith(nil)
	h.list(time.Time{}, jobURL)

	h.clock.Advance(48 * time.Hour)
	run(t, h.harness)

	if !h.repository.Gone(fingerprint) || len(h.publisher.Published()) != 0 {
		t.Fatalf("gone = %v, posts = %d; want gone with no post",
			h.repository.Gone(fingerprint), len(h.publisher.Published()))
	}
}

type expiryFailingRepository struct {
	*testkit.FakeRepository
	record, list error
}

func (r expiryFailingRepository) RecordExpiry(ctx context.Context, job domain.Job) error {
	if r.record != nil {
		return r.record
	}
	if err := r.FakeRepository.RecordExpiry(ctx, job); err != nil {
		return fmt.Errorf("record expiry: %w", err)
	}
	return nil
}

func (r expiryFailingRepository) ExpiredJobs(
	ctx context.Context, source string, now time.Time,
) ([]domain.Fingerprint, error) {
	if r.list != nil {
		return nil, r.list
	}
	expired, err := r.FakeRepository.ExpiredJobs(ctx, source, now)
	if err != nil {
		return nil, fmt.Errorf("expired jobs: %w", err)
	}
	return expired, nil
}

func TestExpiryRepositoryFailuresAreReported(t *testing.T) {
	for name, failing := range map[string]expiryFailingRepository{
		"record": {record: errBoom},
		"list":   {list: errBoom},
	} {
		failing.FakeRepository = testkit.NewFakeRepository()
		candidate := candidateFor(t, jobURL, domain.LanguageJava)
		raw := rawAt(jobURL)
		raw.ExpiresAt = time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
		source := goneSource{
			FakeSource:  testkit.NewFakeSource(goneSourceName, []app.RawJob{raw}, nil),
			declaration: byStatusDelete,
		}
		clock := testkit.NewFakeClock(time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC))
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		gone, err := app.NewGoneJobs(failing, testkit.NewFakeGonePoster(), clock, 3, logger)
		if err != nil {
			t.Fatalf("NewGoneJobs: %v", err)
		}
		useCase := app.NewCollectJobs(
			[]app.JobSource{source}, extractorFrom(map[string]app.Candidate{jobURL: candidate}), newPolicy(t),
			failing, publishJobFor(t, failing, testkit.NewFakePublisher()), gone, clock, logger,
		)

		report, err := useCase.Run(t.Context())
		if err != nil {
			t.Fatalf("%s: Run: %v", name, err)
		}

		got := report.Sources[0]
		if name == "record" && (got.Failed != 1 || got.Err == nil) {
			t.Errorf("%s: report = %+v, want one failed job", name, got)
		}
		if name == "list" && got.GoneErr == nil {
			t.Errorf("%s: report = %+v, want a gone error", name, got)
		}
	}
}
