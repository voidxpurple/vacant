package app_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

type jobSpec struct {
	title     string
	company   string
	summary   string
	url       string
	area      domain.Area
	level     domain.Level
	model     domain.WorkModel
	contract  domain.ContractType
	location  domain.Location
	salary    domain.Salary
	stack     []domain.ProgrammingLanguage
	published time.Time
}

func mustCurrency(t *testing.T, code string) domain.Currency {
	t.Helper()
	c, err := domain.NewCurrency(code)
	if err != nil {
		t.Fatalf("NewCurrency(%q): %v", code, err)
	}
	return c
}

func mustCountry(t *testing.T, code string) domain.Country {
	t.Helper()
	c, err := domain.NewCountry(code)
	if err != nil {
		t.Fatalf("NewCountry(%q): %v", code, err)
	}
	return c
}

func mustFixedSalary(t *testing.T, amount int64, currency string, period domain.Period) domain.Salary {
	t.Helper()
	m, err := domain.NewMoney(amount, mustCurrency(t, currency))
	if err != nil {
		t.Fatalf("NewMoney: %v", err)
	}
	s, err := domain.NewFixedSalary(m, period)
	if err != nil {
		t.Fatalf("NewFixedSalary: %v", err)
	}
	return s
}

func mustRangeSalary(t *testing.T, minAmount, maxAmount int64, currency string, period domain.Period) domain.Salary {
	t.Helper()
	cur := mustCurrency(t, currency)
	low, err := domain.NewMoney(minAmount, cur)
	if err != nil {
		t.Fatalf("NewMoney low: %v", err)
	}
	high, err := domain.NewMoney(maxAmount, cur)
	if err != nil {
		t.Fatalf("NewMoney high: %v", err)
	}
	s, err := domain.NewSalary(low, high, period)
	if err != nil {
		t.Fatalf("NewSalary: %v", err)
	}
	return s
}

func mustCountriesLocation(t *testing.T, codes ...string) domain.Location {
	t.Helper()
	countries := make([]domain.Country, len(codes))
	for i, code := range codes {
		countries[i] = mustCountry(t, code)
	}
	scope, err := domain.CountriesScope(countries...)
	if err != nil {
		t.Fatalf("CountriesScope: %v", err)
	}
	return domain.RemoteLocation(scope)
}

func mustRegionLocation(t *testing.T, region domain.Region) domain.Location {
	t.Helper()
	scope, err := domain.RegionScope(region)
	if err != nil {
		t.Fatalf("RegionScope: %v", err)
	}
	return domain.RemoteLocation(scope)
}

func buildJob(t *testing.T, spec jobSpec) domain.Job {
	t.Helper()
	if spec.title == "" {
		spec.title = "Software Engineer"
	}
	if spec.company == "" {
		spec.company = "Acme"
	}
	if spec.area == "" {
		spec.area = domain.AreaBackend
	}
	if spec.level == "" {
		spec.level = domain.LevelSenior
	}
	if spec.model == "" {
		spec.model = domain.WorkModelRemote
	}
	if spec.contract == "" {
		spec.contract = domain.ContractEmployee
	}
	if spec.location.IsZero() {
		spec.location = domain.RemoteLocation(domain.WorldwideScope())
	}
	if spec.published.IsZero() {
		spec.published = time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	}
	lang, err := domain.NewContentLanguage("en")
	if err != nil {
		t.Fatalf("NewContentLanguage: %v", err)
	}
	job, err := domain.NewJob(domain.JobCandidate{
		Title:          spec.title,
		Company:        spec.company,
		SourceName:     "fixture",
		SourceURL:      spec.url,
		Summary:        spec.summary,
		ContractType:   spec.contract,
		WorkModel:      spec.model,
		Area:           spec.area,
		Level:          spec.level,
		Salary:         spec.salary,
		Location:       spec.location,
		Language:       lang,
		StackLanguages: spec.stack,
		PublishedAt:    spec.published,
	})
	if err != nil {
		t.Fatalf("NewJob(%q): %v", spec.title, err)
	}
	return job
}

func seedPublished(t *testing.T, repo *testkit.FakeRepository, threadID string, spec jobSpec) domain.Job {
	t.Helper()
	ctx := t.Context()
	job := buildJob(t, spec)
	if err := repo.SaveJob(ctx, job); err != nil {
		t.Fatalf("SaveJob: %v", err)
	}
	if err := repo.RecordThread(ctx, job.Fingerprint(), threadID); err != nil {
		t.Fatalf("RecordThread: %v", err)
	}
	return job
}

func hitTitles(result app.SearchResult) []string {
	titles := make([]string, len(result.Hits))
	for i, hit := range result.Hits {
		titles[i] = hit.Job.Title()
	}
	return titles
}

func TestSearchJobsAppliesTwoFiltersAndReturnsThreadID(t *testing.T) {
	repo := testkit.NewFakeRepository()
	want := seedPublished(t, repo, "thread-1", jobSpec{
		title: "Go Backend", url: "https://jobs.example/1",
		area: domain.AreaBackend, level: domain.LevelSenior,
		stack: []domain.ProgrammingLanguage{domain.LanguageGo},
	})
	seedPublished(t, repo, "thread-2", jobSpec{
		title: "Junior Backend", url: "https://jobs.example/2",
		area: domain.AreaBackend, level: domain.LevelJunior,
		stack: []domain.ProgrammingLanguage{domain.LanguageGo},
	})
	seedPublished(t, repo, "thread-3", jobSpec{
		title: "Senior Frontend", url: "https://jobs.example/3",
		area: domain.AreaFrontend, level: domain.LevelSenior,
		stack: []domain.ProgrammingLanguage{domain.LanguageTypeScript},
	})

	useCase := app.NewSearchJobs(repo)
	result, err := useCase.Run(t.Context(), app.Query{
		Area:  domain.AreaBackend,
		Level: domain.LevelSenior,
		Page:  1,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if result.Total != 1 || result.Page != 1 {
		t.Fatalf("result meta = (total %d, page %d), want (1, 1)", result.Total, result.Page)
	}
	if len(result.Hits) != 1 || result.Hits[0].Job.Fingerprint() != want.Fingerprint() ||
		result.Hits[0].ThreadID != "thread-1" {
		t.Fatalf("hits = %+v, want %q with thread-1", result.Hits, want.Fingerprint())
	}
}

func TestSearchJobsFiltersCatalogsAndLanguage(t *testing.T) {
	repo := testkit.NewFakeRepository()
	seedPublished(t, repo, "t-match", jobSpec{
		title: "Match", url: "https://jobs.example/1",
		model: domain.WorkModelHybrid, contract: domain.ContractContractor,
		location: domain.CountryLocation(mustCountry(t, "BR")),
		stack:    []domain.ProgrammingLanguage{domain.LanguageRust, domain.LanguageSQL},
	})
	seedPublished(t, repo, "t-other-model", jobSpec{
		title: "OtherModel", url: "https://jobs.example/2",
		model: domain.WorkModelOnsite, contract: domain.ContractContractor,
		location: domain.CountryLocation(mustCountry(t, "BR")),
		stack:    []domain.ProgrammingLanguage{domain.LanguageRust},
	})
	seedPublished(t, repo, "t-other-contract", jobSpec{
		title: "OtherContract", url: "https://jobs.example/3",
		model: domain.WorkModelHybrid, contract: domain.ContractEmployee,
		location: domain.CountryLocation(mustCountry(t, "BR")),
		stack:    []domain.ProgrammingLanguage{domain.LanguageRust},
	})
	seedPublished(t, repo, "t-other-lang", jobSpec{
		title: "OtherLang", url: "https://jobs.example/4",
		model: domain.WorkModelHybrid, contract: domain.ContractContractor,
		location: domain.CountryLocation(mustCountry(t, "BR")),
		stack:    []domain.ProgrammingLanguage{domain.LanguageGo},
	})

	useCase := app.NewSearchJobs(repo)
	result, err := useCase.Run(t.Context(), app.Query{
		WorkModel:    domain.WorkModelHybrid,
		ContractType: domain.ContractContractor,
		Language:     domain.LanguageRust,
		Page:         1,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := hitTitles(result); !slices.Equal(got, []string{"Match"}) {
		t.Fatalf("titles = %v, want [Match]", got)
	}
}

func TestSearchJobsFiltersCountryAcrossModelsAndScopes(t *testing.T) {
	repo := testkit.NewFakeRepository()
	seedPublished(t, repo, "t-onsite-br", jobSpec{
		title: "OnsiteBR", url: "https://jobs.example/1",
		model: domain.WorkModelOnsite, location: domain.CountryLocation(mustCountry(t, "BR")),
	})
	seedPublished(t, repo, "t-hybrid-br", jobSpec{
		title: "HybridBR", url: "https://jobs.example/2",
		model: domain.WorkModelHybrid, location: domain.CountryLocation(mustCountry(t, "BR")),
	})
	seedPublished(t, repo, "t-onsite-pt", jobSpec{
		title: "OnsitePT", url: "https://jobs.example/3",
		model: domain.WorkModelOnsite, location: domain.CountryLocation(mustCountry(t, "PT")),
	})
	seedPublished(t, repo, "t-world", jobSpec{
		title: "Worldwide", url: "https://jobs.example/4",
		model: domain.WorkModelRemote, location: domain.RemoteLocation(domain.WorldwideScope()),
	})
	seedPublished(t, repo, "t-latam", jobSpec{
		title: "Latam", url: "https://jobs.example/5",
		model: domain.WorkModelRemote, location: mustRegionLocation(t, domain.RegionLatam),
	})
	seedPublished(t, repo, "t-list-br", jobSpec{
		title: "ListBR", url: "https://jobs.example/6",
		model: domain.WorkModelRemote, location: mustCountriesLocation(t, "BR", "AR"),
	})
	seedPublished(t, repo, "t-list-ar", jobSpec{
		title: "ListAR", url: "https://jobs.example/7",
		model: domain.WorkModelRemote, location: mustCountriesLocation(t, "BR", "PT"),
	})

	useCase := app.NewSearchJobs(repo)
	brResult, err := useCase.Run(t.Context(), app.Query{
		Country: mustCountry(t, "BR"),
		Page:    1,
	})
	if err != nil {
		t.Fatalf("Run BR: %v", err)
	}
	gotBR := hitTitles(brResult)
	slices.Sort(gotBR)
	wantBR := []string{"HybridBR", "Latam", "ListAR", "ListBR", "OnsiteBR", "Worldwide"}
	if !slices.Equal(gotBR, wantBR) {
		t.Fatalf("BR titles = %v, want %v", gotBR, wantBR)
	}

	arResult, err := useCase.Run(t.Context(), app.Query{
		Country: mustCountry(t, "AR"),
		Page:    1,
	})
	if err != nil {
		t.Fatalf("Run AR: %v", err)
	}
	gotAR := hitTitles(arResult)
	slices.Sort(gotAR)
	wantAR := []string{"Latam", "ListBR", "Worldwide"}
	if !slices.Equal(gotAR, wantAR) {
		t.Fatalf("AR titles = %v, want %v", gotAR, wantAR)
	}

	ptResult, err := useCase.Run(t.Context(), app.Query{
		Country: mustCountry(t, "PT"),
		Page:    1,
	})
	if err != nil {
		t.Fatalf("Run PT: %v", err)
	}
	gotPT := hitTitles(ptResult)
	slices.Sort(gotPT)
	wantPT := []string{"ListAR", "OnsitePT", "Worldwide"}
	if !slices.Equal(gotPT, wantPT) {
		t.Fatalf("PT titles = %v, want %v", gotPT, wantPT)
	}
}

func TestSearchJobsFiltersCurrencyAndMinimumSalary(t *testing.T) {
	repo := testkit.NewFakeRepository()
	seedPublished(t, repo, "t-fixed-ok", jobSpec{
		title: "FixedOK", url: "https://jobs.example/1",
		salary: mustFixedSalary(t, 1000000, "BRL", domain.PeriodMonth),
	})
	seedPublished(t, repo, "t-fixed-low", jobSpec{
		title: "FixedLow", url: "https://jobs.example/2",
		salary: mustFixedSalary(t, 900000, "BRL", domain.PeriodMonth),
	})
	seedPublished(t, repo, "t-range-max-ok", jobSpec{
		title: "RangeMaxOK", url: "https://jobs.example/3",
		salary: mustRangeSalary(t, 800000, 1200000, "BRL", domain.PeriodMonth),
	})
	seedPublished(t, repo, "t-range-low", jobSpec{
		title: "RangeLow", url: "https://jobs.example/4",
		salary: mustRangeSalary(t, 700000, 999999, "BRL", domain.PeriodMonth),
	})
	seedPublished(t, repo, "t-usd", jobSpec{
		title: "USD", url: "https://jobs.example/5",
		salary: mustFixedSalary(t, 1000000, "USD", domain.PeriodMonth),
	})
	seedPublished(t, repo, "t-year", jobSpec{
		title: "Year", url: "https://jobs.example/6",
		salary: mustFixedSalary(t, 12000000, "BRL", domain.PeriodYear),
	})
	seedPublished(t, repo, "t-none", jobSpec{
		title: "None", url: "https://jobs.example/7",
	})

	useCase := app.NewSearchJobs(repo)
	minResult, err := useCase.Run(t.Context(), app.Query{
		Currency:  mustCurrency(t, "BRL"),
		MinSalary: 1000000,
		Period:    domain.PeriodMonth,
		Page:      1,
	})
	if err != nil {
		t.Fatalf("Run min salary: %v", err)
	}
	if got := hitTitles(minResult); !slices.Equal(got, []string{"FixedOK", "RangeMaxOK"}) {
		t.Fatalf("min salary titles = %v, want [FixedOK RangeMaxOK]", got)
	}

	currencyOnly, err := useCase.Run(t.Context(), app.Query{
		Currency: mustCurrency(t, "USD"),
		Page:     1,
	})
	if err != nil {
		t.Fatalf("Run currency only: %v", err)
	}
	if got := hitTitles(currencyOnly); !slices.Equal(got, []string{"USD"}) {
		t.Fatalf("currency only titles = %v, want [USD]", got)
	}
}

func TestSearchJobsFiltersKeywordIgnoringCaseAndAccents(t *testing.T) {
	repo := testkit.NewFakeRepository()
	seedPublished(t, repo, "t-title", jobSpec{
		title:   "Programa" + string(rune(0xe7)) + string(rune(0xe3)) + "o em Go",
		company: "Beta",
		summary: "Remote systems",
		url:     "https://jobs.example/1",
	})
	seedPublished(t, repo, "t-company", jobSpec{
		title:   "Backend Engineer",
		company: "S" + string(rune(0xe3)) + "o Paulo Tech",
		summary: "Cloud platform",
		url:     "https://jobs.example/2",
	})
	seedPublished(t, repo, "t-summary", jobSpec{
		title:   "Platform Engineer",
		company: "Gamma",
		summary: "Equipe com foco em educa" + string(rune(0xe7)) + string(rune(0xe3)) + "o",
		url:     "https://jobs.example/3",
	})
	seedPublished(t, repo, "t-miss", jobSpec{
		title:   "Frontend Engineer",
		company: "Delta",
		summary: "Web interfaces",
		url:     "https://jobs.example/4",
	})

	useCase := app.NewSearchJobs(repo)
	cases := []struct {
		keyword string
		want    string
	}{
		{"PROGRAMACAO", "Programa" + string(rune(0xe7)) + string(rune(0xe3)) + "o em Go"},
		{"sao paulo", "Backend Engineer"},
		{"EDUCACAO", "Platform Engineer"},
	}
	for _, tc := range cases {
		result, err := useCase.Run(t.Context(), app.Query{
			Keyword: tc.keyword,
			Page:    1,
		})
		if err != nil {
			t.Fatalf("Run(%q): %v", tc.keyword, err)
		}
		if got := hitTitles(result); !slices.Equal(got, []string{tc.want}) {
			t.Fatalf("keyword %q = %v, want [%s]", tc.keyword, got, tc.want)
		}
	}
}

func TestSearchJobsOrdersByPriorityLanguageThenSalaryKindThenNewest(t *testing.T) {
	repo := testkit.NewFakeRepository()
	base := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

	seedPublished(t, repo, "t-a", jobSpec{
		title: "A-NoPriority-Fixed", url: "https://jobs.example/a",
		stack:     []domain.ProgrammingLanguage{domain.LanguageTypeScript},
		salary:    mustFixedSalary(t, 500000, "USD", domain.PeriodMonth),
		published: base.Add(48 * time.Hour),
	})
	seedPublished(t, repo, "t-b", jobSpec{
		title: "B-Priority-None", url: "https://jobs.example/b",
		stack:     []domain.ProgrammingLanguage{domain.LanguageGo},
		published: base.Add(72 * time.Hour),
	})
	seedPublished(t, repo, "t-c", jobSpec{
		title: "C-Priority-Fixed-Older", url: "https://jobs.example/c",
		stack:     []domain.ProgrammingLanguage{domain.LanguageJava},
		salary:    mustFixedSalary(t, 500000, "USD", domain.PeriodMonth),
		published: base,
	})
	seedPublished(t, repo, "t-d", jobSpec{
		title: "D-Priority-Fixed-Newer", url: "https://jobs.example/d",
		stack:     []domain.ProgrammingLanguage{domain.LanguageRust},
		salary:    mustFixedSalary(t, 500000, "USD", domain.PeriodMonth),
		published: base.Add(24 * time.Hour),
	})
	seedPublished(t, repo, "t-e", jobSpec{
		title: "E-Priority-Range-Newest", url: "https://jobs.example/e",
		stack:     []domain.ProgrammingLanguage{domain.LanguageKotlin},
		salary:    mustRangeSalary(t, 400000, 600000, "USD", domain.PeriodMonth),
		published: base.Add(96 * time.Hour),
	})

	useCase := app.NewSearchJobs(repo)
	result, err := useCase.Run(t.Context(), app.Query{Page: 1})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	want := []string{
		"D-Priority-Fixed-Newer",
		"C-Priority-Fixed-Older",
		"E-Priority-Range-Newest",
		"B-Priority-None",
		"A-NoPriority-Fixed",
	}
	if got := hitTitles(result); !slices.Equal(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
}

func TestSearchJobsPaginatesTenPerPage(t *testing.T) {
	repo := testkit.NewFakeRepository()
	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	for i := range 15 {
		seedPublished(t, repo, fmt.Sprintf("t-%02d", i), jobSpec{
			title:     fmt.Sprintf("Job-%02d", i),
			url:       fmt.Sprintf("https://jobs.example/%d", i),
			published: base.Add(time.Duration(i) * time.Hour),
		})
	}

	useCase := app.NewSearchJobs(repo)
	page1, err := useCase.Run(t.Context(), app.Query{Page: 1})
	if err != nil {
		t.Fatalf("Run page 1: %v", err)
	}
	if len(page1.Hits) != 10 || page1.Total != 15 || page1.Page != 1 {
		t.Fatalf("page 1 = (%d hits, total %d, page %d)", len(page1.Hits), page1.Total, page1.Page)
	}
	if page1.Hits[0].Job.Title() != "Job-14" || page1.Hits[9].Job.Title() != "Job-05" {
		t.Fatalf("page 1 bounds = [%s .. %s]", page1.Hits[0].Job.Title(), page1.Hits[9].Job.Title())
	}

	page2, err := useCase.Run(t.Context(), app.Query{Page: 2})
	if err != nil {
		t.Fatalf("Run page 2: %v", err)
	}
	if len(page2.Hits) != 5 || page2.Total != 15 || page2.Page != 2 {
		t.Fatalf("page 2 = (%d hits, total %d, page %d)", len(page2.Hits), page2.Total, page2.Page)
	}
	if page2.Hits[0].Job.Title() != "Job-04" || page2.Hits[4].Job.Title() != "Job-00" {
		t.Fatalf("page 2 bounds = [%s .. %s]", page2.Hits[0].Job.Title(), page2.Hits[4].Job.Title())
	}

	page3, err := useCase.Run(t.Context(), app.Query{Page: 3})
	if err != nil {
		t.Fatalf("Run page 3: %v", err)
	}
	if len(page3.Hits) != 0 || page3.Total != 15 || page3.Page != 3 {
		t.Fatalf("page 3 = (%d hits, total %d, page %d)", len(page3.Hits), page3.Total, page3.Page)
	}
}

func TestSearchJobsExcludesGoneAndPendingJobs(t *testing.T) {
	ctx := t.Context()
	repo := testkit.NewFakeRepository()

	openJob := seedPublished(t, repo, "t-open", jobSpec{
		title: "Open", url: "https://jobs.example/open",
	})
	goneJob := seedPublished(t, repo, "t-gone", jobSpec{
		title: "Gone", url: "https://jobs.example/gone",
	})
	if err := repo.MarkGone(ctx, goneJob.Fingerprint(), time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("MarkGone: %v", err)
	}
	pendingJob := buildJob(t, jobSpec{
		title: "Pending", url: "https://jobs.example/pending",
	})
	if err := repo.SaveJob(ctx, pendingJob); err != nil {
		t.Fatalf("SaveJob pending: %v", err)
	}

	useCase := app.NewSearchJobs(repo)
	result, err := useCase.Run(ctx, app.Query{Page: 1})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(result.Hits) != 1 || result.Hits[0].Job.Fingerprint() != openJob.Fingerprint() {
		t.Fatalf("hits = %+v, want only Open", result.Hits)
	}
}

func TestSearchJobsRejectsInvalidQueriesWithTypedError(t *testing.T) {
	useCase := app.NewSearchJobs(testkit.NewFakeRepository())
	brl := mustCurrency(t, "BRL")

	cases := []struct {
		name  string
		query app.Query
		field string
	}{
		{"page zero", app.Query{Page: 0}, "page"},
		{"negative page", app.Query{Page: -1}, "page"},
		{"negative min salary", app.Query{MinSalary: -1, Currency: brl, Period: domain.PeriodMonth, Page: 1}, "minimum_salary"},
		{"min salary without currency", app.Query{MinSalary: 1000, Period: domain.PeriodMonth, Page: 1}, "currency"},
		{"min salary without period", app.Query{MinSalary: 1000, Currency: brl, Page: 1}, "period"},
		{"unknown period", app.Query{Period: domain.Period("week"), Page: 1}, "period"},
		{"unknown area", app.Query{Area: domain.Area("data"), Page: 1}, "area"},
		{"unknown level", app.Query{Level: domain.Level("staff"), Page: 1}, "level"},
		{"unknown work model", app.Query{WorkModel: domain.WorkModel("flex"), Page: 1}, "work_model"},
		{"unknown contract", app.Query{ContractType: domain.ContractType("clt"), Page: 1}, "contract_type"},
		{"unknown language", app.Query{Language: domain.ProgrammingLanguage("Pascal"), Page: 1}, "language"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := useCase.Run(t.Context(), tc.query)
			if !errors.Is(err, app.ErrInvalidQuery) {
				t.Fatalf("Run = %+v, err = %v, want ErrInvalidQuery", got, err)
			}
			var qErr *app.QueryError
			if !errors.As(err, &qErr) {
				t.Fatalf("err = %T, want *app.QueryError", err)
			}
			if qErr.Field != tc.field {
				t.Fatalf("QueryError.Field = %q, want %q", qErr.Field, tc.field)
			}
		})
	}
}

func TestSearchJobsPropagatesContextAndRepositoryErrors(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	repo := testkit.NewFakeRepository()
	useCase := app.NewSearchJobs(repo)

	if got, err := useCase.Run(ctx, app.Query{Page: 1}); !errors.Is(err, context.Canceled) || len(got.Hits) != 0 {
		t.Fatalf("cancelled ctx = (%+v, %v), want context.Canceled", got, err)
	}

	boom := errors.New("storage down")
	repo.FailWith(boom)
	if got, err := useCase.Run(t.Context(), app.Query{Page: 1}); !errors.Is(err, boom) || len(got.Hits) != 0 {
		t.Fatalf("repo = (%+v, %v), want wrapped %v", got, err, boom)
	}
}
