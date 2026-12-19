package testkit

import (
	"context"
	"testing"
	"time"

	"vacant/internal/app"
	"vacant/internal/domain"
)

type RepositoryHarness struct {
	Repository app.JobRepository
	Clock      *FakeClock
	Rejections func(tb testing.TB) []StoredRejection
	Reopen     func(tb testing.TB) app.JobRepository
}

func ContractJob(tb testing.TB, title, sourceURL string) domain.Job {
	tb.Helper()
	brl, err := domain.NewCurrency("BRL")
	if err != nil {
		tb.Fatalf("NewCurrency: %v", err)
	}
	lower, err := domain.NewMoney(800000, brl)
	if err != nil {
		tb.Fatalf("NewMoney: %v", err)
	}
	upper, err := domain.NewMoney(1000000, brl)
	if err != nil {
		tb.Fatalf("NewMoney: %v", err)
	}
	salary, err := domain.NewSalary(lower, upper, domain.PeriodMonth)
	if err != nil {
		tb.Fatalf("NewSalary: %v", err)
	}
	country, err := domain.NewCountry("BR")
	if err != nil {
		tb.Fatalf("NewCountry: %v", err)
	}
	scope, err := domain.CountriesScope(country)
	if err != nil {
		tb.Fatalf("CountriesScope: %v", err)
	}
	language, err := domain.NewContentLanguage("pt-BR")
	if err != nil {
		tb.Fatalf("NewContentLanguage: %v", err)
	}
	job, err := domain.NewJob(domain.JobCandidate{
		Title:          title,
		Company:        "Acme",
		SourceName:     "fixture",
		SourceURL:      sourceURL,
		ContractType:   domain.ContractEmployee,
		WorkModel:      domain.WorkModelRemote,
		Area:           domain.AreaBackend,
		Level:          domain.LevelSenior,
		Salary:         salary,
		Location:       domain.RemoteLocation(scope),
		Language:       language,
		StackLanguages: []domain.ProgrammingLanguage{domain.ProgrammingLanguages()[0]},
		PublishedAt:    time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC),
	})
	if err != nil {
		tb.Fatalf("NewJob: %v", err)
	}
	return job
}

func RunJobRepositoryContract(t *testing.T, open func(tb testing.TB) RepositoryHarness) {
	t.Helper()
	ctx := context.Background()

	t.Run("a saved pending job survives a reopen and is not published", func(t *testing.T) {
		h := open(t)
		job := ContractJob(t, "Backend Developer", "https://jobs.example/1")
		mustNil(t, "SaveJob", h.Repository.SaveJob(ctx, job))
		assertPublished(t, h.Reopen(t), job.Fingerprint(), false)
	})

	t.Run("a recorded thread makes the job published after a reopen", func(t *testing.T) {
		h := open(t)
		job := ContractJob(t, "Backend Developer", "https://jobs.example/1")
		mustNil(t, "SaveJob", h.Repository.SaveJob(ctx, job))
		assertPublished(t, h.Repository, job.Fingerprint(), false)
		mustNil(t, "RecordThread", h.Repository.RecordThread(ctx, job.Fingerprint(), "thread-1"))
		assertPublished(t, h.Repository, job.Fingerprint(), true)
		assertPublished(t, h.Reopen(t), job.Fingerprint(), true)
	})

	t.Run("an unknown fingerprint is not published", func(t *testing.T) {
		h := open(t)
		job := ContractJob(t, "Backend Developer", "https://jobs.example/1")
		assertPublished(t, h.Repository, job.Fingerprint(), false)
	})

	t.Run("a second job with the same fingerprint is a duplicate", func(t *testing.T) {
		h := open(t)
		first := ContractJob(t, "Backend Developer", "https://jobs.example/1")
		second := ContractJob(t, "Backend Developer", "https://jobs.example/1")
		mustNil(t, "SaveJob", h.Repository.SaveJob(ctx, first))
		mustNil(t, "RecordThread", h.Repository.RecordThread(ctx, first.Fingerprint(), "thread-1"))
		assertPublished(t, h.Repository, second.Fingerprint(), true)
	})

	t.Run("the same pending job saved twice changes nothing", func(t *testing.T) {
		h := open(t)
		job := ContractJob(t, "Backend Developer", "https://jobs.example/1")
		mustNil(t, "first SaveJob", h.Repository.SaveJob(ctx, job))
		mustNil(t, "second SaveJob", h.Repository.SaveJob(ctx, job))
		assertPublished(t, h.Repository, job.Fingerprint(), false)
		mustNil(t, "RecordThread", h.Repository.RecordThread(ctx, job.Fingerprint(), "thread-1"))
		mustNil(t, "SaveJob of a published job", h.Repository.SaveJob(ctx, job))
		assertPublished(t, h.Repository, job.Fingerprint(), true)
	})

	t.Run("a rejection stores its source and reason", func(t *testing.T) {
		h := open(t)
		raw := app.RawJob{SourceName: "fixture", SourceURL: "https://jobs.example/2"}
		mustNil(t, "SaveRejection", h.Repository.SaveRejection(ctx, raw, domain.ReasonLanguageBanned))
		got := h.Rejections(t)
		if len(got) != 1 {
			t.Fatalf("rejections = %v, want one", got)
		}
		if got[0].Raw.SourceName != "fixture" || got[0].Raw.SourceURL != raw.SourceURL ||
			got[0].Reason != domain.ReasonLanguageBanned {
			t.Fatalf("rejection = %+v", got[0])
		}
	})

	t.Run("the same rejection updates its time and another reason adds a row", func(t *testing.T) {
		h := open(t)
		raw := app.RawJob{SourceName: "fixture", SourceURL: "https://jobs.example/2"}
		first := h.Clock.Now()
		mustNil(t, "first SaveRejection", h.Repository.SaveRejection(ctx, raw, domain.ReasonLanguageBanned))
		h.Clock.Advance(time.Hour)
		mustNil(t, "second SaveRejection", h.Repository.SaveRejection(ctx, raw, domain.ReasonLanguageBanned))
		got := h.Rejections(t)
		if len(got) != 1 {
			t.Fatalf("rejections = %v, want one row", got)
		}
		if want := first.Add(time.Hour); !got[0].At.Equal(want) {
			t.Fatalf("rejection time = %v, want %v", got[0].At, want)
		}
		mustNil(t, "third SaveRejection", h.Repository.SaveRejection(ctx, raw, domain.ReasonTitleMissing))
		if got := h.Rejections(t); len(got) != 2 {
			t.Fatalf("rejections = %v, want two rows", got)
		}
	})
}

func mustNil(tb testing.TB, what string, err error) {
	tb.Helper()
	if err != nil {
		tb.Fatalf("%s: %v", what, err)
	}
}

func assertPublished(tb testing.TB, repo app.JobRepository, fp domain.Fingerprint, want bool) {
	tb.Helper()
	got, err := repo.IsPublished(context.Background(), fp)
	if err != nil {
		tb.Fatalf("IsPublished: %v", err)
	}
	if got != want {
		tb.Fatalf("IsPublished = %v, want %v", got, want)
	}
}
