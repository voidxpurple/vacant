package app

import (
	"errors"
	"fmt"
	"maps"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"vacant/internal/domain"
)

const (
	MessageCompany         = "post.field.company"
	MessageLevel           = "post.field.level"
	MessageArea            = "post.field.area"
	MessageContract        = "post.field.contract"
	MessageWorkModel       = "post.field.work_model"
	MessageSalary          = "post.field.salary"
	MessageCountryLanguage = "post.field.country_language"
	MessageStack           = "post.field.stack"
	MessageSourceDate      = "post.field.source_date"
	MessageApplyLink       = "post.field.apply_link"
	MessageSummary         = "post.field.summary"
	MessageLanguageWarning = "post.warning.language"
)

const (
	maxPostTitleUnits = 100
	maxPostBodyUnits  = 2000
	maxTitleLanguages = 3
	ellipsis          = "…"
	languagesToken    = "{languages}"
)

var (
	ErrMissingMessage = errors.New("missing message")
	ErrPostTooLong    = errors.New("post too long")
)

type Messages map[string]string

type Post struct {
	Title string
	Body  string
	Tags  []string
}

type PostRenderer struct {
	messages Messages
}

func PostMessageKeys() []string {
	return []string{
		MessageCompany, MessageLevel, MessageArea, MessageContract,
		MessageWorkModel, MessageSalary, MessageCountryLanguage, MessageStack,
		MessageSourceDate, MessageApplyLink, MessageSummary,
		MessageLanguageWarning,
	}
}

func NewPostRenderer(messages Messages) (PostRenderer, error) {
	for _, key := range PostMessageKeys() {
		if strings.TrimSpace(messages[key]) == "" {
			return PostRenderer{}, fmt.Errorf("%w: %s", ErrMissingMessage, key)
		}
	}
	return PostRenderer{messages: maps.Clone(messages)}, nil
}

func (r PostRenderer) Render(job domain.Job, evaluation domain.LanguageEvaluation) (Post, error) {
	title, err := renderTitle(job)
	if err != nil {
		return Post{}, err
	}
	body, err := r.renderBody(job, evaluation)
	if err != nil {
		return Post{}, err
	}
	tags := []string{string(job.Area()), string(job.WorkModel()), string(job.ContractType())}
	return Post{Title: title, Body: body, Tags: tags}, nil
}

func units(s string) int { return len(utf16.Encode([]rune(s))) }

func truncateTo(s string, limit int) string {
	limit = max(limit, 2)
	if units(s) <= limit {
		return s
	}
	var kept strings.Builder
	used := 0
	for _, r := range s {
		width := utf16.RuneLen(r)
		if used+width > limit-1 {
			break
		}
		kept.WriteRune(r)
		used += width
	}
	return kept.String() + ellipsis
}

func languageNames(languages []domain.ProgrammingLanguage) []string {
	names := make([]string, len(languages))
	for i, language := range languages {
		names[i] = string(language)
	}
	return names
}

func renderTitle(job domain.Job) (string, error) {
	names := languageNames(job.StackLanguages())
	head := "[" + string(job.Level()) + "] " + string(job.Area())
	if len(names) > 0 {
		head += " · " + strings.Join(names[:min(len(names), maxTitleLanguages)], ", ")
	}
	head += " — "
	title := head + truncateTo(job.Company(), maxPostTitleUnits-units(head))
	if units(title) > maxPostTitleUnits {
		return "", fmt.Errorf("title of %s: %w", job.Fingerprint(), ErrPostTooLong)
	}
	return title, nil
}

func (r PostRenderer) line(key, value string) string {
	return r.messages[key] + ": " + value
}

func (r PostRenderer) assemble(job domain.Job, evaluation domain.LanguageEvaluation, stack, summaryLine string) string {
	applyLink := job.ApplyLink()
	if applyLink == "" {
		applyLink = job.SourceURL()
	}
	published := job.PublishedAt().UTC().Format(time.DateOnly)
	lines := []string{
		r.line(MessageCompany, job.Company()),
		r.line(MessageLevel, string(job.Level())),
		r.line(MessageArea, string(job.Area())),
		r.line(MessageContract, string(job.ContractType())),
		r.line(MessageWorkModel, string(job.WorkModel())),
		r.line(MessageSalary, formatSalary(job.Salary())),
		r.line(MessageCountryLanguage, job.Country().Code()+" / "+job.Language().Primary()),
	}
	if stack != "" {
		lines = append(lines, r.line(MessageStack, stack))
	}
	if evaluation.Reason == domain.ReasonLanguageWarning {
		banned := strings.Join(languageNames(evaluation.Banned), ", ")
		lines = append(lines, strings.ReplaceAll(r.messages[MessageLanguageWarning], languagesToken, banned))
	}
	lines = append(lines,
		r.line(MessageSourceDate, job.SourceName()+" - "+job.SourceURL()+" - "+published),
		r.line(MessageApplyLink, applyLink),
	)
	if summaryLine != "" {
		lines = append(lines, summaryLine)
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func fits(body string) bool { return units(body) <= maxPostBodyUnits }

func (r PostRenderer) renderBody(job domain.Job, evaluation domain.LanguageEvaluation) (string, error) {
	stack := languageNames(job.StackLanguages())
	stackValue := strings.Join(stack, ", ")
	summary := job.Summary()
	summaryLine := ""
	if summary != "" {
		summaryLine = r.line(MessageSummary, summary)
	}

	full := r.assemble(job, evaluation, stackValue, summaryLine)
	if fits(full) {
		return full, nil
	}

	withoutSummary := r.assemble(job, evaluation, stackValue, "")
	if summary != "" {
		prefix := r.line(MessageSummary, "")
		room := maxPostBodyUnits - units(withoutSummary) - 1 - units(prefix)
		if room >= 2 {
			cut := r.assemble(job, evaluation, stackValue, prefix+truncateTo(summary, room))
			if fits(cut) {
				return cut, nil
			}
		}
	}
	if fits(withoutSummary) {
		return withoutSummary, nil
	}

	for kept := len(stack) - 1; kept >= 1; kept-- {
		cut := r.assemble(job, evaluation, strings.Join(stack[:kept], ", ")+", "+ellipsis, "")
		if fits(cut) {
			return cut, nil
		}
	}
	return "", fmt.Errorf("body of %s: %w", job.Fingerprint(), ErrPostTooLong)
}

func formatSalary(salary domain.Salary) string {
	amounts := formatMoney(salary.Min())
	if !salary.IsFixed() {
		amounts += " - " + formatMoney(salary.Max())
	}
	return salary.Min().Currency().Code() + " " + amounts + " / " + string(salary.Period())
}

func formatMoney(money domain.Money) string {
	exponent := money.Currency().Exponent()
	if exponent == 0 {
		return strconv.FormatInt(money.Amount(), 10)
	}
	divisor := int64(1)
	for range exponent {
		divisor *= 10
	}
	return fmt.Sprintf("%d.%0*d", money.Amount()/divisor, exponent, money.Amount()%divisor)
}
