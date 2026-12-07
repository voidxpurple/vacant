package domain_test

import (
	"errors"
	"testing"

	"vacant/internal/domain"
)

// referenceRules holds the data of R-005, as language-policy.yaml does.
func referenceRules() ([]domain.ProgrammingLanguage, []domain.LanguageRule) {
	banned := []domain.ProgrammingLanguage{domain.LanguagePHP, domain.LanguageRuby}
	rules := []domain.LanguageRule{
		{
			Languages: []domain.ProgrammingLanguage{domain.LanguagePython},
			BannedIn: []domain.Area{
				domain.AreaBackend, domain.AreaFrontend, domain.AreaFullstack,
				domain.AreaMobile,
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
	}
	return banned, rules
}

func referencePolicy(t *testing.T) domain.LanguagePolicy {
	t.Helper()
	banned, rules := referenceRules()
	p, err := domain.NewLanguagePolicy(banned, rules)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestNewLanguagePolicyRejectsInvalidData(t *testing.T) {
	area := []domain.Area{domain.AreaBackend}
	tests := []struct {
		name   string
		banned []domain.ProgrammingLanguage
		rules  []domain.LanguageRule
	}{
		{"unknown banned language", langs{"Cobol"}, nil},
		{"duplicate banned language", langs{php, php}, nil},
		{"rule without languages", nil, []domain.LanguageRule{{BannedIn: area}}},
		{"unknown rule language", nil, []domain.LanguageRule{{Languages: langs{"Cobol"}, BannedIn: area}}},
		{"rule without areas", nil, []domain.LanguageRule{{Languages: langs{py}}}},
		{"rule with both area lists", nil, []domain.LanguageRule{{Languages: langs{py}, BannedIn: area, AllowedIn: area}}},
		{"unknown area", nil, []domain.LanguageRule{{Languages: langs{py}, BannedIn: []domain.Area{"moon"}}}},
		{"language in two rules", nil, []domain.LanguageRule{
			{Languages: langs{py}, BannedIn: area},
			{Languages: langs{py}, AllowedIn: area},
		}},
		{"language banned and ruled", langs{py}, []domain.LanguageRule{{Languages: langs{py}, BannedIn: area}}},
		{"exception on a banned-in rule", nil, []domain.LanguageRule{{
			Languages: langs{py}, BannedIn: area,
			Exceptions: []domain.FrameworkException{{Framework: domain.FrameworkNestJS, Areas: area}},
		}}},
		{"unknown exception framework", nil, []domain.LanguageRule{{
			Languages: langs{py}, AllowedIn: area,
			Exceptions: []domain.FrameworkException{{Framework: "express", Areas: area}},
		}}},
		{"exception without areas", nil, []domain.LanguageRule{{
			Languages: langs{py}, AllowedIn: area,
			Exceptions: []domain.FrameworkException{{Framework: domain.FrameworkNestJS}},
		}}},
		{"exception with unknown area", nil, []domain.LanguageRule{{
			Languages: langs{py}, AllowedIn: area,
			Exceptions: []domain.FrameworkException{{Framework: domain.FrameworkNestJS, Areas: []domain.Area{"moon"}}},
		}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := domain.NewLanguagePolicy(tt.banned, tt.rules)
			if !errors.Is(err, domain.ErrInvalidLanguagePolicy) {
				t.Fatalf("got %+v, %v; want ErrInvalidLanguagePolicy", p, err)
			}
		})
	}
}

func TestNewLanguagePolicyCopiesItsInput(t *testing.T) {
	banned, rules := referenceRules()
	p, err := domain.NewLanguagePolicy(banned, rules)
	if err != nil {
		t.Fatal(err)
	}
	banned[0] = domain.LanguageGo
	rules[0].BannedIn[0] = domain.AreaQA
	rules[1].Exceptions[0].Areas[0] = domain.AreaQA
	nest := []domain.Framework{domain.FrameworkNestJS}
	if !p.Evaluate(domain.AreaBackend, langs{php}, nil).Rejected() ||
		!p.Evaluate(domain.AreaBackend, langs{py}, nil).Rejected() ||
		p.Evaluate(domain.AreaBackend, langs{ts}, nest).Reason != "" {
		t.Fatal("policy changed with its input")
	}
}

func TestZeroLanguagePolicyBansNothing(t *testing.T) {
	var p domain.LanguagePolicy
	if got := p.Evaluate(domain.AreaBackend, langs{php, py}, nil); got.Reason != "" {
		t.Fatalf("got %+v, want no reason", got)
	}
}
