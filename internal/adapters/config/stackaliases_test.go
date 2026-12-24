package config_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	"vacant/internal/adapters/config"
	"vacant/internal/app"
	"vacant/internal/domain"
)

const aliasesPath = "../../../specs/003-job-model/contracts/aliases.yaml"

func aliasesFile(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(aliasesPath)
	if err != nil {
		t.Fatalf("read %s: %v", aliasesPath, err)
	}
	return string(data)
}

func detectorFrom(t *testing.T, yamlText string) *app.StackDetector {
	t.Helper()
	aliases, err := config.ParseStackAliases([]byte(yamlText))
	if err != nil {
		t.Fatalf("ParseStackAliases: %v", err)
	}
	detector, err := app.NewStackDetector(aliases)
	if err != nil {
		t.Fatalf("NewStackDetector: %v", err)
	}
	return detector
}

func TestStackAliasesFileCoversEveryCatalogValue(t *testing.T) {
	aliases, err := config.LoadStackAliases(context.Background(), aliasesPath)
	if err != nil {
		t.Fatalf("LoadStackAliases: %v", err)
	}
	for _, language := range domain.ProgrammingLanguages() {
		set := aliases.Languages[language]
		if len(set.Names)+len(set.Exact) == 0 {
			t.Errorf("language %s has no alias", language)
		}
	}
	for _, framework := range domain.Frameworks() {
		set := aliases.Frameworks[framework]
		if len(set.Names)+len(set.Exact) == 0 {
			t.Errorf("framework %s has no alias", framework)
		}
	}
	detector, err := app.NewStackDetector(aliases)
	if err != nil || detector == nil {
		t.Fatalf("NewStackDetector = %v, %v", detector, err)
	}
}

func TestStackAliasesFileDetectsLanguagesAndFrameworks(t *testing.T) {
	cases := []struct {
		text       string
		languages  []domain.ProgrammingLanguage
		frameworks []domain.Framework
	}{
		{"Java and SQL", []domain.ProgrammingLanguage{domain.LanguageJava, domain.LanguageSQL}, nil},
		{"JavaScript", []domain.ProgrammingLanguage{domain.LanguageJavaScript}, nil},
		{"C++ or C#", []domain.ProgrammingLanguage{domain.LanguageCPP, domain.LanguageCSharp}, nil},
		{"Go developer", []domain.ProgrammingLanguage{domain.LanguageGo}, nil},
		{"let us go home", nil, nil},
		{"Golang engineer", []domain.ProgrammingLanguage{domain.LanguageGo}, nil},
		{"C and Go", []domain.ProgrammingLanguage{domain.LanguageC, domain.LanguageGo}, nil},
		{"Java/Kotlin with Spring", []domain.ProgrammingLanguage{domain.LanguageJava, domain.LanguageKotlin}, nil},
		{"Java+Kotlin", []domain.ProgrammingLanguage{domain.LanguageJava, domain.LanguageKotlin}, nil},
		{"T-SQL and PL/SQL", []domain.ProgrammingLanguage{domain.LanguageSQL}, nil},
		{"PostgreSQL", nil, nil},
		{"TS developer", []domain.ProgrammingLanguage{domain.LanguageTypeScript}, nil},
		{"Rust, Elixir and Lua", []domain.ProgrammingLanguage{domain.LanguageRust, domain.LanguageElixir, domain.LanguageLua}, nil},
		{"rustic charm", nil, nil},
		{"Python or PHP or Ruby", []domain.ProgrammingLanguage{domain.LanguagePython, domain.LanguagePHP, domain.LanguageRuby}, nil},
		{"Node with TypeScript and NestJS", []domain.ProgrammingLanguage{domain.LanguageTypeScript}, []domain.Framework{domain.FrameworkNestJS}},
		{"NestJS", nil, []domain.Framework{domain.FrameworkNestJS}},
		{"Nest.js", nil, []domain.Framework{domain.FrameworkNestJS}},
		{"Nest JS", nil, []domain.Framework{domain.FrameworkNestJS}},
		{"@nestjs/core", nil, []domain.Framework{domain.FrameworkNestJS}},
		{"nested loops", nil, nil},
		{"nest egg", nil, nil},
		{"Nest", nil, nil},
	}
	detector := detectorFrom(t, aliasesFile(t))
	for _, c := range cases {
		t.Run(c.text, func(t *testing.T) {
			stack := detector.Detect(c.text)
			if !slices.Equal(stack.Languages, c.languages) {
				t.Errorf("languages %v, want %v", stack.Languages, c.languages)
			}
			if !slices.Equal(stack.Frameworks, c.frameworks) {
				t.Errorf("frameworks %v, want %v", stack.Frameworks, c.frameworks)
			}
		})
	}
}

func TestStackAliasesAreDataAContributorCanExtend(t *testing.T) {
	original := aliasesFile(t)
	extended := strings.Replace(original, `names: ["rust"]`, `names: ["rust", "rustlang"]`, 1)
	if extended == original {
		t.Fatal("the Rust entry of aliases.yaml changed shape; update this test")
	}
	if got := detectorFrom(t, original).Detect("rustlang").Languages; len(got) != 0 {
		t.Fatalf("original file detects %v for rustlang", got)
	}
	got := detectorFrom(t, extended).Detect("rustlang").Languages
	if !slices.Equal(got, []domain.ProgrammingLanguage{domain.LanguageRust}) {
		t.Fatalf("extended file detects %v, want Rust", got)
	}
}

func TestParseStackAliasesRejectsInvalidFiles(t *testing.T) {
	cases := []struct {
		name string
		text string
		want error
	}{
		{"language outside the catalog", "languages:\n  Swift:\n    names: [swift]\n", domain.ErrUnknownCatalogValue},
		{"framework outside the catalog", "frameworks:\n  Rails:\n    names: [rails]\n", domain.ErrUnknownCatalogValue},
		{"the same language twice", "languages:\n  Java:\n    names: [java]\n  java:\n    names: [jvm]\n", nil},
		{"unknown field", "languages:\n  Java:\n    names: [java]\n    nicknames: [coffee]\n", nil},
		{"not yaml", "languages: [", nil},
		{"unknown section", "salaries:\n  fixed:\n    names: [fixed]\n", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			aliases, err := config.ParseStackAliases([]byte(c.text))
			if err == nil {
				t.Fatal("ParseStackAliases accepted the file")
			}
			if len(aliases.Languages)+len(aliases.Frameworks) != 0 {
				t.Fatal("ParseStackAliases returned aliases with an error")
			}
			if c.want != nil && !errors.Is(err, c.want) {
				t.Fatalf("error %v, want %v", err, c.want)
			}
		})
	}
}

func TestParseStackAliasesFeedsADetectorThatRejectsAMissingValue(t *testing.T) {
	aliases, err := config.ParseStackAliases([]byte("languages:\n  Java:\n    names: [java]\n"))
	if err != nil {
		t.Fatalf("ParseStackAliases: %v", err)
	}
	detector, err := app.NewStackDetector(aliases)
	if !errors.Is(err, app.ErrInvalidStackAliases) || detector != nil {
		t.Fatalf("NewStackDetector = %v, %v, want ErrInvalidStackAliases", detector, err)
	}
}

func TestLoadStackAliasesFailsForAMissingFile(t *testing.T) {
	aliases, err := config.LoadStackAliases(context.Background(), "no/such/aliases.yaml")
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("error %v, want fs.ErrNotExist", err)
	}
	if len(aliases.Languages) != 0 {
		t.Fatal("LoadStackAliases returned aliases with an error")
	}
}

func TestLoadStackAliasesStopsOnACancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	aliases, err := config.LoadStackAliases(ctx, aliasesPath)
	if !errors.Is(err, context.Canceled) || len(aliases.Languages) != 0 {
		t.Fatalf("LoadStackAliases = %v, %v, want context.Canceled", aliases, err)
	}
}

func TestLoadStackAliasesFailsForABrokenFile(t *testing.T) {
	path := t.TempDir() + "/aliases.yaml"
	if err := os.WriteFile(path, []byte("languages: ["), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	aliases, err := config.LoadStackAliases(context.Background(), path)
	if err == nil || len(aliases.Languages) != 0 {
		t.Fatalf("LoadStackAliases = %v, %v, want an error", aliases, err)
	}
}
