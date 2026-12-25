package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"vacant/internal/adapters/config"
	"vacant/internal/adapters/discord"
	"vacant/internal/adapters/scheduler"
	"vacant/internal/adapters/sources/etiquette"
	"vacant/internal/adapters/storage"
	"vacant/internal/app"
	"vacant/internal/domain"
)

type goneRepository struct{ noRepository }

func (goneRepository) IsGone(context.Context, domain.Fingerprint) (bool, error) { return false, nil }
func (goneRepository) MarkGone(context.Context, domain.Fingerprint, time.Time) error {
	return nil
}
func (goneRepository) RecordCollection(context.Context, string, []domain.Fingerprint) ([]app.MissedJob, error) {
	return nil, nil
}
func (goneRepository) RecordExpiry(context.Context, domain.Job) error { return nil }
func (goneRepository) ExpiredJobs(context.Context, string, time.Time) ([]domain.Fingerprint, error) {
	return nil, nil
}
func (goneRepository) OpenJobs(context.Context, string) ([]app.OpenJob, error) { return nil, nil }
func (goneRepository) PendingGoneActions(context.Context, string) ([]app.GoneJob, error) {
	return nil, nil
}
func (goneRepository) RecordGoneAction(context.Context, domain.Fingerprint, app.GoneActionState, int) error {
	return nil
}

type nopPoster struct{}

func (nopPoster) Apply(context.Context, app.GonePost) error { return nil }

func goneDeps(runs int, withPoster bool) collectionDeps {
	deps := collectionDeps{
		Repository:          goneRepository{},
		Clock:               systemClock{},
		Log:                 slog.New(slog.NewTextHandler(io.Discard, nil)),
		GoneAfterMissedRuns: runs,
	}
	if withPoster {
		deps.GonePoster = nopPoster{}
	}
	return deps
}

func TestGoneJobsAreBuiltWithTheConfiguredRuns(t *testing.T) {
	gone, err := newGoneJobs(goneDeps(5, true))

	if err != nil || gone == nil {
		t.Fatalf("newGoneJobs = %v, %v; want a use case", gone, err)
	}
}

func TestGoneJobsStayOffWithoutAPostPort(t *testing.T) {
	gone, err := newGoneJobs(goneDeps(3, false))

	if err != nil || gone != nil {
		t.Fatalf("newGoneJobs = %v, %v; want none and no error", gone, err)
	}
}

func TestGoneJobsStayOffWhenTheRepositoryCannotStoreThem(t *testing.T) {
	deps := goneDeps(3, true)
	deps.Repository = noRepository{}

	gone, err := newGoneJobs(deps)

	if err != nil || gone != nil {
		t.Fatalf("newGoneJobs = %v, %v; want none and no error", gone, err)
	}
}

func TestGoneJobsRejectANonPositiveNumberOfRuns(t *testing.T) {
	gone, err := newGoneJobs(goneDeps(0, true))
	if err == nil || gone != nil {
		t.Fatal("newGoneJobs accepted 0 runs")
	}
}

func TestCollectionWithoutGonePosterStartsAndLogsThatGoneJobsAreNotHandled(t *testing.T) {
	log, err := runCollection(t, recorded, []sourceEntry{entryOf(emptySource("on"), true)}, 1)

	if err != nil {
		t.Fatalf("startCollection: %v", err)
	}
	if !strings.Contains(log, "source collected") {
		t.Fatalf("log lacks source collected:\n%s", log)
	}
	if !strings.Contains(log, "gone jobs are not handled") {
		t.Fatalf("log does not say gone jobs are not handled:\n%s", log)
	}
}

type discordRequest struct {
	method string
	path   string
	body   map[string]any
}

type fakeDiscordSession struct {
	t        *testing.T
	mu       sync.Mutex
	requests []discordRequest
}

func (s *fakeDiscordSession) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/applications/@me") {
		s.writeJSON(w, http.StatusOK, map[string]string{"id": "500", "name": "vacant"})
		return
	}
	var body map[string]any
	if r.Body != nil && r.Method != http.MethodDelete {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			s.t.Errorf("decode discord request: %v", err)
		}
	}
	s.requests = append(s.requests, discordRequest{method: r.Method, path: r.URL.Path, body: body})
	switch {
	case r.Method == http.MethodDelete:
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPatch && strings.Contains(r.URL.Path, "/messages/"):
		s.writeJSON(w, http.StatusOK, map[string]any{
			"id": "5555", "channel_id": "5555", "type": 0, "content": "",
			"timestamp": "2026-12-01T12:00:00Z",
			"author":    map[string]any{"id": "500", "username": "vacant", "discriminator": "0"},
		})
	default:
		s.writeJSON(w, http.StatusOK, map[string]any{
			"id": "5555", "type": 11, "guild_id": "1", "name": "thread",
			"parent_id": "2", "owner_id": "500",
		})
	}
}

func (s *fakeDiscordSession) writeJSON(w http.ResponseWriter, status int, value any) {
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		s.t.Errorf("encode discord response: %v", err)
	}
}

func (s *fakeDiscordSession) calls() []discordRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.requests)
}

func sampleGoneCandidate(t *testing.T, sourceName string) app.Candidate {
	t.Helper()
	language, err := domain.NewContentLanguage("en")
	if err != nil {
		t.Fatalf("NewContentLanguage: %v", err)
	}
	return app.Candidate{
		JobCandidate: domain.JobCandidate{
			Title:          "Senior Go Engineer",
			Company:        "Acme",
			SourceName:     sourceName,
			SourceURL:      "https://jobs.example/1",
			ContractType:   domain.ContractEmployee,
			WorkModel:      domain.WorkModelRemote,
			Area:           domain.AreaBackend,
			Level:          domain.LevelSenior,
			Location:       domain.RemoteLocation(domain.WorldwideScope()),
			Language:       language,
			StackLanguages: []domain.ProgrammingLanguage{domain.LanguageGo},
			PublishedAt:    time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC),
		},
	}
}

func sampleGoneJob(t *testing.T, sourceName string) domain.Job {
	t.Helper()
	job, err := domain.NewJob(sampleGoneCandidate(t, sourceName).JobCandidate)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	return job
}

type seededJob struct {
	job      domain.Job
	threadID string
}

func seedDatabase(t *testing.T, clock app.Clock, published ...seededJob) string {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "vacant.db")
	db, err := storage.Open(t.Context(), storage.DSN(dbPath))
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Errorf("db.Close: %v", err)
		}
	}()
	record, err := app.NewSetupRecord("1", "2", app.LocaleEnglish)
	if err != nil {
		t.Fatalf("NewSetupRecord: %v", err)
	}
	if err := storage.NewSetupRecords(db).WriteSetup(t.Context(), record); err != nil {
		t.Fatalf("WriteSetup: %v", err)
	}
	repo := storage.NewJobRepository(db, clock)
	for _, item := range published {
		if err := repo.SaveJob(t.Context(), item.job); err != nil {
			t.Fatalf("SaveJob: %v", err)
		}
		recordThread(t, repo, item.job.Fingerprint(), item.threadID)
	}
	return dbPath
}

func serveWithSession(srvURL string, onBot func(*discord.Bot)) serveFunc {
	return func(
		ctx context.Context,
		cfg config.Config,
		store app.RecordStore,
		bundles map[string]app.Messages,
		emoji app.TagEmoji,
		log *slog.Logger,
		opts ...discord.BotOption,
	) error {
		bot, err := discord.NewBot(ctx, cfg, store, bundles, emoji, log,
			append(opts, discord.WithRESTURL(srvURL))...)
		if err != nil {
			return fmt.Errorf("new bot: %w", err)
		}
		defer bot.Close(ctx)
		if onBot != nil {
			onBot(bot)
		}
		bot.RunStarted(ctx)
		return nil
	}
}

type fakeStatusGoneSource struct {
	name string
	jobs []app.RawJob
}

func (s *fakeStatusGoneSource) Name() string { return s.name }

func (s *fakeStatusGoneSource) Fetch(context.Context) ([]app.RawJob, error) {
	return slices.Clone(s.jobs), nil
}

func (s *fakeStatusGoneSource) Gone() app.GoneDeclaration {
	return app.GoneDeclaration{Mode: app.GoneByStatus, Action: app.GoneActionClose}
}

func TestCompositionRootStartsCollectionWithGonePosterFromDiscordSession(t *testing.T) {
	clock := &fixedClock{now: time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)}
	dbPath := seedDatabase(t, clock)
	session := &fakeDiscordSession{t: t}
	srv := httptest.NewServer(session)
	defer srv.Close()

	var botGone app.GonePoster
	serve := serveWithSession(srv.URL, func(bot *discord.Bot) {
		botGone = bot.GonePoster()
	})

	var gotDeps collectionDeps
	var builtGone *app.GoneJobs
	var starterCalled bool
	rt := collectionRuntime{
		Entries: approvedSources(),
		Clock:   clock,
		Sleep:   scheduler.SleepContext,
		Random:  func() float64 { return 0 },
		Starter: func(ctx context.Context, deps collectionDeps) error {
			starterCalled = true
			gotDeps = deps
			var err error
			builtGone, err = newGoneJobs(deps)
			if err != nil {
				return err
			}
			if deps.GonePoster != nil {
				return deps.GonePoster.Apply(ctx, app.GonePost{
					Job:      sampleGoneJob(t, "fake"),
					ThreadID: "7777",
					Action:   app.GoneActionDelete,
				})
			}
			return nil
		},
	}

	var out bytes.Buffer
	code := runWith(t.Context(), nil, lookupFrom(validEnv(t, map[string]string{"DATABASE_PATH": dbPath})), &out, serve, rt)
	if code != 0 {
		t.Fatalf("code = %d, output:\n%s", code, out.String())
	}
	if !starterCalled {
		t.Fatal("the started callback never ran")
	}
	if botGone == nil || gotDeps.GonePoster == nil || gotDeps.GonePoster != botGone {
		t.Fatalf("GonePoster = %v (bot %v), want the gone poster built from the Discord session", gotDeps.GonePoster, botGone)
	}
	if builtGone == nil {
		t.Fatal("newGoneJobs returned nil, want a GoneJobs use case")
	}
	calls := session.calls()
	if len(calls) != 1 || calls[0].method != http.MethodDelete || !strings.HasSuffix(calls[0].path, "/channels/7777") {
		t.Fatalf("discord calls = %+v, want DELETE /channels/7777 from the session", calls)
	}
}

func TestCompositionRootClosesPostWhenStatusGoneSourceReportsJobClosed(t *testing.T) {
	clock := &fixedClock{now: time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)}
	job := sampleGoneJob(t, "fake-status")
	dbPath := seedDatabase(t, clock, seededJob{job: job, threadID: "5555"})
	session := &fakeDiscordSession{t: t}
	srv := httptest.NewServer(session)
	defer srv.Close()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	sleeps := 0
	sleep := func(_ context.Context, d time.Duration) error {
		clock.advance(d)
		sleeps++
		if sleeps > 1 {
			cancel()
		}
		return nil
	}
	source := &fakeStatusGoneSource{
		name: "fake-status",
		jobs: []app.RawJob{{
			SourceName:  "fake-status",
			SourceURL:   job.SourceURL(),
			Title:       job.Title(),
			Company:     job.Company(),
			PublishedAt: job.PublishedAt(),
			Closed:      true,
		}},
	}
	entry := sourceEntry{
		Name:    "fake-status",
		Label:   "Fake Status",
		Enabled: true,
		Open: func(*etiquette.Client) (sourceKit, error) {
			return sourceKit{
				Source:  source,
				Extract: func(app.RawJob) (app.Candidate, error) { return sampleGoneCandidate(t, "fake-status"), nil },
			}, nil
		},
	}
	rt := collectionRuntime{
		Entries: []sourceEntry{entry},
		Clock:   clock,
		Sleep:   scheduler.Sleep(sleep),
		Random:  func() float64 { return 0 },
		Starter: startCollection,
	}

	var out bytes.Buffer
	code := runWith(ctx, nil, lookupFrom(validEnv(t, map[string]string{"DATABASE_PATH": dbPath})),
		&out, serveWithSession(srv.URL, nil), rt)
	if code != 0 {
		t.Fatalf("code = %d, output:\n%s", code, out.String())
	}

	calls := session.calls()
	if len(calls) != 3 {
		t.Fatalf("discord calls = %d (%+v), want 3 close steps", len(calls), calls)
	}
	if calls[0].method != http.MethodPatch || !strings.HasSuffix(calls[0].path, "/channels/5555") {
		t.Fatalf("step 1 = %+v, want PATCH /channels/5555", calls[0])
	}
	if name, _ := calls[0].body["name"].(string); !strings.HasPrefix(name, "[Closed] ") {
		t.Fatalf("step 1 title = %q, want [Closed] prefix", name)
	}
	if calls[1].method != http.MethodPatch || !strings.HasSuffix(calls[1].path, "/channels/5555/messages/5555") {
		t.Fatalf("step 2 = %+v, want PATCH /channels/5555/messages/5555", calls[1])
	}
	components, _ := calls[1].body["components"].([]any)
	if len(components) != 1 {
		t.Fatalf("step 2 components = %v, want one", calls[1].body["components"])
	}
	display, _ := components[0].(map[string]any)
	if text, _ := display["content"].(string); !strings.HasPrefix(text, "This job is no longer available.\n") {
		t.Fatalf("step 2 text = %q, want gone notice first", text)
	}
	allowed, ok := calls[1].body["allowed_mentions"].(map[string]any)
	if !ok {
		t.Fatalf("step 2 allowed_mentions = %v, want empty object", calls[1].body["allowed_mentions"])
	}
	for _, key := range []string{"parse", "roles", "users"} {
		if list, ok := allowed[key].([]any); !ok || len(list) != 0 {
			t.Fatalf("step 2 allowed_mentions[%s] = %v, want empty slice", key, allowed[key])
		}
	}
	if calls[2].method != http.MethodPatch || !strings.HasSuffix(calls[2].path, "/channels/5555") ||
		calls[2].body["archived"] != true || calls[2].body["locked"] != true {
		t.Fatalf("step 3 = %+v, want archived and locked", calls[2])
	}

	db, err := storage.Open(t.Context(), storage.DSN(dbPath))
	if err != nil {
		t.Fatalf("reopen storage: %v", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Errorf("reopen close: %v", err)
		}
	}()
	repo := storage.NewJobRepository(db, clock)
	gone, err := repo.IsGone(t.Context(), job.Fingerprint())
	if err != nil || !gone {
		t.Fatalf("IsGone = %v, %v; want true", gone, err)
	}
	pending, err := repo.PendingGoneActions(t.Context(), "fake-status")
	if err != nil || len(pending) != 0 {
		t.Fatalf("PendingGoneActions = %+v, %v; want none (done)", pending, err)
	}
	ranAt, found, err := storage.NewCollectionRuns(db).ReadLastRun(t.Context(), "fake-status")
	if err != nil || !found {
		t.Fatalf("ReadLastRun = %v, %v, %v; want the run recorded in the database", ranAt, found, err)
	}
}
