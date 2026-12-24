package app_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

type goneSource struct {
	*testkit.FakeSource
	declaration app.GoneDeclaration
}

func (s goneSource) Gone() app.GoneDeclaration { return s.declaration }

type goneHarness struct {
	harness
	source  *testkit.FakeSource
	poster  *testkit.FakeGonePoster
	clock   *testkit.FakeClock
	urls    []string
	tracked map[string]app.Candidate
	logs    *bytes.Buffer
}

const goneSourceName = "fake"

func newGoneHarness(t *testing.T, declaration app.GoneDeclaration, missedRuns int, urls ...string) goneHarness {
	t.Helper()
	asIs := func(source goneSource) app.JobSource { return source }
	return newGoneHarnessWith(t, asIs, declaration, missedRuns, urls...)
}

func newGoneHarnessWith(
	t *testing.T, wrap func(goneSource) app.JobSource, declaration app.GoneDeclaration, missedRuns int, urls ...string,
) goneHarness {
	t.Helper()
	candidates := map[string]app.Candidate{}
	raws := make([]app.RawJob, len(urls))
	for i, url := range urls {
		candidates[url] = candidateFor(t, url, domain.LanguageJava)
		raws[i] = rawAt(url)
	}
	fake := testkit.NewFakeSource(goneSourceName, raws, nil)
	clock := testkit.NewFakeClock(time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC))
	repository := testkit.NewFakeRepositoryWithClock(clock)
	publisher := testkit.NewFakePublisher()
	poster := testkit.NewFakeGonePoster()
	logs := &bytes.Buffer{}
	gone, err := app.NewGoneJobs(repository, poster, clock, missedRuns, slog.New(slog.NewTextHandler(logs, nil)))
	if err != nil {
		t.Fatalf("NewGoneJobs: %v", err)
	}
	useCase := app.NewCollectJobs(
		[]app.JobSource{wrap(goneSource{FakeSource: fake, declaration: declaration})},
		extractorFrom(candidates), newPolicy(t), repository, publishJobFor(t, repository, publisher), gone,
		clock, slog.New(slog.NewTextHandler(io.Discard, nil)),
	)
	return goneHarness{
		harness: harness{repository: repository, publisher: publisher, useCase: useCase},
		source:  fake, poster: poster, clock: clock, urls: urls, tracked: candidates, logs: logs,
	}
}

func (g goneHarness) fingerprint(t *testing.T, url string) domain.Fingerprint {
	t.Helper()
	job, err := domain.NewJob(g.tracked[url].JobCandidate)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	return job.Fingerprint()
}

func (g goneHarness) list(urls ...string) {
	raws := make([]app.RawJob, len(urls))
	for i, url := range urls {
		raws[i] = rawAt(url)
	}
	g.source.SetJobs(raws)
}

func (g goneHarness) listClosed(url string) {
	raw := rawAt(url)
	raw.Closed = true
	g.source.SetJobs([]app.RawJob{raw})
}

var (
	byStatusClose  = app.GoneDeclaration{Mode: app.GoneByStatus, Action: app.GoneActionClose}
	byAbsenceClose = app.GoneDeclaration{Mode: app.GoneByAbsence, Action: app.GoneActionClose}
)

const jobURL = "https://jobs.example/1"

func TestGoneByStatusMarksTheJobAndActsOnItsPost(t *testing.T) {
	g := newGoneHarness(t, byStatusClose, 3, jobURL)
	run(t, g.harness)
	g.listClosed(jobURL)

	run(t, g.harness)

	if !g.repository.Gone(g.fingerprint(t, jobURL)) {
		t.Fatal("job is not gone after the source reported it closed")
	}
	calls := g.poster.Calls()
	if len(calls) != 1 || calls[0].Action != app.GoneActionClose || calls[0].ThreadID != "thread-1" {
		t.Fatalf("poster calls = %+v, want one close of thread-1", calls)
	}
	if state, attempts := g.repository.GoneAction(g.fingerprint(t, jobURL)); state != app.GoneActionDone || attempts != 1 {
		t.Fatalf("action = %s after %d attempts, want done after 1", state, attempts)
	}
}

func TestGoneJobTellsThePosterWhetherItsPostIsClassic(t *testing.T) {
	for name, classic := range map[string]bool{"Components V2": false, "classic": true} {
		t.Run(name, func(t *testing.T) {
			g := newGoneHarness(t, byStatusClose, 3, jobURL)
			run(t, g.harness)
			g.repository.SetClassicPost(g.fingerprint(t, jobURL), classic)
			g.listClosed(jobURL)

			run(t, g.harness)

			if calls := g.poster.Calls(); len(calls) != 1 || calls[0].ClassicPost != classic {
				t.Fatalf("poster calls = %+v, want one with ClassicPost %v", calls, classic)
			}
		})
	}
}

func TestGoneByStatusUsesTheDeleteActionOfTheSource(t *testing.T) {
	g := newGoneHarness(t, app.GoneDeclaration{Mode: app.GoneByStatus, Action: app.GoneActionDelete}, 3, jobURL)
	run(t, g.harness)
	g.listClosed(jobURL)

	run(t, g.harness)

	if calls := g.poster.Calls(); len(calls) != 1 || calls[0].Action != app.GoneActionDelete {
		t.Fatalf("poster calls = %+v, want one delete", calls)
	}
}

func TestGoneByStatusIgnoresAJobThatIsOnlyMissing(t *testing.T) {
	g := newGoneHarness(t, byStatusClose, 1, jobURL)
	run(t, g.harness)
	g.list()

	for range 5 {
		run(t, g.harness)
	}

	if g.repository.Gone(g.fingerprint(t, jobURL)) || len(g.poster.Calls()) != 0 {
		t.Fatal("a job that left the window of the source became gone")
	}
}

func TestAClosedJobIsNotPublished(t *testing.T) {
	g := newGoneHarness(t, byStatusClose, 3, jobURL)
	g.listClosed(jobURL)

	run(t, g.harness)

	if len(g.publisher.Published()) != 0 {
		t.Fatal("a closed job was published")
	}
}

func TestAJobWithoutAPostBecomesGoneWithNoAction(t *testing.T) {
	g := newGoneHarness(t, byStatusClose, 3, jobURL)
	mustSave(t, g, jobURL)
	g.listClosed(jobURL)

	run(t, g.harness)

	if !g.repository.Gone(g.fingerprint(t, jobURL)) || len(g.poster.Calls()) != 0 {
		t.Fatalf("gone = %v, calls = %v; want gone with no call",
			g.repository.Gone(g.fingerprint(t, jobURL)), g.poster.Calls())
	}
}

func mustSave(t *testing.T, g goneHarness, url string) {
	t.Helper()
	job, err := domain.NewJob(g.tracked[url].JobCandidate)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	if err := g.repository.SaveJob(t.Context(), job); err != nil {
		t.Fatalf("SaveJob: %v", err)
	}
}

func TestGoneByAbsenceNeedsNMissesInARow(t *testing.T) {
	g := newGoneHarness(t, byAbsenceClose, 3, jobURL)
	run(t, g.harness)
	g.list()

	run(t, g.harness)
	run(t, g.harness)
	if g.repository.Gone(g.fingerprint(t, jobURL)) {
		t.Fatal("job is gone after N-1 misses")
	}
	run(t, g.harness)

	if !g.repository.Gone(g.fingerprint(t, jobURL)) {
		t.Fatal("job is not gone after N misses")
	}
	if len(g.poster.Calls()) != 1 {
		t.Fatalf("poster calls = %d, want 1", len(g.poster.Calls()))
	}
}

func TestAFailedCollectionChangesNothing(t *testing.T) {
	g := newGoneHarness(t, byAbsenceClose, 3, jobURL)
	run(t, g.harness)
	g.list()
	run(t, g.harness)
	run(t, g.harness)

	g.source.FailWith(errBoom)
	run(t, g.harness)
	if g.repository.Gone(g.fingerprint(t, jobURL)) || g.repository.Misses(g.fingerprint(t, jobURL)) != 2 {
		t.Fatalf("a failed collection counted: misses = %d", g.repository.Misses(g.fingerprint(t, jobURL)))
	}

	g.source.FailWith(nil)
	run(t, g.harness)
	if !g.repository.Gone(g.fingerprint(t, jobURL)) {
		t.Fatal("job is not gone after the third successful miss")
	}
}

func TestASeenJobResetsItsMisses(t *testing.T) {
	g := newGoneHarness(t, byAbsenceClose, 3, jobURL)
	run(t, g.harness)
	g.list()
	run(t, g.harness)
	run(t, g.harness)
	g.list(jobURL)
	run(t, g.harness)
	if misses := g.repository.Misses(g.fingerprint(t, jobURL)); misses != 0 {
		t.Fatalf("misses after being seen = %d, want 0", misses)
	}

	g.list()
	run(t, g.harness)
	run(t, g.harness)

	if g.repository.Gone(g.fingerprint(t, jobURL)) {
		t.Fatal("job is gone after two misses that follow a reset")
	}
}

func TestASourceThatDeclaresNothingNeverMakesAJobGone(t *testing.T) {
	g := newGoneHarness(t, app.GoneDeclaration{}, 1, jobURL)
	run(t, g.harness)
	g.list()

	for range 10 {
		run(t, g.harness)
	}

	if g.repository.Gone(g.fingerprint(t, jobURL)) || len(g.poster.Calls()) != 0 {
		t.Fatal("a source that declares nothing made a job gone")
	}
}

func TestAGoneJobIsNotPublishedAgain(t *testing.T) {
	g := newGoneHarness(t, byStatusClose, 3, jobURL)
	mustSave(t, g, jobURL)
	g.listClosed(jobURL)
	run(t, g.harness)

	g.list(jobURL)
	run(t, g.harness)

	if len(g.publisher.Published()) != 0 || len(g.repository.Threads()) != 0 {
		t.Fatal("a gone job was published again")
	}
}

func TestAFailedActionStaysPendingAndIsTriedAgainUpToFiveTimes(t *testing.T) {
	g := newGoneHarness(t, byStatusClose, 3, jobURL)
	run(t, g.harness)
	g.listClosed(jobURL)
	g.poster.FailWith(errBoom)
	fingerprint := g.fingerprint(t, jobURL)

	report := run(t, g.harness)
	if report.Sources[0].GoneFailed != 1 || report.Sources[0].GoneErr == nil {
		t.Fatalf("report = %+v, want one gone failure", report.Sources[0])
	}
	if state, attempts := g.repository.GoneAction(fingerprint); state != app.GoneActionPending || attempts != 1 {
		t.Fatalf("action = %s after %d, want pending after 1", state, attempts)
	}
	for range 4 {
		run(t, g.harness)
	}
	if state, attempts := g.repository.GoneAction(fingerprint); state != app.GoneActionGivenUp || attempts != 5 {
		t.Fatalf("action = %s after %d, want given-up after 5", state, attempts)
	}

	g.poster.FailWith(nil)
	run(t, g.harness)
	if calls := len(g.poster.Calls()); calls != 5 {
		t.Fatalf("poster calls = %d, want 5 and none after giving up", calls)
	}
	if !g.repository.Gone(fingerprint) {
		t.Fatal("the job is not gone after giving up")
	}
}

func TestAFailedActionSucceedsInALaterRun(t *testing.T) {
	g := newGoneHarness(t, byStatusClose, 3, jobURL)
	run(t, g.harness)
	g.listClosed(jobURL)
	g.poster.FailWith(errBoom)
	run(t, g.harness)

	g.poster.FailWith(nil)
	run(t, g.harness)

	if state, attempts := g.repository.GoneAction(g.fingerprint(t, jobURL)); state != app.GoneActionDone || attempts != 2 {
		t.Fatalf("action = %s after %d, want done after 2", state, attempts)
	}
}

func TestAFailedActionDoesNotStopOtherJobs(t *testing.T) {
	first, second := "https://jobs.example/1", "https://jobs.example/2"
	g := newGoneHarness(t, byAbsenceClose, 1, first, second)
	run(t, g.harness)
	g.list()
	g.poster.FailOnce(errBoom)

	run(t, g.harness)

	if len(g.poster.Calls()) != 2 {
		t.Fatalf("poster calls = %d, want both jobs tried", len(g.poster.Calls()))
	}
	if !g.repository.Gone(g.fingerprint(t, first)) || !g.repository.Gone(g.fingerprint(t, second)) {
		t.Fatal("a failed action stopped a job from being gone")
	}
}

func TestOnlyTheClosedJobBecomesGone(t *testing.T) {
	open, closed := "https://jobs.example/1", "https://jobs.example/2"
	g := newGoneHarness(t, byStatusClose, 3, open, closed)
	run(t, g.harness)
	g.listClosed(closed)

	run(t, g.harness)

	if g.repository.Gone(g.fingerprint(t, open)) || !g.repository.Gone(g.fingerprint(t, closed)) {
		t.Fatal("the closed job is not the only one gone")
	}
}

func TestACollectionWithoutGoneJobsUseCaseStillWorks(t *testing.T) {
	url := "https://jobs.example/1"
	source := testkit.NewFakeSource("a", []app.RawJob{rawAt(url)}, nil)
	h := newHarness(t, map[string]app.Candidate{url: candidateFor(t, url, domain.LanguageJava)}, source)

	report := run(t, h)

	if report.Sources[0].Published != 1 {
		t.Fatalf("report = %+v, want one published", report.Sources[0])
	}
}

func TestGoneJobsNeedAPositiveNumberOfRuns(t *testing.T) {
	for _, runs := range []int{0, -1} {
		t.Run(fmt.Sprint(runs), func(t *testing.T) {
			gone, err := app.NewGoneJobs(testkit.NewFakeRepository(), testkit.NewFakeGonePoster(),
				testkit.NewFakeClock(time.Time{}), runs, slog.New(slog.NewTextHandler(io.Discard, nil)))
			if err == nil || gone != nil {
				t.Fatal("NewGoneJobs accepted a non-positive number of runs")
			}
		})
	}
}

type fakeCompanySource struct {
	name        string
	declaration app.GoneDeclaration
	batches     []app.CompanyCollection
}

func (s *fakeCompanySource) Name() string { return s.name }

func (s *fakeCompanySource) Gone() app.GoneDeclaration { return s.declaration }

func (s *fakeCompanySource) Fetch(context.Context) ([]app.RawJob, error) { return nil, nil }

func (s *fakeCompanySource) FetchCompanies(context.Context) ([]app.CompanyCollection, error) {
	return s.batches, nil
}

func companyCandidate(t *testing.T, company, url string) app.Candidate {
	t.Helper()
	c := candidateFor(t, url, domain.LanguageJava)
	c.Company = company
	c.SourceName = "lever"
	return c
}

func TestCompanySourceTracksGoneByAbsencePerCompanyWithoutTouchingFailedOr304Companies(t *testing.T) {
	urlA := "https://jobs.example/a/1"
	urlB := "https://jobs.example/b/1"
	urlC := "https://jobs.example/c/1"
	candidates := map[string]app.Candidate{
		urlA: companyCandidate(t, "Alpha", urlA),
		urlB: companyCandidate(t, "Beta", urlB),
		urlC: companyCandidate(t, "Gamma", urlC),
	}
	rawOf := func(company, url string) app.RawJob {
		return app.RawJob{SourceName: "lever", Company: company, SourceURL: url, Title: "Backend Developer"}
	}
	source := &fakeCompanySource{
		name:        "lever",
		declaration: byAbsenceClose,
		batches: []app.CompanyCollection{
			{Company: "Alpha", Jobs: []app.RawJob{rawOf("Alpha", urlA)}, Complete: true},
			{Company: "Beta", Jobs: []app.RawJob{rawOf("Beta", urlB)}, Complete: true},
			{Company: "Gamma", Jobs: []app.RawJob{rawOf("Gamma", urlC)}, Complete: true},
		},
	}
	clock := testkit.NewFakeClock(time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC))
	repository := testkit.NewFakeRepositoryWithClock(clock)
	publisher := testkit.NewFakePublisher()
	poster := testkit.NewFakeGonePoster()
	gone, err := app.NewGoneJobs(repository, poster, clock, 1, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("NewGoneJobs: %v", err)
	}
	useCase := app.NewCollectJobs(
		[]app.JobSource{source}, extractorFrom(candidates), newPolicy(t),
		repository, publishJobFor(t, repository, publisher), gone,
		clock, slog.New(slog.NewTextHandler(io.Discard, nil)),
	)

	initialReport, err := useCase.Run(t.Context())
	if err != nil || initialReport.Sources[0].Published != 3 {
		t.Fatalf("initial Run = %+v, %v; want 3 published", initialReport, err)
	}

	source.batches = []app.CompanyCollection{
		{Company: "Alpha", Jobs: nil, Complete: true},
		{Company: "Beta", Jobs: nil, Complete: false, Err: errBoom},
		{Company: "Gamma", Jobs: nil, Complete: false, Err: nil},
	}

	report, err := useCase.Run(t.Context())
	if err != nil {
		t.Fatalf("second Run: %v", err)
	}
	if report.Sources[0].Err == nil {
		t.Fatal("expected Beta error in SourceReport.Err")
	}
	fp := func(url string) domain.Fingerprint {
		job, err := domain.NewJob(candidates[url].JobCandidate)
		if err != nil {
			t.Fatalf("NewJob: %v", err)
		}
		return job.Fingerprint()
	}
	if !repository.Gone(fp(urlA)) {
		t.Fatal("Alpha job should be gone after complete empty collection")
	}
	if repository.Gone(fp(urlB)) {
		t.Fatal("Beta job should not be gone after failed collection")
	}
	if repository.Gone(fp(urlC)) {
		t.Fatal("Gamma job should not be gone after 304 collection")
	}
}
