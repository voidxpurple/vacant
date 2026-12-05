package domain

import (
	"slices"
	"strings"
)

// ProgrammingLanguage is a language the policy of R-005 knows.
type ProgrammingLanguage string

// The programming languages of R-005, priority languages first.
const (
	LanguageSQL        ProgrammingLanguage = "SQL"
	LanguageRust       ProgrammingLanguage = "Rust"
	LanguageC          ProgrammingLanguage = "C"
	LanguageCPP        ProgrammingLanguage = "C++"
	LanguageCSharp     ProgrammingLanguage = "C#"
	LanguageJava       ProgrammingLanguage = "Java"
	LanguageKotlin     ProgrammingLanguage = "Kotlin"
	LanguageGo         ProgrammingLanguage = "Go"
	LanguageElixir     ProgrammingLanguage = "Elixir"
	LanguageLua        ProgrammingLanguage = "Lua"
	LanguagePython     ProgrammingLanguage = "Python"
	LanguageTypeScript ProgrammingLanguage = "TypeScript"
	LanguageJavaScript ProgrammingLanguage = "JavaScript"
	LanguagePHP        ProgrammingLanguage = "PHP"
	LanguageRuby       ProgrammingLanguage = "Ruby"
)

// Framework is a framework that changes the language policy (R-005).
type Framework string

// FrameworkNestJS is the only framework for now: it lifts the ban on
// TypeScript and JavaScript in backend and fullstack.
const FrameworkNestJS Framework = "Nest.js"

// Reasons of the language policy (R-005).
const (
	ReasonLanguageBanned  = "language-banned"
	ReasonLanguageWarning = "language-warning"
)

// ProgrammingLanguages returns the languages in catalog order.
func ProgrammingLanguages() []ProgrammingLanguage {
	return []ProgrammingLanguage{
		LanguageSQL, LanguageRust, LanguageC, LanguageCPP, LanguageCSharp,
		LanguageJava, LanguageKotlin, LanguageGo, LanguageElixir, LanguageLua,
		LanguagePython, LanguageTypeScript, LanguageJavaScript, LanguagePHP,
		LanguageRuby,
	}
}

// PriorityLanguages returns the priority languages of R-005, in priority
// order.
func PriorityLanguages() []ProgrammingLanguage {
	return ProgrammingLanguages()[:10]
}

// Frameworks returns the frameworks in catalog order.
func Frameworks() []Framework {
	return []Framework{FrameworkNestJS}
}

func languageAlias(key string) (ProgrammingLanguage, bool) {
	switch key {
	case "js":
		return LanguageJavaScript, true
	case "ts":
		return LanguageTypeScript, true
	case "golang":
		return LanguageGo, true
	case "csharp":
		return LanguageCSharp, true
	case "cpp":
		return LanguageCPP, true
	case "rb":
		return LanguageRuby, true
	case "py":
		return LanguagePython, true
	}
	return "", false
}

// ParseProgrammingLanguage returns the language named by s, ignoring case
// and surrounding spaces and accepting the usual aliases.
func ParseProgrammingLanguage(s string) (ProgrammingLanguage, error) {
	key := strings.ToLower(strings.TrimSpace(s))
	for _, l := range ProgrammingLanguages() {
		if strings.ToLower(string(l)) == key {
			return l, nil
		}
	}
	if l, ok := languageAlias(key); ok {
		return l, nil
	}
	return "", &UnknownCatalogValueError{Catalog: "programming language", Value: s}
}

// ParseFramework returns the framework named by s, ignoring case and
// surrounding spaces and accepting the usual aliases.
func ParseFramework(s string) (Framework, error) {
	key := strings.ToLower(strings.TrimSpace(s))
	switch key {
	case "nest.js", "nestjs":
		return FrameworkNestJS, nil
	}
	return "", &UnknownCatalogValueError{Catalog: "framework", Value: s}
}

// OrderLanguages returns the distinct languages with the priority languages
// first, in priority order, then the others in catalog order. The order of
// the input never matters (R-005, R-006).
func OrderLanguages(languages []ProgrammingLanguage) []ProgrammingLanguage {
	out := make([]ProgrammingLanguage, 0, len(languages))
	for _, l := range ProgrammingLanguages() {
		if slices.Contains(languages, l) {
			out = append(out, l)
		}
	}
	return out
}

// LanguageEvaluation is the outcome of the language policy. Reason is empty
// when the languages raise nothing, ReasonLanguageWarning when the job is
// published with a warning, and ReasonLanguageBanned when it is rejected.
// Banned lists the languages banned for the area, in OrderLanguages order.
type LanguageEvaluation struct {
	Reason string
	Banned []ProgrammingLanguage
}

// Rejected reports whether the policy rejects the job.
func (e LanguageEvaluation) Rejected() bool { return e.Reason == ReasonLanguageBanned }

// EvaluateLanguages applies the language policy of R-005. It rejects only
// when every detected language is banned for the area, and warns about the
// banned ones otherwise. A job with no language is never rejected.
func EvaluateLanguages(
	area Area, languages []ProgrammingLanguage, frameworks []Framework,
) LanguageEvaluation {
	ordered := OrderLanguages(languages)
	var banned []ProgrammingLanguage
	for _, l := range ordered {
		if languageBanned(l, area, frameworks) {
			banned = append(banned, l)
		}
	}
	switch {
	case len(banned) == 0:
		return LanguageEvaluation{}
	case len(banned) == len(ordered):
		return LanguageEvaluation{Reason: ReasonLanguageBanned, Banned: banned}
	default:
		return LanguageEvaluation{Reason: ReasonLanguageWarning, Banned: banned}
	}
}

func languageBanned(l ProgrammingLanguage, area Area, frameworks []Framework) bool {
	switch l {
	case LanguagePHP, LanguageRuby:
		return true
	case LanguagePython:
		switch area {
		case AreaBackend, AreaFrontend, AreaFullstack, AreaMobile:
			return true
		}
		return false
	case LanguageTypeScript, LanguageJavaScript:
		switch area {
		case AreaFrontend:
			return false
		case AreaBackend, AreaFullstack:
			return !slices.Contains(frameworks, FrameworkNestJS)
		}
		return true
	}
	return false
}
