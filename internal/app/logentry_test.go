package app_test

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"vacant/internal/app"
	"vacant/internal/domain"
)

func logEnglishMessages() app.Messages {
	m := englishMessages()
	m[app.RoleKey(app.RoleKindLevel, string(domain.LevelSenior))] = "Senior"
	m[app.MessageLogUnknown] = "Unknown"
	m[app.MessageLogResultPublished] = "published"
	m[app.MessageLogResultRejected] = "rejected"
	m[app.MessageLogFieldJobLink] = "Job link"
	m[app.MessageLogFieldApplyLink] = "Apply link"
	m[app.MessageLogFieldResult] = "Result"
	m[app.MessageLogFieldReason] = "Reason"
	m[app.MessageLogFieldCompany] = "Company"
	m[app.MessageLogFieldLevel] = "Level"
	m[app.MessageLogFieldArea] = "Area"
	m[app.MessageLogFieldContract] = "Contract"
	m[app.MessageLogFieldWorkModel] = "Work model"
	m[app.MessageLogFieldSalary] = "Salary"
	m[app.MessageLogFieldCountry] = "Country"
	m[app.MessageLogFieldLanguage] = "Posting language"
	return m
}

func logPortugueseMessages() app.Messages {
	m := englishMessages()
	m[app.MessageLocale] = "pt-BR"
	m[app.MessageTitleWorldwide] = "Mundo"
	m[app.RoleKey(app.RoleKindLevel, string(domain.LevelSenior))] = "S\u00eanior"
	m[app.MessageLogUnknown] = "Desconhecido"
	m[app.MessageLogResultPublished] = "publicada"
	m[app.MessageLogResultRejected] = "rejeitada"
	m[app.MessageLogFieldJobLink] = "Link da vaga"
	m[app.MessageLogFieldApplyLink] = "Link para se candidatar"
	m[app.MessageLogFieldResult] = "Resultado"
	m[app.MessageLogFieldReason] = "Motivo"
	m[app.MessageLogFieldCompany] = "Empresa"
	m[app.MessageLogFieldLevel] = "N\u00edvel"
	m[app.MessageLogFieldArea] = "\u00c1rea"
	m[app.MessageLogFieldContract] = "Contrato"
	m[app.MessageLogFieldWorkModel] = "Modelo de trabalho"
	m[app.MessageLogFieldSalary] = "Sal\u00e1rio"
	m[app.MessageLogFieldCountry] = "Pa\u00eds"
	m[app.MessageLogFieldLanguage] = "Idioma da vaga"
	return m
}

func TestNewLogRendererRejectsMissingLogMessageKey(t *testing.T) {
	for _, key := range app.LogMessageKeys() {
		t.Run(key, func(t *testing.T) {
			messages := logEnglishMessages()
			delete(messages, key)
			if r, err := app.NewLogRenderer(messages); !errors.Is(err, app.ErrMissingMessage) || !reflect.ValueOf(r).IsZero() {
				t.Fatalf("NewLogRenderer without %s = %+v, %v; want zero and ErrMissingMessage", key, r, err)
			}
		})
	}
}

func TestLogRendererFormatsPublishedEntryWithAllTwelveFields(t *testing.T) {
	renderer, err := app.NewLogRenderer(logEnglishMessages())
	if err != nil {
		t.Fatalf("NewLogRenderer: %v", err)
	}
	c := candidateFor(t, "https://jobs.example/1", domain.LanguageGo)
	c.ApplyLink = "https://jobs.example/1/apply"
	job, err := domain.NewJob(c.JobCandidate)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}

	got := renderer.RenderEntry(app.PublishedLogEntry(job, domain.LanguageEvaluation{}))
	want := strings.Join([]string{
		"Job link: https://jobs.example/1",
		"Apply link: https://jobs.example/1/apply",
		"Result: published",
		"Reason: accepted",
		"Company: Acme",
		"Level: Senior",
		"Area: T-backend",
		"Contract: T-employee",
		"Work model: T-remote",
		"Salary: BRL 9000.00 / Month",
		"Country: BR",
		"Posting language: Portuguese",
	}, "\n")
	if got != want {
		t.Fatalf("RenderEntry:\n%s\n\nwant:\n%s", got, want)
	}

	warned := renderer.RenderEntry(app.PublishedLogEntry(job, domain.LanguageEvaluation{
		Reason: domain.ReasonLanguageWarning,
		Banned: []domain.ProgrammingLanguage{domain.LanguagePHP},
	}))
	if !slices.Contains(strings.Split(warned, "\n"), "Reason: language-warning") {
		t.Fatalf("warned entry lacks language-warning:\n%s", warned)
	}
}

func TestLogRendererFormatsRejectedEntryWithUnknownAndSanitizedFields(t *testing.T) {
	renderer, err := app.NewLogRenderer(logEnglishMessages())
	if err != nil {
		t.Fatalf("NewLogRenderer: %v", err)
	}

	entry := app.RejectedCandidateLogEntry(
		app.RawJob{SourceName: "fake", SourceURL: "https://jobs.example/bad"},
		domain.JobCandidate{
			Company: "@everyone **x**\nLine2",
			Area:    domain.AreaBackend,
		},
		domain.ReasonLevelMissing,
	)
	got := renderer.RenderEntry(entry)
	want := strings.Join([]string{
		"Job link: https://jobs.example/bad",
		"Apply link: Unknown",
		"Result: rejected",
		"Reason: level-missing",
		`Company: @everyone \*\*x\*\* Line2`,
		"Level: Unknown",
		"Area: T-backend",
		"Contract: Unknown",
		"Work model: Unknown",
		"Salary: Unknown",
		"Country: Unknown",
		"Posting language: Unknown",
	}, "\n")
	if got != want {
		t.Fatalf("RenderEntry:\n%s\n\nwant:\n%s", got, want)
	}
}

func TestLogRendererRejectsNonHTTPAndOverBoundLinksAndTruncatesLongCompany(t *testing.T) {
	renderer, err := app.NewLogRenderer(logEnglishMessages())
	if err != nil {
		t.Fatalf("NewLogRenderer: %v", err)
	}

	overSource := "https://jobs.example/" + strings.Repeat("a", domain.MaxSourceURLLength)
	overApply := "https://jobs.example/" + strings.Repeat("b", domain.MaxApplyLinkLength)
	longCompany := strings.Repeat("C", domain.MaxCompanyLength+10)

	entry := app.RejectedCandidateLogEntry(
		app.RawJob{SourceName: "fake", SourceURL: overSource},
		domain.JobCandidate{
			SourceURL: overSource,
			ApplyLink: "mailto:jobs@acme.example",
			Company:   longCompany,
		},
		domain.ReasonSourceURLTooLong,
	)
	lines := strings.Split(renderer.RenderEntry(entry), "\n")
	if lines[0] != "Job link: Unknown" {
		t.Fatalf("job link = %q, want Unknown (never cut)", lines[0])
	}
	if lines[1] != "Apply link: Unknown" {
		t.Fatalf("mailto apply link = %q, want Unknown", lines[1])
	}
	wantCompany := strings.Repeat("C", domain.MaxCompanyLength-1) + "\u2026"
	if lines[4] != "Company: "+wantCompany {
		t.Fatalf("company = %q, want %q", lines[4], "Company: "+wantCompany)
	}

	overApplyEntry := app.RejectedCandidateLogEntry(
		app.RawJob{SourceName: "fake", SourceURL: "https://jobs.example/1"},
		domain.JobCandidate{ApplyLink: overApply},
		domain.ReasonApplyLinkTooLong,
	)
	applyLines := strings.Split(renderer.RenderEntry(overApplyEntry), "\n")
	if applyLines[1] != "Apply link: Unknown" {
		t.Fatalf("over-bound apply link = %q, want Unknown (never cut)", applyLines[1])
	}
}

func TestLogRendererUsesPortugueseLocaleWhileKeepingReasonCodeStable(t *testing.T) {
	renderer, err := app.NewLogRenderer(logPortugueseMessages())
	if err != nil {
		t.Fatalf("NewLogRenderer: %v", err)
	}
	c := candidateFor(t, "https://jobs.example/1", domain.LanguageGo)
	c.Location = domain.RemoteLocation(domain.WorldwideScope())
	c.Salary = domain.Salary{}
	c.PublishedAt = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	job, err := domain.NewJob(c.JobCandidate)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}

	got := renderer.RenderEntry(app.RejectedJobLogEntry(job, domain.ReasonTooOld))
	lines := strings.Split(got, "\n")
	for _, want := range []string{
		"Link para se candidatar: Desconhecido",
		"Resultado: rejeitada",
		"Motivo: too-old",
		"N\u00edvel: S\u00eanior",
		"Sal\u00e1rio: Desconhecido",
		"Pa\u00eds: Mundo",
		"Idioma da vaga: Portugu\u00eas",
	} {
		if !slices.Contains(lines, want) {
			t.Fatalf("missing line %q in:\n%s", want, got)
		}
	}
}

func TestLogRendererGroupsWholeEntriesWithinTwoThousandUTF16Units(t *testing.T) {
	renderer, err := app.NewLogRenderer(logEnglishMessages())
	if err != nil {
		t.Fatalf("NewLogRenderer: %v", err)
	}
	if msgs := renderer.RenderMessages(nil); len(msgs) != 0 {
		t.Fatalf("RenderMessages(nil) = %v, want empty", msgs)
	}

	var entries []app.LogEntry
	for i := range 10 {
		c := candidateFor(t, "https://jobs.example/"+strings.Repeat("x", 100)+string(rune('a'+i)), domain.LanguageGo)
		c.ApplyLink = "https://apply.example/" + strings.Repeat("y", 150)
		c.Company = strings.Repeat("Z", 80)
		job, err := domain.NewJob(c.JobCandidate)
		if err != nil {
			t.Fatalf("NewJob: %v", err)
		}
		entries = append(entries, app.PublishedLogEntry(job, domain.LanguageEvaluation{}))
	}

	msgs := renderer.RenderMessages(entries)
	if len(msgs) < 2 {
		t.Fatalf("expected multiple messages, got %d", len(msgs))
	}
	var rebuilt []string
	for i, msg := range msgs {
		if n := len(utf16.Encode([]rune(msg))); n > 2000 {
			t.Fatalf("message %d has %d UTF-16 units, limit is 2000", i, n)
		}
		rebuilt = append(rebuilt, strings.Split(msg, "\n\n")...)
	}
	if len(rebuilt) != len(entries) {
		t.Fatalf("rebuilt %d entries, want %d", len(rebuilt), len(entries))
	}
	for i, entry := range entries {
		if rebuilt[i] != renderer.RenderEntry(entry) {
			t.Fatalf("entry %d mismatch or split", i)
		}
	}
}
