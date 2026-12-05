package config

import (
	"fmt"
	"log/slog"
)

const redacted = "[REDACTED]"

// Secret holds a sensitive value and prints as redacted in every format
// (R-016). Only Reveal returns the value.
type Secret struct {
	value string
}

// NewSecret wraps a sensitive value.
func NewSecret(value string) Secret {
	return Secret{value: value}
}

// Reveal returns the wrapped value.
func (s Secret) Reveal() string {
	return s.value
}

// String implements fmt.Stringer.
func (Secret) String() string {
	return redacted
}

// GoString implements fmt.GoStringer, used by %#v.
func (Secret) GoString() string {
	return redacted
}

// Format implements fmt.Formatter, so no verb can print the value.
func (Secret) Format(f fmt.State, _ rune) {
	n, err := fmt.Fprint(f, redacted)
	if err != nil || n != len(redacted) {
		return // fmt.Formatter cannot report a write error
	}
}

// MarshalJSON implements json.Marshaler.
func (Secret) MarshalJSON() ([]byte, error) {
	return []byte(`"` + redacted + `"`), nil
}

// MarshalText implements encoding.TextMarshaler.
func (Secret) MarshalText() ([]byte, error) {
	return []byte(redacted), nil
}

// LogValue implements slog.LogValuer.
func (Secret) LogValue() slog.Value {
	return slog.StringValue(redacted)
}
