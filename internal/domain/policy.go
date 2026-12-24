package domain

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

var ErrInvalidLanguagePolicy = errors.New("invalid language policy")

type FrameworkException struct {
	Framework Framework
	Areas     []Area
}

type LanguageRule struct {
	Languages  []ProgrammingLanguage
	BannedIn   []Area
	AllowedIn  []Area
	Exceptions []FrameworkException
}

type LanguagePolicy struct {
	banned []ProgrammingLanguage
	rules  []LanguageRule
}

func NewLanguagePolicy(
	banned []ProgrammingLanguage, rules []LanguageRule,
) (LanguagePolicy, error) {
	seen := map[ProgrammingLanguage]bool{}
	claim := func(where string, l ProgrammingLanguage) error {
		if !slices.Contains(ProgrammingLanguages(), l) {
			return invalidPolicy("%s: unknown language %q", where, l)
		}
		if seen[l] {
			return invalidPolicy("%s: language %q is listed twice", where, l)
		}
		seen[l] = true
		return nil
	}
	p := LanguagePolicy{banned: slices.Clone(banned)}
	for i, l := range banned {
		if err := claim(fmt.Sprintf("banned[%d]", i), l); err != nil {
			return LanguagePolicy{}, err
		}
	}
	for i, r := range rules {
		where := fmt.Sprintf("rule[%d]", i)
		if err := validateRule(where, r); err != nil {
			return LanguagePolicy{}, err
		}
		for _, l := range r.Languages {
			if err := claim(where, l); err != nil {
				return LanguagePolicy{}, err
			}
		}
		p.rules = append(p.rules, cloneRule(r))
	}
	return p, nil
}

func invalidPolicy(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidLanguagePolicy, fmt.Sprintf(format, args...))
}

func validateAreas(where string, areas []Area) error {
	if len(areas) == 0 {
		return invalidPolicy("%s: no areas", where)
	}
	for _, a := range areas {
		if !slices.Contains(Areas(), a) {
			return invalidPolicy("%s: unknown area %q", where, a)
		}
	}
	return nil
}

func validateRule(where string, r LanguageRule) error {
	if len(r.Languages) == 0 {
		return invalidPolicy("%s: no languages", where)
	}
	if (len(r.BannedIn) == 0) == (len(r.AllowedIn) == 0) {
		return invalidPolicy("%s: set exactly one of banned and allowed areas", where)
	}
	if err := validateAreas(where, slices.Concat(r.BannedIn, r.AllowedIn)); err != nil {
		return err
	}
	if len(r.BannedIn) > 0 && len(r.Exceptions) > 0 {
		return invalidPolicy("%s: exceptions need allowed areas", where)
	}
	for i, e := range r.Exceptions {
		at := fmt.Sprintf("%s exception[%d]", where, i)
		if !slices.Contains(Frameworks(), e.Framework) {
			return invalidPolicy("%s: unknown framework %q", at, e.Framework)
		}
		if err := validateAreas(at, e.Areas); err != nil {
			return err
		}
	}
	return nil
}

func cloneRule(r LanguageRule) LanguageRule {
	out := LanguageRule{
		Languages: slices.Clone(r.Languages),
		BannedIn:  slices.Clone(r.BannedIn),
		AllowedIn: slices.Clone(r.AllowedIn),
	}
	for _, e := range r.Exceptions {
		out.Exceptions = append(out.Exceptions,
			FrameworkException{Framework: e.Framework, Areas: slices.Clone(e.Areas)})
	}
	return out
}

func (p LanguagePolicy) AllowedLanguages() []ProgrammingLanguage {
	all := ProgrammingLanguages()
	allowed := make([]ProgrammingLanguage, 0, len(all))
	for _, l := range all {
		if !slices.Contains(p.banned, l) {
			allowed = append(allowed, l)
		}
	}
	return allowed
}

func (p LanguagePolicy) Evaluate(
	title string, area Area, languages []ProgrammingLanguage, frameworks []Framework,
) LanguageEvaluation {
	ordered := OrderLanguages(languages)
	var banned []ProgrammingLanguage
	hasAllowed := false
	for _, l := range ordered {
		if p.isBanned(l, area, frameworks) {
			banned = append(banned, l)
			continue
		}
		if l != LanguageSQL || isSQLTitle(title) {
			hasAllowed = true
		}
	}
	switch {
	case len(banned) == 0:
		return LanguageEvaluation{}
	case !hasAllowed:
		return LanguageEvaluation{Reason: ReasonLanguageBanned, Banned: banned}
	default:
		return LanguageEvaluation{Reason: ReasonLanguageWarning, Banned: banned}
	}
}

func isSQLTitle(title string) bool {
	lower := strings.ToLower(title)
	for _, word := range []string{"sql", "pl/sql", "t-sql", "dba", "database"} {
		if hasWholeWord(lower, word) {
			return true
		}
	}
	return false
}

func hasWholeWord(text, word string) bool {
	for from := 0; from <= len(text)-len(word); {
		at := strings.Index(text[from:], word)
		if at < 0 {
			return false
		}
		start := from + at
		end := start + len(word)
		if leftWordBoundary(text[:start]) && rightWordBoundary(text[end:]) {
			return true
		}
		from = start + 1
	}
	return false
}

func leftWordBoundary(before string) bool {
	r, size := utf8.DecodeLastRuneInString(before)
	return size == 0 || !isWordRune(r)
}

func rightWordBoundary(after string) bool {
	r, size := utf8.DecodeRuneInString(after)
	return size == 0 || !isWordRune(r)
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

func (p LanguagePolicy) isBanned(
	l ProgrammingLanguage, area Area, frameworks []Framework,
) bool {
	if slices.Contains(p.banned, l) {
		return true
	}
	for _, r := range p.rules {
		if !slices.Contains(r.Languages, l) {
			continue
		}
		if len(r.BannedIn) > 0 {
			return slices.Contains(r.BannedIn, area)
		}
		if slices.Contains(r.AllowedIn, area) {
			return false
		}
		for _, e := range r.Exceptions {
			if slices.Contains(e.Areas, area) && slices.Contains(frameworks, e.Framework) {
				return false
			}
		}
		return true
	}
	return false
}
