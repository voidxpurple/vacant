package testkit_test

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

func seedSearchJob(
	t *testing.T,
	repo *testkit.FakeRepository,
	threadID string,
	url string,
	mutate func(*domain.JobCandidate),
) domain.Job {
	t.Helper()
	ctx := context.Background()
	base := newJob(t)
	c := domain.JobCandidate{
		Title:          base.Title(),
		Company:        base.Company(),
		SourceName:     base.SourceName(),
		SourceURL:      url,
		ContractType:   base.ContractType(),
		WorkModel:      base.WorkModel(),
		Area:           base.Area(),
		Level:          base.Level(),
		Salary:         base.Salary(),
		Location:       base.Location(),
		Language:       base.Language(),
		StackLanguages: base.StackLanguages(),
		PublishedAt:    base.PublishedAt(),
	}
	if mutate != nil {
		mutate(&c)
	}
	job, err := domain.NewJob(c)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	if err := repo.SaveJob(ctx, job); err != nil {
		t.Fatalf("SaveJob: %v", err)
	}
	if threadID != "" {
		if err := repo.RecordThread(ctx, job.Fingerprint(), threadID); err != nil {
			t.Fatalf("RecordThread: %v", err)
		}
	}
	return job
}

func mustTestCurrency(t *testing.T, code string) domain.Currency {
	t.Helper()
	c, err := domain.NewCurrency(code)
	if err != nil {
		t.Fatalf("NewCurrency(%q): %v", code, err)
	}
	return c
}

func mustTestCountry(t *testing.T, code string) domain.Country {
	t.Helper()
	c, err := domain.NewCountry(code)
	if err != nil {
		t.Fatalf("NewCountry(%q): %v", code, err)
	}
	return c
}

func TestFakeRepositorySearchJobsFiltersAndPaginates(t *testing.T) {
	ctx := context.Background()
	repo := testkit.NewFakeRepository()

	br := mustTestCountry(t, "BR")
	pt := mustTestCountry(t, "PT")
	usd := mustTestCurrency(t, "USD")
	usdAmt, err := domain.NewMoney(500000, usd)
	if err != nil {
		t.Fatalf("NewMoney: %v", err)
	}
	usdSalary, err := domain.NewFixedSalary(usdAmt, domain.PeriodMonth)
	if err != nil {
		t.Fatalf("NewFixedSalary: %v", err)
	}
	latam, err := domain.RegionScope(domain.RegionLatam)
	if err != nil {
		t.Fatalf("RegionScope: %v", err)
	}

	seedSearchJob(t, repo, "t-1", "https://jobs.example/1", func(c *domain.JobCandidate) {
		c.Title = "Senior Go Engineer"
		c.Summary = "Educa" + string(rune(0xe7)) + string(rune(0xe3)) + "o"
		c.StackLanguages = []domain.ProgrammingLanguage{domain.LanguageGo}
		c.Location = domain.RemoteLocation(latam)
		c.Salary = usdSalary
	})
	seedSearchJob(t, repo, "t-2", "https://jobs.example/2", func(c *domain.JobCandidate) {
		c.Title = "Frontend PT"
		c.Area = domain.AreaFrontend
		c.Level = domain.LevelJunior
		c.WorkModel = domain.WorkModelOnsite
		c.ContractType = domain.ContractContractor
		c.Location = domain.CountryLocation(pt)
		c.StackLanguages = []domain.ProgrammingLanguage{domain.LanguageTypeScript}
		c.Salary = domain.Salary{}
	})
	seedSearchJob(t, repo, "t-3", "https://jobs.example/3", func(c *domain.JobCandidate) {
		c.Title = "Worldwide"
		c.Location = domain.RemoteLocation(domain.WorldwideScope())
	})
	gone := seedSearchJob(t, repo, "t-4", "https://jobs.example/4", nil)
	if err := repo.MarkGone(ctx, gone.Fingerprint(), time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("MarkGone: %v", err)
	}
	seedSearchJob(t, repo, "", "https://jobs.example/5", nil)

	res, err := repo.SearchJobs(ctx, app.Query{
		Area:         domain.AreaBackend,
		Level:        domain.LevelSenior,
		WorkModel:    domain.WorkModelRemote,
		ContractType: domain.ContractEmployee,
		Language:     domain.LanguageGo,
		Currency:     usd,
		MinSalary:    400000,
		Period:       domain.PeriodMonth,
		Country:      br,
		Keyword:      "educacao",
		Page:         1,
	})
	if err != nil {
		t.Fatalf("SearchJobs: %v", err)
	}
	if res.Total != 1 || len(res.Hits) != 1 || res.Hits[0].ThreadID != "t-1" {
		t.Fatalf("res = %+v", res)
	}

	missCur, err := repo.SearchJobs(ctx, app.Query{Currency: usd, Page: 1})
	if err != nil {
		t.Fatalf("SearchJobs currency: %v", err)
	}
	if missCur.Total != 1 {
		t.Fatalf("currency total = %d, want 1", missCur.Total)
	}

	ptRes, err := repo.SearchJobs(ctx, app.Query{Country: pt, Page: 1})
	if err != nil {
		t.Fatalf("SearchJobs PT: %v", err)
	}
	if ptRes.Total != 2 {
		t.Fatalf("PT total = %d, want 2 (onsite PT + worldwide)", ptRes.Total)
	}

	emptyPage, err := repo.SearchJobs(ctx, app.Query{Page: 5})
	if err != nil {
		t.Fatalf("SearchJobs empty page: %v", err)
	}
	if len(emptyPage.Hits) != 0 || emptyPage.Page != 5 {
		t.Fatalf("emptyPage = %+v", emptyPage)
	}
}

func TestFakeRepositorySearchJobsOrdersAndChecksErrors(t *testing.T) {
	ctx := context.Background()
	repo := testkit.NewFakeRepository()

	for i := range 12 {
		seedSearchJob(t, repo, fmt.Sprintf("t-%d", i), fmt.Sprintf("https://jobs.example/%d", i), func(c *domain.JobCandidate) {
			c.Title = fmt.Sprintf("Job-%02d", i)
			c.PublishedAt = c.PublishedAt.Add(time.Duration(i) * time.Hour)
			if i%2 == 0 {
				c.StackLanguages = []domain.ProgrammingLanguage{domain.LanguageGo}
			} else {
				c.StackLanguages = []domain.ProgrammingLanguage{domain.LanguagePython}
			}
			if i%3 == 0 {
				c.Salary = domain.Salary{}
			}
		})
	}
	page1, err := repo.SearchJobs(ctx, app.Query{Page: 1})
	if err != nil {
		t.Fatalf("SearchJobs page 1: %v", err)
	}
	if page1.Total != 12 || len(page1.Hits) != 10 {
		t.Fatalf("page1 = (%d hits, total %d)", len(page1.Hits), page1.Total)
	}
	if !slices.Contains(page1.Hits[0].Job.StackLanguages(), domain.LanguageGo) {
		t.Fatalf("first hit = %+v, want priority language first", page1.Hits[0].Job.StackLanguages())
	}

	if got, err := repo.SearchJobs(ctx, app.Query{Page: 0}); !errors.Is(err, app.ErrInvalidQuery) || len(got.Hits) != 0 {
		t.Fatalf("invalid query = (%+v, %v), want ErrInvalidQuery", got, err)
	}

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if got, err := repo.SearchJobs(cancelled, app.Query{Page: 1}); !errors.Is(err, context.Canceled) || len(got.Hits) != 0 {
		t.Fatalf("cancelled = (%+v, %v), want context.Canceled", got, err)
	}

	repo.FailWith(errBoom)
	if got, err := repo.SearchJobs(ctx, app.Query{Page: 1}); !errors.Is(err, errBoom) || len(got.Hits) != 0 {
		t.Fatalf("FailWith = (%+v, %v), want errBoom", got, err)
	}
}
