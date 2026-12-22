package app_test

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

type publishHarness struct {
	repository *testkit.FakeRepository
	publisher  *testkit.FakePublisher
	roles      *testkit.FakeSetupRecords
	logs       *bytes.Buffer
	useCase    *app.PublishJob
	renderer   app.PostRenderer
}

func newPublishHarness(t *testing.T) publishHarness {
	t.Helper()
	repository := testkit.NewFakeRepository()
	publisher := testkit.NewFakePublisher()
	roles := testkit.NewFakeSetupRecords()
	logs := &bytes.Buffer{}
	renderer := rendererFor(t, englishMessages())
	return publishHarness{
		repository: repository,
		publisher:  publisher,
		roles:      roles,
		logs:       logs,
		renderer:   renderer,
		useCase:    app.NewPublishJob(renderer, roles, repository, publisher, slog.New(slog.NewTextHandler(logs, nil))),
	}
}

func recordRole(t *testing.T, h publishHarness, kind app.RoleKind, value, id string) {
	t.Helper()
	record, err := app.NewRoleRecord(kind, value, id)
	if err != nil {
		t.Fatalf("NewRoleRecord: %v", err)
	}
	if err := h.roles.AddRole(t.Context(), record); err != nil {
		t.Fatalf("AddRole: %v", err)
	}
}

func publishedPost(t *testing.T, h publishHarness) app.Post {
	t.Helper()
	published := h.publisher.Published()
	if len(published) != 1 {
		t.Fatalf("published = %d posts, want 1", len(published))
	}
	return published[0].Post
}

func acceptedJob(t *testing.T, languages ...domain.ProgrammingLanguage) (domain.Job, domain.LanguageEvaluation) {
	t.Helper()
	candidate := candidateFor(t, "https://jobs.example/1", languages...)
	job, err := domain.NewJob(candidate.JobCandidate)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	return job, newPolicy(t).Evaluate(job.Area(), job.StackLanguages(), candidate.Frameworks)
}

func TestPublishJobPublishesTheRenderedPostAndStoresTheThread(t *testing.T) {
	h := newPublishHarness(t)
	job, evaluation := acceptedJob(t, domain.LanguageGo)
	want, err := h.renderer.Render(job, evaluation)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}

	if err := h.useCase.Run(t.Context(), job, evaluation); err != nil {
		t.Fatalf("Run: %v", err)
	}

	published := h.publisher.Published()
	if len(published) != 1 || published[0].Post.Title != want.Title || published[0].Post.Body != want.Body {
		t.Fatalf("published = %+v, want the post %+v", published, want)
	}
	if got := h.repository.Threads()[job.Fingerprint()]; got != published[0].ThreadID {
		t.Fatalf("stored thread = %q, want %q", got, published[0].ThreadID)
	}
}

func TestPublishJobPutsTheLanguageWarningInThePost(t *testing.T) {
	h := newPublishHarness(t)
	job, evaluation := acceptedJob(t, domain.LanguageJava, domain.LanguagePHP)

	if err := h.useCase.Run(t.Context(), job, evaluation); err != nil {
		t.Fatalf("Run: %v", err)
	}

	published := h.publisher.Published()
	if len(published) != 1 || !strings.Contains(published[0].Post.Body, "Warning: the job also names languages outside") {
		t.Fatalf("published = %+v, want the language warning in the body", published)
	}
}

func TestPublishJobDoesNothingForAPublishedJob(t *testing.T) {
	h := newPublishHarness(t)
	job, evaluation := acceptedJob(t, domain.LanguageGo)
	if err := h.repository.SaveJob(t.Context(), job); err != nil {
		t.Fatalf("SaveJob: %v", err)
	}
	if err := h.repository.RecordThread(t.Context(), job.Fingerprint(), "thread-7"); err != nil {
		t.Fatalf("RecordThread: %v", err)
	}

	if err := h.useCase.Run(t.Context(), job, evaluation); err != nil {
		t.Fatalf("Run: %v", err)
	}

	if len(h.publisher.Published()) != 0 {
		t.Fatal("a published job was published again")
	}
	if got := h.repository.Threads()[job.Fingerprint()]; got != "thread-7" {
		t.Fatalf("thread = %q, want thread-7", got)
	}
}

func TestPublishJobTwiceIsIdempotent(t *testing.T) {
	h := newPublishHarness(t)
	job, evaluation := acceptedJob(t, domain.LanguageGo)

	for range 2 {
		if err := h.useCase.Run(t.Context(), job, evaluation); err != nil {
			t.Fatalf("Run: %v", err)
		}
	}

	if got := len(h.publisher.Published()); got != 1 {
		t.Fatalf("published = %d, want 1", got)
	}
	if h.repository.JobCount() != 1 {
		t.Fatalf("stored jobs = %d, want 1", h.repository.JobCount())
	}
}

func TestPublishJobKeepsTheJobPendingWhenThePublisherFails(t *testing.T) {
	h := newPublishHarness(t)
	job, evaluation := acceptedJob(t, domain.LanguageGo)
	h.publisher.FailWith(errBoom)

	err := h.useCase.Run(t.Context(), job, evaluation)

	if !errors.Is(err, errBoom) {
		t.Fatalf("Run error = %v, want errBoom", err)
	}
	if h.repository.JobCount() != 1 || len(h.repository.Threads()) != 0 {
		t.Fatalf("jobs = %d, threads = %v, want one pending job", h.repository.JobCount(), h.repository.Threads())
	}
	published, err := h.repository.IsPublished(t.Context(), job.Fingerprint())
	if err != nil || published {
		t.Fatalf("IsPublished = %v, %v, want false", published, err)
	}
}

func TestPublishJobPublishesAPendingJobOnTheNextRun(t *testing.T) {
	h := newPublishHarness(t)
	job, evaluation := acceptedJob(t, domain.LanguageGo)
	h.publisher.FailWith(errBoom)
	if err := h.useCase.Run(t.Context(), job, evaluation); err == nil {
		t.Fatal("the first run did not fail")
	}
	h.publisher.FailWith(nil)

	if err := h.useCase.Run(t.Context(), job, evaluation); err != nil {
		t.Fatalf("second Run: %v", err)
	}

	if got := len(h.publisher.Published()); got != 1 {
		t.Fatalf("published = %d, want 1", got)
	}
	if got := h.repository.Threads()[job.Fingerprint()]; got != "thread-1" {
		t.Fatalf("thread = %q, want thread-1", got)
	}
	if h.repository.JobCount() != 1 {
		t.Fatalf("stored jobs = %d, want 1", h.repository.JobCount())
	}
}

func TestPublishJobSavesTheJobBeforePublishing(t *testing.T) {
	h := newPublishHarness(t)
	job, evaluation := acceptedJob(t, domain.LanguageGo)
	h.repository.FailWith(errBoom)

	err := h.useCase.Run(t.Context(), job, evaluation)

	if !errors.Is(err, errBoom) {
		t.Fatalf("Run error = %v, want errBoom", err)
	}
	if len(h.publisher.Published()) != 0 {
		t.Fatal("a job that could not be saved was published")
	}
}

func TestPublishJobNamesTheThreadWhenItCannotRecordIt(t *testing.T) {
	h := newPublishHarness(t)
	job, evaluation := acceptedJob(t, domain.LanguageGo)
	h.repository.FailRecordThreadWith(errBoom)

	err := h.useCase.Run(t.Context(), job, evaluation)

	if !errors.Is(err, errBoom) {
		t.Fatalf("Run error = %v, want errBoom", err)
	}
	if !strings.Contains(h.logs.String(), "thread-1") {
		t.Fatalf("log = %q, want it to name thread-1", h.logs.String())
	}
	published, err := h.repository.IsPublished(t.Context(), job.Fingerprint())
	if err != nil || published {
		t.Fatalf("IsPublished = %v, %v, want a pending job", published, err)
	}
}

func TestPublishJobRetriesUnrecordedThreadWithoutPublishingAgain(t *testing.T) {
	h := newPublishHarness(t)
	job, evaluation := acceptedJob(t, domain.LanguageGo)
	h.repository.FailRecordThreadWith(errBoom)

	if err := h.useCase.Run(t.Context(), job, evaluation); !errors.Is(err, errBoom) {
		t.Fatalf("first Run = %v, want errBoom", err)
	}

	h.repository.FailRecordThreadWith(nil)
	if err := h.useCase.Run(t.Context(), job, evaluation); err != nil {
		t.Fatalf("second Run: %v", err)
	}

	if got := len(h.publisher.Published()); got != 1 {
		t.Fatalf("published = %d, want 1 (no second post)", got)
	}
	if got := h.repository.Threads()[job.Fingerprint()]; got != "thread-1" {
		t.Fatalf("thread = %q, want thread-1", got)
	}
}

func TestPublishJobTreatsThreadAsRecordedWhenDMsNotQueued(t *testing.T) {
	h := newPublishHarness(t)
	job, evaluation := acceptedJob(t, domain.LanguageGo)
	h.repository.FailRecordThreadWith(fmt.Errorf("%w: %w", app.ErrDMsNotQueued, errBoom))

	if err := h.useCase.Run(t.Context(), job, evaluation); err != nil {
		t.Fatalf("Run = %v, want nil when only DM queuing failed", err)
	}
	if h.useCase.HasUnrecordedThread(job.Fingerprint()) {
		t.Fatal("expected thread not to be marked unrecorded")
	}
	if !strings.Contains(h.logs.String(), app.ErrDMsNotQueued.Error()) {
		t.Fatalf("log = %q, want %q", h.logs.String(), app.ErrDMsNotQueued.Error())
	}
}

func TestPublishJobStopsWhenThePostCannotBeRendered(t *testing.T) {
	h := newPublishHarness(t)
	job, evaluation := maximumJob(t)
	renderer := rendererFor(t, messagesWithLabelsOf(200))
	useCase := app.NewPublishJob(renderer, h.roles, h.repository, h.publisher, slog.New(slog.NewTextHandler(h.logs, nil)))

	err := useCase.Run(t.Context(), job, evaluation)

	if !errors.Is(err, app.ErrPostTooLong) {
		t.Fatalf("Run error = %v, want ErrPostTooLong", err)
	}
	if len(h.publisher.Published()) != 0 {
		t.Fatal("a post that cannot be rendered was published")
	}
}

func TestPublishJobMentionsTheRecordedRolesOfTheAreaAndOfTheLevel(t *testing.T) {
	h := newPublishHarness(t)
	recordRole(t, h, app.RoleKindArea, "backend", areaRoleID)
	recordRole(t, h, app.RoleKindLevel, "senior", levelRoleID)
	recordRole(t, h, app.RoleKindArea, "frontend", "111")
	recordRole(t, h, app.RoleKindLevel, "junior", "222")
	job, evaluation := acceptedJob(t, domain.LanguageGo)

	if err := h.useCase.Run(t.Context(), job, evaluation); err != nil {
		t.Fatalf("Run: %v", err)
	}

	post := publishedPost(t, h)
	if !slices.Equal(post.RoleIDs, []string{areaRoleID, levelRoleID}) {
		t.Fatalf("RoleIDs = %v, want the area role, then the level role", post.RoleIDs)
	}
	if !strings.HasPrefix(post.Body, mentionLine()) {
		t.Fatalf("body = %q, want the mention line first", post.Body)
	}
}

func TestPublishJobLeavesOutARoleThatIsNotRecorded(t *testing.T) {
	h := newPublishHarness(t)
	recordRole(t, h, app.RoleKindArea, "backend", areaRoleID)
	job, evaluation := acceptedJob(t, domain.LanguageGo)

	if err := h.useCase.Run(t.Context(), job, evaluation); err != nil {
		t.Fatalf("Run: %v", err)
	}

	post := publishedPost(t, h)
	if !slices.Equal(post.RoleIDs, []string{areaRoleID}) || !strings.HasPrefix(post.Body, "<@&"+areaRoleID+">\nRole:") {
		t.Fatalf("post = %+v, want only the area role", post)
	}
}

func TestPublishJobWithNoRecordedRoleMentionsNothing(t *testing.T) {
	h := newPublishHarness(t)
	job, evaluation := acceptedJob(t, domain.LanguageGo)

	if err := h.useCase.Run(t.Context(), job, evaluation); err != nil {
		t.Fatalf("Run: %v", err)
	}

	post := publishedPost(t, h)
	if len(post.RoleIDs) != 0 || strings.Contains(post.Body, "<@") {
		t.Fatalf("post = %+v, want no mention", post)
	}
}

func TestPublishJobDoesNotPublishWhenTheRolesCannotBeRead(t *testing.T) {
	h := newPublishHarness(t)
	job, evaluation := acceptedJob(t, domain.LanguageGo)
	h.roles.FailWith(errBoom)

	err := h.useCase.Run(t.Context(), job, evaluation)

	if !errors.Is(err, errBoom) {
		t.Fatalf("Run error = %v, want errBoom", err)
	}
	if len(h.publisher.Published()) != 0 || h.repository.JobCount() != 0 {
		t.Fatal("a job was saved or published although the roles could not be read")
	}
}

type fakeDMNotifier struct {
	calls int
}

func (n *fakeDMNotifier) NotifyPendingDMs() {
	n.calls++
}

func TestPublishJobNotifiesPendingDMsAfterRecordingThread(t *testing.T) {
	h := newPublishHarness(t)
	notifier := &fakeDMNotifier{}
	useCase := app.NewPublishJob(h.renderer, h.roles, h.repository, h.publisher,
		slog.New(slog.NewTextHandler(h.logs, nil)), app.WithDMNotifier(notifier))
	job, evaluation := acceptedJob(t, domain.LanguageGo)

	if err := useCase.Run(t.Context(), job, evaluation); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if notifier.calls != 1 {
		t.Fatalf("NotifyPendingDMs calls = %d, want 1", notifier.calls)
	}

	if err := useCase.Run(t.Context(), job, evaluation); err != nil {
		t.Fatalf("second Run: %v", err)
	}
	if notifier.calls != 1 {
		t.Fatalf("NotifyPendingDMs calls = %d, want 1 when already published", notifier.calls)
	}
}

func TestPublishJobDoesNotNotifyPendingDMsWhenPublicationFails(t *testing.T) {
	h := newPublishHarness(t)
	notifier := &fakeDMNotifier{}
	useCase := app.NewPublishJob(h.renderer, h.roles, h.repository, h.publisher,
		slog.New(slog.NewTextHandler(h.logs, nil)), app.WithDMNotifier(notifier))
	h.publisher.FailWith(errBoom)
	job, evaluation := acceptedJob(t, domain.LanguageGo)

	if err := useCase.Run(t.Context(), job, evaluation); !errors.Is(err, errBoom) {
		t.Fatalf("Run = %v, want errBoom", err)
	}
	if notifier.calls != 0 {
		t.Fatalf("NotifyPendingDMs calls = %d, want 0 when publication failed", notifier.calls)
	}
}
