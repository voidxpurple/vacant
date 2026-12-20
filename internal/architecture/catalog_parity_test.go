package architecture_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"

	"vacant/internal/domain"
)

const catalogsPath = "../../specs/003-job-model/contracts/catalogs.yaml"

type catalogsFile struct {
	ContractTypes   []string            `yaml:"contract_types"`
	Regions         []string            `yaml:"regions"`
	RegionCountries map[string][]string `yaml:"region_countries"`
	WorkModels      []string            `yaml:"work_models"`
	Levels          []string            `yaml:"levels"`
	Areas           []string            `yaml:"areas"`
}

func parseCatalogs(data []byte) (map[string][]string, map[string][]string, error) {
	var parsed catalogsFile
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&parsed); err != nil {
		return nil, nil, fmt.Errorf("decode catalogs yaml: %w", err)
	}
	lists := map[string][]string{
		"contract_types": parsed.ContractTypes,
		"regions":        parsed.Regions,
		"work_models":    parsed.WorkModels,
		"levels":         parsed.Levels,
		"areas":          parsed.Areas,
	}
	return lists, parsed.RegionCountries, nil
}

func loadCatalogs(t *testing.T, path string) (map[string][]string, map[string][]string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}
	lists, regionCountries, err := parseCatalogs(data)
	if err != nil {
		t.Fatal(err)
	}
	return lists, regionCountries
}

func goRegionCountries() map[string][]string {
	out := make(map[string][]string, len(domain.Regions()))
	for _, r := range domain.Regions() {
		countries := r.Countries()
		codes := make([]string, len(countries))
		for i, c := range countries {
			codes[i] = c.Code()
		}
		out[string(r)] = codes
	}
	return out
}

func compareRegionCountries(goSide, yamlSide map[string][]string) []string {
	var diffs []string
	for region, want := range goSide {
		got, ok := yamlSide[region]
		if !ok {
			diffs = append(diffs, fmt.Sprintf("region_countries: %q is in Go and not in YAML", region))
			continue
		}
		for _, code := range repeated(want) {
			diffs = append(diffs, fmt.Sprintf("region_countries.%s: %q appears twice in Go", region, code))
		}
		for _, code := range repeated(got) {
			diffs = append(diffs, fmt.Sprintf("region_countries.%s: %q appears twice in YAML", region, code))
		}
		for _, code := range got {
			if country, err := domain.NewCountry(code); err != nil || country.Code() != code {
				diffs = append(diffs, fmt.Sprintf("region_countries.%s: %q is not a valid ISO 3166-1 alpha-2 code", region, code))
			}
			if !slices.Contains(want, code) {
				diffs = append(diffs, fmt.Sprintf("region_countries.%s: %q is in YAML and not in Go", region, code))
			}
		}
		for _, code := range want {
			if !slices.Contains(got, code) {
				diffs = append(diffs, fmt.Sprintf("region_countries.%s: %q is in Go and not in YAML", region, code))
			}
		}
	}
	for region := range yamlSide {
		if _, ok := goSide[region]; !ok {
			diffs = append(diffs, fmt.Sprintf("region_countries: %q is in YAML and not in Go", region))
		}
	}
	if !slices.Contains(yamlSide[string(domain.RegionLatam)], "BR") {
		diffs = append(diffs, "region_countries.latam: BR must be included")
	}
	slices.Sort(diffs)
	return diffs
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
	r := domain.Regions()
	return map[string][]string{
		"regions":        conv(len(r), func(i int) string { return string(r[i]) }),
		"areas":          conv(len(a), func(i int) string { return string(a[i]) }),
		"levels":         conv(len(l), func(i int) string { return string(l[i]) }),
		"contract_types": conv(len(c), func(i int) string { return string(c[i]) }),
		"work_models":    conv(len(m), func(i int) string { return string(m[i]) }),
	}
}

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
	yamlSide, regionCountries := loadCatalogs(t, catalogsPath)
	for _, d := range compareCatalogs(goCatalogs(), yamlSide) {
		t.Error(d)
	}
	for _, d := range compareRegionCountries(goRegionCountries(), regionCountries) {
		t.Error(d)
	}
}

func TestRegionCountriesParityFailsOnMismatchOrInvalidCode(t *testing.T) {
	tests := []struct {
		name string
		goRC map[string][]string
		yaml map[string][]string
		want string
	}{
		{
			"missing region in YAML",
			map[string][]string{"latam": {"BR"}},
			map[string][]string{},
			`region_countries: "latam" is in Go and not in YAML`,
		},
		{
			"extra region in YAML",
			map[string][]string{"latam": {"BR"}},
			map[string][]string{"latam": {"BR"}, "eu": {"DE"}},
			`region_countries: "eu" is in YAML and not in Go`,
		},
		{
			"invalid ISO code",
			map[string][]string{"latam": {"BR"}},
			map[string][]string{"latam": {"BR", "XX"}},
			`region_countries.latam: "XX" is not a valid ISO 3166-1 alpha-2 code`,
		},
		{
			"duplicate in YAML",
			map[string][]string{"latam": {"BR"}},
			map[string][]string{"latam": {"BR", "BR"}},
			`region_countries.latam: "BR" appears twice in YAML`,
		},
		{
			"BR missing from latam",
			map[string][]string{"latam": {"AR"}},
			map[string][]string{"latam": {"AR"}},
			`region_countries.latam: BR must be included`,
		},
		{
			"mismatch between Go and YAML",
			map[string][]string{"latam": {"BR", "AR"}},
			map[string][]string{"latam": {"BR"}},
			`region_countries.latam: "AR" is in Go and not in YAML`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			diffs := compareRegionCountries(tt.goRC, tt.yaml)
			if !slices.Contains(diffs, tt.want) {
				t.Fatalf("diffs = %v, want %q included", diffs, tt.want)
			}
		})
	}
}

func TestParseCatalogsRejectsUnknownKey(t *testing.T) {
	lists, rc, err := parseCatalogs([]byte("unknown:\n  - x\n"))
	if err == nil || lists != nil || rc != nil {
		t.Fatalf("parseCatalogs = (%v, %v, %v), want error", lists, rc, err)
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
