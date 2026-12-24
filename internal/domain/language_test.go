package domain_test

import (
	"errors"
	"reflect"
	"testing"

	"vacant/internal/domain"
)

const (
	sql  = domain.LanguageSQL
	php  = domain.LanguagePHP
	ruby = domain.LanguageRuby
	py   = domain.LanguagePython
	ts   = domain.LanguageTypeScript
	js   = domain.LanguageJavaScript
	java = domain.LanguageJava
)

type langs = []domain.ProgrammingLanguage

func TestParseProgrammingLanguage(t *testing.T) {
	tests := []struct {
		in   string
		want domain.ProgrammingLanguage
	}{
		{"Java", java},
		{"java", java},
		{"  PYTHON ", py},
		{"TypeScript", ts},
		{"ts", ts},
		{"JavaScript", js},
		{"js", js},
		{"golang", domain.LanguageGo},
		{"Go", domain.LanguageGo},
		{"c#", domain.LanguageCSharp},
		{"csharp", domain.LanguageCSharp},
		{"C++", domain.LanguageCPP},
		{"cpp", domain.LanguageCPP},
		{"C", domain.LanguageC},
		{"rb", ruby},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := domain.ParseProgrammingLanguage(tt.in)
			if err != nil || got != tt.want {
				t.Fatalf("got %q, %v; want %q", got, err, tt.want)
			}
		})
	}
	got, err := domain.ParseProgrammingLanguage("cobol")
	if !errors.Is(err, domain.ErrUnknownCatalogValue) || got != "" {
		t.Fatalf("got %q, %v; want ErrUnknownCatalogValue", got, err)
	}
}

func TestParseFramework(t *testing.T) {
	for _, in := range []string{"Nest.js", "nestjs", "NestJS", " nest.js "} {
		got, err := domain.ParseFramework(in)
		if err != nil || got != domain.FrameworkNestJS {
			t.Errorf("ParseFramework(%q) = %q, %v", in, got, err)
		}
	}
	got, err := domain.ParseFramework("express")
	if !errors.Is(err, domain.ErrUnknownCatalogValue) || got != "" {
		t.Fatalf("got %q, %v; want ErrUnknownCatalogValue", got, err)
	}
	if got := domain.FrameworkNestJS; got != "Nest.js" {
		t.Fatalf("FrameworkNestJS = %q", got)
	}
}

func TestProgrammingLanguagesCatalogIsACopy(t *testing.T) {
	domain.ProgrammingLanguages()[0] = "changed"
	if domain.ProgrammingLanguages()[0] == "changed" {
		t.Fatal("ProgrammingLanguages exposes its backing array")
	}
	domain.Frameworks()[0] = "changed"
	if domain.Frameworks()[0] != domain.FrameworkNestJS {
		t.Fatal("Frameworks exposes its backing array")
	}
}

func TestEvaluateLanguages(t *testing.T) {
	nest := []domain.Framework{domain.FrameworkNestJS}
	const (
		banned = domain.ReasonLanguageBanned
		warn   = domain.ReasonLanguageWarning
	)
	tests := []struct {
		name       string
		title      string
		area       domain.Area
		languages  langs
		frameworks []domain.Framework
		reason     domain.RejectionReason
		named      langs
	}{
		{"php alone backend", "", domain.AreaBackend, langs{php}, nil, banned, langs{php}},
		{"php alone frontend", "", domain.AreaFrontend, langs{php}, nil, banned, langs{php}},
		{"php alone devops", "", domain.AreaDevops, langs{php}, nil, banned, langs{php}},
		{"ruby alone qa", "", domain.AreaQA, langs{ruby}, nil, banned, langs{ruby}},
		{"ruby alone mobile", "", domain.AreaMobile, langs{ruby}, nil, banned, langs{ruby}},

		{"python backend", "", domain.AreaBackend, langs{py}, nil, banned, langs{py}},
		{"python frontend", "", domain.AreaFrontend, langs{py}, nil, banned, langs{py}},
		{"python fullstack", "", domain.AreaFullstack, langs{py}, nil, banned, langs{py}},
		{"python mobile", "", domain.AreaMobile, langs{py}, nil, banned, langs{py}},
		{"python devops", "", domain.AreaDevops, langs{py}, nil, "", nil},
		{"python security", "", domain.AreaSecurity, langs{py}, nil, "", nil},
		{"python data", "", domain.AreaData, langs{py}, nil, "", nil},
		{"python ai", "", domain.AreaAI, langs{py}, nil, "", nil},
		{"python dba", "", domain.AreaDBA, langs{py}, nil, "", nil},
		{"ts ai", "", domain.AreaAI, langs{ts}, nil, banned, langs{ts}},
		{"ts data nest", "", domain.AreaData, langs{ts}, nest, banned, langs{ts}},
		{"js dba", "", domain.AreaDBA, langs{js}, nil, banned, langs{js}},

		{"ts frontend", "", domain.AreaFrontend, langs{ts}, nil, "", nil},
		{"js frontend", "", domain.AreaFrontend, langs{js}, nil, "", nil},
		{"ts backend no framework", "", domain.AreaBackend, langs{ts}, nil, banned, langs{ts}},
		{"js fullstack no framework", "", domain.AreaFullstack, langs{js}, nil, banned, langs{js}},
		{"ts backend nest", "", domain.AreaBackend, langs{ts}, nest, "", nil},
		{"js backend nest", "", domain.AreaBackend, langs{js}, nest, "", nil},
		{"ts fullstack nest", "", domain.AreaFullstack, langs{ts}, nest, "", nil},
		{"js fullstack nest", "", domain.AreaFullstack, langs{js}, nest, "", nil},
		{"ts mobile", "", domain.AreaMobile, langs{ts}, nil, banned, langs{ts}},
		{"ts devops", "", domain.AreaDevops, langs{ts}, nil, banned, langs{ts}},
		{"ts mobile nest", "", domain.AreaMobile, langs{ts}, nest, banned, langs{ts}},
		{"ts devops nest", "", domain.AreaDevops, langs{ts}, nest, banned, langs{ts}},
		{"js qa nest", "", domain.AreaQA, langs{js}, nest, banned, langs{js}},
		{"python backend nest", "", domain.AreaBackend, langs{py}, nest, banned, langs{py}},
		{"python fullstack nest", "", domain.AreaFullstack, langs{py}, nest, banned, langs{py}},
		{"php backend nest", "", domain.AreaBackend, langs{php}, nest, banned, langs{php}},

		{"java or python", "", domain.AreaBackend, langs{java, py}, nil, warn, langs{py}},
		{"python and java", "", domain.AreaBackend, langs{py, java}, nil, warn, langs{py}},
		{"java ts backend", "", domain.AreaBackend, langs{java, ts}, nil, warn, langs{ts}},
		{"java ts backend nest", "", domain.AreaBackend, langs{java, ts}, nest, "", nil},
		{"java php", "", domain.AreaBackend, langs{java, php}, nil, warn, langs{php}},
		{"php and ruby then java", "", domain.AreaBackend, langs{ruby, java, php}, nil, warn, langs{php, ruby}},
		{"python in devops with java", "", domain.AreaDevops, langs{java, py}, nil, "", nil},

		{"sql alone", "Backend Developer", domain.AreaBackend, langs{sql}, nil, "", nil},
		{"java and sql", "Backend Developer", domain.AreaBackend, langs{java, sql}, nil, "", nil},
		{"java php and sql", "Backend Developer", domain.AreaBackend, langs{java, php, sql}, nil, warn, langs{php}},
		{"php and sql backend", "Backend Developer", domain.AreaBackend, langs{php, sql}, nil, banned, langs{php}},
		{"python and sql backend", "Backend Developer", domain.AreaBackend, langs{py, sql}, nil, banned, langs{py}},
		{"ts and sql backend", "Backend Developer", domain.AreaBackend, langs{ts, sql}, nil, banned, langs{ts}},
		{"php and sql sql developer", "SQL Developer", domain.AreaBackend, langs{php, sql}, nil, warn, langs{php}},
		{"php and sql dba", "DBA", domain.AreaBackend, langs{php, sql}, nil, warn, langs{php}},
		{"php and sql database engineer", "Database Engineer", domain.AreaBackend, langs{php, sql}, nil, warn, langs{php}},
		{"php and sql pl/sql", "Senior PL/SQL Developer", domain.AreaBackend, langs{php, sql}, nil, warn, langs{php}},
		{"php and sql t-sql", "T-SQL Analyst", domain.AreaBackend, langs{php, sql}, nil, warn, langs{php}},
		{"php and sql lowercase", "senior sql developer", domain.AreaBackend, langs{php, sql}, nil, warn, langs{php}},
		{"php and sql punctuated", "Backend (DBA)", domain.AreaBackend, langs{php, sql}, nil, warn, langs{php}},
		{"php and sql mysql title", "MySQL Developer", domain.AreaBackend, langs{php, sql}, nil, banned, langs{php}},
		{"php and sql postgresql title", "PostgreSQL Engineer", domain.AreaBackend, langs{php, sql}, nil, banned, langs{php}},
		{"php and sql nosql title", "NoSQL Engineer", domain.AreaBackend, langs{php, sql}, nil, banned, langs{php}},
		{"php and sql sqlite title", "SQLite Developer", domain.AreaBackend, langs{php, sql}, nil, banned, langs{php}},
		{"php and sql databases title", "Databases Architect", domain.AreaBackend, langs{php, sql}, nil, banned, langs{php}},
		{"php and sql feedback title", "Feedback Analyst", domain.AreaBackend, langs{php, sql}, nil, banned, langs{php}},
		{"php only with sql title", "SQL Developer", domain.AreaBackend, langs{php}, nil, banned, langs{php}},

		{"no language", "", domain.AreaBackend, nil, nil, "", nil},
		{"no language nest", "", domain.AreaBackend, nil, nest, "", nil},
		{"duplicates", "", domain.AreaBackend, langs{py, py, java}, nil, warn, langs{py}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := referencePolicy(t).Evaluate(tt.title, tt.area, tt.languages, tt.frameworks)
			if got.Reason != tt.reason {
				t.Fatalf("reason = %q, want %q", got.Reason, tt.reason)
			}
			if !reflect.DeepEqual(got.Banned, tt.named) {
				t.Fatalf("banned = %v, want %v", got.Banned, tt.named)
			}
			if wantRejected := tt.reason == domain.ReasonLanguageBanned; got.Rejected() != wantRejected {
				t.Fatalf("Rejected() = %v, want %v", got.Rejected(), wantRejected)
			}
		})
	}
}

func TestEvaluateLanguagesIgnoresOrder(t *testing.T) {
	all := domain.ProgrammingLanguages()
	frameworks := []domain.Framework{domain.FrameworkNestJS}
	for _, area := range domain.Areas() {
		want := referencePolicy(t).Evaluate("", area, all, frameworks)
		reversed := make(langs, len(all))
		for i, l := range all {
			reversed[len(all)-1-i] = l
		}
		if got := referencePolicy(t).Evaluate("", area, reversed, frameworks); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: reversed = %+v, want %+v", area, got, want)
		}
	}
}

func TestEvaluateLanguagesDoesNotChangeItsInput(t *testing.T) {
	in := langs{py, java, php}
	referencePolicy(t).Evaluate("", domain.AreaBackend, in, nil)
	if !reflect.DeepEqual(in, langs{py, java, php}) {
		t.Fatalf("input changed: %v", in)
	}
}

func TestOrderLanguagesPutsPriorityFirst(t *testing.T) {
	got := domain.OrderLanguages(langs{
		py, domain.LanguageKotlin, ts, domain.LanguageSQL, java, domain.LanguageKotlin, domain.LanguageRust,
	})
	want := langs{
		domain.LanguageRust, java, domain.LanguageKotlin, domain.LanguageSQL, py, ts,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := domain.OrderLanguages(nil); len(got) != 0 {
		t.Fatalf("got %v, want empty", got)
	}
}

func TestPriorityLanguagesAreFixed(t *testing.T) {
	want := []string{"Rust", "C", "C++", "C#", "Java", "Kotlin", "Go", "Elixir", "Lua", "SQL"}
	if got := names(domain.PriorityLanguages()); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
