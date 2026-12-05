package architecture_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"vacant/internal/domain"
)

const catalogsPath = "../../../../specs/003-job-model/contracts/catalogs.yaml"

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

// repeated returns each value that appears more than once, once each.
func repeated(values []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range values {
		if seen[v] && !slices.Contains(out, v) {
			out = append(out, v)
		}
		seen[v] = true
	}
	return out
}

// compareCatalogs reports every value that only one side has and every
// value that a side lists twice.
func compareCatalogs(goSide, yamlSide map[string][]string) []string {
	var diffs []string
	for key, want := range goSide {
		got := yamlSide[key]
		for _, v := range repeated(want) {
			diffs = append(diffs, fmt.Sprintf("%s: %q appears twice in Go", key, v))
		}
		for _, v := range repeated(got) {
			diffs = append(diffs, fmt.Sprintf("%s: %q appears twice in YAML", key, v))
		}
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
	yamlSide := loadLists(t, catalogsPath)
	for _, d := range compareCatalogs(goCatalogs(), yamlSide) {
		t.Error(d)
	}
}

func TestCatalogParityFailsWhenGoHasExtraValue(t *testing.T) {
	yamlSide, err := parseLists("areas:\n  - backend\n")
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
	yamlSide, err := parseLists("areas:\n  - backend\n  - extra\nother:\n  - x\n")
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
