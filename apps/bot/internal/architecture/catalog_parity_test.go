package architecture_test

import (
	"bufio"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"vacant/internal/domain"
)

const catalogsPath = "../../../../specs/003-job-model/contracts/catalogs.yaml"

// parseCatalogs reads the flat YAML subset of catalogs.yaml: `key:` lines,
// each followed by `  - value` lines.
func parseCatalogs(data string) (map[string][]string, error) {
	out := map[string][]string{}
	current := ""
	sc := bufio.NewScanner(strings.NewReader(data))
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		if strings.HasPrefix(line, " ") {
			item, ok := strings.CutPrefix(strings.TrimSpace(line), "- ")
			if !ok || current == "" {
				return nil, fmt.Errorf("line %d: unexpected %q", n, line)
			}
			out[current] = append(out[current], strings.TrimSpace(item))
			continue
		}
		name, rest, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(rest) != "" {
			return nil, fmt.Errorf("line %d: unexpected %q", n, line)
		}
		current = strings.TrimSpace(name)
		out[current] = []string{}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("scan catalogs: %w", err)
	}
	return out, nil
}

func goCatalogs() map[string][]string {
	conv := func(n int, f func(int) string) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = f(i)
		}
		return out
	}
	a, l, c, m := domain.Areas(), domain.Levels(), domain.ContractTypes(), domain.WorkModels()
	return map[string][]string{
		"areas":          conv(len(a), func(i int) string { return string(a[i]) }),
		"levels":         conv(len(l), func(i int) string { return string(l[i]) }),
		"contract_types": conv(len(c), func(i int) string { return string(c[i]) }),
		"work_models":    conv(len(m), func(i int) string { return string(m[i]) }),
	}
}

// compareCatalogs reports every value that only one side has.
func compareCatalogs(goSide, yamlSide map[string][]string) []string {
	var diffs []string
	for key, want := range goSide {
		got := yamlSide[key]
		for _, v := range want {
			if !slices.Contains(got, v) {
				diffs = append(diffs, fmt.Sprintf("%s: %q is in Go and not in YAML", key, v))
			}
		}
		for _, v := range got {
			if !slices.Contains(want, v) {
				diffs = append(diffs, fmt.Sprintf("%s: %q is in YAML and not in Go", key, v))
			}
		}
	}
	for key := range yamlSide {
		if _, ok := goSide[key]; !ok {
			diffs = append(diffs, fmt.Sprintf("%s: catalog is in YAML and not in Go", key))
		}
	}
	slices.Sort(diffs)
	return diffs
}

func TestCatalogParity(t *testing.T) {
	data, err := os.ReadFile(catalogsPath)
	if err != nil {
		t.Fatalf("read catalogs.yaml: %v", err)
	}
	yamlSide, err := parseCatalogs(string(data))
	if err != nil {
		t.Fatalf("parse catalogs.yaml: %v", err)
	}
	for _, d := range compareCatalogs(goCatalogs(), yamlSide) {
		t.Error(d)
	}
}

func TestCatalogParityFailsWhenGoHasExtraValue(t *testing.T) {
	yamlSide, err := parseCatalogs("areas:\n  - backend\n")
	if err != nil {
		t.Fatal(err)
	}
	goSide := map[string][]string{"areas": {"backend", "extra"}}
	diffs := compareCatalogs(goSide, yamlSide)
	if len(diffs) != 1 || !strings.Contains(diffs[0], `"extra" is in Go`) {
		t.Fatalf("diffs = %v", diffs)
	}
}

func TestCatalogParityFailsWhenYAMLHasExtraValue(t *testing.T) {
	yamlSide, err := parseCatalogs("areas:\n  - backend\n  - extra\nother:\n  - x\n")
	if err != nil {
		t.Fatal(err)
	}
	goSide := map[string][]string{"areas": {"backend"}}
	if diffs := compareCatalogs(goSide, yamlSide); len(diffs) != 2 {
		t.Fatalf("diffs = %v", diffs)
	}
}

func TestCatalogParityReportsDuplicateValues(t *testing.T) {
	tests := []struct {
		name   string
		goSide map[string][]string
		yaml   map[string][]string
		want   string
	}{
		{
			"duplicate in Go",
			map[string][]string{"areas": {"backend", "backend"}},
			map[string][]string{"areas": {"backend"}},
			`areas: "backend" appears twice in Go`,
		},
		{
			"duplicate in YAML",
			map[string][]string{"areas": {"backend"}},
			map[string][]string{"areas": {"backend", "backend"}},
			`areas: "backend" appears twice in YAML`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			diffs := compareCatalogs(tt.goSide, tt.yaml)
			if len(diffs) != 1 || diffs[0] != tt.want {
				t.Fatalf("diffs = %v, want [%s]", diffs, tt.want)
			}
		})
	}
}
