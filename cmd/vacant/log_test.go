package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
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
)

type logFlowMessage struct {
	channelID string
	content   string
	flags     int
	allowed   map[string]any
}

type logFlowServer struct {
	t           *testing.T
	mu          sync.Mutex
	rateLimited bool
	published   chan struct{}
	delivered   chan logFlowMessage
	logMessages []logFlowMessage
	logPosts    []string
}

func (s *logFlowServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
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
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/channels/9900/threads"):
		var body struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			s.t.Errorf("decode log post: %v", err)
		}
		s.mu.Lock()
		s.logPosts = append(s.logPosts, body.Name)
		s.mu.Unlock()
		s.writeJSON(w, http.StatusCreated, map[string]any{
			"id": "9950", "type": 11, "guild_id": "1", "name": body.Name, "parent_id": "9900", "owner_id": "500",
			"message": map[string]any{
				"id": "9950", "channel_id": "9950", "type": 0, "content": "",
				"timestamp": "2026-12-22T12:00:00Z",
				"author":    map[string]any{"id": "500", "username": "vacant", "discriminator": "0"},
			},
		})
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/channels/9950/messages"):
		s.mu.Lock()
		limit := !s.rateLimited
		s.rateLimited = true
		s.mu.Unlock()
		if limit {
			w.Header().Set("Retry-After", "2")
			s.writeJSON(w, http.StatusTooManyRequests, map[string]any{
				"message":     "You are being rate limited.",
				"retry_after": 2,
			})
			return
		}
		var body struct {
			Content         string         `json:"content"`
			Flags           int            `json:"flags"`
			AllowedMentions map[string]any `json:"allowed_mentions"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			s.t.Errorf("decode log message: %v", err)
		}
		msg := logFlowMessage{
			channelID: "9950",
			content:   body.Content,
			flags:     body.Flags,
			allowed:   body.AllowedMentions,
		}
		s.mu.Lock()
		s.logMessages = append(s.logMessages, msg)
		ch := s.delivered
		s.mu.Unlock()
		s.writeJSON(w, http.StatusOK, map[string]any{
			"id": "8001", "channel_id": "9950", "type": 0, "content": body.Content,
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

func (s *logFlowServer) writeJSON(w http.ResponseWriter, status int, value any) {
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		s.t.Errorf("encode response: %v", err)
	}
}

func seedLogForum(t *testing.T, dbPath, forumID string) {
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
	records := storage.NewSetupRecords(db)
	record, err := app.NewSetupRecord("1", "2", app.LocaleEnglish)
	if err != nil {
		t.Fatalf("NewSetupRecord: %v", err)
	}
	record.LogForumID = forumID
	if err := records.WriteSetup(t.Context(), record); err != nil {
		t.Fatalf("WriteSetup: %v", err)
	}
}

func TestCompositionRootWiresResultLogAndSendsApartFromRun(t *testing.T) {
	clock := &fixedClock{now: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)}
	dbPath := seedDatabase(t, clock)
	seedLogForum(t, dbPath, "9900")

	published := make(chan struct{})
	delivered := make(chan logFlowMessage, 2)
	srv := &logFlowServer{
		t:         t,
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

	accepted := sampleGoneCandidate(t, "fake")
	rejected := sampleGoneCandidate(t, "fake")
	rejected.SourceURL = "https://jobs.example/bad"
	rejected.Area = ""

	source := &fakeStatusGoneSource{
		name: "fake",
		jobs: []app.RawJob{
			{SourceName: "fake", SourceURL: accepted.SourceURL, Title: accepted.Title, Company: accepted.Company, PublishedAt: accepted.PublishedAt},
			{SourceName: "fake", SourceURL: rejected.SourceURL, Title: rejected.Title, Company: rejected.Company, PublishedAt: rejected.PublishedAt},
		},
	}
	entry := sourceEntry{
		Name:    "fake",
		Label:   "Fake",
		Enabled: true,
		Open: func(*etiquette.Client) (sourceKit, error) {
			return sourceKit{
				Source: source,
				Extract: func(raw app.RawJob) (app.Candidate, error) {
					if raw.SourceURL == rejected.SourceURL {
						return rejected, nil
					}
					return accepted, nil
				},
			}, nil
		},
	}

	wait429Started := make(chan struct{})
	release429 := make(chan struct{})
	var logWaits []time.Duration
	var workerDone sync.WaitGroup
	var gotResultLog app.ResultLogWriter
	var collectionEndedBeforeLog bool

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
			discord.WithLogWait(func(wCtx context.Context, d time.Duration) error {
				logWaits = append(logWaits, d)
				close(wait429Started)
				select {
				case <-release429:
					return nil
				case <-wCtx.Done():
					return wCtx.Err()
				}
			}),
		)
		bot, err := discord.NewBot(runCtx, cfg, store, bundles, emoji, log, allOpts...)
		if err != nil {
			return fmt.Errorf("new bot: %w", err)
		}
		defer bot.Close(runCtx)
		worker, _ := bot.ResultLog().(*discord.LogWorker)
		if worker == nil {
			t.Fatal("expected *discord.LogWorker from bot.ResultLog()")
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
			gotResultLog = deps.ResultLog
			collectErr := make(chan error, 1)
			go func() {
				collectErr <- startCollection(sCtx, deps)
			}()
			select {
			case <-published:
			case <-time.After(2 * time.Second):
				t.Error("timed out waiting for job publication")
			}
			select {
			case <-wait429Started:
			case <-time.After(2 * time.Second):
				t.Error("timed out waiting for log 429 retry wait")
			}
			srv.mu.Lock()
			collectionEndedBeforeLog = len(srv.logMessages) == 0
			srv.mu.Unlock()
			close(release429)
			for range 2 {
				select {
				case <-delivered:
				case <-time.After(2 * time.Second):
					t.Error("timed out waiting for log delivery")
				}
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
	if gotResultLog == nil {
		t.Fatal("expected ResultLog in collectionDeps")
	}
	if !collectionEndedBeforeLog {
		t.Fatal("expected collection/publication to complete without waiting for 429 log retry")
	}
	if !slices.Equal(logWaits, []time.Duration{2 * time.Second}) {
		t.Fatalf("logWaits = %v, want [2s]", logWaits)
	}

	srv.mu.Lock()
	msgs := slices.Clone(srv.logMessages)
	posts := slices.Clone(srv.logPosts)
	srv.mu.Unlock()
	if !slices.Equal(posts, []string{"fake"}) {
		t.Fatalf("log posts = %v, want one named after the source", posts)
	}
	if len(msgs) != 2 {
		t.Fatalf("logMessages = %+v, want 2 messages (one per job)", msgs)
	}
	if !strings.Contains(msgs[0].content, "Result: Rejected\nReason: Missing job area (area-missing)") ||
		!strings.Contains(msgs[1].content, "Result: Published\nReason: Passed the community policy (accepted)\nNotifications queued: 0") {
		t.Fatalf("unexpected log content:\n%s\n---\n%s", msgs[0].content, msgs[1].content)
	}
	const wantFlags = (1 << 2) | (1 << 12)
	for i, msg := range msgs {
		if msg.flags != wantFlags {
			t.Fatalf("message %d flags = %d, want %d", i, msg.flags, wantFlags)
		}
		if parse, ok := msg.allowed["parse"].([]any); !ok || len(parse) != 0 {
			t.Fatalf("message %d allowed_mentions.parse = %v, want []", i, msg.allowed["parse"])
		}
	}
}
