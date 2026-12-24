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

func fixedRenderer(renderer app.PostRenderer) app.RendererSource {
	return func(context.Context) (app.PostRenderer, error) {
		return renderer, nil
	}
}

type dmFlowServer struct {
	t          *testing.T
	mu         sync.Mutex
	openCalls  []string
	dmMessages []dmFlowMessage
	blockDMFor map[string]bool
	slowDM     chan struct{}
	published  chan struct{}
	delivered  chan dmFlowMessage
}

type dmFlowMessage struct {
	channelID string
	content   string
}

func (s *dmFlowServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/applications/@me"):
		s.writeJSON(w, http.StatusOK, map[string]any{"id": "500", "name": "vacant"})
	case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/channels/2"):
		s.writeJSON(w, http.StatusOK, map[string]any{
			"id": "2", "type": 15, "guild_id": "1", "name": "jobs",
			"available_tags": []map[string]any{
				{"id": "11", "name": "Backend"},
				{"id": "12", "name": "Remote"},
				{"id": "13", "name": "Employee"},
			},
		})
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/channels/2/threads"):
		id := "7001"
		s.writeJSON(w, http.StatusOK, map[string]any{
			"id": id, "type": 11, "guild_id": "1", "name": "post", "parent_id": "2", "owner_id": "500",
			"message": map[string]any{
				"id": id, "channel_id": id, "type": 0, "content": "",
				"timestamp": "2026-12-22T12:00:00Z",
				"author":    map[string]any{"id": "500", "username": "vacant", "discriminator": "0"},
			},
		})
		if s.published != nil {
			close(s.published)
		}
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/users/@me/channels"):
		var body struct {
			RecipientID string `json:"recipient_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			s.t.Errorf("decode create DM: %v", err)
		}
		s.mu.Lock()
		s.openCalls = append(s.openCalls, body.RecipientID)
		s.mu.Unlock()
		s.writeJSON(w, http.StatusOK, map[string]any{"id": "900" + body.RecipientID, "type": 1})
	case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/channels/900") && strings.HasSuffix(r.URL.Path, "/messages"):
		if s.slowDM != nil {
			select {
			case <-s.slowDM:
			case <-r.Context().Done():
				return
			}
		}
		channelID := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/channels/"), "/messages")
		var body struct {
			Components []struct {
				Components []struct {
					Content string `json:"content"`
				} `json:"components"`
			} `json:"components"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			s.t.Errorf("decode DM message: %v", err)
		}
		content := ""
		if len(body.Components) == 1 && len(body.Components[0].Components) == 1 {
			content = body.Components[0].Components[0].Content
		}
		s.mu.Lock()
		blocked := s.blockDMFor[channelID]
		s.mu.Unlock()
		if blocked {
			s.writeJSON(w, http.StatusForbidden, map[string]any{
				"message": "Cannot send messages to this user",
				"code":    50007,
			})
			return
		}
		msg := dmFlowMessage{channelID: channelID, content: content}
		s.mu.Lock()
		s.dmMessages = append(s.dmMessages, msg)
		ch := s.delivered
		s.mu.Unlock()
		s.writeJSON(w, http.StatusOK, map[string]any{
			"id": "8001", "channel_id": channelID, "type": 0, "content": "",
			"timestamp": "2026-12-22T12:00:00Z",
			"author":    map[string]any{"id": "500", "username": "vacant", "discriminator": "0"},
		})
		if ch != nil {
			ch <- msg
		}
	default:
		s.writeJSON(w, http.StatusNotFound, map[string]any{"message": "not found", "code": 0})
	}
}

func (s *dmFlowServer) writeJSON(w http.ResponseWriter, status int, value any) {
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		s.t.Errorf("encode response: %v", err)
	}
}

func seedMemberFilters(t *testing.T, dbPath string, clock app.Clock) {
	t.Helper()
	db, err := storage.Open(t.Context(), storage.DSN(dbPath))
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Errorf("db.Close: %v", err)
		}
	}()
	filters := storage.NewMemberFilterRepository(db, clock)
	if err := filters.ReplaceAreas(t.Context(), "1001", []domain.Area{domain.AreaBackend}); err != nil {
		t.Fatalf("ReplaceAreas 1001: %v", err)
	}
	if err := filters.ReplaceAreas(t.Context(), "1002", []domain.Area{domain.AreaFrontend}); err != nil {
		t.Fatalf("ReplaceAreas 1002: %v", err)
	}
}

func TestCompositionRootWiresDMNotifierAndDeliversQueuedDMs(t *testing.T) {
	clock := &fixedClock{now: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)}
	dbPath := seedDatabase(t, clock)
	seedMemberFilters(t, dbPath, clock)

	slowDM := make(chan struct{})
	published := make(chan struct{})
	delivered := make(chan dmFlowMessage, 2)
	srv := &dmFlowServer{
		t:         t,
		slowDM:    slowDM,
		published: published,
		delivered: delivered,
	}
	httpSrv := httptest.NewServer(srv)
	defer httpSrv.Close()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	sleeps := 0
	sleep := func(sCtx context.Context, d time.Duration) error {
		clock.advance(d)
		sleeps++
		if sleeps > 1 {
			<-sCtx.Done()
			return sCtx.Err()
		}
		return nil
	}

	cand := sampleGoneCandidate(t, "fake")
	source := &fakeStatusGoneSource{
		name: "fake",
		jobs: []app.RawJob{{
			SourceName:  "fake",
			SourceURL:   cand.SourceURL,
			Title:       cand.Title,
			Company:     cand.Company,
			PublishedAt: cand.PublishedAt,
		}},
	}
	entry := sourceEntry{
		Name:    "fake",
		Label:   "Fake",
		Enabled: true,
		Open: func(*etiquette.Client) (sourceKit, error) {
			return sourceKit{
				Source:  source,
				Extract: func(app.RawJob) (app.Candidate, error) { return cand, nil },
			}, nil
		},
	}

	var workerDone sync.WaitGroup
	var gotNotifier app.DMNotifier
	var publishedBeforeDM bool
	serve := func(
		runCtx context.Context,
		cfg config.Config,
		store app.RecordStore,
		bundles map[string]app.Messages,
		emoji app.TagEmoji,
		log *slog.Logger,
		opts ...discord.BotOption,
	) error {
		allOpts := append([]discord.BotOption{}, opts...)
		allOpts = append(allOpts,
			discord.WithRESTURL(httpSrv.URL),
			discord.WithDMWait(func(context.Context, time.Duration) error { return nil }),
		)
		bot, err := discord.NewBot(runCtx, cfg, store, bundles, emoji, log, allOpts...)
		if err != nil {
			return fmt.Errorf("new bot: %w", err)
		}
		defer bot.Close(runCtx)
		worker, _ := bot.DMNotifier().(*discord.DMWorker)
		if worker == nil {
			t.Fatal("expected DMWorker from bot.DMNotifier()")
		}
		workerDone.Add(1)
		go func() {
			defer workerDone.Done()
			worker.Run(runCtx)
		}()
		bot.RunStarted(runCtx)
		workerDone.Wait()
		return nil
	}

	rt := collectionRuntime{
		Entries: []sourceEntry{entry},
		Clock:   clock,
		Sleep:   scheduler.Sleep(sleep),
		Random:  func() float64 { return 0 },
		Starter: func(sCtx context.Context, deps collectionDeps) error {
			gotNotifier = deps.DMNotifier
			collectErr := make(chan error, 1)
			go func() {
				collectErr <- startCollection(sCtx, deps)
			}()
			select {
			case <-published:
			case <-time.After(2 * time.Second):
				t.Error("timed out waiting for job publication")
			}
			srv.mu.Lock()
			publishedBeforeDM = len(srv.dmMessages) == 0
			srv.mu.Unlock()
			close(slowDM)
			select {
			case <-delivered:
			case <-time.After(2 * time.Second):
				t.Error("timed out waiting for DM delivery")
			}
			cancel()
			return <-collectErr
		},
	}

	var out bytes.Buffer
	code := runWith(ctx, nil, lookupFrom(validEnv(t, map[string]string{"DATABASE_PATH": dbPath})), &out, serve, rt)
	if code != 0 {
		t.Fatalf("code = %d, output:\n%s", code, out.String())
	}
	if gotNotifier == nil {
		t.Fatal("expected DMNotifier in collectionDeps")
	}
	if !publishedBeforeDM {
		t.Fatal("expected publication to finish without waiting for slow DM delivery")
	}

	srv.mu.Lock()
	opened := slices.Clone(srv.openCalls)
	msgs := slices.Clone(srv.dmMessages)
	srv.mu.Unlock()
	if !slices.Equal(opened, []string{"1001"}) || len(msgs) != 1 {
		t.Fatalf("opened = %v, msgs = %+v; want only member 1001 once", opened, msgs)
	}
	if !strings.Contains(msgs[0].content, "Senior Go Engineer") ||
		!strings.Contains(msgs[0].content, "\nArea: Backend\n"+app.ForumPostLink("1", "7001")) {
		t.Fatalf("DM content = %q, want title, matched area and post link", msgs[0].content)
	}
}

func TestPendingDMsAreDeliveredOnRestartThroughStorage(t *testing.T) {
	clock := &fixedClock{now: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)}
	cand := sampleGoneCandidate(t, "fake")
	job, err := domain.NewJob(cand.JobCandidate)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	dbPath := filepath.Join(t.TempDir(), "vacant.db")
	db, err := storage.Open(t.Context(), storage.DSN(dbPath))
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}
	record, err := app.NewSetupRecord("1", "2", app.LocaleEnglish)
	if err != nil {
		t.Fatalf("NewSetupRecord: %v", err)
	}
	if err := storage.NewSetupRecords(db).WriteSetup(t.Context(), record); err != nil {
		t.Fatalf("WriteSetup: %v", err)
	}
	if err := storage.NewMemberFilterRepository(db, clock).ReplaceAreas(t.Context(), "1001", []domain.Area{domain.AreaBackend}); err != nil {
		t.Fatalf("ReplaceAreas: %v", err)
	}
	repo := storage.NewJobRepository(db, clock)
	if err := repo.SaveJob(t.Context(), job); err != nil {
		t.Fatalf("SaveJob: %v", err)
	}
	recordThread(t, repo, job.Fingerprint(), "7001")
	if err := db.Close(); err != nil {
		t.Fatalf("db.Close: %v", err)
	}

	delivered := make(chan dmFlowMessage, 1)
	srv := &dmFlowServer{t: t, delivered: delivered}
	httpSrv := httptest.NewServer(srv)
	defer httpSrv.Close()

	db2, err := storage.Open(t.Context(), storage.DSN(dbPath))
	if err != nil {
		t.Fatalf("reopen storage.Open: %v", err)
	}
	defer func() {
		if err := db2.Close(); err != nil {
			t.Errorf("db2.Close: %v", err)
		}
	}()
	filters2 := &notifyingPendingStore{
		inner:   storage.NewMemberFilterRepository(db2, clock),
		removed: make(chan struct{}, 1),
	}
	bot, err := discord.NewBot(
		t.Context(),
		config.Config{DiscordToken: config.NewSecret("canary-token")},
		storage.NewSetupRecords(db2),
		messagesFor(t),
		loadTestEmoji(t),
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		discord.WithRESTURL(httpSrv.URL),
		discord.WithClock(clock),
		discord.WithPendingDMStore(filters2),
		discord.WithDMWait(func(context.Context, time.Duration) error { return nil }),
	)
	if err != nil {
		t.Fatalf("NewBot: %v", err)
	}
	worker, _ := bot.DMNotifier().(*discord.DMWorker)
	if worker == nil {
		t.Fatal("expected DMWorker from bot.DMNotifier()")
	}
	runCtx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		worker.Run(runCtx)
	}()

	select {
	case msg := <-delivered:
		if msg.channelID != "9001001" || !strings.Contains(msg.content, app.ForumPostLink("1", "7001")) {
			t.Fatalf("DM = %+v, want 9001001 with link", msg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for pending DM after restart")
	}
	select {
	case <-filters2.removed:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for pending DM removal")
	}
	cancel()
	<-done

	remaining, err := filters2.PendingDMs(t.Context())
	if err != nil || len(remaining) != 0 {
		t.Fatalf("remaining = %+v, %v; want 0 after delivery", remaining, err)
	}
}

func recordThread(t *testing.T, repo app.JobRepository, fingerprint domain.Fingerprint, threadID string) int {
	t.Helper()
	queued, err := repo.RecordThread(t.Context(), fingerprint, threadID)
	if err != nil {
		t.Fatalf("RecordThread(%s): %v", threadID, err)
	}
	return queued
}

type notifyingPendingStore struct {
	inner   app.PendingDMStore
	removed chan struct{}
}

func (s *notifyingPendingStore) PendingDMs(ctx context.Context) ([]app.PendingDM, error) {
	pending, err := s.inner.PendingDMs(ctx)
	if err != nil {
		return nil, fmt.Errorf("pending DMs: %w", err)
	}
	return pending, nil
}

func (s *notifyingPendingStore) RemovePendingDM(ctx context.Context, userID string, fingerprint domain.Fingerprint) error {
	if err := s.inner.RemovePendingDM(ctx, userID, fingerprint); err != nil {
		return fmt.Errorf("remove pending DM: %w", err)
	}
	return nil
}

func (s *notifyingPendingStore) SettlePendingDM(
	ctx context.Context, userID string, fingerprint domain.Fingerprint, outcome app.DMOutcome,
) error {
	if err := s.inner.SettlePendingDM(ctx, userID, fingerprint, outcome); err != nil {
		return fmt.Errorf("settle pending DM: %w", err)
	}
	select {
	case s.removed <- struct{}{}:
	default:
	}
	return nil
}

type failingPublishPort struct {
	err error
}

func (f failingPublishPort) Publish(context.Context, app.Post) (string, error) {
	return "", f.err
}

func TestFailedPublicationQueuesAndSendsNothing(t *testing.T) {
	clock := &fixedClock{now: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)}
	dbPath := seedDatabase(t, clock)
	seedMemberFilters(t, dbPath, clock)

	db, err := storage.Open(t.Context(), storage.DSN(dbPath))
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Errorf("db.Close: %v", err)
		}
	}()
	repo := storage.NewJobRepository(db, clock)
	filters := storage.NewMemberFilterRepository(db, clock)

	bundles := messagesFor(t)
	renderer, err := app.NewPostRenderer(bundles[app.LocaleEnglish])
	if err != nil {
		t.Fatalf("NewPostRenderer: %v", err)
	}
	notified := 0
	notifier := dmNotifyFunc(func() { notified++ })
	publish := app.NewPublishJob(fixedRenderer(renderer), repo, failingPublishPort{err: errBoom},
		slog.New(slog.NewTextHandler(io.Discard, nil)), app.WithDMNotifier(notifier))

	job, err := domain.NewJob(sampleGoneCandidate(t, "fake").JobCandidate)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	if err := publish.Run(t.Context(), job, domain.LanguageEvaluation{}); err == nil {
		t.Fatal("expected publish.Run to fail")
	}
	if notified != 0 {
		t.Fatalf("notified = %d, want 0", notified)
	}
	pending, err := filters.PendingDMs(t.Context())
	if err != nil || len(pending) != 0 {
		t.Fatalf("pending = %+v, %v; want empty", pending, err)
	}
}

func TestRepublishingAlreadyPublishedJobQueuesNoSecondDM(t *testing.T) {
	clock := &fixedClock{now: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)}
	dbPath := seedDatabase(t, clock)
	seedMemberFilters(t, dbPath, clock)

	db, err := storage.Open(t.Context(), storage.DSN(dbPath))
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Errorf("db.Close: %v", err)
		}
	}()
	repo := storage.NewJobRepository(db, clock)
	filters := storage.NewMemberFilterRepository(db, clock)

	job, err := domain.NewJob(sampleGoneCandidate(t, "fake").JobCandidate)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	if err := repo.SaveJob(t.Context(), job); err != nil {
		t.Fatalf("SaveJob: %v", err)
	}
	recordThread(t, repo, job.Fingerprint(), "7001")
	if err := filters.RemovePendingDM(t.Context(), "1001", job.Fingerprint()); err != nil {
		t.Fatalf("RemovePendingDM: %v", err)
	}

	bundles := messagesFor(t)
	renderer, err := app.NewPostRenderer(bundles[app.LocaleEnglish])
	if err != nil {
		t.Fatalf("NewPostRenderer: %v", err)
	}
	notified := 0
	publish := app.NewPublishJob(fixedRenderer(renderer), repo, noPublisher{},
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		app.WithDMNotifier(dmNotifyFunc(func() { notified++ })))

	if err := publish.Run(t.Context(), job, domain.LanguageEvaluation{}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if notified != 0 {
		t.Fatalf("notified = %d, want 0 for already published job", notified)
	}
	pending, err := filters.PendingDMs(t.Context())
	if err != nil || len(pending) != 0 {
		t.Fatalf("pending = %+v, %v; want 0", pending, err)
	}
}

func TestNotifyClearDeletesFiltersAndPendingDMsInSQLite(t *testing.T) {
	clock := &fixedClock{now: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)}
	dbPath := seedDatabase(t, clock)
	seedMemberFilters(t, dbPath, clock)

	db, err := storage.Open(t.Context(), storage.DSN(dbPath))
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Errorf("db.Close: %v", err)
		}
	}()
	repo := storage.NewJobRepository(db, clock)
	filters := storage.NewMemberFilterRepository(db, clock)
	job, err := domain.NewJob(sampleGoneCandidate(t, "fake").JobCandidate)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	if err := repo.SaveJob(t.Context(), job); err != nil {
		t.Fatalf("SaveJob: %v", err)
	}
	recordThread(t, repo, job.Fingerprint(), "7001")

	pending, err := filters.PendingDMs(t.Context())
	if err != nil || len(pending) != 1 {
		t.Fatalf("pending before clear = %+v, %v; want 1", pending, err)
	}

	notify, err := app.NewNotify(filters, noDMSender{}, messagesFor(t), domain.LanguagePolicy{}, sourceOptions(approvedSources()), nil)
	if err != nil {
		t.Fatalf("NewNotify: %v", err)
	}
	if err := notify.Clear(t.Context(), "1001"); err != nil {
		t.Fatalf("Clear: %v", err)
	}

	if cleared, found, err := filters.ReadFilter(t.Context(), "1001"); err != nil || found || !cleared.IsEmpty() {
		t.Fatalf("ReadFilter after clear = (%+v, %v, %v)", cleared, found, err)
	}
	pending, err = filters.PendingDMs(t.Context())
	if err != nil || len(pending) != 0 {
		t.Fatalf("pending after clear = %+v, %v; want 0", pending, err)
	}
}

type noDMSender struct{}

func (noDMSender) SendDM(context.Context, string, string) error { return nil }

type dmNotifyFunc func()

func (f dmNotifyFunc) NotifyPendingDMs() { f() }

func loadTestEmoji(t *testing.T) app.TagEmoji {
	t.Helper()
	bundles, emoji, err := loadTexts()
	if err != nil || len(bundles) == 0 {
		t.Fatalf("loadTexts = %v, %v", len(bundles), err)
	}
	return emoji
}
