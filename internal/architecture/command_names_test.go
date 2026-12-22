package architecture_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

const (
	commandNamePrefix        = "command.name."
	commandDescriptionPrefix = "command.description."
	commandChoicePrefix      = "command.choice."
	maxCommandNameLength     = 32
	maxCommandTextLength     = 100
	modifierLetterApostrophe = 'ʼ'
)

func isSchemeKey(key string) bool {
	return strings.HasPrefix(key, commandNamePrefix) ||
		strings.HasPrefix(key, commandDescriptionPrefix) ||
		strings.HasPrefix(key, commandChoicePrefix)
}

func schemeKeys(bundle map[string]string) map[string]string {
	keys := map[string]string{}
	for key, text := range bundle {
		if isSchemeKey(key) {
			keys[key] = text
		}
	}
	return keys
}

func schemeKeyDiffs(leftName string, left map[string]string, rightName string, right map[string]string) []string {
	return bundleKeyDiffs(leftName, schemeKeys(left), rightName, schemeKeys(right))
}

func validCommandNameRune(r rune) bool {
	switch {
	case r == '-' || r == '_' || r == modifierLetterApostrophe:
		return true
	case unicode.Is(unicode.Devanagari, r) || unicode.Is(unicode.Thai, r):
		return true
	}
	return (unicode.IsLetter(r) || unicode.IsNumber(r)) && unicode.ToLower(r) == r
}

func commandNameProblem(locale, key, name string) string {
	length := utf8.RuneCountInString(name)
	if length < 1 || length > maxCommandNameLength {
		return fmt.Sprintf("%s: %q is %q with %d characters, want 1 to %d", locale, key, name, length, maxCommandNameLength)
	}
	for _, r := range name {
		if !validCommandNameRune(r) {
			return fmt.Sprintf("%s: %q is %q, which holds %q: a name has lower case letters, digits, - and _ only", locale, key, name, r)
		}
		if locale == "pt-BR" && accentedLetter.MatchString(string(r)) {
			return fmt.Sprintf("%s: %q is %q, which holds the accented letter %q", locale, key, name, r)
		}
	}
	return ""
}

func parentPath(path string) string {
	cut := strings.LastIndex(path, ".")
	if cut < 0 {
		return ""
	}
	return path[:cut]
}

func commandNameProblems(locale string, bundle map[string]string) []string {
	var problems []string
	siblings := map[string]map[string]string{}
	for _, key := range sortedKeys(bundle) {
		text := bundle[key]
		switch {
		case strings.HasPrefix(key, commandNamePrefix):
			path := strings.TrimPrefix(key, commandNamePrefix)
			if problem := commandNameProblem(locale, key, text); problem != "" {
				problems = append(problems, problem)
			}
			if _, ok := bundle[commandDescriptionPrefix+path]; !ok {
				problems = append(problems, fmt.Sprintf("%s lacks %q", locale, commandDescriptionPrefix+path))
			}
			parent := parentPath(path)
			if siblings[parent] == nil {
				siblings[parent] = map[string]string{}
			}
			if other, taken := siblings[parent][text]; taken {
				problems = append(problems, fmt.Sprintf("%s: %q and %q have the same name %q", locale, other, key, text))
			} else {
				siblings[parent][text] = key
			}
		case strings.HasPrefix(key, commandDescriptionPrefix):
			path := strings.TrimPrefix(key, commandDescriptionPrefix)
			if _, ok := bundle[commandNamePrefix+path]; !ok {
				problems = append(problems, fmt.Sprintf("%s lacks %q", locale, commandNamePrefix+path))
			}
			if n := utf8.RuneCountInString(strings.TrimSpace(text)); n < 1 || n > maxCommandTextLength {
				problems = append(problems, fmt.Sprintf("%s: %q has %d characters, want 1 to %d", locale, key, n, maxCommandTextLength))
			}
		case strings.HasPrefix(key, commandChoicePrefix):
			if n := utf8.RuneCountInString(strings.TrimSpace(text)); n < 1 || n > maxCommandTextLength {
				problems = append(problems, fmt.Sprintf("%s: %q has %d characters, want 1 to %d", locale, key, n, maxCommandTextLength))
			}
		}
	}
	return problems
}

func sortedKeys(bundle map[string]string) []string {
	keys := make([]string, 0, len(bundle))
	for key := range bundle {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

func completeCommandBundle() map[string]string {
	return map[string]string{
		"command.name.vacant":                     "vacant",
		"command.description.vacant":              "Administer Vacant",
		"command.name.vacant.setup":               "setup",
		"command.description.vacant.setup":        "Set up the forum",
		"command.name.vacant.setup.forum":         "forum",
		"command.description.vacant.setup.forum":  "The forum",
		"command.name.vacant.setup.locale":        "locale",
		"command.description.vacant.setup.locale": "The language",
		"command.choice.vacant.setup.locale.en":   "English",
	}
}

func expectOneProblem(t *testing.T, problems []string, locale, key string) {
	t.Helper()
	if len(problems) != 1 || !strings.Contains(problems[0], locale) || !strings.Contains(problems[0], key) {
		t.Fatalf("problems = %v, want one naming %s and %s", problems, locale, key)
	}
}

func TestCommandNameCheckAcceptsACompleteBundle(t *testing.T) {
	if problems := commandNameProblems("en", completeCommandBundle()); len(problems) != 0 {
		t.Fatalf("problems = %v, want none", problems)
	}
}

func TestCommandNameCheckRejectsABadName(t *testing.T) {
	cases := map[string]struct {
		locale string
		name   string
		bad    bool
	}{
		"thirty-two letters":   {"en", strings.Repeat("x", 32), false},
		"thirty-three letters": {"en", strings.Repeat("x", 33), true},
		"empty":                {"en", "", true},
		"upper case letter":    {"en", "Setup", true},
		"space":                {"en", "set up", true},
		"dash and underscore":  {"en", "set-up_2", false},
		"accent in en":         {"en", "pr" + string(rune(0xe9)) + "via", false},
		"accent in pt-BR":      {"pt-BR", "pr" + string(rune(0xe9)) + "via", true},
		"no accent in pt-BR":   {"pt-BR", "previa", false},
		"modifier apostrophe":  {"en", "aʼb", false},
		"ASCII apostrophe":     {"en", "a'b", true},
		"Devanagari letters":   {"en", "नाम", false},
		"slash":                {"en", "a/b", true},
	}
	for label, tc := range cases {
		t.Run(label, func(t *testing.T) {
			bundle := completeCommandBundle()
			bundle["command.name.vacant.setup.forum"] = tc.name
			problems := commandNameProblems(tc.locale, bundle)
			if !tc.bad {
				if len(problems) != 0 {
					t.Fatalf("problems = %v, want none", problems)
				}
				return
			}
			expectOneProblem(t, problems, tc.locale, "command.name.vacant.setup.forum")
		})
	}
}

func TestCommandNameCheckRejectsABadDescription(t *testing.T) {
	cases := map[string]struct {
		text string
		bad  bool
	}{
		"one hundred characters":         {strings.Repeat("x", 100), false},
		"one hundred accented letters":   {strings.Repeat(string(rune(0xe9)), 100), false},
		"one hundred and one characters": {strings.Repeat("x", 101), true},
		"empty":                          {"", true},
		"blank":                          {"  ", true},
	}
	for label, tc := range cases {
		t.Run(label, func(t *testing.T) {
			bundle := completeCommandBundle()
			bundle["command.description.vacant.setup"] = tc.text
			problems := commandNameProblems("pt-BR", bundle)
			if !tc.bad {
				if len(problems) != 0 {
					t.Fatalf("problems = %v, want none", problems)
				}
				return
			}
			expectOneProblem(t, problems, "pt-BR", "command.description.vacant.setup")
		})
	}
}

func TestCommandNameCheckRejectsABadChoiceName(t *testing.T) {
	cases := map[string]struct {
		text string
		bad  bool
	}{
		"spaces, upper case and accents": {"Portugu" + string(rune(0xea)) + "s (Brasil)", false},
		"one hundred characters":         {strings.Repeat("x", 100), false},
		"one hundred and one characters": {strings.Repeat("x", 101), true},
		"empty":                          {"", true},
	}
	for label, tc := range cases {
		t.Run(label, func(t *testing.T) {
			bundle := completeCommandBundle()
			bundle["command.choice.vacant.setup.locale.en"] = tc.text
			problems := commandNameProblems("pt-BR", bundle)
			if !tc.bad {
				if len(problems) != 0 {
					t.Fatalf("problems = %v, want none", problems)
				}
				return
			}
			expectOneProblem(t, problems, "pt-BR", "command.choice.vacant.setup.locale.en")
		})
	}
}

func TestCommandNameCheckRejectsTwoOptionsWithTheSameName(t *testing.T) {
	bundle := completeCommandBundle()
	bundle["command.name.vacant.setup.locale"] = "forum"
	problems := commandNameProblems("en", bundle)
	if len(problems) != 1 || !strings.Contains(problems[0], "en") ||
		!strings.Contains(problems[0], "command.name.vacant.setup.forum") ||
		!strings.Contains(problems[0], "command.name.vacant.setup.locale") {
		t.Fatalf("problems = %v, want one naming en and both keys", problems)
	}
}

func TestCommandNameCheckRejectsTwoCommandsWithTheSameName(t *testing.T) {
	bundle := completeCommandBundle()
	bundle["command.name.notify"] = "vacant"
	bundle["command.description.notify"] = "Notify"
	problems := commandNameProblems("pt-BR", bundle)
	if len(problems) != 1 || !strings.Contains(problems[0], "pt-BR") ||
		!strings.Contains(problems[0], "command.name.notify") ||
		!strings.Contains(problems[0], "command.name.vacant") {
		t.Fatalf("problems = %v, want one naming pt-BR and both keys", problems)
	}
}

func TestCommandNameCheckAllowsTheSameNameUnderDifferentCommands(t *testing.T) {
	bundle := completeCommandBundle()
	bundle["command.name.notify"] = "notify"
	bundle["command.description.notify"] = "Notify"
	bundle["command.name.notify.setup"] = "setup"
	bundle["command.description.notify.setup"] = "Set up"
	if problems := commandNameProblems("en", bundle); len(problems) != 0 {
		t.Fatalf("problems = %v, want none", problems)
	}
}

func TestCommandNameCheckNamesAMissingPair(t *testing.T) {
	bundle := completeCommandBundle()
	delete(bundle, "command.description.vacant.setup.forum")
	expectOneProblem(t, commandNameProblems("en", bundle), "en", "command.description.vacant.setup.forum")

	bundle = completeCommandBundle()
	delete(bundle, "command.name.vacant.setup.forum")
	expectOneProblem(t, commandNameProblems("pt-BR", bundle), "pt-BR", "command.name.vacant.setup.forum")
}

func TestCommandKeyParityNamesTheKeyAndTheLocale(t *testing.T) {
	en := completeCommandBundle()
	ptBR := completeCommandBundle()
	delete(ptBR, "command.choice.vacant.setup.locale.en")
	ptBR["post.title.worldwide"] = "Mundo"
	diffs := schemeKeyDiffs("pt-BR", ptBR, "en", en)
	want := `"command.choice.vacant.setup.locale.en" is in en and not in pt-BR`
	if len(diffs) != 1 || diffs[0] != want {
		t.Fatalf("diffs = %v, want [%s]", diffs, want)
	}
}

func TestMessageBundlesHaveTheSameCommandKeys(t *testing.T) {
	ptBR, en := loadBundle(t, "pt-BR"), loadBundle(t, "en")
	if len(schemeKeys(en)) == 0 {
		t.Fatal("the en bundle has no command name key")
	}
	for _, d := range schemeKeyDiffs("pt-BR", ptBR, "en", en) {
		t.Error(d)
	}
}

func TestMessageBundlesHaveValidCommandNames(t *testing.T) {
	for _, locale := range []string{"pt-BR", "en"} {
		for _, problem := range commandNameProblems(locale, schemeKeys(loadBundle(t, locale))) {
			t.Error(problem)
		}
	}
}

func TestMessageBundlesNameTheCommandsOfTheSpec(t *testing.T) {
	want := map[string]map[string]string{
		"en": {
			"command.name.vacant":                      "vacant",
			"command.name.vacant.setup":                "setup",
			"command.name.vacant.setup.forum":          "forum",
			"command.name.vacant.setup.locale":         "locale",
			"command.name.vacant.preview":              "preview",
			"command.name.notify":                      "notify",
			"command.name.notify.set":                  "set",
			"command.name.notify.set.include_no_stack": "include_no_stack",
			"command.name.notify.show":                 "show",
			"command.name.notify.clear":                "clear",
			"command.name.jobs":                        "jobs",
			"command.name.jobs.search":                 "search",
			"command.name.jobs.search.area":            "area",
			"command.name.jobs.search.level":           "level",
			"command.name.jobs.search.work_model":      "work_model",
			"command.name.jobs.search.contract":        "contract",
			"command.name.jobs.search.language":        "language",
			"command.name.jobs.search.currency":        "currency",
			"command.name.jobs.search.country":         "country",
			"command.name.jobs.search.minimum_salary":  "minimum_salary",
			"command.name.jobs.search.period":          "period",
			"command.name.jobs.search.keyword":         "keyword",
			"command.name.jobs.search.page":            "page",
		},
		"pt-BR": {
			"command.name.vacant":                      "vacant",
			"command.name.vacant.setup":                "configurar",
			"command.name.vacant.setup.forum":          "forum",
			"command.name.vacant.setup.locale":         "idioma",
			"command.name.vacant.preview":              "previa",
			"command.name.notify":                      "notificar",
			"command.name.notify.set":                  "definir",
			"command.name.notify.set.include_no_stack": "incluir_sem_stack",
			"command.name.notify.show":                 "ver",
			"command.name.notify.clear":                "limpar",
			"command.name.jobs":                        "vagas",
			"command.name.jobs.search":                 "buscar",
			"command.name.jobs.search.area":            "area",
			"command.name.jobs.search.level":           "nivel",
			"command.name.jobs.search.work_model":      "modelo_trabalho",
			"command.name.jobs.search.contract":        "contrato",
			"command.name.jobs.search.language":        "linguagem",
			"command.name.jobs.search.currency":        "moeda",
			"command.name.jobs.search.country":         "pais",
			"command.name.jobs.search.minimum_salary":  "salario_minimo",
			"command.name.jobs.search.period":          "periodo",
			"command.name.jobs.search.keyword":         "palavra_chave",
			"command.name.jobs.search.page":            "pagina",
		},
	}
	for locale, names := range want {
		bundle := loadBundle(t, locale)
		for key, name := range names {
			if got := bundle[key]; got != name {
				t.Errorf("%s: %q = %q, want %q", locale, key, got, name)
			}
			description := commandDescriptionPrefix + strings.TrimPrefix(key, commandNamePrefix)
			if strings.TrimSpace(bundle[description]) == "" {
				t.Errorf("%s lacks %q", locale, description)
			}
		}
		for _, value := range []string{"en", "pt-BR"} {
			key := commandChoicePrefix + "vacant.setup.locale." + value
			if strings.TrimSpace(bundle[key]) == "" {
				t.Errorf("%s lacks %q", locale, key)
			}
		}
		for _, value := range []string{"hour", "month", "year"} {
			key := commandChoicePrefix + "jobs.search.period." + value
			if strings.TrimSpace(bundle[key]) == "" {
				t.Errorf("%s lacks %q", locale, key)
			}
		}
	}
}
