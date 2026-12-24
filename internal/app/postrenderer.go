package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"vacant/internal/domain"
)

const (
	MessageRole            = "post.field.role"
	MessageCompany         = "post.field.company"
	MessageLevel           = "post.field.level"
	MessageArea            = "post.field.area"
	MessageContract        = "post.field.contract"
	MessageWorkModel       = "post.field.work_model"
	MessageSalary          = "post.field.salary"
	MessageLocation        = "post.field.location"
	MessageLanguage        = "post.field.language"
	MessageStack           = "post.field.stack"
	MessagePublished       = "post.field.published"
	MessageApplyLink       = "post.field.apply_link"
	MessageSource          = "post.field.source"
	MessageSummary         = "post.field.summary"
	MessageLanguageWarning = "post.warning.language"
	MessageAbroadWarning   = "post.warning.abroad"
	MessageTitleWorldwide  = "post.title.worldwide"
	MessagePostUnknown     = "post.unknown"
	MessageSalaryNone      = "post.salary.none"
	MessageTitleClosed     = "post.title.closed"
	MessageNoticeGone      = "post.notice.gone"
	MessageDateFormat      = "post.date.format"
	MessageLocale          = "post.locale"
)

const (
	maxPostTitleUnits   = 100
	maxPostBodyUnits    = 2000
	maxClassicBodyUnits = 2000
	maxTitleLanguages   = 3
	maxScopeCountries   = 3
	ellipsis            = "…"
	languagesToken      = "{languages}"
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
	AreaTag string
}

type PostRenderer struct {
	messages  Messages
	tags      TagNames
	regions   display.Namer
	languages display.Namer
}

func PeriodKey(period domain.Period) string {
	return "post.period." + string(period)
}

func PostMessageKeys() []string {
	keys := []string{
		MessageRole, MessageCompany, MessageLevel, MessageArea, MessageContract,
		MessageWorkModel, MessageSalary, MessageLocation, MessageLanguage, MessageStack,
		MessagePublished, MessageApplyLink, MessageSource, MessageSummary,
		MessageLanguageWarning, MessageAbroadWarning, MessageTitleWorldwide, MessagePostUnknown, MessageSalaryNone,
		MessageTitleClosed, MessageNoticeGone, MessageDateFormat, MessageLocale,
	}
	for _, period := range domain.Periods() {
		keys = append(keys, PeriodKey(period))
	}
	return keys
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
	for _, area := range domain.Areas() {
		key := AreaTagKey(area)
		if strings.TrimSpace(messages[key]) == "" {
			return PostRenderer{}, fmt.Errorf("%w: %s", ErrMissingMessage, key)
		}
	}
	localeTag, err := language.Parse(messages[MessageLocale])
	if err != nil {
		return PostRenderer{}, fmt.Errorf("parse %s: %w", MessageLocale, err)
	}
	tags, err := NewTagNames(messages)
	if err != nil {
		return PostRenderer{}, err
	}
	return PostRenderer{
		messages:  maps.Clone(messages),
		tags:      tags,
		regions:   display.Regions(localeTag),
		languages: display.Languages(localeTag),
	}, nil
}

type RendererSource func(ctx context.Context) (PostRenderer, error)

func RecordedPostRenderer(setup SetupReader, bundles map[string]Messages) (RendererSource, error) {
	renderers := make(map[string]PostRenderer, len(bundles))
	for locale, messages := range bundles {
		renderer, err := NewPostRenderer(messages)
		if err != nil {
			return nil, fmt.Errorf("post renderer for the locale %q: %w", locale, err)
		}
		renderers[locale] = renderer
	}
	return func(ctx context.Context) (PostRenderer, error) {
		record, found, err := setup.ReadSetup(ctx)
		if err != nil {
			return PostRenderer{}, fmt.Errorf("read the setup record: %w", err)
		}
		locale := LocaleEnglish
		if found {
			locale = record.Locale
		}
		renderer, ok := renderers[locale]
		if !ok {
			return PostRenderer{}, fmt.Errorf("%w: no bundle for the locale %q", ErrMissingMessage, locale)
		}
		return renderer, nil
	}, nil
}

func (r PostRenderer) Render(job domain.Job, evaluation domain.LanguageEvaluation) (Post, error) {
	return r.renderPost(job, evaluation, "", "", maxPostBodyUnits)
}

func (r PostRenderer) RenderClosed(
	job domain.Job,
	evaluation domain.LanguageEvaluation,
) (Post, error) {
	return r.renderClosed(job, evaluation, maxPostBodyUnits)
}

func (r PostRenderer) RenderClosedClassic(
	job domain.Job,
	evaluation domain.LanguageEvaluation,
) (Post, error) {
	return r.renderClosed(job, evaluation, maxClassicBodyUnits)
}

func (r PostRenderer) renderClosed(
	job domain.Job,
	evaluation domain.LanguageEvaluation,
	bodyLimit int,
) (Post, error) {
	return r.renderPost(job, evaluation,
		r.messages[MessageTitleClosed]+" ", r.messages[MessageNoticeGone]+"\n", bodyLimit)
}

func (r PostRenderer) renderPost(
	job domain.Job,
	evaluation domain.LanguageEvaluation,
	titleMarker, bodyNotice string,
	bodyLimit int,
) (Post, error) {
	title, err := r.renderTitle(job, titleMarker)
	if err != nil {
		return Post{}, err
	}
	body, err := r.renderBody(job, evaluation, bodyNotice, bodyLimit)
	if err != nil {
		return Post{}, err
	}
	return Post{Title: title, Body: body, Tags: r.tags.Of(job), AreaTag: r.tags.OfArea(job.Area())}, nil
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

func scopeTokenText(messages Messages, location domain.Location) string {
	if country, ok := location.Country(); ok {
		return country.Code()
	}
	scope, ok := location.Scope()
	if !ok {
		return ""
	}
	switch scope.Kind() {
	case domain.ScopeWorldwide:
		return messages[MessageTitleWorldwide]
	case domain.ScopeRegion:
		return strings.ToUpper(string(scope.Region()))
	case domain.ScopeCountries:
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
	default:
		return ""
	}
}

func buildTitleHead(
	messages Messages,
	marker string,
	lang domain.ContentLanguage,
	location domain.Location,
	level domain.Level,
	area domain.Area,
	stacks []domain.ProgrammingLanguage,
) string {
	var prefixParts []string
	if lang != (domain.ContentLanguage{}) && lang.Primary() != "" {
		prefixParts = append(prefixParts, strings.ToUpper(lang.Primary()))
	}
	if scope := scopeTokenText(messages, location); scope != "" {
		prefixParts = append(prefixParts, scope)
	}
	prefix := ""
	if len(prefixParts) > 0 {
		prefix = "[" + strings.Join(prefixParts, " · ") + "] "
	}
	parts := make([]string, 0, 3)
	if slices.Contains(domain.Levels(), level) {
		parts = append(parts, messages[RoleKey(RoleKindLevel, string(level))])
	}
	if slices.Contains(domain.Areas(), area) {
		parts = append(parts, messages[AreaTagKey(area)])
	}
	ordered := domain.OrderLanguages(stacks)
	if len(ordered) > 0 {
		names := languageNames(ordered[:min(len(ordered), maxTitleLanguages)])
		parts = append(parts, strings.Join(names, ", "))
	}
	if len(parts) == 0 {
		return marker + prefix
	}
	return marker + prefix + strings.Join(parts, " · ") + " | "
}

func (r PostRenderer) renderTitle(job domain.Job, marker string) (string, error) {
	head := buildTitleHead(
		r.messages, marker, job.Language(), job.Location(),
		job.Level(), job.Area(), job.StackLanguages(),
	)
	title := head + truncateTo(job.Company(), maxPostTitleUnits-units(head))
	if units(title) > maxPostTitleUnits {
		return "", fmt.Errorf("title of %s: %w", job.Fingerprint(), ErrPostTooLong)
	}
	return title, nil
}

func (r PostRenderer) line(key, value string) string {
	return r.messages[key] + ": " + value
}

func markdownLink(label, url string) string {
	return "[" + label + "](" + url + ")"
}

func (r PostRenderer) assemble(job domain.Job, evaluation domain.LanguageEvaluation, stack, summaryLine string) string {
	applyLink := job.ApplyLink()
	if applyLink == "" {
		applyLink = job.SourceURL()
	}
	published := job.PublishedAt().UTC().Format(r.messages[MessageDateFormat])

	block1 := strings.Join([]string{
		r.line(MessageRole, job.Title()),
		r.line(MessageCompany, job.Company()),
	}, "\n")

	level := r.messages[MessagePostUnknown]
	if job.Level() != "" {
		level = r.messages[RoleKey(RoleKindLevel, string(job.Level()))]
	}
	contract := r.messages[MessagePostUnknown]
	if job.ContractType() != "" {
		contract = r.messages[ContractTagKey(job.ContractType())]
	}
	workModel := r.messages[MessagePostUnknown]
	if job.WorkModel() != "" {
		workModel = r.messages[WorkModelTagKey(job.WorkModel())]
	}

	block2 := strings.Join([]string{
		r.line(MessageLevel, level),
		r.line(MessageArea, r.messages[AreaTagKey(job.Area())]),
		r.line(MessageContract, contract),
		r.line(MessageWorkModel, workModel),
		r.line(MessageSalary, r.salaryText(job.Salary())),
	}, "\n")

	location := r.locationText(job.Location())
	if location == "" {
		location = r.messages[MessagePostUnknown]
	}
	block3Lines := []string{
		r.line(MessageLocation, location),
	}
	if needsAbroadWarning(job) {
		block3Lines = append(block3Lines, r.messages[MessageAbroadWarning])
	}
	block3Lines = append(block3Lines, r.line(MessageLanguage, r.languageName(job.Language().Primary())))
	if stack != "" {
		block3Lines = append(block3Lines, r.line(MessageStack, stack))
	}
	if evaluation.Reason == domain.ReasonLanguageWarning {
		banned := strings.Join(languageNames(evaluation.Banned), ", ")
		block3Lines = append(block3Lines, strings.ReplaceAll(r.messages[MessageLanguageWarning], languagesToken, banned))
	}
	block3Lines = append(block3Lines, r.line(MessagePublished, published))
	block3 := strings.Join(block3Lines, "\n")

	block5 := strings.Join([]string{
		markdownLink(r.messages[MessageApplyLink], applyLink),
		r.line(MessageSource, markdownLink(job.SourceName(), job.SourceURL())),
	}, "\n")

	blocks := []string{block1, block2, block3}
	if summaryLine != "" {
		blocks = append(blocks, summaryLine)
	}
	blocks = append(blocks, block5)
	return strings.TrimSpace(strings.Join(blocks, "\n\n"))
}

func capitalizeFirst(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError && size == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[size:]
}

func (r PostRenderer) countryName(code string) string {
	region, err := language.ParseRegion(code)
	if err == nil {
		if name := r.regions.Name(region); name != "" {
			return capitalizeFirst(name)
		}
	}
	return code
}

func languageDisplayName(languages display.Namer, primary string) string {
	tag, err := language.Parse(primary)
	if err == nil {
		if name := languages.Name(tag); name != "" {
			return capitalizeFirst(name)
		}
	}
	return primary
}

func (r PostRenderer) languageName(primary string) string {
	return languageDisplayName(r.languages, primary)
}

func needsAbroadWarning(job domain.Job) bool {
	if job.WorkModel() != domain.WorkModelOnsite && job.WorkModel() != domain.WorkModelHybrid {
		return false
	}
	country, ok := job.Location().Country()
	return ok && country.Code() != "BR"
}

func (r PostRenderer) locationText(location domain.Location) string {
	if country, ok := location.Country(); ok {
		return r.countryName(country.Code())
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
		names := make([]string, len(shown))
		for i, country := range shown {
			names[i] = r.countryName(country.Code())
		}
		text := strings.Join(names, ", ")
		if left := len(countries) - len(shown); left > 0 {
			text += " +" + strconv.Itoa(left)
		}
		return text
	}
}

func (r PostRenderer) renderBody(
	job domain.Job,
	evaluation domain.LanguageEvaluation,
	notice string,
	limit int,
) (string, error) {
	fits := func(body string) bool { return units(body) <= limit }
	assemble := func(stack, summaryLine string) string {
		return notice + r.assemble(job, evaluation, stack, summaryLine)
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
		room := limit - units(withoutSummary) - 2 - units(prefix)
		if room >= 2 {
			cut := assemble(stackValue, prefix+cutAtWord(strings.Split(summary, "\n"), room))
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
	if salary.Kind() == domain.SalaryNone {
		return r.messages[MessageSalaryNone]
	}
	return formatSalaryWithPeriod(salary, r.messages[PeriodKey(salary.Period())])
}

func salaryText(messages Messages, salary domain.Salary) string {
	if salary.Kind() == domain.SalaryNone {
		return messages[MessageSalaryNone]
	}
	return formatSalary(salary)
}

func formatSalary(salary domain.Salary) string {
	return formatSalaryWithPeriod(salary, string(salary.Period()))
}

func formatSalaryWithPeriod(salary domain.Salary, period string) string {
	amounts := formatMoney(salary.Min())
	if !salary.IsFixed() {
		amounts += " - " + formatMoney(salary.Max())
	}
	return salary.Min().Currency().Code() + " " + amounts + " / " + period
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
