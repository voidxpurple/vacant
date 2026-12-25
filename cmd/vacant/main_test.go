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

func localB2Server(t *testing.T, bucketName string, uploaded chan<- string) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/b2api/v4/b2_authorize_account":
			if err := json.NewEncoder(w).Encode(map[string]any{
				"authorizationToken": "acct-token",
				"apiInfo": map[string]any{
					"storageApi": map[string]any{
						"apiUrl": srv.URL,
						"allowed": map[string]any{
							"buckets": []map[string]string{{"id": "b-1", "name": bucketName}},
						},
					},
				},
			}); err != nil {
				t.Errorf("encode authorize: %v", err)
			}
		case "/b2api/v4/b2_get_upload_url":
			if err := json.NewEncoder(w).Encode(map[string]string{
				"uploadUrl":          srv.URL + "/upload",
				"authorizationToken": "up-token",
			}); err != nil {
				t.Errorf("encode upload url: %v", err)
			}
		case "/upload":
			if uploaded != nil {
				select {
				case uploaded <- r.Header.Get("X-Bz-File-Name"):
				default:
				}
			}
			if err := json.NewEncoder(w).Encode(map[string]string{"fileId": "f-1"}); err != nil {
				t.Errorf("encode upload: %v", err)
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestRunWithRemovedVariablesWarnsOnceNamingThemAndNoValue(t *testing.T) {
	const value = "value-that-must-not-leak"
	srv := localB2Server(t, "vacant-backups", nil)
	rt := defaultCollectionRuntime()
	rt.B2AuthURL = srv.URL + "/b2api/v4/b2_authorize_account"
	rt.B2Transport = srv.Client().Transport
	fake := &serveCall{}
	var out bytes.Buffer
	env := validEnv(t, map[string]string{
		"DISCORD_FORUM_CHANNEL_ID": value,
		"DISCORD_APPLICATION_ID":   value,
		"MESSAGE_LOCALE":           "fr",
		"DISCORD_NOTIFY_ROLES":     value,
		"B2_KEY_ID":                "b2-key-id",
		"B2_APPLICATION_KEY":       "b2-app-key",
		"B2_BUCKET":                "vacant-backups",
	})

	code := runWith(context.Background(), nil, lookupFrom(env), &out, fake.serve, rt)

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

func TestRunWithB2UnsetWarnsOnceAtStart(t *testing.T) {
	var out bytes.Buffer

	code := run(context.Background(), nil, lookupFrom(validEnv(t, nil)), &out, (&serveCall{}).serve)

	if code != 0 {
		t.Fatalf("code = %d, output %q; want 0", code, out.String())
	}
	if n := strings.Count(out.String(), `"level":"WARN"`); n != 1 {
		t.Fatalf("output has %d warnings, want 1:\n%s", n, out.String())
	}
}

func TestRunWithB2ConfiguredDoesNotWarnAndUploadsStartupSnapshot(t *testing.T) {
	uploaded := make(chan string, 1)
	srv := localB2Server(t, "vacant-backups", uploaded)
	rt := defaultCollectionRuntime()
	rt.B2AuthURL = srv.URL + "/b2api/v4/b2_authorize_account"
	rt.B2Transport = srv.Client().Transport
	var out bytes.Buffer
	env := validEnv(t, map[string]string{
		"B2_KEY_ID":          "b2-key-id",
		"B2_APPLICATION_KEY": "b2-app-key",
		"B2_BUCKET":          "vacant-backups",
	})
	seedSetupFile(t, env["DATABASE_PATH"], "guild")
	serve := func(
		ctx context.Context,
		cfg config.Config,
		store app.RecordStore,
		bundles map[string]app.Messages,
		emoji app.TagEmoji,
		log *slog.Logger,
		opts ...discord.BotOption,
	) error {
		select {
		case name := <-uploaded:
			if !strings.HasPrefix(name, "vacant-") {
				t.Errorf("uploaded file = %q, want vacant-*", name)
			}
		case <-ctx.Done():
			return ctx.Err()
		}
		return (&serveCall{}).serve(ctx, cfg, store, bundles, emoji, log, opts...)
	}

	code := runWith(context.Background(), nil, lookupFrom(env), &out, serve, rt)

	if code != 0 || strings.Contains(out.String(), `"level":"WARN"`) {
		t.Fatalf("code = %d, output %q; want no warning", code, out.String())
	}
	for _, secret := range []string{"b2-key-id", "b2-app-key"} {
		if strings.Contains(out.String(), secret) {
			t.Errorf("output leaks %q", secret)
		}
	}
}

func TestRunWithPartlySetB2StopsStartAndRedactsValues(t *testing.T) {
	const canaryKey = "canary-b2-key-id"
	fake := &serveCall{}
	var out bytes.Buffer
	env := validEnv(t, map[string]string{"B2_KEY_ID": canaryKey})

	code := run(context.Background(), nil, lookupFrom(env), &out, fake.serve)

	if code == 0 || fake.calls != 0 {
		t.Fatalf("code = %d, calls = %d, output %q; want failure before Discord", code, fake.calls, out.String())
	}
	got := out.String()
	for _, want := range []string{"B2_APPLICATION_KEY", "B2_BUCKET"} {
		if !strings.Contains(got, want) {
			t.Errorf("output %q does not name %s", got, want)
		}
	}
	if strings.Contains(got, canaryKey) {
		t.Errorf("output %q leaks B2_KEY_ID", got)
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

func TestNewLoggerRedactsTokenAndB2Credentials(t *testing.T) {
	const canary = "canary-token-0123456789"
	const b2KeyID = "canary-b2-key-id-123"
	const b2AppKey = "canary-b2-app-key-456"
	cfg := config.Config{
		DiscordToken:     config.NewSecret(canary),
		B2KeyID:          config.NewSecret(b2KeyID),
		B2ApplicationKey: config.NewSecret(b2AppKey),
	}
	var out bytes.Buffer
	log := newLogger(&out, slog.LevelInfo, cfg)

	log.Info(canary + " " + b2KeyID + " " + b2AppKey)
	log.Info("plain attr", "value", canary, "id", b2KeyID, "app", b2AppKey)
	log.Info("error attr", "err", errors.New("failed with "+canary+" "+b2KeyID+" "+b2AppKey))

	got := out.String()
	for _, secret := range []string{canary, b2KeyID, b2AppKey} {
		if strings.Contains(got, secret) {
			t.Errorf("output leaks %q: %q", secret, got)
		}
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
