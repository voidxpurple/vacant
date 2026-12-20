package discord_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	disgo "github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/gateway"

	adapter "vacant/internal/adapters/discord"
	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

type spySearchRepository struct {
	inner   app.SearchRepository
	queries []app.Query
	err     error
}

func (s *spySearchRepository) SearchJobs(ctx context.Context, query app.Query) (app.SearchResult, error) {
	s.queries = append(s.queries, query)
	if s.err != nil {
		return app.SearchResult{}, s.err
	}
	res, err := s.inner.SearchJobs(ctx, query)
	if err != nil {
		return app.SearchResult{}, fmt.Errorf("inner search: %w", err)
	}
	return res, nil
}

type searchHarness struct {
	repo      *testkit.FakeRepository
	spy       *spySearchRepository
	clock     *testkit.FakeClock
	registrar *fakeRegistrar
	recorder  *discordRecorder
	commands  *adapter.Commands
	bundles   map[string]app.Messages
}

func newSearchHarness(t *testing.T, locale string) *searchHarness {
	t.Helper()
	repo := testkit.NewFakeRepository()
	spy := &spySearchRepository{inner: repo}
	clock := testkit.NewFakeClock(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC))
	registrar := &fakeRegistrar{t: t}
	recorder := &discordRecorder{t: t}
	srv := testkit.NewServer(t, recorder)
	allBundles := bundles(t)
	searchCmd, err := adapter.NewSearchCommand(app.NewSearchJobs(spy), clock, allBundles)
	if err != nil {
		t.Fatalf("NewSearchCommand: %v", err)
	}
	client := clientFor(srv.URL)
	commands, err := adapter.NewCommands(applicationID, locale, allBundles, registrar, client, searchCmd)
	if err != nil {
		t.Fatalf("NewCommands: %v", err)
	}
	return &searchHarness{
		repo:      repo,
		spy:       spy,
		clock:     clock,
		registrar: registrar,
		recorder:  recorder,
		commands:  commands,
		bundles:   allBundles,
	}
}

func searchJobSeed(
	t *testing.T,
	repo *testkit.FakeRepository,
	threadID string,
	title string,
	company string,
	summary string,
	area domain.Area,
	level domain.Level,
	model domain.WorkModel,
	contract domain.ContractType,
	location domain.Location,
	salary domain.Salary,
	stack []domain.ProgrammingLanguage,
	published time.Time,
) domain.Job {
	t.Helper()
	lang, err := domain.NewContentLanguage("en")
	if err != nil {
		t.Fatalf("NewContentLanguage: %v", err)
	}
	job, err := domain.NewJob(domain.JobCandidate{
		Title:          title,
		Company:        company,
		SourceName:     "fixture",
		SourceURL:      "https://jobs.example/" + threadID,
		Summary:        summary,
		ContractType:   contract,
		WorkModel:      model,
		Area:           area,
		Level:          level,
		Salary:         salary,
		Location:       location,
		Language:       lang,
		StackLanguages: stack,
		PublishedAt:    published,
	})
	if err != nil {
		t.Fatalf("NewJob(%s): %v", title, err)
	}
	if err := repo.SaveJob(t.Context(), job); err != nil {
		t.Fatalf("SaveJob: %v", err)
	}
	if threadID != "" {
		if err := repo.RecordThread(t.Context(), job.Fingerprint(), threadID); err != nil {
			t.Fatalf("RecordThread: %v", err)
		}
	}
	return job
}

func mustCountryLocation(t *testing.T, code string) domain.Location {
	t.Helper()
	country, err := domain.NewCountry(code)
	if err != nil {
		t.Fatalf("NewCountry(%q): %v", code, err)
	}
	return domain.CountryLocation(country)
}

func mustFixed(t *testing.T, amount int64, code string, period domain.Period) domain.Salary {
	t.Helper()
	cur, err := domain.NewCurrency(code)
	if err != nil {
		t.Fatalf("NewCurrency(%q): %v", code, err)
	}
	money, err := domain.NewMoney(amount, cur)
	if err != nil {
		t.Fatalf("NewMoney: %v", err)
	}
	salary, err := domain.NewFixedSalary(money, period)
	if err != nil {
		t.Fatalf("NewFixedSalary: %v", err)
	}
	return salary
}

func slashSearchInteractionEvent(
	t *testing.T,
	root string,
	sub string,
	clientLocale string,
	options []map[string]any,
) gateway.EventInteractionCreate {
	t.Helper()
	return slashSearchInteractionEventForUser(t, root, sub, clientLocale, "42", options)
}

func slashSearchInteractionEventForUser(
	t *testing.T,
	root string,
	sub string,
	clientLocale string,
	userID string,
	options []map[string]any,
) gateway.EventInteractionCreate {
	t.Helper()
	payload := map[string]any{
		"id":             fmt.Sprint(interactionID),
		"application_id": fmt.Sprint(applicationID),
		"type":           2,
		"token":          interactionTok,
		"version":        1,
		"guild_id":       "1",
		"channel_id":     "2",
		"locale":         clientLocale,
		"member": map[string]any{
			"user":        map[string]any{"id": userID, "username": "member", "discriminator": "0"},
			"roles":       []string{},
			"permissions": "0",
		},
		"data": map[string]any{
			"id":   "600",
			"name": root,
			"type": 1,
			"options": []map[string]any{{
				"type":    1,
				"name":    sub,
				"options": options,
			}},
		},
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("Marshal interaction: %v", err)
	}
	var event gateway.EventInteractionCreate
	if err := json.Unmarshal(raw, &event); err != nil {
		t.Fatalf("Unmarshal interaction: %v", err)
	}
	return event
}

func autocompleteSearchEvent(
	t *testing.T,
	root string,
	sub string,
	option string,
	query string,
	clientLocale string,
) gateway.EventInteractionCreate {
	t.Helper()
	payload := map[string]any{
		"id":             fmt.Sprint(interactionID),
		"application_id": fmt.Sprint(applicationID),
		"type":           4,
		"token":          interactionTok,
		"version":        1,
		"guild_id":       "1",
		"channel_id":     "2",
		"locale":         clientLocale,
		"member": map[string]any{
			"user":        map[string]any{"id": "42", "username": "member", "discriminator": "0"},
			"roles":       []string{},
			"permissions": "0",
		},
		"data": map[string]any{
			"id":   "600",
			"name": root,
			"type": 1,
			"options": []map[string]any{{
				"type": 1,
				"name": sub,
				"options": []map[string]any{{
					"type":    3,
					"name":    option,
					"value":   query,
					"focused": true,
				}},
			}},
		},
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("Marshal autocomplete: %v", err)
	}
	var event gateway.EventInteractionCreate
	if err := json.Unmarshal(raw, &event); err != nil {
		t.Fatalf("Unmarshal autocomplete: %v", err)
	}
	return event
}

func registeredSearchCommand(t *testing.T, h *searchHarness, rootName string) (disgo.SlashCommandCreate, disgo.ApplicationCommandOptionSubCommand) {
	t.Helper()
	for _, create := range h.registrar.sent {
		slash, ok := create.(disgo.SlashCommandCreate)
		if !ok || slash.Name != rootName {
			continue
		}
		if len(slash.Options) != 1 {
			t.Fatalf("%s subcommands = %d, want 1", rootName, len(slash.Options))
		}
		sub, ok := slash.Options[0].(disgo.ApplicationCommandOptionSubCommand)
		if !ok {
			t.Fatalf("%s option = %T, want subcommand", rootName, slash.Options[0])
		}
		return slash, sub
	}
	t.Fatalf("command %q not found in %+v", rootName, h.registrar.sent)
	return disgo.SlashCommandCreate{}, disgo.ApplicationCommandOptionSubCommand{}
}

func optionChoiceValues(choices []disgo.ApplicationCommandOptionChoiceString) ([]string, []string) {
	names := make([]string, len(choices))
	values := make([]string, len(choices))
	for i, c := range choices {
		names[i] = c.Name
		values[i] = c.Value
	}
	return names, values
}

func commandCharacterCount(slash disgo.SlashCommandCreate) int {
	total := utf8.RuneCountInString(slash.Name) + utf8.RuneCountInString(slash.Description)
	for _, opt := range slash.Options {
		sub, ok := opt.(disgo.ApplicationCommandOptionSubCommand)
		if !ok {
			continue
		}
		total += utf8.RuneCountInString(sub.Name) + utf8.RuneCountInString(sub.Description)
		for _, inner := range sub.Options {
			total += utf8.RuneCountInString(inner.OptionName()) + utf8.RuneCountInString(inner.OptionDescription())
			if str, ok := inner.(disgo.ApplicationCommandOptionString); ok {
				for _, choice := range str.Choices {
					total += utf8.RuneCountInString(choice.Name) + utf8.RuneCountInString(choice.Value)
				}
			}
		}
	}
	return total
}

func TestSearchCommandRequiresUseCaseClockAndCompleteBundles(t *testing.T) {
	useCase := app.NewSearchJobs(testkit.NewFakeRepository())
	clock := testkit.NewFakeClock(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC))
	all := bundles(t)

	if cmd, err := adapter.NewSearchCommand(nil, clock, all); err == nil {
		t.Fatalf("NewSearchCommand(nil useCase) = %+v, want error", cmd)
	}
	if cmd, err := adapter.NewSearchCommand(useCase, nil, all); err == nil {
		t.Fatalf("NewSearchCommand(nil clock) = %+v, want error", cmd)
	}
	if cmd, err := adapter.NewSearchCommand(useCase, clock, nil); err == nil {
		t.Fatalf("NewSearchCommand(empty bundles) = %+v, want error", cmd)
	}
	for _, key := range append(app.SearchMessageKeys(), adapter.MessageSearchInvalidOption, adapter.MessageSearchMissingOption, adapter.MessageSearchCooldown) {
		t.Run("missing "+key, func(t *testing.T) {
			incomplete := bundles(t)
			delete(incomplete[app.LocalePortuguese], key)
			if cmd, err := adapter.NewSearchCommand(useCase, clock, incomplete); !errors.Is(err, app.ErrMissingMessage) {
				t.Fatalf("NewSearchCommand = %+v, %v; want ErrMissingMessage", cmd, err)
			}
		})
	}
	noOptionPlaceholder := bundles(t)
	noOptionPlaceholder[app.LocaleEnglish][adapter.MessageSearchMissingOption] = "Missing option."
	if cmd, err := adapter.NewSearchCommand(useCase, clock, noOptionPlaceholder); err == nil {
		t.Fatalf("NewSearchCommand without {option} = %+v, want error", cmd)
	}
	noSecondsPlaceholder := bundles(t)
	noSecondsPlaceholder[app.LocalePortuguese][adapter.MessageSearchCooldown] = "Aguarde antes de buscar."
	if cmd, err := adapter.NewSearchCommand(useCase, clock, noSecondsPlaceholder); err == nil {
		t.Fatalf("NewSearchCommand without {seconds} = %+v, want error", cmd)
	}
}

func TestSearchCommandDeclaresOptionsCatalogChoicesAndAutocompleteInRecordedLocale(t *testing.T) {
	for _, tc := range []struct {
		locale string
		root   string
		sub    string
	}{
		{app.LocaleEnglish, "jobs", "search"},
		{app.LocalePortuguese, "vagas", "buscar"},
	} {
		t.Run(tc.locale, func(t *testing.T) {
			h := newSearchHarness(t, tc.locale)
			if err := h.commands.Register(t.Context(), tc.locale, "1"); err != nil {
				t.Fatalf("Register: %v", err)
			}

			slash, sub := registeredSearchCommand(t, h, tc.root)
			if !slash.DefaultMemberPermissions.IsZero() {
				t.Fatalf("DefaultMemberPermissions = %v, want zero for public command", slash.DefaultMemberPermissions)
			}
			if slash.NameLocalizations != nil || slash.DescriptionLocalizations != nil {
				t.Fatalf("root sets localizations")
			}
			bundle := h.bundles[tc.locale]
			if slash.Description != bundle["command.description.jobs"] {
				t.Fatalf("root description = %q, want %q", slash.Description, bundle["command.description.jobs"])
			}
			if sub.Name != tc.sub || sub.Description != bundle["command.description.jobs.search"] {
				t.Fatalf("subcommand = (%q, %q), want (%q, %q)", sub.Name, sub.Description, tc.sub, bundle["command.description.jobs.search"])
			}
			if len(sub.Options) != 11 || len(sub.Options) > 25 {
				t.Fatalf("options count = %d, want 11 (<= 25)", len(sub.Options))
			}
			if chars := commandCharacterCount(slash); chars > 8000 {
				t.Fatalf("character count = %d, want <= 8000", chars)
			}

			byName := map[string]disgo.ApplicationCommandOption{}
			for _, opt := range sub.Options {
				byName[opt.OptionName()] = opt
			}
			canonical := []string{
				adapter.SearchOptionArea, adapter.SearchOptionLevel, adapter.SearchOptionWorkModel,
				adapter.SearchOptionContract, adapter.SearchOptionLanguage, adapter.SearchOptionCurrency,
				adapter.SearchOptionCountry, adapter.SearchOptionMinSalary, adapter.SearchOptionPeriod,
				adapter.SearchOptionKeyword, adapter.SearchOptionPage,
			}
			for _, canon := range canonical {
				optName := bundle["command.name.jobs.search."+canon]
				optDesc := bundle["command.description.jobs.search."+canon]
				opt, ok := byName[optName]
				if !ok {
					t.Fatalf("missing option %q (%s)", optName, canon)
				}
				if opt.OptionDescription() != optDesc {
					t.Fatalf("option %q description = %q, want %q", optName, opt.OptionDescription(), optDesc)
				}
			}

			checkChoices := func(canon string, want []string) {
				t.Helper()
				optName := bundle["command.name.jobs.search."+canon]
				strOpt, ok := byName[optName].(disgo.ApplicationCommandOptionString)
				if !ok {
					t.Fatalf("%s is %T, want ApplicationCommandOptionString", optName, byName[optName])
				}
				if strOpt.Autocomplete || strOpt.Required {
					t.Fatalf("%s autocomplete=%v required=%v, want false", optName, strOpt.Autocomplete, strOpt.Required)
				}
				if len(strOpt.Choices) > 25 {
					t.Fatalf("%s choices = %d, want <= 25", optName, len(strOpt.Choices))
				}
				names, values := optionChoiceValues(strOpt.Choices)
				if !slices.Equal(values, want) {
					t.Fatalf("%s choice values = %v, want %v", optName, values, want)
				}
				for i, value := range want {
					wantName := bundle["command.choice.jobs.search."+canon+"."+value]
					if names[i] != wantName {
						t.Fatalf("%s choice %s name = %q, want %q", optName, value, names[i], wantName)
					}
				}
			}

			areas := make([]string, len(domain.Areas()))
			for i, v := range domain.Areas() {
				areas[i] = string(v)
			}
			levels := make([]string, len(domain.Levels()))
			for i, v := range domain.Levels() {
				levels[i] = string(v)
			}
			models := make([]string, len(domain.WorkModels()))
			for i, v := range domain.WorkModels() {
				models[i] = string(v)
			}
			contracts := make([]string, len(domain.ContractTypes()))
			for i, v := range domain.ContractTypes() {
				contracts[i] = string(v)
			}
			periods := make([]string, len(domain.Periods()))
			for i, v := range domain.Periods() {
				periods[i] = string(v)
			}

			checkChoices(adapter.SearchOptionArea, areas)
			checkChoices(adapter.SearchOptionLevel, levels)
			checkChoices(adapter.SearchOptionWorkModel, models)
			checkChoices(adapter.SearchOptionContract, contracts)
			checkChoices(adapter.SearchOptionPeriod, periods)

			langOpt, ok := byName[bundle["command.name.jobs.search.language"]].(disgo.ApplicationCommandOptionString)
			if !ok || !langOpt.Autocomplete || len(langOpt.Choices) != 0 {
				t.Fatalf("language option = %#v, want string with autocomplete and no static choices", byName[bundle["command.name.jobs.search.language"]])
			}
			for _, plain := range []string{adapter.SearchOptionCurrency, adapter.SearchOptionCountry, adapter.SearchOptionKeyword} {
				strOpt, ok := byName[bundle["command.name.jobs.search."+plain]].(disgo.ApplicationCommandOptionString)
				if !ok || strOpt.Autocomplete || len(strOpt.Choices) != 0 {
					t.Fatalf("%s option = %#v, want plain string option", plain, strOpt)
				}
			}
			for _, intCanon := range []string{adapter.SearchOptionMinSalary, adapter.SearchOptionPage} {
				intOpt, ok := byName[bundle["command.name.jobs.search."+intCanon]].(disgo.ApplicationCommandOptionInt)
				if !ok || intOpt.MinValue == nil || *intOpt.MinValue != 1 {
					t.Fatalf("%s option = %#v, want int option with MinValue 1", intCanon, byName[bundle["command.name.jobs.search."+intCanon]])
				}
			}
		})
	}
}

func TestSearchCommandWithTwoFiltersShowsOnlyMatchingJobsEphemerally(t *testing.T) {
	h := newSearchHarness(t, app.LocaleEnglish)
	published := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	br := mustCountryLocation(t, "BR")
	searchJobSeed(t, h.repo, "1001", "Senior Go Backend", "Acme", "Payments",
		domain.AreaBackend, domain.LevelSenior, domain.WorkModelRemote, domain.ContractEmployee,
		domain.RemoteLocation(domain.WorldwideScope()), mustFixed(t, 1000000, "BRL", domain.PeriodMonth),
		[]domain.ProgrammingLanguage{domain.LanguageGo}, published)
	searchJobSeed(t, h.repo, "1002", "Junior Go Backend", "Acme", "Payments",
		domain.AreaBackend, domain.LevelJunior, domain.WorkModelOnsite, domain.ContractEmployee, br,
		mustFixed(t, 500000, "BRL", domain.PeriodMonth),
		[]domain.ProgrammingLanguage{domain.LanguageGo}, published)
	searchJobSeed(t, h.repo, "1003", "Senior Frontend", "Beta", "UI",
		domain.AreaFrontend, domain.LevelSenior, domain.WorkModelRemote, domain.ContractEmployee,
		domain.RemoteLocation(domain.WorldwideScope()), domain.Salary{},
		[]domain.ProgrammingLanguage{domain.LanguageTypeScript}, published)
	gone := searchJobSeed(t, h.repo, "1004", "Gone Senior Backend", "Gamma", "Gone",
		domain.AreaBackend, domain.LevelSenior, domain.WorkModelRemote, domain.ContractEmployee,
		domain.RemoteLocation(domain.WorldwideScope()), domain.Salary{},
		[]domain.ProgrammingLanguage{domain.LanguageGo}, published)
	if err := h.repo.MarkGone(t.Context(), gone.Fingerprint(), published.Add(time.Hour)); err != nil {
		t.Fatalf("MarkGone: %v", err)
	}
	searchJobSeed(t, h.repo, "", "Pending Senior Backend", "Delta", "Pending",
		domain.AreaBackend, domain.LevelSenior, domain.WorkModelRemote, domain.ContractEmployee,
		domain.RemoteLocation(domain.WorldwideScope()), domain.Salary{},
		[]domain.ProgrammingLanguage{domain.LanguageGo}, published)

	event := slashSearchInteractionEvent(t, "jobs", "search", "pt-BR", []map[string]any{
		{"type": 3, "name": "area", "value": "backend"},
		{"type": 3, "name": "level", "value": "senior"},
	})
	call, ok := adapter.CallFromEvent(event)
	if !ok {
		t.Fatal("CallFromEvent = false, want true for /jobs search")
	}
	if err := h.commands.Handle(t.Context(), call); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	reply := h.recorder.replyText(t)
	want := "1. <#1001> · BRL 10000.00 / month\nPage 1 of 1 · total: 1"
	if reply != want {
		t.Fatalf("reply = %q, want %q", reply, want)
	}
	if flags := h.recorder.replies()[0]["data"].(map[string]any)["flags"]; flags != float64(64) {
		t.Fatalf("flags = %v, want ephemeral (64)", flags)
	}
}

func TestSearchCommandConvertsWholeSalaryToMinorUnitsAndDefaultsPeriodToMonth(t *testing.T) {
	cases := []struct {
		name       string
		options    []map[string]any
		wantAmount int64
		wantCur    string
		wantPeriod domain.Period
	}{
		{
			name: "BRL without period defaults to month and multiplies by 100",
			options: []map[string]any{
				{"type": 4, "name": "minimum_salary", "value": 10000},
				{"type": 3, "name": "currency", "value": "BRL"},
			},
			wantAmount: 1000000,
			wantCur:    "BRL",
			wantPeriod: domain.PeriodMonth,
		},
		{
			name: "zero-decimal currency JPY is not multiplied",
			options: []map[string]any{
				{"type": 4, "name": "minimum_salary", "value": 10000},
				{"type": 3, "name": "currency", "value": "JPY"},
			},
			wantAmount: 10000,
			wantCur:    "JPY",
			wantPeriod: domain.PeriodMonth,
		},
		{
			name: "three-decimal currency KWD multiplies by 1000 and keeps explicit period",
			options: []map[string]any{
				{"type": 4, "name": "minimum_salary", "value": 1000},
				{"type": 3, "name": "currency", "value": "KWD"},
				{"type": 3, "name": "period", "value": "year"},
			},
			wantAmount: 1000000,
			wantCur:    "KWD",
			wantPeriod: domain.PeriodYear,
		},
		{
			name: "lowercase currency normalizes and keeps hour period",
			options: []map[string]any{
				{"type": 4, "name": "minimum_salary", "value": 50},
				{"type": 3, "name": "currency", "value": "usd"},
				{"type": 3, "name": "period", "value": "hour"},
			},
			wantAmount: 5000,
			wantCur:    "USD",
			wantPeriod: domain.PeriodHour,
		},
		{
			name: "currency alone does not force period",
			options: []map[string]any{
				{"type": 3, "name": "currency", "value": "USD"},
			},
			wantAmount: 0,
			wantCur:    "USD",
			wantPeriod: "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newSearchHarness(t, app.LocaleEnglish)
			event := slashSearchInteractionEvent(t, "jobs", "search", "en-US", tc.options)
			call, ok := adapter.CallFromEvent(event)
			if !ok {
				t.Fatal("CallFromEvent = false")
			}

			if err := h.commands.Handle(t.Context(), call); err != nil {
				t.Fatalf("Handle: %v", err)
			}

			if len(h.spy.queries) != 1 {
				t.Fatalf("queries = %d, want 1", len(h.spy.queries))
			}
			got := h.spy.queries[0]
			if got.MinSalary != tc.wantAmount || got.Currency.Code() != tc.wantCur || got.Period != tc.wantPeriod || got.Page != 1 {
				t.Fatalf("query = %+v, want MinSalary=%d Currency=%s Period=%s Page=1",
					got, tc.wantAmount, tc.wantCur, tc.wantPeriod)
			}
		})
	}
}

func TestSearchCommandRejectsInvalidInputsNamingOptionAndRunningNoSearch(t *testing.T) {
	cases := []struct {
		name     string
		locale   string
		canonOpt string
		replyKey string
		options  map[string]string
	}{
		{
			name:     "minimum salary without currency in en",
			locale:   app.LocaleEnglish,
			canonOpt: adapter.SearchOptionCurrency,
			replyKey: adapter.MessageSearchMissingOption,
			options:  map[string]string{"minimum_salary": "10000"},
		},
		{
			name:     "minimum salary without currency in pt-BR",
			locale:   app.LocalePortuguese,
			canonOpt: adapter.SearchOptionCurrency,
			replyKey: adapter.MessageSearchMissingOption,
			options:  map[string]string{"salario_minimo": "10000"},
		},
		{
			name:     "unknown currency in en",
			locale:   app.LocaleEnglish,
			canonOpt: adapter.SearchOptionCurrency,
			replyKey: adapter.MessageSearchInvalidOption,
			options:  map[string]string{"currency": "ZZZ"},
		},
		{
			name:     "unknown currency in pt-BR",
			locale:   app.LocalePortuguese,
			canonOpt: adapter.SearchOptionCurrency,
			replyKey: adapter.MessageSearchInvalidOption,
			options:  map[string]string{"moeda": "ZZZ"},
		},
		{
			name:     "unknown country in pt-BR",
			locale:   app.LocalePortuguese,
			canonOpt: adapter.SearchOptionCountry,
			replyKey: adapter.MessageSearchInvalidOption,
			options:  map[string]string{"pais": "XX"},
		},
		{
			name:     "unknown language in en",
			locale:   app.LocaleEnglish,
			canonOpt: adapter.SearchOptionLanguage,
			replyKey: adapter.MessageSearchInvalidOption,
			options:  map[string]string{"language": "Pascal"},
		},
		{
			name:     "negative minimum salary",
			locale:   app.LocaleEnglish,
			canonOpt: adapter.SearchOptionMinSalary,
			replyKey: adapter.MessageSearchInvalidOption,
			options:  map[string]string{"minimum_salary": "-5", "currency": "BRL"},
		},
		{
			name:     "zero minimum salary",
			locale:   app.LocaleEnglish,
			canonOpt: adapter.SearchOptionMinSalary,
			replyKey: adapter.MessageSearchInvalidOption,
			options:  map[string]string{"minimum_salary": "0", "currency": "BRL"},
		},
		{
			name:     "overflow minimum salary",
			locale:   app.LocaleEnglish,
			canonOpt: adapter.SearchOptionMinSalary,
			replyKey: adapter.MessageSearchInvalidOption,
			options:  map[string]string{"minimum_salary": "9223372036854775807", "currency": "BRL"},
		},
		{
			name:     "non-positive page in pt-BR",
			locale:   app.LocalePortuguese,
			canonOpt: adapter.SearchOptionPage,
			replyKey: adapter.MessageSearchInvalidOption,
			options:  map[string]string{"pagina": "0"},
		},
		{
			name:     "unknown area",
			locale:   app.LocaleEnglish,
			canonOpt: adapter.SearchOptionArea,
			replyKey: adapter.MessageSearchInvalidOption,
			options:  map[string]string{"area": "unknown"},
		},
		{
			name:     "unknown level",
			locale:   app.LocalePortuguese,
			canonOpt: adapter.SearchOptionLevel,
			replyKey: adapter.MessageSearchInvalidOption,
			options:  map[string]string{"nivel": "unknown"},
		},
		{
			name:     "unknown work model",
			locale:   app.LocalePortuguese,
			canonOpt: adapter.SearchOptionWorkModel,
			replyKey: adapter.MessageSearchInvalidOption,
			options:  map[string]string{"modelo_trabalho": "unknown"},
		},
		{
			name:     "unknown contract",
			locale:   app.LocalePortuguese,
			canonOpt: adapter.SearchOptionContract,
			replyKey: adapter.MessageSearchInvalidOption,
			options:  map[string]string{"contrato": "unknown"},
		},
		{
			name:     "unknown period",
			locale:   app.LocalePortuguese,
			canonOpt: adapter.SearchOptionPeriod,
			replyKey: adapter.MessageSearchInvalidOption,
			options:  map[string]string{"periodo": "week"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newSearchHarness(t, tc.locale)
			bundle := h.bundles[tc.locale]
			call := adapter.Call{
				InteractionID: interactionID,
				Token:         interactionTok,
				Root:          bundle["command.name.jobs"],
				Subcommand:    bundle["command.name.jobs.search"],
				Options:       tc.options,
			}

			if err := h.commands.Handle(t.Context(), call); err != nil {
				t.Fatalf("Handle: %v", err)
			}

			if len(h.spy.queries) != 0 {
				t.Fatalf("search ran %d times on invalid input, want 0", len(h.spy.queries))
			}
			optName := bundle["command.name.jobs.search."+tc.canonOpt]
			want := strings.ReplaceAll(bundle[tc.replyKey], "{option}", optName)
			if got := h.recorder.replyText(t); got != want {
				t.Fatalf("reply = %q, want %q", got, want)
			}
			if flags := h.recorder.replies()[0]["data"].(map[string]any)["flags"]; flags != float64(64) {
				t.Fatalf("flags = %v, want ephemeral (64)", flags)
			}
		})
	}
}

func TestSearchCommandParsesLanguageAliasesCountryKeywordAndPagination(t *testing.T) {
	h := newSearchHarness(t, app.LocaleEnglish)
	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	br := mustCountryLocation(t, "BR")
	for i := range 12 {
		searchJobSeed(t, h.repo, fmt.Sprintf("%d", 2000+i),
			fmt.Sprintf("Go Engineer %02d", i), "S"+string(rune(0xe3))+"o Paulo Tech", "Backend API",
			domain.AreaBackend, domain.LevelSenior, domain.WorkModelHybrid, domain.ContractContractor,
			br, domain.Salary{}, []domain.ProgrammingLanguage{domain.LanguageGo}, base.Add(time.Duration(i)*time.Hour))
	}

	event := slashSearchInteractionEvent(t, "jobs", "search", "en-US", []map[string]any{
		{"type": 3, "name": "work_model", "value": "hybrid"},
		{"type": 3, "name": "contract", "value": "contractor"},
		{"type": 3, "name": "language", "value": "golang"},
		{"type": 3, "name": "country", "value": "br"},
		{"type": 3, "name": "keyword", "value": "sao paulo"},
		{"type": 4, "name": "page", "value": 2},
	})
	call, ok := adapter.CallFromEvent(event)
	if !ok {
		t.Fatal("CallFromEvent = false")
	}
	if err := h.commands.Handle(t.Context(), call); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	got := h.recorder.replyText(t)
	want := "11. <#2001> · Not informed\n12. <#2000> · Not informed\nPage 2 of 2 · total: 12"
	if got != want {
		t.Fatalf("reply = %q, want %q", got, want)
	}
}

func TestSearchCommandLanguageAutocompleteSuggestsLanguages(t *testing.T) {
	cases := []struct {
		name         string
		locale       string
		root         string
		sub          string
		option       string
		clientLocale string
		query        string
		want         []string
	}{
		{
			name:   "empty query returns all 15 in policy order",
			locale: app.LocaleEnglish, root: "jobs", sub: "search", option: "language", clientLocale: "pt-BR",
			query: "",
			want: []string{
				"SQL", "Rust", "C", "C++", "C#", "Java", "Kotlin", "Go",
				"Elixir", "Lua", "Python", "TypeScript", "JavaScript", "PHP", "Ruby",
			},
		},
		{
			name:   "prefix go in pt-BR",
			locale: app.LocalePortuguese, root: "vagas", sub: "buscar", option: "linguagem", clientLocale: "en-US",
			query: "go",
			want:  []string{"Go"},
		},
		{
			name:   "prefix java",
			locale: app.LocaleEnglish, root: "jobs", sub: "search", option: "language", clientLocale: "en-US",
			query: "JAVA",
			want:  []string{"Java", "JavaScript"},
		},
		{
			name:   "prefix c puts C family before contains matches",
			locale: app.LocaleEnglish, root: "jobs", sub: "search", option: "language", clientLocale: "en-US",
			query: "c",
			want:  []string{"C", "C++", "C#", "TypeScript", "JavaScript"},
		},
		{
			name:   "substring script",
			locale: app.LocaleEnglish, root: "jobs", sub: "search", option: "language", clientLocale: "en-US",
			query: "script",
			want:  []string{"TypeScript", "JavaScript"},
		},
		{
			name:   "alias ts",
			locale: app.LocaleEnglish, root: "jobs", sub: "search", option: "language", clientLocale: "en-US",
			query: "ts",
			want:  []string{"TypeScript"},
		},
		{
			name:   "alias golang",
			locale: app.LocalePortuguese, root: "vagas", sub: "buscar", option: "linguagem", clientLocale: "en-US",
			query: "golang",
			want:  []string{"Go"},
		},
		{
			name:   "no match returns empty list",
			locale: app.LocaleEnglish, root: "jobs", sub: "search", option: "language", clientLocale: "en-US",
			query: "pascal",
			want:  []string{},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newSearchHarness(t, tc.locale)
			event := autocompleteSearchEvent(t, tc.root, tc.sub, tc.option, tc.query, tc.clientLocale)
			auto, ok := adapter.AutocompleteFromEvent(event)
			if !ok {
				t.Fatal("AutocompleteFromEvent = false, want true")
			}

			if err := h.commands.HandleAutocomplete(t.Context(), auto); err != nil {
				t.Fatalf("HandleAutocomplete: %v", err)
			}

			replies := h.recorder.replies()
			if len(replies) != 1 || replies[0]["type"] != float64(8) {
				t.Fatalf("callbacks = %v, want one autocomplete result (type 8)", replies)
			}
			data, ok := replies[0]["data"].(map[string]any)
			if !ok {
				t.Fatalf("reply data = %v", replies[0])
			}
			rawChoices, ok := data["choices"].([]any)
			if !ok {
				t.Fatalf("choices = %T (%v), want JSON array", data["choices"], data["choices"])
			}
			got := make([]string, len(rawChoices))
			for i, item := range rawChoices {
				m := item.(map[string]any)
				if m["name"] != m["value"] {
					t.Fatalf("choice %v name != value", m)
				}
				got[i] = m["value"].(string)
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("choices = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSearchCommandUsesRecordedLocaleAndRejectsOldLocaleName(t *testing.T) {
	h := newSearchHarness(t, app.LocalePortuguese)
	event := slashSearchInteractionEvent(t, "vagas", "buscar", "en-US", nil)
	call, ok := adapter.CallFromEvent(event)
	if !ok {
		t.Fatal("CallFromEvent(/vagas buscar) = false")
	}
	if err := h.commands.Handle(t.Context(), call); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if got := h.recorder.replyText(t); got != h.bundles[app.LocalePortuguese][app.MessageSearchNone] {
		t.Fatalf("reply = %q, want %q", got, h.bundles[app.LocalePortuguese][app.MessageSearchNone])
	}

	hOld := newSearchHarness(t, app.LocalePortuguese)
	oldCall, ok := adapter.CallFromEvent(slashSearchInteractionEvent(t, "jobs", "search", "en-US", nil))
	if !ok {
		t.Fatal("CallFromEvent(/jobs search) = false")
	}
	if err := hOld.commands.Handle(t.Context(), oldCall); err != nil {
		t.Fatalf("Handle old locale: %v", err)
	}
	if got := hOld.recorder.replyText(t); got != hOld.bundles[app.LocalePortuguese][adapter.MessageUnknown] {
		t.Fatalf("old locale reply = %q, want command.unknown in pt-BR", got)
	}
}

func TestSearchCommandReturnsRepositoryErrorAndRepliesFailed(t *testing.T) {
	h := newSearchHarness(t, app.LocalePortuguese)
	boom := errors.New("database down")
	h.spy.err = boom

	event := slashSearchInteractionEvent(t, "vagas", "buscar", "en-US", nil)
	call, ok := adapter.CallFromEvent(event)
	if !ok {
		t.Fatal("CallFromEvent = false")
	}

	err := h.commands.Handle(t.Context(), call)

	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	if got := h.recorder.deferredReply(t, 0); got != h.bundles[app.LocalePortuguese][adapter.MessageFailed] {
		t.Fatalf("reply = %q, want command.failed in pt-BR", got)
	}

	secondCall, ok := adapter.CallFromEvent(slashSearchInteractionEvent(t, "vagas", "buscar", "en-US", nil))
	if !ok {
		t.Fatal("CallFromEvent second = false")
	}
	if err := h.commands.Handle(t.Context(), secondCall); err != nil {
		t.Fatalf("second Handle inside cooldown after failure: %v", err)
	}
	if len(h.spy.queries) != 1 {
		t.Fatalf("queries = %d, want 1", len(h.spy.queries))
	}
	if got := h.recorder.deferredReply(t, 1); got != "Aguarde 5s antes de buscar de novo." {
		t.Fatalf("second reply = %q, want localized cooldown message", got)
	}
}

func TestSearchCommandEnforcesCooldownInRecordedLocaleAndFormatsSeconds(t *testing.T) {
	cases := []struct {
		name         string
		locale       string
		root         string
		sub          string
		clientLocale string
		advance      time.Duration
		wantCooldown string
	}{
		{
			name:         "english server ignores pt-BR client and rounds up seconds",
			locale:       app.LocaleEnglish,
			root:         "jobs",
			sub:          "search",
			clientLocale: "pt-BR",
			advance:      2100 * time.Millisecond,
			wantCooldown: "Wait 3s before searching again.",
		},
		{
			name:         "portuguese server ignores en-US client and rounds up seconds",
			locale:       app.LocalePortuguese,
			root:         "vagas",
			sub:          "buscar",
			clientLocale: "en-US",
			advance:      2100 * time.Millisecond,
			wantCooldown: "Aguarde 3s antes de buscar de novo.",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newSearchHarness(t, tc.locale)
			first, ok := adapter.CallFromEvent(slashSearchInteractionEventForUser(t, tc.root, tc.sub, tc.clientLocale, "42", nil))
			if !ok {
				t.Fatal("CallFromEvent first = false")
			}
			if err := h.commands.Handle(t.Context(), first); err != nil {
				t.Fatalf("first Handle: %v", err)
			}

			h.clock.Advance(tc.advance)
			second, ok := adapter.CallFromEvent(slashSearchInteractionEventForUser(t, tc.root, tc.sub, tc.clientLocale, "42", nil))
			if !ok {
				t.Fatal("CallFromEvent second = false")
			}
			if err := h.commands.Handle(t.Context(), second); err != nil {
				t.Fatalf("second Handle: %v", err)
			}

			if len(h.spy.queries) != 1 {
				t.Fatalf("queries = %d, want 1", len(h.spy.queries))
			}
			if got := h.recorder.deferredReply(t, 1); got != tc.wantCooldown {
				t.Fatalf("reply = %q, want %q", got, tc.wantCooldown)
			}
		})
	}
}

func TestSearchCommandAllowsSearchAfterClockAdvancesPastCooldown(t *testing.T) {
	h := newSearchHarness(t, app.LocaleEnglish)
	searchJobSeed(t, h.repo, "1001", "Senior Go", "Acme", "",
		domain.AreaBackend, domain.LevelSenior, domain.WorkModelRemote, domain.ContractEmployee,
		domain.RemoteLocation(domain.WorldwideScope()), domain.Salary{},
		[]domain.ProgrammingLanguage{domain.LanguageGo}, time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))

	first, ok := adapter.CallFromEvent(slashSearchInteractionEventForUser(t, "jobs", "search", "en-US", "42", nil))
	if !ok {
		t.Fatal("CallFromEvent first = false")
	}
	if err := h.commands.Handle(t.Context(), first); err != nil {
		t.Fatalf("first Handle: %v", err)
	}

	h.clock.Advance(4 * time.Second)
	blocked, ok := adapter.CallFromEvent(slashSearchInteractionEventForUser(t, "jobs", "search", "en-US", "42", nil))
	if !ok {
		t.Fatal("CallFromEvent blocked = false")
	}
	if err := h.commands.Handle(t.Context(), blocked); err != nil {
		t.Fatalf("blocked Handle: %v", err)
	}
	if got := h.recorder.deferredReply(t, 1); got != "Wait 1s before searching again." {
		t.Fatalf("blocked reply = %q, want 1s cooldown", got)
	}

	h.clock.Advance(time.Second + time.Millisecond)
	allowed, ok := adapter.CallFromEvent(slashSearchInteractionEventForUser(t, "jobs", "search", "en-US", "42", nil))
	if !ok {
		t.Fatal("CallFromEvent allowed = false")
	}
	if err := h.commands.Handle(t.Context(), allowed); err != nil {
		t.Fatalf("allowed Handle: %v", err)
	}

	if len(h.spy.queries) != 2 {
		t.Fatalf("queries = %d, want 2", len(h.spy.queries))
	}
	if got := h.recorder.deferredReply(t, 2); !strings.Contains(got, "<#1001>") {
		t.Fatalf("reply = %q, want search result after cooldown", got)
	}
}

func TestSearchCommandCooldownIsolatesDifferentMembers(t *testing.T) {
	h := newSearchHarness(t, app.LocaleEnglish)
	callOne, ok := adapter.CallFromEvent(slashSearchInteractionEventForUser(t, "jobs", "search", "en-US", "42", nil))
	if !ok {
		t.Fatal("CallFromEvent user 42 = false")
	}
	callTwo, ok := adapter.CallFromEvent(slashSearchInteractionEventForUser(t, "jobs", "search", "en-US", "99", nil))
	if !ok {
		t.Fatal("CallFromEvent user 99 = false")
	}

	if err := h.commands.Handle(t.Context(), callOne); err != nil {
		t.Fatalf("user 42 Handle: %v", err)
	}
	if err := h.commands.Handle(t.Context(), callTwo); err != nil {
		t.Fatalf("user 99 Handle: %v", err)
	}

	if len(h.spy.queries) != 2 {
		t.Fatalf("queries = %d, want 2", len(h.spy.queries))
	}
	if got := h.recorder.deferredReply(t, 1); got != h.bundles[app.LocaleEnglish][app.MessageSearchNone] {
		t.Fatalf("user 99 reply = %q, want search.none", got)
	}
}

func TestSearchCommandInvalidQueryDoesNotTakeCooldown(t *testing.T) {
	cases := []struct {
		name    string
		options []map[string]any
	}{
		{
			name: "missing currency fails query validation",
			options: []map[string]any{
				{"type": 4, "name": "minimum_salary", "value": 10000},
			},
		},
		{
			name: "unknown language fails query validation",
			options: []map[string]any{
				{"type": 3, "name": "language", "value": "Pascal"},
			},
		},
		{
			name: "unknown currency fails option parsing",
			options: []map[string]any{
				{"type": 3, "name": "currency", "value": "ZZZ"},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newSearchHarness(t, app.LocaleEnglish)
			invalid, ok := adapter.CallFromEvent(slashSearchInteractionEventForUser(t, "jobs", "search", "en-US", "42", tc.options))
			if !ok {
				t.Fatal("CallFromEvent invalid = false")
			}
			if err := h.commands.Handle(t.Context(), invalid); err != nil {
				t.Fatalf("invalid Handle: %v", err)
			}
			if len(h.spy.queries) != 0 {
				t.Fatalf("queries after invalid = %d, want 0", len(h.spy.queries))
			}

			valid, ok := adapter.CallFromEvent(slashSearchInteractionEventForUser(t, "jobs", "search", "en-US", "42", nil))
			if !ok {
				t.Fatal("CallFromEvent valid = false")
			}
			if err := h.commands.Handle(t.Context(), valid); err != nil {
				t.Fatalf("valid Handle: %v", err)
			}
			if len(h.spy.queries) != 1 {
				t.Fatalf("queries after valid = %d, want 1", len(h.spy.queries))
			}
			if got := h.recorder.deferredReply(t, 1); got != h.bundles[app.LocaleEnglish][app.MessageSearchNone] {
				t.Fatalf("valid reply = %q, want search.none", got)
			}

			h.clock.Advance(time.Second)
			invalidInsideCooldown, ok := adapter.CallFromEvent(slashSearchInteractionEventForUser(t, "jobs", "search", "en-US", "42", tc.options))
			if !ok {
				t.Fatal("CallFromEvent invalid inside cooldown = false")
			}
			if err := h.commands.Handle(t.Context(), invalidInsideCooldown); err != nil {
				t.Fatalf("invalid inside cooldown Handle: %v", err)
			}
			if got := h.recorder.deferredReply(t, 2); got == "Wait 4s before searching again." {
				t.Fatalf("invalid inside cooldown got cooldown reply %q", got)
			}

			h.clock.Advance(4 * time.Second)
			afterCooldown, ok := adapter.CallFromEvent(slashSearchInteractionEventForUser(t, "jobs", "search", "en-US", "42", nil))
			if !ok {
				t.Fatal("CallFromEvent after cooldown = false")
			}
			if err := h.commands.Handle(t.Context(), afterCooldown); err != nil {
				t.Fatalf("after cooldown Handle: %v", err)
			}
			if len(h.spy.queries) != 2 {
				t.Fatalf("queries after cooldown = %d, want 2", len(h.spy.queries))
			}
		})
	}
}
