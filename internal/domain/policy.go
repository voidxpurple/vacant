package domain

import (
	"errors"
	"fmt"
	"slices"
)

// ErrInvalidLanguagePolicy is returned when the data of a language policy is
// not consistent.
var ErrInvalidLanguagePolicy = errors.New("invalid language policy")

// FrameworkException lifts the area limit of a rule in Areas when the job
// names Framework (R-005).
type FrameworkException struct {
	Framework Framework
	Areas     []Area
}

// LanguageRule limits the Languages it lists to areas. Exactly one of
// BannedIn (the languages are banned in those areas) and AllowedIn (banned
// in every other area) is set. Exceptions apply to AllowedIn rules only.
type LanguageRule struct {
	Languages  []ProgrammingLanguage
	BannedIn   []Area
	AllowedIn  []Area
	Exceptions []FrameworkException
}

// LanguagePolicy is the language policy of R-005. Build it with
// NewLanguagePolicy; the zero value bans nothing.
type LanguagePolicy struct {
	banned []ProgrammingLanguage
	rules  []LanguageRule
}

// NewLanguagePolicy builds the policy from the languages banned everywhere
// and the area-limited rules. It fails with ErrInvalidLanguagePolicy when a
// value is outside its catalog, a rule is inconsistent, or a language is
// listed twice. The policy keeps its own copy of the data.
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

// Evaluate applies the policy. It rejects only when every detected language
// is banned for the area, and warns about the banned ones otherwise. A job
// with no language is never rejected.
func (p LanguagePolicy) Evaluate(
	area Area, languages []ProgrammingLanguage, frameworks []Framework,
) LanguageEvaluation {
	ordered := OrderLanguages(languages)
	var banned []ProgrammingLanguage
	for _, l := range ordered {
		if p.isBanned(l, area, frameworks) {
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
