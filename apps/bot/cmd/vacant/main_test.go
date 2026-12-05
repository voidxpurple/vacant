package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"vacant/internal/adapters/config"
)

func lookupFrom(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := m[k]
		return v, ok
	}
}

func TestRunMissingVariable(t *testing.T) {
	var out bytes.Buffer
	code := run(context.Background(), nil, lookupFrom(nil), &out)
	if code == 0 {
		t.Fatal("code = 0, want non-zero")
	}
	if !strings.Contains(out.String(), "DISCORD_TOKEN") {
		t.Errorf("output %q does not name DISCORD_TOKEN", out.String())
	}
}

func TestRunCancelledContext(t *testing.T) {
	const token = "super-secret-token-value"
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out bytes.Buffer
	env := lookupFrom(map[string]string{"DISCORD_TOKEN": token})
	if code := run(ctx, nil, env, &out); code != 0 {
		t.Fatalf("code = %d, want 0; output %q", code, out.String())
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
	env := lookupFrom(map[string]string{
		"DISCORD_TOKEN":  "x",
		"REQUIRE_SALARY": "maybe",
	})
	if code := run(context.Background(), nil, env, &out); code == 0 {
		t.Fatal("code = 0, want non-zero")
	}
}
