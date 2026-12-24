package testkit_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

var errBoom = errors.New("boom")

func newJob(t *testing.T) domain.Job {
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
	job, err := domain.NewJob(domain.JobCandidate{
		Title:        "Backend Developer",
		Company:      "Acme",
		SourceName:   "fake",
		SourceURL:    "https://jobs.example/1",
		ContractType: domain.ContractEmployee,
		WorkModel:    domain.WorkModelRemote,
		Area:         domain.AreaBackend,
		Level:        domain.LevelSenior,
		Salary:       salary,
		Location:     domain.RemoteLocation(scope),
		Language:     language,
		PublishedAt:  time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	return job
}

func TestFakeClockMovesOnlyWhenAdvanced(t *testing.T) {
	start := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	clock := testkit.NewFakeClock(start)
	if got := clock.Now(); !got.Equal(start) {
		t.Fatalf("Now = %v, want %v", got, start)
	}
	if first, second := clock.Now(), clock.Now(); !first.Equal(second) {
		t.Fatalf("time moved by itself: %v then %v", first, second)
	}
	clock.Advance(90 * time.Minute)
	if want := start.Add(90 * time.Minute); !clock.Now().Equal(want) {
		t.Fatalf("Now = %v, want %v", clock.Now(), want)
	}
}

func TestFakeSourceReturnsItsJobs(t *testing.T) {
	jobs := []app.RawJob{{SourceName: "fake", SourceURL: "https://jobs.example/1", Title: "Dev"}}
	source := testkit.NewFakeSource("fake", jobs, nil)
	if source.Name() != "fake" {
		t.Fatalf("Name = %q", source.Name())
	}
	got, err := source.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if !reflect.DeepEqual(got, jobs) {
		t.Fatalf("Fetch = %v, want %v", got, jobs)
	}
	if source.Fetches() != 1 {
		t.Fatalf("Fetches = %d, want 1", source.Fetches())
	}
}

func TestFakeSourceFails(t *testing.T) {
	source := testkit.NewFakeSource("down", nil, errBoom)
	got, err := source.Fetch(context.Background())
	if !errors.Is(err, errBoom) {
		t.Fatalf("Fetch error = %v, want errBoom", err)
	}
	if got != nil {
		t.Fatalf("Fetch = %v, want nothing", got)
	}
	if source.Fetches() != 1 {
		t.Fatalf("a failed fetch still counts: Fetches = %d", source.Fetches())
	}
}

func TestFakeRepositoryRemembersJobsAndThreads(t *testing.T) {
	ctx := context.Background()
	repo := testkit.NewFakeRepository()
	job := newJob(t)
	fp := job.Fingerprint()

	published, err := repo.IsPublished(ctx, fp)
	if err != nil || published {
		t.Fatalf("IsPublished before save = %v, %v", published, err)
	}
	if err := repo.SaveJob(ctx, job); err != nil {
		t.Fatalf("SaveJob: %v", err)
	}
	published, err = repo.IsPublished(ctx, fp)
	if err != nil || published {
		t.Fatalf("IsPublished of a pending job = %v, %v", published, err)
	}
	if err := repo.SaveJob(ctx, job); err != nil {
		t.Fatalf("SaveJob of a pending job: %v", err)
	}
	testkit.MustRecordThread(t, repo, fp, "thread-9")
	published, err = repo.IsPublished(ctx, fp)
	if err != nil || !published {
		t.Fatalf("IsPublished after RecordThread = %v, %v", published, err)
	}
	if err := repo.SaveJob(ctx, job); err != nil {
		t.Fatalf("SaveJob of a published job: %v", err)
	}
	if got := repo.Threads()[fp]; got != "thread-9" {
		t.Fatalf("saving again changed the thread to %q", got)
	}
	if got := repo.Threads()[fp]; got != "thread-9" {
		t.Fatalf("thread = %q, want thread-9", got)
	}
	if got := repo.JobCount(); got != 1 {
		t.Fatalf("JobCount = %d, want 1", got)
	}
}

func TestFakeRepositoryRecordsRejections(t *testing.T) {
	ctx := context.Background()
	repo := testkit.NewFakeRepository()
	raw := app.RawJob{SourceName: "fake", SourceURL: "https://jobs.example/2"}
	inserted, err := repo.SaveRejection(ctx, raw, domain.ReasonLanguageBanned)
	if err != nil || !inserted {
		t.Fatalf("SaveRejection = %v, %v; want true, nil", inserted, err)
	}
	want := []testkit.StoredRejection{{Raw: raw, Reason: domain.ReasonLanguageBanned}}
	if got := repo.Rejections(); !reflect.DeepEqual(got, want) {
		t.Fatalf("Rejections = %v, want %v", got, want)
	}
}

func TestFakeRepositoryFailsOnDemand(t *testing.T) {
	ctx := context.Background()
	repo := testkit.NewFakeRepository()
	repo.FailWith(errBoom)
	job := newJob(t)
	fp := job.Fingerprint()
	published, err := repo.IsPublished(ctx, fp)
	if !errors.Is(err, errBoom) || published {
		t.Fatalf("IsPublished = %v, %v", published, err)
	}
	if err := repo.SaveJob(ctx, job); !errors.Is(err, errBoom) {
		t.Fatalf("SaveJob error = %v", err)
	}
	if inserted, err := repo.SaveRejection(ctx, app.RawJob{}, domain.ReasonLanguageBanned); !errors.Is(err, errBoom) || inserted {
		t.Fatalf("SaveRejection = %v, %v; want false, errBoom", inserted, err)
	}
	if queued, err := repo.RecordThread(ctx, fp, "t"); !errors.Is(err, errBoom) || queued != 0 {
		t.Fatalf("RecordThread error = %v", err)
	}
	if repo.JobCount() != 0 {
		t.Fatal("a failed save stored a job")
	}
}

func TestFakeRepositoryCanFailOnlyTheThreadRecord(t *testing.T) {
	ctx := context.Background()
	repo := testkit.NewFakeRepository()
	repo.FailRecordThreadWith(errBoom)
	job := newJob(t)
	if err := repo.SaveJob(ctx, job); err != nil {
		t.Fatalf("SaveJob: %v", err)
	}
	if queued, err := repo.RecordThread(ctx, job.Fingerprint(), "t"); !errors.Is(err, errBoom) || queued != 0 {
		t.Fatalf("RecordThread error = %v", err)
	}
	if len(repo.Threads()) != 0 {
		t.Fatal("a failed RecordThread stored a thread")
	}
}

func TestFakeRepositoryCountsMatchingMembersOnTheFirstThreadRecord(t *testing.T) {
	ctx := context.Background()
	repo := testkit.NewFakeRepository()
	filters := testkit.NewFakeMemberFilterStore()
	repo.WithMemberFilters(filters)
	job := newJob(t)
	for _, member := range []string{"member-1", "member-2"} {
		if err := filters.ReplaceAreas(ctx, member, []domain.Area{job.Area()}); err != nil {
			t.Fatalf("ReplaceAreas %s: %v", member, err)
		}
	}
	if err := repo.SaveJob(ctx, job); err != nil {
		t.Fatalf("SaveJob: %v", err)
	}

	if queued := testkit.MustRecordThread(t, repo, job.Fingerprint(), "thread-1"); queued != 2 {
		t.Fatalf("first RecordThread queued = %d, want 2", queued)
	}
	if queued := testkit.MustRecordThread(t, repo, job.Fingerprint(), "thread-1"); queued != 0 {
		t.Fatalf("second RecordThread queued = %d, want 0", queued)
	}
}

func TestFakeRepositoryKeepsTheThreadWhenDMsAreNotQueued(t *testing.T) {
	ctx := context.Background()
	job := newJob(t)
	failingFilters := testkit.NewFakeMemberFilterStore()
	failingFilters.FailWith(errBoom)
	unlisted := testkit.NewFakeRepository()
	unlisted.WithMemberFilters(failingFilters)
	refused := testkit.NewFakeRepository()
	refused.FailRecordThreadWith(app.ErrDMsNotQueued)

	for name, repo := range map[string]*testkit.FakeRepository{"list failure": unlisted, "refused": refused} {
		if err := repo.SaveJob(ctx, job); err != nil {
			t.Fatalf("%s: SaveJob: %v", name, err)
		}
		queued, err := repo.RecordThread(ctx, job.Fingerprint(), "thread-1")
		if !errors.Is(err, app.ErrDMsNotQueued) || queued != 0 {
			t.Fatalf("%s: RecordThread = %d, %v; want 0, ErrDMsNotQueued", name, queued, err)
		}
		if got := repo.Threads()[job.Fingerprint()]; got != "thread-1" {
			t.Fatalf("%s: thread = %q, want thread-1", name, got)
		}
	}
}

func TestFakePublisherRecordsAndNumbersThreads(t *testing.T) {
	ctx := context.Background()
	publisher := testkit.NewFakePublisher()
	post := app.Post{Title: "title", Body: "body", Tags: []string{"backend"}}

	first, err := publisher.Publish(ctx, post)
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	second, err := publisher.Publish(ctx, app.Post{})
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if first != "thread-1" || second != "thread-2" {
		t.Fatalf("threads = %q, %q", first, second)
	}
	published := publisher.Published()
	if len(published) != 2 || !reflect.DeepEqual(published[0].Post, post) {
		t.Fatalf("Published = %v", published)
	}
}

func TestFakePublisherFails(t *testing.T) {
	publisher := testkit.NewFakePublisher()
	publisher.FailWith(errBoom)
	thread, err := publisher.Publish(context.Background(), app.Post{})
	if !errors.Is(err, errBoom) || thread != "" {
		t.Fatalf("Publish = %q, %v", thread, err)
	}
	if len(publisher.Published()) != 0 {
		t.Fatal("a failed publish was recorded")
	}
}

func TestFakeProbeFollowsItsState(t *testing.T) {
	ctx := context.Background()
	probe := testkit.NewFakeProbe("storage")
	if probe.Name() != "storage" {
		t.Fatalf("Name = %q", probe.Name())
	}
	if err := probe.Check(ctx); err != nil {
		t.Fatalf("a new probe is up: %v", err)
	}
	probe.SetDown(errBoom)
	if err := probe.Check(ctx); !errors.Is(err, errBoom) {
		t.Fatalf("Check error = %v, want errBoom", err)
	}
	probe.SetUp()
	if err := probe.Check(ctx); err != nil {
		t.Fatalf("Check after SetUp: %v", err)
	}
}

func TestFakeRateLimiterRecordsHostsWithoutWaiting(t *testing.T) {
	limiter := testkit.NewFakeRateLimiter()
	for _, host := range []string{"a.example", "b.example", "a.example"} {
		if err := limiter.Wait(context.Background(), host); err != nil {
			t.Fatalf("Wait(%q): %v", host, err)
		}
	}
	want := []string{"a.example", "b.example", "a.example"}
	if got := limiter.Hosts(); !reflect.DeepEqual(got, want) {
		t.Fatalf("Hosts = %v, want %v", got, want)
	}
}

func TestFakeRateLimiterStopsWhenTheContextIsDone(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	limiter := testkit.NewFakeRateLimiter()
	if err := limiter.Wait(ctx, "a.example"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Wait error = %v, want context.Canceled", err)
	}
	if len(limiter.Hosts()) != 0 {
		t.Fatal("a cancelled wait was recorded")
	}
}

func TestFakeTagForumKeepsTheTagsItIsGivenAndAddsMore(t *testing.T) {
	forum := testkit.NewFakeTagForum("a")
	if err := forum.AddTags(t.Context(), []app.ForumTag{{Name: "b", Emoji: "x"}, {Name: "c"}}); err != nil {
		t.Fatalf("AddTags: %v", err)
	}
	got, err := forum.Tags(t.Context())
	if err != nil {
		t.Fatalf("Tags: %v", err)
	}
	want := []app.ForumTag{{Name: "a"}, {Name: "b", Emoji: "x", HasEmoji: true}, {Name: "c"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Tags = %v, want %v", got, want)
	}
	if forum.AddCalls() != 1 {
		t.Fatalf("AddCalls = %d, want 1", forum.AddCalls())
	}
}

func TestFakeTagForumSetsTheEmojiOnlyOfATagWithNone(t *testing.T) {
	forum := testkit.NewFakeTagForumWith(
		app.ForumTag{Name: "a"},
		app.ForumTag{Name: "b", Emoji: "y", HasEmoji: true},
	)
	if err := forum.SetEmoji(t.Context(), []app.ForumTag{{Name: "a", Emoji: "x"}, {Name: "b", Emoji: "x"}}); err != nil {
		t.Fatalf("SetEmoji: %v", err)
	}
	want := []app.ForumTag{{Name: "a", Emoji: "x", HasEmoji: true}, {Name: "b", Emoji: "y", HasEmoji: true}}
	if got := forum.ForumTags(); !reflect.DeepEqual(got, want) {
		t.Fatalf("tags = %v, want %v", got, want)
	}
	if forum.EmojiCalls() != 1 {
		t.Fatalf("EmojiCalls = %d, want 1", forum.EmojiCalls())
	}
	forum.FailEmojiWith(errBoom)
	if err := forum.SetEmoji(t.Context(), nil); !errors.Is(err, errBoom) {
		t.Fatalf("SetEmoji error = %v, want errBoom", err)
	}
}

func TestFakeForumInspectorReportsItsMissingPermissionsOrFails(t *testing.T) {
	inspector := testkit.NewFakeForumInspector("ViewChannel")
	got, err := inspector.MissingPermissions(t.Context())
	if err != nil || !reflect.DeepEqual(got, []string{"ViewChannel"}) {
		t.Fatalf("MissingPermissions = %v, %v; want [ViewChannel]", got, err)
	}
	inspector.FailWith(errBoom)
	got, err = inspector.MissingPermissions(t.Context())
	if !errors.Is(err, errBoom) || got != nil {
		t.Fatalf("MissingPermissions = %v, %v; want errBoom", got, err)
	}
}

func TestFakeTagForumFailsOnRequest(t *testing.T) {
	forum := testkit.NewFakeTagForum()
	forum.FailReadWith(errBoom)
	forum.FailAddWith(errBoom)
	names, err := forum.Tags(t.Context())
	if !errors.Is(err, errBoom) || names != nil {
		t.Fatalf("Tags = %v, %v; want errBoom", names, err)
	}
	if err := forum.AddTags(t.Context(), []app.ForumTag{{Name: "a"}}); !errors.Is(err, errBoom) {
		t.Fatalf("AddTags error = %v, want errBoom", err)
	}
	if len(forum.TagNames()) != 0 || forum.AddCalls() != 0 {
		t.Fatal("a failed add changed the forum")
	}
}
