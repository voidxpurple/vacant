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
	ReasonTitleMissing         RejectionReason = "title-missing"
	ReasonCompanyMissing       RejectionReason = "company-missing"
	ReasonSourceNameMissing    RejectionReason = "source-name-missing"
	ReasonSourceURLMissing     RejectionReason = "source-url-missing"
	ReasonSourceURLInvalid     RejectionReason = "source-url-invalid"
	ReasonContractTypeMissing  RejectionReason = "contract-type-missing"
	ReasonWorkModelMissing     RejectionReason = "work-model-missing"
	ReasonAreaMissing          RejectionReason = "area-missing"
	ReasonLevelMissing         RejectionReason = "level-missing"
	ReasonPublishedDateMissing RejectionReason = "published-date-missing"
	ReasonTitleTooLong         RejectionReason = "title-too-long"
	ReasonCompanyTooLong       RejectionReason = "company-too-long"
	ReasonSourceNameTooLong    RejectionReason = "source-name-too-long"
	ReasonSourceURLTooLong     RejectionReason = "source-url-too-long"
	ReasonApplyLinkTooLong     RejectionReason = "apply-link-too-long"
	ReasonApplyLinkInvalid     RejectionReason = "apply-link-invalid"
	ReasonSummaryTooLong       RejectionReason = "summary-too-long"
	ReasonTooOld               RejectionReason = "too-old"
	ReasonStale                RejectionReason = "stale"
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
		ReasonSalaryCurrencyMissing,
		ReasonSalaryCurrencyUnknown,
		ReasonSalaryAmountNegative,
		ReasonSalaryRangeInvalid,
		ReasonSalaryPeriodMissing,
		ReasonSalaryPeriodUnknown,
		ReasonCountryMissing,
		ReasonCountryUnknown,
		ReasonRemoteNotOpenToBrazil,
		ReasonLanguageMissing,
		ReasonContentLanguageUnknown,
		ReasonPublishedDateMissing,
		ReasonTitleTooLong,
		ReasonCompanyTooLong,
		ReasonSourceNameTooLong,
		ReasonSourceURLTooLong,
		ReasonApplyLinkTooLong,
		ReasonApplyLinkInvalid,
		ReasonSummaryTooLong,
		ReasonLanguageBanned,
		ReasonLanguageWarning,
		ReasonTooOld,
		ReasonStale,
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
	Location       Location
	Language       ContentLanguage
	StackLanguages []ProgrammingLanguage
	PublishedAt    time.Time
	ExpiresAt      time.Time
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
	location       Location
	language       ContentLanguage
	stackLanguages []ProgrammingLanguage
	publishedAt    time.Time
	expiresAt      time.Time
	fingerprint    Fingerprint
}

func NewJob(c JobCandidate) (Job, error) {
	return newJob(c, false)
}

func NewJobKeepingApplyLink(c JobCandidate) (Job, error) {
	return newJob(c, true)
}

func newJob(c JobCandidate, keepApplyLink bool) (Job, error) {
	if err := checkRequired(c); err != nil {
		return Job{}, err
	}
	if err := checkCatalogs(c); err != nil {
		return Job{}, err
	}
	if err := checkLocation(c.WorkModel, c.Location); err != nil {
		return Job{}, err
	}
	sourceURL := asciiLink(strings.TrimSpace(c.SourceURL))
	applyLink, err := storedApplyLink(c.ApplyLink, keepApplyLink)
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
		location:       c.Location,
		language:       c.Language,
		stackLanguages: OrderLanguages(c.StackLanguages),
		publishedAt:    c.PublishedAt,
		expiresAt:      c.ExpiresAt,
		fingerprint:    fp,
	}, nil
}

func storedApplyLink(raw string, keep bool) (string, error) {
	link := strings.TrimSpace(raw)
	if link == "" {
		return "", nil
	}
	if canonical, ok := canonicalURL(link); !ok || canonical == "" {
		return "", &JobError{Reason: ReasonApplyLinkInvalid}
	}
	if keep {
		return asciiLink(link), nil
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
		{c.Area == "", ReasonAreaMissing},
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
		inCatalog("area", Areas(), c.Area),
	}
	if c.ContractType != "" {
		checks = append(checks, inCatalog("contract type", ContractTypes(), c.ContractType))
	}
	if c.WorkModel != "" {
		checks = append(checks, inCatalog("work model", WorkModels(), c.WorkModel))
	}
	if c.Level != "" {
		checks = append(checks, inCatalog("level", Levels(), c.Level))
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

func (j Job) ExpiresAt() time.Time { return j.expiresAt }

func (j Job) Summary() string { return j.summary }

func (j Job) ContractType() ContractType { return j.contractType }

func (j Job) WorkModel() WorkModel { return j.workModel }

func (j Job) Area() Area { return j.area }

func (j Job) Level() Level { return j.level }

func (j Job) Salary() Salary { return j.salary }

func (j Job) Location() Location { return j.location }

func (j Job) Language() ContentLanguage { return j.language }

func (j Job) StackLanguages() []ProgrammingLanguage {
	return slices.Clone(j.stackLanguages)
}

func (j Job) PublishedAt() time.Time { return j.publishedAt }

func (j Job) Fingerprint() Fingerprint { return j.fingerprint }

const (
	forumMinimumFields = 2
	forumFields        = 4
)

func (j Job) missingForumFields() int {
	count := 0
	if j.contractType == "" {
		count++
	}
	if j.level == "" {
		count++
	}
	if j.workModel == "" {
		count++
	}
	if j.location.IsZero() {
		count++
	}
	return count
}

func (j Job) HasMissingData() bool { return j.missingForumFields() > 0 }

func (j Job) MeetsForumMinimum() bool {
	return forumFields-j.missingForumFields() >= forumMinimumFields
}

func (j Job) MissingFields() int {
	count := j.missingForumFields()
	if j.salary.Kind() == SalaryNone {
		count++
	}
	return count
}
