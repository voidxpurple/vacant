package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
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

func discordEnv(extra map[string]string) map[string]string {
	env := map[string]string{
		"DISCORD_TOKEN":            testSecret,
		"DISCORD_FORUM_CHANNEL_ID": "1000",
		"DISCORD_APPLICATION_ID":   "500",
	}
	maps.Copy(env, extra)
	return env
}

func TestLoadReadsTheDiscordIdsAndTheBundleChoice(t *testing.T) {
	cfg, err := Load(lookupFrom(discordEnv(nil)))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.ForumChannelID != 1000 || cfg.ApplicationID != 500 {
		t.Fatalf("ids = %d, %d; want 1000, 500", cfg.ForumChannelID, cfg.ApplicationID)
	}
	if cfg.MessageLocale != "pt-BR" {
		t.Fatalf("MessageLocale = %q, want the default pt-BR", cfg.MessageLocale)
	}
	cfg, err = Load(lookupFrom(discordEnv(map[string]string{"MESSAGE_LOCALE": "en"})))
	if err != nil || cfg.MessageLocale != "en" {
		t.Fatalf("Load = %+v, %v; want the en bundle", cfg, err)
	}
}

func TestLoadNamesTheDiscordKeyThatIsMissingOrInvalid(t *testing.T) {
	cases := map[string]map[string]string{
		"DISCORD_FORUM_CHANNEL_ID": {"DISCORD_FORUM_CHANNEL_ID": ""},
		"DISCORD_APPLICATION_ID":   {"DISCORD_APPLICATION_ID": "0"},
		"MESSAGE_LOCALE":           {"MESSAGE_LOCALE": "fr"},
	}
	for name, extra := range cases {
		t.Run(name, func(t *testing.T) {
			cfg, err := Load(lookupFrom(discordEnv(extra)))
			var verr *VariableError
			if !errors.As(err, &verr) || verr.Name != name || cfg != (Config{}) {
				t.Fatalf("Load = %+v, %v; want a VariableError naming %s and no config", cfg, err, name)
			}
		})
	}
	for _, name := range []string{"DISCORD_FORUM_CHANNEL_ID", "DISCORD_APPLICATION_ID"} {
		t.Run(name+" missing", func(t *testing.T) {
			env := discordEnv(nil)
			delete(env, name)
			cfg, err := Load(lookupFrom(env))
			var verr *VariableError
			if !errors.As(err, &verr) || verr.Name != name || cfg != (Config{}) {
				t.Fatalf("Load = %+v, %v; want a VariableError naming %s and no config", cfg, err, name)
			}
		})
	}
}

func TestLoadRejectsAnIdOutOfRangeWithoutEchoingIt(t *testing.T) {
	const raw = "99999999999999999999999"
	cfg, err := Load(lookupFrom(discordEnv(map[string]string{"DISCORD_FORUM_CHANNEL_ID": raw})))
	var verr *VariableError
	if !errors.As(err, &verr) || verr.Name != "DISCORD_FORUM_CHANNEL_ID" || cfg != (Config{}) {
		t.Fatalf("Load = %+v, %v; want a VariableError naming the key", cfg, err)
	}
	if text := fmt.Sprint(err); strings.Contains(text, raw) {
		t.Fatalf("error text carries the raw value: %q", text)
	}
}

func TestLoad(t *testing.T) {
	tests := []struct {
		name        string
		env         map[string]string
		wantErr     string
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
			name:        "valid environment",
			env:         discordEnv(nil),
			wantRevealS: testSecret,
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
			if got := cfg.DiscordToken.Reveal(); got != tt.wantRevealS {
				t.Errorf("Reveal = %q, want %q", got, tt.wantRevealS)
			}
		})
	}
}

func TestLoadErrorCarriesNoValue(t *testing.T) {
	const raw = "maybe-raw-value"
	cfg, err := Load(lookupFrom(discordEnv(map[string]string{"MESSAGE_LOCALE": raw})))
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
	cfg := Config{DiscordToken: NewSecret(testSecret)}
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
