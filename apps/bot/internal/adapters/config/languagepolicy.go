package config

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"go.yaml.in/yaml/v4"

	"vacant/internal/domain"
)

// languagePolicyFile is the structure of language-policy.yaml (R-005).
type languagePolicyFile struct {
	BannedEverywhere []string          `yaml:"banned_everywhere"`
	AreaLimited      []areaLimitedRule `yaml:"area_limited"`
	Priority         []string          `yaml:"priority"`
}

type areaLimitedRule struct {
	Languages  []string        `yaml:"languages"`
	BannedIn   []string        `yaml:"banned_in"`
	AllowedIn  []string        `yaml:"allowed_in"`
	Exceptions []ruleException `yaml:"exceptions"`
}

type ruleException struct {
	Framework string   `yaml:"framework"`
	Areas     []string `yaml:"areas"`
}

// PriorityOrderError reports the first position where the priority list of
// the file differs from the priority languages of the domain. Got or Want is
// empty when one list ends first. It matches ErrInvalidLanguagePolicy with
// errors.Is.
type PriorityOrderError struct {
	Position int
	Got      string
	Want     string
}

func (e *PriorityOrderError) Error() string {
	return fmt.Sprintf("priority[%d]: got %q, want %q", e.Position, e.Got, e.Want)
}

// Unwrap lets errors.Is match ErrInvalidLanguagePolicy.
func (e *PriorityOrderError) Unwrap() error { return domain.ErrInvalidLanguagePolicy }

// LoadLanguagePolicy reads the language policy contract at path and builds
// the domain policy from it.
func LoadLanguagePolicy(ctx context.Context, path string) (domain.LanguagePolicy, error) {
	if err := ctx.Err(); err != nil {
		return domain.LanguagePolicy{}, fmt.Errorf("load language policy: %w", err)
	}
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return domain.LanguagePolicy{}, fmt.Errorf("load language policy: %w", err)
	}
	p, err := ParseLanguagePolicy(data)
	if err != nil {
		return domain.LanguagePolicy{}, fmt.Errorf("load language policy %s: %w", path, err)
	}
	return p, nil
}

// ParseLanguagePolicy builds the domain policy from the YAML of the
// contract. A language, area or framework outside its catalog fails the
// load and the error names the entry. The priority list must equal the
// priority languages of the domain, in the same order (R-006).
func ParseLanguagePolicy(data []byte) (domain.LanguagePolicy, error) {
	var f languagePolicyFile
	if err := yaml.Load(data, &f, yaml.WithKnownFields()); err != nil {
		return domain.LanguagePolicy{}, fmt.Errorf("decode language policy: %w", err)
	}
	banned, err := parseEntries("banned_everywhere", f.BannedEverywhere, domain.ParseProgrammingLanguage)
	if err != nil {
		return domain.LanguagePolicy{}, err
	}
	rules := make([]domain.LanguageRule, 0, len(f.AreaLimited))
	for i, r := range f.AreaLimited {
		rule, err := parseRule(fmt.Sprintf("area_limited[%d]", i), r)
		if err != nil {
			return domain.LanguagePolicy{}, err
		}
		rules = append(rules, rule)
	}
	if err := checkPriority(f.Priority); err != nil {
		return domain.LanguagePolicy{}, err
	}
	p, err := domain.NewLanguagePolicy(banned, rules)
	if err != nil {
		return domain.LanguagePolicy{}, fmt.Errorf("build language policy: %w", err)
	}
	return p, nil
}

func parseEntries[T any](key string, in []string, parse func(string) (T, error)) ([]T, error) {
	var out []T
	for i, s := range in {
		v, err := parse(s)
		if err != nil {
			return nil, fmt.Errorf("%s[%d]: %w", key, i, err)
		}
		out = append(out, v)
	}
	return out, nil
}

func parseRule(key string, r areaLimitedRule) (domain.LanguageRule, error) {
	var (
		rule domain.LanguageRule
		err  error
	)
	if rule.Languages, err = parseEntries(key+".languages", r.Languages, domain.ParseProgrammingLanguage); err != nil {
		return rule, err
	}
	if rule.BannedIn, err = parseEntries(key+".banned_in", r.BannedIn, domain.ParseArea); err != nil {
		return rule, err
	}
	if rule.AllowedIn, err = parseEntries(key+".allowed_in", r.AllowedIn, domain.ParseArea); err != nil {
		return rule, err
	}
	for i, e := range r.Exceptions {
		at := fmt.Sprintf("%s.exceptions[%d]", key, i)
		fw, err := domain.ParseFramework(e.Framework)
		if err != nil {
			return rule, fmt.Errorf("%s.framework: %w", at, err)
		}
		areas, err := parseEntries(at+".areas", e.Areas, domain.ParseArea)
		if err != nil {
			return rule, err
		}
		rule.Exceptions = append(rule.Exceptions, domain.FrameworkException{Framework: fw, Areas: areas})
	}
	return rule, nil
}

// checkPriority verifies that the priority list equals the priority
// languages of the domain in the same order, because the order ranks them
// (R-006). It fails with a PriorityOrderError at the first position that
// differs.
func checkPriority(in []string) error {
	got, err := parseEntries("priority", in, domain.ParseProgrammingLanguage)
	if err != nil {
		return err
	}
	want := domain.PriorityLanguages()
	for i := range max(len(got), len(want)) {
		var g, w string
		if i < len(got) {
			g = string(got[i])
		}
		if i < len(want) {
			w = string(want[i])
		}
		if g != w {
			return &PriorityOrderError{Position: i, Got: g, Want: w}
		}
	}
	return nil
}
