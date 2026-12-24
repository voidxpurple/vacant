package app

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"vacant/internal/domain"
)

const (
	MessageLogUnknown            = "log.unknown"
	MessageLogResultPublished    = "log.result.published"
	MessageLogResultRejected     = "log.result.rejected"
	MessageLogResultListed       = "log.result.listed"
	MessageLogFieldRole          = "log.field.role"
	MessageLogFieldJobLink       = "log.field.job_link"
	MessageLogFieldApplyLink     = "log.field.apply_link"
	MessageLogFieldResult        = "log.field.result"
	MessageLogFieldReason        = "log.field.reason"
	MessageLogFieldNotifications = "log.field.notifications"
	MessageLogFieldCompany       = "log.field.company"
	MessageLogFieldLevel         = "log.field.level"
	MessageLogFieldArea          = "log.field.area"
	MessageLogFieldContract      = "log.field.contract"
	MessageLogFieldWorkModel     = "log.field.work_model"
	MessageLogFieldSalary        = "log.field.salary"
	MessageLogFieldCountry       = "log.field.country"
	MessageLogFieldLanguage      = "log.field.language"
	MessageLogPostIntro          = "log.post.intro"
	MessageLogSummaryTitle       = "log.summary.title"
	MessageLogSummaryDay         = "log.summary.day"
	MessageLogSummaryMembers     = "log.summary.members"
	MessageLogSummaryQueued      = "log.summary.queued"
	MessageLogSummaryDelivered   = "log.summary.delivered"
	MessageLogSummaryRefused     = "log.summary.refused"
)

const NotificationSummarySource = "notification-summary"

const (
	LogReasonAccepted  = "accepted"
	logReasonKeyPrefix = "log.reason."
)

type LogResult string

const (
	LogResultPublished LogResult = "published"
	LogResultRejected  LogResult = "rejected"
	LogResultListed    LogResult = "listed"
)

type LogEntry struct {
	Result         LogResult
	Reason         string
	QueuedDMs      int
	QueuedDMsKnown bool
	Title          string
	SourceURL      string
	ApplyLink      string
	Company        string
	Level          domain.Level
	Area           domain.Area
	ContractType   domain.ContractType
	WorkModel      domain.WorkModel
	Salary         domain.Salary
	Location       domain.Location
	Language       domain.ContentLanguage
	StackLanguages []domain.ProgrammingLanguage
}

func LogReasonKey(code string) string {
	return logReasonKeyPrefix + code
}

func PublishedLogEntry(
	job domain.Job, evaluation domain.LanguageEvaluation, queuedDMs int, queuedDMsKnown bool,
) LogEntry {
	reason := LogReasonAccepted
	if evaluation.Reason == domain.ReasonLanguageWarning {
		reason = string(domain.ReasonLanguageWarning)
	}
	entry := jobLogEntry(LogResultPublished, reason, job)
	entry.QueuedDMs = queuedDMs
	entry.QueuedDMsKnown = queuedDMsKnown
	return entry
}

func RejectedJobLogEntry(job domain.Job, reason domain.RejectionReason) LogEntry {
	return jobLogEntry(LogResultRejected, string(reason), job)
}

func jobLogEntry(result LogResult, reason string, job domain.Job) LogEntry {
	return LogEntry{
		Result:         result,
		Reason:         reason,
		Title:          job.Title(),
		SourceURL:      job.SourceURL(),
		ApplyLink:      job.ApplyLink(),
		Company:        job.Company(),
		Level:          job.Level(),
		Area:           job.Area(),
		ContractType:   job.ContractType(),
		WorkModel:      job.WorkModel(),
		Salary:         job.Salary(),
		Location:       job.Location(),
		Language:       job.Language(),
		StackLanguages: job.StackLanguages(),
	}
}

func RejectedCandidateLogEntry(raw RawJob, candidate domain.JobCandidate, reason domain.RejectionReason) LogEntry {
	sourceURL := strings.TrimSpace(candidate.SourceURL)
	if sourceURL == "" {
		sourceURL = strings.TrimSpace(raw.SourceURL)
	}
	title := strings.TrimSpace(candidate.Title)
	if title == "" {
		title = strings.TrimSpace(raw.Title)
	}
	company := strings.TrimSpace(candidate.Company)
	if company == "" {
		company = strings.TrimSpace(raw.Company)
	}
	return LogEntry{
		Result:         LogResultRejected,
		Reason:         string(reason),
		Title:          title,
		SourceURL:      sourceURL,
		ApplyLink:      candidate.ApplyLink,
		Company:        company,
		Level:          candidate.Level,
		Area:           candidate.Area,
		ContractType:   candidate.ContractType,
		WorkModel:      candidate.WorkModel,
		Salary:         candidate.Salary,
		Location:       candidate.Location,
		Language:       candidate.Language,
		StackLanguages: domain.OrderLanguages(candidate.StackLanguages),
	}
}

func LogMessageKeys() []string {
	keys := []string{
		MessageLogUnknown,
		MessageLogResultPublished,
		MessageLogResultRejected,
		MessageLogResultListed,
		MessageLogFieldRole,
		MessageLogFieldJobLink,
		MessageLogFieldApplyLink,
		MessageLogFieldResult,
		MessageLogFieldReason,
		MessageLogFieldNotifications,
		MessageLogFieldCompany,
		MessageLogFieldLevel,
		MessageLogFieldArea,
		MessageLogFieldContract,
		MessageLogFieldWorkModel,
		MessageLogFieldSalary,
		MessageLogFieldCountry,
		MessageLogFieldLanguage,
		MessageLogPostIntro,
		MessageLogSummaryTitle,
		MessageLogSummaryDay,
		MessageLogSummaryMembers,
		MessageLogSummaryQueued,
		MessageLogSummaryDelivered,
		MessageLogSummaryRefused,
		MessageTitleWorldwide,
		MessageLocale,
		LogReasonKey(LogReasonAccepted),
	}
	for _, period := range domain.Periods() {
		keys = append(keys, PeriodKey(period))
	}
	for _, level := range domain.Levels() {
		keys = append(keys, RoleKey(RoleKindLevel, string(level)))
	}
	for _, area := range domain.Areas() {
		keys = append(keys, AreaTagKey(area))
	}
	for _, reason := range domain.RejectionReasons() {
		keys = append(keys, LogReasonKey(string(reason)))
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
		escaper:   markdownEscaper(),
	}, nil
}

func recordedLogRenderer(
	ctx context.Context, setup SetupReader, bundles map[string]Messages,
) (LogRenderer, bool, error) {
	record, found, err := setup.ReadSetup(ctx)
	if err != nil {
		return LogRenderer{}, false, fmt.Errorf("read setup for the log forum: %w", err)
	}
	if !found || record.LogForumID == "" {
		return LogRenderer{}, false, nil
	}
	messages, ok := bundles[record.Locale]
	if !ok {
		return LogRenderer{}, false, fmt.Errorf("no message bundle for the locale %q", record.Locale)
	}
	renderer, err := NewLogRenderer(messages)
	if err != nil {
		return LogRenderer{}, false, err
	}
	return renderer, true, nil
}

func (r LogRenderer) RenderNotificationSummary(counts NotificationCounts) ResultBatch {
	title := r.messages[MessageLogSummaryTitle]
	return ResultBatch{
		Source: NotificationSummarySource,
		Title:  title,
		Intro:  title,
		Entries: []string{strings.Join([]string{
			r.line(MessageLogSummaryDay, counts.Day),
			r.line(MessageLogSummaryMembers, strconv.Itoa(counts.Members)),
			r.line(MessageLogSummaryQueued, strconv.Itoa(counts.Queued)),
			r.line(MessageLogSummaryDelivered, strconv.Itoa(counts.Delivered)),
			r.line(MessageLogSummaryRefused, strconv.Itoa(counts.Refused)),
		}, "\n")},
	}
}

func (r LogRenderer) RenderBatch(source string, entries []LogEntry) ResultBatch {
	return ResultBatch{
		Source:  source,
		Title:   source,
		Intro:   strings.ReplaceAll(r.messages[MessageLogPostIntro], "{source}", r.escape(source)),
		Entries: r.RenderMessages(entries),
	}
}

func (r LogRenderer) RenderMessages(entries []LogEntry) []string {
	if len(entries) == 0 {
		return nil
	}
	messages := make([]string, len(entries))
	for i, entry := range entries {
		messages[i] = r.RenderEntry(entry)
	}
	return messages
}

func (r LogRenderer) RenderEntry(entry LogEntry) string {
	block1 := strings.Join([]string{
		r.line(MessageLogFieldRole, r.formatPlainText(entry.Title, domain.MaxTitleLength)),
		r.line(MessageLogFieldCompany, r.formatPlainText(entry.Company, domain.MaxCompanyLength)),
	}, "\n")
	block2 := strings.Join([]string{
		r.line(MessageLogFieldLevel, r.levelText(entry.Level)),
		r.line(MessageLogFieldArea, r.areaText(entry.Area)),
		r.line(MessageLogFieldContract, r.contractText(entry.ContractType)),
		r.line(MessageLogFieldWorkModel, r.workModelText(entry.WorkModel)),
		r.line(MessageLogFieldSalary, r.salaryText(entry.Salary)),
	}, "\n")
	block3 := strings.Join([]string{
		r.line(MessageLogFieldCountry, r.countryText(entry.Location)),
		r.line(MessageLogFieldLanguage, r.languageText(entry.Language)),
	}, "\n")
	block4Lines := []string{
		r.line(MessageLogFieldResult, r.resultText(entry.Result)),
		r.line(MessageLogFieldReason, r.reasonText(entry.Reason)),
	}
	if entry.Result != LogResultRejected {
		block4Lines = append(block4Lines, r.line(MessageLogFieldNotifications, r.notificationsText(entry)))
	}
	block4 := strings.Join(block4Lines, "\n")
	block5 := strings.Join([]string{
		r.line(MessageLogFieldJobLink, r.formatURL(entry.SourceURL, domain.MaxSourceURLLength)),
		r.line(MessageLogFieldApplyLink, r.formatURL(entry.ApplyLink, domain.MaxApplyLinkLength)),
	}, "\n")
	return strings.Join([]string{
		"**" + r.renderTitle(entry) + "**",
		block1,
		block2,
		block3,
		block4,
		block5,
	}, "\n\n")
}

func (r LogRenderer) renderTitle(entry LogEntry) string {
	head := buildTitleHead(
		r.messages, "", entry.Language, entry.Location,
		entry.Level, entry.Area, entry.StackLanguages,
	)
	company := strings.Join(strings.Fields(entry.Company), " ")
	if company == "" {
		company = r.messages[MessageLogUnknown]
	}
	return head + r.truncateEscaped(company, maxPostTitleUnits-units(head))
}

func (r LogRenderer) truncateEscaped(raw string, limit int) string {
	return truncateMarkdown(r.escape, raw, limit)
}

func markdownEscaper() *strings.Replacer {
	return strings.NewReplacer(
		`\`, `\\`,
		`*`, `\*`,
		`_`, `\_`,
		`~`, `\~`,
		"`", "\\`",
		`|`, `\|`,
		`>`, `\>`,
		`[`, `\[`,
		`]`, `\]`,
	)
}

func truncateMarkdown(escape func(string) string, raw string, limit int) string {
	limit = max(limit, 2)
	escaped := escape(raw)
	if units(escaped) <= limit {
		return escaped
	}
	var kept strings.Builder
	for _, ch := range raw {
		next := kept.String() + string(ch)
		if units(escape(next))+units(ellipsis) > limit {
			break
		}
		kept.WriteRune(ch)
	}
	return escape(kept.String()) + ellipsis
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
	switch result {
	case LogResultPublished:
		return r.messages[MessageLogResultPublished]
	case LogResultListed:
		return r.messages[MessageLogResultListed]
	default:
		return r.messages[MessageLogResultRejected]
	}
}

func (r LogRenderer) reasonText(raw string) string {
	code := strings.TrimSpace(raw)
	if code == "" {
		return r.messages[MessageLogUnknown]
	}
	sentence := strings.TrimSpace(r.messages[LogReasonKey(code)])
	if sentence == "" {
		return code
	}
	return sentence + " (" + code + ")"
}

func (r LogRenderer) notificationsText(entry LogEntry) string {
	if !entry.QueuedDMsKnown {
		return r.messages[MessageLogUnknown]
	}
	return strconv.Itoa(entry.QueuedDMs)
}

func (r LogRenderer) formatPlainText(raw string, maxUnits int) string {
	cleaned := strings.Join(strings.Fields(raw), " ")
	if cleaned == "" {
		return r.messages[MessageLogUnknown]
	}
	return r.escape(truncateTo(cleaned, maxUnits))
}

func (r LogRenderer) escape(text string) string {
	if r.escaper == nil {
		return text
	}
	return r.escaper.Replace(text)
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
