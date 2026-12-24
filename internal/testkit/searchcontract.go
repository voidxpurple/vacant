package testkit

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"vacant/internal/app"
	"vacant/internal/domain"
)

type searchSeed struct {
	threadID string
	gone     bool
	build    func(tb testing.TB) domain.Job
}

func runSearchContract(t *testing.T, open func(tb testing.TB) RepositoryHarness) {
	t.Helper()
	ctx := context.Background()

	t.Run("search excludes pending and gone jobs and survives reopen", func(t *testing.T) {
		h := open(t)
		openJob := seedSearchFixture(t, h.Repository, "thread-open", false, searchJobCandidate{
			title: "Go Backend", url: "https://jobs.example/open",
			stack: []domain.ProgrammingLanguage{domain.LanguageGo},
		})
		seedSearchFixture(t, h.Repository, "thread-gone", true, searchJobCandidate{
			title: "Go Backend Gone", url: "https://jobs.example/gone",
			stack: []domain.ProgrammingLanguage{domain.LanguageGo},
		})
		seedSearchFixture(t, h.Repository, "", false, searchJobCandidate{
			title: "Go Backend Pending", url: "https://jobs.example/pending",
			stack: []domain.ProgrammingLanguage{domain.LanguageGo},
		})

		query := app.Query{
			Area:     domain.AreaBackend,
			Level:    domain.LevelSenior,
			Language: domain.LanguageGo,
			Keyword:  "go backend",
			Page:     1,
		}
		got, err := h.Repository.SearchJobs(ctx, query)
		mustNil(t, "SearchJobs", err)
		assertSearchHits(t, got, 1, 1, []domain.Fingerprint{openJob.Fingerprint()})

		reopened, err := h.Reopen(t).SearchJobs(ctx, query)
		mustNil(t, "SearchJobs after reopen", err)
		assertSearchHits(t, reopened, 1, 1, []domain.Fingerprint{openJob.Fingerprint()})
	})

	t.Run("search filters each option alone and in pairs matching the fake", func(t *testing.T) {
		h := open(t)
		fake := NewFakeRepository()
		corpus := searchCorpus(t)
		for _, item := range corpus {
			job := item.build(t)
			for _, repo := range []ContractRepository{h.Repository, fake} {
				mustNil(t, "SaveJob", repo.SaveJob(ctx, job))
				if item.threadID != "" {
					mustNil(t, "RecordThread", repo.RecordThread(ctx, job.Fingerprint(), item.threadID))
				}
				if item.gone {
					mustNil(t, "MarkGone", repo.MarkGone(ctx, job.Fingerprint(), time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)))
				}
			}
		}

		allOpen, err := fake.SearchJobs(ctx, app.Query{Page: 1})
		mustNil(t, "FakeRepository SearchJobs all", err)
		if allOpen.Total == 0 {
			t.Fatal("corpus has no open published job")
		}

		filters := singleFilterQueries(t)
		for i, first := range filters {
			wantSingle, err := fake.SearchJobs(ctx, first.query)
			mustNil(t, "fake single "+first.name, err)
			if wantSingle.Total == 0 || wantSingle.Total >= allOpen.Total {
				t.Fatalf("filter %s total = %d (all %d), want strict subset", first.name, wantSingle.Total, allOpen.Total)
			}
			gotSingle, err := h.Repository.SearchJobs(ctx, first.query)
			mustNil(t, "repo single "+first.name, err)
			assertMatchesSearchResult(t, first.name, gotSingle, wantSingle)

			for j := i + 1; j < len(filters); j++ {
				second := filters[j]
				paired, ok := mergeQueries(first.query, second.query)
				if !ok {
					continue
				}
				wantPair, err := fake.SearchJobs(ctx, paired)
				mustNil(t, "fake pair "+first.name+"+"+second.name, err)
				gotPair, err := h.Repository.SearchJobs(ctx, paired)
				mustNil(t, "repo pair "+first.name+"+"+second.name, err)
				assertMatchesSearchResult(t, first.name+"+"+second.name, gotPair, wantPair)
			}
		}
	})

	t.Run("search filters country across onsite, hybrid and remote scopes", func(t *testing.T) {
		h := open(t)
		br := mustContractCountry(t, "BR")
		pt := mustContractCountry(t, "PT")
		ar := mustContractCountry(t, "AR")
		de := mustContractCountry(t, "DE")

		onsiteBR := seedSearchFixture(t, h.Repository, "t-onsite-br", false, searchJobCandidate{
			title: "OnsiteBR", url: "https://jobs.example/c1",
			model: domain.WorkModelOnsite, location: domain.CountryLocation(br),
		})
		hybridBR := seedSearchFixture(t, h.Repository, "t-hybrid-br", false, searchJobCandidate{
			title: "HybridBR", url: "https://jobs.example/c2",
			model: domain.WorkModelHybrid, location: domain.CountryLocation(br),
		})
		onsitePT := seedSearchFixture(t, h.Repository, "t-onsite-pt", false, searchJobCandidate{
			title: "OnsitePT", url: "https://jobs.example/c3",
			model: domain.WorkModelOnsite, location: domain.CountryLocation(pt),
		})
		worldwide := seedSearchFixture(t, h.Repository, "t-world", false, searchJobCandidate{
			title: "Worldwide", url: "https://jobs.example/c4",
			model: domain.WorkModelRemote, location: domain.RemoteLocation(domain.WorldwideScope()),
		})
		latam := seedSearchFixture(t, h.Repository, "t-latam", false, searchJobCandidate{
			title: "Latam", url: "https://jobs.example/c5",
			model: domain.WorkModelRemote, location: mustContractRegionLocation(t, domain.RegionLatam),
		})
		listBRAR := seedSearchFixture(t, h.Repository, "t-list-brar", false, searchJobCandidate{
			title: "ListBRAR", url: "https://jobs.example/c6",
			model: domain.WorkModelRemote, location: mustContractCountriesLocation(t, "BR", "AR"),
		})
		listBRPT := seedSearchFixture(t, h.Repository, "t-list-brpt", false, searchJobCandidate{
			title: "ListBRPT", url: "https://jobs.example/c7",
			model: domain.WorkModelRemote, location: mustContractCountriesLocation(t, "BR", "PT"),
		})

		assertCountry := func(country domain.Country, want ...domain.Job) {
			t.Helper()
			got, err := h.Repository.SearchJobs(ctx, app.Query{Country: country, Page: 1})
			mustNil(t, "SearchJobs country "+country.Code(), err)
			wantFPs := make([]domain.Fingerprint, len(want))
			for i, job := range want {
				wantFPs[i] = job.Fingerprint()
			}
			assertSearchFingerprintSet(t, country.Code(), got, wantFPs)
		}

		assertCountry(br, onsiteBR, hybridBR, worldwide, latam, listBRAR, listBRPT)
		assertCountry(ar, worldwide, latam, listBRAR)
		assertCountry(pt, onsitePT, worldwide, listBRPT)
		assertCountry(de, worldwide)
	})

	t.Run("search filters currency and minimum salary by upper bound and period", func(t *testing.T) {
		h := open(t)
		fixedOK := seedSearchFixture(t, h.Repository, "t-f-ok", false, searchJobCandidate{
			title: "FixedOK", url: "https://jobs.example/s1",
			salary: mustContractFixedSalary(t, 1000000, "BRL", domain.PeriodMonth),
		})
		seedSearchFixture(t, h.Repository, "t-f-low", false, searchJobCandidate{
			title: "FixedLow", url: "https://jobs.example/s2",
			salary: mustContractFixedSalary(t, 900000, "BRL", domain.PeriodMonth),
		})
		rangeOK := seedSearchFixture(t, h.Repository, "t-r-ok", false, searchJobCandidate{
			title: "RangeOK", url: "https://jobs.example/s3",
			salary: mustContractRangeSalary(t, 800000, 1200000, "BRL", domain.PeriodMonth),
		})
		seedSearchFixture(t, h.Repository, "t-r-low", false, searchJobCandidate{
			title: "RangeLow", url: "https://jobs.example/s4",
			salary: mustContractRangeSalary(t, 700000, 999999, "BRL", domain.PeriodMonth),
		})
		usdJob := seedSearchFixture(t, h.Repository, "t-usd", false, searchJobCandidate{
			title: "USD", url: "https://jobs.example/s5",
			salary: mustContractFixedSalary(t, 1000000, "USD", domain.PeriodMonth),
		})
		seedSearchFixture(t, h.Repository, "t-year", false, searchJobCandidate{
			title: "Year", url: "https://jobs.example/s6",
			salary: mustContractFixedSalary(t, 12000000, "BRL", domain.PeriodYear),
		})
		seedSearchFixture(t, h.Repository, "t-year-range", false, searchJobCandidate{
			title: "YearRange", url: "https://jobs.example/s8",
			salary: mustContractRangeSalary(t, 10000000, 15000000, "BRL", domain.PeriodYear),
		})
		seedSearchFixture(t, h.Repository, "t-none", false, searchJobCandidate{
			title: "None", url: "https://jobs.example/s7",
		})

		minResult, err := h.Repository.SearchJobs(ctx, app.Query{
			Currency:  mustContractCurrency(t, "BRL"),
			MinSalary: 1000000,
			Period:    domain.PeriodMonth,
			Page:      1,
		})
		mustNil(t, "SearchJobs min salary", err)
		assertSearchHits(t, minResult, 2, 1, []domain.Fingerprint{fixedOK.Fingerprint(), rangeOK.Fingerprint()})

		usdResult, err := h.Repository.SearchJobs(ctx, app.Query{
			Currency: mustContractCurrency(t, "USD"),
			Page:     1,
		})
		mustNil(t, "SearchJobs currency only", err)
		assertSearchHits(t, usdResult, 1, 1, []domain.Fingerprint{usdJob.Fingerprint()})
	})

	t.Run("search keyword matches title, company and summary ignoring case and accents", func(t *testing.T) {
		h := open(t)
		inTitle := seedSearchFixture(t, h.Repository, "t-k1", false, searchJobCandidate{
			title:   "Programa" + string(rune(0xe7)) + string(rune(0xe3)) + "o em Go",
			company: "Alpha",
			summary: "Remote systems",
			url:     "https://jobs.example/k1",
		})
		inTitleUpper := seedSearchFixture(t, h.Repository, "t-k2", false, searchJobCandidate{
			title:   "PROGRAMA" + string(rune(0xc7)) + string(rune(0xc3)) + "O JAVA",
			company: "Beta",
			summary: "Platform",
			url:     "https://jobs.example/k2",
		})
		inCompany := seedSearchFixture(t, h.Repository, "t-k3", false, searchJobCandidate{
			title:   "Backend Engineer",
			company: "S" + string(rune(0xe3)) + "o Paulo Tech",
			summary: "Cloud",
			url:     "https://jobs.example/k3",
		})
		inSummary := seedSearchFixture(t, h.Repository, "t-k4", false, searchJobCandidate{
			title:   "Data Engineer",
			company: "Gamma",
			summary: "Educa" + string(rune(0xe7)) + string(rune(0xe3)) + "o e 100% remoto_seguro",
			url:     "https://jobs.example/k4",
		})
		plainTitle := seedSearchFixture(t, h.Repository, "t-k5", false, searchJobCandidate{
			title:   "Uber Engineering",
			company: "Delta",
			summary: "Mobile",
			url:     "https://jobs.example/k5",
		})

		cases := []struct {
			name    string
			keyword string
			want    []domain.Fingerprint
		}{
			{"uppercase unaccented matches lower and upper accented", "PROGRAMACAO", []domain.Fingerprint{inTitle.Fingerprint(), inTitleUpper.Fingerprint()}},
			{"accented query matches accented and unaccented", "programa" + string(rune(0xe7)) + string(rune(0xe3)) + "o", []domain.Fingerprint{inTitle.Fingerprint(), inTitleUpper.Fingerprint()}},
			{"company ignores accents and case", "sao paulo", []domain.Fingerprint{inCompany.Fingerprint()}},
			{"summary ignores accents and case", "EDUCACAO", []domain.Fingerprint{inSummary.Fingerprint()}},
			{"literal percent and underscore are not wildcards", "100% remoto_seguro", []domain.Fingerprint{inSummary.Fingerprint()}},
			{"umlaut matches ascii", string(rune(0xdc)) + "BER", []domain.Fingerprint{plainTitle.Fingerprint()}},
			{"whitespace keyword matches all", "   ", []domain.Fingerprint{
				inTitle.Fingerprint(), inTitleUpper.Fingerprint(), inCompany.Fingerprint(), inSummary.Fingerprint(), plainTitle.Fingerprint(),
			}},
			{"absent keyword returns none", "nonexistent", nil},
		}
		for _, tc := range cases {
			got, err := h.Repository.SearchJobs(ctx, app.Query{Keyword: tc.keyword, Page: 1})
			mustNil(t, "SearchJobs "+tc.name, err)
			assertSearchFingerprintSet(t, tc.name, got, tc.want)
		}
	})

	t.Run("search orders by priority language, missing fields, salary kind and newest", func(t *testing.T) {
		h := open(t)
		base := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

		noPriorityFixed := seedSearchFixture(t, h.Repository, "t-o1", false, searchJobCandidate{
			title: "NoPriorityFixed", url: "https://jobs.example/o1",
			stack:     []domain.ProgrammingLanguage{domain.LanguageTypeScript},
			salary:    mustContractFixedSalary(t, 500000, "USD", domain.PeriodMonth),
			published: base.Add(48 * time.Hour),
		})
		noPriorityRange := seedSearchFixture(t, h.Repository, "t-o2", false, searchJobCandidate{
			title: "NoPriorityRange", url: "https://jobs.example/o2",
			stack:     []domain.ProgrammingLanguage{domain.LanguagePython},
			salary:    mustContractRangeSalary(t, 400000, 600000, "USD", domain.PeriodMonth),
			published: base.Add(72 * time.Hour),
		})
		noPriorityNone := seedSearchFixture(t, h.Repository, "t-o3", false, searchJobCandidate{
			title: "NoPriorityNone", url: "https://jobs.example/o3",
			stack:     []domain.ProgrammingLanguage{domain.LanguagePHP},
			published: base.Add(96 * time.Hour),
		})
		priorityNone := seedSearchFixture(t, h.Repository, "t-o4", false, searchJobCandidate{
			title: "PriorityNone", url: "https://jobs.example/o4",
			stack:     []domain.ProgrammingLanguage{domain.LanguageGo},
			published: base.Add(72 * time.Hour),
		})
		priorityFixedOlder := seedSearchFixture(t, h.Repository, "t-o5", false, searchJobCandidate{
			title: "PriorityFixedOlder", url: "https://jobs.example/o5",
			stack:     []domain.ProgrammingLanguage{domain.LanguageJava},
			salary:    mustContractFixedSalary(t, 500000, "USD", domain.PeriodMonth),
			published: base,
		})
		priorityFixedNewer := seedSearchFixture(t, h.Repository, "t-o6", false, searchJobCandidate{
			title: "PriorityFixedNewer", url: "https://jobs.example/o6",
			stack:     []domain.ProgrammingLanguage{domain.LanguageRust},
			salary:    mustContractFixedSalary(t, 500000, "USD", domain.PeriodMonth),
			published: base.Add(24 * time.Hour),
		})
		priorityRange := seedSearchFixture(t, h.Repository, "t-o7", false, searchJobCandidate{
			title: "PriorityRange", url: "https://jobs.example/o7",
			stack:     []domain.ProgrammingLanguage{domain.LanguageKotlin},
			salary:    mustContractRangeSalary(t, 400000, 600000, "USD", domain.PeriodMonth),
			published: base.Add(96 * time.Hour),
		})
		priorityFixedMissingLevel := seedSearchFixture(t, h.Repository, "t-o8", false, searchJobCandidate{
			title: "PriorityFixedMissingLevel", url: "https://jobs.example/o8",
			omitLevel: true,
			stack:     []domain.ProgrammingLanguage{domain.LanguageGo},
			salary:    mustContractFixedSalary(t, 500000, "USD", domain.PeriodMonth),
			published: base.Add(120 * time.Hour),
		})
		priorityFixedMissingTwo := seedSearchFixture(t, h.Repository, "t-o9", false, searchJobCandidate{
			title: "PriorityFixedMissingTwo", url: "https://jobs.example/o9",
			omitLevel:    true,
			omitContract: true,
			stack:        []domain.ProgrammingLanguage{domain.LanguageGo},
			salary:       mustContractFixedSalary(t, 500000, "USD", domain.PeriodMonth),
			published:    base.Add(144 * time.Hour),
		})

		got, err := h.Repository.SearchJobs(ctx, app.Query{Page: 1})
		mustNil(t, "SearchJobs order", err)
		want := []domain.Fingerprint{
			priorityFixedNewer.Fingerprint(),
			priorityFixedOlder.Fingerprint(),
			priorityRange.Fingerprint(),
			priorityFixedMissingLevel.Fingerprint(),
			priorityNone.Fingerprint(),
			priorityFixedMissingTwo.Fingerprint(),
			noPriorityFixed.Fingerprint(),
			noPriorityRange.Fingerprint(),
			noPriorityNone.Fingerprint(),
		}
		assertSearchHits(t, got, len(want), 1, want)
	})

	t.Run("search paginates ten per page and reports total past last page", func(t *testing.T) {
		h := open(t)
		base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
		created := make([]domain.Job, 15)
		for i := range 15 {
			created[i] = seedSearchFixture(t, h.Repository, fmt.Sprintf("t-p-%02d", i), false, searchJobCandidate{
				title:     fmt.Sprintf("Job-%02d", i),
				url:       fmt.Sprintf("https://jobs.example/p/%d", i),
				published: base.Add(time.Duration(i) * time.Hour),
			})
		}

		page1Want := make([]domain.Fingerprint, 10)
		for i := range 10 {
			page1Want[i] = created[14-i].Fingerprint()
		}
		page1, err := h.Repository.SearchJobs(ctx, app.Query{Page: 1})
		mustNil(t, "SearchJobs page 1", err)
		assertSearchHits(t, page1, 15, 1, page1Want)

		page2Want := make([]domain.Fingerprint, 5)
		for i := range 5 {
			page2Want[i] = created[4-i].Fingerprint()
		}
		page2, err := h.Repository.SearchJobs(ctx, app.Query{Page: 2})
		mustNil(t, "SearchJobs page 2", err)
		assertSearchHits(t, page2, 15, 2, page2Want)

		page3, err := h.Repository.SearchJobs(ctx, app.Query{Page: 3})
		mustNil(t, "SearchJobs page 3", err)
		assertSearchHits(t, page3, 15, 3, nil)
	})

	t.Run("search checks cancelled context and invalid query", func(t *testing.T) {
		h := open(t)
		cancelled, cancel := context.WithCancel(ctx)
		cancel()
		if got, err := h.Repository.SearchJobs(cancelled, app.Query{Page: 1}); !errors.Is(err, context.Canceled) || len(got.Hits) != 0 {
			t.Fatalf("cancelled = (%+v, %v), want context.Canceled", got, err)
		}
		if got, err := h.Repository.SearchJobs(ctx, app.Query{Page: 0}); !errors.Is(err, app.ErrInvalidQuery) || len(got.Hits) != 0 {
			t.Fatalf("invalid query = (%+v, %v), want ErrInvalidQuery", got, err)
		}
	})
}

type searchJobCandidate struct {
	title        string
	company      string
	summary      string
	applyLink    string
	url          string
	area         domain.Area
	level        domain.Level
	model        domain.WorkModel
	contract     domain.ContractType
	location     domain.Location
	omitLevel    bool
	omitModel    bool
	omitContract bool
	omitLocation bool
	salary       domain.Salary
	stack        []domain.ProgrammingLanguage
	language     string
	published    time.Time
}

func buildSearchJob(tb testing.TB, spec searchJobCandidate) domain.Job {
	tb.Helper()
	if spec.title == "" {
		spec.title = "Software Engineer"
	}
	if spec.company == "" {
		spec.company = "Acme"
	}
	if spec.area == "" {
		spec.area = domain.AreaBackend
	}
	if spec.level == "" && !spec.omitLevel {
		spec.level = domain.LevelSenior
	}
	if spec.model == "" && !spec.omitModel {
		spec.model = domain.WorkModelRemote
	}
	if spec.contract == "" && !spec.omitContract {
		spec.contract = domain.ContractEmployee
	}
	if spec.location.IsZero() && !spec.omitLocation {
		spec.location = domain.RemoteLocation(domain.WorldwideScope())
	}
	if spec.published.IsZero() {
		spec.published = time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	}
	if spec.language == "" {
		spec.language = "en"
	}
	lang, err := domain.NewContentLanguage(spec.language)
	if err != nil {
		tb.Fatalf("NewContentLanguage(%q): %v", spec.language, err)
	}
	job, err := domain.NewJob(domain.JobCandidate{
		Title:          spec.title,
		Company:        spec.company,
		SourceName:     "fixture",
		SourceURL:      spec.url,
		ApplyLink:      spec.applyLink,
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
		tb.Fatalf("NewJob(%q): %v", spec.title, err)
	}
	return job
}

func seedSearchFixture(
	tb testing.TB, repo ContractRepository, threadID string, gone bool, spec searchJobCandidate,
) domain.Job {
	tb.Helper()
	ctx := context.Background()
	job := buildSearchJob(tb, spec)
	mustNil(tb, "SaveJob", repo.SaveJob(ctx, job))
	if threadID != "" {
		mustNil(tb, "RecordThread", repo.RecordThread(ctx, job.Fingerprint(), threadID))
	}
	if gone {
		mustNil(tb, "MarkGone", repo.MarkGone(ctx, job.Fingerprint(), time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)))
	}
	return job
}

func mustContractCurrency(tb testing.TB, code string) domain.Currency {
	tb.Helper()
	c, err := domain.NewCurrency(code)
	if err != nil {
		tb.Fatalf("NewCurrency(%q): %v", code, err)
	}
	return c
}

func mustContractCountry(tb testing.TB, code string) domain.Country {
	tb.Helper()
	c, err := domain.NewCountry(code)
	if err != nil {
		tb.Fatalf("NewCountry(%q): %v", code, err)
	}
	return c
}

func mustContractFixedSalary(tb testing.TB, amount int64, currency string, period domain.Period) domain.Salary {
	tb.Helper()
	m, err := domain.NewMoney(amount, mustContractCurrency(tb, currency))
	if err != nil {
		tb.Fatalf("NewMoney: %v", err)
	}
	s, err := domain.NewFixedSalary(m, period)
	if err != nil {
		tb.Fatalf("NewFixedSalary: %v", err)
	}
	return s
}

func mustContractRangeSalary(tb testing.TB, low, high int64, currency string, period domain.Period) domain.Salary {
	tb.Helper()
	cur := mustContractCurrency(tb, currency)
	minMoney, err := domain.NewMoney(low, cur)
	if err != nil {
		tb.Fatalf("NewMoney min: %v", err)
	}
	maxMoney, err := domain.NewMoney(high, cur)
	if err != nil {
		tb.Fatalf("NewMoney max: %v", err)
	}
	s, err := domain.NewSalary(minMoney, maxMoney, period)
	if err != nil {
		tb.Fatalf("NewSalary: %v", err)
	}
	return s
}

func mustContractCountriesLocation(tb testing.TB, codes ...string) domain.Location {
	tb.Helper()
	countries := make([]domain.Country, len(codes))
	for i, code := range codes {
		countries[i] = mustContractCountry(tb, code)
	}
	scope, err := domain.CountriesScope(countries...)
	if err != nil {
		tb.Fatalf("CountriesScope: %v", err)
	}
	return domain.RemoteLocation(scope)
}

func mustContractRegionLocation(tb testing.TB, region domain.Region) domain.Location {
	tb.Helper()
	scope, err := domain.RegionScope(region)
	if err != nil {
		tb.Fatalf("RegionScope: %v", err)
	}
	return domain.RemoteLocation(scope)
}

func searchCorpus(tb testing.TB) []searchSeed {
	tb.Helper()
	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	br := mustContractCountry(tb, "BR")
	pt := mustContractCountry(tb, "PT")

	specs := []struct {
		threadID string
		gone     bool
		spec     searchJobCandidate
	}{
		{"th-01", false, searchJobCandidate{
			title: "Go Backend Brazil", company: "S" + string(rune(0xe3)) + "o Paulo Labs",
			summary: "API em Go", applyLink: "https://jobs.example/apply/1",
			url: "https://jobs.example/m/1", area: domain.AreaBackend, level: domain.LevelSenior,
			model: domain.WorkModelOnsite, contract: domain.ContractEmployee,
			location: domain.CountryLocation(br),
			salary:   mustContractFixedSalary(tb, 1200000, "BRL", domain.PeriodMonth),
			stack:    []domain.ProgrammingLanguage{domain.LanguageGo, domain.LanguageSQL},
			language: "pt-BR", published: base.Add(1 * time.Hour),
		}},
		{"th-02", false, searchJobCandidate{
			title: "Hybrid Rust Engineer", company: "Alpha Systems",
			summary: "Low latency", url: "https://jobs.example/m/2",
			area: domain.AreaBackend, level: domain.LevelMid,
			model: domain.WorkModelHybrid, contract: domain.ContractContractor,
			location:  domain.CountryLocation(br),
			salary:    mustContractRangeSalary(tb, 900000, 1400000, "BRL", domain.PeriodMonth),
			stack:     []domain.ProgrammingLanguage{domain.LanguageRust},
			published: base.Add(2 * time.Hour),
		}},
		{"th-03", false, searchJobCandidate{
			title: "Remote Latam Python", company: "Beta",
			summary: "Educa" + string(rune(0xe7)) + string(rune(0xe3)) + "o online",
			url:     "https://jobs.example/m/3", area: domain.AreaBackend, level: domain.LevelSenior,
			model: domain.WorkModelRemote, contract: domain.ContractEmployee,
			location:  mustContractRegionLocation(tb, domain.RegionLatam),
			salary:    mustContractRangeSalary(tb, 400000, 600000, "USD", domain.PeriodMonth),
			stack:     []domain.ProgrammingLanguage{domain.LanguagePython},
			published: base.Add(3 * time.Hour),
		}},
		{"th-04", false, searchJobCandidate{
			title: "Frontend TypeScript PT", company: "Gamma",
			summary: "Design system", url: "https://jobs.example/m/4",
			area: domain.AreaFrontend, level: domain.LevelJunior,
			model: domain.WorkModelOnsite, contract: domain.ContractContractor,
			location:  domain.CountryLocation(pt),
			salary:    mustContractFixedSalary(tb, 500000, "USD", domain.PeriodMonth),
			stack:     []domain.ProgrammingLanguage{domain.LanguageTypeScript},
			published: base.Add(4 * time.Hour),
		}},
		{"th-05", false, searchJobCandidate{
			title: "Worldwide Go Fullstack", company: "Delta",
			summary: "Distributed systems", url: "https://jobs.example/m/5",
			area: domain.AreaFullstack, level: domain.LevelSenior,
			model: domain.WorkModelRemote, contract: domain.ContractEmployee,
			location:  domain.RemoteLocation(domain.WorldwideScope()),
			stack:     []domain.ProgrammingLanguage{domain.LanguageGo, domain.LanguageTypeScript},
			published: base.Add(5 * time.Hour),
		}},
		{"th-06", false, searchJobCandidate{
			title: "Mercosur Mobile", company: "Epsilon",
			summary: "Mobile apps", url: "https://jobs.example/m/6",
			area: domain.AreaMobile, level: domain.LevelMid,
			model: domain.WorkModelRemote, contract: domain.ContractContractor,
			location:  mustContractCountriesLocation(tb, "BR", "AR"),
			salary:    mustContractFixedSalary(tb, 1000000, "BRL", domain.PeriodMonth),
			stack:     []domain.ProgrammingLanguage{domain.LanguageKotlin},
			published: base.Add(6 * time.Hour),
		}},
		{"th-07", false, searchJobCandidate{
			title: "Programa" + string(rune(0xe7)) + string(rune(0xe3)) + "o Java", company: "Zeta",
			summary: "Microservices", url: "https://jobs.example/m/7",
			area: domain.AreaBackend, level: domain.LevelSenior,
			model: domain.WorkModelRemote, contract: domain.ContractEmployee,
			location:  mustContractCountriesLocation(tb, "BR", "PT"),
			salary:    mustContractFixedSalary(tb, 12000000, "BRL", domain.PeriodYear),
			stack:     []domain.ProgrammingLanguage{domain.LanguageJava},
			published: base.Add(7 * time.Hour),
		}},
		{"th-08", false, searchJobCandidate{
			title: "Internship Backend", company: "Eta",
			summary: "Learn Go", url: "https://jobs.example/m/8",
			area: domain.AreaBackend, level: domain.LevelIntern,
			model: domain.WorkModelOnsite, contract: domain.ContractInternship,
			location:  domain.CountryLocation(br),
			salary:    mustContractFixedSalary(tb, 300000, "BRL", domain.PeriodMonth),
			stack:     []domain.ProgrammingLanguage{domain.LanguageGo},
			published: base.Add(8 * time.Hour),
		}},
		{"th-09", true, searchJobCandidate{
			title: "Gone Go Backend", company: "Alpha",
			summary: "Should stay hidden", url: "https://jobs.example/m/9",
			area: domain.AreaBackend, level: domain.LevelSenior,
			model: domain.WorkModelRemote, contract: domain.ContractEmployee,
			location:  domain.RemoteLocation(domain.WorldwideScope()),
			salary:    mustContractFixedSalary(tb, 1500000, "BRL", domain.PeriodMonth),
			stack:     []domain.ProgrammingLanguage{domain.LanguageGo},
			published: base.Add(9 * time.Hour),
		}},
		{"", false, searchJobCandidate{
			title: "Pending Go Backend", company: "Alpha",
			summary: "Not published yet", url: "https://jobs.example/m/10",
			area: domain.AreaBackend, level: domain.LevelSenior,
			model: domain.WorkModelRemote, contract: domain.ContractEmployee,
			location:  domain.RemoteLocation(domain.WorldwideScope()),
			salary:    mustContractFixedSalary(tb, 1500000, "BRL", domain.PeriodMonth),
			stack:     []domain.ProgrammingLanguage{domain.LanguageGo},
			published: base.Add(10 * time.Hour),
		}},
	}

	out := make([]searchSeed, len(specs))
	for i, item := range specs {
		spec := item.spec
		out[i] = searchSeed{
			threadID: item.threadID,
			gone:     item.gone,
			build: func(tb testing.TB) domain.Job {
				return buildSearchJob(tb, spec)
			},
		}
	}
	return out
}

type namedQuery struct {
	name  string
	query app.Query
}

func singleFilterQueries(tb testing.TB) []namedQuery {
	tb.Helper()
	brl := mustContractCurrency(tb, "BRL")
	br := mustContractCountry(tb, "BR")
	return []namedQuery{
		{"area", app.Query{Area: domain.AreaBackend, Page: 1}},
		{"level", app.Query{Level: domain.LevelSenior, Page: 1}},
		{"work_model", app.Query{WorkModel: domain.WorkModelRemote, Page: 1}},
		{"contract_type", app.Query{ContractType: domain.ContractEmployee, Page: 1}},
		{"language", app.Query{Language: domain.LanguageGo, Page: 1}},
		{"currency", app.Query{Currency: brl, Page: 1}},
		{"country", app.Query{Country: br, Page: 1}},
		{"min_salary", app.Query{Currency: brl, MinSalary: 1000000, Period: domain.PeriodMonth, Page: 1}},
		{"keyword", app.Query{Keyword: "programacao", Page: 1}},
	}
}

func mergeQueries(a, b app.Query) (app.Query, bool) {
	if a.MinSalary > 0 && b.Currency != (domain.Currency{}) && b.Currency != a.Currency {
		return app.Query{}, false
	}
	if b.MinSalary > 0 && a.Currency != (domain.Currency{}) && a.Currency != b.Currency {
		return app.Query{}, false
	}
	out := a
	if b.Area != "" {
		out.Area = b.Area
	}
	if b.Level != "" {
		out.Level = b.Level
	}
	if b.WorkModel != "" {
		out.WorkModel = b.WorkModel
	}
	if b.ContractType != "" {
		out.ContractType = b.ContractType
	}
	if b.Language != "" {
		out.Language = b.Language
	}
	if b.Currency != (domain.Currency{}) {
		out.Currency = b.Currency
	}
	if b.Country != (domain.Country{}) {
		out.Country = b.Country
	}
	if b.MinSalary > 0 {
		out.MinSalary = b.MinSalary
		out.Period = b.Period
	}
	if b.Keyword != "" {
		out.Keyword = b.Keyword
	}
	out.Page = 1
	return out, true
}

func assertSearchHits(tb testing.TB, got app.SearchResult, wantTotal, wantPage int, wantOrder []domain.Fingerprint) {
	tb.Helper()
	if got.Total != wantTotal || got.Page != wantPage || len(got.Hits) != len(wantOrder) {
		tb.Fatalf("result = (hits %d, total %d, page %d), want (%d, %d, %d)",
			len(got.Hits), got.Total, got.Page, len(wantOrder), wantTotal, wantPage)
	}
	for i, wantFP := range wantOrder {
		if got.Hits[i].Job.Fingerprint() != wantFP {
			tb.Fatalf("hit[%d] fingerprint = %s, want %s", i, got.Hits[i].Job.Fingerprint(), wantFP)
		}
		if got.Hits[i].ThreadID == "" {
			tb.Fatalf("hit[%d] has empty thread id", i)
		}
	}
}

func assertSearchFingerprintSet(tb testing.TB, label string, got app.SearchResult, want []domain.Fingerprint) {
	tb.Helper()
	if got.Total != len(want) || len(got.Hits) != len(want) {
		tb.Fatalf("%s: result = (%d hits, total %d), want %d", label, len(got.Hits), got.Total, len(want))
	}
	gotFPs := make([]domain.Fingerprint, len(got.Hits))
	for i, hit := range got.Hits {
		gotFPs[i] = hit.Job.Fingerprint()
	}
	slices.Sort(gotFPs)
	sortedWant := slices.Clone(want)
	slices.Sort(sortedWant)
	if !slices.Equal(gotFPs, sortedWant) {
		tb.Fatalf("%s: fingerprints = %v, want %v", label, gotFPs, sortedWant)
	}
}

func assertMatchesSearchResult(tb testing.TB, label string, got, want app.SearchResult) {
	tb.Helper()
	if got.Total != want.Total || got.Page != want.Page || len(got.Hits) != len(want.Hits) {
		tb.Fatalf("%s: got (hits %d, total %d, page %d), want (%d, %d, %d)",
			label, len(got.Hits), got.Total, got.Page, len(want.Hits), want.Total, want.Page)
	}
	for i := range want.Hits {
		assertEqualSearchHit(tb, fmt.Sprintf("%s[%d]", label, i), got.Hits[i], want.Hits[i])
	}
}

func assertEqualSearchHit(tb testing.TB, label string, got, want app.SearchHit) {
	tb.Helper()
	if got.ThreadID != want.ThreadID {
		tb.Fatalf("%s: thread id = %q, want %q", label, got.ThreadID, want.ThreadID)
	}
	gj, wj := got.Job, want.Job
	if gj.Fingerprint() != wj.Fingerprint() ||
		gj.Title() != wj.Title() ||
		gj.Company() != wj.Company() ||
		gj.SourceName() != wj.SourceName() ||
		gj.SourceURL() != wj.SourceURL() ||
		gj.ApplyLink() != wj.ApplyLink() ||
		gj.Summary() != wj.Summary() ||
		gj.ContractType() != wj.ContractType() ||
		gj.WorkModel() != wj.WorkModel() ||
		gj.Area() != wj.Area() ||
		gj.Level() != wj.Level() ||
		gj.Salary() != wj.Salary() ||
		gj.Language() != wj.Language() ||
		!gj.PublishedAt().Equal(wj.PublishedAt()) ||
		!slices.Equal(gj.StackLanguages(), wj.StackLanguages()) {
		tb.Fatalf("%s: job = %+v, want %+v", label, gj, wj)
	}
	assertEqualLocation(tb, label, gj.Location(), wj.Location())
}

func assertEqualLocation(tb testing.TB, label string, got, want domain.Location) {
	tb.Helper()
	gc, gHasCountry := got.Country()
	wc, wHasCountry := want.Country()
	if gHasCountry != wHasCountry || gc != wc {
		tb.Fatalf("%s: country = (%v, %v), want (%v, %v)", label, gc, gHasCountry, wc, wHasCountry)
	}
	gs, gHasScope := got.Scope()
	ws, wHasScope := want.Scope()
	if gHasScope != wHasScope || gs.Kind() != ws.Kind() || gs.Region() != ws.Region() {
		tb.Fatalf("%s: scope = (%+v, %v), want (%+v, %v)", label, gs, gHasScope, ws, wHasScope)
	}
	gotCodes := countryCodeSet(gs.Countries())
	wantCodes := countryCodeSet(ws.Countries())
	if !slices.Equal(gotCodes, wantCodes) {
		tb.Fatalf("%s: scope countries = %v, want %v", label, gotCodes, wantCodes)
	}
}

func countryCodeSet(countries []domain.Country) []string {
	codes := make([]string, len(countries))
	for i, c := range countries {
		codes[i] = c.Code()
	}
	slices.Sort(codes)
	return codes
}
