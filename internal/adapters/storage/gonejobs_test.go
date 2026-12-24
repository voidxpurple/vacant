package storage_test

import (
	"context"
	"testing"
	"time"

	"vacant/internal/adapters/storage"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

func variantJob(
	t *testing.T, link string, workModel domain.WorkModel, salary domain.Salary, location domain.Location,
	stack ...domain.ProgrammingLanguage,
) domain.Job {
	t.Helper()
	language, err := domain.NewContentLanguage("en")
	if err != nil {
		t.Fatalf("NewContentLanguage: %v", err)
	}
	job, err := domain.NewJob(domain.JobCandidate{
		Title:          "Platform Engineer",
		Company:        "Globex",
		SourceName:     "fixture",
		SourceURL:      link,
		ApplyLink:      "https://jobs.example/apply",
		Summary:        "A short excerpt",
		ContractType:   domain.ContractContractor,
		WorkModel:      workModel,
		Area:           domain.AreaDevops,
		Level:          domain.LevelMid,
		Salary:         salary,
		Location:       location,
		Language:       language,
		StackLanguages: stack,
		PublishedAt:    time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	return job
}

func TestPendingGoneActionsRebuildEveryShapeOfJob(t *testing.T) {
	ctx := context.Background()
	repo := storage.NewJobRepository(openMemory(t), testkit.NewFakeClock(time.Unix(1, 0)))
	usd, err := domain.NewCurrency("USD")
	if err != nil {
		t.Fatalf("NewCurrency: %v", err)
	}
	amount, err := domain.NewMoney(5000, usd)
	if err != nil {
		t.Fatalf("NewMoney: %v", err)
	}
	fixed, err := domain.NewFixedSalary(amount, domain.PeriodHour)
	if err != nil {
		t.Fatalf("NewFixedSalary: %v", err)
	}
	brazil, err := domain.NewCountry("BR")
	if err != nil {
		t.Fatalf("NewCountry: %v", err)
	}
	argentina, err := domain.NewCountry("AR")
	if err != nil {
		t.Fatalf("NewCountry: %v", err)
	}
	countries, err := domain.CountriesScope(brazil, argentina)
	if err != nil {
		t.Fatalf("CountriesScope: %v", err)
	}
	region, err := domain.RegionScope(domain.RegionLatam)
	if err != nil {
		t.Fatalf("RegionScope: %v", err)
	}
	languages := domain.ProgrammingLanguages()
	jobs := []domain.Job{
		variantJob(t, "https://jobs.example/1", domain.WorkModelOnsite, domain.Salary{},
			domain.CountryLocation(brazil), languages[0], languages[1]),
		variantJob(t, "https://jobs.example/2", domain.WorkModelRemote, fixed,
			domain.RemoteLocation(domain.WorldwideScope())),
		variantJob(t, "https://jobs.example/3", domain.WorkModelRemote, fixed, domain.RemoteLocation(region)),
		variantJob(t, "https://jobs.example/4", domain.WorkModelRemote, domain.Salary{},
			domain.RemoteLocation(countries), languages[0]),
	}
	for _, job := range jobs {
		if err := repo.SaveJob(ctx, job); err != nil {
			t.Fatalf("SaveJob: %v", err)
		}
		testkit.MustRecordThread(t, repo, job.Fingerprint(), "thread-"+job.SourceURL())
		if err := repo.MarkGone(ctx, job.Fingerprint(), time.Unix(100, 0)); err != nil {
			t.Fatalf("MarkGone: %v", err)
		}
	}
	pending, err := repo.PendingGoneActions(ctx, "fixture")
	if err != nil {
		t.Fatalf("PendingGoneActions: %v", err)
	}
	if len(pending) != len(jobs) {
		t.Fatalf("pending = %d, want %d", len(pending), len(jobs))
	}
	byFingerprint := map[domain.Fingerprint]domain.Job{}
	for _, gone := range pending {
		byFingerprint[gone.Job.Fingerprint()] = gone.Job
	}
	for _, want := range jobs {
		got, found := byFingerprint[want.Fingerprint()]
		if !found {
			t.Fatalf("job %s not listed", want.SourceURL())
		}
		if got.Title() != want.Title() || got.Company() != want.Company() || got.Summary() != want.Summary() ||
			got.ApplyLink() != want.ApplyLink() || got.Salary() != want.Salary() ||
			got.WorkModel() != want.WorkModel() || got.Location().IsZero() ||
			!got.PublishedAt().Equal(want.PublishedAt()) ||
			len(got.StackLanguages()) != len(want.StackLanguages()) {
			t.Fatalf("rebuilt %+v, want %+v", got, want)
		}
		gotScope, gotRemote := got.Location().Scope()
		wantScope, wantRemote := want.Location().Scope()
		if gotRemote != wantRemote || gotScope.Kind() != wantScope.Kind() ||
			len(gotScope.Countries()) != len(wantScope.Countries()) || gotScope.Region() != wantScope.Region() {
			t.Fatalf("rebuilt scope %+v, want %+v", gotScope, wantScope)
		}
	}
}

func TestGoneOperationsFailOnAClosedDatabase(t *testing.T) {
	ctx := context.Background()
	db := openMemory(t)
	repo := storage.NewJobRepository(db, testkit.NewFakeClock(time.Unix(1, 0)))
	if err := db.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	fingerprint := testkit.ContractJob(t, "Backend Developer", "https://jobs.example/1").Fingerprint()
	if gone, err := repo.IsGone(ctx, fingerprint); err == nil || gone {
		t.Fatalf("IsGone = %v, %v, want an error", gone, err)
	}
	if err := repo.MarkGone(ctx, fingerprint, time.Unix(1, 0)); err == nil {
		t.Fatal("MarkGone: want an error")
	}
	if missed, err := repo.RecordCollection(ctx, "fixture", nil); err == nil || missed != nil {
		t.Fatalf("RecordCollection = %v, %v, want an error", missed, err)
	}
	if pending, err := repo.PendingGoneActions(ctx, "fixture"); err == nil || pending != nil {
		t.Fatalf("PendingGoneActions = %v, %v, want an error", pending, err)
	}
	if open, err := repo.OpenJobs(ctx, "fixture"); err == nil || open != nil {
		t.Fatalf("OpenJobs = %v, %v, want an error", open, err)
	}
	if err := repo.RecordGoneAction(ctx, fingerprint, "done", 1); err == nil {
		t.Fatal("RecordGoneAction: want an error")
	}
}
