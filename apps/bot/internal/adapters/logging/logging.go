package logging

import (
	"encoding/json"
	"io"
	"log/slog"
	"sort"
	"strings"
)

const redacted = "[REDACTED]"

// redactor masks secret values. The secrets live only inside the two
// closures, so fmt prints function addresses and never a secret.
type redactor struct {
	mask  func(string) string
	leaks func(any) bool
}

func newRedactor(secrets []string) *redactor {
	seen := make(map[string]struct{})
	var values []string
	for _, s := range secrets {
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		values = append(values, s)
	}
	// Longest first, so a secret that prefixes another never leaves the
	// rest of the longer one behind.
	sort.Slice(values, func(i, j int) bool {
		if len(values[i]) != len(values[j]) {
			return len(values[i]) > len(values[j])
		}
		return values[i] < values[j]
	})
	pairs := make([]string, 0, 2*len(values))
	var raw []string
	for _, v := range values {
		pairs = append(pairs, v, redacted)
		raw = append(raw, v)
		if enc, err := json.Marshal(v); err == nil {
			if esc := string(enc[1 : len(enc)-1]); esc != v {
				raw = append(raw, esc)
			}
		}
	}
	if len(pairs) == 0 {
		return &redactor{
			mask:  func(s string) string { return s },
			leaks: func(any) bool { return false },
		}
	}
	replacer := strings.NewReplacer(pairs...)
	return &redactor{
		mask: replacer.Replace,
		// leaks reports whether the JSON form of v holds a secret.
		leaks: func(v any) bool {
			b, err := json.Marshal(v)
			if err != nil {
				return false
			}
			s := string(b)
			for _, secret := range raw {
				if strings.Contains(s, secret) {
					return true
				}
			}
			return false
		},
	}
}

// denied reports whether key is a denied key: its value is always masked,
// whatever it holds. The comparison ignores case.
func denied(key string) bool {
	switch strings.ToLower(key) {
	case "token", "secret", "password", "passwd", "authorization",
		"api_key", "apikey", "credential", "credentials", "cookie":
		return true
	}
	return false
}

// replaceAttr is the slog ReplaceAttr hook. The built-in handler resolves
// LogValuer values before it calls this function.
func (r *redactor) replaceAttr(groups []string, a slog.Attr) slog.Attr {
	if len(groups) == 0 {
		switch a.Key {
		case slog.TimeKey, slog.LevelKey:
			return a
		}
	}
	if denied(a.Key) {
		return slog.String(a.Key, redacted)
	}
	for _, g := range groups {
		if denied(g) {
			return slog.String(a.Key, redacted)
		}
	}
	a.Key = r.mask(a.Key)
	a.Value = a.Value.Resolve()
	switch a.Value.Kind() {
	case slog.KindString:
		a.Value = slog.StringValue(r.mask(a.Value.String()))
	case slog.KindAny:
		if err, ok := a.Value.Any().(error); ok {
			a.Value = slog.StringValue(r.mask(err.Error()))
		} else if r.leaks(a.Value.Any()) {
			a.Value = slog.StringValue(redacted)
		}
	}
	return a
}

// handler masks secrets before it hands a record to the JSON handler.
type handler struct {
	slog.Handler
	r *redactor
}

// NewHandler returns a JSON slog.Handler that writes to w and drops records
// below level. It never writes a value of secrets, nor the value of a denied
// key such as "token" or "password". Empty secrets are ignored. Secrets are
// plain strings, so this package does not depend on the configuration
// adapter.
func NewHandler(w io.Writer, level slog.Leveler, secrets ...string) slog.Handler {
	r := newRedactor(secrets)
	return &handler{
		Handler: slog.NewJSONHandler(w, &slog.HandlerOptions{
			Level:       level,
			ReplaceAttr: r.replaceAttr,
		}),
		r: r,
	}
}

// New returns a Logger over NewHandler.
func New(w io.Writer, level slog.Leveler, secrets ...string) *slog.Logger {
	return slog.New(NewHandler(w, level, secrets...))
}

// WithAttrs implements slog.Handler.
func (h *handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &handler{Handler: h.Handler.WithAttrs(attrs), r: h.r}
}

// WithGroup implements slog.Handler.
func (h *handler) WithGroup(name string) slog.Handler {
	return &handler{Handler: h.Handler.WithGroup(name), r: h.r}
}
