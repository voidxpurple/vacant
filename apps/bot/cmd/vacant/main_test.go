package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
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
	if strings.Contains(out.String(), token) {
		t.Errorf("output leaks the secret: %q", out.String())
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
