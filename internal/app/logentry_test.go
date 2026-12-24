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
	m[app.MessageLogPostIntro] = "Results of {source}"
	m[app.MessageLogResultPublished] = "Published"
	m[app.MessageLogResultListed] = "Listed"
	m[app.MessageLogResultRejected] = "Rejected"
	m[app.MessageLogFieldRole] = "Role"
	m[app.MessageLogFieldJobLink] = "Job link"
	m[app.MessageLogFieldApplyLink] = "Apply link"
	m[app.MessageLogFieldResult] = "Result"
	m[app.MessageLogFieldReason] = "Reason"
	m[app.MessageLogFieldNotifications] = "Notifications queued"
	m[app.MessageLogFieldCompany] = "Company"
	m[app.MessageLogFieldLevel] = "Level"
	m[app.MessageLogFieldArea] = "Area"
	m[app.MessageLogFieldContract] = "Contract"
	m[app.MessageLogFieldWorkModel] = "Work model"
	m[app.MessageLogFieldSalary] = "Salary"
	m[app.MessageLogFieldCountry] = "Country"
	m[app.MessageLogFieldLanguage] = "Posting language"
	m[app.MessageLogSummaryTitle] = "Daily summary"
	m[app.MessageLogSummaryDay] = "Day"
	m[app.MessageLogSummaryMembers] = "Members"
	m[app.MessageLogSummaryQueued] = "Queued"
	m[app.MessageLogSummaryDelivered] = "Delivered"
	m[app.MessageLogSummaryRefused] = "Refused"
	m[app.LogReasonKey(app.LogReasonAccepted)] = "Passed the community policy"
	for _, reason := range domain.RejectionReasons() {
		m[app.LogReasonKey(string(reason))] = "Sentence for " + string(reason)
	}
	m[app.LogReasonKey(string(domain.ReasonLanguageWarning))] = "Names a language outside the community policy"
	m[app.LogReasonKey(string(domain.ReasonLevelMissing))] = "Missing seniority level"
	return m
}

func logPortugueseMessages() app.Messages {
	m := englishMessages()
	m[app.MessageLocale] = "pt-BR"
	m[app.MessageTitleWorldwide] = "Mundo"
	m[app.RoleKey(app.RoleKindLevel, string(domain.LevelSenior))] = "S\u00eanior"
	m[app.MessageLogUnknown] = "Desconhecido"
	m[app.MessageLogPostIntro] = "Resultados de {source}"
	m[app.MessageLogResultPublished] = "Publicada"
	m[app.MessageLogResultListed] = "Listada"
	m[app.MessageLogResultRejected] = "Rejeitada"
	m[app.MessageLogFieldRole] = "Cargo"
	m[app.MessageLogFieldJobLink] = "Link da vaga"
	m[app.MessageLogFieldApplyLink] = "Link para se candidatar"
	m[app.MessageLogFieldResult] = "Resultado"
	m[app.MessageLogFieldReason] = "Motivo"
	m[app.MessageLogFieldNotifications] = "Notifica\u00e7\u00f5es na fila"
	m[app.MessageLogFieldCompany] = "Empresa"
	m[app.MessageLogFieldLevel] = "N\u00edvel"
	m[app.MessageLogFieldArea] = "\u00c1rea"
	m[app.MessageLogFieldContract] = "Contrato"
	m[app.MessageLogFieldWorkModel] = "Modelo de trabalho"
	m[app.MessageLogFieldSalary] = "Sal\u00e1rio"
	m[app.MessageLogFieldCountry] = "Pa\u00eds"
	m[app.MessageLogFieldLanguage] = "Idioma da vaga"
	m[app.MessageLogSummaryTitle] = "Resumo"
	m[app.MessageLogSummaryDay] = "Dia"
	m[app.MessageLogSummaryMembers] = "Membros"
	m[app.MessageLogSummaryQueued] = "Na fila"
	m[app.MessageLogSummaryDelivered] = "Entregues"
	m[app.MessageLogSummaryRefused] = "Recusadas"
	m[app.LogReasonKey(app.LogReasonAccepted)] = "Aprovada pela pol\u00edtica da comunidade"
	for _, reason := range domain.RejectionReasons() {
		m[app.LogReasonKey(string(reason))] = "Motivo de " + string(reason)
	}
	m[app.LogReasonKey(string(domain.ReasonTooOld))] = "Vaga com mais de 30 dias"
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

func TestLogRendererFormatsPublishedEntryAsPostWithAllBlocks(t *testing.T) {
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

	got := renderer.RenderEntry(app.PublishedLogEntry(job, domain.LanguageEvaluation{}, 2, true))
	want := strings.Join([]string{
		"**[PT · BR] Senior · T-backend · Go | Acme**",
		"Role: Backend Developer\nCompany: Acme",
		"Level: Senior\nArea: T-backend\nContract: T-employee\nWork model: T-remote\nSalary: BRL 9000.00 / Month",
		"Country: BR\nPosting language: Portuguese",
		"Result: Published\nReason: Passed the community policy (accepted)\nNotifications queued: 2",
		"Job link: https://jobs.example/1\nApply link: https://jobs.example/1/apply",
	}, "\n\n")
	if got != want {
		t.Fatalf("RenderEntry:\n%s\n\nwant:\n%s", got, want)
	}

	warned := renderer.RenderEntry(app.PublishedLogEntry(job, domain.LanguageEvaluation{
		Reason: domain.ReasonLanguageWarning,
		Banned: []domain.ProgrammingLanguage{domain.LanguagePHP},
	}, 0, true))
	if !slices.Contains(strings.Split(warned, "\n"), "Reason: Names a language outside the community policy (language-warning)") ||
		!slices.Contains(strings.Split(warned, "\n"), "Notifications queued: 0") {
		t.Fatalf("warned entry mismatch:\n%s", warned)
	}

	unqueued := renderer.RenderEntry(app.PublishedLogEntry(job, domain.LanguageEvaluation{}, 0, false))
	if !slices.Contains(strings.Split(unqueued, "\n"), "Notifications queued: Unknown") {
		t.Fatalf("unqueued entry lacks unknown count:\n%s", unqueued)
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
		`**T-backend | @everyone \*\*x\*\* Line2**`,
		"Role: Unknown\nCompany: @everyone \\*\\*x\\*\\* Line2",
		"Level: Unknown\nArea: T-backend\nContract: Unknown\nWork model: Unknown\nSalary: Unknown",
		"Country: Unknown\nPosting language: Unknown",
		"Result: Rejected\nReason: Missing seniority level (level-missing)",
		"Job link: https://jobs.example/bad\nApply link: Unknown",
	}, "\n\n")
	if got != want {
		t.Fatalf("RenderEntry:\n%s\n\nwant:\n%s", got, want)
	}

	minimal := renderer.RenderEntry(app.RejectedCandidateLogEntry(
		app.RawJob{SourceName: "fake", SourceURL: "https://jobs.example/min"},
		domain.JobCandidate{},
		domain.ReasonTitleMissing,
	))
	if !strings.HasPrefix(minimal, "**Unknown**\n\nRole: Unknown\nCompany: Unknown") {
		t.Fatalf("minimal rejected entry = \n%s", minimal)
	}
}

func TestLogRendererRejectsNonHTTPAndOverBoundLinksAndTruncatesLongRoleAndCompany(t *testing.T) {
	renderer, err := app.NewLogRenderer(logEnglishMessages())
	if err != nil {
		t.Fatalf("NewLogRenderer: %v", err)
	}

	overSource := "https://jobs.example/" + strings.Repeat("a", domain.MaxSourceURLLength)
	overApply := "https://jobs.example/" + strings.Repeat("b", domain.MaxApplyLinkLength)
	longRole := strings.Repeat("R", domain.MaxTitleLength+10)
	longCompany := strings.Repeat("C", domain.MaxCompanyLength+10)

	entry := app.RejectedCandidateLogEntry(
		app.RawJob{SourceName: "fake", SourceURL: overSource},
		domain.JobCandidate{
			SourceURL: overSource,
			ApplyLink: "mailto:jobs@acme.example",
			Title:     longRole,
			Company:   longCompany,
		},
		domain.ReasonSourceURLTooLong,
	)
	rendered := renderer.RenderEntry(entry)
	lines := strings.Split(rendered, "\n")
	wantRole := strings.Repeat("R", domain.MaxTitleLength-1) + "\u2026"
	if !slices.Contains(lines, "Role: "+wantRole) {
		t.Fatalf("missing truncated role in:\n%s", rendered)
	}
	wantCompany := strings.Repeat("C", domain.MaxCompanyLength-1) + "\u2026"
	if !slices.Contains(lines, "Company: "+wantCompany) {
		t.Fatalf("missing truncated company in:\n%s", rendered)
	}
	if !slices.Contains(lines, "Job link: Unknown") {
		t.Fatalf("missing unknown job link in:\n%s", rendered)
	}
	if !slices.Contains(lines, "Apply link: Unknown") {
		t.Fatalf("missing unknown apply link in:\n%s", rendered)
	}

	overApplyEntry := app.RejectedCandidateLogEntry(
		app.RawJob{SourceName: "fake", SourceURL: "https://jobs.example/1"},
		domain.JobCandidate{ApplyLink: overApply},
		domain.ReasonApplyLinkTooLong,
	)
	applyLines := strings.Split(renderer.RenderEntry(overApplyEntry), "\n")
	if !slices.Contains(applyLines, "Apply link: Unknown") {
		t.Fatalf("over-bound apply link missing Unknown in:\n%v", applyLines)
	}

	maxSource := "https://jobs.example/" + strings.Repeat("s", domain.MaxSourceURLLength-len("https://jobs.example/"))
	maxApply := "https://apply.example/" + strings.Repeat("a", domain.MaxApplyLinkLength-len("https://apply.example/"))
	maxJob, err := domain.NewJob(domain.JobCandidate{
		Title:          strings.Repeat("T", domain.MaxTitleLength),
		Company:        strings.Repeat("C", domain.MaxCompanyLength),
		SourceName:     "fake",
		SourceURL:      maxSource,
		ApplyLink:      maxApply,
		ContractType:   domain.ContractEmployee,
		WorkModel:      domain.WorkModelRemote,
		Area:           domain.AreaBackend,
		Level:          domain.LevelSenior,
		Salary:         salaryOf(t, "BRL", 900000, 1200000, domain.PeriodMonth),
		Location:       domain.RemoteLocation(domain.WorldwideScope()),
		Language:       languageOf(t, "pt-BR"),
		StackLanguages: []domain.ProgrammingLanguage{domain.LanguageGo, domain.LanguagePython, domain.LanguageTypeScript},
		PublishedAt:    time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("NewJob max: %v", err)
	}
	maxMsg := renderer.RenderEntry(app.PublishedLogEntry(maxJob, domain.LanguageEvaluation{
		Reason: domain.ReasonLanguageWarning,
		Banned: []domain.ProgrammingLanguage{domain.LanguagePHP},
	}, 99, true))
	if n := len(utf16.Encode([]rune(maxMsg))); n > 2000 {
		t.Fatalf("max message has %d UTF-16 units, limit is 2000", n)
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
		"**[PT · Mundo] S\u00eanior · T-backend · Go | Acme**",
		"Cargo: Backend Developer",
		"Empresa: Acme",
		"Link para se candidatar: Desconhecido",
		"Resultado: Rejeitada",
		"Motivo: Vaga com mais de 30 dias (too-old)",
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

func TestLogRendererNamesTheSourceInTheIntroOfItsBatch(t *testing.T) {
	renderer, err := app.NewLogRenderer(logEnglishMessages())
	if err != nil {
		t.Fatalf("NewLogRenderer: %v", err)
	}
	entry := app.LogEntry{Result: app.LogResultRejected, Reason: string(domain.ReasonStale)}

	batch := renderer.RenderBatch("some_source", []app.LogEntry{entry})

	if batch.Source != "some_source" || batch.Intro != `Results of some\_source` {
		t.Fatalf("batch = %q with intro %q, want the name escaped in the intro only", batch.Source, batch.Intro)
	}
	if !slices.Equal(batch.Entries, []string{renderer.RenderEntry(entry)}) {
		t.Fatalf("entries = %v, want the rendered entry", batch.Entries)
	}
}

func TestLogRendererProducesOneMessagePerEntry(t *testing.T) {
	renderer, err := app.NewLogRenderer(logEnglishMessages())
	if err != nil {
		t.Fatalf("NewLogRenderer: %v", err)
	}
	if msgs := renderer.RenderMessages(nil); len(msgs) != 0 {
		t.Fatalf("RenderMessages(nil) = %v, want empty", msgs)
	}

	var entries []app.LogEntry
	for i := range 3 {
		c := candidateFor(t, "https://jobs.example/"+string(rune('a'+i)), domain.LanguageGo)
		job, err := domain.NewJob(c.JobCandidate)
		if err != nil {
			t.Fatalf("NewJob: %v", err)
		}
		entries = append(entries, app.PublishedLogEntry(job, domain.LanguageEvaluation{}, i, true))
	}

	msgs := renderer.RenderMessages(entries)
	if len(msgs) != len(entries) {
		t.Fatalf("RenderMessages returned %d messages, want %d (one per entry)", len(msgs), len(entries))
	}
	for i, entry := range entries {
		if n := len(utf16.Encode([]rune(msgs[i]))); n > 2000 {
			t.Fatalf("message %d has %d UTF-16 units, limit is 2000", i, n)
		}
		if msgs[i] != renderer.RenderEntry(entry) {
			t.Fatalf("message %d mismatch:\ngot:\n%s\n\nwant:\n%s", i, msgs[i], renderer.RenderEntry(entry))
		}
	}
}
