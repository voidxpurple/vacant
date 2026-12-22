package discord_test

import (
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/disgoorg/disgo/gateway"

	"vacant/internal/adapters/discord"
	"vacant/internal/adapters/locale"
	"vacant/internal/adapters/storage"
	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

const searchEndToEndGolden = "search_end_to_end"

type searchEndToEndHarness struct {
	bot      *discord.Bot
	repo     *storage.JobRepository
	clock    *testkit.FakeClock
	recorder *discordRecorder
	order    *orderLog
	gateway  *orderedGateway
	handler  gateway.EventHandlerFunc
	bundles  map[string]app.Messages
}

func newSearchEndToEndHarness(t *testing.T, serverLocale string) *searchEndToEndHarness {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "vacant.db")
	db, err := storage.Open(t.Context(), storage.DSN(dbPath))
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := db.Close(); closeErr != nil {
			t.Errorf("close database: %v", closeErr)
		}
	})

	records := storage.NewSetupRecords(db)
	record, err := app.NewSetupRecord("1", "1000", serverLocale)
	if err != nil {
		t.Fatalf("NewSetupRecord: %v", err)
	}
	if err := records.WriteSetup(t.Context(), record); err != nil {
		t.Fatalf("WriteSetup: %v", err)
	}

	clock := testkit.NewFakeClock(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC))
	repo := storage.NewJobRepository(db, clock)
	order := &orderLog{}
	h := &searchEndToEndHarness{
		repo:     repo,
		clock:    clock,
		recorder: &discordRecorder{t: t},
		order:    order,
		gateway:  &orderedGateway{order: order},
		bundles:  bundles(t),
	}

	emoji, err := locale.LoadTagEmoji()
	if err != nil {
		t.Fatalf("LoadTagEmoji: %v", err)
	}
	srv := testkit.NewServer(t, orderedRecorder{discordRecorder: h.recorder, order: order})
	create := func(_ string, handler gateway.EventHandlerFunc, _ gateway.CloseHandlerFunc, _ ...gateway.ConfigOpt) gateway.Gateway {
		h.handler = handler
		return h.gateway
	}
	bot, err := discord.NewBot(
		t.Context(),
		botConfig(),
		records,
		h.bundles,
		emoji,
		slog.New(slog.DiscardHandler),
		discord.WithRESTURL(srv.URL),
		discord.WithGateway(create),
		discord.WithSearchRepository(repo),
		discord.WithClock(clock),
	)
	if err != nil {
		t.Fatalf("NewBot: %v", err)
	}
	if err := bot.Start(t.Context()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	h.bot = bot
	return h
}

func (h *searchEndToEndHarness) dispatch(t *testing.T, event gateway.EventInteractionCreate, editIndex int) string {
	t.Helper()
	h.handler(h.gateway, gateway.EventTypeInteractionCreate, editIndex+1, event)
	h.bot.Close(t.Context())
	return h.recorder.deferredReply(t, editIndex)
}

type storedJobSeed struct {
	threadID  string
	gone      bool
	title     string
	company   string
	summary   string
	area      domain.Area
	level     domain.Level
	model     domain.WorkModel
	contract  domain.ContractType
	location  domain.Location
	salary    domain.Salary
	stack     []domain.ProgrammingLanguage
	published time.Time
}

func seedStoredJob(t *testing.T, repo *storage.JobRepository, spec storedJobSeed) {
	t.Helper()
	lang, err := domain.NewContentLanguage("en")
	if err != nil {
		t.Fatalf("NewContentLanguage: %v", err)
	}
	urlSuffix := spec.threadID
	if urlSuffix == "" {
		urlSuffix = "pending-" + spec.title
	}
	job, err := domain.NewJob(domain.JobCandidate{
		Title:          spec.title,
		Company:        spec.company,
		SourceName:     "fixture",
		SourceURL:      "https://jobs.example/e2e/" + urlSuffix,
		Summary:        spec.summary,
		ContractType:   spec.contract,
		WorkModel:      spec.model,
		Area:           spec.area,
		Level:          spec.level,
		Salary:         spec.salary,
		Location:       spec.location,
		Language:       lang,
		StackLanguages: spec.stack,
		PublishedAt:    spec.published,
	})
	if err != nil {
		t.Fatalf("NewJob(%s): %v", spec.title, err)
	}
	if err := repo.SaveJob(t.Context(), job); err != nil {
		t.Fatalf("SaveJob(%s): %v", spec.title, err)
	}
	if spec.threadID != "" {
		if err := repo.RecordThread(t.Context(), job.Fingerprint(), spec.threadID); err != nil {
			t.Fatalf("RecordThread(%s): %v", spec.threadID, err)
		}
	}
	if spec.gone {
		if err := repo.MarkGone(t.Context(), job.Fingerprint(), spec.published.Add(24*time.Hour)); err != nil {
			t.Fatalf("MarkGone(%s): %v", spec.threadID, err)
		}
	}
}

func mustRange(t *testing.T, low, high int64, code string, period domain.Period) domain.Salary {
	t.Helper()
	cur, err := domain.NewCurrency(code)
	if err != nil {
		t.Fatalf("NewCurrency(%q): %v", code, err)
	}
	lower, err := domain.NewMoney(low, cur)
	if err != nil {
		t.Fatalf("NewMoney lower: %v", err)
	}
	upper, err := domain.NewMoney(high, cur)
	if err != nil {
		t.Fatalf("NewMoney upper: %v", err)
	}
	salary, err := domain.NewSalary(lower, upper, period)
	if err != nil {
		t.Fatalf("NewSalary: %v", err)
	}
	return salary
}

func mustRegionLocation(t *testing.T, region domain.Region) domain.Location {
	t.Helper()
	scope, err := domain.RegionScope(region)
	if err != nil {
		t.Fatalf("RegionScope(%q): %v", region, err)
	}
	return domain.RemoteLocation(scope)
}

func mustCountriesLocation(t *testing.T, codes ...string) domain.Location {
	t.Helper()
	countries := make([]domain.Country, len(codes))
	for i, code := range codes {
		country, err := domain.NewCountry(code)
		if err != nil {
			t.Fatalf("NewCountry(%q): %v", code, err)
		}
		countries[i] = country
	}
	scope, err := domain.CountriesScope(countries...)
	if err != nil {
		t.Fatalf("CountriesScope: %v", err)
	}
	return domain.RemoteLocation(scope)
}

func seedStoredSearchJobs(t *testing.T, repo *storage.JobRepository) {
	t.Helper()
	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	br := mustCountryLocation(t, "BR")
	pt := mustCountryLocation(t, "PT")

	seeds := []storedJobSeed{
		{
			threadID:  "9101",
			title:     "Senior Go Engineer",
			company:   "S" + string(rune(0xe3)) + "o Paulo Acme",
			summary:   "Build payments API.",
			area:      domain.AreaBackend,
			level:     domain.LevelSenior,
			model:     domain.WorkModelRemote,
			contract:  domain.ContractEmployee,
			location:  domain.RemoteLocation(domain.WorldwideScope()),
			salary:    mustFixed(t, 1200000, "BRL", domain.PeriodMonth),
			stack:     []domain.ProgrammingLanguage{domain.LanguageGo, domain.LanguageSQL},
			published: base.Add(10 * 24 * time.Hour),
		},
		{
			threadID:  "9102",
			title:     "Systems Rust Engineer",
			company:   "Beta",
			summary:   "Low-latency services.",
			area:      domain.AreaBackend,
			level:     domain.LevelSenior,
			model:     domain.WorkModelHybrid,
			contract:  domain.ContractContractor,
			location:  br,
			salary:    mustFixed(t, 5000, "USD", domain.PeriodHour),
			stack:     []domain.ProgrammingLanguage{domain.LanguageRust},
			published: base.Add(9 * 24 * time.Hour),
		},
		{
			threadID:  "9103",
			title:     "Java Platform Engineer",
			company:   "Gamma",
			summary:   "Core billing platform in S" + string(rune(0xe3)) + "o Paulo.",
			area:      domain.AreaBackend,
			level:     domain.LevelSenior,
			model:     domain.WorkModelRemote,
			contract:  domain.ContractEmployee,
			location:  mustRegionLocation(t, domain.RegionLatam),
			salary:    mustRange(t, 900000, 1300000, "BRL", domain.PeriodMonth),
			stack:     []domain.ProgrammingLanguage{domain.LanguageJava},
			published: base.Add(14 * 24 * time.Hour),
		},
		{
			threadID:  "9104",
			title:     "Kotlin Backend Developer",
			company:   "Delta",
			summary:   "Checkout service.",
			area:      domain.AreaBackend,
			level:     domain.LevelSenior,
			model:     domain.WorkModelRemote,
			contract:  domain.ContractEmployee,
			location:  mustCountriesLocation(t, "BR", "AR"),
			stack:     []domain.ProgrammingLanguage{domain.LanguageKotlin},
			published: base.Add(13 * 24 * time.Hour),
		},
		{
			threadID:  "9105",
			title:     "TypeScript Backend Lead",
			company:   "Epsilon",
			summary:   "API gateway.",
			area:      domain.AreaBackend,
			level:     domain.LevelSenior,
			model:     domain.WorkModelOnsite,
			contract:  domain.ContractEmployee,
			location:  br,
			salary:    mustFixed(t, 1500000, "BRL", domain.PeriodMonth),
			stack:     []domain.ProgrammingLanguage{domain.LanguageTypeScript},
			published: base.Add(18 * 24 * time.Hour),
		},
		{
			threadID:  "9106",
			title:     "Go Engineer Lisbon",
			company:   "Zeta",
			summary:   "Payments in Europe.",
			area:      domain.AreaBackend,
			level:     domain.LevelSenior,
			model:     domain.WorkModelHybrid,
			contract:  domain.ContractEmployee,
			location:  pt,
			salary:    mustFixed(t, 6000000, "EUR", domain.PeriodYear),
			stack:     []domain.ProgrammingLanguage{domain.LanguageGo},
			published: base.Add(15 * 24 * time.Hour),
		},
		{
			threadID:  "9107",
			title:     "Frontend Engineer",
			company:   "Eta",
			summary:   "Web dashboard.",
			area:      domain.AreaFrontend,
			level:     domain.LevelSenior,
			model:     domain.WorkModelRemote,
			contract:  domain.ContractEmployee,
			location:  domain.RemoteLocation(domain.WorldwideScope()),
			salary:    mustFixed(t, 1000000, "BRL", domain.PeriodMonth),
			stack:     []domain.ProgrammingLanguage{domain.LanguageTypeScript},
			published: base.Add(16 * 24 * time.Hour),
		},
		{
			threadID:  "9108",
			gone:      true,
			title:     "Gone Backend Role",
			company:   "Theta",
			summary:   "Closed position.",
			area:      domain.AreaBackend,
			level:     domain.LevelSenior,
			model:     domain.WorkModelRemote,
			contract:  domain.ContractEmployee,
			location:  domain.RemoteLocation(domain.WorldwideScope()),
			salary:    mustFixed(t, 2000000, "BRL", domain.PeriodMonth),
			stack:     []domain.ProgrammingLanguage{domain.LanguageGo},
			published: base.Add(17 * 24 * time.Hour),
		},
		{
			threadID:  "9109",
			title:     "Junior Go Backend",
			company:   "Kappa",
			summary:   "Entry backend role.",
			area:      domain.AreaBackend,
			level:     domain.LevelJunior,
			model:     domain.WorkModelOnsite,
			contract:  domain.ContractEmployee,
			location:  br,
			salary:    mustFixed(t, 500000, "BRL", domain.PeriodMonth),
			stack:     []domain.ProgrammingLanguage{domain.LanguageGo},
			published: base.Add(12 * 24 * time.Hour),
		},
		{
			title:     "Pending Backend Role",
			company:   "Iota",
			summary:   "Not yet published.",
			area:      domain.AreaBackend,
			level:     domain.LevelSenior,
			model:     domain.WorkModelRemote,
			contract:  domain.ContractEmployee,
			location:  domain.RemoteLocation(domain.WorldwideScope()),
			salary:    mustFixed(t, 1800000, "BRL", domain.PeriodMonth),
			stack:     []domain.ProgrammingLanguage{domain.LanguageGo},
			published: base.Add(19 * 24 * time.Hour),
		},
	}

	for _, seed := range seeds {
		seedStoredJob(t, repo, seed)
	}
}

func TestSearchEndToEndSeededJobsMatchGolden(t *testing.T) {
	h := newSearchEndToEndHarness(t, app.LocaleEnglish)
	seedStoredSearchJobs(t, h.repo)

	event := slashSearchInteractionEvent(t, "jobs", "search", "pt-BR", []map[string]any{
		{"type": 3, "name": "area", "value": "backend"},
		{"type": 3, "name": "level", "value": "senior"},
		{"type": 3, "name": "country", "value": "br"},
	})
	got := h.dispatch(t, event, 0)

	testkit.AssertGolden(t, searchEndToEndGolden, []byte(got+"\n"))
}

func TestSearchEndToEndFilterWithNoMatchRepliesNothingFound(t *testing.T) {
	cases := []struct {
		name         string
		serverLocale string
		root         string
		sub          string
		clientLocale string
		options      []map[string]any
	}{
		{
			name:         "english server unmatched area",
			serverLocale: app.LocaleEnglish,
			root:         "jobs",
			sub:          "search",
			clientLocale: "pt-BR",
			options: []map[string]any{
				{"type": 3, "name": "area", "value": "devops"},
			},
		},
		{
			name:         "english server unmatched minimum salary",
			serverLocale: app.LocaleEnglish,
			root:         "jobs",
			sub:          "search",
			clientLocale: "en-US",
			options: []map[string]any{
				{"type": 3, "name": "area", "value": "backend"},
				{"type": 4, "name": "minimum_salary", "value": 50000},
				{"type": 3, "name": "currency", "value": "BRL"},
			},
		},
		{
			name:         "portuguese server unmatched keyword",
			serverLocale: app.LocalePortuguese,
			root:         "vagas",
			sub:          "buscar",
			clientLocale: "en-US",
			options: []map[string]any{
				{"type": 3, "name": "area", "value": "backend"},
				{"type": 3, "name": "palavra_chave", "value": "inexistente"},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newSearchEndToEndHarness(t, tc.serverLocale)
			seedStoredSearchJobs(t, h.repo)

			event := slashSearchInteractionEvent(t, tc.root, tc.sub, tc.clientLocale, tc.options)
			got := h.dispatch(t, event, 0)

			want := h.bundles[tc.serverLocale][app.MessageSearchNone]
			if got != want {
				t.Fatalf("reply = %q, want %q", got, want)
			}
		})
	}
}

func TestSearchEndToEndPortugueseMinimumSalaryAndAccentedKeyword(t *testing.T) {
	h := newSearchEndToEndHarness(t, app.LocalePortuguese)
	seedStoredSearchJobs(t, h.repo)

	event := slashSearchInteractionEvent(t, "vagas", "buscar", "en-US", []map[string]any{
		{"type": 3, "name": "area", "value": "backend"},
		{"type": 4, "name": "salario_minimo", "value": 10000},
		{"type": 3, "name": "moeda", "value": "BRL"},
		{"type": 3, "name": "palavra_chave", "value": "SAO PAULO"},
	})
	got := h.dispatch(t, event, 0)

	pageLine := strings.NewReplacer("{page}", "1", "{pages}", "1", "{total}", "2").
		Replace(h.bundles[app.LocalePortuguese][app.MessageSearchPage])
	want := strings.Join([]string{
		"1. <#9101> \u00b7 BRL 12000.00 / month",
		"2. <#9103> \u00b7 BRL 9000.00 - 13000.00 / month",
		pageLine,
	}, "\n")
	if got != want {
		t.Fatalf("reply = %q, want %q", got, want)
	}
}
