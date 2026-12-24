package domain_test

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"vacant/internal/domain"
)

func mustCountry(t *testing.T, code string) domain.Country {
	t.Helper()
	c, err := domain.NewCountry(code)
	if err != nil {
		t.Fatalf("NewCountry(%q): %v", code, err)
	}
	return c
}

func mustContentLanguage(t *testing.T, tag string) domain.ContentLanguage {
	t.Helper()
	l, err := domain.NewContentLanguage(tag)
	if err != nil {
		t.Fatalf("NewContentLanguage(%q): %v", tag, err)
	}
	return l
}

func mustSalary(t *testing.T) domain.Salary {
	t.Helper()
	brl, err := domain.NewCurrency("BRL")
	if err != nil {
		t.Fatalf("NewCurrency: %v", err)
	}
	lower, err := domain.NewMoney(900000, brl)
	if err != nil {
		t.Fatalf("NewMoney: %v", err)
	}
	upper, err := domain.NewMoney(1200000, brl)
	if err != nil {
		t.Fatalf("NewMoney: %v", err)
	}
	s, err := domain.NewSalary(lower, upper, domain.PeriodMonth)
	if err != nil {
		t.Fatalf("NewSalary: %v", err)
	}
	return s
}

func validCandidate(t *testing.T) domain.JobCandidate {
	t.Helper()
	return domain.JobCandidate{
		Title:          "Backend Developer (Java)",
		Company:        "Acme",
		SourceName:     "tabnews",
		SourceURL:      "https://jobs.example/jobs/1?utm_source=feed",
		ContractType:   domain.ContractEmployee,
		WorkModel:      domain.WorkModelRemote,
		Area:           domain.AreaBackend,
		Level:          domain.LevelSenior,
		Salary:         mustSalary(t),
		Location:       domain.RemoteLocation(domain.WorldwideScope()),
		Language:       mustContentLanguage(t, "pt-BR"),
		StackLanguages: []domain.ProgrammingLanguage{domain.LanguageSQL, domain.LanguageJava, domain.LanguageSQL},
		PublishedAt:    time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC),
	}
}

func reject(t *testing.T, c domain.JobCandidate) error {
	t.Helper()
	job, err := domain.NewJob(c)
	if err == nil {
		t.Fatalf("NewJob accepted the candidate %q", job.Title())
	}
	if job.Fingerprint() != "" || job.Title() != "" {
		t.Fatal("a rejected candidate produced a job")
	}
	return fmt.Errorf("reject: %w", err)
}

func TestNewJobAcceptsACompleteCandidate(t *testing.T) {
	c := validCandidate(t)
	job, err := domain.NewJob(c)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	if job.Title() != c.Title || job.Company() != c.Company {
		t.Fatalf("title/company = %q/%q", job.Title(), job.Company())
	}
	if job.SourceName() != c.SourceName || job.SourceURL() != c.SourceURL {
		t.Fatalf("source = %q/%q", job.SourceName(), job.SourceURL())
	}
	if job.ContractType() != c.ContractType || job.WorkModel() != c.WorkModel ||
		job.Area() != c.Area || job.Level() != c.Level {
		t.Fatalf("catalog fields differ: %v %v %v %v",
			job.ContractType(), job.WorkModel(), job.Area(), job.Level())
	}
	if job.Salary() != c.Salary || !reflect.DeepEqual(job.Location(), c.Location) || job.Language() != c.Language {
		t.Fatal("salary, location or language differ")
	}
	if !job.PublishedAt().Equal(c.PublishedAt) {
		t.Fatalf("PublishedAt = %v", job.PublishedAt())
	}
	want := []domain.ProgrammingLanguage{domain.LanguageJava, domain.LanguageSQL}
	if got := job.StackLanguages(); !reflect.DeepEqual(got, want) {
		t.Fatalf("StackLanguages = %v, want %v (ordered, distinct)", got, want)
	}
	if job.Fingerprint() == "" {
		t.Fatal("the job has no fingerprint")
	}
}

func TestNewJobRejectsAMissingField(t *testing.T) {
	tests := []struct {
		name       string
		mutate     func(c *domain.JobCandidate)
		wantReason domain.RejectionReason
	}{
		{"title", func(c *domain.JobCandidate) { c.Title = "" }, domain.ReasonTitleMissing},
		{"blank title", func(c *domain.JobCandidate) { c.Title = " \t " }, domain.ReasonTitleMissing},
		{"company", func(c *domain.JobCandidate) { c.Company = "" }, domain.ReasonCompanyMissing},
		{"source name", func(c *domain.JobCandidate) { c.SourceName = "" }, domain.ReasonSourceNameMissing},
		{"source url", func(c *domain.JobCandidate) { c.SourceURL = "" }, domain.ReasonSourceURLMissing},
		{"area", func(c *domain.JobCandidate) { c.Area = "" }, domain.ReasonAreaMissing},
		{"language", func(c *domain.JobCandidate) { c.Language = domain.ContentLanguage{} }, domain.ReasonLanguageMissing},
		{"published date", func(c *domain.JobCandidate) { c.PublishedAt = time.Time{} }, domain.ReasonPublishedDateMissing},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := validCandidate(t)
			tt.mutate(&c)
			job, err := domain.NewJob(c)
			var je *domain.JobError
			if !errors.As(err, &je) {
				t.Fatalf("NewJob error = %v, want *JobError", err)
			}
			if je.Reason != tt.wantReason {
				t.Fatalf("Reason = %q, want %q", je.Reason, tt.wantReason)
			}
			if !errors.Is(err, domain.ErrInvalidJob) {
				t.Fatal("error does not match ErrInvalidJob")
			}
			if job.Fingerprint() != "" || job.Title() != "" {
				t.Fatal("a rejected candidate produced a job")
			}
		})
	}
}

func TestNewJobAcceptsMissingOptionalFieldsAndCountsThem(t *testing.T) {
	c := validCandidate(t)
	complete, err := domain.NewJob(c)
	if err != nil {
		t.Fatalf("NewJob complete: %v", err)
	}
	if got := complete.MissingFields(); got != 0 {
		t.Fatalf("complete MissingFields = %d, want 0", got)
	}

	c.ContractType = ""
	c.WorkModel = ""
	c.Level = ""
	c.Location = domain.Location{}
	fourMissing, err := domain.NewJob(c)
	if err != nil {
		t.Fatalf("NewJob without four optional fields: %v", err)
	}
	if got := fourMissing.MissingFields(); got != 4 {
		t.Fatalf("fourMissing MissingFields = %d, want 4", got)
	}

	c.Salary = domain.Salary{}
	fiveMissing, err := domain.NewJob(c)
	if err != nil {
		t.Fatalf("NewJob without five optional fields: %v", err)
	}
	if got := fiveMissing.MissingFields(); got != 5 {
		t.Fatalf("fiveMissing MissingFields = %d, want 5", got)
	}
}

func TestNewJobAcceptsNoStackLanguage(t *testing.T) {
	c := validCandidate(t)
	c.StackLanguages = nil
	job, err := domain.NewJob(c)
	if err != nil {
		t.Fatalf("a job with no detected language is not rejected (R-005): %v", err)
	}
	if got := job.StackLanguages(); len(got) != 0 {
		t.Fatalf("StackLanguages = %v, want none", got)
	}
}

func TestNewJobRejectsAValueOutsideItsCatalog(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(c *domain.JobCandidate)
	}{
		{"contract type", func(c *domain.JobCandidate) { c.ContractType = "freelance" }},
		{"work model", func(c *domain.JobCandidate) { c.WorkModel = "anywhere" }},
		{"area", func(c *domain.JobCandidate) { c.Area = "cooking" }},
		{"level", func(c *domain.JobCandidate) { c.Level = "guru" }},
		{"stack language", func(c *domain.JobCandidate) {
			c.StackLanguages = []domain.ProgrammingLanguage{"Cobol"}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := validCandidate(t)
			tt.mutate(&c)
			err := reject(t, c)
			if !errors.Is(err, domain.ErrUnknownCatalogValue) {
				t.Fatalf("NewJob error = %v, want ErrUnknownCatalogValue", err)
			}
		})
	}
}

func TestNewJobRejectsAnInvalidSourceURL(t *testing.T) {
	for _, raw := range []string{"not a url", "/relative/path", "ftp://jobs.example/x", "https://", "https://jobs.example:port/x"} {
		t.Run(raw, func(t *testing.T) {
			c := validCandidate(t)
			c.SourceURL = raw
			err := reject(t, c)
			var je *domain.JobError
			if !errors.As(err, &je) || je.Reason != domain.ReasonSourceURLInvalid {
				t.Fatalf("NewJob(%q) error = %v, want %s", raw, err, domain.ReasonSourceURLInvalid)
			}
		})
	}
}

func TestNewJobDoesNotAliasTheCandidateLanguages(t *testing.T) {
	c := validCandidate(t)
	job, err := domain.NewJob(c)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	c.StackLanguages[0] = domain.LanguageRuby
	got := job.StackLanguages()
	got[0] = domain.LanguagePHP
	if job.StackLanguages()[0] != domain.LanguageJava {
		t.Fatal("the job shares its stack languages with a caller")
	}
}

func TestRejectionReasons(t *testing.T) {
	reasons := domain.RejectionReasons()
	seen := map[domain.RejectionReason]bool{}
	for _, r := range reasons {
		if r == "" || seen[r] {
			t.Fatalf("empty or duplicated reason %q", r)
		}
		seen[r] = true
	}
	for _, want := range []domain.RejectionReason{
		domain.ReasonLanguageBanned,
		domain.ReasonLanguageWarning,
		domain.ReasonCountryMissing,
		domain.ReasonLanguageMissing,
		domain.ReasonRemoteNotOpenToBrazil,
	} {
		if !seen[want] {
			t.Fatalf("RejectionReasons lacks %q", want)
		}
	}
}

func TestNewJobAcceptsAJobWithoutASalary(t *testing.T) {
	c := validCandidate(t)
	c.Salary = domain.Salary{}
	job, err := domain.NewJob(c)
	if err != nil {
		t.Fatalf("a job without a salary is accepted: %v", err)
	}
	if job.Salary().Kind() != domain.SalaryNone || job.Salary() != (domain.Salary{}) {
		t.Fatalf("salary = %+v, want kind none and no figure", job.Salary())
	}
	if job.Fingerprint() == "" {
		t.Fatal("the job has no fingerprint")
	}
}

func TestNewJobKeepsTheKindOfItsSalary(t *testing.T) {
	c := validCandidate(t)
	job, err := domain.NewJob(c)
	if err != nil || job.Salary().Kind() != domain.SalaryRange {
		t.Fatalf("salary kind = %q, %v, want range", job.Salary().Kind(), err)
	}
}

func TestJobErrorIsARejectionReasonCarrier(t *testing.T) {
	err := reject(t, domain.JobCandidate{})
	var je *domain.JobError
	if !errors.As(err, &je) {
		t.Fatalf("error = %v, want *JobError", err)
	}
	if je.Reason != domain.ReasonTitleMissing {
		t.Fatalf("first reason = %q, want %q", je.Reason, domain.ReasonTitleMissing)
	}
}
