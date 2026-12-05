package logging_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"vacant/internal/adapters/logging"
)

const (
	canary   = "s3cr3t-token-value"
	redacted = "[REDACTED]"
)

var fixedTime = time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)

// emit sends one record with a fixed time through the handler.
func emit(t *testing.T, h slog.Handler, level slog.Level, msg string, attrs ...slog.Attr) {
	t.Helper()
	r := slog.NewRecord(fixedTime, level, msg, 0)
	r.AddAttrs(attrs...)
	if err := h.Handle(context.Background(), r); err != nil {
		t.Fatalf("Handle: %v", err)
	}
}

func decode(t *testing.T, buf *bytes.Buffer) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(buf.Bytes(), &m); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, buf.String())
	}
	return m
}

type valuer struct{}

func (valuer) LogValue() slog.Value { return slog.StringValue("via " + canary) }

type holder struct {
	Field string `json:"field"`
}

func TestOutputNeverContainsSecret(t *testing.T) {
	cases := []struct {
		name  string
		msg   string
		attrs []slog.Attr
	}{
		{"message", "token is " + canary, nil},
		{"string attr", "m", []slog.Attr{slog.String("note", "x "+canary+" y")}},
		{"error attr", "m", []slog.Attr{slog.Any("err", errors.New("fail "+canary))}},
		{"wrapped error", "m", []slog.Attr{slog.Any("err", fmt.Errorf("ctx: %w", errors.New(canary)))}},
		{"log valuer", "m", []slog.Attr{slog.Any("v", valuer{})}},
		{"struct value", "m", []slog.Attr{slog.Any("h", holder{Field: canary})}},
		{"group", "m", []slog.Attr{slog.Group("g", slog.Group("h", slog.String("a", canary)))}},
		{"key", "m", []slog.Attr{slog.String(canary, "v")}},
		{"quoted secret", "m", []slog.Attr{slog.String("a", "p\"w")}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var buf bytes.Buffer
			h := logging.NewHandler(&buf, slog.LevelInfo, canary, "p\"w")
			emit(t, h, slog.LevelInfo, c.msg, c.attrs...)
			out := buf.String()
			if strings.Contains(out, canary) || strings.Contains(out, `p\"w`) || strings.Contains(out, `p"w`) {
				t.Fatalf("output leaks a secret: %s", out)
			}
			if !strings.Contains(out, redacted) {
				t.Fatalf("output has no redaction marker: %s", out)
			}
		})
	}
}

func TestWithAttrsAndWithGroupAreRedacted(t *testing.T) {
	var buf bytes.Buffer
	h := logging.NewHandler(&buf, slog.LevelInfo, canary).
		WithAttrs([]slog.Attr{slog.String("a", canary)}).
		WithGroup("grp").
		WithAttrs([]slog.Attr{slog.String("b", canary)})
	emit(t, h, slog.LevelInfo, "m", slog.String("c", canary))
	if out := buf.String(); strings.Contains(out, canary) {
		t.Fatalf("output leaks the secret: %s", out)
	}
}

func TestDenyListKeys(t *testing.T) {
	var buf bytes.Buffer
	h := logging.NewHandler(&buf, slog.LevelInfo)
	emit(t, h, slog.LevelInfo, "m",
		slog.String("Token", "abc"),
		slog.String("PASSWORD", "abc"),
		slog.String("api_key", "abc"),
		slog.String("Authorization", "abc"),
		slog.Group("outer", slog.String("secret", "abc"), slog.String("ok", "keep")),
		slog.Group("credentials", slog.String("anything", "abc")),
		slog.Int("token", 42),
	)
	out := buf.String()
	if strings.Contains(out, "abc") || strings.Contains(out, "42") {
		t.Fatalf("a denied key leaks: %s", out)
	}
	m := decode(t, &buf)
	outer, _ := m["outer"].(map[string]any)
	if outer["ok"] != "keep" || outer["secret"] != redacted {
		t.Fatalf("outer = %v", outer)
	}
}

func TestUserAttrsNamedTimeAndLevelAreRedacted(t *testing.T) {
	for _, key := range []string{"time", "level"} {
		values := map[string]slog.Value{
			"string":    slog.StringValue("x " + canary),
			"logvaluer": slog.AnyValue(valuer{}),
		}
		for name, v := range values {
			t.Run(key+" "+name, func(t *testing.T) {
				var buf bytes.Buffer
				h := logging.NewHandler(&buf, slog.LevelInfo, canary)
				emit(t, h, slog.LevelInfo, "m", slog.Attr{Key: key, Value: v})
				if out := buf.String(); strings.Contains(out, canary) {
					t.Fatalf("output leaks the secret: %s", out)
				}
			})
		}
	}
}

func TestDeniedKeysAreNormalized(t *testing.T) {
	for _, key := range []string{"discord_token", "access_token", "client_secret", "X-Api-Key", "authToken", "db.password"} {
		t.Run(key, func(t *testing.T) {
			var buf bytes.Buffer
			h := logging.NewHandler(&buf, slog.LevelInfo)
			emit(t, h, slog.LevelInfo, "m", slog.String(key, "abc"))
			if out := buf.String(); strings.Contains(out, "abc") {
				t.Fatalf("key %q leaks: %s", key, out)
			}
		})
	}
	t.Run("group name", func(t *testing.T) {
		var buf bytes.Buffer
		h := logging.NewHandler(&buf, slog.LevelInfo)
		emit(t, h, slog.LevelInfo, "m", slog.Group("discord_token", slog.String("a", "abc")))
		if out := buf.String(); strings.Contains(out, "abc") {
			t.Fatalf("group leaks: %s", out)
		}
	})
	t.Run("visible keys", func(t *testing.T) {
		var buf bytes.Buffer
		h := logging.NewHandler(&buf, slog.LevelInfo)
		emit(t, h, slog.LevelInfo, "m",
			slog.String("user", "u1"), slog.String("channel", "c1"), slog.Int("count", 3))
		m := decode(t, &buf)
		if m["user"] != "u1" || m["channel"] != "c1" || m["count"] != float64(3) {
			t.Fatalf("visible keys masked: %v", m)
		}
	})
}

func TestEmptySecretNeverRewritesOutput(t *testing.T) {
	var buf bytes.Buffer
	h := logging.NewHandler(&buf, slog.LevelInfo, "", "")
	emit(t, h, slog.LevelInfo, "hello", slog.String("k", "world"))
	m := decode(t, &buf)
	if m["msg"] != "hello" || m["k"] != "world" {
		t.Fatalf("output rewritten: %v", m)
	}
}

func TestLongerSecretWinsOverItsPrefix(t *testing.T) {
	var buf bytes.Buffer
	h := logging.NewHandler(&buf, slog.LevelInfo, "abc", "abcdef")
	emit(t, h, slog.LevelInfo, "m", slog.String("k", "abcdef"))
	if out := buf.String(); strings.Contains(out, "def") {
		t.Fatalf("suffix of the longer secret leaks: %s", out)
	}
}

func TestPlainRecordIsJSON(t *testing.T) {
	var buf bytes.Buffer
	h := logging.NewHandler(&buf, slog.LevelInfo, canary)
	emit(t, h, slog.LevelWarn, "hello", slog.Int("n", 7), slog.Any("e", errors.New("boom")))
	m := decode(t, &buf)
	if m["msg"] != "hello" || m["level"] != "WARN" || m["n"] != float64(7) || m["e"] != "boom" {
		t.Fatalf("record = %v", m)
	}
	if m["time"] != "2026-01-02T03:04:05Z" {
		t.Fatalf("time = %v", m["time"])
	}
}

func TestLevelDropsLowerRecords(t *testing.T) {
	var buf bytes.Buffer
	h := logging.NewHandler(&buf, slog.LevelWarn)
	if h.Enabled(context.Background(), slog.LevelInfo) {
		t.Fatal("info must be disabled at warn")
	}
	if !h.Enabled(context.Background(), slog.LevelError) {
		t.Fatal("error must be enabled at warn")
	}

	logger := logging.New(&buf, slog.LevelWarn)
	logger.Debug("d")
	logger.Info("i")
	if buf.Len() != 0 {
		t.Fatalf("lower levels were written: %s", buf.String())
	}
	logger.Error("e")
	if !strings.Contains(buf.String(), `"msg":"e"`) {
		t.Fatalf("error not written: %s", buf.String())
	}
}

func TestNewLoggerRedacts(t *testing.T) {
	var buf bytes.Buffer
	logging.New(&buf, slog.LevelInfo, canary).Info("x "+canary, "k", canary)
	if strings.Contains(buf.String(), canary) {
		t.Fatalf("leak: %s", buf.String())
	}
}

func TestHandlerNeverExposesSecrets(t *testing.T) {
	var buf bytes.Buffer
	h := logging.NewHandler(&buf, slog.LevelInfo, canary)
	l := logging.New(&buf, slog.LevelInfo, canary)
	for _, v := range []any{h, l} {
		for _, f := range []string{"%v", "%+v", "%#v", "%s"} {
			if got := fmt.Sprintf(f, v); strings.Contains(got, canary) {
				t.Fatalf("%s leaks the secret: %s", f, got)
			}
		}
	}
}
