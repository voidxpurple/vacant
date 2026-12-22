package main

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"vacant/internal/adapters/config"
	"vacant/internal/adapters/discord"
	"vacant/internal/adapters/httpserver"
	"vacant/internal/app"
	"vacant/internal/testkit"
)

func TestRunAnswers503NamingDiscordWhileTheStartWaitsAndStopsCleanly(t *testing.T) {
	limited := testkit.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var out bytes.Buffer
	var health *app.Health
	ready := make(chan struct{})
	rt := defaultCollectionRuntime()
	rt.HTTPServe = func(ctx context.Context, _ string, h *app.Health, _ *slog.Logger) error {
		health = h
		close(ready)
		<-ctx.Done()
		return nil
	}
	answer := httptest.NewRecorder()
	serve := func(
		ctx context.Context,
		cfg config.Config,
		store app.RecordStore,
		bundles map[string]app.Messages,
		emoji app.TagEmoji,
		log *slog.Logger,
		opts ...discord.BotOption,
	) error {
		<-ready
		err := discord.Serve(ctx, cfg, store, bundles, emoji, log, append(opts,
			discord.WithRESTURL(limited.URL),
			discord.WithStartWait(func(waitCtx context.Context, d time.Duration) error {
				request := httptest.NewRequestWithContext(waitCtx, http.MethodGet, "/health", nil)
				httpserver.NewHandler(health, log).ServeHTTP(answer, request)
				cancel()
				return discord.Sleep(waitCtx, d)
			}))...)
		if err != nil {
			return fmt.Errorf("serve: %w", err)
		}
		return nil
	}

	code := runWith(ctx, nil, lookupFrom(validEnv(t, nil)), &out, serve, rt)

	if code != 0 {
		t.Fatalf("code = %d, output = %q; want a clean stop", code, out.String())
	}
	if answer.Code != http.StatusServiceUnavailable || !strings.Contains(answer.Body.String(), `"discord":"down"`) {
		t.Fatalf("health = %d %s, want 503 naming discord", answer.Code, answer.Body)
	}
	if strings.Contains(out.String(), token) {
		t.Fatalf("output leaks the token: %q", out.String())
	}
}
