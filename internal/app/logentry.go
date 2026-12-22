package app

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"vacant/internal/domain"
)

const (
	MessageLogUnknown         = "log.unknown"
	MessageLogResultPublished = "log.result.published"
	MessageLogResultRejected  = "log.result.rejected"
	MessageLogFieldJobLink    = "log.field.job_link"
	MessageLogFieldApplyLink  = "log.field.apply_link"
	MessageLogFieldResult     = "log.field.result"
	MessageLogFieldReason     = "log.field.reason"
	MessageLogFieldCompany    = "log.field.company"
	MessageLogFieldLevel      = "log.field.level"
	MessageLogFieldArea       = "log.field.area"
	MessageLogFieldContract   = "log.field.contract"
	MessageLogFieldWorkModel  = "log.field.work_model"
	MessageLogFieldSalary     = "log.field.salary"
	MessageLogFieldCountry    = "log.field.country"
	MessageLogFieldLanguage   = "log.field.language"
)

const (
	LogReasonAccepted  = "accepted"
	maxLogMessageUnits = 2000
)

type LogResult string

const (
	LogResultPublished LogResult = "published"
	LogResultRejected  LogResult = "rejected"
)

type LogEntry struct {
	Result       LogResult
	Reason       string
	SourceURL    string
	ApplyLink    string
	Company      string
	Level        domain.Level
	Area         domain.Area
	ContractType domain.ContractType
	WorkModel    domain.WorkModel
	Salary       domain.Salary
	Location     domain.Location
	Language     domain.ContentLanguage
}

func PublishedLogEntry(job domain.Job, evaluation domain.LanguageEvaluation) LogEntry {
	reason := LogReasonAccepted
	if evaluation.Reason == domain.ReasonLanguageWarning {
		reason = string(domain.ReasonLanguageWarning)
	}
	return jobLogEntry(LogResultPublished, reason, job)
}

func RejectedJobLogEntry(job domain.Job, reason domain.RejectionReason) LogEntry {
	return jobLogEntry(LogResultRejected, string(reason), job)
}

func jobLogEntry(result LogResult, reason string, job domain.Job) LogEntry {
	return LogEntry{
		Result:       result,
		Reason:       reason,
		SourceURL:    job.SourceURL(),
		ApplyLink:    job.ApplyLink(),
		Company:      job.Company(),
		Level:        job.Level(),
		Area:         job.Area(),
		ContractType: job.ContractType(),
		WorkModel:    job.WorkModel(),
		Salary:       job.Salary(),
		Location:     job.Location(),
		Language:     job.Language(),
	}
}

func RejectedCandidateLogEntry(raw RawJob, candidate domain.JobCandidate, reason domain.RejectionReason) LogEntry {
	sourceURL := strings.TrimSpace(candidate.SourceURL)
	if sourceURL == "" {
		sourceURL = strings.TrimSpace(raw.SourceURL)
	}
	return LogEntry{
		Result:       LogResultRejected,
		Reason:       string(reason),
		SourceURL:    sourceURL,
		ApplyLink:    candidate.ApplyLink,
		Company:      candidate.Company,
		Level:        candidate.Level,
		Area:         candidate.Area,
		ContractType: candidate.ContractType,
		WorkModel:    candidate.WorkModel,
		Salary:       candidate.Salary,
		Location:     candidate.Location,
		Language:     candidate.Language,
	}
}

func LogMessageKeys() []string {
	keys := []string{
		MessageLogUnknown,
		MessageLogResultPublished,
		MessageLogResultRejected,
		MessageLogFieldJobLink,
		MessageLogFieldApplyLink,
		MessageLogFieldResult,
		MessageLogFieldReason,
		MessageLogFieldCompany,
		MessageLogFieldLevel,
		MessageLogFieldArea,
		MessageLogFieldContract,
		MessageLogFieldWorkModel,
		MessageLogFieldSalary,
		MessageLogFieldCountry,
		MessageLogFieldLanguage,
		MessageTitleWorldwide,
		MessageLocale,
	}
	for _, period := range domain.Periods() {
		keys = append(keys, PeriodKey(period))
	}
	for _, level := range domain.Levels() {
		keys = append(keys, RoleKey(RoleKindLevel, string(level)))
	}
	return keys
}

type LogRenderer struct {
	messages  Messages
	languages display.Namer
	escaper   *strings.Replacer
}

func NewLogRenderer(messages Messages) (LogRenderer, error) {
	for _, key := range LogMessageKeys() {
		if strings.TrimSpace(messages[key]) == "" {
			return LogRenderer{}, fmt.Errorf("%w: %s", ErrMissingMessage, key)
		}
	}
	tags, err := NewTagNames(messages)
	if err != nil {
		return LogRenderer{}, err
	}
	if len(tags.All()) == 0 {
		return LogRenderer{}, fmt.Errorf("%w: tags", ErrMissingMessage)
	}
	localeTag, err := language.Parse(messages[MessageLocale])
	if err != nil {
		return LogRenderer{}, fmt.Errorf("parse %s: %w", MessageLocale, err)
	}
	return LogRenderer{
		messages:  maps.Clone(messages),
		languages: display.Languages(localeTag),
		escaper: strings.NewReplacer(
			`\`, `\\`,
			`*`, `\*`,
			`_`, `\_`,
			`~`, `\~`,
			"`", "\\`",
			`|`, `\|`,
			`>`, `\>`,
			`[`, `\[`,
			`]`, `\]`,
		),
	}, nil
}

func (r LogRenderer) RenderMessages(entries []LogEntry) []string {
	if len(entries) == 0 {
		return nil
	}
	var messages []string
	var current strings.Builder
	currentUnits := 0
	for _, entry := range entries {
		rendered := r.RenderEntry(entry)
		entryUnits := units(rendered)
		if current.Len() == 0 {
			current.WriteString(rendered)
			currentUnits = entryUnits
			continue
		}
		if currentUnits+2+entryUnits <= maxLogMessageUnits {
			current.WriteString("\n\n")
			current.WriteString(rendered)
			currentUnits += 2 + entryUnits
			continue
		}
		messages = append(messages, current.String())
		current.Reset()
		current.WriteString(rendered)
		currentUnits = entryUnits
	}
	if current.Len() > 0 {
		messages = append(messages, current.String())
	}
	return messages
}

func (r LogRenderer) RenderEntry(entry LogEntry) string {
	reason := strings.TrimSpace(entry.Reason)
	if reason == "" {
		reason = r.messages[MessageLogUnknown]
	}
	return strings.Join([]string{
		r.line(MessageLogFieldJobLink, r.formatURL(entry.SourceURL, domain.MaxSourceURLLength)),
		r.line(MessageLogFieldApplyLink, r.formatURL(entry.ApplyLink, domain.MaxApplyLinkLength)),
		r.line(MessageLogFieldResult, r.resultText(entry.Result)),
		r.line(MessageLogFieldReason, reason),
		r.line(MessageLogFieldCompany, r.formatCompany(entry.Company)),
		r.line(MessageLogFieldLevel, r.levelText(entry.Level)),
		r.line(MessageLogFieldArea, r.areaText(entry.Area)),
		r.line(MessageLogFieldContract, r.contractText(entry.ContractType)),
		r.line(MessageLogFieldWorkModel, r.workModelText(entry.WorkModel)),
		r.line(MessageLogFieldSalary, r.salaryText(entry.Salary)),
		r.line(MessageLogFieldCountry, r.countryText(entry.Location)),
		r.line(MessageLogFieldLanguage, r.languageText(entry.Language)),
	}, "\n")
}

func (r LogRenderer) line(key, value string) string {
	return r.messages[key] + ": " + value
}

func (r LogRenderer) formatURL(raw string, maxUnits int) string {
	valid, ok := domain.ValidLogURL(raw, maxUnits)
	if !ok {
		return r.messages[MessageLogUnknown]
	}
	return valid
}

func (r LogRenderer) resultText(result LogResult) string {
	if result == LogResultPublished {
		return r.messages[MessageLogResultPublished]
	}
	return r.messages[MessageLogResultRejected]
}

func (r LogRenderer) formatCompany(raw string) string {
	cleaned := strings.Join(strings.Fields(raw), " ")
	if cleaned == "" {
		return r.messages[MessageLogUnknown]
	}
	truncated := truncateTo(cleaned, domain.MaxCompanyLength)
	if r.escaper == nil {
		return truncated
	}
	return r.escaper.Replace(truncated)
}

func (r LogRenderer) levelText(level domain.Level) string {
	if !slices.Contains(domain.Levels(), level) {
		return r.messages[MessageLogUnknown]
	}
	return r.messages[RoleKey(RoleKindLevel, string(level))]
}

func (r LogRenderer) areaText(area domain.Area) string {
	if !slices.Contains(domain.Areas(), area) {
		return r.messages[MessageLogUnknown]
	}
	return r.messages[AreaTagKey(area)]
}

func (r LogRenderer) contractText(contract domain.ContractType) string {
	if !slices.Contains(domain.ContractTypes(), contract) {
		return r.messages[MessageLogUnknown]
	}
	return r.messages[ContractTagKey(contract)]
}

func (r LogRenderer) workModelText(model domain.WorkModel) string {
	if !slices.Contains(domain.WorkModels(), model) {
		return r.messages[MessageLogUnknown]
	}
	return r.messages[WorkModelTagKey(model)]
}

func (r LogRenderer) salaryText(salary domain.Salary) string {
	if salary.Kind() == domain.SalaryNone ||
		!slices.Contains(domain.Periods(), salary.Period()) ||
		salary.Min().Currency().Code() == "" {
		return r.messages[MessageLogUnknown]
	}
	return formatSalaryWithPeriod(salary, r.messages[PeriodKey(salary.Period())])
}

func (r LogRenderer) countryText(location domain.Location) string {
	token := scopeTokenText(r.messages, location)
	if token == "" {
		return r.messages[MessageLogUnknown]
	}
	return token
}

func (r LogRenderer) languageText(lang domain.ContentLanguage) string {
	if lang == (domain.ContentLanguage{}) || lang.Primary() == "" {
		return r.messages[MessageLogUnknown]
	}
	return languageDisplayName(r.languages, lang.Primary())
}
