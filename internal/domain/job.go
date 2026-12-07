package domain

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// ErrInvalidJob is returned when a candidate cannot become a Job. Every such
// error is a *JobError that carries a rejection reason.
var ErrInvalidJob = errors.New("invalid job")

// RejectionReason is the code that says why a job is not published. The
// codes of the language policy, ReasonLanguageBanned and
// ReasonLanguageWarning, are defined with the policy and not here.
type RejectionReason string

// Reasons of a candidate that misses a field of R-001. The salary, country
// and language reasons are the ones R-003 and R-004 name; the country and
// language ones are defined with their value objects.
const (
	ReasonTitleMissing         = "title-missing"
	ReasonCompanyMissing       = "company-missing"
	ReasonSourceNameMissing    = "source-name-missing"
	ReasonSourceURLMissing     = "source-url-missing"
	ReasonSourceURLInvalid     = "source-url-invalid"
	ReasonContractTypeMissing  = "contract-type-missing"
	ReasonWorkModelMissing     = "work-model-missing"
	ReasonAreaMissing          = "area-missing"
	ReasonLevelMissing         = "level-missing"
	ReasonSalaryMissing        = "salary-missing"
	ReasonPublishedDateMissing = "published-date-missing"
)

// RejectionReasons returns every rejection reason of the job model.
func RejectionReasons() []RejectionReason {
	return []RejectionReason{
		ReasonTitleMissing,
		ReasonCompanyMissing,
		ReasonSourceNameMissing,
		ReasonSourceURLMissing,
		ReasonSourceURLInvalid,
		ReasonContractTypeMissing,
		ReasonWorkModelMissing,
		ReasonAreaMissing,
		ReasonLevelMissing,
		ReasonSalaryMissing,
		ReasonCountryMissing,
		ReasonLanguageMissing,
		ReasonPublishedDateMissing,
		ReasonLanguageBanned,
		ReasonLanguageWarning,
	}
}

// JobError reports why a candidate is not a Job. It matches ErrInvalidJob
// with errors.Is.
type JobError struct {
	Reason RejectionReason
}

func (e *JobError) Error() string {
	return fmt.Sprintf("%s: %s", ErrInvalidJob, e.Reason)
}

// Unwrap lets errors.Is match ErrInvalidJob.
func (e *JobError) Unwrap() error { return ErrInvalidJob }

// JobCandidate holds the fields an extractor found. NewJob checks them. The
// published date comes from the source, never from a clock.
type JobCandidate struct {
	Title          string
	Company        string
	SourceName     string
	SourceURL      string
	ContractType   ContractType
	WorkModel      WorkModel
	Area           Area
	Level          Level
	Salary         Salary
	Country        Country
	Language       ContentLanguage
	StackLanguages []ProgrammingLanguage
	PublishedAt    time.Time
}

// Job is an accepted job (R-001). Build it with NewJob: a Job cannot exist
// without its required fields.
type Job struct {
	title          string
	company        string
	sourceName     string
	sourceURL      string
	contractType   ContractType
	workModel      WorkModel
	area           Area
	level          Level
	salary         Salary
	country        Country
	language       ContentLanguage
	stackLanguages []ProgrammingLanguage
	publishedAt    time.Time
	fingerprint    Fingerprint
}

// NewJob checks a candidate and returns the Job. It fails with a *JobError
// naming the first missing field, in the order of R-001, or with a
// *UnknownCatalogValueError when a catalog value is not in its catalog. The
// stack languages may be empty: a job with no detected language is not
// rejected (R-005). The Job keeps them distinct and in OrderLanguages order.
func NewJob(c JobCandidate) (Job, error) {
	if err := checkRequired(c); err != nil {
		return Job{}, err
	}
	if err := checkCatalogs(c); err != nil {
		return Job{}, err
	}
	fp, err := NewFingerprint(c.Company, c.Title, c.SourceURL)
	if err != nil {
		return Job{}, err
	}
	return Job{
		title:          strings.TrimSpace(c.Title),
		company:        strings.TrimSpace(c.Company),
		sourceName:     strings.TrimSpace(c.SourceName),
		sourceURL:      strings.TrimSpace(c.SourceURL),
		contractType:   c.ContractType,
		workModel:      c.WorkModel,
		area:           c.Area,
		level:          c.Level,
		salary:         c.Salary,
		country:        c.Country,
		language:       c.Language,
		stackLanguages: OrderLanguages(c.StackLanguages),
		publishedAt:    c.PublishedAt,
		fingerprint:    fp,
	}, nil
}

func checkRequired(c JobCandidate) error {
	missing := []struct {
		absent bool
		reason RejectionReason
	}{
		{blank(c.Title), ReasonTitleMissing},
		{blank(c.Company), ReasonCompanyMissing},
		{blank(c.SourceName), ReasonSourceNameMissing},
		{blank(c.SourceURL), ReasonSourceURLMissing},
		{c.ContractType == "", ReasonContractTypeMissing},
		{c.WorkModel == "", ReasonWorkModelMissing},
		{c.Area == "", ReasonAreaMissing},
		{c.Level == "", ReasonLevelMissing},
		{c.Salary == Salary{}, ReasonSalaryMissing},
		{c.Country == Country{}, ReasonCountryMissing},
		{c.Language == ContentLanguage{}, ReasonLanguageMissing},
		{c.PublishedAt.IsZero(), ReasonPublishedDateMissing},
	}
	for _, m := range missing {
		if m.absent {
			return &JobError{Reason: m.reason}
		}
	}
	return nil
}

func checkCatalogs(c JobCandidate) error {
	checks := []error{
		inCatalog("contract type", ContractTypes(), c.ContractType),
		inCatalog("work model", WorkModels(), c.WorkModel),
		inCatalog("area", Areas(), c.Area),
		inCatalog("level", Levels(), c.Level),
	}
	known := ProgrammingLanguages()
	for _, l := range c.StackLanguages {
		checks = append(checks, inCatalog("programming language", known, l))
	}
	return errors.Join(checks...)
}

// inCatalog fails with a *UnknownCatalogValueError when v is not in values.
func inCatalog[T ~string](catalog string, values []T, v T) error {
	if slices.Contains(values, v) {
		return nil
	}
	return &UnknownCatalogValueError{Catalog: catalog, Value: string(v)}
}

func blank(s string) bool { return strings.TrimSpace(s) == "" }

// Title returns the title of the posting.
func (j Job) Title() string { return j.title }

// Company returns the hiring company.
func (j Job) Company() string { return j.company }

// SourceName returns the name of the source that published the job.
func (j Job) SourceName() string { return j.sourceName }

// SourceURL returns the link to the posting as the source gave it.
func (j Job) SourceURL() string { return j.sourceURL }

// ContractType returns the hiring contract.
func (j Job) ContractType() ContractType { return j.contractType }

// WorkModel returns where the work happens.
func (j Job) WorkModel() WorkModel { return j.workModel }

// Area returns the field of work.
func (j Job) Area() Area { return j.area }

// Level returns the seniority.
func (j Job) Level() Level { return j.level }

// Salary returns the salary of R-003.
func (j Job) Salary() Salary { return j.salary }

// Country returns the country of the job.
func (j Job) Country() Country { return j.country }

// Language returns the language of the posting.
func (j Job) Language() ContentLanguage { return j.language }

// StackLanguages returns a copy of the stack languages, distinct and in
// OrderLanguages order.
func (j Job) StackLanguages() []ProgrammingLanguage {
	return slices.Clone(j.stackLanguages)
}

// PublishedAt returns the date the source published the job.
func (j Job) PublishedAt() time.Time { return j.publishedAt }

// Fingerprint returns the deduplication fingerprint of R-009.
func (j Job) Fingerprint() Fingerprint { return j.fingerprint }
