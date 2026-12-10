package domain_test

import (
	"errors"
	"testing"

	"vacant/internal/domain"
)

func TestNewCountry(t *testing.T) {
	tests := []struct {
		name       string
		in         string
		want       string
		wantReason domain.RejectionReason
	}{
		{"brazil", "BR", "BR", ""},
		{"united states", "US", "US", ""},
		{"first of the list", "AD", "AD", ""},
		{"last of the list", "ZW", "ZW", ""},
		{"unassigned code", "ZZ", "", domain.ReasonCountryUnknown},
		{"lower case", "br", "", domain.ReasonCountryUnknown},
		{"mixed case", "Br", "", domain.ReasonCountryUnknown},
		{"alpha-3", "BRA", "", domain.ReasonCountryUnknown},
		{"one letter", "B", "", domain.ReasonCountryUnknown},
		{"surrounding space", " BR", "", domain.ReasonCountryUnknown},
		{"empty", "", "", domain.ReasonCountryMissing},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := domain.NewCountry(tt.in)
			if tt.wantReason == "" {
				if err != nil {
					t.Fatalf("NewCountry(%q) error = %v", tt.in, err)
				}
				if got.Code() != tt.want {
					t.Fatalf("Code() = %q, want %q", got.Code(), tt.want)
				}
				return
			}
			var ce *domain.CountryError
			if !errors.As(err, &ce) {
				t.Fatalf("NewCountry(%q) error = %v, want *CountryError", tt.in, err)
			}
			if ce.Reason != tt.wantReason {
				t.Fatalf("Reason = %q, want %q", ce.Reason, tt.wantReason)
			}
			if !errors.Is(err, domain.ErrInvalidCountry) {
				t.Fatalf("error does not match ErrInvalidCountry: %v", err)
			}
			if got != (domain.Country{}) {
				t.Fatalf("got %v, want the zero Country", got)
			}
		})
	}
}

func TestNewContentLanguage(t *testing.T) {
	tests := []struct {
		name       string
		in         string
		want       string
		wantReason domain.RejectionReason
	}{
		{"primary only", "pt", "pt", ""},
		{"with region", "pt-BR", "pt", ""},
		{"english", "en", "en", ""},
		{"english with region", "en-US", "en", ""},
		{"with script and region", "zh-Hant-TW", "zh", ""},
		{"upper case", "PT-br", "pt", ""},
		{"first of the list", "aa", "aa", ""},
		{"last of the list", "zu", "zu", ""},
		{"empty", "", "", domain.ReasonLanguageMissing},
		{"unknown primary tag", "zz", "", domain.ReasonContentLanguageUnknown},
		{"three letters", "por", "", domain.ReasonContentLanguageUnknown},
		{"underscore separator", "pt_BR", "", domain.ReasonContentLanguageUnknown},
		{"empty subtag", "pt-", "", domain.ReasonContentLanguageUnknown},
		{"double separator", "pt--BR", "", domain.ReasonContentLanguageUnknown},
		{"long subtag", "pt-abcdefghi", "", domain.ReasonContentLanguageUnknown},
		{"bad subtag character", "pt-B!", "", domain.ReasonContentLanguageUnknown},
		{"leading separator", "-pt", "", domain.ReasonContentLanguageUnknown},
		{"surrounding space", " pt", "", domain.ReasonContentLanguageUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := domain.NewContentLanguage(tt.in)
			if tt.wantReason == "" {
				if err != nil {
					t.Fatalf("NewContentLanguage(%q) error = %v", tt.in, err)
				}
				if got.Primary() != tt.want {
					t.Fatalf("Primary() = %q, want %q", got.Primary(), tt.want)
				}
				return
			}
			var ce *domain.ContentLanguageError
			if !errors.As(err, &ce) {
				t.Fatalf("NewContentLanguage(%q) error = %v, want *ContentLanguageError", tt.in, err)
			}
			if ce.Reason != tt.wantReason {
				t.Fatalf("Reason = %q, want %q", ce.Reason, tt.wantReason)
			}
			if !errors.Is(err, domain.ErrInvalidContentLanguage) {
				t.Fatalf("error does not match ErrInvalidContentLanguage: %v", err)
			}
			if got != (domain.ContentLanguage{}) {
				t.Fatalf("got %v, want the zero ContentLanguage", got)
			}
		})
	}
}

func TestReasonLanguageMissingValue(t *testing.T) {
	if domain.ReasonLanguageMissing != "language-missing" {
		t.Fatalf("ReasonLanguageMissing = %q", domain.ReasonLanguageMissing)
	}
	if domain.ReasonCountryMissing != "country-missing" {
		t.Fatalf("ReasonCountryMissing = %q", domain.ReasonCountryMissing)
	}
}
