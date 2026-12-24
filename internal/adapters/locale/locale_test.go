package locale_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf16"

	"vacant/internal/adapters/discord"
	"vacant/internal/adapters/locale"
	"vacant/internal/app"
	"vacant/internal/domain"
)

const specDir = "../../../specs/004-publish-jobs/contracts/messages"

func TestEveryConfiguredLocaleLoadsABundleThatBuildsTheRendererAndTheTags(t *testing.T) {
	for _, name := range []string{app.LocalePortuguese, app.LocaleEnglish} {
		t.Run(name, func(t *testing.T) {
			messages, err := locale.Load(name)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			renderer, err := app.NewPostRenderer(messages)
			if err != nil || reflect.ValueOf(renderer).IsZero() {
				t.Fatalf("NewPostRenderer = %+v, %v; want a renderer", renderer, err)
			}
			logRenderer, err := app.NewLogRenderer(messages)
			if err != nil || reflect.ValueOf(logRenderer).IsZero() {
				t.Fatalf("NewLogRenderer = %+v, %v; want a renderer", logRenderer, err)
			}
			names, err := app.NewTagNames(messages)
			if err != nil || len(names.All()) != 20 {
				t.Fatalf("NewTagNames = %+v, %v; want 20 names", names, err)
			}
			for _, key := range []string{
				discord.MessageRefused, discord.MessageSetupDone, discord.MessagePreviewDone,
				discord.MessageSetupLogMissing, discord.MessageSetupLogRefused,
				app.LogForumNameKey,
				discord.MessageSearchInvalidOption, discord.MessageSearchMissingOption,
				discord.MessageSearchCooldown,
				"command.name.notify", "command.description.notify",
				"command.name.notify.set", "command.description.notify.set",
				"command.notify.menu.include_no_stack", "command.notify.menu.include_missing_data",
				"command.name.notify.show", "command.description.notify.show",
				"command.name.notify.clear", "command.description.notify.clear",
				"command.notify.set_prompt", "command.notify.locations_prompt",
				"command.notify.menu.locations", "command.notify.location.brazil",
				"command.notify.location.international", "command.notify.saved",
				"command.notify.dm_blocked", "command.notify.confirm_dm",
				"command.notify.empty", "command.notify.cleared",
				"command.notify.show", "command.notify.any",
				"command.notify.muted_only",
				"command.notify.yes", "command.notify.no",
				"dm.job_alert",
				"guide.title", "guide.body",
			} {
				if messages[key] == "" {
					t.Errorf("bundle lacks %s", key)
				}
			}
			for _, level := range domain.Levels() {
				key := app.RoleKey(app.RoleKindLevel, string(level))
				if messages[key] == "" {
					t.Errorf("bundle lacks %s", key)
				}
			}
			for _, key := range app.LogMessageKeys() {
				if messages[key] == "" {
					t.Errorf("bundle lacks %s", key)
				}
			}
		})
	}
}

func TestTheLogForumNameAndPostIntroFollowTheSpec(t *testing.T) {
	for name, want := range map[string]string{
		app.LocalePortuguese: "\U0001F9FE\uFF5Clogs-vagas",
		app.LocaleEnglish:    "\U0001F9FE\uFF5Clogs-jobs",
	} {
		messages, err := locale.Load(name)
		if err != nil {
			t.Fatalf("Load %s: %v", name, err)
		}
		if got := messages[app.LogForumNameKey]; got != want {
			t.Errorf("%s: log forum name = %q, want %q", name, got, want)
		}
		if !strings.Contains(messages[app.MessageLogPostIntro], "{source}") {
			t.Errorf("%s: post intro %q does not name the source", name, messages[app.MessageLogPostIntro])
		}
	}
}

func TestTheClosedMarkerAndTheGoneNoticeFitTheirLimits(t *testing.T) {
	for _, name := range []string{app.LocalePortuguese, app.LocaleEnglish} {
		messages, err := locale.Load(name)
		if err != nil {
			t.Fatalf("Load %s: %v", name, err)
		}
		if got := len(utf16.Encode([]rune(messages[app.MessageTitleClosed]))); got < 1 || got > 12 {
			t.Errorf("%s: the marker has %d UTF-16 units, want 1 to 12", name, got)
		}
		if got := len(utf16.Encode([]rune(messages[app.MessageNoticeGone]))); got < 1 || got > 100 {
			t.Errorf("%s: the notice has %d UTF-16 units, want 1 to 100", name, got)
		}
	}
}

const specEmojiPath = "../../../specs/004-publish-jobs/contracts/tag-emoji.yaml"

func TestTheTagEmojiTableMatchesTheSpecTable(t *testing.T) {
	emoji, err := locale.LoadTagEmoji()
	if err != nil {
		t.Fatalf("LoadTagEmoji: %v", err)
	}

	want := map[string]string{
		"post.tag.area.backend":           "\U0001F529",
		"post.tag.area.frontend":          "\U0001F3A8",
		"post.tag.area.fullstack":         "\U0001F95E",
		"post.tag.area.gamedev":           "\U0001F3AE",
		"post.tag.area.mobile":            "\U0001F4F1",
		"post.tag.shared.operations":      "\U0001F680",
		"post.tag.area.data":              "\U0001F4CA",
		"post.tag.area.ai":                "\U0001F916",
		"post.tag.area.security":          "\U0001F512",
		"post.tag.area.qa":                "\U0001F41B",
		"post.tag.area.low-level":         "\U0001F50C",
		"post.tag.area.crypto-web3":       "\U0001F517",
		"post.tag.area.architect":         "\U0001F4D0",
		"post.tag.area.software-engineer": "\U0001F4BB",
		"post.tag.work_model.remote":      "\U0001F3E0",
		"post.tag.work_model.hybrid":      "\U0001F504",
		"post.tag.work_model.onsite":      "\U0001F3E2",
		"post.tag.contract.employee":      "\U0001F4BC",
		"post.tag.contract.contractor":    "\U0001F91D",
		"post.tag.contract.internship":    "\U0001F393",
	}
	for key, character := range want {
		if got := emoji.Of(key); got != character {
			t.Errorf("emoji of %s = %q, want %q", key, got, character)
		}
	}
}

func TestTheEmbeddedTagEmojiTableIsACopyOfTheSpecFile(t *testing.T) {
	spec, err := os.ReadFile(filepath.Clean(specEmojiPath))
	if err != nil {
		t.Fatalf("read %s: %v", specEmojiPath, err)
	}
	embedded, err := os.ReadFile("tag-emoji.yaml")
	if err != nil {
		t.Fatalf("read the embedded copy: %v", err)
	}
	if !bytes.Equal(spec, embedded) {
		t.Fatal("internal/adapters/locale/tag-emoji.yaml differs from " +
			"specs/004-publish-jobs/contracts/tag-emoji.yaml: the spec file is the source, " +
			"so copy the spec file over the embedded copy")
	}
}

func TestLoadTextsReturnsTheBundleAndTheTagEmoji(t *testing.T) {
	messages, emoji, err := locale.LoadTexts("en")
	if err != nil {
		t.Fatalf("LoadTexts: %v", err)
	}

	if messages["post.tag.area.backend"] != "Backend" || emoji.Of("post.tag.area.backend") != "\U0001F529" {
		t.Fatalf("messages and emoji are not the English bundle and the table")
	}
	other, otherEmoji, err := locale.LoadTexts("fr")
	if !errors.Is(err, locale.ErrUnknownLocale) || other != nil || otherEmoji.Of("post.tag.area.backend") != "" {
		t.Fatalf("LoadTexts(fr) = %v, %v, %v; want ErrUnknownLocale", other, otherEmoji, err)
	}
}

func TestAnUnknownLocaleIsRefused(t *testing.T) {
	messages, err := locale.Load("fr")
	if !errors.Is(err, locale.ErrUnknownLocale) {
		t.Fatalf("Load = %v, %v; want ErrUnknownLocale", messages, err)
	}
}

func TestTheEmbeddedBundlesAreCopiesOfTheSpecFiles(t *testing.T) {
	for _, name := range []string{app.LocalePortuguese, app.LocaleEnglish} {
		t.Run(name, func(t *testing.T) {
			specPath := filepath.Join(specDir, name+".yaml")
			embeddedPath := filepath.Join("messages", name+".yaml")
			spec, err := os.ReadFile(filepath.Clean(specPath))
			if err != nil {
				t.Fatalf("read %s: %v", specPath, err)
			}
			embedded, err := os.ReadFile(filepath.Clean(embeddedPath))
			if err != nil {
				t.Fatalf("read %s: %v", embeddedPath, err)
			}
			if !bytes.Equal(spec, embedded) {
				t.Fatalf("the embedded copy internal/adapters/locale/messages/%[1]s.yaml differs from "+
					"specs/004-publish-jobs/contracts/messages/%[1]s.yaml: the spec file is the source, "+
					"so copy the spec file over the embedded copy", name)
			}
		})
	}
}

func salaryJob(t *testing.T, salary domain.Salary) domain.Job {
	t.Helper()
	country, err := domain.NewCountry("BR")
	if err != nil {
		t.Fatalf("NewCountry: %v", err)
	}
	language, err := domain.NewContentLanguage("en-US")
	if err != nil {
		t.Fatalf("NewContentLanguage: %v", err)
	}
	job, err := domain.NewJob(domain.JobCandidate{
		Title:          "Backend Developer",
		Company:        "Acme",
		SourceName:     "fake",
		SourceURL:      "https://jobs.example/1",
		ContractType:   domain.ContractEmployee,
		WorkModel:      domain.WorkModelOnsite,
		Area:           domain.AreaBackend,
		Level:          domain.LevelSenior,
		Salary:         salary,
		Location:       domain.CountryLocation(country),
		Language:       language,
		StackLanguages: []domain.ProgrammingLanguage{domain.LanguageGo},
		PublishedAt:    time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	return job
}

func moneyOf(t *testing.T, amount int64) domain.Money {
	t.Helper()
	usd, err := domain.NewCurrency("USD")
	if err != nil {
		t.Fatalf("NewCurrency: %v", err)
	}
	money, err := domain.NewMoney(amount, usd)
	if err != nil {
		t.Fatalf("NewMoney: %v", err)
	}
	return money
}

func TestEveryLocaleRendersTheSalaryLineOfTheThreeKinds(t *testing.T) {
	fixed, err := domain.NewFixedSalary(moneyOf(t, 5000), domain.PeriodHour)
	if err != nil {
		t.Fatalf("NewFixedSalary: %v", err)
	}
	ranged, err := domain.NewSalary(moneyOf(t, 900000), moneyOf(t, 1200000), domain.PeriodMonth)
	if err != nil {
		t.Fatalf("NewSalary: %v", err)
	}
	salaries := map[string]domain.Salary{"fixed": fixed, "range": ranged, "none": {}}
	for _, name := range []string{app.LocalePortuguese, app.LocaleEnglish} {
		messages, err := locale.Load(name)
		if err != nil {
			t.Fatalf("Load %s: %v", name, err)
		}
		renderer, err := app.NewPostRenderer(messages)
		if err != nil {
			t.Fatalf("NewPostRenderer %s: %v", name, err)
		}
		label := messages[app.MessageSalary] + ": "
		wants := map[string]string{
			"fixed": label + "USD 50.00 / " + messages[app.PeriodKey(domain.PeriodHour)],
			"range": label + "USD 9000.00 - 12000.00 / " + messages[app.PeriodKey(domain.PeriodMonth)],
			"none":  label + messages[app.MessageSalaryNone],
		}
		for kind, want := range wants {
			t.Run(name+"/"+kind, func(t *testing.T) {
				post, err := renderer.Render(salaryJob(t, salaries[kind]), domain.LanguageEvaluation{})
				if err != nil {
					t.Fatalf("Render: %v", err)
				}
				if !slices.Contains(strings.Split(post.Body, "\n"), want) {
					t.Fatalf("body has no line %q:\n%s", want, post.Body)
				}
			})
		}
	}
}

func TestABundleWithoutTheNoSalaryLabelIsRefused(t *testing.T) {
	for _, name := range []string{app.LocalePortuguese, app.LocaleEnglish} {
		t.Run(name, func(t *testing.T) {
			messages, err := locale.Load(name)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if strings.TrimSpace(messages[app.MessageSalaryNone]) == "" {
				t.Fatalf("bundle %s lacks %s", name, app.MessageSalaryNone)
			}
			delete(messages, app.MessageSalaryNone)
			renderer, err := app.NewPostRenderer(messages)
			if !errors.Is(err, app.ErrMissingMessage) {
				t.Fatalf("NewPostRenderer = %+v, %v, want ErrMissingMessage", renderer, err)
			}
		})
	}
}

func TestEveryLocaleBuildsAndRendersSearchResults(t *testing.T) {
	for _, name := range []string{app.LocalePortuguese, app.LocaleEnglish} {
		t.Run(name, func(t *testing.T) {
			messages, err := locale.Load(name)
			if err != nil {
				t.Fatalf("Load %s: %v", name, err)
			}
			renderer, err := app.NewSearchResultRenderer(messages)
			if err != nil {
				t.Fatalf("NewSearchResultRenderer %s: %v", name, err)
			}

			empty, err := renderer.Render(app.SearchResult{Total: 0, Page: 1})
			if err != nil || empty != messages[app.MessageSearchNone] {
				t.Fatalf("empty = (%q, %v), want %q", empty, err, messages[app.MessageSearchNone])
			}

			noSalary, err := renderer.Render(app.SearchResult{
				Hits:  []app.SearchHit{{Job: salaryJob(t, domain.Salary{}), ThreadID: "777"}},
				Total: 1,
				Page:  1,
			})
			if err != nil {
				t.Fatalf("no-salary Render: %v", err)
			}
			wantLine := "1. <#777> · " + messages[app.MessageSalaryNone]
			if !slices.Contains(strings.Split(noSalary, "\n"), wantLine) {
				t.Fatalf("rendered search %q lacks %q", noSalary, wantLine)
			}

			outOfRange, err := renderer.Render(app.SearchResult{Total: 11, Page: 3})
			if err != nil || !strings.Contains(outOfRange, "3") || !strings.Contains(outOfRange, "2") {
				t.Fatalf("outOfRange = (%q, %v), want page 3 and pages 2", outOfRange, err)
			}
		})
	}
}

func TestEveryLocaleRendersTheNewPostBodyLayout(t *testing.T) {
	fixed, err := domain.NewFixedSalary(moneyOf(t, 5000), domain.PeriodHour)
	if err != nil {
		t.Fatalf("NewFixedSalary: %v", err)
	}
	country, err := domain.NewCountry("BR")
	if err != nil {
		t.Fatalf("NewCountry: %v", err)
	}
	language, err := domain.NewContentLanguage("pt-BR")
	if err != nil {
		t.Fatalf("NewContentLanguage: %v", err)
	}
	job, err := domain.NewJob(domain.JobCandidate{
		Title:          "Backend Engineer",
		Company:        "Acme",
		SourceName:     "fake",
		SourceURL:      "https://jobs.example/1",
		ApplyLink:      "https://jobs.example/1/apply",
		Summary:        "Build APIs.",
		ContractType:   domain.ContractEmployee,
		WorkModel:      domain.WorkModelOnsite,
		Area:           domain.AreaBackend,
		Level:          domain.LevelSenior,
		Salary:         fixed,
		Location:       domain.CountryLocation(country),
		Language:       language,
		StackLanguages: []domain.ProgrammingLanguage{domain.LanguageGo},
		PublishedAt:    time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}

	cases := []struct {
		locale   string
		location string
		language string
		date     string
	}{
		{locale: app.LocaleEnglish, location: "Brazil", language: "Portuguese", date: "11/24/2026"},
		{locale: app.LocalePortuguese, location: "Brasil", language: "Portugu\u00eas", date: "24/11/2026"},
	}

	for _, tc := range cases {
		t.Run(tc.locale, func(t *testing.T) {
			messages, err := locale.Load(tc.locale)
			if err != nil {
				t.Fatalf("Load %s: %v", tc.locale, err)
			}
			renderer, err := app.NewPostRenderer(messages)
			if err != nil {
				t.Fatalf("NewPostRenderer %s: %v", tc.locale, err)
			}
			post, err := renderer.Render(job, domain.LanguageEvaluation{})
			if err != nil {
				t.Fatalf("Render: %v", err)
			}
			blocks := strings.Split(post.Body, "\n\n")
			if len(blocks) != 5 {
				t.Fatalf("got %d blocks, want 5:\n%s", len(blocks), post.Body)
			}
			wantBody := strings.Join([]string{
				messages[app.MessageRole] + ": Backend Engineer\n" +
					messages[app.MessageCompany] + ": Acme",
				messages[app.MessageLevel] + ": " + messages[app.RoleKey(app.RoleKindLevel, string(domain.LevelSenior))] + "\n" +
					messages[app.MessageArea] + ": " + messages[app.AreaTagKey(domain.AreaBackend)] + "\n" +
					messages[app.MessageContract] + ": " + messages[app.ContractTagKey(domain.ContractEmployee)] + "\n" +
					messages[app.MessageWorkModel] + ": " + messages[app.WorkModelTagKey(domain.WorkModelOnsite)] + "\n" +
					messages[app.MessageSalary] + ": USD 50.00 / " + messages[app.PeriodKey(domain.PeriodHour)],
				messages[app.MessageLocation] + ": " + tc.location + "\n" +
					messages[app.MessageLanguage] + ": " + tc.language + "\n" +
					messages[app.MessageStack] + ": Go\n" +
					messages[app.MessagePublished] + ": " + tc.date,
				messages[app.MessageSummary] + ": Build APIs.",
				"[" + messages[app.MessageApplyLink] + "](https://jobs.example/1/apply)\n" +
					messages[app.MessageSource] + ": [fake](https://jobs.example/1)",
			}, "\n\n")
			if post.Body != wantBody {
				t.Fatalf("body mismatch:\ngot:\n%s\n\nwant:\n%s", post.Body, wantBody)
			}
		})
	}
}

func TestEveryLocaleRendersAbroadWarningRightAfterLocation(t *testing.T) {
	de, err := domain.NewCountry("DE")
	if err != nil {
		t.Fatalf("NewCountry(DE): %v", err)
	}
	br, err := domain.NewCountry("BR")
	if err != nil {
		t.Fatalf("NewCountry(BR): %v", err)
	}
	lang, err := domain.NewContentLanguage("en-US")
	if err != nil {
		t.Fatalf("NewContentLanguage: %v", err)
	}

	makeJob := func(workModel domain.WorkModel, loc domain.Location) domain.Job {
		t.Helper()
		j, err := domain.NewJob(domain.JobCandidate{
			Title:          "Backend Engineer",
			Company:        "Acme",
			SourceName:     "fake",
			SourceURL:      "https://jobs.example/1",
			ContractType:   domain.ContractEmployee,
			WorkModel:      workModel,
			Area:           domain.AreaBackend,
			Level:          domain.LevelSenior,
			Location:       loc,
			Language:       lang,
			StackLanguages: []domain.ProgrammingLanguage{domain.LanguageGo},
			PublishedAt:    time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC),
		})
		if err != nil {
			t.Fatalf("NewJob: %v", err)
		}
		return j
	}

	cases := []struct {
		name      string
		workModel domain.WorkModel
		location  domain.Location
		want      bool
	}{
		{"onsite outside Brazil", domain.WorkModelOnsite, domain.CountryLocation(de), true},
		{"hybrid outside Brazil", domain.WorkModelHybrid, domain.CountryLocation(de), true},
		{"onsite in Brazil", domain.WorkModelOnsite, domain.CountryLocation(br), false},
		{"remote worldwide", domain.WorkModelRemote, domain.RemoteLocation(domain.WorldwideScope()), false},
	}

	for _, name := range []string{app.LocaleEnglish, app.LocalePortuguese} {
		messages, err := locale.Load(name)
		if err != nil {
			t.Fatalf("Load %s: %v", name, err)
		}
		warning := messages[app.MessageAbroadWarning]
		if warning == "" {
			t.Fatalf("bundle %s lacks %s", name, app.MessageAbroadWarning)
		}
		renderer, err := app.NewPostRenderer(messages)
		if err != nil {
			t.Fatalf("NewPostRenderer %s: %v", name, err)
		}
		for _, tc := range cases {
			t.Run(name+"/"+tc.name, func(t *testing.T) {
				post, err := renderer.Render(makeJob(tc.workModel, tc.location), domain.LanguageEvaluation{})
				if err != nil {
					t.Fatalf("Render: %v", err)
				}
				lines := strings.Split(post.Body, "\n")
				locPrefix := messages[app.MessageLocation] + ": "
				locAt := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, locPrefix) })
				if locAt < 0 || locAt+1 >= len(lines) {
					t.Fatalf("no location line in %v", lines)
				}
				if tc.want {
					if lines[locAt+1] != warning {
						t.Fatalf("line after location = %q, want %q", lines[locAt+1], warning)
					}
					return
				}
				if slices.Contains(lines, warning) {
					t.Fatalf("unexpected abroad warning in body:\n%s", post.Body)
				}
			})
		}
	}
}

func startsUpper(s string) bool {
	letters := []rune(s)
	return len(letters) > 0 && unicode.IsUpper(letters[0])
}

func TestEveryLocaleCapitalizesLogResultsAndReasonsAndRendersPostStyleLogEntries(t *testing.T) {
	for _, name := range []string{app.LocaleEnglish, app.LocalePortuguese} {
		t.Run(name, func(t *testing.T) {
			messages, err := locale.Load(name)
			if err != nil {
				t.Fatalf("Load %s: %v", name, err)
			}
			for _, key := range []string{
				app.MessageLogResultPublished,
				app.MessageLogResultRejected,
				app.LogReasonKey(app.LogReasonAccepted),
			} {
				if !startsUpper(messages[key]) {
					t.Errorf("%s[%s] = %q does not start with an uppercase letter", name, key, messages[key])
				}
			}
			for _, reason := range domain.RejectionReasons() {
				key := app.LogReasonKey(string(reason))
				if !startsUpper(messages[key]) {
					t.Errorf("%s[%s] = %q does not start with an uppercase letter", name, key, messages[key])
				}
			}

			renderer, err := app.NewLogRenderer(messages)
			if err != nil {
				t.Fatalf("NewLogRenderer %s: %v", name, err)
			}
			job := salaryJob(t, domain.Salary{})
			entry := renderer.RenderEntry(app.PublishedLogEntry(job, domain.LanguageEvaluation{}, 2, true))
			blocks := strings.Split(entry, "\n\n")
			if len(blocks) != 6 {
				t.Fatalf("%s: got %d blocks (title + 5 blocks), want 6:\n%s", name, len(blocks), entry)
			}
			if !strings.HasPrefix(blocks[0], "**") || !strings.HasSuffix(blocks[0], "**") {
				t.Fatalf("%s: first block = %q, want bold title", name, blocks[0])
			}
			wantResult := messages[app.MessageLogFieldResult] + ": " + messages[app.MessageLogResultPublished]
			wantReason := messages[app.MessageLogFieldReason] + ": " + messages[app.LogReasonKey(app.LogReasonAccepted)] + " (accepted)"
			wantQueued := messages[app.MessageLogFieldNotifications] + ": 2"
			if !strings.Contains(blocks[4], wantResult) || !strings.Contains(blocks[4], wantReason) || !strings.Contains(blocks[4], wantQueued) {
				t.Fatalf("%s: block 4 = %q, want result, reason and count", name, blocks[4])
			}
		})
	}
}
