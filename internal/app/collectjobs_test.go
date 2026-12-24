package app_test

import (
	"bytes"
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
	clock      *testkit.FakeClock
	logs       *bytes.Buffer
	useCase    *app.CollectJobs
}

func newHarness(t *testing.T, candidates map[string]app.Candidate, sources ...app.JobSource) harness {
	t.Helper()
	clock := testkit.NewFakeClock(time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC))
	repository := testkit.NewFakeRepositoryWithClock(clock)
	publisher := testkit.NewFakePublisher()
	logs := &bytes.Buffer{}
	return harness{
		repository: repository,
		publisher:  publisher,
		clock:      clock,
		logs:       logs,
		useCase: app.NewCollectJobs(
			sources, extractorFrom(candidates), newPolicy(t), repository,
			publishJobFor(t, repository, publisher), nil, clock,
			slog.New(slog.NewTextHandler(logs, nil)),
		),
	}
}

func publishJobFor(t *testing.T, repository app.JobRepository, publisher app.Publisher) *app.PublishJob {
	t.Helper()
	return app.NewPublishJob(
		testkit.FixedRenderer(rendererFor(t, englishMessages())), repository, publisher,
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

func TestCollectJobsPublishesByMissingFieldsCountThenSalaryKind(t *testing.T) {
	fixed := candidateFor(t, "unused", domain.LanguageGo).Salary
	none := domain.Salary{}

	fixedTwoMissing := candidateFor(t, "https://jobs.example/fixed-2-missing", domain.LanguageGo)
	fixedTwoMissing.Salary = fixed
	fixedTwoMissing.Level = ""
	fixedTwoMissing.ContractType = ""

	fixedOneMissing := candidateFor(t, "https://jobs.example/fixed-1-missing", domain.LanguageGo)
	fixedOneMissing.Salary = fixed
	fixedOneMissing.Level = ""

	noneZeroOtherMissing := candidateFor(t, "https://jobs.example/none-1-missing", domain.LanguageGo)
	noneZeroOtherMissing.Salary = none

	complete := candidateFor(t, "https://jobs.example/complete", domain.LanguageGo)
	complete.Salary = fixed

	allFourMissing := candidateFor(t, "https://jobs.example/five-missing", domain.LanguageGo)
	allFourMissing.Salary = none
	allFourMissing.Level = ""
	allFourMissing.ContractType = ""
	allFourMissing.WorkModel = ""
	allFourMissing.Location = domain.Location{}

	candidates := map[string]app.Candidate{
		fixedTwoMissing.SourceURL:      fixedTwoMissing,
		noneZeroOtherMissing.SourceURL: noneZeroOtherMissing,
		fixedOneMissing.SourceURL:      fixedOneMissing,
		allFourMissing.SourceURL:       allFourMissing,
		complete.SourceURL:             complete,
	}
	raws := []app.RawJob{
		rawAt(allFourMissing.SourceURL),
		rawAt(fixedTwoMissing.SourceURL),
		rawAt(noneZeroOtherMissing.SourceURL),
		rawAt(fixedOneMissing.SourceURL),
		rawAt(complete.SourceURL),
	}
	h := newHarness(t, candidates, testkit.NewFakeSource("a", raws, nil))

	report := run(t, h)
	if report.Sources[0].Published != 5 {
		t.Fatalf("published = %d, want 5", report.Sources[0].Published)
	}
	want := []string{
		complete.SourceURL,
		fixedOneMissing.SourceURL,
		noneZeroOtherMissing.SourceURL,
		fixedTwoMissing.SourceURL,
		allFourMissing.SourceURL,
	}
	if got := publishedOrder(h, want...); !slices.Equal(got, want) {
		t.Fatalf("published order = %v, want %v", got, want)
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
	missing := "https://jobs.example/missing-area"
	banned := "https://jobs.example/banned"
	missingArea := candidateFor(t, missing, domain.LanguageGo)
	missingArea.Area = ""
	candidates := map[string]app.Candidate{
		missing: missingArea,
		banned:  candidateFor(t, banned, domain.LanguagePython),
	}
	source := testkit.NewFakeSource("a", []app.RawJob{rawAt(missing), rawAt(banned)}, nil)
	h := newHarness(t, candidates, source)

	report := run(t, h)

	rejections := h.repository.Rejections()
	if len(rejections) != 2 {
		t.Fatalf("rejections = %+v, want 2", rejections)
	}
	if rejections[0].Raw.SourceURL != missing || rejections[0].Reason != domain.ReasonAreaMissing {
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

func TestCollectJobsUsesJobTitleForSQLComplementRule(t *testing.T) {
	rejectedURL := "https://jobs.example/php-sql"
	sqlTitleURL := "https://jobs.example/sql-title"
	rejectedCandidate := candidateFor(t, rejectedURL, domain.LanguagePHP, domain.LanguageSQL)
	sqlTitleCandidate := candidateFor(t, sqlTitleURL, domain.LanguagePHP, domain.LanguageSQL)
	sqlTitleCandidate.Title = "DBA"

	candidates := map[string]app.Candidate{
		rejectedURL: rejectedCandidate,
		sqlTitleURL: sqlTitleCandidate,
	}
	source := testkit.NewFakeSource("a", []app.RawJob{rawAt(rejectedURL), rawAt(sqlTitleURL)}, nil)
	h := newHarness(t, candidates, source)

	report := run(t, h)

	if report.Sources[0].Rejected != 1 || report.Sources[0].Published != 1 {
		t.Fatalf("report = %+v, want 1 rejected and 1 published", report.Sources[0])
	}
	rejections := h.repository.Rejections()
	if len(rejections) != 1 || rejections[0].Raw.SourceURL != rejectedURL || rejections[0].Reason != domain.ReasonLanguageBanned {
		t.Fatalf("rejections = %+v, want %s rejected with language-banned", rejections, rejectedURL)
	}
	published := h.publisher.Published()
	if len(published) != 1 || !strings.Contains(published[0].Post.Body, string(domain.LanguagePHP)) {
		t.Fatalf("published = %+v, want SQL job published with PHP warning", published)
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
		testkit.NewFakeClock(time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)),
		slog.New(slog.NewTextHandler(io.Discard, nil)),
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

func TestCollectJobsPublishesAPendingJobWhenTheSourceReturnsNothing(t *testing.T) {
	url := "https://jobs.example/1"
	candidate := candidateFor(t, url, domain.LanguageGo)
	candidate.SourceName = "a"
	source := testkit.NewFakeSource("a", []app.RawJob{rawAt(url)}, nil)
	h := newHarness(t, map[string]app.Candidate{url: candidate}, source)
	h.publisher.FailWith(errBoom)

	first := run(t, h).Sources[0]
	if first.PublishFailed != 1 || h.repository.JobCount() != 1 {
		t.Fatalf("first run = %+v, jobs = %d, want one pending job", first, h.repository.JobCount())
	}

	source.SetJobs(nil)
	h.publisher.FailWith(nil)
	second := run(t, h).Sources[0]

	if second.Published != 1 || second.Fetched != 0 || second.PublishFailed != 0 {
		t.Fatalf("second run = %+v, want 1 published from repository", second)
	}
	if len(h.publisher.Published()) != 1 {
		t.Fatalf("published = %d, want 1", len(h.publisher.Published()))
	}
	job, err := domain.NewJob(candidateFor(t, url, domain.LanguageGo).JobCandidate)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	logOutput := h.logs.String()
	if !strings.Contains(logOutput, string(job.Fingerprint())) || !strings.Contains(logOutput, "source=a") {
		t.Fatalf("logs = %q, want fingerprint and source name", logOutput)
	}
	if strings.Contains(logOutput, "Backend Developer") {
		t.Fatalf("logs = %q, must not include posting text", logOutput)
	}
}

func TestCollectJobsDropsAPendingJobOlderThanThirtyDaysAndAcceptsThirtyDays(t *testing.T) {
	oldURL := "https://jobs.example/old"
	exactURL := "https://jobs.example/exact"
	oldCandidate := candidateFor(t, oldURL, domain.LanguageGo)
	oldCandidate.SourceName = "a"
	oldCandidate.PublishedAt = time.Date(2026, 11, 18, 11, 59, 59, 0, time.UTC)
	exactCandidate := candidateFor(t, exactURL, domain.LanguageGo)
	exactCandidate.SourceName = "a"
	exactCandidate.PublishedAt = time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)

	oldJob, err := domain.NewJob(oldCandidate.JobCandidate)
	if err != nil {
		t.Fatalf("NewJob old: %v", err)
	}
	exactJob, err := domain.NewJob(exactCandidate.JobCandidate)
	if err != nil {
		t.Fatalf("NewJob exact: %v", err)
	}

	source := testkit.NewFakeSource("a", nil, nil)
	h := newHarness(t, nil, source)
	if err := h.repository.SavePending(t.Context(), oldJob, nil); err != nil {
		t.Fatalf("SavePending old: %v", err)
	}
	if err := h.repository.SavePending(t.Context(), exactJob, nil); err != nil {
		t.Fatalf("SavePending exact: %v", err)
	}

	report := run(t, h).Sources[0]

	if report.Published != 1 || report.Rejected != 1 {
		t.Fatalf("report = %+v, want 1 published and 1 rejected", report)
	}
	published := h.publisher.Published()
	if len(published) != 1 || !strings.Contains(published[0].Post.Body, exactURL) {
		t.Fatalf("published = %+v, want only %s", published, exactURL)
	}
	rejections := h.repository.Rejections()
	if len(rejections) != 1 || rejections[0].Raw.SourceURL != oldURL || rejections[0].Reason != domain.ReasonTooOld {
		t.Fatalf("rejections = %+v, want one too-old rejection for %s", rejections, oldURL)
	}
}

func TestCollectJobsDoesNotPublishAGoneOrStalePendingJob(t *testing.T) {
	goneURL := "https://jobs.example/gone"
	staleURL := "https://jobs.example/stale"
	goneCandidate := candidateFor(t, goneURL, domain.LanguageGo)
	goneCandidate.SourceName = "a"
	staleCandidate := candidateFor(t, staleURL, domain.LanguageGo)
	staleCandidate.SourceName = "a"

	goneJob, err := domain.NewJob(goneCandidate.JobCandidate)
	if err != nil {
		t.Fatalf("NewJob gone: %v", err)
	}
	staleJob, err := domain.NewJob(staleCandidate.JobCandidate)
	if err != nil {
		t.Fatalf("NewJob stale: %v", err)
	}

	source := testkit.NewFakeSource("a", nil, nil)
	h := newHarness(t, nil, source)
	if err := h.repository.SavePending(t.Context(), goneJob, nil); err != nil {
		t.Fatalf("SavePending gone: %v", err)
	}
	if err := h.repository.MarkGone(t.Context(), goneJob.Fingerprint(), h.clock.Now()); err != nil {
		t.Fatalf("MarkGone: %v", err)
	}
	if err := h.repository.SavePending(t.Context(), staleJob, nil); err != nil {
		t.Fatalf("SavePending stale: %v", err)
	}
	if inserted, err := h.repository.SaveRejection(t.Context(), app.RawJob{SourceName: "a", SourceURL: staleURL}, domain.ReasonStale); err != nil || !inserted {
		t.Fatalf("SaveRejection = %v, %v; want true, nil", inserted, err)
	}

	report := run(t, h).Sources[0]

	if report.Published != 0 || len(h.publisher.Published()) != 0 {
		t.Fatalf("report = %+v, published = %d; want nothing published", report, len(h.publisher.Published()))
	}
}

func TestCollectJobsRetriesFailedRecordThreadWithoutPostingAgain(t *testing.T) {
	url := "https://jobs.example/1"
	candidate := candidateFor(t, url, domain.LanguageGo)
	candidate.SourceName = "a"
	source := testkit.NewFakeSource("a", []app.RawJob{rawAt(url)}, nil)
	h := newHarness(t, map[string]app.Candidate{url: candidate}, source)
	h.repository.FailRecordThreadWith(errBoom)

	first := run(t, h).Sources[0]
	if first.PublishFailed != 1 || len(h.publisher.Published()) != 1 {
		t.Fatalf("first = %+v, posts = %d, want 1 post and 1 publish failure", first, len(h.publisher.Published()))
	}

	source.SetJobs(nil)
	h.clock.Advance(40 * 24 * time.Hour)
	h.repository.FailRecordThreadWith(nil)

	second := run(t, h).Sources[0]
	if second.Published != 1 || second.PublishFailed != 0 {
		t.Fatalf("second = %+v, want 1 published (thread recorded)", second)
	}
	if len(h.publisher.Published()) != 1 {
		t.Fatalf("posts = %d, want 1 (no second post)", len(h.publisher.Published()))
	}
	if len(h.repository.Threads()) != 1 {
		t.Fatalf("threads = %v, want 1 recorded thread", h.repository.Threads())
	}
}

func TestCollectJobsKeepsFrameworksAndPreMigrationPendingSafety(t *testing.T) {
	policy, err := domain.NewLanguagePolicy(
		[]domain.ProgrammingLanguage{domain.LanguagePHP},
		[]domain.LanguageRule{
			{
				Languages: []domain.ProgrammingLanguage{domain.LanguagePython},
				BannedIn:  []domain.Area{domain.AreaBackend},
			},
			{
				Languages: []domain.ProgrammingLanguage{domain.LanguageTypeScript},
				AllowedIn: []domain.Area{domain.AreaFrontend},
				Exceptions: []domain.FrameworkException{{
					Framework: domain.FrameworkNestJS,
					Areas:     []domain.Area{domain.AreaBackend},
				}},
			},
		},
	)
	if err != nil {
		t.Fatalf("NewLanguagePolicy: %v", err)
	}

	nestURL := "https://jobs.example/nest"
	nestCandidate := candidateFor(t, nestURL, domain.LanguageGo, domain.LanguageTypeScript)
	nestCandidate.SourceName = "a"
	nestCandidate.Frameworks = []domain.Framework{domain.FrameworkNestJS}

	legacyNoWarnURL := "https://jobs.example/legacy-ts"
	legacyNoWarnCandidate := candidateFor(t, legacyNoWarnURL, domain.LanguageTypeScript)
	legacyNoWarnCandidate.SourceName = "a"
	legacyNoWarnJob, err := domain.NewJob(legacyNoWarnCandidate.JobCandidate)
	if err != nil {
		t.Fatalf("NewJob legacyNoWarn: %v", err)
	}

	legacyWarnURL := "https://jobs.example/legacy-warn"
	legacyWarnCandidate := candidateFor(t, legacyWarnURL, domain.LanguageGo, domain.LanguagePython)
	legacyWarnCandidate.SourceName = "a"
	legacyWarnJob, err := domain.NewJob(legacyWarnCandidate.JobCandidate)
	if err != nil {
		t.Fatalf("NewJob legacyWarn: %v", err)
	}

	clock := testkit.NewFakeClock(time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC))
	repository := testkit.NewFakeRepositoryWithClock(clock)
	publisher := testkit.NewFakePublisher()
	source := testkit.NewFakeSource("a", []app.RawJob{rawAt(nestURL)}, nil)
	useCase := app.NewCollectJobs(
		[]app.JobSource{source},
		extractorFrom(map[string]app.Candidate{nestURL: nestCandidate}),
		policy, repository, publishJobFor(t, repository, publisher), nil, clock,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)

	publisher.FailWith(errBoom)
	firstReport, err := useCase.Run(t.Context())
	if err != nil || firstReport.Sources[0].PublishFailed != 1 {
		t.Fatalf("first Run = %+v, %v; want 1 publish failure", firstReport, err)
	}
	if err := repository.SaveJob(t.Context(), legacyNoWarnJob); err != nil {
		t.Fatalf("SaveJob legacyNoWarn: %v", err)
	}
	if err := repository.SaveJob(t.Context(), legacyWarnJob); err != nil {
		t.Fatalf("SaveJob legacyWarn: %v", err)
	}

	source.SetJobs(nil)
	publisher.FailWith(nil)
	report, err := useCase.Run(t.Context())
	if err != nil {
		t.Fatalf("second Run: %v", err)
	}
	if report.Sources[0].Published != 2 || report.Sources[0].Rejected != 1 || len(publisher.Published()) != 2 {
		t.Fatalf("report = %+v, published = %d; want 2 published and 1 rejected", report.Sources[0], len(publisher.Published()))
	}
	rejections := repository.Rejections()
	if len(rejections) != 1 || rejections[0].Raw.SourceURL != legacyNoWarnURL || rejections[0].Reason != domain.ReasonLanguageBanned {
		t.Fatalf("rejections = %+v, want %s rejected with language-banned", rejections, legacyNoWarnURL)
	}

	warningPrefix := strings.TrimSuffix(englishMessages()[app.MessageLanguageWarning], "{languages}")
	for _, pub := range publisher.Published() {
		if strings.Contains(pub.Post.Body, nestURL) && strings.Contains(pub.Post.Body, warningPrefix) {
			t.Fatalf("nest job got false warning: %s", pub.Post.Body)
		}
		if strings.Contains(pub.Post.Body, legacyWarnURL) &&
			(!strings.Contains(pub.Post.Body, warningPrefix) || !strings.Contains(pub.Post.Body, "Python")) {
			t.Fatalf("legacy warn job lost warning: %s", pub.Post.Body)
		}
	}
}

func TestCollectJobsRejectsPendingBackendJobWithPHPAndSQL(t *testing.T) {
	url := "https://jobs.example/pending-php-sql"
	candidate := candidateFor(t, url, domain.LanguagePHP, domain.LanguageSQL)
	candidate.SourceName = "a"
	job, err := domain.NewJob(candidate.JobCandidate)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}

	source := testkit.NewFakeSource("a", nil, nil)
	h := newHarness(t, nil, source)
	if err := h.repository.SavePending(t.Context(), job, nil); err != nil {
		t.Fatalf("SavePending: %v", err)
	}

	report := run(t, h).Sources[0]

	if report.Published != 0 || report.Rejected != 1 || len(h.publisher.Published()) != 0 {
		t.Fatalf("report = %+v, published = %d; want 0 published and 1 rejected", report, len(h.publisher.Published()))
	}
	rejections := h.repository.Rejections()
	if len(rejections) != 1 || rejections[0].Raw.SourceURL != url || rejections[0].Reason != domain.ReasonLanguageBanned {
		t.Fatalf("rejections = %+v, want %s rejected with language-banned", rejections, url)
	}
}

func TestCollectJobsPublishesPendingJobsEvenWhenFetchFails(t *testing.T) {
	url := "https://jobs.example/pending"
	candidate := candidateFor(t, url, domain.LanguageGo)
	candidate.SourceName = "a"
	job, err := domain.NewJob(candidate.JobCandidate)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}

	source := testkit.NewFakeSource("a", nil, errBoom)
	h := newHarness(t, nil, source)
	if err := h.repository.SavePending(t.Context(), job, nil); err != nil {
		t.Fatalf("SavePending: %v", err)
	}

	report := run(t, h).Sources[0]

	if !errors.Is(report.Err, errBoom) {
		t.Fatalf("report.Err = %v, want errBoom", report.Err)
	}
	if report.Published != 1 || len(h.publisher.Published()) != 1 {
		t.Fatalf("report = %+v, published = %d; want 1 published despite fetch error", report, len(h.publisher.Published()))
	}
}

func TestCollectJobsOrdersSourceBeforePendingJobsInsideASalaryKind(t *testing.T) {
	pendingURL := "https://jobs.example/pending"
	freshURL := "https://jobs.example/fresh"
	pendingCandidate := candidateFor(t, pendingURL, domain.LanguageGo)
	pendingCandidate.SourceName = "a"
	pendingCandidate.PublishedAt = time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	pendingJob, err := domain.NewJob(pendingCandidate.JobCandidate)
	if err != nil {
		t.Fatalf("NewJob pending: %v", err)
	}
	freshCandidate := candidateFor(t, freshURL, domain.LanguageGo)
	freshCandidate.SourceName = "a"
	freshCandidate.PublishedAt = time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)

	source := testkit.NewFakeSource("a", []app.RawJob{rawAt(freshURL)}, nil)
	h := newHarness(t, map[string]app.Candidate{freshURL: freshCandidate}, source)
	if err := h.repository.SavePending(t.Context(), pendingJob, nil); err != nil {
		t.Fatalf("SavePending: %v", err)
	}

	report := run(t, h).Sources[0]

	if report.Published != 2 {
		t.Fatalf("report = %+v, want 2 published", report)
	}
	if got := publishedOrder(h, freshURL, pendingURL); !slices.Equal(got, []string{freshURL, pendingURL}) {
		t.Fatalf("published order = %v, want source job before pending job", got)
	}
}

func TestCollectJobsPublishesAPendingJobReturnedAgainOnce(t *testing.T) {
	url := "https://jobs.example/1"
	candidate := candidateFor(t, url, domain.LanguageGo)
	candidate.SourceName = "a"
	job, err := domain.NewJob(candidate.JobCandidate)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}

	source := testkit.NewFakeSource("a", []app.RawJob{rawAt(url)}, nil)
	h := newHarness(t, map[string]app.Candidate{url: candidate}, source)
	if err := h.repository.SavePending(t.Context(), job, nil); err != nil {
		t.Fatalf("SavePending: %v", err)
	}

	report := run(t, h).Sources[0]

	if report.Published != 1 || report.Duplicates != 0 || len(h.publisher.Published()) != 1 {
		t.Fatalf("report = %+v, published = %d; want 1 published once", report, len(h.publisher.Published()))
	}
}

func TestCollectJobsRejectsFetchedJobOlderThanThirtyDaysAndAcceptsThirtyDays(t *testing.T) {
	oldURL := "https://jobs.example/old"
	exactURL := "https://jobs.example/exact"
	oldCandidate := candidateFor(t, oldURL, domain.LanguageGo)
	oldCandidate.SourceName = "a"
	oldCandidate.PublishedAt = time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)
	exactCandidate := candidateFor(t, exactURL, domain.LanguageGo)
	exactCandidate.SourceName = "a"
	exactCandidate.PublishedAt = time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)

	source := testkit.NewFakeSource("a", []app.RawJob{rawAt(oldURL), rawAt(exactURL)}, nil)
	h := newHarness(t, map[string]app.Candidate{
		oldURL:   oldCandidate,
		exactURL: exactCandidate,
	}, source)

	report := run(t, h).Sources[0]

	if report.Published != 1 || report.Rejected != 1 {
		t.Fatalf("report = %+v, want 1 published and 1 rejected", report)
	}
	published := h.publisher.Published()
	if len(published) != 1 || !strings.Contains(published[0].Post.Body, exactURL) {
		t.Fatalf("published = %+v, want only %s", published, exactURL)
	}
	rejections := h.repository.Rejections()
	if len(rejections) != 1 || rejections[0].Raw.SourceURL != oldURL || rejections[0].Reason != domain.ReasonTooOld {
		t.Fatalf("rejections = %+v, want one too-old rejection for %s", rejections, oldURL)
	}
	pending, err := h.repository.PendingJobs(t.Context(), "a")
	if err != nil {
		t.Fatalf("PendingJobs: %v", err)
	}
	if len(pending) != 0 {
		t.Fatalf("pending = %+v, want none", pending)
	}
}

func TestCollectJobsDoesNotRejectPublishedJobThatTurnsOld(t *testing.T) {
	url := "https://jobs.example/published"
	candidate := candidateFor(t, url, domain.LanguageGo)
	candidate.SourceName = "a"
	source := testkit.NewFakeSource("a", []app.RawJob{rawAt(url)}, nil)
	h := newHarness(t, map[string]app.Candidate{url: candidate}, source)

	first := run(t, h).Sources[0]
	if first.Published != 1 {
		t.Fatalf("first = %+v, want 1 published", first)
	}

	h.clock.Advance(40 * 24 * time.Hour)
	second := run(t, h).Sources[0]

	if second.Duplicates != 1 || second.Rejected != 0 || second.Published != 0 {
		t.Fatalf("second = %+v, want 1 duplicate and 0 rejected", second)
	}
	if len(h.publisher.Published()) != 1 {
		t.Fatalf("published = %d, want 1", len(h.publisher.Published()))
	}
	if len(h.repository.Rejections()) != 0 {
		t.Fatalf("rejections = %+v, want none", h.repository.Rejections())
	}
}

func TestCollectJobsRejectsGitHubIssueLabeledStaleCaseSensitively(t *testing.T) {
	staleURL := "https://jobs.example/stale-issue"
	lowerURL := "https://jobs.example/lower-stale-issue"
	staleRaw := rawAt(staleURL)
	staleRaw.Labels = []string{"Stale"}
	lowerRaw := rawAt(lowerURL)
	lowerRaw.Labels = []string{"stale"}

	staleCandidate := candidateFor(t, staleURL, domain.LanguageGo)
	staleCandidate.SourceName = "a"
	lowerCandidate := candidateFor(t, lowerURL, domain.LanguageGo)
	lowerCandidate.SourceName = "a"

	source := testkit.NewFakeSource("a", []app.RawJob{staleRaw, lowerRaw}, nil)
	h := newHarness(t, map[string]app.Candidate{
		staleURL: staleCandidate,
		lowerURL: lowerCandidate,
	}, source)

	report := run(t, h).Sources[0]

	if report.Published != 1 || report.Rejected != 1 {
		t.Fatalf("report = %+v, want 1 published and 1 rejected", report)
	}
	published := h.publisher.Published()
	if len(published) != 1 || !strings.Contains(published[0].Post.Body, lowerURL) {
		t.Fatalf("published = %+v, want only %s", published, lowerURL)
	}
	rejections := h.repository.Rejections()
	if len(rejections) != 1 || rejections[0].Raw.SourceURL != staleURL || rejections[0].Reason != domain.ReasonStale {
		t.Fatalf("rejections = %+v, want one stale rejection for %s", rejections, staleURL)
	}
}

func TestCollectJobsRejectsPendingJobReturnedLaterWithStaleLabel(t *testing.T) {
	url := "https://jobs.example/pending-stale-issue"
	candidate := candidateFor(t, url, domain.LanguageGo)
	candidate.SourceName = "a"
	job, err := domain.NewJob(candidate.JobCandidate)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	staleRaw := rawAt(url)
	staleRaw.SourceName = "a"
	staleRaw.Labels = []string{"Stale"}

	source := testkit.NewFakeSource("a", []app.RawJob{staleRaw}, nil)
	h := newHarness(t, map[string]app.Candidate{url: candidate}, source)
	if err := h.repository.SavePending(t.Context(), job, nil); err != nil {
		t.Fatalf("SavePending: %v", err)
	}

	first := run(t, h).Sources[0]

	if first.Published != 0 || first.Rejected != 1 || len(h.publisher.Published()) != 0 {
		t.Fatalf("first = %+v, published = %d; want 0 published and 1 rejected", first, len(h.publisher.Published()))
	}
	rejections := h.repository.Rejections()
	if len(rejections) != 1 || rejections[0].Raw.SourceURL != url || rejections[0].Reason != domain.ReasonStale {
		t.Fatalf("rejections = %+v, want one stale rejection for %s", rejections, url)
	}

	source.SetJobs(nil)
	second := run(t, h).Sources[0]
	if second.Published != 0 || len(h.publisher.Published()) != 0 {
		t.Fatalf("second = %+v, published = %d; want nothing published", second, len(h.publisher.Published()))
	}
}

func makeSalary(t *testing.T, kind domain.SalaryKind) domain.Salary {
	t.Helper()
	if kind == domain.SalaryNone {
		return domain.Salary{}
	}
	usd, err := domain.NewCurrency("USD")
	if err != nil {
		t.Fatalf("NewCurrency: %v", err)
	}
	low, err := domain.NewMoney(1000, usd)
	if err != nil {
		t.Fatalf("NewMoney: %v", err)
	}
	if kind == domain.SalaryFixed {
		salary, err := domain.NewFixedSalary(low, domain.PeriodMonth)
		if err != nil {
			t.Fatalf("NewFixedSalary: %v", err)
		}
		return salary
	}
	high, err := domain.NewMoney(2000, usd)
	if err != nil {
		t.Fatalf("NewMoney: %v", err)
	}
	salary, err := domain.NewSalary(low, high, domain.PeriodMonth)
	if err != nil {
		t.Fatalf("NewSalary: %v", err)
	}
	return salary
}

func hasPublishedURL(h harness, url string) bool {
	for _, pub := range h.publisher.Published() {
		if strings.Contains(pub.Post.Body, url) {
			return true
		}
	}
	return false
}

func TestCollectJobsCapsFortyNewJobsToFifteenNewestAndPublishesRestLater(t *testing.T) {
	baseDate := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	candidates := map[string]app.Candidate{}
	var raws []app.RawJob
	for i := range 40 {
		url := fmt.Sprintf("https://jobs.example/job-%02d", i)
		candidate := candidateFor(t, url, domain.LanguageGo)
		candidate.SourceName = "a"
		candidate.PublishedAt = baseDate.Add(time.Duration(i) * time.Hour)
		candidates[url] = candidate
		raw := rawAt(url)
		raw.SourceName = "a"
		raws = append(raws, raw)
	}
	source := testkit.NewFakeSource("a", raws, nil)
	h := newHarness(t, candidates, source)

	first := run(t, h).Sources[0]
	if first.Published != 15 {
		t.Fatalf("first.Published = %d, want 15", first.Published)
	}
	for i := 25; i < 40; i++ {
		url := fmt.Sprintf("https://jobs.example/job-%02d", i)
		if !hasPublishedURL(h, url) {
			t.Fatalf("expected newest job %s to be published in first run", url)
		}
	}
	pendingAfterFirst, err := h.repository.PendingJobs(t.Context(), "a")
	if err != nil {
		t.Fatalf("PendingJobs: %v", err)
	}
	if len(pendingAfterFirst) != 25 {
		t.Fatalf("pending after first = %d, want 25", len(pendingAfterFirst))
	}

	source.SetJobs(nil)
	second := run(t, h).Sources[0]
	if second.Published != 15 {
		t.Fatalf("second.Published = %d, want 15", second.Published)
	}
	for i := 10; i < 25; i++ {
		url := fmt.Sprintf("https://jobs.example/job-%02d", i)
		if !hasPublishedURL(h, url) {
			t.Fatalf("expected job %s to be published in second run", url)
		}
	}

	third := run(t, h).Sources[0]
	if third.Published != 10 {
		t.Fatalf("third.Published = %d, want 10", third.Published)
	}
	if len(h.publisher.Published()) != 40 {
		t.Fatalf("total published = %d, want 40", len(h.publisher.Published()))
	}
	pendingAfterThird, err := h.repository.PendingJobs(t.Context(), "a")
	if err != nil {
		t.Fatalf("PendingJobs: %v", err)
	}
	if len(pendingAfterThird) != 0 {
		t.Fatalf("pending after third = %d, want 0", len(pendingAfterThird))
	}
}

func TestCollectJobsChoosesNewerArrivingJobsBeforeOlderPendingOnes(t *testing.T) {
	baseDate := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	candidates := map[string]app.Candidate{}
	var raws []app.RawJob
	for i := 10; i < 20; i++ {
		url := fmt.Sprintf("https://jobs.example/new-%02d", i)
		candidate := candidateFor(t, url, domain.LanguageGo)
		candidate.SourceName = "a"
		candidate.PublishedAt = baseDate.Add(time.Duration(i) * time.Hour)
		candidates[url] = candidate
		raw := rawAt(url)
		raw.SourceName = "a"
		raws = append(raws, raw)
	}
	source := testkit.NewFakeSource("a", raws, nil)
	h := newHarness(t, candidates, source)

	for i := range 10 {
		url := fmt.Sprintf("https://jobs.example/old-%02d", i)
		candidate := candidateFor(t, url, domain.LanguageGo)
		candidate.SourceName = "a"
		candidate.PublishedAt = baseDate.Add(time.Duration(i) * time.Hour)
		job, err := domain.NewJob(candidate.JobCandidate)
		if err != nil {
			t.Fatalf("NewJob: %v", err)
		}
		if err := h.repository.SavePending(t.Context(), job, nil); err != nil {
			t.Fatalf("SavePending: %v", err)
		}
	}

	report := run(t, h).Sources[0]
	if report.Published != 15 {
		t.Fatalf("report.Published = %d, want 15", report.Published)
	}
	for i := 10; i < 20; i++ {
		url := fmt.Sprintf("https://jobs.example/new-%02d", i)
		if !hasPublishedURL(h, url) {
			t.Fatalf("expected arriving job %s to be published", url)
		}
	}
	for i := 5; i < 10; i++ {
		url := fmt.Sprintf("https://jobs.example/old-%02d", i)
		if !hasPublishedURL(h, url) {
			t.Fatalf("expected newer pending job %s to be published", url)
		}
	}
	for i := range 5 {
		url := fmt.Sprintf("https://jobs.example/old-%02d", i)
		if hasPublishedURL(h, url) {
			t.Fatalf("expected older pending job %s to remain pending", url)
		}
	}
}

func TestCollectJobsBreaksPublishedAtTiesByLowerFingerprint(t *testing.T) {
	publishedAt := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	candidates := map[string]app.Candidate{}
	var raws []app.RawJob
	var highestFP domain.Fingerprint
	var highestURL string
	for i := range 16 {
		url := fmt.Sprintf("https://jobs.example/tie-%02d", i)
		candidate := candidateFor(t, url, domain.LanguageGo)
		candidate.SourceName = "a"
		candidate.PublishedAt = publishedAt
		job, err := domain.NewJob(candidate.JobCandidate)
		if err != nil {
			t.Fatalf("NewJob: %v", err)
		}
		if job.Fingerprint() > highestFP {
			highestFP = job.Fingerprint()
			highestURL = url
		}
		candidates[url] = candidate
		raw := rawAt(url)
		raw.SourceName = "a"
		raws = append(raws, raw)
	}
	source := testkit.NewFakeSource("a", raws, nil)
	h := newHarness(t, candidates, source)

	report := run(t, h).Sources[0]
	if report.Published != 15 {
		t.Fatalf("report.Published = %d, want 15", report.Published)
	}
	if hasPublishedURL(h, highestURL) {
		t.Fatalf("expected highest fingerprint job %s to stay pending", highestURL)
	}
}

func TestCollectJobsOrdersChosenFifteenBySalaryKindAndNotPublishedDate(t *testing.T) {
	baseDate := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	candidates := map[string]app.Candidate{}
	var raws []app.RawJob
	var wantFixed, wantRange, wantNone []string

	for i := range 20 {
		url := fmt.Sprintf("https://jobs.example/sal-%02d", i)
		var kind domain.SalaryKind
		switch i % 3 {
		case 0:
			kind = domain.SalaryNone
		case 1:
			kind = domain.SalaryRange
		case 2:
			kind = domain.SalaryFixed
		}
		candidate := withSalary(candidateFor(t, url, domain.LanguageGo), makeSalary(t, kind))
		candidate.SourceName = "a"
		candidate.PublishedAt = baseDate.Add(time.Duration(i) * time.Hour)
		candidates[url] = candidate
		raw := rawAt(url)
		raw.SourceName = "a"
		raws = append(raws, raw)
		if i >= 5 {
			switch kind {
			case domain.SalaryFixed:
				wantFixed = append(wantFixed, url)
			case domain.SalaryRange:
				wantRange = append(wantRange, url)
			case domain.SalaryNone:
				wantNone = append(wantNone, url)
			}
		}
	}
	source := testkit.NewFakeSource("a", raws, nil)
	h := newHarness(t, candidates, source)

	report := run(t, h).Sources[0]
	if report.Published != 15 {
		t.Fatalf("report.Published = %d, want 15", report.Published)
	}
	var want []string
	want = append(want, wantFixed...)
	want = append(want, wantRange...)
	want = append(want, wantNone...)
	if got := publishedOrder(h, want...); !slices.Equal(got, want) {
		t.Fatalf("published order = %v, want %v", got, want)
	}
}

func TestCollectJobsCapsPerSourceIndependently(t *testing.T) {
	baseDate := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	candidates := map[string]app.Candidate{}
	var rawsA, rawsB []app.RawJob
	for i := range 20 {
		urlA := fmt.Sprintf("https://jobs.example/a-%02d", i)
		candA := candidateFor(t, urlA, domain.LanguageGo)
		candA.SourceName = "a"
		candA.PublishedAt = baseDate.Add(time.Duration(i) * time.Hour)
		candidates[urlA] = candA
		rawA := rawAt(urlA)
		rawA.SourceName = "a"
		rawsA = append(rawsA, rawA)

		urlB := fmt.Sprintf("https://jobs.example/b-%02d", i)
		candB := candidateFor(t, urlB, domain.LanguageGo)
		candB.SourceName = "b"
		candB.PublishedAt = baseDate.Add(time.Duration(i) * time.Hour)
		candidates[urlB] = candB
		rawB := rawAt(urlB)
		rawB.SourceName = "b"
		rawsB = append(rawsB, rawB)
	}
	h := newHarness(t, candidates,
		testkit.NewFakeSource("a", rawsA, nil),
		testkit.NewFakeSource("b", rawsB, nil),
	)

	report := run(t, h)
	if report.Sources[0].Published != 15 || report.Sources[1].Published != 15 {
		t.Fatalf("published per source = (%d, %d), want (15, 15)",
			report.Sources[0].Published, report.Sources[1].Published)
	}
	if len(h.publisher.Published()) != 30 {
		t.Fatalf("total published = %d, want 30", len(h.publisher.Published()))
	}
}

func TestCollectJobsDropsTooOldBeforeApplyingCap(t *testing.T) {
	baseDate := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	candidates := map[string]app.Candidate{}
	var raws []app.RawJob
	for i := range 17 {
		url := fmt.Sprintf("https://jobs.example/fresh-%02d", i)
		candidate := candidateFor(t, url, domain.LanguageGo)
		candidate.SourceName = "a"
		candidate.PublishedAt = baseDate.Add(time.Duration(i) * time.Hour)
		candidates[url] = candidate
		raw := rawAt(url)
		raw.SourceName = "a"
		raws = append(raws, raw)
	}
	source := testkit.NewFakeSource("a", raws, nil)
	h := newHarness(t, candidates, source)

	for i := range 3 {
		url := fmt.Sprintf("https://jobs.example/too-old-%02d", i)
		candidate := candidateFor(t, url, domain.LanguageGo)
		candidate.SourceName = "a"
		candidate.PublishedAt = h.clock.Now().Add(-31 * 24 * time.Hour)
		job, err := domain.NewJob(candidate.JobCandidate)
		if err != nil {
			t.Fatalf("NewJob: %v", err)
		}
		if err := h.repository.SavePending(t.Context(), job, nil); err != nil {
			t.Fatalf("SavePending: %v", err)
		}
	}

	report := run(t, h).Sources[0]
	if report.Rejected != 3 || report.Published != 15 {
		t.Fatalf("report = %+v, want 3 rejected and 15 published", report)
	}
	pending, err := h.repository.PendingJobs(t.Context(), "a")
	if err != nil {
		t.Fatalf("PendingJobs: %v", err)
	}
	if len(pending) != 2 {
		t.Fatalf("pending = %d, want 2", len(pending))
	}
}

func TestCollectJobsDoesNotCountUnrecordedThreadRetryAgainstCap(t *testing.T) {
	baseDate := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	candidates := map[string]app.Candidate{}
	retryURL := "https://jobs.example/retry"
	retryCand := candidateFor(t, retryURL, domain.LanguageGo)
	retryCand.SourceName = "a"
	retryCand.PublishedAt = baseDate
	candidates[retryURL] = retryCand
	retryRaw := rawAt(retryURL)
	retryRaw.SourceName = "a"

	source := testkit.NewFakeSource("a", []app.RawJob{retryRaw}, nil)
	h := newHarness(t, candidates, source)
	h.repository.FailRecordThreadWith(errBoom)

	first := run(t, h).Sources[0]
	if first.PublishFailed != 1 {
		t.Fatalf("first.PublishFailed = %d, want 1", first.PublishFailed)
	}

	h.repository.FailRecordThreadWith(nil)
	var raws []app.RawJob
	for i := range 15 {
		url := fmt.Sprintf("https://jobs.example/new-%02d", i)
		candidate := candidateFor(t, url, domain.LanguageGo)
		candidate.SourceName = "a"
		candidate.PublishedAt = baseDate.Add(time.Duration(i+1) * time.Hour)
		candidates[url] = candidate
		raw := rawAt(url)
		raw.SourceName = "a"
		raws = append(raws, raw)
	}
	source.SetJobs(raws)

	second := run(t, h).Sources[0]
	if second.Published != 16 {
		t.Fatalf("second.Published = %d, want 16 (1 retry + 15 new)", second.Published)
	}
	if len(h.publisher.Published()) != 16 {
		t.Fatalf("total posts created = %d, want 16 (1 from first run + 15 from second)", len(h.publisher.Published()))
	}
}
