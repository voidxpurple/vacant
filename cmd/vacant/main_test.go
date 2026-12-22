package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"vacant/internal/adapters/config"
	"vacant/internal/adapters/discord"
	"vacant/internal/adapters/locale"
	"vacant/internal/app"
)

func lookupFrom(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := m[k]
		return v, ok
	}
}

const token = "super-secret-token-value"

func validEnv(t *testing.T, extra map[string]string) map[string]string {
	t.Helper()
	t.Chdir("../..")
	env := map[string]string{
		"DISCORD_TOKEN": token,
		"DATABASE_PATH": filepath.Join(t.TempDir(), "vacant.db"),
	}
	maps.Copy(env, extra)
	return env
}

type serveCall struct {
	calls   int
	cfg     config.Config
	bundles map[string]app.Messages
	emoji   app.TagEmoji
	opts    []discord.BotOption
	err     error

	record   app.SetupRecord
	recorded bool
	readErr  error
}

func (s *serveCall) serve(
	ctx context.Context,
	cfg config.Config,
	store app.RecordStore,
	bundles map[string]app.Messages,
	emoji app.TagEmoji,
	_ *slog.Logger,
	opts ...discord.BotOption,
) error {
	s.calls++
	s.cfg, s.bundles, s.emoji, s.opts = cfg, bundles, emoji, opts
	s.record, s.recorded, s.readErr = store.ReadSetup(ctx)
	return s.err
}

func TestRunMissingToken(t *testing.T) {
	env := validEnv(t, nil)
	delete(env, "DISCORD_TOKEN")
	fake := &serveCall{}
	var out bytes.Buffer

	code := run(context.Background(), nil, lookupFrom(env), &out, fake.serve)

	if code == 0 {
		t.Fatal("code = 0, want non-zero")
	}
	if !strings.Contains(out.String(), "DISCORD_TOKEN") {
		t.Errorf("output %q does not name DISCORD_TOKEN", out.String())
	}
	if fake.calls != 0 {
		t.Errorf("the Discord side started %d times, want 0", fake.calls)
	}
}

func TestRunInvalidGoneAfterMissedRunsStopsTheStartAndNamesIt(t *testing.T) {
	fake := &serveCall{}
	var out bytes.Buffer
	env := validEnv(t, map[string]string{"GONE_AFTER_MISSED_RUNS": "three"})

	code := run(context.Background(), nil, lookupFrom(env), &out, fake.serve)

	if code == 0 || !strings.Contains(out.String(), "GONE_AFTER_MISSED_RUNS") || fake.calls != 0 {
		t.Fatalf("code = %d, calls = %d, output %q; want a failure naming the variable", code, fake.calls, out.String())
	}
}

func TestRunWithRemovedVariablesWarnsOnceNamingThemAndNoValue(t *testing.T) {
	const value = "value-that-must-not-leak"
	fake := &serveCall{}
	var out bytes.Buffer
	env := validEnv(t, map[string]string{
		"DISCORD_FORUM_CHANNEL_ID": value,
		"DISCORD_APPLICATION_ID":   value,
		"MESSAGE_LOCALE":           "fr",
		"DISCORD_NOTIFY_ROLES":     value,
	})

	code := run(context.Background(), nil, lookupFrom(env), &out, fake.serve)

	if code != 0 || fake.calls != 1 {
		t.Fatalf("code = %d, calls = %d, output %q; want the start", code, fake.calls, out.String())
	}
	got := out.String()
	if n := strings.Count(got, `"level":"WARN"`); n != 1 {
		t.Fatalf("output has %d warnings, want 1:\n%s", n, got)
	}
	for _, name := range []string{"DISCORD_FORUM_CHANNEL_ID", "DISCORD_APPLICATION_ID", "MESSAGE_LOCALE", "DISCORD_NOTIFY_ROLES"} {
		if !strings.Contains(got, name) {
			t.Errorf("output lacks %s:\n%s", name, got)
		}
	}
	if strings.Contains(got, value) || strings.Contains(got, `"fr"`) {
		t.Errorf("output carries a value:\n%s", got)
	}
}

func TestRunWithOnlyTheTokenDoesNotWarn(t *testing.T) {
	var out bytes.Buffer

	code := run(context.Background(), nil, lookupFrom(validEnv(t, nil)), &out, (&serveCall{}).serve)

	if code != 0 || strings.Contains(out.String(), `"level":"WARN"`) {
		t.Fatalf("code = %d, output %q; want no warning", code, out.String())
	}
}

func TestRunOpensTheDatabaseNamedByAPathWithASpaceAndAQuestionMark(t *testing.T) {
	path := filepath.Join(t.TempDir(), "my data?x.db")
	fake := &serveCall{}
	var out bytes.Buffer

	code := run(context.Background(), nil, lookupFrom(validEnv(t, map[string]string{"DATABASE_PATH": path})), &out, fake.serve)

	if code != 0 || fake.calls != 1 {
		t.Fatalf("code = %d, calls = %d, output %q; want the start", code, fake.calls, out.String())
	}
	if info, err := os.Stat(path); err != nil || info.IsDir() {
		t.Errorf("the database file %q was not created: %v", path, err)
	}
}

func TestRunStartsTheDiscordSideWithTheConfigBothBundlesAndTheSetupStore(t *testing.T) {
	fake := &serveCall{}
	var out bytes.Buffer
	env := validEnv(t, map[string]string{"MESSAGE_LOCALE": "fr"})

	code := run(context.Background(), nil, lookupFrom(env), &out, fake.serve)

	if code != 0 || fake.calls != 1 {
		t.Fatalf("code = %d, calls = %d, output %q; want 0 and one start", code, fake.calls, out.String())
	}
	if fake.cfg.GoneAfterMissedRuns != 3 {
		t.Errorf("config = %+v, want the default gone-after setting", fake.cfg)
	}
	for _, name := range []string{app.LocaleEnglish, app.LocalePortuguese} {
		want, err := locale.Load(name)
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if !maps.Equal(fake.bundles[name], want) {
			t.Errorf("bundles[%s] is not the %s bundle", name, name)
		}
	}
	if fake.readErr != nil || fake.recorded || fake.record != (app.SetupRecord{}) {
		t.Errorf("ReadSetup = %+v, %v, %v; want no record in a new database", fake.record, fake.recorded, fake.readErr)
	}
	if got := fake.emoji.Of("post.tag.area.backend"); got != "\U0001F529" {
		t.Errorf("backend emoji = %q, want the one of the table", got)
	}
	got := out.String()
	for _, msg := range []string{"bot starting", "bot stopped"} {
		if !strings.Contains(got, msg) {
			t.Errorf("output %q lacks message %q", got, msg)
		}
	}
	if strings.Contains(got, token) {
		t.Errorf("output leaks the secret: %q", got)
	}
}

func TestRunStopsWhenTheDatabaseCannotBeOpened(t *testing.T) {
	fake := &serveCall{}
	var out bytes.Buffer
	env := validEnv(t, map[string]string{"DATABASE_PATH": filepath.Join(t.TempDir(), "missing", "vacant.db")})

	code := run(context.Background(), nil, lookupFrom(env), &out, fake.serve)

	if code == 0 || fake.calls != 0 || !strings.Contains(out.String(), "DATABASE_PATH") {
		t.Fatalf("code = %d, calls = %d, output %q; want a failure naming DATABASE_PATH", code, fake.calls, out.String())
	}
}

func TestRunReportsAFailureOfTheDiscordSideWithoutTheSecret(t *testing.T) {
	fake := &serveCall{err: errors.New("connect failed for " + token)}
	var out bytes.Buffer

	code := run(context.Background(), nil, lookupFrom(validEnv(t, nil)), &out, fake.serve)

	if code == 0 {
		t.Fatal("code = 0, want non-zero")
	}
	got := out.String()
	if !strings.Contains(got, "connect failed") || strings.Contains(got, token) {
		t.Errorf("output %q must name the failure and hide the secret", got)
	}
}

func TestNewLoggerRedactsToken(t *testing.T) {
	const canary = "canary-token-0123456789"
	cfg := config.Config{DiscordToken: config.NewSecret(canary)}
	var out bytes.Buffer
	log := newLogger(&out, slog.LevelInfo, cfg)

	log.Info(canary)
	log.Info("plain attr", "value", canary)
	log.Info("error attr", "err", errors.New("failed with "+canary))

	got := out.String()
	if strings.Contains(got, canary) {
		t.Errorf("output leaks the token: %q", got)
	}
	if !strings.Contains(got, "[REDACTED]") {
		t.Errorf("output has no [REDACTED] marker: %q", got)
	}
}

func TestRunWithSignalsFailsFast(t *testing.T) {
	var out bytes.Buffer
	if code := runWithSignals(nil, lookupFrom(nil), &out); code == 0 {
		t.Fatal("code = 0, want non-zero")
	}
}

func TestRunPassesSearchRepositorySoBotRegistersJobsCommand(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/applications/@me") {
			if err := json.NewEncoder(w).Encode(map[string]string{"id": "500", "name": "vacant"}); err != nil {
				t.Errorf("write application: %v", err)
			}
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	var out bytes.Buffer
	var roots []string
	serve := func(
		ctx context.Context,
		cfg config.Config,
		store app.RecordStore,
		bundles map[string]app.Messages,
		emoji app.TagEmoji,
		log *slog.Logger,
		opts ...discord.BotOption,
	) error {
		bot, err := discord.NewBot(ctx, cfg, store, bundles, emoji, log,
			append(opts, discord.WithRESTURL(srv.URL))...)
		if err != nil {
			return fmt.Errorf("new bot: %w", err)
		}
		defer bot.Close(ctx)
		roots = bot.CommandRoots()
		return nil
	}

	code := run(context.Background(), nil, lookupFrom(validEnv(t, nil)), &out, serve)
	if code != 0 {
		t.Fatalf("code = %d, output = %q", code, out.String())
	}
	if !slices.Contains(roots, discord.SearchRoot) {
		t.Fatalf("roots = %v, want %q", roots, discord.SearchRoot)
	}
	if !slices.Contains(roots, discord.NotifyRoot) {
		t.Fatalf("roots = %v, want %q", roots, discord.NotifyRoot)
	}
}

func TestRunStopsWhenLanguagePolicyCannotBeLoaded(t *testing.T) {
	t.Chdir(t.TempDir())
	fake := &serveCall{}
	var out bytes.Buffer
	env := map[string]string{
		"DISCORD_TOKEN": token,
		"DATABASE_PATH": filepath.Join(t.TempDir(), "vacant.db"),
	}

	code := run(context.Background(), nil, lookupFrom(env), &out, fake.serve)

	if code == 0 || fake.calls != 0 || !strings.Contains(out.String(), "cannot load the language policy") {
		t.Fatalf("code = %d, calls = %d, output = %q; want policy load failure", code, fake.calls, out.String())
	}
}

func TestRunStartsHealthServerWithDiscordAndStorageProbes(t *testing.T) {
	var out bytes.Buffer
	var report app.HealthReport
	checked := make(chan struct{})
	rt := defaultCollectionRuntime()
	rt.HealthAddr = "127.0.0.1:0"
	rt.HTTPServe = func(ctx context.Context, _ string, health *app.Health, _ *slog.Logger) error {
		report = health.Check(ctx)
		close(checked)
		<-ctx.Done()
		return nil
	}
	serve := func(
		ctx context.Context,
		cfg config.Config,
		store app.RecordStore,
		bundles map[string]app.Messages,
		emoji app.TagEmoji,
		log *slog.Logger,
		opts ...discord.BotOption,
	) error {
		<-checked
		return (&serveCall{}).serve(ctx, cfg, store, bundles, emoji, log, opts...)
	}

	code := runWith(context.Background(), nil, lookupFrom(validEnv(t, nil)), &out, serve, rt)
	if code != 0 {
		t.Fatalf("code = %d, output = %q", code, out.String())
	}
	if report.OK() || len(report.Checks) != 2 {
		t.Fatalf("report = %+v, want 2 checks with discord down before gateway ready", report)
	}
	if report.Checks[0].Name != "discord" || report.Checks[0].Up {
		t.Errorf("check[0] = %+v, want discord down", report.Checks[0])
	}
	if report.Checks[1].Name != "storage" || !report.Checks[1].Up {
		t.Errorf("check[1] = %+v, want storage up", report.Checks[1])
	}
}
