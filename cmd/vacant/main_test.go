package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"maps"
	"path/filepath"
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
	env := map[string]string{
		"DISCORD_TOKEN":            token,
		"DISCORD_FORUM_CHANNEL_ID": "1000",
		"DISCORD_APPLICATION_ID":   "500",
		"DATABASE_PATH":            filepath.Join(t.TempDir(), "vacant.db"),
	}
	maps.Copy(env, extra)
	return env
}

type serveCall struct {
	calls   int
	cfg     config.Config
	bundles map[string]app.Messages
	emoji   app.TagEmoji
	err     error

	record   app.SetupRecord
	recorded bool
	readErr  error
}

func (s *serveCall) serve(
	ctx context.Context,
	cfg config.Config,
	store app.SetupStore,
	bundles map[string]app.Messages,
	emoji app.TagEmoji,
	_ *slog.Logger,
	_ ...discord.BotOption,
) error {
	s.calls++
	s.cfg, s.bundles, s.emoji = cfg, bundles, emoji
	s.record, s.recorded, s.readErr = store.ReadSetup(ctx)
	return s.err
}

func TestRunMissingVariable(t *testing.T) {
	for _, name := range []string{
		"DISCORD_TOKEN", "DISCORD_FORUM_CHANNEL_ID", "DISCORD_APPLICATION_ID",
	} {
		t.Run(name, func(t *testing.T) {
			env := validEnv(t, nil)
			delete(env, name)
			fake := &serveCall{}
			var out bytes.Buffer

			code := run(context.Background(), nil, lookupFrom(env), &out, fake.serve)

			if code == 0 {
				t.Fatal("code = 0, want non-zero")
			}
			if !strings.Contains(out.String(), name) {
				t.Errorf("output %q does not name %s", out.String(), name)
			}
			if fake.calls != 0 {
				t.Errorf("the Discord side started %d times, want 0", fake.calls)
			}
		})
	}
}

func TestRunInvalidDiscordKeysStopTheStartAndNameTheKey(t *testing.T) {
	cases := map[string]map[string]string{
		"DISCORD_FORUM_CHANNEL_ID": {"DISCORD_FORUM_CHANNEL_ID": "forum"},
		"DISCORD_APPLICATION_ID":   {"DISCORD_APPLICATION_ID": "0"},
	}
	for name, extra := range cases {
		t.Run(name, func(t *testing.T) {
			fake := &serveCall{}
			var out bytes.Buffer

			code := run(context.Background(), nil, lookupFrom(validEnv(t, extra)), &out, fake.serve)

			if code == 0 || !strings.Contains(out.String(), name) || fake.calls != 0 {
				t.Fatalf("code = %d, calls = %d, output %q; want a failure naming %s", code, fake.calls, out.String(), name)
			}
		})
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
	if fake.cfg.ForumChannelID != 1000 || fake.cfg.ApplicationID != 500 {
		t.Errorf("config = %+v, want the two ids", fake.cfg)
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

func TestRunInvalidVariable(t *testing.T) {
	var out bytes.Buffer
	env := lookupFrom(validEnv(t, map[string]string{"DISCORD_APPLICATION_ID": "maybe"}))
	if code := run(context.Background(), nil, env, &out, (&serveCall{}).serve); code == 0 {
		t.Fatal("code = 0, want non-zero")
	}
}
