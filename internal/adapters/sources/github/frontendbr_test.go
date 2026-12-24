package github_test

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"vacant/internal/adapters/sources/github"
	"vacant/internal/app"
	"vacant/internal/domain"
)

func newTestFrontendBRExtractor(t *testing.T) *github.FrontendBRExtractor {
	t.Helper()
	stack, classifier, policy := loadBackendBRDeps(t)
	if reflect.ValueOf(policy).IsZero() {
		t.Fatal("loaded policy is zero")
	}
	extractor, err := github.NewFrontendBRExtractor(stack, classifier)
	if err != nil {
		t.Fatalf("NewFrontendBRExtractor: %v", err)
	}
	return extractor
}

func frontendBRRaw(title, body string, labels ...string) app.RawJob {
	return app.RawJob{
		SourceName:  "github:frontendbr/vagas",
		SourceURL:   "https://jobs.example/issues/9501",
		Number:      9501,
		Title:       title,
		Body:        body,
		Labels:      labels,
		PublishedAt: time.Date(2026, time.November, 20, 12, 0, 0, 0, time.UTC),
	}
}

func frontendBRBody(extraSections string) string {
	return "## Descri\u00e7\u00e3o da vaga\n\n" +
		"Buscamos uma pessoa para trabalhar com a nossa equipe na interface do produto.\n\n" + extraSections
}

func frontendBRJob(t *testing.T, extractor *github.FrontendBRExtractor, raw app.RawJob) domain.Job {
	t.Helper()
	candidate, err := extractor.Extract(raw)
	if err != nil {
		t.Fatalf("Extract(%q): %v", raw.Title, err)
	}
	job, err := domain.NewJob(candidate.JobCandidate)
	if err != nil {
		t.Fatalf("NewJob(%q): %v", raw.Title, err)
	}
	return job
}

func frontendBRRejection(t *testing.T, extractor *github.FrontendBRExtractor, raw app.RawJob) domain.RejectionReason {
	t.Helper()
	candidate, err := extractor.Extract(raw)
	if err != nil {
		t.Fatalf("Extract(%q): %v", raw.Title, err)
	}
	job, err := domain.NewJob(candidate.JobCandidate)
	var jobErr *domain.JobError
	if !errors.As(err, &jobErr) {
		t.Fatalf("NewJob(%q) = (%+v, %v), want a JobError", raw.Title, job, err)
	}
	return jobErr.Reason
}

func TestNewFrontendBRExtractorRejectsMissingDependencies(t *testing.T) {
	stack, classifier, policy := loadBackendBRDeps(t)
	if reflect.ValueOf(policy).IsZero() {
		t.Fatal("loaded policy is zero")
	}

	if got, err := github.NewFrontendBRExtractor(nil, classifier); !errors.Is(err, github.ErrInvalidExtractorConfig) || got != nil {
		t.Fatalf("NewFrontendBRExtractor(nil, classifier) = %v, %v; want ErrInvalidExtractorConfig", got, err)
	}
	if got, err := github.NewFrontendBRExtractor(stack, nil); !errors.Is(err, github.ErrInvalidExtractorConfig) || got != nil {
		t.Fatalf("NewFrontendBRExtractor(stack, nil) = %v, %v; want ErrInvalidExtractorConfig", got, err)
	}
}

func TestFrontendBRExtractorReadsAPostInTheTemplateForm(t *testing.T) {
	raws := fetchFromFixture(t, "frontendbr-issues.json")

	job := frontendBRJob(t, newTestFrontendBRExtractor(t), raws[0])

	if job.Title() != "Front-End Developer" || job.Company() != "Empresa Alfa" {
		t.Errorf("title/company = %q / %q, want Front-End Developer / Empresa Alfa", job.Title(), job.Company())
	}
	if country, ok := job.Location().Country(); !ok || country != mustBrazil(t) {
		t.Errorf("location = %+v, want country BR", job.Location())
	}
	if job.WorkModel() != domain.WorkModelOnsite {
		t.Errorf("work model = %q, want onsite", job.WorkModel())
	}
	if job.Level() != domain.LevelMid {
		t.Errorf("level = %q, want mid", job.Level())
	}
	if job.ContractType() != domain.ContractEmployee {
		t.Errorf("contract = %q, want employee", job.ContractType())
	}
	if job.Area() != domain.AreaFrontend {
		t.Errorf("area = %q, want frontend", job.Area())
	}
	if job.Salary().Kind() != domain.SalaryNone {
		t.Errorf("salary = %+v, want none", job.Salary())
	}
	if job.Language().Primary() != "pt" {
		t.Errorf("language = %q, want pt", job.Language().Primary())
	}
	if !slices.Equal(job.StackLanguages(), []domain.ProgrammingLanguage{domain.LanguageTypeScript}) {
		t.Errorf("stack = %v, want [TypeScript]", job.StackLanguages())
	}
	if job.ApplyLink() != "https://apply.example/vagas/alfa-front" {
		t.Errorf("apply link = %q, want https://apply.example/vagas/alfa-front", job.ApplyLink())
	}
	if !strings.HasPrefix(job.Summary(), "Buscamos uma pessoa desenvolvedora") || strings.Contains(job.Summary(), "@") {
		t.Errorf("summary = %q, want the job description with no contact data", job.Summary())
	}
}

func TestFrontendBRExtractorStillReadsTheOtherPostsWhenASectionIsChangedOrRemoved(t *testing.T) {
	extractor := newTestFrontendBRExtractor(t)
	raws := fetchFromFixture(t, "frontendbr-issues.json")

	if reason := frontendBRRejection(t, extractor, raws[1]); reason != domain.ReasonTitleMissing {
		t.Errorf("post without sections: reason = %q, want title-missing", reason)
	}

	withoutLocation := frontendBRJob(t, extractor, raws[2])
	if country, ok := withoutLocation.Location().Country(); !ok || country != mustBrazil(t) {
		t.Errorf("post without a location section: location = %+v, want BR from the title", withoutLocation.Location())
	}

	changedHeadings := frontendBRJob(t, extractor, raws[3])
	scope, ok := changedHeadings.Location().Scope()
	if !ok || !slices.Equal(scope.Countries(), []domain.Country{mustBrazil(t)}) {
		t.Errorf("post with changed headings: location = %+v, want remote scope [BR]", changedHeadings.Location())
	}
	if changedHeadings.ApplyLink() != "https://apply.example/vagas/gama-front" {
		t.Errorf("post with changed headings: apply link = %q", changedHeadings.ApplyLink())
	}
}

func TestFrontendBRExtractorReadsTheTemplateLabelsThatAreNotCatalogAliases(t *testing.T) {
	raw := frontendBRRaw("[Recife] Front-End Developer na Empresa Zeta", frontendBRBody(""), "Alocado", "Freela", "Pleno")

	job := frontendBRJob(t, newTestFrontendBRExtractor(t), raw)

	if job.WorkModel() != domain.WorkModelOnsite || job.ContractType() != domain.ContractContractor {
		t.Fatalf("work model/contract = %q / %q, want onsite / contractor", job.WorkModel(), job.ContractType())
	}
}

func TestFrontendBRExtractorLeavesAWorkModelInDoubtNotInformed(t *testing.T) {
	raw := frontendBRRaw("[Recife] Front-End Developer na Empresa Zeta", frontendBRBody(""), "Alocado", "Remoto", "CLT", "Pleno")

	if job := frontendBRJob(t, newTestFrontendBRExtractor(t), raw); job.WorkModel() != "" {
		t.Fatalf("work model = %q, want not informed for the labels Alocado and Remoto", job.WorkModel())
	}
}

func TestFrontendBRExtractorReadsThePlaceFromTheSectionAndThenFromTheTitle(t *testing.T) {
	extractor := newTestFrontendBRExtractor(t)
	portugal, err := domain.NewCountry("PT")
	if err != nil {
		t.Fatalf("NewCountry(PT): %v", err)
	}
	cases := map[string]struct {
		title   string
		section string
		want    domain.Country
	}{
		"section wins over the title":      {"[Recife]", "## Local\n\nPortugal", portugal},
		"section names no known place":     {"[Recife]", "## Local\n\nNo nosso escrit\u00f3rio", mustBrazil(t)},
		"section is removed":               {"[Recife]", "", mustBrazil(t)},
		"title joins work model and state": {"[H\u00edbrido-SP]", "", mustBrazil(t)},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			raw := frontendBRRaw(c.title+" Front-End Developer na Empresa Zeta", frontendBRBody(c.section), "H\u00edbrido", "CLT", "Pleno")
			job := frontendBRJob(t, extractor, raw)
			if country, ok := job.Location().Country(); !ok || country != c.want {
				t.Fatalf("location = %+v, want country %s", job.Location(), c.want.Code())
			}
		})
	}
}

func TestFrontendBRExtractorLeavesTheLocationOfAPostThatNamesNoPlaceNotInformed(t *testing.T) {
	raw := frontendBRRaw("[Remoto] Front-End Developer na Empresa Zeta", frontendBRBody("## Local\n\n100% Remoto"), "Remoto", "CLT", "Pleno")

	if job := frontendBRJob(t, newTestFrontendBRExtractor(t), raw); !job.Location().IsZero() {
		t.Fatalf("location = %+v, want not informed", job.Location())
	}
}

func TestFrontendBRExtractorDoesNotGuessTheAreaFromTheStack(t *testing.T) {
	raw := frontendBRRaw(
		"[Recife] Tech Lead na Empresa Zeta",
		frontendBRBody("## Requisitos\n\n- Python\n- SQL"), "Alocado", "CLT", "Especialista",
	)

	if reason := frontendBRRejection(t, newTestFrontendBRExtractor(t), raw); reason != domain.ReasonAreaMissing {
		t.Fatalf("reason = %q, want area-missing", reason)
	}
}

func TestFrontendBRExtractorReadsASalarySectionThatAPosterAdds(t *testing.T) {
	raw := frontendBRRaw(
		"[Recife] Front-End Developer na Empresa Zeta",
		frontendBRBody("## Sal\u00e1rio\n\nR$ 9.000 por m\u00eas"), "Alocado", "CLT", "Pleno",
	)

	salary := frontendBRJob(t, newTestFrontendBRExtractor(t), raw).Salary()

	if salary.Kind() != domain.SalaryFixed || salary.Min().Amount() != 900000 || salary.Period() != domain.PeriodMonth {
		t.Fatalf("salary = %+v, want fixed 9000.00 BRL a month", salary)
	}
}
