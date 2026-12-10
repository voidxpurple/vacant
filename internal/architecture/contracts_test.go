package architecture_test

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"go.yaml.in/yaml/v4"

	"vacant/internal/domain"
)

const (
	schemaPath = "../../specs/003-job-model/contracts/job.schema.json"
	bundlesDir = "../../specs/004-publish-jobs/contracts/messages"
	repoRoot   = "../.."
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
		ContractType:   domain.ContractCLT,
		WorkModel:      domain.WorkModelRemote,
		Area:           domain.AreaBackend,
		Level:          domain.LevelSenior,
		Salary:         salary,
		Country:        country,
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
		"apply_link", "area", "company", "contract_type", "country",
		"language", "level", "published_at", "salary", "source_name",
		"source_url", "stack_languages", "summary", "title", "work_model",
	}
	if !slices.Equal(all, wantAll) {
		t.Fatalf("fields = %v, want %v", all, wantAll)
	}
	optional := []string{"apply_link", "stack_languages", "summary"}
	for _, name := range optional {
		if slices.Contains(required, name) {
			t.Fatalf("required = %v: %s is optional (R-001, R-005)", required, name)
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
	want := []string{
		"post.field.company", "post.field.level", "post.field.area",
		"post.field.contract", "post.field.work_model", "post.field.salary",
		"post.field.country_language", "post.field.stack",
		"post.field.source_date", "post.field.apply_link",
		"post.field.summary", "post.warning.language",
	}
	for _, locale := range []string{"pt-BR", "en"} {
		bundle := loadBundle(t, locale)
		for _, key := range want {
			if _, ok := bundle[key]; !ok {
				t.Errorf("%s lacks %q (R-007)", locale, key)
			}
		}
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

func accentedOutsideBundles(root string) ([]string, error) {
	var found []string
	tree := os.DirFS(root)
	err := fs.WalkDir(tree, ".", func(rel string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if entry.Name() == ".git" {
				return fs.SkipDir
			}
			return nil
		}
		if strings.Contains("/"+rel, "/contracts/messages/") {
			return nil
		}
		data, err := fs.ReadFile(tree, rel)
		if err != nil {
			return fmt.Errorf("read %s: %w", rel, err)
		}
		if utf8.Valid(data) && accentedLetter.Match(data) {
			found = append(found, rel)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("scan %s: %w", root, err)
	}
	return found, nil
}

func TestAccentedLettersLiveOnlyInTheBundles(t *testing.T) {
	found, err := accentedOutsideBundles(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range found {
		t.Errorf("accented letter outside the bundles: %s", path)
	}
}

func TestAccentScanFlagsOnlyFilesOutsideTheBundles(t *testing.T) {
	root := t.TempDir()
	eAcute, cCedilla, middleDot, emDash, times := string(rune(0xe9)), string(rune(0xe7)), string(rune(0xb7)), string(rune(0x2014)), string(rune(0xd7))
	files := map[string]string{
		"docs/note.md": "caf" + eAcute + "\n",
		"specs/004/contracts/messages/pt-BR.yaml":     "a: " + cCedilla + "\n",
		"internal/plain.go":                           "package plain\n",
		".git/config":                                 "caf" + eAcute + "\n",
		"docs/symbols.md":                             "a " + middleDot + " b " + emDash + " c " + times + " d\n",
		"internal/testdata/binary.bin":                "\xff\xfe" + eAcute,
		"specs/004/contracts/messages-other/note.txt": cCedilla + "\n",
	}
	for rel, content := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	found, err := accentedOutsideBundles(root)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(found)
	want := []string{"docs/note.md", "specs/004/contracts/messages-other/note.txt"}
	if !slices.Equal(found, want) {
		t.Fatalf("found = %v, want %v", found, want)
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
