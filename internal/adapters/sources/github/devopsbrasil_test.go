package github_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"vacant/internal/adapters/sources/github"
	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

func newTestDevOpsBrasilExtractor(t *testing.T) *github.DevOpsBrasilExtractor {
	t.Helper()
	extractor, policy := newTestDevOpsBrasilExtractorWithPolicy(t)
	if reflect.ValueOf(policy).IsZero() {
		t.Fatal("loaded policy is zero")
	}
	return extractor
}

func newTestDevOpsBrasilExtractorWithPolicy(t *testing.T) (*github.DevOpsBrasilExtractor, domain.LanguagePolicy) {
	t.Helper()
	stack, classifier, policy := loadBackendBRDeps(t)
	extractor, err := github.NewDevOpsBrasilExtractor(stack, classifier)
	if err != nil {
		t.Fatalf("NewDevOpsBrasilExtractor: %v", err)
	}
	return extractor, policy
}

func devOpsBrasilRaw(title, body string, labels ...string) app.RawJob {
	return app.RawJob{
		SourceName:  "github:DevOps-Brasil/Vagas",
		SourceURL:   "https://jobs.example/issues/9501",
		Number:      9501,
		Title:       title,
		Body:        body,
		Labels:      labels,
		PublishedAt: time.Date(2026, time.November, 20, 12, 0, 0, 0, time.UTC),
	}
}

func extractDevOpsCandidateAndJob(
	t *testing.T, extractor *github.DevOpsBrasilExtractor, raw app.RawJob,
) (app.Candidate, domain.Job) {
	t.Helper()
	candidate, err := extractor.Extract(raw)
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	job, err := domain.NewJob(candidate.JobCandidate)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	return candidate, job
}

func extractDevOpsJob(t *testing.T, extractor *github.DevOpsBrasilExtractor, raw app.RawJob) domain.Job {
	t.Helper()
	candidate, job := extractDevOpsCandidateAndJob(t, extractor, raw)
	if candidate.Title != job.Title() {
		t.Fatalf("candidate title %q != job title %q", candidate.Title, job.Title())
	}
	return job
}

func rejectDevOpsReason(
	t *testing.T, extractor *github.DevOpsBrasilExtractor, raw app.RawJob, want domain.RejectionReason,
) {
	t.Helper()
	candidate, err := extractor.Extract(raw)
	if err != nil {
		t.Fatalf("Extract(%q): %v", raw.Title, err)
	}
	job, err := domain.NewJob(candidate.JobCandidate)
	var jobErr *domain.JobError
	if !errors.As(err, &jobErr) || (want != "" && jobErr.Reason != want) {
		t.Fatalf("NewJob(%q) = (%+v, %v), want reason %q", raw.Title, job, err, want)
	}
}

func TestNewDevOpsBrasilExtractorRejectsMissingDependencies(t *testing.T) {
	stack, classifier, policy := loadBackendBRDeps(t)
	if reflect.ValueOf(policy).IsZero() {
		t.Fatal("loaded policy is zero")
	}

	if got, err := github.NewDevOpsBrasilExtractor(nil, classifier); !errors.Is(err, github.ErrInvalidExtractorConfig) || got != nil {
		t.Fatalf("NewDevOpsBrasilExtractor(nil, classifier) = %v, %v; want ErrInvalidExtractorConfig", got, err)
	}
	if got, err := github.NewDevOpsBrasilExtractor(stack, nil); !errors.Is(err, github.ErrInvalidExtractorConfig) || got != nil {
		t.Fatalf("NewDevOpsBrasilExtractor(stack, nil) = %v, %v; want ErrInvalidExtractorConfig", got, err)
	}
}

func TestDevOpsBrasilExtractorBuildsCandidateAndAllowsSalaryWithoutPeriodFromFixture(t *testing.T) {
	extractor, policy := newTestDevOpsBrasilExtractorWithPolicy(t)
	raws := fetchFromFixture(t, "devopsbrasil-issues.json")
	if len(raws) != 3 {
		t.Fatalf("fetched = %d raw jobs, want 3", len(raws))
	}

	candidate, job := extractDevOpsCandidateAndJob(t, extractor, raws[0])

	if job.Title() != "Engenheiro(a) SRE" {
		t.Errorf("title = %q, want Engenheiro(a) SRE", job.Title())
	}
	if job.Company() != "Empresa Alfa" {
		t.Errorf("company = %q, want Empresa Alfa", job.Company())
	}
	if job.Level() != domain.LevelMid {
		t.Errorf("level = %q, want mid", job.Level())
	}
	if job.ContractType() != domain.ContractEmployee {
		t.Errorf("contract = %q, want employee", job.ContractType())
	}
	if job.WorkModel() != domain.WorkModelRemote {
		t.Errorf("work model = %q, want remote", job.WorkModel())
	}
	if job.Area() != domain.AreaInfraSRE {
		t.Errorf("area = %q, want infra-sre", job.Area())
	}
	scope, ok := job.Location().Scope()
	if !ok || scope.Kind() != domain.ScopeCountries || !slices.Equal(scope.Countries(), []domain.Country{mustBrazil(t)}) {
		t.Errorf("location = %+v, want remote scope [BR] from state label", job.Location())
	}
	if job.Language().Primary() != "pt" {
		t.Errorf("language = %q, want pt", job.Language().Primary())
	}
	if job.Salary().Kind() != domain.SalaryNone || job.Salary() != (domain.Salary{}) {
		t.Errorf("salary = %+v, want SalaryNone when period is missing", job.Salary())
	}
	if !slices.Equal(job.StackLanguages(), []domain.ProgrammingLanguage{domain.LanguageGo, domain.LanguageSQL}) {
		t.Errorf("stack = %v, want [Go SQL]", job.StackLanguages())
	}
	if job.ApplyLink() != "https://apply.example/vagas/alfa-sre" {
		t.Errorf("apply link = %q, want https://apply.example/vagas/alfa-sre", job.ApplyLink())
	}
	if !strings.Contains(job.Summary(), "Buscamos uma pessoa engenheira de confiabilidade") {
		t.Errorf("summary = %q, want job description text", job.Summary())
	}
	if strings.Contains(job.Summary(), "Esta \u00e9 uma vaga real") {
		t.Errorf("summary = %q, must not include confirmation checklist", job.Summary())
	}
	if eval := policy.Evaluate(job.Title(), job.Area(), job.StackLanguages(), candidate.Frameworks); eval.Reason != "" {
		t.Errorf("policy evaluation = %+v, want clean", eval)
	}
}

func TestDevOpsBrasilExtractorReadsSalariesWithPeriodAndFallbackApplyLinks(t *testing.T) {
	extractor := newTestDevOpsBrasilExtractor(t)
	raws := fetchFromFixture(t, "devopsbrasil-issues.json")

	hybrid := extractDevOpsJob(t, extractor, raws[1])
	if hybrid.Title() != "Engenheiro(a) DevOps" || hybrid.Company() != "Consultoria Beta" {
		t.Errorf("title/company = %q / %q", hybrid.Title(), hybrid.Company())
	}
	if hybrid.WorkModel() != domain.WorkModelHybrid || hybrid.Area() != domain.AreaDevops {
		t.Errorf("workModel/area = %q / %q", hybrid.WorkModel(), hybrid.Area())
	}
	if country, ok := hybrid.Location().Country(); !ok || country.Code() != "BR" {
		t.Errorf("hybrid location = %+v, want country BR", hybrid.Location())
	}
	if hybrid.Salary().Kind() != domain.SalaryRange ||
		hybrid.Salary().Min().Currency().Code() != "BRL" ||
		hybrid.Salary().Min().Amount() != 1200000 ||
		hybrid.Salary().Max().Amount() != 1600000 ||
		hybrid.Salary().Period() != domain.PeriodMonth {
		t.Errorf("hybrid salary = %+v, want BRL 12000.00..16000.00 / month", hybrid.Salary())
	}
	if hybrid.ApplyLink() != "https://apply.example/vagas/beta-devops" {
		t.Errorf("hybrid apply link = %q, want https://apply.example/vagas/beta-devops", hybrid.ApplyLink())
	}

	usd := extractDevOpsJob(t, extractor, raws[2])
	if usd.Area() != domain.AreaCloud || usd.Level() != domain.LevelJunior {
		t.Errorf("area/level = %q / %q", usd.Area(), usd.Level())
	}
	if usd.Salary().Kind() != domain.SalaryRange ||
		usd.Salary().Min().Currency().Code() != "USD" ||
		usd.Salary().Min().Amount() != 300000 ||
		usd.Salary().Max().Amount() != 450000 ||
		usd.Salary().Period() != domain.PeriodMonth {
		t.Errorf("usd salary = %+v, want USD 3000.00..4500.00 / month", usd.Salary())
	}
	if usd.ApplyLink() != "" {
		t.Errorf("usd apply link = %q, want empty for mailto", usd.ApplyLink())
	}
}

func TestDevOpsBrasilExtractorBuildsSalaryOnlyWhenCurrencyAndPeriodExist(t *testing.T) {
	extractor := newTestDevOpsBrasilExtractor(t)

	noPeriodCases := map[string]struct {
		currency string
		salary   string
	}{
		"gross range without period": {currency: "BRL", salary: "10.000 - 15.000 bruto"},
		"usd range without period":   {currency: "USD", salary: "4,000 - 6,000"},
		"symbol range no period":     {currency: "", salary: "R$ 8.000 a R$ 12.000 bruto"},
		"negotiable":                 {currency: "BRL", salary: "A combinar"},
		"unfilled":                   {currency: "BRL", salary: "_No response_"},
		"period without currency":    {currency: "", salary: "8.000 - 12.000 bruto por m\u00eas"},
	}
	for name, tc := range noPeriodCases {
		t.Run("none/"+name, func(t *testing.T) {
			raw := devOpsBrasilRaw(
				"[Engenheiro DevOps] Empresa Gama - Remoto",
				"### \U0001F3AF Cargo\n\nEngenheiro DevOps\n\n### \U0001F3E2 Empresa\n\nEmpresa Gama\n\n### \U0001F4CD Localiza\u00e7\u00e3o\n\nBrasil\n\n### \U0001F4B1 Moeda\n\n"+tc.currency+"\n\n### \U0001F4B0 Faixa Salarial\n\n"+tc.salary+"\n\n### \U0001F4CB Descri\u00e7\u00e3o da Vaga\n\nBuscamos pessoa engenheira para atuar em nossa equipe com infraestrutura e automa\u00e7\u00e3o.",
				"Pleno", "CLT", "Remoto", "SP", "DevOps",
			)
			job := extractDevOpsJob(t, extractor, raw)
			if job.Salary().Kind() != domain.SalaryNone || job.Salary() != (domain.Salary{}) {
				t.Fatalf("salary = %+v, want SalaryNone", job.Salary())
			}
		})
	}

	withPeriodCases := []struct {
		name     string
		currency string
		salary   string
		wantKind domain.SalaryKind
		wantCode string
		wantMin  int64
		wantMax  int64
		wantPer  domain.Period
	}{
		{"currency field gross monthly range", "BRL", "10.000 - 15.000 bruto por m\u00eas", domain.SalaryRange, "BRL", 1000000, 1500000, domain.PeriodMonth},
		{"currency field de..a monthly", "BRL", "De 8.000 a 12.000 mensal", domain.SalaryRange, "BRL", 800000, 1200000, domain.PeriodMonth},
		{"currency field slash mes", "BRL", "8.000 - 12.000/m\u00eas", domain.SalaryRange, "BRL", 800000, 1200000, domain.PeriodMonth},
		{"currency field kilo monthly", "BRL", "8k - 12k bruto por m\u00eas", domain.SalaryRange, "BRL", 800000, 1200000, domain.PeriodMonth},
		{"currency field hourly", "BRL", "120 por hora", domain.SalaryFixed, "BRL", 12000, 12000, domain.PeriodHour},
		{"currency field yearly", "USD", "120,000 per year", domain.SalaryFixed, "USD", 12000000, 12000000, domain.PeriodYear},
		{"inline eur monthly", "", "EUR 4,000 to 5,500 per month", domain.SalaryRange, "EUR", 400000, 550000, domain.PeriodMonth},
	}
	for _, tc := range withPeriodCases {
		t.Run("parsed/"+tc.name, func(t *testing.T) {
			raw := devOpsBrasilRaw(
				"[Engenheiro DevOps] Empresa Gama - Remoto",
				"### \U0001F3AF Cargo\n\nEngenheiro DevOps\n\n### \U0001F3E2 Empresa\n\nEmpresa Gama\n\n### \U0001F4CD Localiza\u00e7\u00e3o\n\nBrasil\n\n### \U0001F4B1 Moeda\n\n"+tc.currency+"\n\n### \U0001F4B0 Faixa Salarial\n\n"+tc.salary+"\n\n### \U0001F4CB Descri\u00e7\u00e3o da Vaga\n\nBuscamos pessoa engenheira para atuar em nossa equipe com infraestrutura e automa\u00e7\u00e3o.",
				"Pleno", "PJ", "Remoto", "SP", "DevOps",
			)
			job := extractDevOpsJob(t, extractor, raw)
			s := job.Salary()
			if s.Kind() != tc.wantKind || s.Min().Currency().Code() != tc.wantCode ||
				s.Min().Amount() != tc.wantMin || s.Max().Amount() != tc.wantMax || s.Period() != tc.wantPer {
				t.Fatalf("salary = %+v, want kind=%s %s %d..%d / %s",
					s, tc.wantKind, tc.wantCode, tc.wantMin, tc.wantMax, tc.wantPer)
			}
		})
	}
}

func TestDevOpsBrasilExtractorDropsContactDataBeforeCandidateExists(t *testing.T) {
	extractor := newTestDevOpsBrasilExtractor(t)
	raws := fetchFromFixture(t, "devopsbrasil-contact.json")
	if len(raws) != 2 {
		t.Fatalf("fetched = %d, want 2", len(raws))
	}

	job := extractDevOpsJob(t, extractor, raws[0])

	if job.Salary().Kind() != domain.SalaryFixed || job.Salary().Min().Amount() != 10000 || job.Salary().Period() != domain.PeriodHour {
		t.Errorf("salary = %+v, want fixed 100 BRL/hour", job.Salary())
	}
	if job.ApplyLink() != "https://apply.example/delta-devops" {
		t.Errorf("apply link = %q, want https://apply.example/delta-devops", job.ApplyLink())
	}

	allText := strings.Join([]string{
		job.Title(), job.Company(), job.Summary(), job.ApplyLink(),
	}, "\n")
	forbidden := []string{
		"@recrutamento-delta", "@coord-delta",
		"contato@delta.example",
		"90000-0000", "90000",
		"/in/exemplo-recrutamento", "exemplo-recrutamento", "exemplo_delta", "5511900000000",
	}
	for _, token := range forbidden {
		if strings.Contains(allText, token) {
			t.Errorf("candidate leaked contact token %q in %q", token, allText)
		}
	}

	profileOnly := extractDevOpsJob(t, extractor, raws[1])
	if profileOnly.ApplyLink() != "" {
		t.Errorf("profile-only apply link = %q, want empty", profileOnly.ApplyLink())
	}
}

func TestDevOpsBrasilExtractorDropsNonHTTPAndProfileApplyLinks(t *testing.T) {
	extractor := newTestDevOpsBrasilExtractor(t)
	cases := map[string]string{
		"mailto":     "mailto:vagas@acme.example",
		"javascript": "javascript:alert(1)",
		"tel":        "tel:+5511900000000",
		"plain text": "Enviar mensagem privada",
		"empty":      "_No response_",
	}
	for name, applyText := range cases {
		t.Run(name, func(t *testing.T) {
			raw := devOpsBrasilRaw(
				"[Engenheiro DevOps] Empresa Epsilon - Remoto",
				"### Cargo\n\nEngenheiro DevOps\n\n### Empresa\n\nEmpresa Epsilon\n\n### Localiza\u00e7\u00e3o\n\nBrasil\n\n### Descri\u00e7\u00e3o da Vaga\n\nEstamos buscando pessoa engenheira para trabalhar em nossa equipe com infraestrutura.\n\n### Como se candidatar\n\n"+applyText,
				"Pleno", "CLT", "Remoto", "DevOps",
			)
			job := extractDevOpsJob(t, extractor, raw)
			if job.ApplyLink() != "" {
				t.Fatalf("apply link = %q, want empty for %q", job.ApplyLink(), applyText)
			}
		})
	}
}

func TestDevOpsBrasilExtractorResolvesLocationFromFormAndStateLabels(t *testing.T) {
	extractor := newTestDevOpsBrasilExtractor(t)

	for _, tc := range []struct {
		name      string
		workModel string
		location  string
		labels    []string
	}{
		{"state label RJ when form says Remoto", "Remoto", "Remoto", []string{"Pleno", "CLT", "Remoto", "RJ", "DevOps"}},
		{"state label GO uppercase", "Remoto", "Remoto", []string{"Pleno", "CLT", "Remoto", "GO", "DevOps"}},
		{"Brasil label when location empty", "Remoto", "_No response_", []string{"Pleno", "CLT", "Remoto", "Brasil", "DevOps"}},
		{"Brasil inteiro in form", "Remoto", "Brasil inteiro", []string{"Pleno", "PJ", "Remoto", "DevOps"}},
		{"hybrid city and state in form", "H\u00edbrido", "Belo Horizonte - MG", []string{"Pleno", "CLT", "H\u00edbrido", "DevOps"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := devOpsBrasilRaw(
				"[Engenheiro DevOps] Empresa Zeta - Local",
				"### Cargo\n\nEngenheiro DevOps\n\n### Empresa\n\nEmpresa Zeta\n\n### Modalidade de Trabalho\n\n"+tc.workModel+"\n\n### Localiza\u00e7\u00e3o\n\n"+tc.location+"\n\n### Descri\u00e7\u00e3o da Vaga\n\nAtuar em nossa equipe com infraestrutura e automa\u00e7\u00e3o.",
				tc.labels...,
			)
			job := extractDevOpsJob(t, extractor, raw)
			if tc.workModel == "Remoto" {
				scope, ok := job.Location().Scope()
				if !ok || scope.Kind() != domain.ScopeCountries || !slices.Equal(scope.Countries(), []domain.Country{mustBrazil(t)}) {
					t.Fatalf("location = %+v, want remote [BR]", job.Location())
				}
				return
			}
			if country, ok := job.Location().Country(); !ok || country.Code() != "BR" {
				t.Fatalf("location = %+v, want country BR", job.Location())
			}
		})
	}

	worldwide := devOpsBrasilRaw(
		"[Engenheiro DevOps] Empresa Zeta - Remoto",
		"### Cargo\n\nEngenheiro DevOps\n\n### Empresa\n\nEmpresa Zeta\n\n### Localiza\u00e7\u00e3o\n\nQualquer lugar do mundo\n\n### Descri\u00e7\u00e3o da Vaga\n\nAtuar em nossa equipe com infraestrutura e automa\u00e7\u00e3o.",
		"Pleno", "PJ", "Remoto", "Internacion\x61l", "DevOps",
	)
	if scope, ok := extractDevOpsJob(t, extractor, worldwide).Location().Scope(); !ok || scope.Kind() != domain.ScopeWorldwide {
		t.Fatalf("worldwide location = %+v", scope)
	}

	latam := devOpsBrasilRaw(
		"[Engenheiro DevOps] Empresa Zeta - Remoto",
		"### Cargo\n\nEngenheiro DevOps\n\n### Empresa\n\nEmpresa Zeta\n\n### Localiza\u00e7\u00e3o\n\nAm\u00e9rica Latina\n\n### Descri\u00e7\u00e3o da Vaga\n\nAtuar em nossa equipe com infraestrutura e automa\u00e7\u00e3o.",
		"Pleno", "PJ", "Remoto", "Internacion\x61l", "DevOps",
	)
	if scope, ok := extractDevOpsJob(t, extractor, latam).Location().Scope(); !ok || scope.Kind() != domain.ScopeRegion || scope.Region() != domain.RegionLatam {
		t.Fatalf("latam location = %+v", scope)
	}

	goLanguageNotState := devOpsBrasilRaw(
		"[Engenheiro DevOps] Empresa Zeta - Remoto",
		"### Cargo\n\nEngenheiro DevOps\n\n### Empresa\n\nEmpresa Zeta\n\n### Localiza\u00e7\u00e3o\n\nRemoto\n\n### Descri\u00e7\u00e3o da Vaga\n\nAtuar em nossa equipe com infraestrutura e automa\u00e7\u00e3o.",
		"Pleno", "PJ", "Remoto", "Go", "DevOps",
	)
	if loc := extractDevOpsJob(t, extractor, goLanguageNotState).Location(); !loc.IsZero() {
		t.Fatalf("goLanguageNotState location = %+v, want zero", loc)
	}

	foreign := devOpsBrasilRaw(
		"[Engenheiro DevOps] Empresa Zeta - Remoto",
		"### Cargo\n\nEngenheiro DevOps\n\n### Empresa\n\nEmpresa Zeta\n\n### Localiza\u00e7\u00e3o\n\nEstados Unidos\n\n### Descri\u00e7\u00e3o da Vaga\n\nAtuar em nossa equipe com infraestrutura e automa\u00e7\u00e3o.",
		"Pleno", "PJ", "Remoto", "Internacion\x61l", "DevOps",
	)
	rejectDevOpsReason(t, extractor, foreign, domain.ReasonRemoteNotOpenToBrazil)
}

func TestDevOpsBrasilExtractorHandlesSectionsConflictsAndSummaryBounds(t *testing.T) {
	extractor, policy := newTestDevOpsBrasilExtractorWithPolicy(t)

	longDesc := strings.Repeat("\U0001F600 ", 600) + "Buscamos pessoa engenheira para atuar em nossa equipe."
	body := strings.Join([]string{
		"<!-- template comment -->",
		"### \U0001F3AF Cargo",
		"Especialista DevOps",
		"### \U0001F3E2 Empresa",
		"Empresa Theta",
		"### \U0001F4CA N\u00edvel de Experi\u00eancia",
		"Especialista/Staff",
		"### \U0001F3E0 Modalidade de Trabalho",
		"Presencial",
		"### \U0001F4CD Localiza\u00e7\u00e3o",
		"Lisboa, Portugal",
		"### \U0001F4DD Tipo de Contrata\u00e7\u00e3o",
		"Freelancer",
		"### \U0001F4CB Descri\u00e7\u00e3o da Vaga",
		longDesc,
	}, "\r\n")
	job := extractDevOpsJob(t, extractor, devOpsBrasilRaw("Vaga", body))
	if job.Level() != domain.LevelSpecialist || job.ContractType() != domain.ContractContractor || job.WorkModel() != domain.WorkModelOnsite {
		t.Errorf("classification = %s %s %s", job.Level(), job.ContractType(), job.WorkModel())
	}
	if country, ok := job.Location().Country(); !ok || country.Code() != "PT" {
		t.Errorf("location = %+v, want PT", job.Location())
	}
	if units := len(utf16.Encode([]rune(job.Summary()))); units > domain.MaxSummaryLength || !strings.HasSuffix(job.Summary(), "\u2026") {
		t.Errorf("summary length = %d, summary = %q", units, job.Summary())
	}

	summaryBody := strings.Join([]string{
		"### \U0001F4CB Descri\u00e7\u00e3o da Vaga",
		"#### Atividades",
		"Atuar em nossa equipe com **Kubernetes**.",
		"",
		"- Automacao de deploy",
		"- Observabilidade",
		"### \U0001F4CD Localiza\u00e7\u00e3o",
		"Brasil",
		"### \U0001F4DD Tipo de Contrata\u00e7\u00e3o",
		"CLT",
	}, "\n")
	summaryJob := extractDevOpsJob(t, extractor, devOpsBrasilRaw("[Remoto] Engenheiro DevOps na Empresa Theta", summaryBody, "Pleno", "CLT", "Remoto"))
	wantSummary := "Atividades\nAtuar em nossa equipe com Kubernetes.\n\n- Automacao de deploy\n- Observabilidade"
	if summaryJob.Summary() != wantSummary {
		t.Fatalf("summary = %q, want %q", summaryJob.Summary(), wantSummary)
	}

	ambiguousContract := devOpsBrasilRaw(
		"[Engenheiro DevOps] Empresa Theta - SP",
		"### Cargo\n\nEngenheiro DevOps\n\n### Empresa\n\nEmpresa Theta\n\n### Tipo de Contrata\u00e7\u00e3o\n\nCLT ou PJ\n\n### Localiza\u00e7\u00e3o\n\nS\u00e3o Paulo/SP\n\n### Descri\u00e7\u00e3o da Vaga\n\nAtuar em nossa equipe com infraestrutura e automa\u00e7\u00e3o.",
		"Pleno", "CLT", "PJ", "Remoto", "SP", "DevOps",
	)
	if ct := extractDevOpsJob(t, extractor, ambiguousContract).ContractType(); ct != "" {
		t.Fatalf("ambiguousContract contract type = %q, want empty", ct)
	}

	freeform := devOpsBrasilRaw(
		"[Remoto] Engenheiro DevOps na Empresa Theta",
		"Texto livre sem secoes do formulario.",
		"Pleno", "CLT", "Remoto", "SP", "DevOps",
	)
	rejectDevOpsReason(t, extractor, freeform, domain.ReasonTitleMissing)

	raws := fetchFromFixture(t, "devopsbrasil-issues.json")
	source := testkit.NewFakeSource("github:DevOps-Brasil/Vagas", []app.RawJob{raws[0], freeform}, nil)
	repo := testkit.NewFakeRepository()
	pub := testkit.NewFakePublisher()
	renderer, err := app.NewPostRenderer(testPostMessages())
	if err != nil {
		t.Fatalf("NewPostRenderer: %v", err)
	}
	publish := app.NewPublishJob(testkit.FixedRenderer(renderer), repo, pub, nil)
	collect := app.NewCollectJobs(
		[]app.JobSource{source}, extractor.Extract, policy, repo, publish, nil,
		testkit.NewFakeClock(time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)), nil)

	report, err := collect.Run(context.Background())

	if err != nil {
		t.Fatalf("CollectJobs.Run: %v", err)
	}
	if len(report.Sources) != 1 || report.Sources[0].Published != 1 || report.Sources[0].Rejected != 1 || report.Sources[0].Failed != 0 {
		t.Fatalf("report = %+v, want 1 published, 1 rejected, 0 failed", report)
	}
}

func TestDevOpsBrasilExtractorCoversAreaCurrencyAndFallbackBranches(t *testing.T) {
	extractor := newTestDevOpsBrasilExtractor(t)

	for _, tc := range []struct {
		name   string
		title  string
		body   string
		labels []string
		want   domain.Area
	}{
		{
			name:   "area from title bracket tag when cargo is generic",
			title:  "[SRE] Empresa Iota - Remoto",
			body:   "### Cargo\n\nPlatform Engineer\n\n### Empresa\n\nEmpresa Iota\n\n### Localiza\u00e7\u00e3o\n\nBrasil\n\n### Descri\u00e7\u00e3o da Vaga\n\nBuscamos pessoa para atuar em nossa equipe de engenharia de plataforma.",
			labels: []string{"Pleno", "CLT", "Remoto"},
			want:   domain.AreaInfraSRE,
		},
		{
			name:   "area from unambiguous label",
			title:  "[Platform Engineer] Empresa Iota - Remoto",
			body:   "### Cargo\n\nPlatform Engineer\n\n### Empresa\n\nEmpresa Iota\n\n### Localiza\u00e7\u00e3o\n\nBrasil\n\n### Descri\u00e7\u00e3o da Vaga\n\nBuscamos pessoa para atuar em nossa equipe de engenharia de plataforma.",
			labels: []string{"Pleno", "CLT", "Remoto", "Security"},
			want:   domain.AreaSecurity,
		},
		{
			name:   "software engineer kept when labels have no area",
			title:  "[Engenheiro de Software] Empresa Iota - Remoto",
			body:   "### Cargo\n\nEngenheiro de Software\n\n### Empresa\n\nEmpresa Iota\n\n### Localiza\u00e7\u00e3o\n\nBrasil\n\n### Descri\u00e7\u00e3o da Vaga\n\nBuscamos pessoa para atuar em nossa equipe de engenharia de plataforma.",
			labels: []string{"Pleno", "CLT", "Remoto"},
			want:   domain.AreaSoftwareEngineer,
		},
		{
			name:   "area from description fallback",
			title:  "[Platform Engineer] Empresa Iota - Remoto",
			body:   "### Cargo\n\nPlatform Engineer\n\n### Empresa\n\nEmpresa Iota\n\n### Localiza\u00e7\u00e3o\n\nBrasil\n\n### Descri\u00e7\u00e3o da Vaga\n\nBuscamos pessoa para atuar em nossa equipe de DevOps e automa\u00e7\u00e3o.\n\n### Labels\n\nIgnorada",
			labels: []string{"Pleno", "CLT", "Remoto"},
			want:   domain.AreaDevops,
		},
		{
			name:   "first area in title beats later area and security labels or description",
			title:  "[Remoto] DevOps / Cloud Infrastructure Engineer na Empresa Iota",
			body:   "### Empresa\n\nEmpresa Iota\n\n### Localiza\u00e7\u00e3o\n\nBrasil\n\n### Descri\u00e7\u00e3o da Vaga\n\nAtuar com security e compliance em nossa equipe.",
			labels: []string{"Pleno", "CLT", "Remoto", "Security"},
			want:   domain.AreaDevops,
		},
		{
			name:   "first area in title wins regardless of catalog order",
			title:  "[Remoto] SRE / DevOps Engineer na Empresa Iota",
			body:   "### Empresa\n\nEmpresa Iota\n\n### Localiza\u00e7\u00e3o\n\nBrasil\n\n### Descri\u00e7\u00e3o da Vaga\n\nAtuar em nossa equipe de plataforma.",
			labels: []string{"Pleno", "CLT", "Remoto"},
			want:   domain.AreaInfraSRE,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			job := extractDevOpsJob(t, extractor, devOpsBrasilRaw(tc.title, tc.body, tc.labels...))
			if job.Area() != tc.want {
				t.Fatalf("area = %q, want %q", job.Area(), tc.want)
			}
		})
	}

	roleFromTitleBracket := devOpsBrasilRaw(
		"[Engenheiro DevOps] Empresa Kappa - Remoto",
		"### Empresa\n\nEmpresa Kappa\n\n### Localiza\u00e7\u00e3o\n\nBrasil\n\n### Requisitos T\u00e9cnicos\n\nExperi\u00eancia com Kubernetes e automa\u00e7\u00e3o em nossa equipe.",
		"Pleno", "CLT", "Remoto",
	)
	jobBracketRole := extractDevOpsJob(t, extractor, roleFromTitleBracket)
	if jobBracketRole.Title() != "Engenheiro DevOps" {
		t.Errorf("title = %q, want Engenheiro DevOps", jobBracketRole.Title())
	}

	roleFromTitleNA := devOpsBrasilRaw(
		"[Remoto] Engenheiro SRE na Empresa Kappa",
		"### Empresa\n\nEmpresa Kappa\n\n### Localiza\u00e7\u00e3o\n\nBrasil\n\n### Benef\u00edcios\n\nPlano de sa\u00fade.\n\n### Descri\u00e7\u00e3o da Vaga\n\nBuscamos pessoa engenheira para nossa equipe.",
		"Pleno", "CLT",
	)
	jobNARole := extractDevOpsJob(t, extractor, roleFromTitleNA)
	if jobNARole.Title() != "Engenheiro SRE" || jobNARole.Area() != domain.AreaInfraSRE {
		t.Errorf("title/area = %q / %q", jobNARole.Title(), jobNARole.Area())
	}

	for _, tc := range []struct {
		name     string
		currency string
		salary   string
		wantKind domain.SalaryKind
		wantCode string
	}{
		{"symbol currency field", "R$", "9.000 por m\u00eas", domain.SalaryFixed, "BRL"},
		{"annotated currency field", "EUR (Euro)", "4,000 - 5,000 per month", domain.SalaryRange, "EUR"},
		{"unknown currency field", "XYZ", "9.000 por m\u00eas", domain.SalaryNone, ""},
		{"explicit USD invalid range not overwritten by BRL", "BRL", "USD 10.000 a 5.000 por m\u00eas", domain.SalaryNone, ""},
		{"multiline with fallback currency", "USD", "A combinar\n4,000 per month", domain.SalaryFixed, "USD"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := devOpsBrasilRaw(
				"[Engenheiro DevOps] Empresa Lambda - Remoto",
				"### Cargo\n\nEngenheiro DevOps\n\n### Empresa\n\nEmpresa Lambda\n\n### Localiza\u00e7\u00e3o\n\nBrasil\n\n### Moeda\n\n"+tc.currency+"\n\n### Faixa Salarial\n\n"+tc.salary+"\n\n### Descri\u00e7\u00e3o da Vaga\n\nAtuar em nossa equipe com infraestrutura e automa\u00e7\u00e3o.",
				"Pleno", "PJ", "Remoto", "DevOps",
			)
			job := extractDevOpsJob(t, extractor, raw)
			if job.Salary().Kind() != tc.wantKind {
				t.Fatalf("salary kind = %q, want %q (%+v)", job.Salary().Kind(), tc.wantKind, job.Salary())
			}
			if tc.wantCode != "" && job.Salary().Min().Currency().Code() != tc.wantCode {
				t.Fatalf("currency = %q, want %q", job.Salary().Min().Currency().Code(), tc.wantCode)
			}
		})
	}

	europeWithStrayUF := devOpsBrasilRaw(
		"[Engenheiro DevOps] Empresa Lambda - Europa",
		"### Cargo\n\nEngenheiro DevOps\n\n### Empresa\n\nEmpresa Lambda\n\n### Localiza\u00e7\u00e3o\n\nEuropa\n\n### Descri\u00e7\u00e3o da Vaga\n\nAtuar em nossa equipe com infraestrutura.",
		"Pleno", "PJ", "Remoto", "SP", "DevOps",
	)
	rejectDevOpsReason(t, extractor, europeWithStrayUF, domain.ReasonRemoteNotOpenToBrazil)

	for _, locText := range []string{"SP ou Europa", "S\u00e3o Paulo ou Europa"} {
		brazilOrEurope := devOpsBrasilRaw(
			"[Engenheiro DevOps] Empresa Lambda - Remoto",
			"### Cargo\n\nEngenheiro DevOps\n\n### Empresa\n\nEmpresa Lambda\n\n### Localiza\u00e7\u00e3o\n\n"+locText+"\n\n### Descri\u00e7\u00e3o da Vaga\n\nAtuar em nossa equipe com infraestrutura.",
			"Pleno", "PJ", "Remoto", "DevOps",
		)
		jobBrazilOrEurope := extractDevOpsJob(t, extractor, brazilOrEurope)
		scope, ok := jobBrazilOrEurope.Location().Scope()
		if !ok || scope.Kind() != domain.ScopeCountries || !slices.Equal(scope.Countries(), []domain.Country{mustBrazil(t)}) {
			t.Fatalf("location for %q = %+v, want remote scope [BR]", locText, jobBrazilOrEurope.Location())
		}
	}

	onsiteEuropeWithStrayUF := devOpsBrasilRaw(
		"[Engenheiro DevOps] Empresa Lambda - Europa",
		"### Cargo\n\nEngenheiro DevOps\n\n### Empresa\n\nEmpresa Lambda\n\n### Localiza\u00e7\u00e3o\n\nEuropa\n\n### Descri\u00e7\u00e3o da Vaga\n\nAtuar em nossa equipe com infraestrutura.",
		"Pleno", "PJ", "Presencial", "SP", "DevOps",
	)
	if loc := extractDevOpsJob(t, extractor, onsiteEuropeWithStrayUF).Location(); !loc.IsZero() {
		t.Fatalf("onsiteEuropeWithStrayUF location = %+v, want zero", loc)
	}

	noArea := devOpsBrasilRaw(
		"[Platform Engineer] Empresa Lambda - Remoto",
		"### Cargo\n\nPlatform Engineer\n\n### Empresa\n\nEmpresa Lambda\n\n### Localiza\u00e7\u00e3o\n\nBrasil\n\n### Descri\u00e7\u00e3o da Vaga\n\nAtuar em nossa equipe com plataformas.",
		"Pleno", "PJ", "Remoto",
	)
	rejectDevOpsReason(t, extractor, noArea, domain.ReasonAreaMissing)
}
