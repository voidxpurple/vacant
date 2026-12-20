package lever

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v4"
)

const productName = "lever"

type Instance string

const (
	InstanceGlobal Instance = "global"
	InstanceEU     Instance = "eu"
)

var ErrInvalidConfig = errors.New("invalid lever source config")

type CompanyConfigError struct {
	Entry  string
	Reason string
}

func (e *CompanyConfigError) Error() string {
	return fmt.Sprintf("%s: %s: %s", ErrInvalidConfig, e.Entry, e.Reason)
}

func (e *CompanyConfigError) Unwrap() error { return ErrInvalidConfig }

type Company struct {
	Product  string   `yaml:"product"`
	Site     string   `yaml:"site"`
	Instance Instance `yaml:"instance"`
	Name     string   `yaml:"name"`
}

func (c Company) displayName() string {
	if name := strings.TrimSpace(c.Name); name != "" {
		return name
	}
	return c.Site
}

type companiesFile struct {
	Companies []Company `yaml:"companies"`
}

func LoadCompanies(ctx context.Context, path string) ([]Company, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("load lever companies: %w", err)
	}
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, fmt.Errorf("load lever companies: %w", err)
	}
	companies, err := ParseCompanies(data)
	if err != nil {
		return nil, fmt.Errorf("load lever companies %s: %w", path, err)
	}
	return companies, nil
}

func ParseCompanies(data []byte) ([]Company, error) {
	var file companiesFile
	if err := yaml.Load(data, &file, yaml.WithKnownFields()); err != nil {
		return nil, fmt.Errorf("%w: decode: %w", ErrInvalidConfig, err)
	}
	return validateCompanies(file.Companies)
}

func validateCompanies(in []Company) ([]Company, error) {
	out := make([]Company, 0, len(in))
	seen := make(map[string]bool, len(in))
	seenNames := make(map[string]bool, len(in))
	for i, raw := range in {
		company, err := validateCompany(i, raw)
		if err != nil {
			return nil, err
		}
		key := string(company.Instance) + ":" + strings.ToLower(company.Site)
		if seen[key] {
			return nil, &CompanyConfigError{Entry: entryLabel(i, company), Reason: "duplicate entry"}
		}
		nameKey := strings.ToLower(company.displayName())
		if seenNames[nameKey] {
			return nil, &CompanyConfigError{Entry: entryLabel(i, company), Reason: "duplicate company name"}
		}
		seen[key] = true
		seenNames[nameKey] = true
		out = append(out, company)
	}
	return out, nil
}

func validateCompany(index int, raw Company) (Company, error) {
	company := Company{
		Product:  strings.TrimSpace(raw.Product),
		Site:     strings.TrimSpace(raw.Site),
		Instance: Instance(strings.TrimSpace(string(raw.Instance))),
		Name:     strings.TrimSpace(raw.Name),
	}
	label := entryLabel(index, company)
	if company.Product != productName {
		return Company{}, &CompanyConfigError{
			Entry:  label,
			Reason: fmt.Sprintf("product must be %q", productName),
		}
	}
	if !validSite(company.Site) {
		return Company{}, &CompanyConfigError{Entry: label, Reason: "invalid site"}
	}
	if company.Instance != InstanceGlobal && company.Instance != InstanceEU {
		return Company{}, &CompanyConfigError{
			Entry:  label,
			Reason: fmt.Sprintf("instance must be %q or %q", InstanceGlobal, InstanceEU),
		}
	}
	return company, nil
}

func validSite(site string) bool {
	if site == "" {
		return false
	}
	return !strings.ContainsAny(site, " \t\r\n/?#\\")
}

func entryLabel(index int, company Company) string {
	if company.Site != "" {
		return fmt.Sprintf("entry %d (%q)", index, company.Site)
	}
	return fmt.Sprintf("entry %d", index)
}
