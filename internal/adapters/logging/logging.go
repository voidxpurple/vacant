package logging

import (
	"encoding/json"
	"io"
	"log/slog"
	"sort"
	"strings"
)

const redacted = "[REDACTED]"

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
	// why: longest first, so a secret that prefixes another leaves no rest behind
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

func denied(key string) bool {
	// why: over-masking is the safe side, a harmless key with a sensitive word is masked
	k := strings.ToLower(key)
	k = strings.NewReplacer("_", "", "-", "", ".", "").Replace(k)
	for _, word := range []string{
		"token", "secret", "password", "passwd", "authorization",
		"apikey", "credential", "cookie",
	} {
		if strings.Contains(k, word) {
			return true
		}
	}
	return false
}

func (r *redactor) replaceAttr(groups []string, a slog.Attr) slog.Attr {
	a.Key = r.mask(a.Key)
	if denied(a.Key) {
		return slog.String(a.Key, redacted)
	}
	for _, g := range groups {
		if denied(g) {
			return slog.String(a.Key, redacted)
		}
	}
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

// why: ReplaceAttr cannot rename groups, so a secret as a group name is not masked
func NewHandler(w io.Writer, level slog.Leveler, secrets ...string) slog.Handler {
	return slog.NewJSONHandler(w, &slog.HandlerOptions{
		Level:       level,
		ReplaceAttr: newRedactor(secrets).replaceAttr,
	})
}

func New(w io.Writer, level slog.Leveler, secrets ...string) *slog.Logger {
	return slog.New(NewHandler(w, level, secrets...))
}
