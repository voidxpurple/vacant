package config_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"vacant/internal/adapters/config"
	"vacant/internal/domain"
)

const policyPath = "../../../../../specs/003-job-model/contracts/language-policy.yaml"

const validPolicy = `
banned_everywhere:
  - PHP
  - Ruby
area_limited:
  - languages: [Python]
    banned_in: [backend, frontend, fullstack, mobile]
  - languages: [TypeScript, JavaScript]
    allowed_in: [frontend]
    exceptions:
      - framework: Nest.js
        areas: [backend, fullstack]
priority: [SQL, Rust, C, C++, C#, Java, Kotlin, Go, Elixir, Lua]
`

func referencePolicy(t *testing.T) domain.LanguagePolicy {
	t.Helper()
	p, err := domain.NewLanguagePolicy(
		[]domain.ProgrammingLanguage{domain.LanguagePHP, domain.LanguageRuby},
		[]domain.LanguageRule{
			{
				Languages: []domain.ProgrammingLanguage{domain.LanguagePython},
				BannedIn: []domain.Area{
					domain.AreaBackend, domain.AreaFrontend,
					domain.AreaFullstack, domain.AreaMobile,
				},
			},
			{
				Languages: []domain.ProgrammingLanguage{
					domain.LanguageTypeScript, domain.LanguageJavaScript,
				},
				AllowedIn: []domain.Area{domain.AreaFrontend},
				Exceptions: []domain.FrameworkException{{
					Framework: domain.FrameworkNestJS,
					Areas:     []domain.Area{domain.AreaBackend, domain.AreaFullstack},
				}},
			},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// assertSamePolicy compares two policies on every language alone, in every
// area, with and without every framework.
func assertSamePolicy(t *testing.T, got, want domain.LanguagePolicy) {
	t.Helper()
	frameworkSets := [][]domain.Framework{nil, domain.Frameworks()}
	for _, area := range domain.Areas() {
		for _, l := range domain.ProgrammingLanguages() {
			for _, fw := range frameworkSets {
				in := []domain.ProgrammingLanguage{l}
				if g, w := got.Evaluate(area, in, fw), want.Evaluate(area, in, fw); !reflect.DeepEqual(g, w) {
					t.Errorf("%s %s %v: got %+v, want %+v", area, l, fw, g, w)
				}
			}
		}
	}
}

func TestParseLanguagePolicyBuildsThePolicy(t *testing.T) {
	got, err := config.ParseLanguagePolicy([]byte(validPolicy))
	if err != nil {
		t.Fatal(err)
	}
	assertSamePolicy(t, got, referencePolicy(t))
}

func TestParseLanguagePolicyAppliesTheFrameworkException(t *testing.T) {
	p, err := config.ParseLanguagePolicy([]byte(validPolicy))
	if err != nil {
		t.Fatal(err)
	}
	ts := []domain.ProgrammingLanguage{domain.LanguageTypeScript}
	if !p.Evaluate(domain.AreaBackend, ts, nil).Rejected() {
		t.Error("TypeScript in backend without a framework must be rejected")
	}
	nest := []domain.Framework{domain.FrameworkNestJS}
	if p.Evaluate(domain.AreaBackend, ts, nest).Reason != "" {
		t.Error("TypeScript in backend with Nest.js must pass")
	}
	if !p.Evaluate(domain.AreaMobile, ts, nest).Rejected() {
		t.Error("Nest.js must change nothing in mobile")
	}
}

func TestParseLanguagePolicyWithoutExceptionBansBackendTypeScript(t *testing.T) {
	in := strings.Replace(validPolicy, "    exceptions:\n      - framework: Nest.js\n        areas: [backend, fullstack]\n", "", 1)
	p, err := config.ParseLanguagePolicy([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	ts := []domain.ProgrammingLanguage{domain.LanguageTypeScript}
	nest := []domain.Framework{domain.FrameworkNestJS}
	if !p.Evaluate(domain.AreaBackend, ts, nest).Rejected() {
		t.Fatal("the exception must come from the file, not from code")
	}
}

func TestParseLanguagePolicyNamesTheBrokenEntry(t *testing.T) {
	tests := []struct {
		name string
		old  string
		new  string
		want string
	}{
		{"unknown banned language", "  - Ruby\n", "  - Cobol\n", "Cobol"},
		{"unknown rule language", "[Python]", "[Cobol]", "Cobol"},
		{"unknown area", "[backend, frontend, fullstack, mobile]", "[backend, moon]", "moon"},
		{"unknown allowed area", "allowed_in: [frontend]", "allowed_in: [moon]", "moon"},
		{"unknown framework", "framework: Nest.js", "framework: Express", "Express"},
		{"unknown exception area", "areas: [backend, fullstack]", "areas: [backend, moon]", "moon"},
		{"unknown priority language", "priority: [SQL,", "priority: [Cobol,", "Cobol"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := strings.Replace(validPolicy, tt.old, tt.new, 1)
			if in == validPolicy {
				t.Fatal("fixture not changed")
			}
			p, err := config.ParseLanguagePolicy([]byte(in))
			var unknown *domain.UnknownCatalogValueError
			if !errors.As(err, &unknown) {
				t.Fatalf("got %+v, %v; want an UnknownCatalogValueError", p, err)
			}
			if unknown.Value != tt.want {
				t.Fatalf("error names %q, want %q", unknown.Value, tt.want)
			}
		})
	}
}

func TestParseLanguagePolicyRejectsBrokenFiles(t *testing.T) {
	tests := map[string]string{
		"not yaml":    "banned_everywhere: [PHP",
		"unknown key": validPolicy + "extra: [x]\n",
		// If the last key won, Ruby would leave the banned list and the
		// policy would build, so only a parser that rejects duplicate keys
		// fails this input.
		"duplicate key":       validPolicy + "banned_everywhere: [PHP]\n",
		"wrong type":          "banned_everywhere: PHP\n",
		"missing priority":    strings.Replace(validPolicy, "priority:", "other:", 1),
		"duplicate priority":  strings.Replace(validPolicy, "SQL, Rust", "SQL, SQL", 1),
		"rule without areas":  strings.Replace(validPolicy, "    banned_in: [backend, frontend, fullstack, mobile]\n", "", 1),
		"language twice":      strings.Replace(validPolicy, "  - Ruby\n", "  - PHP\n", 1),
		"empty":               "",
		"banned in and allow": strings.Replace(validPolicy, "[Python]\n", "[Python]\n    allowed_in: [qa]\n", 1),
	}
	for name, in := range tests {
		t.Run(name, func(t *testing.T) {
			if p, err := config.ParseLanguagePolicy([]byte(in)); err == nil {
				t.Fatalf("got %+v, want an error", p)
			}
		})
	}
}

func TestLoadLanguagePolicyReadsAFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "policy.yaml")
	if err := os.WriteFile(path, []byte(validPolicy), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := config.LoadLanguagePolicy(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	assertSamePolicy(t, got, referencePolicy(t))
}

func TestLoadLanguagePolicyReportsMissingFileAndCancel(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.yaml")
	if p, err := config.LoadLanguagePolicy(context.Background(), missing); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing file: got %+v, %v; want ErrNotExist", p, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if p, err := config.LoadLanguagePolicy(ctx, missing); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled context: got %+v, %v; want context.Canceled", p, err)
	}
}

// The contract file loads, and the policy it builds gives the same
// verdicts as the rules of R-005.
func TestLanguagePolicyFileMatchesTheDomain(t *testing.T) {
	got, err := config.LoadLanguagePolicy(context.Background(), policyPath)
	if err != nil {
		t.Fatal(err)
	}
	assertSamePolicy(t, got, referencePolicy(t))
}

// The priority list is ranking data (R-006): it must equal the priority
// languages of the domain in the same order, and a failure names the first
// position that differs.
func TestParseLanguagePolicyChecksThePriorityOrder(t *testing.T) {
	tests := []struct {
		name string
		in   string
		pos  int
	}{
		{"first two swapped", strings.Replace(validPolicy, "[SQL, Rust,", "[Rust, SQL,", 1), 0},
		{"last two swapped", strings.Replace(validPolicy, "Elixir, Lua]", "Lua, Elixir]", 1), 8},
		{"missing last", strings.Replace(validPolicy, ", Lua]", "]", 1), 9},
		{"missing first", strings.Replace(validPolicy, "[SQL, ", "[", 1), 0},
		{"extra language", strings.Replace(validPolicy, ", Lua]", ", Lua, Python]", 1), 10},
		{"duplicate", strings.Replace(validPolicy, "SQL, Rust", "SQL, SQL", 1), 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := config.ParseLanguagePolicy([]byte(tt.in))
			if !errors.Is(err, domain.ErrInvalidLanguagePolicy) {
				t.Fatalf("got %+v, %v; want ErrInvalidLanguagePolicy", p, err)
			}
			var order *config.PriorityOrderError
			if !errors.As(err, &order) {
				t.Fatalf("err = %v, want a PriorityOrderError", err)
			}
			if order.Position != tt.pos {
				t.Fatalf("position = %d, want %d", order.Position, tt.pos)
			}
		})
	}
}
