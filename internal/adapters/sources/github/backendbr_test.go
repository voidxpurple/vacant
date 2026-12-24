package github_test

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"vacant/internal/adapters/config"
	"vacant/internal/adapters/sources/github"
	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

const (
	aliasesContractPath = "../../../../specs/003-job-model/contracts/aliases.yaml"
	policyContractPath  = "../../../../specs/003-job-model/contracts/language-policy.yaml"
)

func testPostMessages() app.Messages {
	messages := testkit.TagMessages()
	for _, key := range app.PostMessageKeys() {
		if messages[key] == "" {
			messages[key] = key
		}
	}
	for _, level := range domain.Levels() {
		key := app.RoleKey(app.RoleKindLevel, string(level))
		messages[key] = key
	}
	messages[app.MessageLanguageWarning] = "warning: {languages}"
	messages[app.MessageLocale] = "en"
	messages[app.MessageDateFormat] = "01/02/2006"
	return messages
}

func loadBackendBRDeps(t *testing.T) (*app.StackDetector, *app.Classifier, domain.LanguagePolicy) {
	t.Helper()
	ctx := context.Background()
	stackAliases, err := config.LoadStackAliases(ctx, aliasesContractPath)
	if err != nil {
		t.Fatalf("LoadStackAliases: %v", err)
	}
	stack, err := app.NewStackDetector(stackAliases)
	if err != nil {
		t.Fatalf("NewStackDetector: %v", err)
	}
	classifierAliases, err := config.LoadClassifierAliases(ctx, aliasesContractPath)
	if err != nil {
		t.Fatalf("LoadClassifierAliases: %v", err)
	}
	classifier, err := app.NewClassifier(classifierAliases)
	if err != nil {
		t.Fatalf("NewClassifier: %v", err)
	}
	policy, err := config.LoadLanguagePolicy(ctx, policyContractPath)
	if err != nil {
		t.Fatalf("LoadLanguagePolicy: %v", err)
	}
	return stack, classifier, policy
}

func newTestBackendBRExtractor(t *testing.T) *github.BackendBRExtractor {
	t.Helper()
	extractor, policy := newTestBackendBRExtractorWithPolicy(t)
	if reflect.ValueOf(policy).IsZero() {
		t.Fatal("loaded policy is zero")
	}
	return extractor
}

func newTestBackendBRExtractorWithPolicy(t *testing.T) (*github.BackendBRExtractor, domain.LanguagePolicy) {
	t.Helper()
	stack, classifier, policy := loadBackendBRDeps(t)
	extractor, err := github.NewBackendBRExtractor(stack, classifier)
	if err != nil {
		t.Fatalf("NewBackendBRExtractor: %v", err)
	}
	return extractor, policy
}

func fetchFromFixture(t *testing.T, name string) []app.RawJob {
	t.Helper()
	body := testkit.LoadFixture(t, name)
	host := startHost(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
		writeText(t, w, body)
	})
	return newRig(t, host).fetch(t)
}

func portugueseRaw(title, body string, labels ...string) app.RawJob {
	return app.RawJob{
		SourceName:  "github:backend-br/vagas",
		SourceURL:   "https://jobs.example/issues/9001",
		Number:      9001,
		Title:       title,
		Body:        body,
		Labels:      labels,
		PublishedAt: time.Date(2026, time.November, 20, 12, 0, 0, 0, time.UTC),
	}
}

func mustBuildCandidateAndJob(t *testing.T, extractor *github.BackendBRExtractor, raw app.RawJob) (app.Candidate, domain.Job) {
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

func mustBuildJob(t *testing.T, extractor *github.BackendBRExtractor, raw app.RawJob) domain.Job {
	t.Helper()
	candidate, job := mustBuildCandidateAndJob(t, extractor, raw)
	if candidate.Title != job.Title() {
		t.Fatalf("candidate title %q != job title %q", candidate.Title, job.Title())
	}
	return job
}

func mustRejectReason(t *testing.T, extractor *github.BackendBRExtractor, raw app.RawJob, want domain.RejectionReason) {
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

func TestNewBackendBRExtractorRejectsMissingDependencies(t *testing.T) {
	stack, classifier, policy := loadBackendBRDeps(t)
	if reflect.ValueOf(policy).IsZero() {
		t.Fatal("loaded policy is zero")
	}

	if got, err := github.NewBackendBRExtractor(nil, classifier); !errors.Is(err, github.ErrInvalidExtractorConfig) || got != nil {
		t.Fatalf("NewBackendBRExtractor(nil, classifier) = %v, %v; want ErrInvalidExtractorConfig", got, err)
	}
	if got, err := github.NewBackendBRExtractor(stack, nil); !errors.Is(err, github.ErrInvalidExtractorConfig) || got != nil {
		t.Fatalf("NewBackendBRExtractor(stack, nil) = %v, %v; want ErrInvalidExtractorConfig", got, err)
	}
}

func TestBackendBRExtractorBuildsCompleteCandidateFromPortugueseFormFixture(t *testing.T) {
	extractor, policy := newTestBackendBRExtractorWithPolicy(t)
	raws := fetchFromFixture(t, "backendbr-issues.json")
	if len(raws) != 3 {
		t.Fatalf("fetched = %d raw jobs, want 3", len(raws))
	}

	candidate, job := mustBuildCandidateAndJob(t, extractor, raws[0])

	if job.Title() != "Desenvolvedor(a) Back-end Go Pleno" {
		t.Errorf("title = %q, want Desenvolvedor(a) Back-end Go Pleno", job.Title())
	}
	if job.Company() != "Empresa Alfa" {
		t.Errorf("company = %q, want Empresa Alfa", job.Company())
	}
	if job.Level() != domain.LevelMid {
		t.Errorf("level = %q, want mid", job.Level())
	}
	if job.ContractType() != domain.ContractContractor {
		t.Errorf("contract = %q, want contractor", job.ContractType())
	}
	if job.WorkModel() != domain.WorkModelRemote {
		t.Errorf("work model = %q, want remote", job.WorkModel())
	}
	if job.Area() != domain.AreaBackend {
		t.Errorf("area = %q, want backend", job.Area())
	}
	scope, ok := job.Location().Scope()
	if !ok || scope.Kind() != domain.ScopeCountries || !slices.Equal(scope.Countries(), []domain.Country{mustBrazil(t)}) {
		t.Errorf("location = %+v, want remote scope [BR]", job.Location())
	}
	if job.Language().Primary() != "pt" {
		t.Errorf("language = %q, want pt", job.Language().Primary())
	}
	if job.Salary().Kind() != domain.SalaryRange ||
		job.Salary().Min().Currency().Code() != "BRL" ||
		job.Salary().Min().Amount() != 900000 ||
		job.Salary().Max().Amount() != 1200000 ||
		job.Salary().Period() != domain.PeriodMonth {
		t.Errorf("salary = %+v, want BRL 9000.00..12000.00 / month", job.Salary())
	}
	if !slices.Equal(job.StackLanguages(), []domain.ProgrammingLanguage{domain.LanguageGo, domain.LanguageSQL}) {
		t.Errorf("stack = %v, want [Go SQL]", job.StackLanguages())
	}
	if job.ApplyLink() != "https://apply.example/vagas/alfa-go" {
		t.Errorf("apply link = %q, want https://apply.example/vagas/alfa-go", job.ApplyLink())
	}
	if !strings.Contains(job.Summary(), "Buscamos uma pessoa desenvolvedora") {
		t.Errorf("summary = %q, want job description text", job.Summary())
	}
	if eval := policy.Evaluate(job.Title(), job.Area(), job.StackLanguages(), candidate.Frameworks); eval.Reason != "" {
		t.Errorf("policy evaluation = %+v, want clean", eval)
	}
}

func mustBrazil(t *testing.T) domain.Country {
	t.Helper()
	country, err := domain.NewCountry("BR")
	if err != nil {
		t.Fatalf("NewCountry(BR): %v", err)
	}
	return country
}

func TestBackendBRExtractorHandlesNoSalaryAndNonHTTPSApplyLink(t *testing.T) {
	extractor := newTestBackendBRExtractor(t)
	raws := fetchFromFixture(t, "backendbr-issues.json")

	job := mustBuildJob(t, extractor, raws[1])

	if job.Title() != "Pessoa Desenvolvedora Java J\u00fanior" || job.Company() != "Consultoria Beta" {
		t.Errorf("title/company = %q / %q", job.Title(), job.Company())
	}
	if job.WorkModel() != domain.WorkModelHybrid {
		t.Errorf("work model = %q, want hybrid", job.WorkModel())
	}
	if country, ok := job.Location().Country(); !ok || country.Code() != "BR" {
		t.Errorf("location = %+v, want country BR", job.Location())
	}
	if job.Salary().Kind() != domain.SalaryNone || job.Salary() != (domain.Salary{}) {
		t.Errorf("salary = %+v, want none", job.Salary())
	}
	if job.ApplyLink() != "" {
		t.Errorf("apply link = %q, want empty for ftp:// link", job.ApplyLink())
	}
}

func TestBackendBRExtractorDropsSalaryWhenFigureLacksPeriodOrIsUnfilled(t *testing.T) {
	extractor := newTestBackendBRExtractor(t)
	cases := map[string]string{
		"a combinar":      "a combinar",
		"unfilled":        "_No response_",
		"empty":           "",
		"no period":       "R$ 8.000",
		"range no period": "R$ 7.000 a R$ 9.000",
		"stock options":   "Stock options",
	}
	for name, salaryText := range cases {
		t.Run(name, func(t *testing.T) {
			raw := portugueseRaw(
				"[Remoto] Desenvolvedor Back-end Go na Empresa Gama",
				"### Descri\u00e7\u00e3o da vaga\n\nSomos uma empresa buscando pessoa desenvolvedora para trabalhar em nossa equipe remota.\n\n### Local\n\nBrasil\n\n### Sal\u00e1rio\n\n"+salaryText,
				"Pleno", "PJ", "Remoto", "Go",
			)
			job := mustBuildJob(t, extractor, raw)
			if job.Salary().Kind() != domain.SalaryNone || job.Salary() != (domain.Salary{}) {
				t.Fatalf("salary = %+v, want SalaryNone for %q", job.Salary(), salaryText)
			}
		})
	}
}

func TestBackendBRExtractorDropsContactDataBeforeCandidateExists(t *testing.T) {
	extractor, policy := newTestBackendBRExtractorWithPolicy(t)
	raws := fetchFromFixture(t, "backendbr-contact.json")
	if len(raws) != 1 {
		t.Fatalf("fetched = %d, want 1", len(raws))
	}

	candidate, job := mustBuildCandidateAndJob(t, extractor, raws[0])

	if job.Area() != domain.AreaBackend {
		t.Errorf("area = %q, want backend from TypeScript + NestJS", job.Area())
	}
	if !slices.Equal(candidate.Frameworks, []domain.Framework{domain.FrameworkNestJS}) {
		t.Errorf("frameworks = %v, want [Nest.js]", candidate.Frameworks)
	}
	if eval := policy.Evaluate(job.Title(), job.Area(), job.StackLanguages(), candidate.Frameworks); eval.Reason != "" {
		t.Errorf("policy evaluation = %+v, want clean with NestJS", eval)
	}
	if job.Salary().Kind() != domain.SalaryFixed || job.Salary().Min().Amount() != 10000 || job.Salary().Period() != domain.PeriodHour {
		t.Errorf("salary = %+v, want fixed 100 BRL/hour", job.Salary())
	}
	if job.ApplyLink() != "https://apply.example/delta-nest" {
		t.Errorf("apply link = %q, want https://apply.example/delta-nest", job.ApplyLink())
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
}

func TestBackendBRExtractorDropsNonHTTPAndProfileApplyLinks(t *testing.T) {
	extractor := newTestBackendBRExtractor(t)
	cases := map[string]string{
		"mailto":     "mailto:vagas@acme.example",
		"javascript": "javascript:alert(1)",
		"tel":        "tel:+5511900000000",
		"plain text": "Enviar mensagem privada",
		"empty":      "_No response_",
	}
	for name, applyText := range cases {
		t.Run(name, func(t *testing.T) {
			raw := portugueseRaw(
				"[Remoto] Desenvolvedor Back-end Java na Empresa Epsilon",
				"### Descri\u00e7\u00e3o da vaga\n\nEstamos buscando pessoa desenvolvedora para trabalhar em nossa equipe com Java.\n\n### Local\n\nBrasil\n\n### Sal\u00e1rio\n\na combinar\n\n### Como se candidatar\n\n"+applyText,
				"Pleno", "CLT", "Remoto", "Java",
			)
			job := mustBuildJob(t, extractor, raw)
			if job.ApplyLink() != "" {
				t.Fatalf("apply link = %q, want empty for %q", job.ApplyLink(), applyText)
			}
		})
	}
}

func TestBackendBRExtractorRejectsEnglishFormWithoutHalfReading(t *testing.T) {
	extractor, policy := newTestBackendBRExtractorWithPolicy(t)
	raws := fetchFromFixture(t, "backendbr-issues.json")
	english := raws[2]

	candidate, err := extractor.Extract(english)

	if err != nil {
		t.Fatalf("Extract returned error %v, want nil so CollectJobs rejects instead of failing", err)
	}
	if !reflect.ValueOf(candidate).IsZero() {
		t.Fatalf("candidate = %+v, want zero Candidate so English form is not half read", candidate)
	}
	mustRejectReason(t, extractor, english, "")

	englishWithBrazil := english
	englishWithBrazil.Body = strings.Replace(english.Body, "Latin America", "Brazil", 1)
	if got, err := extractor.Extract(englishWithBrazil); err != nil || !reflect.ValueOf(got).IsZero() {
		t.Fatalf("English form naming Brazil = %+v, %v; want zero candidate and nil error", got, err)
	}

	source := testkit.NewFakeSource("github:backend-br/vagas", []app.RawJob{english}, nil)
	repo := testkit.NewFakeRepository()
	pub := testkit.NewFakePublisher()
	renderer, err := app.NewPostRenderer(testPostMessages())
	if err != nil {
		t.Fatalf("NewPostRenderer: %v", err)
	}
	publish := app.NewPublishJob(testkit.FixedRenderer(renderer), repo, pub, nil)
	collect := app.NewCollectJobs(
		[]app.JobSource{source}, extractor.Extract, policy, repo, publish, nil,
		testkit.NewFakeClock(time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)), nil)

	report, err := collect.Run(context.Background())

	if err != nil {
		t.Fatalf("CollectJobs.Run: %v", err)
	}
	if len(report.Sources) != 1 || report.Sources[0].Rejected != 1 || report.Sources[0].Published != 0 || report.Sources[0].Failed != 0 {
		t.Fatalf("report = %+v, want 1 rejected, 0 published, 0 failed", report)
	}
	if len(repo.Rejections()) != 1 {
		t.Fatalf("rejections = %+v, want 1", repo.Rejections())
	}
}

func TestBackendBRExtractorDerivesAreaFromRoleAndStackLabels(t *testing.T) {
	extractor := newTestBackendBRExtractor(t)
	cases := []struct {
		name   string
		title  string
		labels []string
		want   domain.Area
	}{
		{"go stack without area word", "[Remoto] Desenvolvedor(a) Go na Empresa Zeta", []string{"Pleno", "PJ", "Remoto", "Go", "SQL"}, domain.AreaBackend},
		{"react stack without area word", "[Remoto] Pessoa Desenvolvedora na Empresa Zeta", []string{"Pleno", "CLT", "Remoto", "TypeScript", "React"}, domain.AreaFrontend},
		{"java and react stack", "[Remoto] Pessoa Desenvolvedora na Empresa Zeta", []string{"Pleno", "PJ", "Remoto", "Java", "React"}, domain.AreaFullstack},
		{"title role overrides generic", "[Remoto] Engenheiro(a) de Software Back-end na Empresa Zeta", []string{"Pleno", "CLT", "Remoto", "Java"}, domain.AreaBackend},
		{"software engineer kept alone", "[Remoto] Engenheiro de Software na Empresa Zeta", []string{"Pleno", "CLT", "Remoto", "Java"}, domain.AreaSoftwareEngineer},
		{"dash separates company", "[Presencial] Desenvolvedor(a) Back-end - Empresa Zeta", []string{"Junior", "CLT", "Presencial", "Java"}, domain.AreaBackend},
		{"first area in title beats later area and security label", "[Remoto] DevOps / Cloud Infrastructure Engineer na Empresa Zeta", []string{"Pleno", "CLT", "Remoto", "Security"}, domain.AreaDevops},
		{"title area wins over conflicting label", "[Remoto] Desenvolvedor Frontend na Empresa Zeta", []string{"Pleno", "CLT", "Remoto", "Backend"}, domain.AreaFrontend},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := portugueseRaw(
				tc.title,
				"### Descri\u00e7\u00e3o da vaga\n\nEstamos buscando uma pessoa para trabalhar em nossa equipe de engenharia.\n\n### Local\n\nBrasil",
				tc.labels...,
			)
			job := mustBuildJob(t, extractor, raw)
			if job.Area() != tc.want {
				t.Fatalf("area = %q, want %q", job.Area(), tc.want)
			}
		})
	}
}

func TestBackendBRExtractorMapsBrazilianStatesAndCitiesToBRAndRejectsMissingLocation(t *testing.T) {
	extractor := newTestBackendBRExtractor(t)
	for _, loc := range []string{
		"Brasil",
		"S\u00e3o Paulo - SP",
		"Rio de Janeiro/RJ",
		"Belo Horizonte, MG",
		"Florian\u00f3polis",
		"Minas Gerais",
		"Palmas/TO",
		"Vit\u00f3ria - ES",
	} {
		t.Run(loc, func(t *testing.T) {
			raw := portugueseRaw(
				"[Presencial] Desenvolvedor Back-end Java na Empresa Theta",
				"### Descri\u00e7\u00e3o da vaga\n\nAtuar em nossa equipe com Java para sistemas internos da empresa.\n\n### Local\n\n"+loc,
				"Pleno", "CLT", "Presencial", "Java",
			)
			job := mustBuildJob(t, extractor, raw)
			country, ok := job.Location().Country()
			if !ok || country.Code() != "BR" {
				t.Fatalf("location for %q = %+v, want country BR", loc, job.Location())
			}
		})
	}

	missingLoc := portugueseRaw(
		"[Remoto] Desenvolvedor Back-end Java na Empresa Theta",
		"### Descri\u00e7\u00e3o da vaga\n\nAtuar em nossa equipe com Java para sistemas internos da empresa.\n\n### Local\n\nRemoto",
		"Pleno", "CLT", "Remoto", "Java",
	)
	missingJob := mustBuildJob(t, extractor, missingLoc)
	if !missingJob.Location().IsZero() {
		t.Fatalf("location for missingLoc = %+v, want zero", missingJob.Location())
	}

	minimal := portugueseRaw(
		"Desenvolvedor Back-end Java na Empresa Theta",
		"### Descri\u00e7\u00e3o da vaga\n\nAtuar em nossa equipe com Java para sistemas internos da empresa.",
	)
	minimalJob := mustBuildJob(t, extractor, minimal)
	if minimalJob.ContractType() != "" || minimalJob.Level() != "" || minimalJob.WorkModel() != "" || !minimalJob.Location().IsZero() {
		t.Fatalf("minimalJob = (%q, %q, %q, %+v), want all empty",
			minimalJob.ContractType(), minimalJob.Level(), minimalJob.WorkModel(), minimalJob.Location())
	}
}

func TestBackendBRExtractorShortensLongSummaryInUTF16Units(t *testing.T) {
	extractor := newTestBackendBRExtractor(t)
	longDesc := strings.Repeat("\U0001F600 ", 120) + "Buscamos pessoa desenvolvedora para trabalhar em nossa equipe com Java."
	raw := portugueseRaw(
		"[Remoto] Desenvolvedor Back-end Java na Empresa Iota",
		"### Descri\u00e7\u00e3o da vaga\n\n"+longDesc+"\n\n### Local\n\nBrasil",
		"Pleno", "CLT", "Remoto", "Java",
	)

	job := mustBuildJob(t, extractor, raw)

	units := len(utf16.Encode([]rune(job.Summary())))
	if units > domain.MaxSummaryLength || !strings.HasSuffix(job.Summary(), "\u2026") {
		t.Fatalf("summary length = %d units, summary = %q; want <= %d ending with ellipsis",
			units, job.Summary(), domain.MaxSummaryLength)
	}
}

func TestBackendBRExtractorKeepsSummaryLineBreaksAndDropsMarkdown(t *testing.T) {
	extractor := newTestBackendBRExtractor(t)
	desc := "#### Responsabilidades\n\nAtuar em nossa equipe com **Java**.\n\n- APIs REST\n- Testes automatizados"
	raw := portugueseRaw(
		"[Remoto] Desenvolvedor Back-end Java na Empresa Iota",
		"### Descri\u00e7\u00e3o da vaga\n\n"+desc+"\n\n### Local\n\nBrasil",
		"Pleno", "CLT", "Remoto", "Java",
	)

	job := mustBuildJob(t, extractor, raw)

	want := "Responsabilidades\n\nAtuar em nossa equipe com Java.\n\n- APIs REST\n- Testes automatizados"
	if job.Summary() != want {
		t.Fatalf("summary = %q, want %q", job.Summary(), want)
	}
}

func TestBackendBRExtractorHandlesSectionFallbacksCheckboxesAndTrailingTags(t *testing.T) {
	extractor := newTestBackendBRExtractor(t)
	body := strings.Join([]string{
		"<!-- comentario do template -->",
		"### Nossa empresa",
		"A Empresa Kappa cria ferramentas para varejo em nossa equipe.",
		"### Requisitos",
		"Experi\u00eancia com Flutter para aplicativos modernos da empresa.",
		"### Benef\u00edcios",
		"Plano de sa\u00fade e aux\u00edlio trabalho remoto.",
		"### Local",
		"Qualquer cidade do Par\u00e1",
		"### Contrata\u00e7\u00e3o",
		"- [ ] CLT",
		"- [x] PJ",
		"### N\u00edvel",
		"Pleno",
		"### Modelo de trabalho",
		"Remoto",
		"### Sal\u00e1rio",
		"Benef\u00edcios extras",
		"R$ 120.000 por ano",
		"### Como se candidatar",
		"Acesse <http://apply.example/kappa>",
		"### Contato",
		"Se\u00e7\u00e3o desconhecida ignorada.",
		"### Labels",
		"Ignorada",
	}, "\r\n")
	raw := portugueseRaw(
		"Desenvolvedor(a) na Empresa Kappa [PJ]",
		body,
		"Flutter",
	)

	job := mustBuildJob(t, extractor, raw)

	if job.Company() != "Empresa Kappa" || job.Title() != "Desenvolvedor(a)" {
		t.Errorf("title/company = %q / %q", job.Title(), job.Company())
	}
	if job.Area() != domain.AreaMobile {
		t.Errorf("area = %q, want mobile", job.Area())
	}
	if job.Level() != domain.LevelMid || job.ContractType() != domain.ContractContractor || job.WorkModel() != domain.WorkModelRemote {
		t.Errorf("classification = %s %s %s", job.Level(), job.ContractType(), job.WorkModel())
	}
	if job.Salary().Kind() != domain.SalaryFixed || job.Salary().Min().Amount() != 12000000 || job.Salary().Period() != domain.PeriodYear {
		t.Errorf("salary = %+v, want fixed 120000 BRL/year", job.Salary())
	}
	if job.ApplyLink() != "http://apply.example/kappa" {
		t.Errorf("apply link = %q, want http://apply.example/kappa", job.ApplyLink())
	}
	if !strings.Contains(job.Summary(), "Experi\u00eancia com Flutter") {
		t.Errorf("summary = %q, want requirements fallback", job.Summary())
	}
}

func TestBackendBRExtractorHandlesRemoteScopesForeignLocationsAndConflicts(t *testing.T) {
	extractor := newTestBackendBRExtractor(t)

	worldwide := portugueseRaw(
		"[Remoto] [Pleno] Desenvolvedor Back-end Java na Empresa Lambda",
		"### Descri\u00e7\u00e3o da vaga\n\nSomos uma empresa buscando pessoa desenvolvedora para trabalhar em nossa equipe remota.\n\n### Local\n\nQualquer lugar do mundo",
		"PJ", "Java",
	)
	jobWorldwide := mustBuildJob(t, extractor, worldwide)
	if scope, ok := jobWorldwide.Location().Scope(); !ok || scope.Kind() != domain.ScopeWorldwide {
		t.Fatalf("worldwide location = %+v", jobWorldwide.Location())
	}

	onsitePT := portugueseRaw(
		"[Presencial] Desenvolvedor Back-end Java na Empresa Lambda",
		"### Descri\u00e7\u00e3o da vaga\n\nSomos uma empresa buscando pessoa desenvolvedora para trabalhar em nossa equipe.\n\n### Local\n\nLisboa, Portugal",
		"Pleno", "CLT", "Presencial", "Java",
	)
	jobPT := mustBuildJob(t, extractor, onsitePT)
	if country, ok := jobPT.Location().Country(); !ok || country.Code() != "PT" {
		t.Fatalf("PT location = %+v", jobPT.Location())
	}

	remoteUS := portugueseRaw(
		"[Remoto] Desenvolvedor Back-end Java na Empresa Lambda",
		"### Descri\u00e7\u00e3o da vaga\n\nSomos uma empresa buscando pessoa desenvolvedora para trabalhar em nossa equipe remota.\n\n### Local\n\nEstados Unidos",
		"Pleno", "PJ", "Remoto", "Java",
	)
	mustRejectReason(t, extractor, remoteUS, domain.ReasonRemoteNotOpenToBrazil)

	for _, locText := range []string{"SP ou Europa", "S\u00e3o Paulo ou Europa"} {
		remoteBrazilOrEurope := portugueseRaw(
			"[Remoto] Desenvolvedor Back-end Java na Empresa Lambda",
			"### Descri\u00e7\u00e3o da vaga\n\nSomos uma empresa buscando pessoa desenvolvedora para trabalhar em nossa equipe remota.\n\n### Local\n\n"+locText,
			"Pleno", "PJ", "Remoto", "Java",
		)
		jobBrazilOrEurope := mustBuildJob(t, extractor, remoteBrazilOrEurope)
		scope, ok := jobBrazilOrEurope.Location().Scope()
		if !ok || scope.Kind() != domain.ScopeCountries || !slices.Equal(scope.Countries(), []domain.Country{mustBrazil(t)}) {
			t.Fatalf("location for %q = %+v, want remote scope [BR]", locText, jobBrazilOrEurope.Location())
		}
	}

	workModelConflict := mustBuildJob(t, extractor, portugueseRaw(
		"[Remoto] [Presencial] Dev Back-end na Acme",
		"### Descri\u00e7\u00e3o da vaga\n\nBuscamos pessoa para nossa equipe em projeto de software.\n\n### Local\n\nBrasil",
		"Pleno", "PJ", "Java",
	))
	if workModelConflict.WorkModel() != "" {
		t.Fatalf("workModelConflict WorkModel = %q, want empty", workModelConflict.WorkModel())
	}

	levelConflict := mustBuildJob(t, extractor, portugueseRaw(
		"[Remoto] Dev Back-end na Acme",
		"### Descri\u00e7\u00e3o da vaga\n\nBuscamos pessoa para nossa equipe.\n\n### Local\n\nSP",
		"Junior", "Pleno", "CLT", "Remoto", "Java",
	))
	if levelConflict.Level() != "" {
		t.Fatalf("levelConflict Level = %q, want empty", levelConflict.Level())
	}

	contractConflict := mustBuildJob(t, extractor, portugueseRaw(
		"[Remoto] Dev Back-end na Acme",
		"### Descri\u00e7\u00e3o da vaga\n\nBuscamos pessoa para nossa equipe.\n\n### Local\n\nGoi\u00e2nia - GO",
		"Pleno", "CLT", "PJ", "Remoto", "Java",
	))
	if contractConflict.ContractType() != "" {
		t.Fatalf("contractConflict ContractType = %q, want empty", contractConflict.ContractType())
	}

	unknownLoc := mustBuildJob(t, extractor, portugueseRaw(
		"[Remoto] Dev Back-end na Acme",
		"### Descri\u00e7\u00e3o da vaga\n\nBuscamos pessoa para nossa equipe.\n\n### Local\n\nTo be defined",
		"Pleno", "PJ", "Remoto", "Java",
	))
	if !unknownLoc.Location().IsZero() {
		t.Fatalf("unknownLoc Location = %+v, want zero", unknownLoc.Location())
	}

	for _, bad := range []app.RawJob{
		portugueseRaw("[Remoto] Dev na Acme", "### Descri\u00e7\u00e3o da vaga\n\nBuscamos pessoa para nossa equipe.\n\n### Local\n\nBR", "Pleno", "PJ", "Remoto", "Backend", "Frontend"),
		portugueseRaw("[Remoto] Dev na Acme", "Texto livre sem secoes do formulario.", "Pleno", "PJ", "Remoto", "Java"),
	} {
		mustRejectReason(t, extractor, bad, "")
	}

	mensais := portugueseRaw(
		"[Remoto] Dev Back-end Go na Empresa Mu",
		"### Descri\u00e7\u00e3o da vaga\n\nBuscamos pessoa desenvolvedora para nossa equipe.\n\n### Local\n\nBrasil\n\n### Sal\u00e1rio\n\nR$ 8k a 10k mensais",
		"Pleno", "PJ", "Remoto", "Go",
	)
	jobMensais := mustBuildJob(t, extractor, mensais)
	if jobMensais.Salary().Kind() != domain.SalaryRange || jobMensais.Salary().Period() != domain.PeriodMonth {
		t.Fatalf("mensais salary = %+v, want range per month", jobMensais.Salary())
	}

	yearly := portugueseRaw(
		"[Remoto] Dev Back-end Go na Empresa Nu",
		"### Descri\u00e7\u00e3o da vaga\n\nBuscamos pessoa desenvolvedora para nossa equipe.\n\n### Local\n\nBrasil\n\n### Sal\u00e1rio\n\nR$ 120.000 \x61nual",
		"Pleno", "CLT", "Remoto", "Go",
	)
	jobYearly := mustBuildJob(t, extractor, yearly)
	if jobYearly.Salary().Kind() != domain.SalaryFixed || jobYearly.Salary().Period() != domain.PeriodYear {
		t.Fatalf("yearly salary = %+v, want fixed per year", jobYearly.Salary())
	}
}
