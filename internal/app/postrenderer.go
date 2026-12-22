package app

import (
	"errors"
	"fmt"
	"maps"
	"slices"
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
	MessageTitleWorldwide  = "post.title.worldwide"
	MessageSalaryNone      = "post.salary.none"
	MessageTitleClosed     = "post.title.closed"
	MessageNoticeGone      = "post.notice.gone"
)

const (
	maxPostTitleUnits = 100
	maxPostBodyUnits  = 2000
	maxTitleLanguages = 3
	maxScopeCountries = 3
	ellipsis          = "…"
	languagesToken    = "{languages}"
)

var (
	ErrMissingMessage = errors.New("missing message")
	ErrPostTooLong    = errors.New("post too long")
)

type Messages map[string]string

type Post struct {
	Title   string
	Body    string
	Tags    []string
	RoleIDs []string
}

type PostRenderer struct {
	messages Messages
	tags     TagNames
}

func PostMessageKeys() []string {
	return []string{
		MessageCompany, MessageLevel, MessageArea, MessageContract,
		MessageWorkModel, MessageSalary, MessageCountryLanguage, MessageStack,
		MessageSourceDate, MessageApplyLink, MessageSummary,
		MessageLanguageWarning, MessageTitleWorldwide, MessageSalaryNone,
		MessageTitleClosed, MessageNoticeGone,
	}
}

func NewPostRenderer(messages Messages) (PostRenderer, error) {
	for _, key := range PostMessageKeys() {
		if strings.TrimSpace(messages[key]) == "" {
			return PostRenderer{}, fmt.Errorf("%w: %s", ErrMissingMessage, key)
		}
	}
	for _, level := range domain.Levels() {
		key := RoleKey(RoleKindLevel, string(level))
		if strings.TrimSpace(messages[key]) == "" {
			return PostRenderer{}, fmt.Errorf("%w: %s", ErrMissingMessage, key)
		}
	}
	tags, err := NewTagNames(messages)
	if err != nil {
		return PostRenderer{}, err
	}
	return PostRenderer{messages: maps.Clone(messages), tags: tags}, nil
}

func (r PostRenderer) Render(job domain.Job, evaluation domain.LanguageEvaluation) (Post, error) {
	return r.RenderMentioning(job, evaluation, nil)
}

func (r PostRenderer) RenderMentioning(
	job domain.Job,
	evaluation domain.LanguageEvaluation,
	roleIDs []string,
) (Post, error) {
	return r.renderPost(job, evaluation, roleIDs, "", "")
}

func (r PostRenderer) RenderClosed(
	job domain.Job,
	evaluation domain.LanguageEvaluation,
	roleIDs []string,
) (Post, error) {
	return r.renderPost(job, evaluation, roleIDs,
		r.messages[MessageTitleClosed]+" ", r.messages[MessageNoticeGone]+"\n")
}

func (r PostRenderer) renderPost(
	job domain.Job,
	evaluation domain.LanguageEvaluation,
	roleIDs []string,
	titleMarker, bodyNotice string,
) (Post, error) {
	title, err := r.renderTitle(job, titleMarker)
	if err != nil {
		return Post{}, err
	}
	body, err := r.renderBody(job, evaluation, bodyNotice+mentionLine(roleIDs))
	if err != nil {
		return Post{}, err
	}
	return Post{Title: title, Body: body, Tags: r.tags.Of(job), RoleIDs: slices.Clone(roleIDs)}, nil
}

func mentionLine(roleIDs []string) string {
	if len(roleIDs) == 0 {
		return ""
	}
	mentions := make([]string, len(roleIDs))
	for i, id := range roleIDs {
		mentions[i] = "<@&" + id + ">"
	}
	return strings.Join(mentions, " ") + "\n"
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

func (r PostRenderer) scopeToken(location domain.Location) string {
	if country, ok := location.Country(); ok {
		return country.Code()
	}
	scope, ok := location.Scope()
	if !ok {
		return ""
	}
	switch scope.Kind() {
	case domain.ScopeWorldwide:
		return r.messages[MessageTitleWorldwide]
	case domain.ScopeRegion:
		return strings.ToUpper(string(scope.Region()))
	default:
		countries := scope.Countries()
		shown := countries[:min(len(countries), maxScopeCountries)]
		codes := make([]string, len(shown))
		for i, country := range shown {
			codes[i] = country.Code()
		}
		token := strings.Join(codes, "/")
		if left := len(countries) - len(shown); left > 0 {
			token += "+" + strconv.Itoa(left)
		}
		return token
	}
}

func (r PostRenderer) renderTitle(job domain.Job, marker string) (string, error) {
	names := languageNames(job.StackLanguages())
	head := marker + "[" + strings.ToUpper(job.Language().Primary()) + " · " + r.scopeToken(job.Location()) + "] "
	head += r.messages[RoleKey(RoleKindLevel, string(job.Level()))] + " · " + r.messages[AreaTagKey(job.Area())]
	if len(names) > 0 {
		head += " · " + strings.Join(names[:min(len(names), maxTitleLanguages)], ", ")
	}
	head += " | "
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
		r.line(MessageSalary, r.salaryText(job.Salary())),
		r.line(MessageCountryLanguage, r.scopeToken(job.Location())+" / "+job.Language().Primary()),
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

func (r PostRenderer) renderBody(job domain.Job, evaluation domain.LanguageEvaluation, mentions string) (string, error) {
	assemble := func(stack, summaryLine string) string {
		return mentions + r.assemble(job, evaluation, stack, summaryLine)
	}
	stack := languageNames(job.StackLanguages())
	stackValue := strings.Join(stack, ", ")
	summary := job.Summary()
	summaryLine := ""
	if summary != "" {
		summaryLine = r.line(MessageSummary, summary)
	}

	full := assemble(stackValue, summaryLine)
	if fits(full) {
		return full, nil
	}

	withoutSummary := assemble(stackValue, "")
	if summary != "" {
		prefix := r.line(MessageSummary, "")
		room := maxPostBodyUnits - units(withoutSummary) - 1 - units(prefix)
		if room >= 2 {
			cut := assemble(stackValue, prefix+truncateTo(summary, room))
			if fits(cut) {
				return cut, nil
			}
		}
	}
	if fits(withoutSummary) {
		return withoutSummary, nil
	}

	for kept := len(stack) - 1; kept >= 1; kept-- {
		cut := assemble(strings.Join(stack[:kept], ", ")+", "+ellipsis, "")
		if fits(cut) {
			return cut, nil
		}
	}
	return "", fmt.Errorf("body of %s: %w", job.Fingerprint(), ErrPostTooLong)
}

func (r PostRenderer) salaryText(salary domain.Salary) string {
	return salaryText(r.messages, salary)
}

func salaryText(messages Messages, salary domain.Salary) string {
	if salary.Kind() == domain.SalaryNone {
		return messages[MessageSalaryNone]
	}
	return formatSalary(salary)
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
