package architecture_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf16"

	"go.yaml.in/yaml/v4"

	"vacant/internal/app"
	"vacant/internal/domain"
)

const (
	schemaPath = "../../specs/003-job-model/contracts/job.schema.json"
	bundlesDir = "../../specs/004-publish-jobs/contracts/messages"
)

var accentedLetter = regexp.MustCompile(`[\x{00C0}-\x{00D6}\x{00D8}-\x{00F6}\x{00F8}-\x{024F}]`)

type schemaProperty struct {
	Type      string   `json:"type"`
	MaxLength *int     `json:"maxLength"`
	Pattern   string   `json:"pattern"`
	Enum      []string `json:"enum"`
	Items     struct {
		Enum []string `json:"enum"`
	} `json:"items"`
}

type jobSchema struct {
	Required             []string                  `json:"required"`
	Properties           map[string]schemaProperty `json:"properties"`
	AdditionalProperties *bool                     `json:"additionalProperties"`
}

func loadSchema(t *testing.T) jobSchema {
	t.Helper()
	data, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatalf("read %s: %v", schemaPath, err)
	}
	var schema jobSchema
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatalf("decode %s: %v", schemaPath, err)
	}
	return schema
}

func snakeCase(name string) string {
	runes := []rune(name)
	var out []rune
	for i, r := range runes {
		if i > 0 && unicode.IsUpper(r) {
			previousLower := unicode.IsLower(runes[i-1])
			acronymEnds := unicode.IsUpper(runes[i-1]) && i+1 < len(runes) && unicode.IsLower(runes[i+1])
			if previousLower || acronymEnds {
				out = append(out, '_')
			}
		}
		out = append(out, unicode.ToLower(r))
	}
	return string(out)
}

func completeCandidate(t *testing.T) domain.JobCandidate {
	t.Helper()
	brl, err := domain.NewCurrency("BRL")
	if err != nil {
		t.Fatalf("NewCurrency: %v", err)
	}
	amount, err := domain.NewMoney(900000, brl)
	if err != nil {
		t.Fatalf("NewMoney: %v", err)
	}
	salary, err := domain.NewFixedSalary(amount, domain.PeriodMonth)
	if err != nil {
		t.Fatalf("NewFixedSalary: %v", err)
	}
	country, err := domain.NewCountry("BR")
	if err != nil {
		t.Fatalf("NewCountry: %v", err)
	}
	language, err := domain.NewContentLanguage("pt-BR")
	if err != nil {
		t.Fatalf("NewContentLanguage: %v", err)
	}
	return domain.JobCandidate{
		Title:          "Backend Developer",
		Company:        "Acme",
		SourceName:     "fake",
		SourceURL:      "https://jobs.example/1",
		ContractType:   domain.ContractEmployee,
		WorkModel:      domain.WorkModelOnsite,
		Area:           domain.AreaBackend,
		Level:          domain.LevelSenior,
		Salary:         salary,
		Location:       domain.CountryLocation(country),
		Language:       language,
		StackLanguages: []domain.ProgrammingLanguage{domain.LanguageGo},
		PublishedAt:    time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC),
	}
}

type jobFieldNames struct {
	all      []string
	required []string
}

func jobFields(t *testing.T) jobFieldNames {
	t.Helper()
	var all, required []string
	candidateType := reflect.TypeFor[domain.JobCandidate]()
	for i := range candidateType.NumField() {
		name := snakeCase(candidateType.Field(i).Name)
		all = append(all, name)

		candidate := completeCandidate(t)
		reflect.ValueOf(&candidate).Elem().Field(i).SetZero()
		job, err := domain.NewJob(candidate)
		if err != nil {
			required = append(required, name)
			continue
		}
		if job.Fingerprint() == "" {
			t.Fatalf("NewJob accepted a candidate without %s and built no fingerprint", name)
		}
	}
	slices.Sort(all)
	slices.Sort(required)
	return jobFieldNames{all: all, required: required}
}

func stringsOf[T ~string](values []T) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = string(v)
	}
	slices.Sort(out)
	return out
}

func sorted(values []string) []string {
	out := slices.Clone(values)
	slices.Sort(out)
	return out
}

func TestJobFieldsAreDerivedFromTheJobType(t *testing.T) {
	fields := jobFields(t)
	all, required := fields.all, fields.required
	wantAll := []string{
		"apply_link", "area", "company", "contract_type", "expires_at", "language",
		"level", "location", "published_at", "salary", "source_name",
		"source_url", "stack_languages", "summary", "title", "work_model",
	}
	if !slices.Equal(all, wantAll) {
		t.Fatalf("fields = %v, want %v", all, wantAll)
	}
	optional := []string{
		"apply_link", "contract_type", "expires_at", "level",
		"location", "salary", "stack_languages", "summary", "work_model",
	}
	for _, name := range optional {
		if slices.Contains(required, name) {
			t.Fatalf("required = %v: %s is optional (R-001, R-003, R-005)", required, name)
		}
	}
	if len(required) != len(all)-len(optional) {
		t.Fatalf("required = %v: only %v are optional", required, optional)
	}
}

func TestSnakeCase(t *testing.T) {
	tests := map[string]string{
		"Title":        "title",
		"SourceURL":    "source_url",
		"PublishedAt":  "published_at",
		"ContractType": "contract_type",
		"URL":          "url",
	}
	for in, want := range tests {
		if got := snakeCase(in); got != want {
			t.Errorf("snakeCase(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestJobSchemaRequiredFieldsEqualTheJobType(t *testing.T) {
	schema := loadSchema(t)
	want := jobFields(t).required
	if got := sorted(schema.Required); !slices.Equal(got, want) {
		t.Fatalf("schema required = %v, Job requires %v", got, want)
	}
}

func TestJobSchemaPropertiesEqualTheJobFields(t *testing.T) {
	schema := loadSchema(t)
	want := jobFields(t).all
	got := make([]string, 0, len(schema.Properties))
	for name := range schema.Properties {
		got = append(got, name)
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("schema properties = %v, Job fields = %v", got, want)
	}
	if schema.AdditionalProperties == nil || *schema.AdditionalProperties {
		t.Fatal("the schema must set additionalProperties to false")
	}
}

func TestJobSchemaEnumsEqualTheCatalogs(t *testing.T) {
	schema := loadSchema(t)
	tests := []struct {
		property string
		got      []string
		want     []string
	}{
		{"contract_type", schema.Properties["contract_type"].Enum, stringsOf(domain.ContractTypes())},
		{"work_model", schema.Properties["work_model"].Enum, stringsOf(domain.WorkModels())},
		{"area", schema.Properties["area"].Enum, stringsOf(domain.Areas())},
		{"level", schema.Properties["level"].Enum, stringsOf(domain.Levels())},
		{"stack_languages", schema.Properties["stack_languages"].Items.Enum, stringsOf(domain.ProgrammingLanguages())},
	}
	for _, tt := range tests {
		t.Run(tt.property, func(t *testing.T) {
			if got := sorted(tt.got); !slices.Equal(got, tt.want) {
				t.Fatalf("schema enum = %v, Go catalog = %v", got, tt.want)
			}
		})
	}
}

func schemaNode(t *testing.T, node any, path ...string) map[string]any {
	t.Helper()
	for _, key := range path {
		object, ok := node.(map[string]any)
		if !ok {
			t.Fatalf("schema node before %q is not an object", key)
		}
		node, ok = object[key]
		if !ok {
			t.Fatalf("schema has no %q on the path %v", key, path)
		}
	}
	object, ok := node.(map[string]any)
	if !ok {
		t.Fatalf("schema node at %v is not an object", path)
	}
	return object
}

func loadSchemaTree(t *testing.T) map[string]any {
	t.Helper()
	data, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatalf("read %s: %v", schemaPath, err)
	}
	var tree map[string]any
	if err := json.Unmarshal(data, &tree); err != nil {
		t.Fatalf("decode %s: %v", schemaPath, err)
	}
	return tree
}

func anyStrings(t *testing.T, value any) []string {
	t.Helper()
	items, ok := value.([]any)
	if !ok {
		t.Fatalf("%v is not a list", value)
	}
	out := make([]string, len(items))
	for i, item := range items {
		s, ok := item.(string)
		if !ok {
			t.Fatalf("%v is not a string", item)
		}
		out[i] = s
	}
	return out
}

func TestJobSchemaLocationIsOneCountryOrARemoteScope(t *testing.T) {
	tree := loadSchemaTree(t)
	branches, ok := schemaNode(t, tree, "properties", "location")["oneOf"].([]any)
	if !ok || len(branches) != 2 {
		t.Fatalf("location oneOf = %v, want two branches", branches)
	}
	onsite := schemaNode(t, branches[0])
	if got := anyStrings(t, onsite["required"]); !slices.Equal(got, []string{"country"}) {
		t.Fatalf("country branch requires %v, want [country]", got)
	}
	if pattern := schemaNode(t, onsite, "properties", "country")["pattern"]; pattern != "^[A-Z]{2}$" {
		t.Fatalf("country pattern = %v", pattern)
	}
	remote := schemaNode(t, branches[1])
	if got := anyStrings(t, remote["required"]); !slices.Equal(got, []string{"scope"}) {
		t.Fatalf("scope branch requires %v, want [scope]", got)
	}
	scopes, ok := schemaNode(t, remote, "properties", "scope")["oneOf"].([]any)
	if !ok || len(scopes) != 3 {
		t.Fatalf("scope oneOf = %v, want worldwide, region and countries", scopes)
	}
	if got := schemaNode(t, scopes[0])["const"]; got != string(domain.ScopeWorldwide) {
		t.Fatalf("worldwide const = %v", got)
	}
	regions := anyStrings(t, schemaNode(t, scopes[1], "properties", "region")["enum"])
	if !slices.Equal(sorted(regions), stringsOf(domain.Regions())) {
		t.Fatalf("region enum = %v, Go regions = %v", regions, stringsOf(domain.Regions()))
	}
	list := schemaNode(t, scopes[2], "properties", "countries")
	if list["minItems"] != float64(1) || list["uniqueItems"] != true {
		t.Fatalf("countries = %v, want at least one distinct country", list)
	}
	if pattern := schemaNode(t, list, "items")["pattern"]; pattern != "^[A-Z]{2}$" {
		t.Fatalf("country item pattern = %v", pattern)
	}
}

func TestJobSchemaRejectsTheOldContractValues(t *testing.T) {
	enum := loadSchema(t).Properties["contract_type"].Enum
	for _, old := range []string{"CLT", "PJ"} {
		if slices.Contains(enum, old) {
			t.Errorf("contract_type still allows %q", old)
		}
	}
	for _, want := range []string{"employee", "contractor", "internship"} {
		if !slices.Contains(enum, want) {
			t.Errorf("contract_type does not allow %q", want)
		}
	}
}

func TestJobSchemaSalaryIsOptionalAndKeepsItsFigureWhole(t *testing.T) {
	schema := loadSchema(t)
	if slices.Contains(schema.Required, "salary") {
		t.Fatal("salary must not be required: a job can exist without one (R-003)")
	}
	salary := schemaNode(t, loadSchemaTree(t), "properties", "salary")
	if got := anyStrings(t, salary["required"]); !slices.Equal(sorted(got), []string{"currency", "max", "min", "period"}) {
		t.Fatalf("a present salary requires %v, want min, max, currency and period", got)
	}
}

func TestJobSchemaOptionalTextPropertiesAreStrings(t *testing.T) {
	schema := loadSchema(t)
	for _, name := range []string{"apply_link", "summary"} {
		if got := schema.Properties[name].Type; got != "string" {
			t.Errorf("%s type = %q, want string", name, got)
		}
		if slices.Contains(schema.Required, name) {
			t.Errorf("%s must not be required", name)
		}
	}
}

func TestJobSchemaMaxLengthsEqualTheDomainBounds(t *testing.T) {
	schema := loadSchema(t)
	tests := map[string]int{
		"title":       domain.MaxTitleLength,
		"company":     domain.MaxCompanyLength,
		"source_name": domain.MaxSourceNameLength,
		"source_url":  domain.MaxSourceURLLength,
		"apply_link":  domain.MaxApplyLinkLength,
		"summary":     domain.MaxSummaryLength,
	}
	for property, want := range tests {
		t.Run(property, func(t *testing.T) {
			got := schema.Properties[property].MaxLength
			if got == nil {
				t.Fatalf("%s has no maxLength, want %d", property, want)
			}
			if *got != want {
				t.Fatalf("%s maxLength = %d, domain bound = %d", property, *got, want)
			}
		})
	}
}

func TestJobSchemaLinkPatternsAreAsciiAndEqual(t *testing.T) {
	schema := loadSchema(t)
	source := schema.Properties["source_url"].Pattern
	apply := schema.Properties["apply_link"].Pattern
	if source != apply {
		t.Fatalf("source_url pattern = %q, apply_link pattern = %q, want equal", source, apply)
	}
	pattern, err := regexp.Compile(source)
	if err != nil {
		t.Fatalf("compile %q: %v", source, err)
	}
	if !pattern.MatchString("https://127.0.0.1/jobs/1") {
		t.Errorf("pattern %q rejects an ASCII URL", source)
	}
	if pattern.MatchString("https://127.0.0.1/vagas/caf\xc3\xa9") {
		t.Errorf("pattern %q accepts a non-ASCII URL", source)
	}
}

func bundleKeyDiffs(leftName string, left map[string]string, rightName string, right map[string]string) []string {
	var diffs []string
	for key := range left {
		if _, ok := right[key]; !ok {
			diffs = append(diffs, fmt.Sprintf("%q is in %s and not in %s", key, leftName, rightName))
		}
	}
	for key := range right {
		if _, ok := left[key]; !ok {
			diffs = append(diffs, fmt.Sprintf("%q is in %s and not in %s", key, rightName, leftName))
		}
	}
	slices.Sort(diffs)
	return diffs
}

func parseBundle(data []byte) (map[string]string, error) {
	bundle := map[string]string{}
	if err := yaml.Unmarshal(data, &bundle); err != nil {
		return nil, fmt.Errorf("decode bundle: %w", err)
	}
	return bundle, nil
}

func loadBundle(t *testing.T, locale string) map[string]string {
	t.Helper()
	path := filepath.Join(bundlesDir, locale+".yaml")
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	bundle, err := parseBundle(data)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return bundle
}

func TestMessageBundlesHaveTheSameKeys(t *testing.T) {
	ptBR, en := loadBundle(t, "pt-BR"), loadBundle(t, "en")
	if len(ptBR) == 0 {
		t.Fatal("the pt-BR bundle has no key")
	}
	for _, d := range bundleKeyDiffs("pt-BR", ptBR, "en", en) {
		t.Error(d)
	}
}

func TestMessageBundlesHaveNoEmptyMessage(t *testing.T) {
	for _, locale := range []string{"pt-BR", "en"} {
		for key, message := range loadBundle(t, locale) {
			if strings.TrimSpace(message) == "" {
				t.Errorf("%s: %q is empty", locale, key)
			}
		}
	}
}

func TestMessageBundlesCoverThePostTemplate(t *testing.T) {
	for _, locale := range []string{"pt-BR", "en"} {
		bundle := loadBundle(t, locale)
		for _, key := range app.PostMessageKeys() {
			if _, ok := bundle[key]; !ok {
				t.Errorf("%s lacks %q (R-007)", locale, key)
			}
		}
		renderer, err := app.NewPostRenderer(bundle)
		if err != nil {
			t.Errorf("%s bundle cannot build a PostRenderer: %v", locale, err)
		} else if reflect.ValueOf(renderer).IsZero() {
			t.Errorf("%s bundle built an empty PostRenderer", locale)
		}
	}
}

func TestMessageBundlesCoverTheSearchResultTemplate(t *testing.T) {
	placeholders := map[string][]string{
		app.MessageSearchPage:           {"{page}", "{pages}", "{total}"},
		app.MessageSearchPageOutOfRange: {"{page}", "{pages}"},
	}
	for _, locale := range []string{"pt-BR", "en"} {
		bundle := loadBundle(t, locale)
		for _, key := range app.SearchMessageKeys() {
			if _, ok := bundle[key]; !ok {
				t.Errorf("%s lacks %q (R-014, R-018)", locale, key)
			}
		}
		for key, tokens := range placeholders {
			for _, token := range tokens {
				if !strings.Contains(bundle[key], token) {
					t.Errorf("%s: %s lacks %s", locale, key, token)
				}
			}
		}
		renderer, err := app.NewSearchResultRenderer(bundle)
		if err != nil {
			t.Errorf("%s bundle cannot build a SearchResultRenderer: %v", locale, err)
		} else if reflect.ValueOf(renderer).IsZero() {
			t.Errorf("%s bundle built an empty SearchResultRenderer", locale)
		}
	}
}

func TestMessageBundlesCoverTheSearchCommandMessages(t *testing.T) {
	placeholders := map[string][]string{
		"command.jobs.invalid_option": {"{option}"},
		"command.jobs.missing_option": {"{option}"},
		"command.jobs.cooldown":       {"{seconds}"},
	}
	for _, locale := range []string{"pt-BR", "en"} {
		bundle := loadBundle(t, locale)
		for key, tokens := range placeholders {
			text, ok := bundle[key]
			if !ok {
				t.Errorf("%s lacks %q (R-014, R-018)", locale, key)
				continue
			}
			for _, token := range tokens {
				if !strings.Contains(text, token) {
					t.Errorf("%s: %s lacks %s", locale, key, token)
				}
			}
		}
	}
}

func TestMessageBundlesCoverDMJobAlert(t *testing.T) {
	for _, locale := range []string{"pt-BR", "en"} {
		bundle := loadBundle(t, locale)
		text, ok := bundle["dm.job_alert"]
		if !ok {
			t.Errorf("%s lacks %q (R-037)", locale, "dm.job_alert")
			continue
		}
		for _, token := range []string{"{title}", "{filters}", "{link}"} {
			if !strings.Contains(text, token) {
				t.Errorf("%s: dm.job_alert lacks %s", locale, token)
			}
		}
		for _, key := range app.DMMessageKeys() {
			if strings.TrimSpace(bundle[key]) == "" {
				t.Errorf("%s lacks %q (R-037)", locale, key)
			}
		}
	}
}

func TestMessageBundlesCoverNotifyCommandMessages(t *testing.T) {
	required := []string{
		"command.notify.menu.stacks",
		"command.notify.menu.areas",
		"command.notify.menu.levels",
		"command.notify.menu.work_models",
		"command.notify.menu.contract_types",
		"command.notify.menu.locations",
		"command.notify.menu.muted_sources",
		"command.notify.no_source",
		"command.notify.menu.include_no_stack",
		"command.notify.menu.include_missing_data",
		"command.notify.set_prompt",
		"command.notify.locations_prompt",
		"command.notify.saved",
		"command.notify.dm_blocked",
		"command.notify.confirm_dm",
		"command.notify.empty",
		"command.notify.cleared",
		"command.notify.show",
		"command.notify.muted_only",
		"command.notify.any",
		"command.notify.yes",
		"command.notify.no",
		"command.notify.location.brazil",
		"command.notify.location.international",
	}
	showTokens := []string{
		"{stacks}", "{areas}", "{levels}", "{work_models}", "{contract_types}", "{locations}", "{muted_sources}",
		"{include_no_stack}",
	}
	for _, locale := range []string{"pt-BR", "en"} {
		bundle := loadBundle(t, locale)
		for _, key := range required {
			if strings.TrimSpace(bundle[key]) == "" {
				t.Errorf("%s lacks %q (R-037, R-018)", locale, key)
			}
		}
		show := bundle["command.notify.show"]
		for _, token := range showTokens {
			if !strings.Contains(show, token) {
				t.Errorf("%s: command.notify.show lacks %s", locale, token)
			}
		}
	}
}

func TestPinnedGuidePostNamesNoNotifyOption(t *testing.T) {
	for _, locale := range []string{"pt-BR", "en"} {
		body := loadBundle(t, locale)["guide.body"]
		for _, option := range []string{"include_no_stack", "include_missing_data", "incluir_sem_stack", "incluir_dados_ausentes"} {
			if strings.Contains(body, option) {
				t.Errorf("%s: guide.body names %q, but /notify set takes no option (R-037)", locale, option)
			}
		}
	}
}

func TestPortugueseGuideBodyRepeatsNoWordAndWritesBrasilInFull(t *testing.T) {
	body := loadBundle(t, "pt-BR")["guide.body"]
	words := strings.Fields(body)
	for i := 1; i < len(words); i++ {
		if words[i] == words[i-1] && strings.IndexFunc(words[i], unicode.IsLetter) >= 0 {
			t.Errorf("guide.body repeats the word %q", words[i])
		}
	}
	isNotLetter := func(r rune) bool { return !unicode.IsLetter(r) }
	if slices.Contains(strings.FieldsFunc(body, isNotLetter), "BR") {
		t.Error("guide.body abbreviates Brasil as BR")
	}
}

const (
	maxGuideTitleUnits = 100
	maxGuideBodyUnits  = 2000
)

func TestMessageBundlesCoverThePinnedGuidePost(t *testing.T) {
	cases := map[string]struct {
		subjects   []string
		terms      []string
		commands   []string
		adminTerms []string
	}{
		"en": {
			subjects: []string{
				"schedule",
				"title",
				"tags",
				"filters",
				"/notify set",
			},
			terms:      []string{"six filters", "mute sources"},
			commands:   []string{"/notify set", "/notify show", "/notify clear", "/jobs search"},
			adminTerms: []string{"/vacant", "setup", "preview"},
		},
		"pt-BR": {
			subjects: []string{
				"fontes",
				"t\u00edtulo",
				"tags",
				"filtros",
				"/notificar definir",
			},
			terms:      []string{"seis filtros", "silenciar fontes"},
			commands:   []string{"/notificar definir", "/notificar ver", "/notificar limpar", "/vagas buscar"},
			adminTerms: []string{"/vacant", "configurar", "previa", "pr\u00e9via"},
		},
	}

	for locale, tc := range cases {
		t.Run(locale, func(t *testing.T) {
			bundle := loadBundle(t, locale)
			title := bundle["guide.title"]
			body := bundle["guide.body"]
			if n := len(utf16.Encode([]rune(title))); n < 1 || n > maxGuideTitleUnits {
				t.Fatalf("%s: guide.title has %d UTF-16 units, want 1 to %d", locale, n, maxGuideTitleUnits)
			}
			if n := len(utf16.Encode([]rune(body))); n < 1 || n > maxGuideBodyUnits {
				t.Fatalf("%s: guide.body has %d UTF-16 units, want 1 to %d", locale, n, maxGuideBodyUnits)
			}
			lower := strings.ToLower(body)
			last := -1
			for _, subject := range tc.subjects {
				pos := strings.Index(lower, subject)
				if pos < 0 {
					t.Errorf("%s: guide.body lacks subject %q", locale, subject)
					continue
				}
				if pos < last {
					t.Errorf("%s: guide.body subject %q appears out of order", locale, subject)
				}
				last = pos
			}
			for _, term := range tc.terms {
				if !strings.Contains(lower, term) {
					t.Errorf("%s: guide.body lacks %q", locale, term)
				}
			}
			for _, key := range []string{"command.notify.location.brazil", "command.notify.location.international"} {
				locTerm := strings.ToLower(bundle[key])
				if !strings.Contains(lower, locTerm) {
					t.Errorf("%s: guide.body lacks %q (%s)", locale, locTerm, key)
				}
			}
			for _, cmd := range tc.commands {
				if !strings.Contains(body, cmd) {
					t.Errorf("%s: guide.body lacks member command %q", locale, cmd)
				}
			}
			for _, forbidden := range tc.adminTerms {
				if strings.Contains(lower, forbidden) {
					t.Errorf("%s: guide.body mentions administrative term %q", locale, forbidden)
				}
			}
		})
	}
}

const maxTagNameUnits = 20

func tagNameProblems(locale string, bundle map[string]string) []string {
	var problems []string
	for _, key := range app.TagMessageKeys() {
		name, ok := bundle[key]
		if !ok {
			problems = append(problems, fmt.Sprintf("%s lacks the tag key %q", locale, key))
			continue
		}
		if n := len(utf16.Encode([]rune(name))); n > maxTagNameUnits {
			problems = append(problems, fmt.Sprintf(
				"%s: %q is %q with %d UTF-16 code units, limit %d", locale, key, name, n, maxTagNameUnits))
		}
	}
	return problems
}

func TestMessageBundlesHaveAShortDisplayNameForEveryTag(t *testing.T) {
	for _, locale := range []string{"pt-BR", "en"} {
		for _, problem := range tagNameProblems(locale, loadBundle(t, locale)) {
			t.Error(problem)
		}
	}
}

const maxWorldwideUnits = 12

func TestMessageBundlesHaveAShortWorldwideWordForTheTitlePrefix(t *testing.T) {
	want := map[string]string{"en": "Worldwide", "pt-BR": "Mundo"}
	for locale, word := range want {
		got := loadBundle(t, locale)[app.MessageTitleWorldwide]
		if got != word {
			t.Errorf("%s: %s = %q, want %q", locale, app.MessageTitleWorldwide, got, word)
		}
		if n := len(utf16.Encode([]rune(got))); n < 1 || n > maxWorldwideUnits {
			t.Errorf("%s: %q has %d UTF-16 code units, want 1 to %d", locale, got, n, maxWorldwideUnits)
		}
	}
}

func completeTagBundle() map[string]string {
	bundle := map[string]string{}
	for _, key := range app.TagMessageKeys() {
		bundle[key] = "name"
	}
	return bundle
}

func TestTagNameCheckAcceptsTwentyUnitsAndNamesTheKeyAndLocaleAboveThat(t *testing.T) {
	emoji := string(rune(0x1F600))
	cases := map[string]struct {
		name    string
		problem bool
	}{
		"twenty ASCII letters":          {strings.Repeat("x", 20), false},
		"twenty-one ASCII letters":      {strings.Repeat("x", 21), true},
		"nineteen letters and an emoji": {strings.Repeat("x", 19) + emoji, true},
		"eighteen letters and an emoji": {strings.Repeat("x", 18) + emoji, false},
	}
	for label, tc := range cases {
		t.Run(label, func(t *testing.T) {
			bundle := completeTagBundle()
			bundle["post.tag.contract.contractor"] = tc.name
			problems := tagNameProblems("pt-BR", bundle)
			if !tc.problem {
				if len(problems) != 0 {
					t.Fatalf("problems = %v, want none", problems)
				}
				return
			}
			if len(problems) != 1 ||
				!strings.Contains(problems[0], "pt-BR") || !strings.Contains(problems[0], "post.tag.contract.contractor") {
				t.Fatalf("problems = %v, want one naming pt-BR and post.tag.contract.contractor", problems)
			}
		})
	}
}

func TestTagNameCheckNamesAMissingKey(t *testing.T) {
	bundle := completeTagBundle()
	delete(bundle, "post.tag.area.qa")
	problems := tagNameProblems("en", bundle)
	if len(problems) != 1 || !strings.Contains(problems[0], "en") || !strings.Contains(problems[0], "post.tag.area.qa") {
		t.Fatalf("problems = %v, want one naming en and post.tag.area.qa", problems)
	}
}

func TestBundleParityFailsWhenAKeyIsMissing(t *testing.T) {
	ptBR := map[string]string{"a": "x", "b": "y"}
	en := map[string]string{"a": "x"}
	diffs := bundleKeyDiffs("pt-BR", ptBR, "en", en)
	if len(diffs) != 1 || diffs[0] != `"b" is in pt-BR and not in en` {
		t.Fatalf("diffs = %v", diffs)
	}
	diffs = bundleKeyDiffs("pt-BR", en, "en", ptBR)
	if len(diffs) != 1 || diffs[0] != `"b" is in en and not in pt-BR` {
		t.Fatalf("diffs = %v", diffs)
	}
}

func TestParseBundleRejectsADuplicateKey(t *testing.T) {
	bundle, err := parseBundle([]byte("a: x\na: y\n"))
	if err == nil {
		t.Fatalf("parseBundle = %v, want an error", bundle)
	}
}

func TestPortugueseBundleKeepsItsAccents(t *testing.T) {
	path := filepath.Join(bundlesDir, "pt-BR.yaml")
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if !accentedLetter.Match(data) {
		t.Fatal("the pt-BR bundle has no accented letter, so the scan proves nothing")
	}
}
