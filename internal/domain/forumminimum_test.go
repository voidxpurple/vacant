package domain_test

import (
	"testing"
	"time"

	"vacant/internal/domain"
)

func TestForumMinimumNeedsTwoOfContractLevelWorkModelAndLocation(t *testing.T) {
	country, err := domain.NewCountry("BR")
	if err != nil {
		t.Fatalf("NewCountry: %v", err)
	}
	language, err := domain.NewContentLanguage("en")
	if err != nil {
		t.Fatalf("NewContentLanguage: %v", err)
	}
	cases := []struct {
		name    string
		change  func(*domain.JobCandidate)
		missing bool
		minimum bool
	}{
		{"nothing informed", func(*domain.JobCandidate) {}, true, false},
		{"only level", func(c *domain.JobCandidate) { c.Level = domain.LevelSenior }, true, false},
		{"level and work model", func(c *domain.JobCandidate) {
			c.Level, c.WorkModel = domain.LevelSenior, domain.WorkModelRemote
		}, true, true},
		{"contract and location", func(c *domain.JobCandidate) {
			c.ContractType, c.Location = domain.ContractEmployee, domain.CountryLocation(country)
		}, true, true},
		{"all four without salary", func(c *domain.JobCandidate) {
			c.Level, c.WorkModel = domain.LevelSenior, domain.WorkModelOnsite
			c.ContractType, c.Location = domain.ContractEmployee, domain.CountryLocation(country)
		}, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			candidate := domain.JobCandidate{
				Title: "Backend", Company: "Acme", SourceName: "fixture", SourceURL: "https://jobs.example/1",
				Area: domain.AreaBackend, Language: language,
				PublishedAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
			}
			tc.change(&candidate)
			job, err := domain.NewJob(candidate)
			if err != nil {
				t.Fatalf("NewJob: %v", err)
			}
			if got := job.HasMissingData(); got != tc.missing {
				t.Fatalf("HasMissingData = %v, want %v", got, tc.missing)
			}
			if got := job.MeetsForumMinimum(); got != tc.minimum {
				t.Fatalf("MeetsForumMinimum = %v, want %v", got, tc.minimum)
			}
		})
	}
}
