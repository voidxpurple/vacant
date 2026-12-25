package main

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"vacant/internal/adapters/config"
	"vacant/internal/adapters/discord"
	"vacant/internal/adapters/storage"
	"vacant/internal/app"
	"vacant/internal/domain"
)

func seedCountedDay(t *testing.T, dbPath string, clock app.Clock) {
	t.Helper()
	ctx := t.Context()
	db, err := storage.Open(ctx, storage.DSN(dbPath))
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Errorf("db.Close: %v", err)
		}
	}()
	filters := storage.NewMemberFilterRepository(db, clock)
	jobs := storage.NewJobRepository(db, clock)
	for userID, areas := range map[string][]domain.Area{
		"1001": {domain.AreaBackend},
		"1002": {domain.AreaBackend, domain.AreaFrontend},
	} {
		if err := filters.ReplaceAreas(ctx, userID, areas); err != nil {
			t.Fatalf("ReplaceAreas %s: %v", userID, err)
		}
	}
	fingerprints := map[domain.Area]domain.Fingerprint{}
	for _, area := range []domain.Area{domain.AreaBackend, domain.AreaFrontend} {
		candidate := sampleGoneCandidate(t, "fake")
		candidate.Area = area
		candidate.SourceURL = "https://jobs.example/" + string(area)
		job, err := domain.NewJob(candidate.JobCandidate)
		if err != nil {
			t.Fatalf("NewJob: %v", err)
		}
		if err := jobs.SaveJob(ctx, job); err != nil {
			t.Fatalf("SaveJob: %v", err)
		}
		recordThread(t, jobs, job.Fingerprint(), "thread-"+string(area))
		fingerprints[area] = job.Fingerprint()
	}
	for _, sent := range []struct {
		userID  string
		area    domain.Area
		outcome app.DMOutcome
	}{
		{"1001", domain.AreaBackend, app.DMDelivered},
		{"1002", domain.AreaBackend, app.DMDelivered},
		{"1002", domain.AreaFrontend, app.DMRefused},
	} {
		if err := filters.SettlePendingDM(ctx, sent.userID, fingerprints[sent.area], sent.outcome); err != nil {
			t.Fatalf("SettlePendingDM: %v", err)
		}
	}
}

func runUntilSummary(
	t *testing.T, env map[string]string, url string, clock app.Clock, wait app.DayWait, delivered <-chan logFlowMessage,
) string {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	serve := func(
		runCtx context.Context,
		cfg config.Config,
		store app.RecordStore,
		bundles map[string]app.Messages,
		emoji app.TagEmoji,
		log *slog.Logger,
		opts ...discord.BotOption,
	) error {
		bot, err := discord.NewBot(runCtx, cfg, store, bundles, emoji, log, append(opts, discord.WithRESTURL(url))...)
		if err != nil {
			return fmt.Errorf("new bot: %w", err)
		}
		defer bot.Close(runCtx)
		worker, _ := bot.ResultLog().(*discord.LogWorker)
		if worker == nil {
			t.Fatal("expected *discord.LogWorker from bot.ResultLog()")
		}
		bot.RunStarted(runCtx)
		worker.Run(runCtx)
		return nil
	}
	var summary string
	var received sync.WaitGroup
	received.Add(1)
	go func() {
		defer received.Done()
		defer cancel()
		select {
		case message := <-delivered:
			summary = message.content
		case <-time.After(5 * time.Second):
			t.Error("timed out waiting for the summary")
		}
	}()

	var out bytes.Buffer
	code := runWith(ctx, nil, lookupFrom(env), &out, serve,
		collectionRuntime{
			Entries: approvedSources(),
			Clock:   clock,
			DayWait: wait,
			Starter: func(context.Context, collectionDeps) error { return nil },
		})
	received.Wait()
	if code != 0 {
		t.Fatalf("code = %d, output:\n%s", code, out.String())
	}
	clockValues := regexp.MustCompile(`"(time|file)":"[^"]*"`)
	for _, userID := range []string{"1001", "1002"} {
		if strings.Contains(clockValues.ReplaceAllString(out.String(), "")+summary, userID) {
			t.Fatalf("user id %s leaked in %q or %s", userID, summary, out.String())
		}
	}
	return summary
}

func TestCompositionRootSendsEachDaySummaryOnceAlsoAfterARestart(t *testing.T) {
	clock := &fixedClock{now: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)}
	dbPath := seedDatabase(t, clock)
	seedLogForum(t, dbPath, "9900")
	seedCountedDay(t, dbPath, clock)
	env := validEnv(t, map[string]string{"DATABASE_PATH": dbPath})
	delivered := make(chan logFlowMessage, 4)
	srv := &logFlowServer{t: t, rateLimited: true, delivered: delivered}
	httpSrv := httptest.NewServer(srv)
	defer httpSrv.Close()
	untilStopped := func(ctx context.Context, _ time.Duration) error {
		<-ctx.Done()
		return ctx.Err()
	}

	clock.advance(24 * time.Hour)
	first := runUntilSummary(t, env, httpSrv.URL, clock, untilStopped, delivered)
	want := "Day (UTC): 2026-12-22\nMembers with a saved filter: 2\nNotifications queued: 3\n" +
		"Notifications delivered: 2\nNotifications refused (direct messages closed): 1"
	if first != want {
		t.Fatalf("summary = %q, want %q", first, want)
	}

	dayPassed := false
	oneDay := func(ctx context.Context, d time.Duration) error {
		if dayPassed {
			return untilStopped(ctx, d)
		}
		dayPassed = true
		clock.advance(d)
		return nil
	}
	second := runUntilSummary(t, env, httpSrv.URL, clock, oneDay, delivered)
	if !strings.HasPrefix(second, "Day (UTC): 2026-12-23\nMembers with a saved filter: 2\nNotifications queued: 0\n") {
		t.Fatalf("summary after the restart = %q, want only the day that ended since", second)
	}
	srv.mu.Lock()
	defer srv.mu.Unlock()
	if !slices.Equal(srv.logPosts, []string{"Daily notification summary"}) || len(srv.logMessages) != 2 {
		t.Fatalf("posts = %v, messages = %+v; want one post with two summaries", srv.logPosts, srv.logMessages)
	}
}
