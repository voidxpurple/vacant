package app_test

import (
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

const (
	urlBackend  = "https://jobs.example/backend"
	urlDevops   = "https://jobs.example/devops"
	urlBanned   = "https://jobs.example/php"
	goldenFirst = "e2e_backend_senior"
	goldenOther = "e2e_devops_mid"
)

type endToEnd struct {
	source     *testkit.FakeSource
	repository *testkit.FakeRepository
	publisher  *testkit.FakePublisher
	useCase    *app.CollectJobs
}

func newEndToEnd(t *testing.T, raws []app.RawJob, candidates map[string]app.Candidate) endToEnd {
	t.Helper()
	source := testkit.NewFakeSource("fake", raws, nil)
	repository := testkit.NewFakeRepository()
	publisher := testkit.NewFakePublisher()
	return endToEnd{
		source:     source,
		repository: repository,
		publisher:  publisher,
		useCase: app.NewCollectJobs(
			[]app.JobSource{source}, extractorFrom(candidates), newPolicy(t), repository,
			publishJobFor(t, repository, publisher), nil,
			testkit.NewFakeClock(time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)),
			slog.New(slog.NewTextHandler(io.Discard, nil)),
		),
	}
}

func (e endToEnd) run(t *testing.T) app.SourceReport {
	t.Helper()
	report, err := e.useCase.Run(t.Context())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(report.Sources) != 1 {
		t.Fatalf("report has %d sources, want 1", len(report.Sources))
	}
	return report.Sources[0]
}

func mixedJobs(t *testing.T) ([]app.RawJob, map[string]app.Candidate) {
	t.Helper()
	backend := candidateFor(t, urlBackend, domain.LanguageJava)
	backend.Company, backend.Area, backend.Level = "Acme", domain.AreaBackend, domain.LevelSenior
	backend.Summary = "Build and run the payments API."
	devops := candidateFor(t, urlDevops, domain.LanguageGo)
	devops.Company, devops.Area, devops.Level = "Beta", domain.AreaDevops, domain.LevelMid
	devops.Summary = "Keep the delivery pipeline healthy."
	devops.WorkModel, devops.ContractType = domain.WorkModelHybrid, domain.ContractContractor
	devops.Location = countryLocation(t, "BR")
	banned := candidateFor(t, urlBanned, domain.LanguagePHP)
	raws := []app.RawJob{rawAt(urlBackend), rawAt(urlDevops), rawAt(urlBanned)}
	return raws, map[string]app.Candidate{urlBackend: backend, urlDevops: devops, urlBanned: banned}
}

func TestEndToEndPublishesOnlyTheAcceptedJobsAsTheGoldenPosts(t *testing.T) {
	raws, candidates := mixedJobs(t)
	e := newEndToEnd(t, raws, candidates)

	report := e.run(t)

	if report.Fetched != 3 || report.Published != 2 || report.Rejected != 1 {
		t.Fatalf("report = %+v, want 3 fetched, 2 published, 1 rejected", report)
	}
	published := e.publisher.Published()
	if len(published) != 2 {
		t.Fatalf("published %d posts, want 2", len(published))
	}
	testkit.AssertGolden(t, goldenFirst, snapshot(published[0].Post))
	testkit.AssertGolden(t, goldenOther, snapshot(published[1].Post))
	rejections := e.repository.Rejections()
	if len(rejections) != 1 || rejections[0].Raw.SourceURL != urlBanned {
		t.Fatalf("rejections = %v, want only %s", rejections, urlBanned)
	}
	if rejections[0].Reason != domain.ReasonLanguageBanned {
		t.Fatalf("rejection reason = %v, want %v", rejections[0].Reason, domain.ReasonLanguageBanned)
	}
}

func TestEndToEndSecondRunPublishesNothingAgain(t *testing.T) {
	raws, candidates := mixedJobs(t)
	e := newEndToEnd(t, raws, candidates)
	e.run(t)

	second := e.run(t)

	if second.Published != 0 || second.Duplicates != 2 {
		t.Fatalf("second run = %+v, want nothing published and 2 duplicates", second)
	}
	if got := len(e.publisher.Published()); got != 2 {
		t.Fatalf("publisher holds %d posts after two runs, want 2", got)
	}
	if got := len(e.repository.Threads()); got != 2 {
		t.Fatalf("repository holds %d threads after two runs, want 2", got)
	}
}

func TestEndToEndAPublisherThatFailsOnceDelaysThePostWithoutRepeatingIt(t *testing.T) {
	boom := errors.New("discord is down")
	raws := []app.RawJob{rawAt(urlBackend)}
	e := newEndToEnd(t, raws, map[string]app.Candidate{
		urlBackend: candidateFor(t, urlBackend, domain.LanguageJava),
	})
	e.publisher.FailWith(boom)

	first := e.run(t)

	if first.Published != 0 || first.PublishFailed != 1 || !errors.Is(first.PublishErr, boom) {
		t.Fatalf("first run = %+v, want one publish failure wrapping the cause", first)
	}
	if got := len(e.publisher.Published()); got != 0 {
		t.Fatalf("first run published %d posts, want 0", got)
	}

	e.publisher.FailWith(nil)
	second := e.run(t)

	if second.Published != 1 || second.PublishFailed != 0 {
		t.Fatalf("second run = %+v, want the job published once", second)
	}
	if got := len(e.publisher.Published()); got != 1 {
		t.Fatalf("second run left %d posts, want 1", got)
	}

	third := e.run(t)

	if third.Published != 0 || third.Duplicates != 1 {
		t.Fatalf("third run = %+v, want nothing published and 1 duplicate", third)
	}
	if got := len(e.publisher.Published()); got != 1 {
		t.Fatalf("third run left %d posts, want 1", got)
	}
}
