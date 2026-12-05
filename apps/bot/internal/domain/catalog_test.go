package domain_test

import (
	"errors"
	"reflect"
	"testing"

	"vacant/internal/domain"
)

func names[T ~string](values []T) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = string(v)
	}
	return out
}

func TestCatalogsHoldExactlyTheValuesOfR002(t *testing.T) {
	tests := []struct {
		name string
		got  []string
		want []string
	}{
		{"contract", names(domain.ContractTypes()), []string{"CLT", "PJ"}},
		{"model", names(domain.WorkModels()), []string{"remote", "hybrid", "onsite"}},
		{"level", names(domain.Levels()), []string{"intern", "trainee", "junior", "mid", "senior", "specialist"}},
		{"area", names(domain.Areas()), []string{
			"backend", "frontend", "fullstack", "gamedev", "mobile", "devops", "cloud",
			"infra-sre", "security", "qa", "low-level", "crypto-web3", "architect",
			"software-engineer",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !reflect.DeepEqual(tt.got, tt.want) {
				t.Fatalf("got %v, want %v", tt.got, tt.want)
			}
		})
	}
	if n := len(domain.Areas()); n != 14 {
		t.Fatalf("areas = %d, want 14", n)
	}
}

func TestCatalogValuesAreACopy(t *testing.T) {
	domain.Areas()[0] = "changed"
	if domain.Areas()[0] != domain.AreaBackend {
		t.Fatal("Areas exposes its backing array")
	}
}

func TestParseAcceptsEveryValue(t *testing.T) {
	for _, v := range domain.Areas() {
		if got, err := domain.ParseArea(string(v)); err != nil || got != v {
			t.Errorf("ParseArea(%q) = %q, %v", v, got, err)
		}
	}
	for _, v := range domain.Levels() {
		if got, err := domain.ParseLevel(string(v)); err != nil || got != v {
			t.Errorf("ParseLevel(%q) = %q, %v", v, got, err)
		}
	}
	for _, v := range domain.ContractTypes() {
		if got, err := domain.ParseContractType(string(v)); err != nil || got != v {
			t.Errorf("ParseContractType(%q) = %q, %v", v, got, err)
		}
	}
	for _, v := range domain.WorkModels() {
		if got, err := domain.ParseWorkModel(string(v)); err != nil || got != v {
			t.Errorf("ParseWorkModel(%q) = %q, %v", v, got, err)
		}
	}
}

func TestParseUnknownValueNamesTheCatalog(t *testing.T) {
	area, errArea := domain.ParseArea("nonsense")
	level, errLevel := domain.ParseLevel("nonsense")
	contract, errContract := domain.ParseContractType("nonsense")
	model, errModel := domain.ParseWorkModel("nonsense")
	if area != "" || level != "" || contract != "" || model != "" {
		t.Fatal("a failed parse returned a value")
	}
	tests := []struct {
		catalog string
		err     error
	}{
		{"area", errArea},
		{"level", errLevel},
		{"contract type", errContract},
		{"work model", errModel},
	}
	for _, tt := range tests {
		t.Run(tt.catalog, func(t *testing.T) {
			if !errors.Is(tt.err, domain.ErrUnknownCatalogValue) {
				t.Fatalf("err = %v, want ErrUnknownCatalogValue", tt.err)
			}
			var unknown *domain.UnknownCatalogValueError
			if !errors.As(tt.err, &unknown) {
				t.Fatalf("err = %v, want UnknownCatalogValueError", tt.err)
			}
			if unknown.Catalog != tt.catalog || unknown.Value != "nonsense" {
				t.Fatalf("got catalog %q value %q", unknown.Catalog, unknown.Value)
			}
		})
	}
}

func TestParseIsExact(t *testing.T) {
	for _, s := range []string{"", "Backend", " backend"} {
		v, err := domain.ParseArea(s)
		if err == nil || v != "" {
			t.Errorf("ParseArea(%q) = %q, %v", s, v, err)
		}
	}
	v, err := domain.ParseContractType("clt")
	if err == nil || v != "" {
		t.Errorf("ParseContractType(clt) = %q, %v", v, err)
	}
}
