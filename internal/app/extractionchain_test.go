package app_test

import (
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

const (
	chainURL    = "https://jobs.example/chain"
	englishBody = "We are looking for you to join our company. Contract: CLT. " +
		"You will have experience with the team and your skills for this role."
)

func chainPolicy(t *testing.T) domain.LanguagePolicy {
	t.Helper()
	policy, err := domain.NewLanguagePolicy(
		[]domain.ProgrammingLanguage{domain.LanguagePHP, domain.LanguageRuby},
		[]domain.LanguageRule{
			{
				Languages: []domain.ProgrammingLanguage{domain.LanguagePython},
				BannedIn:  []domain.Area{domain.AreaBackend, domain.AreaFullstack},
			},
			{
				Languages: []domain.ProgrammingLanguage{domain.LanguageTypeScript, domain.LanguageJavaScript},
				AllowedIn: []domain.Area{domain.AreaFrontend},
				Exceptions: []domain.FrameworkException{{
					Framework: domain.FrameworkNestJS,
					Areas:     []domain.Area{domain.AreaBackend, domain.AreaFullstack},
				}},
			},
		},
	)
	if err != nil {
		t.Fatalf("NewLanguagePolicy: %v", err)
	}
	return policy
}

func testChain(t *testing.T) *app.ExtractionChain {
	t.Helper()
	return app.NewExtractionChain(testStackDetector(t), testClassifier(t))
}

func chainRaw() app.RawJob {
	return app.RawJob{
		SourceName:  "fake",
		SourceURL:   chainURL,
		Title:       "Senior Backend Developer (Java)",
		Company:     "Acme",
		Body:        englishBody + " Work model: remote.",
		Location:    "Worldwide",
		ApplyLink:   "https://acme.example/apply",
		PublishedAt: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC),
	}
}

type chainResult struct {
	job        domain.Job
	evaluation domain.LanguageEvaluation
	reason     domain.RejectionReason
}

func (r chainResult) accepted() bool { return r.reason == "" }

func runChain(t *testing.T, raw app.RawJob) chainResult {
	t.Helper()
	candidate, err := testChain(t).Extract(raw)
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	job, err := domain.NewJob(candidate.JobCandidate)
	if err != nil {
		var invalid *domain.JobError
		if !errors.As(err, &invalid) {
			t.Fatalf("NewJob: %v", err)
		}
		return chainResult{reason: invalid.Reason}
	}
	evaluation := chainPolicy(t).Evaluate(job.Title(), job.Area(), job.StackLanguages(), candidate.Frameworks)
	result := chainResult{job: job, evaluation: evaluation}
	if evaluation.Rejected() {
		result.reason = evaluation.Reason
	}
	return result
}

func mustAccept(t *testing.T, raw app.RawJob) chainResult {
	t.Helper()
	result := runChain(t, raw)
	if !result.accepted() {
		t.Fatalf("rejected with %q, want accepted", result.reason)
	}
	return result
}

func mustReject(t *testing.T, raw app.RawJob, want domain.RejectionReason) {
	t.Helper()
	if result := runChain(t, raw); result.reason != want {
		t.Fatalf("reason = %q, want %q", result.reason, want)
	}
}

func TestChainAcceptsAJobWithSalaryCountryLanguageAndAllowedStack(t *testing.T) {
	raw := chainRaw()
	raw.SalaryMin, raw.SalaryMax, raw.SalaryCurrency, raw.SalaryPeriod = "9000", "12000", "BRL", "month"

	result := mustAccept(t, raw)

	job := result.job
	if job.Area() != domain.AreaBackend || job.Level() != domain.LevelSenior ||
		job.ContractType() != domain.ContractEmployee || job.WorkModel() != domain.WorkModelRemote {
		t.Fatalf("classification = %s %s %s %s", job.Area(), job.Level(), job.ContractType(), job.WorkModel())
	}
	if job.Salary().Kind() != domain.SalaryRange || job.Salary().Min().Amount() != 900000 ||
		job.Salary().Max().Amount() != 1200000 || job.Salary().Period() != domain.PeriodMonth {
		t.Fatalf("salary = %+v", job.Salary())
	}
	if scope, ok := job.Location().Scope(); !ok || scope.Kind() != domain.ScopeWorldwide {
		t.Fatalf("location = %+v, want worldwide", job.Location())
	}
	if job.Language().Primary() != "en" {
		t.Fatalf("language = %s, want en", job.Language().Primary())
	}
	if got := job.StackLanguages(); len(got) != 1 || got[0] != domain.LanguageJava {
		t.Fatalf("stack = %v, want [Java]", got)
	}
	if job.ApplyLink() != "https://acme.example/apply" {
		t.Fatalf("apply link = %q", job.ApplyLink())
	}
	if result.evaluation.Reason != "" {
		t.Fatalf("evaluation = %+v, want clean", result.evaluation)
	}
}

func TestChainAcceptsAJobWithoutSalaryAsKindNone(t *testing.T) {
	result := mustAccept(t, chainRaw())

	if kind := result.job.Salary().Kind(); kind != domain.SalaryNone {
		t.Fatalf("salary kind = %s, want none", kind)
	}
}

func TestChainReadsASalaryFromTheBodyWhenTheSourceGivesNone(t *testing.T) {
	raw := chainRaw()
	raw.Body = "R$ 9.000 a 12.000 por mes. " + raw.Body

	salary := mustAccept(t, raw).job.Salary()

	if salary.Kind() != domain.SalaryRange || salary.Min().Amount() != 900000 {
		t.Fatalf("salary = %+v, want range from 9.000", salary)
	}
}

func TestChainKeepsNoFigureWhenTheSalaryIsIncomplete(t *testing.T) {
	cases := map[string]func(*app.RawJob){
		"no currency":   func(r *app.RawJob) { r.SalaryMin, r.SalaryMax, r.SalaryPeriod = "5000", "6000", "month" },
		"no period":     func(r *app.RawJob) { r.SalaryMin, r.SalaryMax, r.SalaryCurrency = "5000", "6000", "USD" },
		"only a figure": func(r *app.RawJob) { r.SalaryMin = "5000" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			raw := chainRaw()
			mutate(&raw)

			salary := mustAccept(t, raw).job.Salary()

			if salary.Kind() != domain.SalaryNone || salary != (domain.Salary{}) {
				t.Fatalf("salary = %+v, want none with no figure", salary)
			}
		})
	}
}

func TestChainTurnsAnUnusableSalaryIntoNoneAndNeverRejects(t *testing.T) {
	cases := map[string]func(*app.RawJob){
		"weekly period": func(r *app.RawJob) {
			r.SalaryMin, r.SalaryMax, r.SalaryCurrency, r.SalaryPeriod = "900", "1200", "USD", "week"
		},
		"minimum above": func(r *app.RawJob) {
			r.SalaryMin, r.SalaryMax, r.SalaryCurrency, r.SalaryPeriod = "9000", "5000", "USD", "month"
		},
		"negative figure": func(r *app.RawJob) {
			r.SalaryMin, r.SalaryMax, r.SalaryCurrency, r.SalaryPeriod = "-1", "5000", "USD", "month"
		},
		"unknown currency": func(r *app.RawJob) {
			r.SalaryMin, r.SalaryMax, r.SalaryCurrency, r.SalaryPeriod = "1", "2", "ZZZ", "month"
		},
		"symbol currency": func(r *app.RawJob) {
			r.SalaryMin, r.SalaryMax, r.SalaryCurrency, r.SalaryPeriod = "8000", "9000", "R$", "month"
		},
		"huge figure": func(r *app.RawJob) {
			r.SalaryMin, r.SalaryMax, r.SalaryCurrency, r.SalaryPeriod = "1", "99999999999999999999", "USD", "year"
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			raw := chainRaw()
			mutate(&raw)

			result := mustAccept(t, raw)

			if result.job.Salary() != (domain.Salary{}) {
				t.Fatalf("salary = %+v, want none with no figure", result.job.Salary())
			}
		})
	}
}

func TestChainFixesASingleFigureAsAFixedSalary(t *testing.T) {
	raw := chainRaw()
	raw.SalaryMax, raw.SalaryCurrency, raw.SalaryPeriod = "80.5", "USD", "hour"

	salary := mustAccept(t, raw).job.Salary()

	if salary.Kind() != domain.SalaryFixed || salary.Max().Amount() != 8050 || salary.Period() != domain.PeriodHour {
		t.Fatalf("salary = %+v, want fixed 80 USD per hour", salary)
	}
}

func TestChainRejectsABackendTitleThatSaysPythonWithLanguageBanned(t *testing.T) {
	raw := chainRaw()
	raw.Title = "Senior Backend Developer (Python)"

	mustReject(t, raw, domain.ReasonLanguageBanned)
}

func TestChainWarnsWhenOneOfTwoTitleLanguagesIsBanned(t *testing.T) {
	for _, title := range []string{"Senior Backend Java or Python", "Senior Backend Python and Java"} {
		t.Run(title, func(t *testing.T) {
			raw := chainRaw()
			raw.Title = title

			result := mustAccept(t, raw)

			if result.evaluation.Reason != domain.ReasonLanguageWarning ||
				len(result.evaluation.Banned) != 1 || result.evaluation.Banned[0] != domain.LanguagePython {
				t.Fatalf("evaluation = %+v, want a warning naming Python", result.evaluation)
			}
		})
	}
}

func TestChainAllowsTypeScriptWithNestJSInBackendAndFullstack(t *testing.T) {
	for _, area := range []string{"Backend", "Fullstack"} {
		t.Run(area, func(t *testing.T) {
			raw := chainRaw()
			raw.Title = "Senior " + area + " Developer"
			raw.Body += " Stack: TypeScript and NestJS."

			result := mustAccept(t, raw)

			if result.evaluation.Reason != "" {
				t.Fatalf("evaluation = %+v, want clean", result.evaluation)
			}
		})
	}
}

func TestChainRejectsNodeAndTypeScriptWithoutNestJS(t *testing.T) {
	for _, area := range []string{"Backend", "Fullstack"} {
		t.Run(area, func(t *testing.T) {
			raw := chainRaw()
			raw.Title = "Senior " + area + " Developer"
			raw.Body += " Stack: Node.js and TypeScript."

			mustReject(t, raw, domain.ReasonLanguageBanned)
		})
	}
}

func TestChainEnforcesSQLComplementRule(t *testing.T) {
	for _, banned := range []string{"PHP", "Python"} {
		t.Run("rejects backend "+banned+" with SQL", func(t *testing.T) {
			raw := chainRaw()
			raw.Title = "Senior Backend Developer"
			raw.Body += " Stack: " + banned + " and SQL."

			mustReject(t, raw, domain.ReasonLanguageBanned)
		})
	}
	for _, title := range []string{"SQL Developer", "DBA", "Database Engineer"} {
		t.Run("warns backend PHP with SQL when titled "+title, func(t *testing.T) {
			raw := chainRaw()
			raw.Title = title
			raw.Body += " Level: senior. Area: backend. Stack: PHP and SQL."

			result := mustAccept(t, raw)
			if result.evaluation.Reason != domain.ReasonLanguageWarning ||
				len(result.evaluation.Banned) != 1 || result.evaluation.Banned[0] != domain.LanguagePHP {
				t.Fatalf("evaluation = %+v, want warning naming PHP", result.evaluation)
			}
		})
	}
	t.Run("publishes SQL alone with no warning", func(t *testing.T) {
		raw := chainRaw()
		raw.Title = "Senior Backend Developer"
		raw.Body += " Stack: SQL."

		result := mustAccept(t, raw)
		if result.evaluation.Reason != "" {
			t.Fatalf("evaluation = %+v, want clean", result.evaluation)
		}
	})
}

func utf16Units(s string) int { return len(utf16.Encode([]rune(s))) }

func TestChainShortensALongSummaryAtAWordBoundary(t *testing.T) {
	raw := chainRaw()
	raw.Body = strings.Repeat("platform ", 660) + englishBody + " Work model: remote."

	summary := mustAccept(t, raw).job.Summary()

	if utf16Units(summary) > 1500 {
		t.Fatalf("summary has %d units, want at most 1500", utf16Units(summary))
	}
	cut, found := strings.CutSuffix(summary, "…")
	if !found {
		t.Fatalf("summary %q does not end with the ellipsis", summary)
	}
	if strings.HasSuffix(cut, " ") || !strings.HasPrefix(raw.Body, cut+" ") {
		t.Fatalf("summary %q is not cut at a word boundary", summary)
	}
	if utf16Units(cut) < domain.MaxSummaryLength-len("platform ") {
		t.Fatalf("summary %q is shorter than it needs to be", summary)
	}
}

func TestChainKeepsAShortSummaryAsItIs(t *testing.T) {
	summary := mustAccept(t, chainRaw()).job.Summary()

	if summary != englishBody+" Work model: remote." {
		t.Fatalf("summary = %q", summary)
	}
}

func TestChainKeepsAPostingOfNineHundredUnitsWhole(t *testing.T) {
	raw := chainRaw()
	ending := englishBody + " Work model: remote."
	raw.Body = strings.Repeat("a", 900-1-utf16Units(ending)) + " " + ending

	summary := mustAccept(t, raw).job.Summary()

	if summary != raw.Body || utf16Units(summary) != 900 {
		t.Fatalf("summary has %d units, want the whole posting of 900: %q", utf16Units(summary), summary)
	}
}

func TestChainCountsTheSummaryBoundInUTF16Units(t *testing.T) {
	raw := chainRaw()
	raw.Body = strings.Repeat("\U0001F600 ", 700) + englishBody + " Work model: remote."

	summary := mustAccept(t, raw).job.Summary()

	if utf16Units(summary) > domain.MaxSummaryLength || !strings.HasSuffix(summary, "…") {
		t.Fatalf("summary has %d units: %q", utf16Units(summary), summary)
	}
}

func TestChainKeepsSummaryLineBreaksAndListItems(t *testing.T) {
	raw := chainRaw()
	raw.Body = englishBody + " Work model: remote.\n\nRequirements:\n- Build APIs\n- Write tests\n1. Review code"

	summary := mustAccept(t, raw).job.Summary()

	want := englishBody + " Work model: remote.\n\nRequirements:\n- Build APIs\n- Write tests\n1. Review code"
	if summary != want {
		t.Fatalf("summary = %q, want %q", summary, want)
	}
}

func TestChainStripsMarkdownNoiseFromSummary(t *testing.T) {
	raw := chainRaw()
	raw.Body = "## About the role\n\n" + englishBody + "\n\n> Work model: **remote** with *flexible* hours and ~~legacy~~ `Go` at [Acme](http://127.0.0.1:8080/acme).\n\n---\n\n- [x] Distributed systems\n* Cloud services"

	summary := mustAccept(t, raw).job.Summary()

	want := "About the role\n\n" + englishBody + "\n\nWork model: remote with flexible hours and legacy Go at Acme.\n\n- Distributed systems\n- Cloud services"
	if summary != want {
		t.Fatalf("summary = %q, want %q", summary, want)
	}
}

func TestChainShortensMultilineSummaryCountingLineBreaks(t *testing.T) {
	raw := chainRaw()
	raw.Body = englishBody + " Work model: remote.\n\n" +
		"- " + strings.Repeat("backend ", 80) + "backend\n" +
		"- " + strings.Repeat("platform ", 120) + "platform"

	summary := mustAccept(t, raw).job.Summary()

	if utf16Units(summary) > domain.MaxSummaryLength {
		t.Fatalf("summary has %d units, want at most %d", utf16Units(summary), domain.MaxSummaryLength)
	}
	if !strings.Contains(summary, "\n\n- backend ") {
		t.Fatalf("summary %q lost its paragraph and list line breaks", summary)
	}
	cut, found := strings.CutSuffix(summary, "…")
	if !found {
		t.Fatalf("summary %q does not end with the ellipsis", summary)
	}
	if strings.HasSuffix(cut, " ") || strings.HasSuffix(cut, "\n") {
		t.Fatalf("summary %q ends with trailing whitespace before ellipsis", summary)
	}
	if !strings.HasPrefix(raw.Body, cut) {
		t.Fatalf("summary %q is not a whole-word prefix of %q", summary, raw.Body)
	}
}

func TestChainNeverCutsACompanyTitleOrLink(t *testing.T) {
	cases := map[string]struct {
		mutate func(*app.RawJob)
		want   domain.RejectionReason
	}{
		"company": {func(r *app.RawJob) { r.Company = strings.Repeat("c", domain.MaxCompanyLength+1) }, domain.ReasonCompanyTooLong},
		"title": {func(r *app.RawJob) {
			r.Title = "Senior Backend Developer " + strings.Repeat("t", domain.MaxTitleLength)
		}, domain.ReasonTitleTooLong},
		"apply link": {func(r *app.RawJob) {
			r.ApplyLink = "https://acme.example/" + strings.Repeat("a", domain.MaxApplyLinkLength)
		}, domain.ReasonApplyLinkTooLong},
		"source link": {func(r *app.RawJob) {
			r.SourceURL = "https://jobs.example/" + strings.Repeat("a", domain.MaxSourceURLLength)
		}, domain.ReasonSourceURLTooLong},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			raw := chainRaw()
			c.mutate(&raw)

			mustReject(t, raw, c.want)
		})
	}
}

func TestChainAcceptsARemoteJobOpenToWorldwideLatamOrBrazil(t *testing.T) {
	for _, location := range []string{"Worldwide", "Anywhere in the World", "LATAM", "Brazil", "Brazil, Argentina and Portugal"} {
		t.Run(location, func(t *testing.T) {
			raw := chainRaw()
			raw.Location = location

			mustAccept(t, raw)
		})
	}
}

func TestChainRejectsARemoteJobWhoseCountriesExcludeBrazil(t *testing.T) {
	for _, location := range []string{"United States and Canada", "Portugal"} {
		t.Run(location, func(t *testing.T) {
			raw := chainRaw()
			raw.Location = location

			mustReject(t, raw, domain.ReasonRemoteNotOpenToBrazil)
		})
	}
}

func TestChainRejectsRemoteJobForForeignRegionsUnlessBrazilLatamOrWorldwide(t *testing.T) {
	for _, location := range []string{
		"Europe",
		"Europa",
		"EMEA",
		"APAC",
		"Asia",
		"Africa",
		"Oceania",
		"North America",
		"Remote, Europe and US",
	} {
		t.Run("reject/"+location, func(t *testing.T) {
			raw := chainRaw()
			raw.Body = "We are looking for a backend developer to join our team."
			raw.WorkModel = "remote"
			raw.Location = location
			raw.Country = ""

			mustReject(t, raw, domain.ReasonRemoteNotOpenToBrazil)
		})
	}

	for _, location := range []string{
		"Remote, Europe and Brazil",
		"Remote, Europe and LATAM",
		"Remote, APAC or Worldwide",
	} {
		t.Run("accept/"+location, func(t *testing.T) {
			raw := chainRaw()
			raw.WorkModel = "remote"
			raw.Location = location
			raw.Country = ""

			mustAccept(t, raw)
		})
	}

	for _, location := range []string{"Americas", "Remote, Americas"} {
		t.Run("americas/"+location, func(t *testing.T) {
			raw := chainRaw()
			raw.WorkModel = "remote"
			raw.Location = location
			raw.Country = ""

			job := mustAccept(t, raw).job
			if !job.Location().IsZero() {
				t.Fatalf("location = %+v, want zero", job.Location())
			}
		})
	}
}

func TestChainAcceptsWhenNoLocationCanBeDetermined(t *testing.T) {
	raw := chainRaw()
	raw.Location = ""

	job := mustAccept(t, raw).job
	if !job.Location().IsZero() {
		t.Fatalf("location = %+v, want zero", job.Location())
	}
}

func TestChainAcceptsMinimalPostingWithoutOptionalFieldsAndClearsConflicts(t *testing.T) {
	raw := app.RawJob{
		SourceName:  "fake",
		SourceURL:   "https://jobs.example/minimal",
		Title:       "Backend Developer",
		Company:     "Acme",
		Body:        "We are looking for you to join our team and work with our backend services.",
		PublishedAt: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC),
	}
	job := mustAccept(t, raw).job
	if job.ContractType() != "" || job.WorkModel() != "" || job.Level() != "" || !job.Location().IsZero() {
		t.Fatalf("got optional fields = (%q, %q, %q, %+v), want all empty",
			job.ContractType(), job.WorkModel(), job.Level(), job.Location())
	}
	if job.MissingFields() != 5 {
		t.Fatalf("MissingFields = %d, want 5", job.MissingFields())
	}

	conflict := raw
	conflict.Title = "Junior or Senior Backend Developer"
	conflictJob := mustAccept(t, conflict).job
	if conflictJob.Level() != "" {
		t.Fatalf("conflicting level = %q, want empty", conflictJob.Level())
	}

	withPortugal := raw
	withPortugal.Location = "Lisbon, Portugal"
	ptJob := mustAccept(t, withPortugal).job
	country, ok := ptJob.Location().Country()
	if !ok || country.Code() != "PT" || ptJob.WorkModel() != "" {
		t.Fatalf("withPortugal = (%+v, %q), want PT and empty work model", ptJob.Location(), ptJob.WorkModel())
	}
}

func TestChainUsesRemoteCountryFieldWhenLocationTextNamesNoScope(t *testing.T) {
	raw := chainRaw()
	raw.Location = "Remoto"
	raw.Country = "BR"

	job := mustAccept(t, raw).job
	scope, ok := job.Location().Scope()
	if !ok || !scope.OpenToBrazil() || len(scope.Countries()) != 1 || scope.Countries()[0].Code() != "BR" {
		t.Fatalf("location = %+v, want remote scope [BR]", job.Location())
	}

	rawUS := chainRaw()
	rawUS.Location = "Remoto"
	rawUS.Country = "US"
	mustReject(t, rawUS, domain.ReasonRemoteNotOpenToBrazil)

	rawTextWinsBR := chainRaw()
	rawTextWinsBR.Location = "Remote - Brazil"
	rawTextWinsBR.Country = "US"
	textWinsJob := mustAccept(t, rawTextWinsBR).job
	if got, ok := textWinsJob.Location().Scope(); !ok || len(got.Countries()) != 1 || got.Countries()[0].Code() != "BR" {
		t.Fatalf("location = %+v, want text scope [BR] ignoring country", textWinsJob.Location())
	}

	rawTextWinsUS := chainRaw()
	rawTextWinsUS.Location = "Remote - United States"
	rawTextWinsUS.Country = "BR"
	mustReject(t, rawTextWinsUS, domain.ReasonRemoteNotOpenToBrazil)

	rawMissing := chainRaw()
	rawMissing.Location = "Remoto"
	rawMissing.Country = ""
	missingJob := mustAccept(t, rawMissing).job
	if !missingJob.Location().IsZero() {
		t.Fatalf("location = %+v, want zero", missingJob.Location())
	}

	rawStructuredModel := chainRaw()
	rawStructuredModel.Body = englishBody
	rawStructuredModel.WorkModel = "remote"
	rawStructuredModel.Location = "Remoto"
	rawStructuredModel.Country = "BR"
	structuredJob := mustAccept(t, rawStructuredModel).job
	if structuredJob.WorkModel() != domain.WorkModelRemote {
		t.Fatalf("work model = %q, want remote", structuredJob.WorkModel())
	}
}

func TestChainGivesAHybridJobItsCountry(t *testing.T) {
	raw := chainRaw()
	raw.Body = strings.Replace(raw.Body, "Work model: remote.", "Work model: hybrid.", 1)
	raw.Location = "Sao Paulo, Brasil"

	job := mustAccept(t, raw).job

	country, ok := job.Location().Country()
	if !ok || country.Code() != "BR" || job.WorkModel() != domain.WorkModelHybrid {
		t.Fatalf("location = %+v, work model = %s", job.Location(), job.WorkModel())
	}
}

func TestChainUsesStructuredCountryForOnsiteAndHybridWhenLocationTextNamesNoCountry(t *testing.T) {
	for name, tc := range map[string]struct {
		workModel string
		location  string
		country   string
		wantCode  string
		wantErr   domain.RejectionReason
	}{
		"hybrid city with country code": {
			workModel: "hybrid",
			location:  "Sao Paulo",
			country:   "BR",
			wantCode:  "BR",
		},
		"onsite empty location with country code": {
			workModel: "onsite",
			location:  "",
			country:   "DE",
			wantCode:  "DE",
		},
		"hybrid text country keeps priority": {
			workModel: "hybrid",
			location:  "Lisbon, Portugal",
			country:   "BR",
			wantCode:  "PT",
		},
		"onsite city without country code": {
			workModel: "onsite",
			location:  "Sao Paulo",
			country:   "",
			wantCode:  "",
		},
	} {
		t.Run(name, func(t *testing.T) {
			raw := chainRaw()
			raw.Body = englishBody
			raw.WorkModel = tc.workModel
			raw.Location = tc.location
			raw.Country = tc.country

			if tc.wantErr != "" {
				mustReject(t, raw, tc.wantErr)
				return
			}
			job := mustAccept(t, raw).job
			if tc.wantCode == "" {
				if !job.Location().IsZero() {
					t.Fatalf("location = %+v, want zero", job.Location())
				}
				return
			}
			country, ok := job.Location().Country()
			if !ok || country.Code() != tc.wantCode {
				t.Fatalf("location = %+v, want country %s", job.Location(), tc.wantCode)
			}
		})
	}
}

func TestChainDoesNotRejectAJobForItsPostingLanguage(t *testing.T) {
	cases := map[string]struct {
		body string
		want string
	}{
		"spanish": {"Buscamos usted nosotros con experiencia en el equipo de la empresa. Contract: CLT. Work model: remote.", "es"},
		"german":  {"Wir suchen einen Entwickler f\xc3\xbcr unser Team mit Erfahrung und Kenntnisse. Contract: CLT. Work model: remote.", "de"},
		"chinese": {strings.Repeat("我们正在寻找一名后端工程师。", 8) + " Contract: CLT. Work model: remote.", "zh"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			raw := chainRaw()
			raw.Body = c.body

			job := mustAccept(t, raw).job

			if job.Language().Primary() != c.want {
				t.Fatalf("language = %s, want %s", job.Language().Primary(), c.want)
			}
		})
	}
}

func TestChainRejectsAPostingWhoseLanguageIsUndetermined(t *testing.T) {
	raw := chainRaw()
	raw.Body = "Contract: CLT. Work model: remote."

	mustReject(t, raw, domain.ReasonLanguageMissing)
}

func TestChainFeedsCollectJobsAndStoresTheRejectionReason(t *testing.T) {
	banned := chainRaw()
	banned.Title = "Senior Backend Developer (Python)"
	banned.SourceURL = chainURL + "/python"
	source := testkit.NewFakeSource("fake", []app.RawJob{chainRaw(), banned}, nil)
	repository := testkit.NewFakeRepository()
	publisher := testkit.NewFakePublisher()
	useCase := app.NewCollectJobs(
		[]app.JobSource{source}, testChain(t).Extract, chainPolicy(t), repository,
		publishJobFor(t, repository, publisher), nil,
		testkit.NewFakeClock(time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)),
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)

	report, err := useCase.Run(t.Context())

	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := report.Sources[0]; got.Published != 1 || got.Rejected != 1 || got.Failed != 0 {
		t.Fatalf("report = %+v, want 1 published, 1 rejected", got)
	}
	rejections := repository.Rejections()
	if len(rejections) != 1 || rejections[0].Reason != domain.ReasonLanguageBanned ||
		rejections[0].Raw.SourceURL != banned.SourceURL {
		t.Fatalf("rejections = %+v", rejections)
	}
}

func TestChainPrefersKnownStructuredLevelTypeAndAreaOverText(t *testing.T) {
	raw := chainRaw()
	raw.Title = "Junior Frontend Developer"
	raw.Body = englishBody + " Work model: remote."
	raw.Level = "senior"
	raw.Type = "B2B"
	raw.Category = "devops"

	job := mustAccept(t, raw).job

	if job.Level() != domain.LevelSenior || job.ContractType() != domain.ContractContractor ||
		job.Area() != domain.AreaDevops {
		t.Fatalf("classification = %s %s %s, want senior contractor devops",
			job.Level(), job.ContractType(), job.Area())
	}
}

func TestChainFallsBackToTextWhenStructuredFieldsMapToNothing(t *testing.T) {
	raw := chainRaw()
	raw.Level = "Midweight"
	raw.Type = "Full-Time"
	raw.Category = "Science & Analytics"

	job := mustAccept(t, raw).job

	if job.Level() != domain.LevelSenior || job.ContractType() != domain.ContractEmployee ||
		job.Area() != domain.AreaBackend {
		t.Fatalf("classification = %s %s %s, want senior employee backend",
			job.Level(), job.ContractType(), job.Area())
	}
}

func TestChainFallbackCategoryAreaYieldsToSpecificAreaFromTitleOrText(t *testing.T) {
	for name, modify := range map[string]func(*app.RawJob){
		"specific area in title": func(raw *app.RawJob) {
			raw.Title = "Senior Backend Developer"
		},
		"specific area in body": func(raw *app.RawJob) {
			raw.Title = "Senior Developer"
			raw.Body = englishBody + " Looking for backend experience. Work model: remote."
		},
	} {
		t.Run(name, func(t *testing.T) {
			raw := chainRaw()
			raw.Category = "software engineer"
			modify(&raw)

			job := mustAccept(t, raw).job

			if job.Area() != domain.AreaBackend {
				t.Fatalf("area = %s, want backend", job.Area())
			}
		})
	}
}

func TestChainFallbackCategoryAreaIsUsedWhenTitleAndTextGiveNoSpecificArea(t *testing.T) {
	raw := chainRaw()
	raw.Title = "Senior Developer"
	raw.Body = englishBody + " Work model: remote."
	raw.Category = "software engineer"

	job := mustAccept(t, raw).job

	if job.Area() != domain.AreaSoftwareEngineer {
		t.Fatalf("area = %s, want software-engineer", job.Area())
	}
}

func TestChainClassifiesTitleWithMultipleAreasByFirstMention(t *testing.T) {
	raw := chainRaw()
	raw.Title = "Senior Frontend and Backend Developer"
	raw.Body = englishBody + " Work model: remote."

	job := mustAccept(t, raw).job

	if job.Area() != domain.AreaFrontend {
		t.Fatalf("area = %s, want frontend", job.Area())
	}
}

func TestChainClassifiesMixedStructuredLevelAndKeepsCandidateApplyLinkUnchanged(t *testing.T) {
	raw := chainRaw()
	raw.Title = "Junior Backend Developer (Go)"
	raw.Body = "We are looking for an engineer to join our backend team with strong experience."
	raw.WorkModel = "remote"
	raw.Level = "Senior, Manager"
	raw.Type = "Full Time"
	raw.ApplyLink = "https://jobs.example/apply/backend?utm_source=api&ref=himalayas"

	candidate, err := testChain(t).Extract(raw)
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if candidate.Level != domain.LevelSenior {
		t.Errorf("level = %q, want senior from structured seniority", candidate.Level)
	}
	if candidate.ContractType != "" {
		t.Errorf("contract type = %q, want empty when unmapped and absent from text", candidate.ContractType)
	}
	if candidate.WorkModel != domain.WorkModelRemote {
		t.Errorf("work model = %q, want remote", candidate.WorkModel)
	}
	if candidate.ApplyLink != raw.ApplyLink {
		t.Errorf("apply link = %q, want %q unchanged", candidate.ApplyLink, raw.ApplyLink)
	}
}

func TestChainMapsJoinedDepartmentAndTeamCategoryWithSpecificAndFallbackRules(t *testing.T) {
	for name, tc := range map[string]struct {
		title    string
		category string
		wantArea domain.Area
	}{
		"specific team beats title": {
			title:    "Senior Frontend Developer",
			category: "Engineering, Security",
			wantArea: domain.AreaSecurity,
		},
		"fallback department yields to title": {
			title:    "Senior Backend Developer",
			category: "software engineer, Platform",
			wantArea: domain.AreaBackend,
		},
		"fallback department used without specific text": {
			title:    "Senior Developer",
			category: "software engineer, Platform",
			wantArea: domain.AreaSoftwareEngineer,
		},
	} {
		t.Run(name, func(t *testing.T) {
			raw := chainRaw()
			raw.Title = tc.title
			raw.Category = tc.category

			job := mustAccept(t, raw).job

			if job.Area() != tc.wantArea {
				t.Fatalf("area = %s, want %s", job.Area(), tc.wantArea)
			}
		})
	}
}
