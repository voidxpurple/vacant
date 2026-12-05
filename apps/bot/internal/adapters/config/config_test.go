package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"testing"
)

const testSecret = "s3cr3t-value"

func lookupFrom(env map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		v, ok := env[key]
		return v, ok
	}
}

func TestLoad(t *testing.T) {
	tests := []struct {
		name        string
		env         map[string]string
		wantErr     string
		wantSalary  bool
		wantRevealS string
	}{
		{
			name:    "missing token names the variable",
			env:     map[string]string{},
			wantErr: "DISCORD_TOKEN",
		},
		{
			name:    "empty token names the variable",
			env:     map[string]string{"DISCORD_TOKEN": ""},
			wantErr: "DISCORD_TOKEN",
		},
		{
			name:        "require salary defaults to true",
			env:         map[string]string{"DISCORD_TOKEN": testSecret},
			wantSalary:  true,
			wantRevealS: testSecret,
		},
		{
			name: "require salary false",
			env: map[string]string{
				"DISCORD_TOKEN":  testSecret,
				"REQUIRE_SALARY": "false",
			},
			wantSalary:  false,
			wantRevealS: testSecret,
		},
		{
			name: "require salary true",
			env: map[string]string{
				"DISCORD_TOKEN":  testSecret,
				"REQUIRE_SALARY": "true",
			},
			wantSalary:  true,
			wantRevealS: testSecret,
		},
		{
			name: "invalid require salary names the variable",
			env: map[string]string{
				"DISCORD_TOKEN":  testSecret,
				"REQUIRE_SALARY": "maybe",
			},
			wantErr: "REQUIRE_SALARY",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Load(lookupFrom(tt.env))
			if tt.wantErr != "" {
				if err == nil {
					t.Fatal("want an error, got nil")
				}
				var verr *VariableError
				if !errors.As(err, &verr) {
					t.Fatalf("error %v is not a *VariableError", err)
				}
				if verr.Name != tt.wantErr {
					t.Fatalf("error names %q, want %q", verr.Name, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if cfg.RequireSalary != tt.wantSalary {
				t.Errorf("RequireSalary = %v, want %v",
					cfg.RequireSalary, tt.wantSalary)
			}
			if got := cfg.DiscordToken.Reveal(); got != tt.wantRevealS {
				t.Errorf("Reveal = %q, want %q", got, tt.wantRevealS)
			}
		})
	}
}

func TestLoadErrorCarriesNoValue(t *testing.T) {
	const raw = "maybe-raw-value"
	cfg, err := Load(lookupFrom(map[string]string{
		"DISCORD_TOKEN":  testSecret,
		"REQUIRE_SALARY": raw,
	}))
	if err == nil {
		t.Fatal("want an error, got nil")
	}
	if cfg != (Config{}) {
		t.Errorf("Config on error = %+v, want zero", cfg)
	}
	if text := fmt.Sprint(err); strings.Contains(text, raw) {
		t.Errorf("error text carries the raw value: %q", text)
	}
	var numErr *strconv.NumError
	if errors.As(err, &numErr) {
		t.Errorf("error exposes the strconv cause: %v", numErr)
	}
}

func TestConfigIsRedacted(t *testing.T) {
	cfg := Config{DiscordToken: NewSecret(testSecret), RequireSalary: true}
	for _, verb := range []string{"%v", "%+v", "%#v"} {
		for name, v := range map[string]any{"value": cfg, "pointer": &cfg} {
			out := fmt.Sprintf(verb, v)
			if strings.Contains(out, testSecret) {
				t.Errorf("%s with %s leaks the secret: %q", name, verb, out)
			}
			if !strings.Contains(out, redacted) {
				t.Errorf("%s with %s = %q, want it redacted", name, verb, out)
			}
		}
	}
}

func TestSecretIsRedacted(t *testing.T) {
	s := NewSecret(testSecret)
	var sink strings.Builder
	slog.New(slog.NewTextHandler(&sink, nil)).Info("x", "field", s)
	jsonOut, err := json.Marshal(struct{ Field Secret }{s})
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	outputs := map[string]string{
		"%v":     fmt.Sprintf("%v", s),
		"%s":     fmt.Sprintf("%s", s),
		"%+v":    fmt.Sprintf("%+v", s),
		"%#v":    fmt.Sprintf("%#v", s),
		"%q":     fmt.Sprintf("%q", s),
		"%v ptr": fmt.Sprintf("%v", &s),
		"struct": fmt.Sprintf("%+v", struct{ Field Secret }{s}),
		"json":   string(jsonOut),
		"slog":   sink.String(),
	}
	for name, out := range outputs {
		if strings.Contains(out, testSecret) {
			t.Errorf("%s leaks the secret: %q", name, out)
		}
		if !strings.Contains(out, redacted) {
			t.Errorf("%s = %q, want it redacted", name, out)
		}
	}
}
