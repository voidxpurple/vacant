package config

import (
	"fmt"
	"strings"
	"testing"
)

type hiddenSecret struct{ field Secret }

type hiddenConfig struct{ cfg Config }

func TestSecretInUnexportedFieldIsRedacted(t *testing.T) {
	s := NewSecret(testSecret)
	values := map[string]any{
		"unexported Secret":       hiddenSecret{field: s},
		"unexported Secret ptr":   &hiddenSecret{field: s},
		"unexported Config":       hiddenConfig{cfg: Config{DiscordToken: s}},
		"unexported Config ptr":   &hiddenConfig{cfg: Config{DiscordToken: s}},
		"anonymous unexported":    struct{ field Secret }{s},
		"anonymous Config in ptr": &struct{ cfg Config }{Config{DiscordToken: s}},
	}
	for name, v := range values {
		for _, verb := range []string{"%v", "%+v", "%#v"} {
			if out := fmt.Sprintf(verb, v); strings.Contains(out, testSecret) {
				t.Errorf("%s with %s leaks the secret: %q", name, verb, out)
			}
		}
	}
}

func TestSecretHidesTheValueInEveryVerb(t *testing.T) {
	s := NewSecret(testSecret)
	for _, verb := range []string{
		"%v", "%+v", "%#v", "%s", "%q", "%x", "%X", "%d", "%o", "%b",
		"%c", "%U", "%e", "%f", "%t", "%p", "%T",
	} {
		for name, v := range map[string]any{"value": s, "pointer": &s} {
			out := fmt.Sprintf(verb, v)
			if strings.Contains(out, testSecret) {
				t.Errorf("%s with %s leaks the secret: %q", name, verb, out)
			}
		}
	}
}

func TestZeroSecretRevealsEmpty(t *testing.T) {
	var s Secret
	if got := s.Reveal(); got != "" {
		t.Errorf("Reveal of the zero Secret = %q, want empty", got)
	}
}
