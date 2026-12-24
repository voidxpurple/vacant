package app_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"vacant/internal/app"
	"vacant/internal/domain"
)

func testStackAliases() app.StackAliases {
	languages := map[domain.ProgrammingLanguage]app.AliasSet{}
	for _, language := range domain.ProgrammingLanguages() {
		languages[language] = app.AliasSet{Names: []string{strings.ToLower(string(language))}}
	}
	languages[domain.LanguageC] = app.AliasSet{Exact: []string{"C"}}
	languages[domain.LanguageGo] = app.AliasSet{Names: []string{"golang"}, Exact: []string{"Go"}}
	languages[domain.LanguageJavaScript] = app.AliasSet{Names: []string{"javascript", "js"}}
	return app.StackAliases{
		Languages: languages,
		Frameworks: map[domain.Framework]app.AliasSet{
			domain.FrameworkNestJS: {Names: []string{"nestjs", "nest.js", "nest js", "@nestjs/*"}},
		},
	}
}

func testStackDetector(t *testing.T) *app.StackDetector {
	t.Helper()
	detector, err := app.NewStackDetector(testStackAliases())
	if err != nil {
		t.Fatalf("NewStackDetector: %v", err)
	}
	return detector
}

func TestStackDetectorFindsLanguages(t *testing.T) {
	cases := []struct {
		name string
		text string
		want []domain.ProgrammingLanguage
	}{
		{"two languages", "Java and SQL", []domain.ProgrammingLanguage{domain.LanguageJava, domain.LanguageSQL}},
		{"javascript is not java", "JavaScript", []domain.ProgrammingLanguage{domain.LanguageJavaScript}},
		{"java and javascript", "Java and JavaScript", []domain.ProgrammingLanguage{domain.LanguageJava, domain.LanguageJavaScript}},
		{"cpp and csharp", "C++ or C#", []domain.ProgrammingLanguage{domain.LanguageCPP, domain.LanguageCSharp}},
		{"c and cpp", "C and C++", []domain.ProgrammingLanguage{domain.LanguageC, domain.LanguageCPP}},
		{"c slash cpp", "C/C++", []domain.ProgrammingLanguage{domain.LanguageC, domain.LanguageCPP}},
		{"cpp is not c", "C++", []domain.ProgrammingLanguage{domain.LanguageCPP}},
		{"csharp is not c", "C#", []domain.ProgrammingLanguage{domain.LanguageCSharp}},
		{"c in parentheses", "systems (C)", []domain.ProgrammingLanguage{domain.LanguageC}},
		{"letter c in lower case", "vitamin c", nil},
		{"letter c inside a word", "Cat and Cobol", nil},
		{"go developer", "Go developer", []domain.ProgrammingLanguage{domain.LanguageGo}},
		{"go word", "let us go home", nil},
		{"golang alias", "senior golang engineer", []domain.ProgrammingLanguage{domain.LanguageGo}},
		{"gopher is not go", "Gopher", nil},
		{"go inside a word", "Mongo and Django", nil},
		{"names without case", "JAVA, kotlin, Python", []domain.ProgrammingLanguage{domain.LanguageJava, domain.LanguageKotlin, domain.LanguagePython}},
		{"alias", "JS developer", []domain.ProgrammingLanguage{domain.LanguageJavaScript}},
		{"repeated language once", "Java, java, JAVA", []domain.ProgrammingLanguage{domain.LanguageJava}},
		{"catalog order, not text order", "Kotlin then SQL then Rust", []domain.ProgrammingLanguage{domain.LanguageRust, domain.LanguageKotlin, domain.LanguageSQL}},
		{"punctuation around", "(Java), Kotlin. Rust;", []domain.ProgrammingLanguage{domain.LanguageRust, domain.LanguageJava, domain.LanguageKotlin}},
		{"hyphen is a boundary", "java-based stack", []domain.ProgrammingLanguage{domain.LanguageJava}},
		{"language inside a longer word", "Javanese and Pythonic", nil},
		{"underscore joins a word", "java_home", nil},
		{"framework name with a dot", "Vue.js and Next.js", nil},
		{"file name", "Main.java", nil},
		{"sentence end before a language", "We use it. Java too", []domain.ProgrammingLanguage{domain.LanguageJava}},
		{"new lines", "Lua\nElixir\r\nRuby", []domain.ProgrammingLanguage{domain.LanguageElixir, domain.LanguageLua, domain.LanguageRuby}},
		{"empty text", "", nil},
		{"blank text", " \n\t ", nil},
	}
	detector := testStackDetector(t)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := detector.Detect(c.text).Languages
			if !slices.Equal(got, c.want) {
				t.Fatalf("Detect(%q).Languages = %v, want %v", c.text, got, c.want)
			}
		})
	}
}

func TestStackDetectorFindsTheNestFramework(t *testing.T) {
	cases := []struct {
		text string
		want bool
	}{
		{"NestJS", true},
		{"Nest.js", true},
		{"Nest JS", true},
		{"@nestjs/core", true},
		{"uses @nestjs/common and @nestjs/typeorm", true},
		{"nestjs", true},
		{"We use Nest.js, Postgres", true},
		{"Nest\n  JS", true},
		{"Nest", false},
		{"nested loops", false},
		{"nest egg", false},
		{"the nest is near", false},
		{"nestjsx", false},
		{"", false},
	}
	detector := testStackDetector(t)
	for _, c := range cases {
		t.Run(c.text, func(t *testing.T) {
			got := detector.Detect(c.text).Frameworks
			if c.want && !slices.Equal(got, []domain.Framework{domain.FrameworkNestJS}) {
				t.Fatalf("Detect(%q).Frameworks = %v, want Nest.js", c.text, got)
			}
			if !c.want && len(got) != 0 {
				t.Fatalf("Detect(%q).Frameworks = %v, want none", c.text, got)
			}
		})
	}
}

func TestStackDetectorReturnsLanguagesAndFrameworksTogether(t *testing.T) {
	stack := testStackDetector(t).Detect("TypeScript with NestJS and SQL")
	wantLanguages := []domain.ProgrammingLanguage{domain.LanguageSQL, domain.LanguageTypeScript}
	if !slices.Equal(stack.Languages, wantLanguages) {
		t.Fatalf("languages %v, want %v", stack.Languages, wantLanguages)
	}
	if !slices.Equal(stack.Frameworks, []domain.Framework{domain.FrameworkNestJS}) {
		t.Fatalf("frameworks %v, want Nest.js", stack.Frameworks)
	}
}

func TestStackDetectorKeepsTheTextOfAFrameworkOutOfTheLanguages(t *testing.T) {
	cases := []struct {
		text string
		want []domain.ProgrammingLanguage
	}{
		{"Nest JS", nil},
		{"Nest.js", nil},
		{"@nestjs/core with TypeScript", []domain.ProgrammingLanguage{domain.LanguageTypeScript}},
		{"Nest JS and plain JS", []domain.ProgrammingLanguage{domain.LanguageJavaScript}},
		{"JS first, then Nest JS", []domain.ProgrammingLanguage{domain.LanguageJavaScript}},
	}
	detector := testStackDetector(t)
	for _, c := range cases {
		t.Run(c.text, func(t *testing.T) {
			stack := detector.Detect(c.text)
			if !slices.Equal(stack.Languages, c.want) {
				t.Fatalf("languages %v, want %v", stack.Languages, c.want)
			}
			if len(stack.Frameworks) != 1 {
				t.Fatalf("frameworks %v, want Nest.js", stack.Frameworks)
			}
		})
	}
}

func TestNewStackDetectorRejectsInvalidAliases(t *testing.T) {
	cases := []struct {
		name   string
		change func(*app.StackAliases)
	}{
		{"language outside the catalog", func(a *app.StackAliases) {
			a.Languages["Swift"] = app.AliasSet{Names: []string{"swift"}}
		}},
		{"framework outside the catalog", func(a *app.StackAliases) {
			a.Frameworks["Rails"] = app.AliasSet{Names: []string{"rails"}}
		}},
		{"catalog language without aliases", func(a *app.StackAliases) {
			delete(a.Languages, domain.LanguageLua)
		}},
		{"catalog language with an empty alias set", func(a *app.StackAliases) {
			a.Languages[domain.LanguageLua] = app.AliasSet{}
		}},
		{"catalog framework without aliases", func(a *app.StackAliases) {
			delete(a.Frameworks, domain.FrameworkNestJS)
		}},
		{"blank name", func(a *app.StackAliases) {
			a.Languages[domain.LanguageLua] = app.AliasSet{Names: []string{"lua", "  "}}
		}},
		{"blank exact text", func(a *app.StackAliases) {
			a.Languages[domain.LanguageC] = app.AliasSet{Exact: []string{""}}
		}},
		{"the same name for two languages", func(a *app.StackAliases) {
			a.Languages[domain.LanguageKotlin] = app.AliasSet{Names: []string{"kotlin", "java"}}
		}},
		{"the same name with another case", func(a *app.StackAliases) {
			a.Languages[domain.LanguageKotlin] = app.AliasSet{Names: []string{"kotlin", "JAVA"}}
		}},
		{"the same exact text for two languages", func(a *app.StackAliases) {
			a.Languages[domain.LanguageRust] = app.AliasSet{Names: []string{"rust"}, Exact: []string{"Go"}}
		}},
		{"a name that is only the open mark", func(a *app.StackAliases) {
			a.Languages[domain.LanguageLua] = app.AliasSet{Names: []string{"*"}}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			aliases := testStackAliases()
			c.change(&aliases)
			detector, err := app.NewStackDetector(aliases)
			if !errors.Is(err, app.ErrInvalidStackAliases) {
				t.Fatalf("error %v, want ErrInvalidStackAliases", err)
			}
			if detector != nil {
				t.Fatal("a detector was built from invalid aliases")
			}
		})
	}
}
