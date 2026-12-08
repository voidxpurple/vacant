package config

import "log/slog"

const redacted = "[REDACTED]"

type Secret struct {
	// why: behind a pointer, fmt prints an address and not the content
	value *string
}

func NewSecret(value string) Secret {
	return Secret{value: &value}
}

func (s Secret) Reveal() string {
	if s.value == nil {
		return ""
	}
	return *s.value
}

func (Secret) String() string {
	return redacted
}

func (Secret) GoString() string {
	return redacted
}

func (Secret) MarshalJSON() ([]byte, error) {
	return []byte(`"` + redacted + `"`), nil
}

func (Secret) MarshalText() ([]byte, error) {
	return []byte(redacted), nil
}

func (Secret) LogValue() slog.Value {
	return slog.StringValue(redacted)
}
