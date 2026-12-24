package app_test

import (
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

const (
	maxTitleUnits = 100
	maxBodyUnits  = 4000

	maxClassicBodyUnits = 2000

	abroadWarning = "Outside Brazil: confirm that the company sponsors a visa or relocation before you apply."
)

func units(s string) int { return len(utf16.Encode([]rune(s))) }

func englishMessages() app.Messages {
	messages := postMessages()
	maps.Copy(messages, testkit.TagMessages())
	for _, level := range domain.Levels() {
		messages[app.RoleKey(app.RoleKindLevel, string(level))] = "L-" + string(level)
	}
	return messages
}

func postMessages() app.Messages {
	return app.Messages{
		app.MessageRole:                   "Role",
		app.MessageCompany:                "Company",
		app.MessageLevel:                  "Level",
		app.MessageArea:                   "Area",
		app.MessageContract:               "Contract",
		app.MessageWorkModel:              "Work model",
		app.MessageSalary:                 "Salary",
		app.MessageLocation:               "Location",
		app.MessageLanguage:               "Posting language",
		app.MessageStack:                  "Stack",
		app.MessagePublished:              "Published",
		app.MessageApplyLink:              "Apply link",
		app.MessageSource:                 "Source",
		app.MessageSummary:                "Summary",
		app.MessageLanguageWarning:        "Warning: the job also names languages outside the community policy: {languages}",
		app.MessageAbroadWarning:          abroadWarning,
		app.MessageTitleWorldwide:         "Worldwide",
		app.MessagePostUnknown:            "Not informed",
		app.MessageSalaryNone:             "Not informed",
		app.MessageTitleClosed:            "[Closed]",
		app.MessageNoticeGone:             "This job is no longer available.",
		app.MessageDateFormat:             "01/02/2006",
		app.MessageLocale:                 "en",
		app.PeriodKey(domain.PeriodHour):  "Hour",
		app.PeriodKey(domain.PeriodMonth): "Month",
		app.PeriodKey(domain.PeriodYear):  "Year",
	}
}

func messagesWithLabelsOf(length int) app.Messages {
	messages := englishMessages()
	for _, key := range app.PostMessageKeys() {
		switch key {
		case app.MessageLanguageWarning, app.MessageAbroadWarning, app.MessageTitleWorldwide, app.MessageSalaryNone,
			app.MessageTitleClosed, app.MessageNoticeGone,
			app.MessageDateFormat, app.MessageLocale,
			app.PeriodKey(domain.PeriodHour), app.PeriodKey(domain.PeriodMonth), app.PeriodKey(domain.PeriodYear):
		default:
			messages[key] = strings.Repeat("x", length)
		}
	}
	return messages
}

func rendererFor(t *testing.T, messages app.Messages) app.PostRenderer {
	t.Helper()
	renderer, err := app.NewPostRenderer(messages)
	if err != nil {
		t.Fatalf("NewPostRenderer: %v", err)
	}
	return renderer
}

func salaryOf(t *testing.T, code string, lower, upper int64, period domain.Period) domain.Salary {
	t.Helper()
	currency, err := domain.NewCurrency(code)
	if err != nil {
		t.Fatalf("NewCurrency(%q): %v", code, err)
	}
	low, err := domain.NewMoney(lower, currency)
	if err != nil {
		t.Fatalf("NewMoney: %v", err)
	}
	high, err := domain.NewMoney(upper, currency)
	if err != nil {
		t.Fatalf("NewMoney: %v", err)
	}
	salary, err := domain.NewSalary(low, high, period)
	if err != nil {
		t.Fatalf("NewSalary: %v", err)
	}
	return salary
}

func countryLocation(t *testing.T, code string) domain.Location {
	t.Helper()
	c, err := domain.NewCountry(code)
	if err != nil {
		t.Fatalf("NewCountry: %v", err)
	}
	return domain.CountryLocation(c)
}

func remoteIn(t *testing.T, codes ...string) domain.Location {
	t.Helper()
	countries := make([]domain.Country, len(codes))
	for i, code := range codes {
		c, err := domain.NewCountry(code)
		if err != nil {
			t.Fatalf("NewCountry: %v", err)
		}
		countries[i] = c
	}
	scope, err := domain.CountriesScope(countries...)
	if err != nil {
		t.Fatalf("CountriesScope: %v", err)
	}
	return domain.RemoteLocation(scope)
}

func languageOf(t *testing.T, tag string) domain.ContentLanguage {
	t.Helper()
	l, err := domain.NewContentLanguage(tag)
	if err != nil {
		t.Fatalf("NewContentLanguage: %v", err)
	}
	return l
}

func jobWith(t *testing.T, mutate func(c *domain.JobCandidate)) domain.Job {
	t.Helper()
	candidate := candidateFor(t, "https://jobs.example/jobs/1", domain.LanguageJava).JobCandidate
	mutate(&candidate)
	job, err := domain.NewJob(candidate)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	return job
}

func render(t *testing.T, renderer app.PostRenderer, job domain.Job, evaluation domain.LanguageEvaluation) app.Post {
	t.Helper()
	post, err := renderer.Render(job, evaluation)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	return post
}

func snapshot(post app.Post) []byte {
	return []byte("title: " + post.Title + "\ntags: " + strings.Join(post.Tags, ", ") + "\n---\n" + post.Body + "\n")
}

type goldenJob struct {
	name       string
	mutate     func(t *testing.T, c *domain.JobCandidate)
	evaluation domain.LanguageEvaluation
}

func goldenJobs() []goldenJob {
	return []goldenJob{
		{
			name: "post_backend_senior_brl",
			mutate: func(t *testing.T, c *domain.JobCandidate) {
				c.Company, c.Level, c.Area = "Acme", domain.LevelSenior, domain.AreaBackend
				c.ContractType, c.WorkModel = domain.ContractEmployee, domain.WorkModelRemote
				c.Salary = salaryOf(t, "BRL", 900000, 1200000, domain.PeriodMonth)
				c.Location, c.Language = remoteIn(t, "BR"), languageOf(t, "pt-BR")
				c.StackLanguages = []domain.ProgrammingLanguage{domain.LanguagePHP, domain.LanguageJava}
				c.SourceName, c.SourceURL = "tabnews", "https://jobs.example/jobs/1"
				c.ApplyLink = "https://jobs.example/apply/1"
				c.Summary = "Build and run the payments API."
				c.PublishedAt = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
			},
			evaluation: domain.LanguageEvaluation{
				Reason: domain.ReasonLanguageWarning,
				Banned: []domain.ProgrammingLanguage{domain.LanguagePHP},
			},
		},
		{
			name: "post_data_mid_nosalary",
			mutate: func(t *testing.T, c *domain.JobCandidate) {
				c.Company, c.Level, c.Area = "Initech", domain.LevelMid, domain.AreaBackend
				c.ContractType, c.WorkModel = domain.ContractEmployee, domain.WorkModelRemote
				c.Salary = domain.Salary{}
				c.Location, c.Language = domain.RemoteLocation(domain.WorldwideScope()), languageOf(t, "en-US")
				c.StackLanguages = []domain.ProgrammingLanguage{domain.LanguageGo}
				c.SourceName, c.SourceURL = "github", "https://jobs.example/gh/9"
				c.ApplyLink = "https://jobs.example/apply/9"
				c.Summary = "Maintain the billing service."
				c.PublishedAt = time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC)
			},
		},
		{
			name: "post_frontend_junior_usd",
			mutate: func(t *testing.T, c *domain.JobCandidate) {
				c.Company, c.Level, c.Area = "Globex", domain.LevelJunior, domain.AreaFrontend
				c.ContractType, c.WorkModel = domain.ContractContractor, domain.WorkModelRemote
				c.Salary = salaryOf(t, "USD", 5000, 5000, domain.PeriodHour)
				c.Location, c.Language = domain.RemoteLocation(domain.WorldwideScope()), languageOf(t, "en-US")
				c.StackLanguages = []domain.ProgrammingLanguage{domain.LanguageJavaScript, domain.LanguageTypeScript}
				c.SourceName, c.SourceURL = "github", "https://jobs.example/gh/7"
				c.ApplyLink, c.Summary = "", ""
				c.PublishedAt = time.Date(2026, 11, 30, 8, 0, 0, 0, time.UTC)
			},
		},
		{
			name: "post_mobile_mid_eur",
			mutate: func(t *testing.T, c *domain.JobCandidate) {
				c.Company, c.Level, c.Area = "Initech", domain.LevelMid, domain.AreaMobile
				c.ContractType, c.WorkModel = domain.ContractEmployee, domain.WorkModelHybrid
				c.Salary = salaryOf(t, "EUR", 4500000, 6000000, domain.PeriodYear)
				c.Location, c.Language = countryLocation(t, "DE"), languageOf(t, "de")
				c.StackLanguages = []domain.ProgrammingLanguage{domain.LanguageKotlin, domain.LanguageJava}
				c.SourceName, c.SourceURL = "gitlab", "https://jobs.example/gl/3"
				c.ApplyLink = "https://jobs.example/gl/3/apply"
				c.Summary = "Ship the Android app."
				c.PublishedAt = time.Date(2026, 12, 2, 9, 30, 0, 0, time.UTC)
			},
		},
		{
			name: "post_devops_specialist_jpy",
			mutate: func(t *testing.T, c *domain.JobCandidate) {
				c.Company, c.Level, c.Area = "Umbrella", domain.LevelSpecialist, domain.AreaDevops
				c.ContractType, c.WorkModel = domain.ContractContractor, domain.WorkModelOnsite
				c.Salary = salaryOf(t, "JPY", 600000, 900000, domain.PeriodMonth)
				c.Location, c.Language = countryLocation(t, "JP"), languageOf(t, "ja")
				c.StackLanguages = nil
				c.SourceName, c.SourceURL = "apinfo", "https://jobs.example/ap/9"
				c.ApplyLink, c.Summary = "", ""
				c.PublishedAt = time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
			},
		},
		{
			name: "post_security_trainee_kwd",
			mutate: func(t *testing.T, c *domain.JobCandidate) {
				c.Company, c.Level, c.Area = "Wayne", domain.LevelTrainee, domain.AreaSecurity
				c.ContractType, c.WorkModel = domain.ContractEmployee, domain.WorkModelRemote
				c.Salary = salaryOf(t, "KWD", 1500500, 1500500, domain.PeriodMonth)
				c.Location, c.Language = remoteIn(t, "KW", "BR"), languageOf(t, "ar")
				c.StackLanguages = []domain.ProgrammingLanguage{
					domain.LanguageGo, domain.LanguageCPP, domain.LanguageC, domain.LanguageRust,
				}
				c.SourceName, c.SourceURL = "tabnews", "https://jobs.example/jobs/55"
				c.ApplyLink = "https://jobs.example/apply/55"
				c.Summary = "Harden the build pipeline."
				c.PublishedAt = time.Date(2026, 12, 4, 23, 59, 0, 0, time.UTC)
			},
		},
	}
}

func TestPostRendererMatchesTheGoldenFiles(t *testing.T) {
	renderer := rendererFor(t, englishMessages())
	for _, g := range goldenJobs() {
		t.Run(g.name, func(t *testing.T) {
			job := jobWith(t, func(c *domain.JobCandidate) { g.mutate(t, c) })
			testkit.AssertGolden(t, g.name, snapshot(render(t, renderer, job, g.evaluation)))
		})
	}
}

func TestPostRendererIsDeterministic(t *testing.T) {
	renderer := rendererFor(t, englishMessages())
	for _, g := range goldenJobs() {
		t.Run(g.name, func(t *testing.T) {
			job := jobWith(t, func(c *domain.JobCandidate) { g.mutate(t, c) })
			first := snapshot(render(t, renderer, job, g.evaluation))
			second := snapshot(render(t, renderer, job, g.evaluation))
			if string(first) != string(second) {
				t.Fatalf("two renders differ:\n%s\n%s", first, second)
			}
		})
	}
}

func TestPostRendererTitleAndBodyStayInsideTheLimits(t *testing.T) {
	renderer := rendererFor(t, englishMessages())
	for _, g := range goldenJobs() {
		t.Run(g.name, func(t *testing.T) {
			job := jobWith(t, func(c *domain.JobCandidate) { g.mutate(t, c) })
			post := render(t, renderer, job, g.evaluation)
			if got := units(post.Title); got < 1 || got > maxTitleUnits {
				t.Fatalf("title has %d units: %q", got, post.Title)
			}
			if got := units(post.Body); got > maxBodyUnits {
				t.Fatalf("body has %d units", got)
			}
		})
	}
}

func TestPostRendererTitleListsTheThreeHighestPriorityLanguages(t *testing.T) {
	renderer := rendererFor(t, englishMessages())
	job := jobWith(t, func(c *domain.JobCandidate) {
		c.StackLanguages = []domain.ProgrammingLanguage{
			domain.LanguageJava, domain.LanguageSQL, domain.LanguageKotlin, domain.LanguageGo,
		}
	})
	post := render(t, renderer, job, domain.LanguageEvaluation{})
	if want := "[PT · BR] L-senior · T-backend · Java, Kotlin, Go | Acme"; post.Title != want {
		t.Fatalf("title = %q, want %q", post.Title, want)
	}
	if !strings.Contains(post.Body, "Stack: Java, Kotlin, Go, SQL\n") {
		t.Fatalf("body does not list all four languages:\n%s", post.Body)
	}
}

func TestPostRendererTitleListsJavaBeforeSQL(t *testing.T) {
	renderer := rendererFor(t, englishMessages())
	job := jobWith(t, func(c *domain.JobCandidate) {
		c.StackLanguages = []domain.ProgrammingLanguage{domain.LanguageSQL, domain.LanguageJava}
	})
	post := render(t, renderer, job, domain.LanguageEvaluation{})
	if want := "[PT · BR] L-senior · T-backend · Java, SQL | Acme"; post.Title != want {
		t.Fatalf("title = %q, want %q", post.Title, want)
	}
}

func TestPostRendererTitleWithoutLanguages(t *testing.T) {
	renderer := rendererFor(t, englishMessages())
	job := jobWith(t, func(c *domain.JobCandidate) { c.StackLanguages = nil })
	post := render(t, renderer, job, domain.LanguageEvaluation{})
	if want := "[PT · BR] L-senior · T-backend | Acme"; post.Title != want {
		t.Fatalf("title = %q, want %q", post.Title, want)
	}
	if strings.Contains(post.Body, "Stack:") {
		t.Fatalf("a job without languages shows a stack field:\n%s", post.Body)
	}
}

func latamLocation(t *testing.T) domain.Location {
	t.Helper()
	scope, err := domain.RegionScope(domain.RegionLatam)
	if err != nil {
		t.Fatalf("RegionScope: %v", err)
	}
	return domain.RemoteLocation(scope)
}

func TestPostRendererTitlePrefixShowsTheLanguageAndTheScope(t *testing.T) {
	worldwide := domain.RemoteLocation(domain.WorldwideScope())
	tests := []struct {
		name     string
		location domain.Location
		language string
		level    domain.Level
		area     domain.Area
		stack    []domain.ProgrammingLanguage
		company  string
		want     string
	}{
		{
			name: "onsite in Brazil in Portuguese", location: countryLocation(t, "BR"), language: "pt-BR",
			level: domain.LevelJunior, area: domain.AreaBackend,
			stack:   []domain.ProgrammingLanguage{domain.LanguageGo, domain.LanguagePython},
			company: "Acme", want: "[PT · BR] L-junior · T-backend · Go, Python | Acme",
		},
		{
			name: "remote worldwide in English", location: worldwide, language: "en",
			level: domain.LevelSenior, area: domain.AreaFrontend,
			stack:   []domain.ProgrammingLanguage{domain.LanguageTypeScript},
			company: "Globex", want: "[EN · Worldwide] L-senior · T-frontend · TypeScript | Globex",
		},
		{
			name: "remote for a region", location: latamLocation(t), language: "es",
			level: domain.LevelMid, area: domain.AreaQA, company: "Initech",
			want: "[ES · LATAM] L-mid · T-qa | Initech",
		},
		{
			name: "remote for one country", location: remoteIn(t, "BR"), language: "pt",
			level: domain.LevelMid, area: domain.AreaQA, company: "Initech",
			want: "[PT · BR] L-mid · T-qa | Initech",
		},
		{
			name: "remote for three countries", location: remoteIn(t, "BR", "AR", "PT"), language: "es",
			level: domain.LevelMid, area: domain.AreaQA, company: "Initech",
			want: "[ES · BR/AR/PT] L-mid · T-qa | Initech",
		},
		{
			name: "remote for five countries", location: remoteIn(t, "BR", "AR", "PT", "CL", "PE"), language: "es",
			level: domain.LevelMid, area: domain.AreaQA, company: "Initech",
			want: "[ES · BR/AR/PT+2] L-mid · T-qa | Initech",
		},
	}
	renderer := rendererFor(t, englishMessages())
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			job := jobWith(t, func(c *domain.JobCandidate) {
				c.Location, c.Language = tt.location, languageOf(t, tt.language)
				c.WorkModel = domain.WorkModelRemote
				if country, ok := tt.location.Country(); ok && country.Code() != "" {
					c.WorkModel = domain.WorkModelOnsite
				}
				c.Level, c.Area, c.StackLanguages, c.Company = tt.level, tt.area, tt.stack, tt.company
			})
			post := render(t, renderer, job, domain.LanguageEvaluation{})
			if post.Title != tt.want {
				t.Fatalf("title = %q, want %q", post.Title, tt.want)
			}
		})
	}
}

func TestPostRendererWorldwideWordComesFromTheBundle(t *testing.T) {
	messages := englishMessages()
	messages[app.MessageTitleWorldwide] = "Mundo"
	renderer := rendererFor(t, messages)
	job := jobWith(t, func(c *domain.JobCandidate) {
		c.Location = domain.RemoteLocation(domain.WorldwideScope())
		c.Language = languageOf(t, "en")
	})
	post := render(t, renderer, job, domain.LanguageEvaluation{})
	if want := "[EN · Mundo] L-senior · T-backend · Java | Acme"; post.Title != want {
		t.Fatalf("title = %q, want %q", post.Title, want)
	}
	if !strings.Contains(post.Body, "Location: Mundo\n") || !strings.Contains(post.Body, "Posting language: English\n") {
		t.Fatalf("the body lines do not use the bundle word and language name:\n%s", post.Body)
	}
}

func TestPostRendererUsesBundleNamesForLevelAndAreaInTitle(t *testing.T) {
	messages := englishMessages()
	messages[app.RoleKey(app.RoleKindLevel, string(domain.LevelMid))] = "Pleno"
	messages[app.AreaTagKey(domain.AreaDevops)] = "DevOps"
	renderer := rendererFor(t, messages)
	job := jobWith(t, func(c *domain.JobCandidate) {
		c.Location = countryLocation(t, "BR")
		c.WorkModel = domain.WorkModelOnsite
		c.Language = languageOf(t, "pt-BR")
		c.Level, c.Area = domain.LevelMid, domain.AreaDevops
		c.StackLanguages = []domain.ProgrammingLanguage{domain.LanguageGo, domain.LanguagePython}
		c.Company = "Proativa RH"
	})
	post := render(t, renderer, job, domain.LanguageEvaluation{})
	if want := "[PT · BR] Pleno · DevOps · Go, Python | Proativa RH"; post.Title != want {
		t.Fatalf("title = %q, want %q", post.Title, want)
	}
}

func TestPostRendererBodyShowsTranslatedLocationAndLanguageLines(t *testing.T) {
	renderer := rendererFor(t, englishMessages())
	job := jobWith(t, func(c *domain.JobCandidate) {
		c.Location = remoteIn(t, "BR", "AR", "PT", "CL", "PE")
		c.Language = languageOf(t, "es")
	})
	post := render(t, renderer, job, domain.LanguageEvaluation{})
	if !strings.Contains(post.Body, "Location: Brazil, Argentina, Portugal +2\n") ||
		!strings.Contains(post.Body, "Posting language: Spanish\n") {
		t.Fatalf("body = %s", post.Body)
	}
}

func TestPostRendererKeepsThePrefixTheLevelAndTheAreaWhole(t *testing.T) {
	var countries []domain.Country
	brazil, err := domain.NewCountry("BR")
	if err != nil {
		t.Fatalf("NewCountry: %v", err)
	}
	countries = append(countries, brazil)
	for first := 'A'; first <= 'Z'; first++ {
		for second := 'A'; second <= 'Z'; second++ {
			code := string([]rune{first, second})
			country, err := domain.NewCountry(code)
			if err == nil && code != "BR" {
				countries = append(countries, country)
			}
		}
	}
	if len(countries) < 200 {
		t.Fatalf("only %d countries known, want the whole ISO list", len(countries))
	}
	scope, err := domain.CountriesScope(countries...)
	if err != nil {
		t.Fatalf("CountriesScope: %v", err)
	}
	renderer := rendererFor(t, englishMessages())
	job := jobWith(t, func(c *domain.JobCandidate) {
		c.Location = domain.RemoteLocation(scope)
		c.Language = languageOf(t, "zh")
		c.Company = strings.Repeat("C", domain.MaxCompanyLength)
		c.Level, c.Area = domain.LevelSpecialist, domain.AreaSoftwareEngineer
		c.StackLanguages = []domain.ProgrammingLanguage{
			domain.LanguageTypeScript, domain.LanguageJavaScript, domain.LanguageKotlin,
		}
	})
	post := render(t, renderer, job, domain.LanguageEvaluation{})
	wantScope := "BR/" + countries[1].Code() + "/" + countries[2].Code() + "+" + strconv.Itoa(len(countries)-3)
	wantHead := "[ZH · " + wantScope + "] L-specialist · T-software-engineer · Kotlin, TypeScript, JavaScript | "
	if !strings.HasPrefix(post.Title, wantHead) {
		t.Fatalf("title = %q, want it to start with %q", post.Title, wantHead)
	}
	if units(post.Title) != maxTitleUnits {
		t.Fatalf("title has %d units, want %d", units(post.Title), maxTitleUnits)
	}
}

func TestPostRendererTruncatesTheCompanyBeforeAnythingElse(t *testing.T) {
	renderer := rendererFor(t, englishMessages())
	job := jobWith(t, func(c *domain.JobCandidate) {
		c.Company = strings.Repeat("C", domain.MaxCompanyLength)
		c.Level, c.Area = domain.LevelSpecialist, domain.AreaSoftwareEngineer
		c.StackLanguages = []domain.ProgrammingLanguage{
			domain.LanguageSQL, domain.LanguageJava, domain.LanguageKotlin,
		}
	})
	post := render(t, renderer, job, domain.LanguageEvaluation{})
	want := "[PT · BR] L-specialist · T-software-engineer · Java, Kotlin, SQL | " + strings.Repeat("C", 32) + "…"
	if post.Title != want {
		t.Fatalf("title = %q, want %q", post.Title, want)
	}
	if units(post.Title) != maxTitleUnits {
		t.Fatalf("title has %d units, want %d", units(post.Title), maxTitleUnits)
	}
}

func TestPostRendererNeverSplitsASurrogatePairInTheTitle(t *testing.T) {
	renderer := rendererFor(t, englishMessages())
	emoji := string(rune(0x1F600))
	job := jobWith(t, func(c *domain.JobCandidate) {
		c.Company = strings.Repeat(emoji, 50)
		c.Level, c.Area = domain.LevelIntern, domain.AreaQA
		c.StackLanguages = []domain.ProgrammingLanguage{domain.LanguageGo}
	})
	post := render(t, renderer, job, domain.LanguageEvaluation{})
	if !utf8.ValidString(post.Title) {
		t.Fatalf("title is not valid UTF-8: %q", post.Title)
	}
	if units(post.Title) > maxTitleUnits {
		t.Fatalf("title has %d units", units(post.Title))
	}
	if !strings.HasSuffix(post.Title, strings.Repeat(emoji, 33)+"…") {
		t.Fatalf("title = %q", post.Title)
	}
}

func TestPostRendererGivesAtMostFourTags(t *testing.T) {
	renderer := rendererFor(t, englishMessages())
	for _, g := range goldenJobs() {
		t.Run(g.name, func(t *testing.T) {
			job := jobWith(t, func(c *domain.JobCandidate) { g.mutate(t, c) })
			post := render(t, renderer, job, g.evaluation)
			areaTag := testkit.TagName(string(job.Area()))
			if job.Area() == domain.AreaDevops {
				areaTag = testkit.TagName("operations")
			}
			want := []string{
				areaTag,
				testkit.TagName(string(job.WorkModel())),
				testkit.TagName(string(job.ContractType())),
			}
			if !slices.Equal(post.Tags, want) {
				t.Fatalf("tags = %v, want %v", post.Tags, want)
			}
			if len(post.Tags) > 4 {
				t.Fatalf("%d tags, want at most 4", len(post.Tags))
			}
		})
	}
}

func TestPostRendererShowsTheSourceURLWhenThereIsNoApplyLink(t *testing.T) {
	renderer := rendererFor(t, englishMessages())
	t.Run("without", func(t *testing.T) {
		job := jobWith(t, func(c *domain.JobCandidate) { c.ApplyLink = "" })
		post := render(t, renderer, job, domain.LanguageEvaluation{})
		if !strings.Contains(post.Body, "[Apply link](https://jobs.example/jobs/1)\n") &&
			!strings.HasSuffix(post.Body, "[Apply link](https://jobs.example/jobs/1)") {
			t.Fatalf("apply link field does not point to the source URL:\n%s", post.Body)
		}
	})
	t.Run("with", func(t *testing.T) {
		job := jobWith(t, func(c *domain.JobCandidate) { c.ApplyLink = "https://jobs.example/apply/9" })
		post := render(t, renderer, job, domain.LanguageEvaluation{})
		if !strings.Contains(post.Body, "[Apply link](https://jobs.example/apply/9)") {
			t.Fatalf("apply link field does not show the apply link:\n%s", post.Body)
		}
	})
}

func TestPostRendererFormatsTheSourceLinkWithTheSourceName(t *testing.T) {
	renderer := rendererFor(t, englishMessages())
	job := jobWith(t, func(c *domain.JobCandidate) {
		c.SourceName = "tabnews"
		c.SourceURL = "https://jobs.example/jobs/1"
	})
	post := render(t, renderer, job, domain.LanguageEvaluation{})
	if !strings.Contains(post.Body, "Source: [tabnews](https://jobs.example/jobs/1)") {
		t.Fatalf("source link field does not name the source:\n%s", post.Body)
	}
}

func TestPostRendererShowsTheWarningAfterTheStackOnly(t *testing.T) {
	renderer := rendererFor(t, englishMessages())
	job := jobWith(t, func(c *domain.JobCandidate) {
		c.StackLanguages = []domain.ProgrammingLanguage{domain.LanguageJava, domain.LanguagePHP, domain.LanguageRuby}
	})
	warning := domain.LanguageEvaluation{
		Reason: domain.ReasonLanguageWarning,
		Banned: []domain.ProgrammingLanguage{domain.LanguagePHP, domain.LanguageRuby},
	}
	lines := strings.Split(render(t, renderer, job, warning).Body, "\n")
	stackAt := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "Stack:") })
	if stackAt < 0 || stackAt+1 >= len(lines) {
		t.Fatalf("no stack line in %v", lines)
	}
	wantLine := "Warning: the job also names languages outside the community policy: PHP, Ruby"
	if lines[stackAt+1] != wantLine {
		t.Fatalf("line after the stack = %q, want %q", lines[stackAt+1], wantLine)
	}
	for _, evaluation := range []domain.LanguageEvaluation{{}, {Reason: domain.ReasonLanguageBanned}} {
		if body := render(t, renderer, job, evaluation).Body; strings.Contains(body, "Warning:") {
			t.Fatalf("a job without a language warning shows one:\n%s", body)
		}
	}
}

func TestPostRendererFormatsSalariesWithoutFloats(t *testing.T) {
	tests := []struct {
		name     string
		code     string
		lower    int64
		upper    int64
		period   domain.Period
		wantLine string
	}{
		{"two digits range", "BRL", 900000, 1200000, domain.PeriodMonth, "Salary: BRL 9000.00 - 12000.00 / Month\n"},
		{"fixed", "USD", 5000, 5000, domain.PeriodHour, "Salary: USD 50.00 / Hour\n"},
		{"no minor digits", "JPY", 600000, 900000, domain.PeriodMonth, "Salary: JPY 600000 - 900000 / Month\n"},
		{"three digits", "KWD", 1500500, 1500500, domain.PeriodYear, "Salary: KWD 1500.500 / Year\n"},
		{"cents below one", "EUR", 5, 99, domain.PeriodHour, "Salary: EUR 0.05 - 0.99 / Hour\n"},
		{"zero", "USD", 0, 0, domain.PeriodMonth, "Salary: USD 0.00 / Month\n"},
		{"widest amount", "USD", 9223372036854775806, 9223372036854775807, domain.PeriodYear,
			"Salary: USD 92233720368547758.06 - 92233720368547758.07 / Year\n"},
	}
	renderer := rendererFor(t, englishMessages())
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			job := jobWith(t, func(c *domain.JobCandidate) {
				c.Salary = salaryOf(t, tt.code, tt.lower, tt.upper, tt.period)
			})
			body := render(t, renderer, job, domain.LanguageEvaluation{}).Body
			if !strings.Contains(body, tt.wantLine) {
				t.Fatalf("body lacks %q:\n%s", tt.wantLine, body)
			}
		})
	}
}

func maximumJob(t *testing.T) (domain.Job, domain.LanguageEvaluation) {
	t.Helper()
	link := func(prefix string, length int) string {
		return prefix + strings.Repeat("a", length-len(prefix))
	}
	job := jobWith(t, func(c *domain.JobCandidate) {
		c.Title = strings.Repeat("T", domain.MaxTitleLength)
		c.Company = strings.Repeat("C", domain.MaxCompanyLength)
		c.SourceName = strings.Repeat("S", domain.MaxSourceNameLength)
		c.SourceURL = link("https://jobs.example/", domain.MaxSourceURLLength)
		c.ApplyLink = link("https://jobs.example/apply/", domain.MaxApplyLinkLength)
		c.Summary = strings.Repeat("Mmmm ", domain.MaxSummaryLength/5-1) + "Mmmmm"
		c.Level, c.Area = domain.LevelSpecialist, domain.AreaSoftwareEngineer
		c.ContractType, c.WorkModel = domain.ContractEmployee, domain.WorkModelHybrid
		c.Location = countryLocation(t, "BR")
		c.Salary = salaryOf(t, "USD", 9223372036854775806, 9223372036854775807, domain.PeriodMonth)
		c.StackLanguages = domain.ProgrammingLanguages()
	})
	evaluation := domain.LanguageEvaluation{
		Reason: domain.ReasonLanguageWarning,
		Banned: []domain.ProgrammingLanguage{domain.LanguagePHP, domain.LanguageRuby},
	}
	return job, evaluation
}

func longestLabels() app.Messages {
	messages := messagesWithLabelsOf(20)
	messages[app.MessageLanguageWarning] = strings.Repeat("w", 69) + "{languages}"
	return messages
}

func TestPostRendererFitsTheLargestJobWithTheLongestLabels(t *testing.T) {
	job, evaluation := maximumJob(t)
	post := render(t, rendererFor(t, longestLabels()), job, evaluation)
	if got := units(post.Body); got > maxBodyUnits {
		t.Fatalf("body has %d units, want at most %d", got, maxBodyUnits)
	}
	if units(post.Title) > maxTitleUnits {
		t.Fatalf("title has %d units", units(post.Title))
	}
	if !strings.Contains(post.Body, job.ApplyLink()) {
		t.Fatal("the apply link is not whole")
	}
	if !strings.Contains(post.Body, job.Summary()) {
		t.Fatal("the summary was cut although the body fits")
	}
	if strings.Contains(post.Body, "…") {
		t.Fatalf("the body was truncated although it fits:\n%s", post.Body)
	}
	for _, language := range domain.ProgrammingLanguages() {
		if !strings.Contains(post.Body, string(language)) {
			t.Fatalf("the body lacks %s", language)
		}
	}
}

func TestPostRendererCutsOnlyTheSummaryFirst(t *testing.T) {
	job, evaluation := maximumJob(t)
	label := strings.Repeat("x", 100)
	post := render(t, rendererFor(t, messagesWithLabelsOf(len(label))), job, evaluation)
	if got := units(post.Body); got > maxBodyUnits {
		t.Fatalf("body has %d units", got)
	}
	var summaryLine string
	for _, line := range strings.Split(post.Body, "\n") {
		if strings.HasPrefix(line, label+": M") {
			summaryLine = line
		}
	}
	if !strings.HasSuffix(summaryLine, "…") {
		t.Fatalf("summary line = %q, want a cut summary ending with an ellipsis", summaryLine)
	}
	kept := strings.TrimSuffix(strings.TrimPrefix(summaryLine, label+": "), "…")
	if !strings.HasPrefix(job.Summary(), kept+" ") {
		t.Fatalf("kept summary = %q, want it to end at a word boundary", kept)
	}
	if !strings.Contains(post.Body, job.ApplyLink()) || !strings.Contains(post.Body, job.SourceURL()) {
		t.Fatal("the apply link or source link is not whole")
	}
	if !strings.Contains(post.Body, "Ruby") || strings.Count(post.Body, "…") != 1 {
		t.Fatalf("something other than the summary was cut:\n%s", post.Body)
	}
}

func TestPostRendererCutsTheStackWhenTheSummaryIsNotEnough(t *testing.T) {
	job, evaluation := maximumJob(t)
	label := strings.Repeat("x", 208)
	post := render(t, rendererFor(t, messagesWithLabelsOf(len(label))), job, evaluation)
	if got := units(post.Body); got > maxBodyUnits {
		t.Fatalf("body has %d units", got)
	}
	if strings.Contains(post.Body, "Mmmm") {
		t.Fatal("the summary is still in the body")
	}
	if !strings.Contains(post.Body, job.ApplyLink()) || !strings.Contains(post.Body, job.SourceURL()) {
		t.Fatal("the apply link or source link is not whole")
	}
	var stackLine string
	for _, line := range strings.Split(post.Body, "\n") {
		if strings.HasPrefix(line, label+": "+string(domain.ProgrammingLanguages()[0])) {
			stackLine = line
		}
	}
	if !strings.HasSuffix(stackLine, ", …") {
		t.Fatalf("stack line = %q, want a list cut after a whole item", stackLine)
	}
	items := strings.Split(strings.TrimPrefix(stackLine, label+": "), ", ")
	kept := items[:len(items)-1]
	if !slices.Equal(kept, stackNames(domain.ProgrammingLanguages()[:len(kept)])) {
		t.Fatalf("kept items = %v are not a prefix of the catalog", kept)
	}
}

func stackNames(languages []domain.ProgrammingLanguage) []string {
	names := make([]string, len(languages))
	for i, l := range languages {
		names[i] = string(l)
	}
	return names
}

func TestPostRendererFailsWhenNothingLeftToCutFits(t *testing.T) {
	job, evaluation := maximumJob(t)
	renderer := rendererFor(t, messagesWithLabelsOf(300))
	post, err := renderer.Render(job, evaluation)
	if !errors.Is(err, app.ErrPostTooLong) {
		t.Fatalf("Render error = %v, want ErrPostTooLong", err)
	}
	if post.Title != "" || post.Body != "" || post.Tags != nil {
		t.Fatalf("a failed render returned %+v", post)
	}
}

func TestNewPostRendererRequiresEveryMessage(t *testing.T) {
	keys := append([]string{}, app.PostMessageKeys()...)
	for _, level := range domain.Levels() {
		keys = append(keys, app.RoleKey(app.RoleKindLevel, string(level)))
	}
	for _, key := range keys {
		t.Run(key, func(t *testing.T) {
			missing := englishMessages()
			delete(missing, key)
			renderer, err := app.NewPostRenderer(missing)
			if !errors.Is(err, app.ErrMissingMessage) {
				t.Fatalf("missing key: renderer %+v, error = %v, want ErrMissingMessage", renderer, err)
			}
			blank := englishMessages()
			blank[key] = "  "
			renderer, err = app.NewPostRenderer(blank)
			if !errors.Is(err, app.ErrMissingMessage) {
				t.Fatalf("blank message: renderer %+v, error = %v, want ErrMissingMessage", renderer, err)
			}
		})
	}
}

func TestPostMessageKeysAreDistinctAndPrefixed(t *testing.T) {
	keys := app.PostMessageKeys()
	if len(keys) != 26 {
		t.Fatalf("%d keys, want 26", len(keys))
	}
	seen := map[string]bool{}
	for _, key := range keys {
		if seen[key] || !strings.HasPrefix(key, "post.") {
			t.Fatalf("key %q is repeated or not under post.", key)
		}
		seen[key] = true
	}
}

func TestPostRendererKeepsItsOwnCopyOfTheMessages(t *testing.T) {
	messages := englishMessages()
	renderer := rendererFor(t, messages)
	messages[app.MessageRole] = "Changed"
	job := jobWith(t, func(*domain.JobCandidate) {})
	if body := render(t, renderer, job, domain.LanguageEvaluation{}).Body; !strings.HasPrefix(body, "Role: ") {
		t.Fatalf("the renderer follows later changes of the map:\n%s", body)
	}
}

func TestPostRendererMentionsNoRole(t *testing.T) {
	job, evaluation := acceptedJob(t, domain.LanguageGo)
	post := render(t, rendererFor(t, englishMessages()), job, evaluation)
	if strings.Contains(post.Body, "<@") {
		t.Fatalf("body = %q, want no mention", post.Body)
	}
}

func TestPostRendererFormatsDatesByLocale(t *testing.T) {
	job := jobWith(t, func(c *domain.JobCandidate) {
		c.PublishedAt = time.Date(2026, 11, 24, 15, 0, 0, 0, time.UTC)
	})

	enPost := render(t, rendererFor(t, englishMessages()), job, domain.LanguageEvaluation{})
	if !strings.Contains(enPost.Body, "Published: 11/24/2026\n") {
		t.Fatalf("en body missing 11/24/2026:\n%s", enPost.Body)
	}

	ptMessages := englishMessages()
	ptMessages[app.MessageDateFormat] = "02/01/2006"
	ptMessages[app.MessageLocale] = "pt-BR"
	ptPost := render(t, rendererFor(t, ptMessages), job, domain.LanguageEvaluation{})
	if !strings.Contains(ptPost.Body, "Published: 24/11/2026\n") {
		t.Fatalf("pt-BR body missing 24/11/2026:\n%s", ptPost.Body)
	}
}

func TestPostRendererRendersRegionScopeInLocationLine(t *testing.T) {
	scope, err := domain.RegionScope(domain.RegionLatam)
	if err != nil {
		t.Fatalf("RegionScope: %v", err)
	}
	job := jobWith(t, func(c *domain.JobCandidate) {
		c.Location = domain.RemoteLocation(scope)
	})
	post := render(t, rendererFor(t, englishMessages()), job, domain.LanguageEvaluation{})
	if !strings.Contains(post.Body, "Location: LATAM\n") {
		t.Fatalf("body missing LATAM location:\n%s", post.Body)
	}
}

func TestPostRendererOmitsMissingTitlePartsAndShowsUnknownInBody(t *testing.T) {
	messages := englishMessages()
	messages[app.AreaTagKey(domain.AreaBackend)] = "Backend"
	messages[app.MessagePostUnknown] = "Not informed"
	renderer := rendererFor(t, messages)

	t.Run("no contract, level, work model, location, or stack", func(t *testing.T) {
		job := jobWith(t, func(c *domain.JobCandidate) {
			c.Language = languageOf(t, "en")
			c.Area = domain.AreaBackend
			c.Company = "Acme"
			c.ContractType = ""
			c.Level = ""
			c.WorkModel = ""
			c.Location = domain.Location{}
			c.StackLanguages = nil
			c.Summary = "Build APIs."
		})
		post := render(t, renderer, job, domain.LanguageEvaluation{})
		if want := "[EN] Backend | Acme"; post.Title != want {
			t.Fatalf("title = %q, want %q", post.Title, want)
		}
		if wantTags := []string{"Backend"}; !slices.Equal(post.Tags, wantTags) {
			t.Fatalf("tags = %v, want %v", post.Tags, wantTags)
		}
		for _, wantLine := range []string{
			"Level: Not informed",
			"Contract: Not informed",
			"Work model: Not informed",
			"Location: Not informed",
		} {
			if !slices.Contains(strings.Split(post.Body, "\n"), wantLine) {
				t.Fatalf("body lacks %q:\n%s", wantLine, post.Body)
			}
		}
		if strings.Contains(post.Body, abroadWarning) {
			t.Fatalf("unexpected abroad warning:\n%s", post.Body)
		}
		if blocks := strings.Split(post.Body, "\n\n"); len(blocks) != 5 {
			t.Fatalf("got %d blocks, want 5:\n%s", len(blocks), post.Body)
		}
	})

	t.Run("with level and stack, without location", func(t *testing.T) {
		job := jobWith(t, func(c *domain.JobCandidate) {
			c.Language = languageOf(t, "en")
			c.Location = domain.Location{}
			c.WorkModel = domain.WorkModelRemote
			c.StackLanguages = []domain.ProgrammingLanguage{domain.LanguageGo}
		})
		post := render(t, renderer, job, domain.LanguageEvaluation{})
		if want := "[EN] L-senior · Backend · Go | Acme"; post.Title != want {
			t.Fatalf("title = %q, want %q", post.Title, want)
		}
	})

	t.Run("with location, without level or stack", func(t *testing.T) {
		job := jobWith(t, func(c *domain.JobCandidate) {
			c.Language = languageOf(t, "en")
			c.Level = ""
			c.StackLanguages = nil
		})
		post := render(t, renderer, job, domain.LanguageEvaluation{})
		if want := "[EN · BR] Backend | Acme"; post.Title != want {
			t.Fatalf("title = %q, want %q", post.Title, want)
		}
	})
}

func TestNewPostRendererRejectsInvalidLocale(t *testing.T) {
	messages := englishMessages()
	messages[app.MessageLocale] = "!!!"
	if renderer, err := app.NewPostRenderer(messages); err == nil {
		t.Fatalf("expected error for invalid post.locale, got %+v", renderer)
	}
}

func TestPostRendererShowsAbroadWarningOnlyForOnsiteAndHybridOutsideBrazil(t *testing.T) {
	renderer := rendererFor(t, englishMessages())
	cases := []struct {
		name      string
		workModel domain.WorkModel
		location  domain.Location
		want      bool
	}{
		{"onsite outside Brazil", domain.WorkModelOnsite, countryLocation(t, "DE"), true},
		{"hybrid outside Brazil", domain.WorkModelHybrid, countryLocation(t, "JP"), true},
		{"onsite in Brazil", domain.WorkModelOnsite, countryLocation(t, "BR"), false},
		{"hybrid in Brazil", domain.WorkModelHybrid, countryLocation(t, "BR"), false},
		{"remote worldwide", domain.WorkModelRemote, domain.RemoteLocation(domain.WorldwideScope()), false},
		{"remote region", domain.WorkModelRemote, latamLocation(t), false},
		{"remote countries", domain.WorkModelRemote, remoteIn(t, "KW", "BR"), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			job := jobWith(t, func(c *domain.JobCandidate) {
				c.WorkModel = tc.workModel
				c.Location = tc.location
			})
			body := render(t, renderer, job, domain.LanguageEvaluation{}).Body
			lines := strings.Split(body, "\n")
			locAt := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "Location:") })
			if locAt < 0 || locAt+1 >= len(lines) {
				t.Fatalf("no location line in %v", lines)
			}
			if tc.want {
				if lines[locAt+1] != abroadWarning {
					t.Fatalf("line after location = %q, want %q", lines[locAt+1], abroadWarning)
				}
				return
			}
			if slices.Contains(lines, abroadWarning) {
				t.Fatalf("unexpected abroad warning in body:\n%s", body)
			}
		})
	}
}

func TestPostRendererShowsBothAbroadAndLanguageWarningsInPlace(t *testing.T) {
	renderer := rendererFor(t, englishMessages())
	job := jobWith(t, func(c *domain.JobCandidate) {
		c.WorkModel = domain.WorkModelOnsite
		c.Location = countryLocation(t, "DE")
		c.StackLanguages = []domain.ProgrammingLanguage{domain.LanguageJava, domain.LanguagePHP}
	})
	evaluation := domain.LanguageEvaluation{
		Reason: domain.ReasonLanguageWarning,
		Banned: []domain.ProgrammingLanguage{domain.LanguagePHP},
	}
	lines := strings.Split(render(t, renderer, job, evaluation).Body, "\n")
	locAt := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "Location:") })
	stackAt := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "Stack:") })
	if locAt < 0 || locAt+1 >= len(lines) || stackAt < 0 || stackAt+1 >= len(lines) {
		t.Fatalf("missing location or stack line in %v", lines)
	}
	if lines[locAt+1] != abroadWarning {
		t.Fatalf("line after location = %q, want %q", lines[locAt+1], abroadWarning)
	}
	wantLang := "Warning: the job also names languages outside the community policy: PHP"
	if lines[stackAt+1] != wantLang {
		t.Fatalf("line after stack = %q, want %q", lines[stackAt+1], wantLang)
	}
}

func TestPostRendererKeepsAbroadWarningWholeAtBodyLimit(t *testing.T) {
	job, evaluation := maximumJob(t)
	deJob := jobWith(t, func(c *domain.JobCandidate) {
		c.Title = job.Title()
		c.Company = job.Company()
		c.SourceName = job.SourceName()
		c.SourceURL = job.SourceURL()
		c.ApplyLink = job.ApplyLink()
		c.Summary = job.Summary()
		c.Level, c.Area = job.Level(), job.Area()
		c.ContractType, c.WorkModel = job.ContractType(), domain.WorkModelHybrid
		c.Location = countryLocation(t, "DE")
		c.Salary = job.Salary()
		c.StackLanguages = job.StackLanguages()
	})

	t.Run("summary cut keeps five blocks and abroad warning whole", func(t *testing.T) {
		post := render(t, rendererFor(t, messagesWithLabelsOf(100)), deJob, evaluation)
		if got := units(post.Body); got > maxBodyUnits {
			t.Fatalf("body has %d units, want at most %d", got, maxBodyUnits)
		}
		if blocks := strings.Split(post.Body, "\n\n"); len(blocks) != 5 {
			t.Fatalf("got %d blocks, want 5:\n%s", len(blocks), post.Body)
		}
		if !slices.Contains(strings.Split(post.Body, "\n"), abroadWarning) {
			t.Fatalf("abroad warning was cut or omitted:\n%s", post.Body)
		}
		if !strings.Contains(post.Body, "Ruby") {
			t.Fatalf("stack was cut before summary:\n%s", post.Body)
		}
	})

	t.Run("stack cut keeps abroad warning whole", func(t *testing.T) {
		post := render(t, rendererFor(t, messagesWithLabelsOf(201)), deJob, evaluation)
		if got := units(post.Body); got > maxBodyUnits {
			t.Fatalf("body has %d units, want at most %d", got, maxBodyUnits)
		}
		if strings.Contains(post.Body, "Mmmm") {
			t.Fatal("the summary is still in the body")
		}
		if !strings.Contains(post.Body, ", …") {
			t.Fatalf("stack was not truncated:\n%s", post.Body)
		}
		if !slices.Contains(strings.Split(post.Body, "\n"), abroadWarning) {
			t.Fatalf("abroad warning was cut or omitted:\n%s", post.Body)
		}
		if !strings.Contains(post.Body, deJob.ApplyLink()) || !strings.Contains(post.Body, deJob.SourceURL()) {
			t.Fatal("apply link or source link is not whole")
		}
	})
}
