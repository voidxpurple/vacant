package domain

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

var ErrInvalidJob = errors.New("invalid job")

type RejectionReason string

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
	ReasonTitleTooLong         = "title-too-long"
	ReasonCompanyTooLong       = "company-too-long"
	ReasonSourceNameTooLong    = "source-name-too-long"
	ReasonSourceURLTooLong     = "source-url-too-long"
	ReasonApplyLinkTooLong     = "apply-link-too-long"
	ReasonApplyLinkInvalid     = "apply-link-invalid"
	ReasonSummaryTooLong       = "summary-too-long"
	ReasonStackTooMany         = "stack-too-many"
)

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
		ReasonTitleTooLong,
		ReasonCompanyTooLong,
		ReasonSourceNameTooLong,
		ReasonSourceURLTooLong,
		ReasonApplyLinkTooLong,
		ReasonApplyLinkInvalid,
		ReasonSummaryTooLong,
		ReasonStackTooMany,
		ReasonLanguageBanned,
		ReasonLanguageWarning,
	}
}

type JobError struct {
	Reason RejectionReason
}

func (e *JobError) Error() string {
	return fmt.Sprintf("%s: %s", ErrInvalidJob, e.Reason)
}

func (e *JobError) Unwrap() error { return ErrInvalidJob }

type JobCandidate struct {
	Title          string
	Company        string
	SourceName     string
	SourceURL      string
	ApplyLink      string
	Summary        string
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

type Job struct {
	title          string
	company        string
	sourceName     string
	sourceURL      string
	applyLink      string
	summary        string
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

func NewJob(c JobCandidate) (Job, error) {
	if err := checkRequired(c); err != nil {
		return Job{}, err
	}
	if err := checkCatalogs(c); err != nil {
		return Job{}, err
	}
	sourceURL := asciiLink(strings.TrimSpace(c.SourceURL))
	applyLink, err := storedApplyLink(c.ApplyLink)
	if err != nil {
		return Job{}, err
	}
	if err := checkBounds(c, sourceURL, applyLink); err != nil {
		return Job{}, err
	}
	fp, err := NewFingerprint(c.Company, c.Title, sourceURL)
	if err != nil {
		return Job{}, err
	}
	return Job{
		title:          strings.TrimSpace(c.Title),
		company:        strings.TrimSpace(c.Company),
		sourceName:     strings.TrimSpace(c.SourceName),
		sourceURL:      sourceURL,
		applyLink:      applyLink,
		summary:        strings.TrimSpace(c.Summary),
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

func storedApplyLink(raw string) (string, error) {
	link := strings.TrimSpace(raw)
	if link == "" {
		return "", nil
	}
	if canonical, ok := canonicalURL(link); !ok || canonical == "" {
		return "", &JobError{Reason: ReasonApplyLinkInvalid}
	}
	return withoutTrackingParameters(asciiLink(link)), nil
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

func inCatalog[T ~string](catalog string, values []T, v T) error {
	if slices.Contains(values, v) {
		return nil
	}
	return &UnknownCatalogValueError{Catalog: catalog, Value: string(v)}
}

func blank(s string) bool { return strings.TrimSpace(s) == "" }

func (j Job) Title() string { return j.title }

func (j Job) Company() string { return j.company }

func (j Job) SourceName() string { return j.sourceName }

func (j Job) SourceURL() string { return j.sourceURL }

func (j Job) ApplyLink() string { return j.applyLink }

func (j Job) Summary() string { return j.summary }

func (j Job) ContractType() ContractType { return j.contractType }

func (j Job) WorkModel() WorkModel { return j.workModel }

func (j Job) Area() Area { return j.area }

func (j Job) Level() Level { return j.level }

func (j Job) Salary() Salary { return j.salary }

func (j Job) Country() Country { return j.country }

func (j Job) Language() ContentLanguage { return j.language }

func (j Job) StackLanguages() []ProgrammingLanguage {
	return slices.Clone(j.stackLanguages)
}

func (j Job) PublishedAt() time.Time { return j.publishedAt }

func (j Job) Fingerprint() Fingerprint { return j.fingerprint }
