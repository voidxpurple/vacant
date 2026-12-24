package discord

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/disgoorg/disgo/discord"

	"vacant/internal/app"
	"vacant/internal/domain"
)

const (
	SearchRoot           = "jobs"
	SearchRootPortuguese = "vagas"
	SearchName           = "search"

	SearchOptionArea      = "area"
	SearchOptionLevel     = "level"
	SearchOptionWorkModel = "work_model"
	SearchOptionContract  = "contract"
	SearchOptionLanguage  = "language"
	SearchOptionCurrency  = "currency"
	SearchOptionCountry   = "country"
	SearchOptionMinSalary = "minimum_salary"
	SearchOptionPeriod    = "period"
	SearchOptionKeyword   = "keyword"
	SearchOptionPage      = "page"

	SearchOptionIncludeMissingData = "include_missing_data"

	MessageSearchInvalidOption = "command.jobs.invalid_option"
	MessageSearchMissingOption = "command.jobs.missing_option"
	MessageSearchCooldown      = "command.jobs.cooldown"
)

func NewSearchCommand(
	search *app.SearchJobs,
	clock app.Clock,
	bundles map[string]app.Messages,
) (Command, error) {
	if search == nil {
		return Command{}, errors.New("search command needs a search use case")
	}
	cooldown, err := app.NewSearchCooldown(clock)
	if err != nil {
		return Command{}, fmt.Errorf("search command: %w", err)
	}
	if len(bundles) == 0 {
		return Command{}, errors.New("search command needs at least one message bundle")
	}
	renderers, err := buildSearchRenderers(bundles)
	if err != nil {
		return Command{}, err
	}
	minOne := 1
	options := []Option{
		{Name: SearchOptionArea, Choices: stringCatalog(domain.Areas())},
		{Name: SearchOptionLevel, Choices: stringCatalog(domain.Levels())},
		{Name: SearchOptionWorkModel, Choices: stringCatalog(domain.WorkModels())},
		{Name: SearchOptionContract, Choices: stringCatalog(domain.ContractTypes())},
		{Name: SearchOptionLanguage, Kind: discord.ApplicationCommandOptionTypeString, Autocomplete: suggestProgrammingLanguages},
		{Name: SearchOptionCurrency, Kind: discord.ApplicationCommandOptionTypeString},
		{Name: SearchOptionCountry, Kind: discord.ApplicationCommandOptionTypeString},
		{Name: SearchOptionMinSalary, Kind: discord.ApplicationCommandOptionTypeInt, MinValue: &minOne},
		{Name: SearchOptionPeriod, Choices: stringCatalog(domain.Periods())},
		{Name: SearchOptionKeyword, Kind: discord.ApplicationCommandOptionTypeString},
		{Name: SearchOptionIncludeMissingData, Kind: discord.ApplicationCommandOptionTypeBool},
		{Name: SearchOptionPage, Kind: discord.ApplicationCommandOptionTypeInt, MinValue: &minOne},
	}
	return Command{
		Root:    SearchRoot,
		Name:    SearchName,
		Options: options,
		Public:  true,
		Handler: func(ctx context.Context, call Call) (Reply, error) {
			return runSearchCommand(ctx, search, cooldown, renderers, call)
		},
	}, nil
}

func buildSearchRenderers(bundles map[string]app.Messages) (map[string]app.SearchResultRenderer, error) {
	required := []struct {
		key         string
		placeholder string
	}{
		{MessageSearchInvalidOption, "{option}"},
		{MessageSearchMissingOption, "{option}"},
		{MessageSearchCooldown, "{seconds}"},
	}
	renderers := make(map[string]app.SearchResultRenderer, len(bundles))
	for locale, messages := range bundles {
		renderer, err := app.NewSearchResultRenderer(messages)
		if err != nil {
			return nil, fmt.Errorf("locale %s: %w", locale, err)
		}
		for _, item := range required {
			if strings.TrimSpace(messages[item.key]) == "" {
				return nil, fmt.Errorf("locale %s: %w: %s", locale, app.ErrMissingMessage, item.key)
			}
			if !strings.Contains(messages[item.key], item.placeholder) {
				return nil, fmt.Errorf("locale %s: %s must include %s", locale, item.key, item.placeholder)
			}
		}
		renderers[locale] = renderer
	}
	return renderers, nil
}

func runSearchCommand(
	ctx context.Context,
	search *app.SearchJobs,
	cooldown *app.SearchCooldown,
	renderers map[string]app.SearchResultRenderer,
	call Call,
) (Reply, error) {
	query, qErr := parseSearchQuery(call.Options)
	if qErr != nil {
		return invalidSearchReply(qErr)
	}
	if err := query.Validate(); err != nil {
		if errors.As(err, &qErr) {
			return invalidSearchReply(qErr)
		}
		return Reply{}, fmt.Errorf("validate search query: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return Reply{}, fmt.Errorf("search jobs: %w", err)
	}
	if wait := cooldown.Take(call.UserID); wait > 0 {
		return Reply{
			Key:    MessageSearchCooldown,
			Values: map[string]string{"seconds": strconv.Itoa(app.CooldownSeconds(wait))},
		}, nil
	}
	result, err := search.Run(ctx, query)
	if err != nil {
		return Reply{}, fmt.Errorf("search jobs: %w", err)
	}
	locale := call.Locale
	if locale == "" {
		locale = app.LocaleEnglish
	}
	renderer, ok := renderers[locale]
	if !ok {
		return Reply{}, fmt.Errorf("search jobs: no renderer for locale %q", locale)
	}
	text, err := renderer.Render(result)
	if err != nil {
		return Reply{}, fmt.Errorf("render search results: %w", err)
	}
	return Reply{Text: text, Layout: true}, nil
}

func parseSearchQuery(options map[string]string) (app.Query, *app.QueryError) {
	query := app.Query{
		Area:         domain.Area(options[SearchOptionArea]),
		Level:        domain.Level(options[SearchOptionLevel]),
		WorkModel:    domain.WorkModel(options[SearchOptionWorkModel]),
		ContractType: domain.ContractType(options[SearchOptionContract]),
		Period:       domain.Period(options[SearchOptionPeriod]),
		Keyword:      options[SearchOptionKeyword],
		Page:         1,
	}
	if raw := strings.TrimSpace(options[SearchOptionLanguage]); raw != "" {
		lang, err := domain.ParseProgrammingLanguage(raw)
		if err != nil {
			query.Language = domain.ProgrammingLanguage(raw)
		} else {
			query.Language = lang
		}
	}
	if raw := strings.TrimSpace(options[SearchOptionCurrency]); raw != "" {
		currency, err := domain.NewCurrency(strings.ToUpper(raw))
		if err != nil {
			return app.Query{}, &app.QueryError{Field: "currency", Reason: "unknown-value"}
		}
		query.Currency = currency
	}
	if raw := strings.TrimSpace(options[SearchOptionCountry]); raw != "" {
		country, err := domain.NewCountry(strings.ToUpper(raw))
		if err != nil {
			return app.Query{}, &app.QueryError{Field: "country", Reason: "unknown-value"}
		}
		query.Country = country
	}
	if raw := strings.TrimSpace(options[SearchOptionPage]); raw != "" {
		page, err := strconv.Atoi(raw)
		if err != nil {
			return app.Query{}, &app.QueryError{Field: "page", Reason: "must-be-positive"}
		}
		query.Page = page
	}
	include, err := boolOption(options, SearchOptionIncludeMissingData)
	if err != nil {
		return app.Query{}, &app.QueryError{Field: SearchOptionIncludeMissingData, Reason: "unknown-value"}
	}
	query.ExcludeMissingData = include != nil && !*include
	if qErr := parseSearchMinSalary(options[SearchOptionMinSalary], &query); qErr != nil {
		return app.Query{}, qErr
	}
	return query, nil
}

func parseSearchMinSalary(raw string, query *app.Query) *app.QueryError {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	whole, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil {
		return &app.QueryError{Field: "minimum_salary", Reason: "not-a-number"}
	}
	if whole < 0 {
		query.MinSalary = whole
		return nil
	}
	if whole == 0 {
		return &app.QueryError{Field: "minimum_salary", Reason: "must-be-positive"}
	}
	if query.Period == "" {
		query.Period = domain.PeriodMonth
	}
	if query.Currency == (domain.Currency{}) {
		query.MinSalary = whole
		return nil
	}
	minor, ok := toMinorUnits(whole, query.Currency.Exponent())
	if !ok {
		return &app.QueryError{Field: "minimum_salary", Reason: "overflow"}
	}
	query.MinSalary = minor
	return nil
}

func toMinorUnits(whole int64, exponent int) (int64, bool) {
	multiplier := int64(1)
	for range exponent {
		multiplier *= 10
	}
	if whole > math.MaxInt64/multiplier {
		return 0, false
	}
	return whole * multiplier, true
}

func invalidSearchReply(qErr *app.QueryError) (Reply, error) {
	option, ok := searchOptionForField(qErr.Field)
	if !ok {
		return Reply{}, qErr
	}
	key := MessageSearchInvalidOption
	if qErr.Reason == "required-with-minimum-salary" {
		key = MessageSearchMissingOption
	}
	return Reply{
		Key:       key,
		Localized: map[string]string{"option": optionNameKey(SearchRoot, SearchName, option)},
	}, nil
}

func searchOptionForField(field string) (string, bool) {
	option, ok := map[string]string{
		"area":           SearchOptionArea,
		"level":          SearchOptionLevel,
		"work_model":     SearchOptionWorkModel,
		"contract_type":  SearchOptionContract,
		"language":       SearchOptionLanguage,
		"currency":       SearchOptionCurrency,
		"country":        SearchOptionCountry,
		"minimum_salary": SearchOptionMinSalary,
		"period":         SearchOptionPeriod,
		"page":           SearchOptionPage,

		SearchOptionIncludeMissingData: SearchOptionIncludeMissingData,
	}[field]
	return option, ok
}

func stringCatalog[T ~string](values []T) []string {
	out := make([]string, len(values))
	for i, value := range values {
		out[i] = string(value)
	}
	return out
}

func suggestProgrammingLanguages(query string) []string {
	languages := domain.ProgrammingLanguages()
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return stringCatalog(languages)
	}
	var matches []string
	matches = appendMatchingLanguages(matches, languages, func(lower string) bool {
		return strings.HasPrefix(lower, q)
	})
	matches = appendMatchingLanguages(matches, languages, func(lower string) bool {
		return strings.Contains(lower, q)
	})
	if parsed, err := domain.ParseProgrammingLanguage(q); err == nil {
		name := string(parsed)
		if !slices.Contains(matches, name) {
			matches = append(matches, name)
		}
	}
	return matches
}

func appendMatchingLanguages(
	matches []string,
	languages []domain.ProgrammingLanguage,
	match func(lower string) bool,
) []string {
	for _, lang := range languages {
		name := string(lang)
		if match(strings.ToLower(name)) && !slices.Contains(matches, name) {
			matches = append(matches, name)
		}
	}
	return matches
}
