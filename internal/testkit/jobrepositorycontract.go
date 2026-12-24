package testkit

import (
	"context"
	"maps"
	"testing"
	"time"

	"vacant/internal/app"
	"vacant/internal/domain"
)

type ContractRepository interface {
	app.JobRepository
	app.GoneRepository
	app.SearchRepository
}

type RepositoryHarness struct {
	Repository ContractRepository
	Clock      *FakeClock
	Rejections func(tb testing.TB) []StoredRejection
	GoneAt     func(tb testing.TB, fingerprint domain.Fingerprint) time.Time
	Reopen     func(tb testing.TB) ContractRepository
}

func ContractJob(tb testing.TB, title, sourceURL string) domain.Job {
	tb.Helper()
	return ContractJobFrom(tb, "fixture", title, sourceURL)
}

func ContractJobFrom(tb testing.TB, source, title, sourceURL string) domain.Job {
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
		SourceName:     source,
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
		MustRecordThread(t, h.Repository, job.Fingerprint(), "thread-1")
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
		MustRecordThread(t, h.Repository, first.Fingerprint(), "thread-1")
		assertPublished(t, h.Repository, second.Fingerprint(), true)
	})

	t.Run("the same pending job saved twice changes nothing", func(t *testing.T) {
		h := open(t)
		job := ContractJob(t, "Backend Developer", "https://jobs.example/1")
		mustNil(t, "first SaveJob", h.Repository.SaveJob(ctx, job))
		mustNil(t, "second SaveJob", h.Repository.SaveJob(ctx, job))
		assertPublished(t, h.Repository, job.Fingerprint(), false)
		MustRecordThread(t, h.Repository, job.Fingerprint(), "thread-1")
		mustNil(t, "SaveJob of a published job", h.Repository.SaveJob(ctx, job))
		assertPublished(t, h.Repository, job.Fingerprint(), true)
	})

	t.Run("a rejection stores its source and reason", func(t *testing.T) {
		h := open(t)
		raw := app.RawJob{SourceName: "fixture", SourceURL: "https://jobs.example/2"}
		inserted, err := h.Repository.SaveRejection(ctx, raw, domain.ReasonLanguageBanned)
		mustNil(t, "SaveRejection", err)
		if !inserted {
			t.Fatal("first SaveRejection returned false, want true")
		}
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
		inserted, err := h.Repository.SaveRejection(ctx, raw, domain.ReasonLanguageBanned)
		mustNil(t, "first SaveRejection", err)
		if !inserted {
			t.Fatal("first SaveRejection returned false, want true")
		}
		h.Clock.Advance(time.Hour)
		inserted, err = h.Repository.SaveRejection(ctx, raw, domain.ReasonLanguageBanned)
		mustNil(t, "second SaveRejection", err)
		if inserted {
			t.Fatal("second SaveRejection returned true, want false")
		}
		got := h.Rejections(t)
		if len(got) != 1 {
			t.Fatalf("rejections = %v, want one row", got)
		}
		if want := first.Add(time.Hour); !got[0].At.Equal(want) {
			t.Fatalf("rejection time = %v, want %v", got[0].At, want)
		}
		inserted, err = h.Repository.SaveRejection(ctx, raw, domain.ReasonTitleMissing)
		mustNil(t, "third SaveRejection", err)
		if !inserted {
			t.Fatal("third SaveRejection returned false, want true")
		}
		if got := h.Rejections(t); len(got) != 2 {
			t.Fatalf("rejections = %v, want two rows", got)
		}
	})

	runGoneContract(t, open)
	runPendingJobsContract(t, open)
	runSearchContract(t, open)
	runListedContract(t, open)
}

func runGoneContract(t *testing.T, open func(tb testing.TB) RepositoryHarness) {
	t.Helper()
	ctx := context.Background()

	saveOpen := func(tb testing.TB, h RepositoryHarness, source, link string) domain.Fingerprint {
		tb.Helper()
		job := ContractJobFrom(tb, source, "Backend Developer", link)
		mustNil(tb, "SaveJob", h.Repository.SaveJob(ctx, job))
		return job.Fingerprint()
	}
	savePublished := func(tb testing.TB, h RepositoryHarness, source, link string) domain.Fingerprint {
		tb.Helper()
		fingerprint := saveOpen(tb, h, source, link)
		MustRecordThread(tb, h.Repository, fingerprint, "thread-"+link)
		return fingerprint
	}

	t.Run("a job marked gone is stored as gone with its time", func(t *testing.T) {
		h := open(t)
		fingerprint := saveOpen(t, h, "fixture", "https://jobs.example/1")
		assertGone(t, h.Repository, fingerprint, false)
		at := h.Clock.Now().Add(time.Hour)
		mustNil(t, "MarkGone", h.Repository.MarkGone(ctx, fingerprint, at))
		assertGone(t, h.Repository, fingerprint, true)
		assertGone(t, h.Reopen(t), fingerprint, true)
		if got := h.GoneAt(t, fingerprint); !got.Equal(at) {
			t.Fatalf("gone time = %v, want %v", got, at)
		}
	})

	t.Run("a job marked gone again keeps its first time", func(t *testing.T) {
		h := open(t)
		fingerprint := saveOpen(t, h, "fixture", "https://jobs.example/1")
		first := h.Clock.Now()
		mustNil(t, "first MarkGone", h.Repository.MarkGone(ctx, fingerprint, first))
		mustNil(t, "second MarkGone", h.Repository.MarkGone(ctx, fingerprint, first.Add(time.Hour)))
		if got := h.GoneAt(t, fingerprint); !got.Equal(first) {
			t.Fatalf("gone time = %v, want %v", got, first)
		}
	})

	t.Run("an unknown job marked gone changes nothing", func(t *testing.T) {
		h := open(t)
		unknown := ContractJob(t, "Backend Developer", "https://jobs.example/9").Fingerprint()
		mustNil(t, "MarkGone", h.Repository.MarkGone(ctx, unknown, h.Clock.Now()))
		assertGone(t, h.Repository, unknown, false)
	})

	t.Run("a gone job is still published, so it is never published again", func(t *testing.T) {
		h := open(t)
		fingerprint := savePublished(t, h, "fixture", "https://jobs.example/1")
		mustNil(t, "MarkGone", h.Repository.MarkGone(ctx, fingerprint, h.Clock.Now()))
		assertPublished(t, h.Repository, fingerprint, true)
	})

	t.Run("a collection adds one miss to the open jobs it did not see", func(t *testing.T) {
		h := open(t)
		seen := saveOpen(t, h, "fixture", "https://jobs.example/1")
		missing := saveOpen(t, h, "fixture", "https://jobs.example/2")
		other := saveOpen(t, h, "other", "https://jobs.example/3")
		for want := 1; want <= 3; want++ {
			missed, err := h.Repository.RecordCollection(ctx, "fixture", []domain.Fingerprint{seen})
			mustNil(t, "RecordCollection", err)
			assertMissed(t, missed, map[domain.Fingerprint]int{missing: want})
		}
		missed, err := h.Repository.RecordCollection(ctx, "other", nil)
		mustNil(t, "RecordCollection of another source", err)
		assertMissed(t, missed, map[domain.Fingerprint]int{other: 1})
	})

	t.Run("a collection that lists a job resets its misses to zero", func(t *testing.T) {
		h := open(t)
		fingerprint := saveOpen(t, h, "fixture", "https://jobs.example/1")
		for want := 1; want <= 2; want++ {
			missing, err := h.Repository.RecordCollection(ctx, "fixture", nil)
			mustNil(t, "RecordCollection", err)
			assertMissed(t, missing, map[domain.Fingerprint]int{fingerprint: want})
		}
		missed, err := h.Repository.RecordCollection(ctx, "fixture", []domain.Fingerprint{fingerprint})
		mustNil(t, "RecordCollection that lists the job", err)
		assertMissed(t, missed, map[domain.Fingerprint]int{})
		missed, err = h.Repository.RecordCollection(ctx, "fixture", nil)
		mustNil(t, "RecordCollection that misses the job", err)
		assertMissed(t, missed, map[domain.Fingerprint]int{fingerprint: 1})
	})

	t.Run("the misses survive a reopen", func(t *testing.T) {
		h := open(t)
		fingerprint := saveOpen(t, h, "fixture", "https://jobs.example/1")
		first, err := h.Repository.RecordCollection(ctx, "fixture", nil)
		mustNil(t, "RecordCollection", err)
		assertMissed(t, first, map[domain.Fingerprint]int{fingerprint: 1})
		missed, err := h.Reopen(t).RecordCollection(ctx, "fixture", nil)
		mustNil(t, "RecordCollection after the reopen", err)
		assertMissed(t, missed, map[domain.Fingerprint]int{fingerprint: 2})
	})

	t.Run("a gone job is never counted as open by a collection", func(t *testing.T) {
		h := open(t)
		gone := saveOpen(t, h, "fixture", "https://jobs.example/1")
		stillOpen := saveOpen(t, h, "fixture", "https://jobs.example/2")
		mustNil(t, "MarkGone", h.Repository.MarkGone(ctx, gone, h.Clock.Now()))
		missed, err := h.Repository.RecordCollection(ctx, "fixture", nil)
		mustNil(t, "RecordCollection", err)
		assertMissed(t, missed, map[domain.Fingerprint]int{stillOpen: 1})
		missed, err = h.Repository.RecordCollection(ctx, "fixture", []domain.Fingerprint{gone})
		mustNil(t, "RecordCollection that lists the gone job", err)
		assertMissed(t, missed, map[domain.Fingerprint]int{stillOpen: 2})
		assertGone(t, h.Repository, gone, true)
	})

	t.Run("the open jobs of a source are those not gone, with or without a post", func(t *testing.T) {
		h := open(t)
		published := savePublished(t, h, "fixture", "https://jobs.example/1")
		pending := saveOpen(t, h, "fixture", "https://jobs.example/2")
		gone := savePublished(t, h, "fixture", "https://jobs.example/3")
		saveOpen(t, h, "other", "https://jobs.example/4")
		mustNil(t, "MarkGone", h.Repository.MarkGone(ctx, gone, h.Clock.Now()))
		want := map[domain.Fingerprint]string{
			published: "https://jobs.example/1",
			pending:   "https://jobs.example/2",
		}
		assertOpenJobs(t, h.Repository, "fixture", want)
		h.Repository = h.Reopen(t)
		assertOpenJobs(t, h.Repository, "fixture", want)
		assertOpenJobs(t, h.Repository, "unknown", map[domain.Fingerprint]string{})
	})

	t.Run("gone jobs with a post are listed until the action is done", func(t *testing.T) {
		h := open(t)
		withPost := savePublished(t, h, "fixture", "https://jobs.example/1")
		pendingJob := saveOpen(t, h, "fixture", "https://jobs.example/2")
		savePublished(t, h, "fixture", "https://jobs.example/3")
		otherSource := savePublished(t, h, "other", "https://jobs.example/4")
		for _, fingerprint := range []domain.Fingerprint{withPost, pendingJob, otherSource} {
			mustNil(t, "MarkGone", h.Repository.MarkGone(ctx, fingerprint, h.Clock.Now()))
		}
		assertPendingActions(t, h.Repository, "fixture", map[domain.Fingerprint]int{withPost: 0})
		h.Repository = h.Reopen(t)
		assertPendingActions(t, h.Repository, "fixture", map[domain.Fingerprint]int{withPost: 0})
		assertPendingActions(t, h.Repository, "other", map[domain.Fingerprint]int{otherSource: 0})

		mustNil(t, "RecordGoneAction pending",
			h.Repository.RecordGoneAction(ctx, withPost, app.GoneActionPending, 2))
		assertPendingActions(t, h.Repository, "fixture", map[domain.Fingerprint]int{withPost: 2})

		mustNil(t, "RecordGoneAction done",
			h.Repository.RecordGoneAction(ctx, withPost, app.GoneActionDone, 3))
		assertPendingActions(t, h.Repository, "fixture", map[domain.Fingerprint]int{})
		h.Repository = h.Reopen(t)
		assertPendingActions(t, h.Repository, "fixture", map[domain.Fingerprint]int{})
	})

	t.Run("an action given up is not listed again", func(t *testing.T) {
		h := open(t)
		fingerprint := savePublished(t, h, "fixture", "https://jobs.example/1")
		mustNil(t, "MarkGone", h.Repository.MarkGone(ctx, fingerprint, h.Clock.Now()))
		mustNil(t, "RecordGoneAction", h.Repository.RecordGoneAction(ctx, fingerprint, app.GoneActionGivenUp, 5))
		assertPendingActions(t, h.Repository, "fixture", map[domain.Fingerprint]int{})
	})

	t.Run("an action recorded for a job that is not gone changes nothing", func(t *testing.T) {
		h := open(t)
		fingerprint := savePublished(t, h, "fixture", "https://jobs.example/1")
		mustNil(t, "RecordGoneAction", h.Repository.RecordGoneAction(ctx, fingerprint, app.GoneActionDone, 1))
		mustNil(t, "MarkGone", h.Repository.MarkGone(ctx, fingerprint, h.Clock.Now()))
		assertPendingActions(t, h.Repository, "fixture", map[domain.Fingerprint]int{fingerprint: 0})
	})

	t.Run("a company collection tracks misses only for that company", func(t *testing.T) {
		h := open(t)
		byCompany, ok := any(h.Repository).(app.CompanyGoneRepository)
		if !ok {
			t.Fatalf("%T does not implement app.CompanyGoneRepository", h.Repository)
		}
		alpha := saveOpenCompany(t, h, "lever", "Alpha", "https://jobs.example/a/1")
		beta := saveOpenCompany(t, h, "lever", "Beta", "https://jobs.example/b/1")
		missed, err := byCompany.RecordCompanyCollection(ctx, "lever", "Alpha", nil)
		mustNil(t, "RecordCompanyCollection", err)
		assertMissed(t, missed, map[domain.Fingerprint]int{alpha: 1})
		missed, err = byCompany.RecordCompanyCollection(ctx, "lever", "Beta", []domain.Fingerprint{beta})
		mustNil(t, "RecordCompanyCollection Beta", err)
		assertMissed(t, missed, map[domain.Fingerprint]int{})
	})
}

func saveOpenCompany(tb testing.TB, h RepositoryHarness, source, company, url string) domain.Fingerprint {
	tb.Helper()
	job := ContractJobFrom(tb, source, "Backend Developer", url)
	candidate := domain.JobCandidate{
		Title:          job.Title(),
		Company:        company,
		SourceName:     source,
		SourceURL:      url,
		ContractType:   job.ContractType(),
		WorkModel:      job.WorkModel(),
		Area:           job.Area(),
		Level:          job.Level(),
		Salary:         job.Salary(),
		Location:       job.Location(),
		Language:       job.Language(),
		StackLanguages: job.StackLanguages(),
		PublishedAt:    job.PublishedAt(),
	}
	built, err := domain.NewJob(candidate)
	if err != nil {
		tb.Fatalf("NewJob: %v", err)
	}
	mustNil(tb, "SaveJob", h.Repository.SaveJob(context.Background(), built))
	return built.Fingerprint()
}

func assertGone(tb testing.TB, repo app.GoneRepository, fingerprint domain.Fingerprint, want bool) {
	tb.Helper()
	got, err := repo.IsGone(context.Background(), fingerprint)
	if err != nil {
		tb.Fatalf("IsGone: %v", err)
	}
	if got != want {
		tb.Fatalf("IsGone = %v, want %v", got, want)
	}
}

func assertMissed(tb testing.TB, got []app.MissedJob, want map[domain.Fingerprint]int) {
	tb.Helper()
	counts := map[domain.Fingerprint]int{}
	for _, job := range got {
		counts[job.Fingerprint] = job.Misses
	}
	if len(counts) != len(got) || len(counts) != len(want) {
		tb.Fatalf("missed jobs = %v, want %v", got, want)
	}
	for fingerprint, misses := range want {
		if counts[fingerprint] != misses {
			tb.Fatalf("missed jobs = %v, want %v", got, want)
		}
	}
}

func assertOpenJobs(tb testing.TB, repo app.GoneRepository, source string, want map[domain.Fingerprint]string) {
	tb.Helper()
	jobs, err := repo.OpenJobs(context.Background(), source)
	mustNil(tb, "OpenJobs", err)
	got := map[domain.Fingerprint]string{}
	for _, job := range jobs {
		got[job.Fingerprint] = job.SourceURL
	}
	if len(got) != len(jobs) || !maps.Equal(got, want) {
		tb.Fatalf("open jobs = %v, want %v", jobs, want)
	}
}

func assertPendingActions(tb testing.TB, repo app.GoneRepository, source string, want map[domain.Fingerprint]int) {
	tb.Helper()
	got, err := repo.PendingGoneActions(context.Background(), source)
	if err != nil {
		tb.Fatalf("PendingGoneActions: %v", err)
	}
	attempts := map[domain.Fingerprint]int{}
	for _, gone := range got {
		if gone.ThreadID == "" {
			tb.Fatalf("gone job %s has no thread id", gone.Job.Fingerprint())
		}
		attempts[gone.Job.Fingerprint()] = gone.Attempts
	}
	if len(attempts) != len(got) || len(attempts) != len(want) {
		tb.Fatalf("pending gone actions = %v, want %v", attempts, want)
	}
	for fingerprint, count := range want {
		if got, found := attempts[fingerprint]; !found || got != count {
			tb.Fatalf("pending gone actions = %v, want %v", attempts, want)
		}
	}
}

func mustNil(tb testing.TB, what string, err error) {
	tb.Helper()
	if err != nil {
		tb.Fatalf("%s: %v", what, err)
	}
}

func assertPublished(tb testing.TB, repo app.JobRepository, fp domain.Fingerprint, want bool) {
	tb.Helper()
	got, err := repo.IsDuplicate(context.Background(), fp)
	if err != nil {
		tb.Fatalf("IsPublished: %v", err)
	}
	if got != want {
		tb.Fatalf("IsPublished = %v, want %v", got, want)
	}
}

func runPendingJobsContract(t *testing.T, open func(tb testing.TB) RepositoryHarness) {
	t.Helper()
	ctx := context.Background()

	savePendingAt := func(
		tb testing.TB, h RepositoryHarness, source, title, url string, at time.Time, frameworks ...domain.Framework,
	) domain.Job {
		tb.Helper()
		base := ContractJobFrom(tb, source, title, url)
		job, err := domain.NewJob(domain.JobCandidate{
			Title:          base.Title(),
			Company:        base.Company(),
			SourceName:     base.SourceName(),
			SourceURL:      base.SourceURL(),
			ContractType:   base.ContractType(),
			WorkModel:      base.WorkModel(),
			Area:           base.Area(),
			Level:          base.Level(),
			Salary:         base.Salary(),
			Location:       base.Location(),
			Language:       base.Language(),
			StackLanguages: base.StackLanguages(),
			PublishedAt:    at,
		})
		if err != nil {
			tb.Fatalf("NewJob: %v", err)
		}
		mustNil(tb, "SavePending", h.Repository.SavePending(ctx, job, frameworks))
		return job
	}

	t.Run("pending jobs of a source are listed in newest then lowest fingerprint order", func(t *testing.T) {
		h := open(t)
		t1 := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
		t2 := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
		older := savePendingAt(t, h, "fixture", "Older", "https://jobs.example/old", t1)
		tieA := savePendingAt(t, h, "fixture", "Tie A", "https://jobs.example/tie-a", t2)
		tieB := savePendingAt(t, h, "fixture", "Tie B", "https://jobs.example/tie-b", t2)
		savePendingAt(t, h, "other", "Other", "https://jobs.example/other", t2)

		firstTie, secondTie := tieA, tieB
		if secondTie.Fingerprint() < firstTie.Fingerprint() {
			firstTie, secondTie = tieB, tieA
		}
		want := []domain.Fingerprint{firstTie.Fingerprint(), secondTie.Fingerprint(), older.Fingerprint()}

		assertOrder := func(repo app.JobRepository) {
			got, err := repo.PendingJobs(ctx, "fixture")
			mustNil(t, "PendingJobs", err)
			if len(got) != len(want) {
				t.Fatalf("pending = %d, want %d", len(got), len(want))
			}
			for i, w := range want {
				if got[i].Job.Fingerprint() != w {
					t.Fatalf("pending[%d] = %s, want %s", i, got[i].Job.Fingerprint(), w)
				}
			}
		}
		assertOrder(h.Repository)
		assertOrder(h.Reopen(t))
	})

	t.Run("published, gone and rejected pending jobs are not listed", func(t *testing.T) {
		h := open(t)
		at := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
		openJob := savePendingAt(t, h, "fixture", "Open", "https://jobs.example/open", at)
		published := savePendingAt(t, h, "fixture", "Published", "https://jobs.example/pub", at)
		gone := savePendingAt(t, h, "fixture", "Gone", "https://jobs.example/gone", at)
		stale := savePendingAt(t, h, "fixture", "Stale", "https://jobs.example/stale", at)
		tooOld := savePendingAt(t, h, "fixture", "Too Old", "https://jobs.example/old", at)

		MustRecordThread(t, h.Repository, published.Fingerprint(), "thread-1")
		mustNil(t, "MarkGone", h.Repository.MarkGone(ctx, gone.Fingerprint(), h.Clock.Now()))
		insertedStale, err := h.Repository.SaveRejection(ctx,
			app.RawJob{SourceName: "fixture", SourceURL: stale.SourceURL()}, domain.ReasonStale)
		mustNil(t, "SaveRejection stale", err)
		if !insertedStale {
			t.Fatal("SaveRejection stale returned false, want true")
		}
		insertedOld, err := h.Repository.SaveRejection(ctx,
			app.RawJob{SourceName: "fixture", SourceURL: tooOld.SourceURL()}, domain.ReasonTooOld)
		mustNil(t, "SaveRejection too-old", err)
		if !insertedOld {
			t.Fatal("SaveRejection too-old returned false, want true")
		}

		got, err := h.Repository.PendingJobs(ctx, "fixture")
		mustNil(t, "PendingJobs", err)
		if len(got) != 1 || got[0].Job.Fingerprint() != openJob.Fingerprint() {
			t.Fatalf("pending = %+v, want only %s", got, openJob.Fingerprint())
		}
	})

	t.Run("frameworks saved with a pending job survive a reopen", func(t *testing.T) {
		h := open(t)
		at := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
		job := savePendingAt(t, h, "fixture", "Nest", "https://jobs.example/nest", at, domain.FrameworkNestJS)

		got, err := h.Reopen(t).PendingJobs(ctx, "fixture")
		mustNil(t, "PendingJobs", err)
		if len(got) != 1 || got[0].Job.Fingerprint() != job.Fingerprint() {
			t.Fatalf("pending = %+v, want %s", got, job.Fingerprint())
		}
		if len(got[0].Frameworks) != 1 || got[0].Frameworks[0] != domain.FrameworkNestJS {
			t.Fatalf("frameworks = %v, want [Nest.js]", got[0].Frameworks)
		}
	})
}
