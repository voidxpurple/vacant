package app_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

var errBoom = errors.New("boom")

func newPolicy(t *testing.T) domain.LanguagePolicy {
	t.Helper()
	policy, err := domain.NewLanguagePolicy(
		[]domain.ProgrammingLanguage{domain.LanguagePHP, domain.LanguageRuby},
		[]domain.LanguageRule{{
			Languages: []domain.ProgrammingLanguage{domain.LanguagePython},
			BannedIn:  []domain.Area{domain.AreaBackend},
		}},
	)
	if err != nil {
		t.Fatalf("NewLanguagePolicy: %v", err)
	}
	return policy
}

func candidateFor(t *testing.T, url string, languages ...domain.ProgrammingLanguage) app.Candidate {
	t.Helper()
	brl, err := domain.NewCurrency("BRL")
	if err != nil {
		t.Fatalf("NewCurrency: %v", err)
	}
	amount, err := domain.NewMoney(900000, brl)
	if err != nil {
		t.Fatalf("NewMoney: %v", err)
	}
	salary, err := domain.NewFixedSalary(amount, domain.PeriodMonth)
	if err != nil {
		t.Fatalf("NewFixedSalary: %v", err)
	}
	country, err := domain.NewCountry("BR")
	if err != nil {
		t.Fatalf("NewCountry: %v", err)
	}
	scope, err := domain.CountriesScope(country)
	if err != nil {
		t.Fatalf("CountriesScope: %v", err)
	}
	language, err := domain.NewContentLanguage("pt-BR")
	if err != nil {
		t.Fatalf("NewContentLanguage: %v", err)
	}
	return app.Candidate{JobCandidate: domain.JobCandidate{
		Title:          "Backend Developer",
		Company:        "Acme",
		SourceName:     "fake",
		SourceURL:      url,
		ContractType:   domain.ContractEmployee,
		WorkModel:      domain.WorkModelRemote,
		Area:           domain.AreaBackend,
		Level:          domain.LevelSenior,
		Salary:         salary,
		Location:       domain.RemoteLocation(scope),
		Language:       language,
		StackLanguages: languages,
		PublishedAt:    time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC),
	}}
}

func rawAt(url string) app.RawJob {
	return app.RawJob{SourceName: "fake", SourceURL: url, Title: "Backend Developer", Company: "Acme"}
}

func extractorFrom(candidates map[string]app.Candidate) app.Extractor {
	return func(raw app.RawJob) (app.Candidate, error) {
		candidate, found := candidates[raw.SourceURL]
		if !found {
			return app.Candidate{}, fmt.Errorf("no candidate for %s: %w", raw.SourceURL, errBoom)
		}
		return candidate, nil
	}
}

type harness struct {
	repository *testkit.FakeRepository
	publisher  *testkit.FakePublisher
	useCase    *app.CollectJobs
}

func newHarness(t *testing.T, candidates map[string]app.Candidate, sources ...app.JobSource) harness {
	t.Helper()
	repository := testkit.NewFakeRepository()
	publisher := testkit.NewFakePublisher()
	return harness{
		repository: repository,
		publisher:  publisher,
		useCase: app.NewCollectJobs(
			sources, extractorFrom(candidates), newPolicy(t), repository, publishJobFor(t, repository, publisher), nil,
		),
	}
}

func publishJobFor(t *testing.T, repository app.JobRepository, publisher app.Publisher) *app.PublishJob {
	t.Helper()
	return app.NewPublishJob(
		rendererFor(t, englishMessages()), testkit.NewFakeSetupRecords(), repository, publisher,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)
}

func run(t *testing.T, h harness) app.CollectReport {
	t.Helper()
	report, err := h.useCase.Run(t.Context())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return report
}

func TestCollectJobsPublishesAnAcceptedJob(t *testing.T) {
	url := "https://jobs.example/1"
	source := testkit.NewFakeSource("a", []app.RawJob{rawAt(url)}, nil)
	h := newHarness(t, map[string]app.Candidate{url: candidateFor(t, url, domain.LanguageJava)}, source)

	report := run(t, h)

	published := h.publisher.Published()
	if len(published) != 1 {
		t.Fatalf("published = %d, want 1", len(published))
	}
	if len(h.repository.Threads()) != 1 {
		t.Fatalf("recorded threads = %v, want 1", h.repository.Threads())
	}
	for _, thread := range h.repository.Threads() {
		if thread != published[0].ThreadID {
			t.Fatalf("recorded thread = %q, want %q", thread, published[0].ThreadID)
		}
	}
	if h.repository.JobCount() != 1 {
		t.Fatalf("stored jobs = %d, want 1", h.repository.JobCount())
	}
	want := app.SourceReport{Source: "a", Fetched: 1, Published: 1}
	if len(report.Sources) != 1 || report.Sources[0] != want {
		t.Fatalf("report = %+v, want %+v", report.Sources, want)
	}
}

func withSalary(candidate app.Candidate, salary domain.Salary) app.Candidate {
	candidate.Salary = salary
	return candidate
}

func publishedOrder(h harness, urls ...string) []string {
	var order []string
	for _, published := range h.publisher.Published() {
		for _, url := range urls {
			if strings.Contains(published.Post.Body, url) {
				order = append(order, url)
			}
		}
	}
	return order
}

func TestCollectJobsPublishesByKindOfSalaryAndKeepsTheOrderInsideAKind(t *testing.T) {
	fixed := candidateFor(t, "unused", domain.LanguageGo).Salary
	usd, err := domain.NewCurrency("USD")
	if err != nil {
		t.Fatalf("NewCurrency: %v", err)
	}
	low, err := domain.NewMoney(1000, usd)
	if err != nil {
		t.Fatalf("NewMoney: %v", err)
	}
	high, err := domain.NewMoney(2000, usd)
	if err != nil {
		t.Fatalf("NewMoney: %v", err)
	}
	ranged, err := domain.NewSalary(low, high, domain.PeriodMonth)
	if err != nil {
		t.Fatalf("NewSalary: %v", err)
	}
	none := domain.Salary{}
	jobs := []struct {
		url    string
		salary domain.Salary
	}{
		{"https://jobs.example/none", none},
		{"https://jobs.example/range-1", ranged},
		{"https://jobs.example/fixed-1", fixed},
		{"https://jobs.example/fixed-2", fixed},
		{"https://jobs.example/range-2", ranged},
	}
	candidates := map[string]app.Candidate{}
	var raws []app.RawJob
	var urls []string
	for _, job := range jobs {
		candidates[job.url] = withSalary(candidateFor(t, job.url, domain.LanguageGo), job.salary)
		raws = append(raws, rawAt(job.url))
		urls = append(urls, job.url)
	}
	h := newHarness(t, candidates, testkit.NewFakeSource("a", raws, nil))

	report := run(t, h)

	want := []string{
		"https://jobs.example/fixed-1", "https://jobs.example/fixed-2",
		"https://jobs.example/range-1", "https://jobs.example/range-2",
		"https://jobs.example/none",
	}
	if got := publishedOrder(h, urls...); !slices.Equal(got, want) {
		t.Fatalf("published order = %v, want %v", got, want)
	}
	if report.Sources[0].Published != 5 {
		t.Fatalf("report = %+v, want 5 published", report.Sources[0])
	}
}

func TestCollectJobsOrdersTheJobsOfSeveralSourcesTogether(t *testing.T) {
	first, second := "https://jobs.example/none", "https://jobs.example/fixed"
	candidates := map[string]app.Candidate{
		first:  withSalary(candidateFor(t, first, domain.LanguageGo), domain.Salary{}),
		second: candidateFor(t, second, domain.LanguageGo),
	}
	h := newHarness(t, candidates,
		testkit.NewFakeSource("a", []app.RawJob{rawAt(first)}, nil),
		testkit.NewFakeSource("b", []app.RawJob{rawAt(second)}, nil),
	)

	report := run(t, h)

	if got := publishedOrder(h, first, second); !slices.Equal(got, []string{second, first}) {
		t.Fatalf("published order = %v, want the fixed salary first", got)
	}
	if report.Sources[0].Published != 1 || report.Sources[1].Published != 1 {
		t.Fatalf("report = %+v, want one published per source", report.Sources)
	}
}

func TestCollectJobsKeepsGoingWhenOneSourceFails(t *testing.T) {
	urlA, urlC := "https://jobs.example/a", "https://jobs.example/c"
	sources := []app.JobSource{
		testkit.NewFakeSource("a", []app.RawJob{rawAt(urlA)}, nil),
		testkit.NewFakeSource("b", nil, errBoom),
		testkit.NewFakeSource("c", []app.RawJob{rawAt(urlC)}, nil),
	}
	candidates := map[string]app.Candidate{
		urlA: candidateFor(t, urlA, domain.LanguageGo),
		urlC: candidateFor(t, urlC, domain.LanguageGo),
	}
	h := newHarness(t, candidates, sources...)

	report := run(t, h)

	if got := len(h.publisher.Published()); got != 2 {
		t.Fatalf("published = %d, want 2", got)
	}
	if len(report.Sources) != 3 {
		t.Fatalf("report has %d sources, want 3", len(report.Sources))
	}
	failing := report.Sources[1]
	if failing.Source != "b" || !errors.Is(failing.Err, errBoom) {
		t.Fatalf("failing source report = %+v", failing)
	}
	if report.Sources[0].Err != nil || report.Sources[2].Err != nil {
		t.Fatalf("healthy sources reported errors: %+v", report.Sources)
	}
	if report.Sources[0].Published != 1 || report.Sources[2].Published != 1 {
		t.Fatalf("healthy sources did not publish: %+v", report.Sources)
	}
}

func TestCollectJobsPublishesTheSameJobOnce(t *testing.T) {
	url := "https://jobs.example/1"
	candidates := map[string]app.Candidate{url: candidateFor(t, url, domain.LanguageGo)}
	t.Run("twice in one source", func(t *testing.T) {
		source := testkit.NewFakeSource("a", []app.RawJob{rawAt(url), rawAt(url)}, nil)
		h := newHarness(t, candidates, source)
		report := run(t, h)
		if got := len(h.publisher.Published()); got != 1 {
			t.Fatalf("published = %d, want 1", got)
		}
		if report.Sources[0].Duplicates != 1 {
			t.Fatalf("duplicates = %d, want 1", report.Sources[0].Duplicates)
		}
	})
	t.Run("in two sources", func(t *testing.T) {
		first := testkit.NewFakeSource("a", []app.RawJob{rawAt(url)}, nil)
		second := testkit.NewFakeSource("b", []app.RawJob{rawAt(url)}, nil)
		h := newHarness(t, candidates, first, second)
		report := run(t, h)
		if got := len(h.publisher.Published()); got != 1 {
			t.Fatalf("published = %d, want 1", got)
		}
		if report.Sources[0].Published != 1 || report.Sources[1].Duplicates != 1 {
			t.Fatalf("report = %+v", report.Sources)
		}
	})
	t.Run("in two runs", func(t *testing.T) {
		source := testkit.NewFakeSource("a", []app.RawJob{rawAt(url)}, nil)
		h := newHarness(t, candidates, source)
		run(t, h)
		report := run(t, h)
		if got := len(h.publisher.Published()); got != 1 {
			t.Fatalf("published = %d, want 1", got)
		}
		if report.Sources[0].Duplicates != 1 {
			t.Fatalf("duplicates = %d, want 1", report.Sources[0].Duplicates)
		}
	})
}

func TestCollectJobsRecordsTheReasonOfARejectedCandidate(t *testing.T) {
	missing := "https://jobs.example/missing-country"
	banned := "https://jobs.example/banned"
	missingCountry := candidateFor(t, missing, domain.LanguageGo)
	missingCountry.Location = domain.Location{}
	candidates := map[string]app.Candidate{
		missing: missingCountry,
		banned:  candidateFor(t, banned, domain.LanguagePython),
	}
	source := testkit.NewFakeSource("a", []app.RawJob{rawAt(missing), rawAt(banned)}, nil)
	h := newHarness(t, candidates, source)

	report := run(t, h)

	rejections := h.repository.Rejections()
	if len(rejections) != 2 {
		t.Fatalf("rejections = %+v, want 2", rejections)
	}
	if rejections[0].Raw.SourceURL != missing || rejections[0].Reason != domain.ReasonCountryMissing {
		t.Fatalf("first rejection = %+v", rejections[0])
	}
	if rejections[1].Raw.SourceURL != banned || rejections[1].Reason != domain.ReasonLanguageBanned {
		t.Fatalf("second rejection = %+v", rejections[1])
	}
	if len(h.publisher.Published()) != 0 || h.repository.JobCount() != 0 {
		t.Fatal("a rejected candidate was stored or published")
	}
	if report.Sources[0].Rejected != 2 {
		t.Fatalf("rejected = %d, want 2", report.Sources[0].Rejected)
	}
}

func TestCollectJobsPassesTheLanguageWarningToThePublisher(t *testing.T) {
	url := "https://jobs.example/1"
	candidates := map[string]app.Candidate{
		url: candidateFor(t, url, domain.LanguageJava, domain.LanguagePHP),
	}
	h := newHarness(t, candidates, testkit.NewFakeSource("a", []app.RawJob{rawAt(url)}, nil))

	run(t, h)

	published := h.publisher.Published()
	if len(published) != 1 {
		t.Fatalf("published = %d, want 1", len(published))
	}
	body := published[0].Post.Body
	if !strings.Contains(body, strings.TrimSuffix(englishMessages()[app.MessageLanguageWarning], "{languages}")) ||
		!strings.Contains(body, string(domain.LanguagePHP)) {
		t.Fatalf("body = %q, want a warning naming PHP", body)
	}
}

func TestCollectJobsUsesTheFrameworksOfTheCandidate(t *testing.T) {
	policy, err := domain.NewLanguagePolicy(nil, []domain.LanguageRule{{
		Languages: []domain.ProgrammingLanguage{domain.LanguageTypeScript},
		AllowedIn: []domain.Area{domain.AreaFrontend},
		Exceptions: []domain.FrameworkException{{
			Framework: domain.FrameworkNestJS,
			Areas:     []domain.Area{domain.AreaBackend},
		}},
	}})
	if err != nil {
		t.Fatalf("NewLanguagePolicy: %v", err)
	}
	url := "https://jobs.example/nest"
	withNest := candidateFor(t, url, domain.LanguageTypeScript)
	withNest.Frameworks = []domain.Framework{domain.FrameworkNestJS}
	repository := testkit.NewFakeRepository()
	publisher := testkit.NewFakePublisher()
	source := testkit.NewFakeSource("a", []app.RawJob{rawAt(url)}, nil)
	useCase := app.NewCollectJobs(
		[]app.JobSource{source},
		extractorFrom(map[string]app.Candidate{url: withNest}),
		policy, repository, publishJobFor(t, repository, publisher), nil,
	)

	report, err := useCase.Run(t.Context())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if report.Sources[0].Published != 1 || len(publisher.Published()) != 1 {
		t.Fatalf("published = %d, want 1 (Nest.js lifts the ban)", len(publisher.Published()))
	}
}

func TestCollectJobsCountsAnItemThatFailsAndGoesOn(t *testing.T) {
	good, unknown := "https://jobs.example/good", "https://jobs.example/unknown"
	candidates := map[string]app.Candidate{good: candidateFor(t, good, domain.LanguageGo)}
	source := testkit.NewFakeSource("a", []app.RawJob{rawAt(unknown), rawAt(good)}, nil)
	h := newHarness(t, candidates, source)

	report := run(t, h)

	if got := len(h.publisher.Published()); got != 1 {
		t.Fatalf("published = %d, want 1", got)
	}
	if report.Sources[0].Failed != 1 || !errors.Is(report.Sources[0].Err, errBoom) {
		t.Fatalf("report = %+v, want one failed item wrapping errBoom", report.Sources[0])
	}
}

func TestCollectJobsCountsAnItemThatCannotBeBuilt(t *testing.T) {
	url := "https://jobs.example/bad-area"
	bad := candidateFor(t, url, domain.LanguageGo)
	bad.Area = "cooking"
	h := newHarness(t, map[string]app.Candidate{url: bad}, testkit.NewFakeSource("a", []app.RawJob{rawAt(url)}, nil))

	report := run(t, h)

	if report.Sources[0].Failed != 1 || !errors.Is(report.Sources[0].Err, domain.ErrUnknownCatalogValue) {
		t.Fatalf("report = %+v", report.Sources[0])
	}
	if len(h.repository.Rejections()) != 0 {
		t.Fatal("a value outside the catalog has no reason code and is not a rejection")
	}
}

func TestCollectJobsReportsAFailingRepository(t *testing.T) {
	url := "https://jobs.example/1"
	candidates := map[string]app.Candidate{url: candidateFor(t, url, domain.LanguageGo)}
	h := newHarness(t, candidates, testkit.NewFakeSource("a", []app.RawJob{rawAt(url)}, nil))
	h.repository.FailWith(errBoom)

	report := run(t, h)

	if len(h.publisher.Published()) != 0 {
		t.Fatal("a job was published although the repository failed")
	}
	if report.Sources[0].Failed != 1 || !errors.Is(report.Sources[0].Err, errBoom) {
		t.Fatalf("report = %+v", report.Sources[0])
	}
}

func TestCollectJobsReportsAFailingPublisher(t *testing.T) {
	url := "https://jobs.example/1"
	candidates := map[string]app.Candidate{url: candidateFor(t, url, domain.LanguageGo)}
	h := newHarness(t, candidates, testkit.NewFakeSource("a", []app.RawJob{rawAt(url)}, nil))
	h.publisher.FailWith(errBoom)

	report := run(t, h)

	got := report.Sources[0]
	if got.PublishFailed != 1 || got.Published != 0 || got.Failed != 0 ||
		got.Err != nil || !errors.Is(got.PublishErr, errBoom) {
		t.Fatalf("report = %+v, want one publish failure and no source failure", got)
	}
	if len(h.repository.Threads()) != 0 {
		t.Fatal("a thread was recorded for a job that was not published")
	}
}

func TestCollectJobsPublishesAJobThatFailedBeforeAndThenCallsItADuplicate(t *testing.T) {
	url := "https://jobs.example/1"
	candidates := map[string]app.Candidate{url: candidateFor(t, url, domain.LanguageGo)}
	h := newHarness(t, candidates, testkit.NewFakeSource("a", []app.RawJob{rawAt(url)}, nil))
	h.publisher.FailWith(errBoom)

	first := run(t, h).Sources[0]
	if first.PublishFailed != 1 || h.repository.JobCount() != 1 || len(h.repository.Threads()) != 0 {
		t.Fatalf("first run = %+v, jobs = %d, want a failure and one pending job", first, h.repository.JobCount())
	}
	h.publisher.FailWith(nil)

	second := run(t, h).Sources[0]
	if second.Published != 1 || second.Duplicates != 0 || second.PublishFailed != 0 {
		t.Fatalf("second run = %+v, want published and not a duplicate", second)
	}
	third := run(t, h).Sources[0]
	if third.Duplicates != 1 || third.Published != 0 {
		t.Fatalf("third run = %+v, want a duplicate", third)
	}
	if got := len(h.publisher.Published()); got != 1 {
		t.Fatalf("published = %d, want 1", got)
	}
}

func TestCollectJobsCountsAFailedThreadRecordAsAPublishFailure(t *testing.T) {
	url := "https://jobs.example/1"
	candidates := map[string]app.Candidate{url: candidateFor(t, url, domain.LanguageGo)}
	h := newHarness(t, candidates, testkit.NewFakeSource("a", []app.RawJob{rawAt(url)}, nil))
	h.repository.FailRecordThreadWith(errBoom)

	got := run(t, h).Sources[0]

	if got.PublishFailed != 1 || got.Published != 0 || got.Err != nil || !errors.Is(got.PublishErr, errBoom) {
		t.Fatalf("report = %+v", got)
	}
}

func TestCollectJobsStopsWhenTheContextIsDone(t *testing.T) {
	url := "https://jobs.example/1"
	source := testkit.NewFakeSource("a", []app.RawJob{rawAt(url)}, nil)
	h := newHarness(t, map[string]app.Candidate{url: candidateFor(t, url, domain.LanguageGo)}, source)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	report, err := h.useCase.Run(ctx)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Run error = %v, want context.Canceled", err)
	}
	if source.Fetches() != 0 || len(report.Sources) != 0 {
		t.Fatalf("a cancelled run fetched: %d fetches, report %+v", source.Fetches(), report.Sources)
	}
}

func TestCollectJobsWithNoSourceDoesNothing(t *testing.T) {
	h := newHarness(t, nil)
	report := run(t, h)
	if len(report.Sources) != 0 {
		t.Fatalf("report = %+v, want none", report.Sources)
	}
}
