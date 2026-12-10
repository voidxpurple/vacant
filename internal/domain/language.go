package domain

import (
	"slices"
	"strings"
)

type ProgrammingLanguage string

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

type Framework string

const FrameworkNestJS Framework = "Nest.js"

const (
	ReasonLanguageBanned  RejectionReason = "language-banned"
	ReasonLanguageWarning RejectionReason = "language-warning"
)

func ProgrammingLanguages() []ProgrammingLanguage {
	return []ProgrammingLanguage{
		LanguageSQL, LanguageRust, LanguageC, LanguageCPP, LanguageCSharp,
		LanguageJava, LanguageKotlin, LanguageGo, LanguageElixir, LanguageLua,
		LanguagePython, LanguageTypeScript, LanguageJavaScript, LanguagePHP,
		LanguageRuby,
	}
}

func PriorityLanguages() []ProgrammingLanguage {
	return ProgrammingLanguages()[:10]
}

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

func ParseFramework(s string) (Framework, error) {
	key := strings.ToLower(strings.TrimSpace(s))
	switch key {
	case "nest.js", "nestjs":
		return FrameworkNestJS, nil
	}
	return "", &UnknownCatalogValueError{Catalog: "framework", Value: s}
}

func OrderLanguages(languages []ProgrammingLanguage) []ProgrammingLanguage {
	out := make([]ProgrammingLanguage, 0, len(languages))
	for _, l := range ProgrammingLanguages() {
		if slices.Contains(languages, l) {
			out = append(out, l)
		}
	}
	return out
}

type LanguageEvaluation struct {
	Reason RejectionReason
	Banned []ProgrammingLanguage
}

func (e LanguageEvaluation) Rejected() bool { return e.Reason == ReasonLanguageBanned }
