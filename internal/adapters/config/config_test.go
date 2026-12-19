package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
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

func tokenEnv(extra map[string]string) map[string]string {
	env := map[string]string{"DISCORD_TOKEN": testSecret}
	maps.Copy(env, extra)
	return env
}

func TestLoadWithOnlyTheToken(t *testing.T) {
	cfg, err := Load(lookupFrom(tokenEnv(nil)))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := cfg.DiscordToken.Reveal(); got != testSecret {
		t.Errorf("Reveal = %q, want %q", got, testSecret)
	}
	if cfg.DatabasePath != "vacant.db" {
		t.Errorf("DatabasePath = %q, want vacant.db", cfg.DatabasePath)
	}
	if cfg.GoneAfterMissedRuns != 3 {
		t.Errorf("GoneAfterMissedRuns = %d, want 3", cfg.GoneAfterMissedRuns)
	}
}

func TestLoadIgnoresTheRemovedVariables(t *testing.T) {
	extra := map[string]string{
		"DISCORD_FORUM_CHANNEL_ID": "not-a-number",
		"DISCORD_APPLICATION_ID":   "0",
		"MESSAGE_LOCALE":           "fr",
		"DISCORD_NOTIFY_ROLES":     "x",
	}
	want, err := Load(lookupFrom(tokenEnv(nil)))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	got, err := Load(lookupFrom(tokenEnv(extra)))
	if err != nil {
		t.Fatalf("Load with the removed variables: %v", err)
	}
	if got.DiscordToken.Reveal() != want.DiscordToken.Reveal() ||
		got.DatabasePath != want.DatabasePath ||
		got.GoneAfterMissedRuns != want.GoneAfterMissedRuns {
		t.Errorf("Load = %+v, want %+v", got, want)
	}
}

func TestRemovedVariablesNamesTheOnesThatAreSet(t *testing.T) {
	const value = "value-that-must-not-leak"
	env := tokenEnv(map[string]string{
		"DISCORD_FORUM_CHANNEL_ID": value,
		"MESSAGE_LOCALE":           "",
		"DISCORD_NOTIFY_ROLES":     value,
	})

	got := RemovedVariables(lookupFrom(env))

	want := []string{"DISCORD_FORUM_CHANNEL_ID", "DISCORD_NOTIFY_ROLES", "MESSAGE_LOCALE"}
	if !slices.Equal(got, want) {
		t.Errorf("RemovedVariables = %v, want %v", got, want)
	}
	if strings.Contains(strings.Join(got, " "), value) {
		t.Errorf("RemovedVariables carries a value: %v", got)
	}
}

func TestRemovedVariablesIsEmptyWithOnlyTheToken(t *testing.T) {
	if got := RemovedVariables(lookupFrom(tokenEnv(nil))); len(got) != 0 {
		t.Errorf("RemovedVariables = %v, want none", got)
	}
}

func TestLoadNamesTheTokenWhenItIsMissingOrEmpty(t *testing.T) {
	for name, env := range map[string]map[string]string{
		"missing": {},
		"empty":   {"DISCORD_TOKEN": ""},
	} {
		t.Run(name, func(t *testing.T) {
			cfg, err := Load(lookupFrom(env))
			var verr *VariableError
			if !errors.As(err, &verr) || verr.Name != "DISCORD_TOKEN" {
				t.Fatalf("Load = %+v, %v; want a VariableError naming DISCORD_TOKEN", cfg, err)
			}
			if cfg != (Config{}) {
				t.Errorf("Config on error = %+v, want zero", cfg)
			}
		})
	}
}

func TestLoadDatabasePath(t *testing.T) {
	cases := map[string]struct {
		env  map[string]string
		want string
	}{
		"missing": {nil, "vacant.db"},
		"empty":   {map[string]string{"DATABASE_PATH": ""}, "vacant.db"},
		"set":     {map[string]string{"DATABASE_PATH": "/data/vacant.db"}, "/data/vacant.db"},
		"odd":     {map[string]string{"DATABASE_PATH": "/my data/v?x#y.db"}, "/my data/v?x#y.db"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			cfg, err := Load(lookupFrom(tokenEnv(tc.env)))
			if err != nil || cfg.DatabasePath != tc.want {
				t.Fatalf("Load = %q, %v; want %q", cfg.DatabasePath, err, tc.want)
			}
		})
	}
}

func TestLoadGoneAfterMissedRuns(t *testing.T) {
	for raw, want := range map[string]int{"": 3, "1": 1, "5": 5} {
		cfg, err := Load(lookupFrom(tokenEnv(map[string]string{"GONE_AFTER_MISSED_RUNS": raw})))
		if err != nil || cfg.GoneAfterMissedRuns != want {
			t.Errorf("GONE_AFTER_MISSED_RUNS=%q: Load = %d, %v; want %d", raw, cfg.GoneAfterMissedRuns, err, want)
		}
	}
}

func TestLoadRejectsAnInvalidGoneAfterMissedRunsWithoutEchoingIt(t *testing.T) {
	for _, raw := range []string{"0", "-1", "three", "99999999999999999999999"} {
		cfg, err := Load(lookupFrom(tokenEnv(map[string]string{"GONE_AFTER_MISSED_RUNS": raw})))
		var verr *VariableError
		if !errors.As(err, &verr) || verr.Name != "GONE_AFTER_MISSED_RUNS" || cfg != (Config{}) {
			t.Fatalf("%q: Load = %+v, %v; want a VariableError naming the variable", raw, cfg, err)
		}
		if text := fmt.Sprint(err); strings.Contains(text, raw) {
			t.Errorf("error text carries the raw value: %q", text)
		}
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
