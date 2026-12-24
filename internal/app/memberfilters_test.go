package app_test

import (
	"slices"
	"testing"
	"time"

	"vacant/internal/app"
	"vacant/internal/domain"
)

func buildTestJob(
	tb testing.TB,
	area domain.Area,
	level domain.Level,
	workModel domain.WorkModel,
	contract domain.ContractType,
	stacks []domain.ProgrammingLanguage,
) domain.Job {
	tb.Helper()
	return buildTitledTestJob(tb, "Software Engineer", area, level, workModel, contract, stacks)
}

func buildTitledTestJob(
	tb testing.TB,
	title string,
	area domain.Area,
	level domain.Level,
	workModel domain.WorkModel,
	contract domain.ContractType,
	stacks []domain.ProgrammingLanguage,
) domain.Job {
	tb.Helper()
	country, err := domain.NewCountry("BR")
	if err != nil {
		tb.Fatalf("NewCountry: %v", err)
	}
	var location domain.Location
	if workModel == domain.WorkModelRemote {
		scope, err := domain.CountriesScope(country)
		if err != nil {
			tb.Fatalf("CountriesScope: %v", err)
		}
		location = domain.RemoteLocation(scope)
	} else {
		location = domain.CountryLocation(country)
	}
	lang, err := domain.NewContentLanguage("en")
	if err != nil {
		tb.Fatalf("NewContentLanguage: %v", err)
	}
	job, err := domain.NewJob(domain.JobCandidate{
		Title:          title,
		Company:        "Acme",
		SourceName:     "fixture",
		SourceURL:      "https://jobs.example/1",
		ContractType:   contract,
		WorkModel:      workModel,
		Area:           area,
		Level:          level,
		Salary:         domain.Salary{},
		Location:       location,
		Language:       lang,
		StackLanguages: stacks,
		PublishedAt:    time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC),
	})
	if err != nil {
		tb.Fatalf("NewJob: %v", err)
	}
	return job
}

func TestMemberFilterMatchesSpecCases(t *testing.T) {
	backendGoSQL := buildTestJob(t, domain.AreaBackend, domain.LevelMid, domain.WorkModelRemote, domain.ContractEmployee, []domain.ProgrammingLanguage{domain.LanguageGo, domain.LanguageSQL})
	backendNoStack := buildTestJob(t, domain.AreaBackend, domain.LevelSenior, domain.WorkModelRemote, domain.ContractEmployee, nil)
	frontendGo := buildTestJob(t, domain.AreaFrontend, domain.LevelMid, domain.WorkModelRemote, domain.ContractEmployee, []domain.ProgrammingLanguage{domain.LanguageGo})
	backendRust := buildTestJob(t, domain.AreaBackend, domain.LevelMid, domain.WorkModelRemote, domain.ContractEmployee, []domain.ProgrammingLanguage{domain.LanguageRust})

	t.Run("stacks Java or Go and area backend with include_no_stack true", func(t *testing.T) {
		f := app.MemberFilter{
			UserID:         "member-1",
			Stacks:         []domain.ProgrammingLanguage{domain.LanguageJava, domain.LanguageGo},
			Areas:          []domain.Area{domain.AreaBackend},
			IncludeNoStack: true,
		}
		if !f.Matches(backendGoSQL) {
			t.Fatal("expected backendGoSQL to match")
		}
		if !f.Matches(backendNoStack) {
			t.Fatal("expected backendNoStack to match when include_no_stack is true")
		}
		if f.Matches(frontendGo) {
			t.Fatal("expected frontendGo not to match")
		}
		if f.Matches(backendRust) {
			t.Fatal("expected backendRust not to match")
		}
	})

	t.Run("stacks Java with include_no_stack false rejects job with no stack", func(t *testing.T) {
		f := app.MemberFilter{
			UserID:         "member-2",
			Stacks:         []domain.ProgrammingLanguage{domain.LanguageJava},
			IncludeNoStack: false,
		}
		if f.Matches(backendNoStack) {
			t.Fatal("expected backendNoStack not to match when include_no_stack is false")
		}
	})

	t.Run("empty filters receive nothing", func(t *testing.T) {
		f := app.MemberFilter{
			UserID:         "member-3",
			IncludeNoStack: true,
		}
		if f.Matches(backendGoSQL) || f.Matches(backendNoStack) {
			t.Fatal("expected empty filter not to match any job")
		}
	})

	t.Run("empty stacks filter matches job regardless of stack when other filter matches", func(t *testing.T) {
		f := app.MemberFilter{
			UserID:         "member-4",
			Areas:          []domain.Area{domain.AreaBackend},
			IncludeNoStack: false,
		}
		if !f.Matches(backendNoStack) {
			t.Fatal("expected empty stacks filter to match job with no stack even when include_no_stack is false")
		}
		if !f.Matches(backendRust) {
			t.Fatal("expected empty stacks filter to match job with Rust")
		}
	})

	t.Run("levels work models and contract types use OR inside and AND between dimensions", func(t *testing.T) {
		f := app.MemberFilter{
			UserID:         "member-5",
			Levels:         []domain.Level{domain.LevelMid, domain.LevelSenior},
			WorkModels:     []domain.WorkModel{domain.WorkModelRemote, domain.WorkModelHybrid},
			ContractTypes:  []domain.ContractType{domain.ContractEmployee},
			IncludeNoStack: true,
		}
		if !f.Matches(backendGoSQL) {
			t.Fatal("expected matching level, work model and contract type to pass")
		}
		contractorJob := buildTestJob(t, domain.AreaBackend, domain.LevelMid, domain.WorkModelRemote, domain.ContractContractor, nil)
		if f.Matches(contractorJob) {
			t.Fatal("expected non-matching contract type to fail")
		}
		onsiteJob := buildTestJob(t, domain.AreaBackend, domain.LevelMid, domain.WorkModelOnsite, domain.ContractEmployee, nil)
		if f.Matches(onsiteJob) {
			t.Fatal("expected non-matching work model to fail")
		}
		juniorJob := buildTestJob(t, domain.AreaBackend, domain.LevelJunior, domain.WorkModelRemote, domain.ContractEmployee, nil)
		if f.Matches(juniorJob) {
			t.Fatal("expected non-matching level to fail")
		}
	})
	t.Run("locations filter matches brazil and international across all location shapes", func(t *testing.T) {
		buildWithLocation := func(workModel domain.WorkModel, location domain.Location) domain.Job {
			t.Helper()
			lang, err := domain.NewContentLanguage("en")
			if err != nil {
				t.Fatalf("NewContentLanguage: %v", err)
			}
			job, err := domain.NewJob(domain.JobCandidate{
				Title:        "Software Engineer",
				Company:      "Acme",
				SourceName:   "fixture",
				SourceURL:    "https://jobs.example/loc",
				ContractType: domain.ContractEmployee,
				WorkModel:    workModel,
				Area:         domain.AreaBackend,
				Level:        domain.LevelMid,
				Location:     location,
				Language:     lang,
				PublishedAt:  time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC),
			})
			if err != nil {
				t.Fatalf("NewJob: %v", err)
			}
			return job
		}
		country := func(code string) domain.Country {
			t.Helper()
			c, err := domain.NewCountry(code)
			if err != nil {
				t.Fatalf("NewCountry(%q): %v", code, err)
			}
			return c
		}
		countriesScope := func(codes ...string) domain.RemoteScope {
			t.Helper()
			cs := make([]domain.Country, len(codes))
			for i, code := range codes {
				cs[i] = country(code)
			}
			s, err := domain.CountriesScope(cs...)
			if err != nil {
				t.Fatalf("CountriesScope: %v", err)
			}
			return s
		}
		latamScope, err := domain.RegionScope(domain.RegionLatam)
		if err != nil {
			t.Fatalf("RegionScope: %v", err)
		}

		onsiteBR := buildWithLocation(domain.WorkModelOnsite, domain.CountryLocation(country("BR")))
		hybridBR := buildWithLocation(domain.WorkModelHybrid, domain.CountryLocation(country("BR")))
		remoteOnlyBR := buildWithLocation(domain.WorkModelRemote, domain.RemoteLocation(countriesScope("BR")))
		onsiteDE := buildWithLocation(domain.WorkModelOnsite, domain.CountryLocation(country("DE")))
		hybridPT := buildWithLocation(domain.WorkModelHybrid, domain.CountryLocation(country("PT")))
		remoteBRAndPT := buildWithLocation(domain.WorkModelRemote, domain.RemoteLocation(countriesScope("BR", "PT")))
		remoteLATAM := buildWithLocation(domain.WorkModelRemote, domain.RemoteLocation(latamScope))
		remoteWorldwide := buildWithLocation(domain.WorkModelRemote, domain.RemoteLocation(domain.WorldwideScope()))

		brazilCases := []struct {
			name string
			job  domain.Job
			want app.NotifyLocation
		}{
			{"onsite BR", onsiteBR, app.NotifyLocationBrazil},
			{"hybrid BR", hybridBR, app.NotifyLocationBrazil},
			{"remote countries only BR", remoteOnlyBR, app.NotifyLocationBrazil},
			{"onsite DE", onsiteDE, app.NotifyLocationInternational},
			{"hybrid PT", hybridPT, app.NotifyLocationInternational},
			{"remote countries BR and PT", remoteBRAndPT, app.NotifyLocationInternational},
			{"remote region LATAM", remoteLATAM, app.NotifyLocationInternational},
			{"remote worldwide", remoteWorldwide, app.NotifyLocationInternational},
		}
		for _, tc := range brazilCases {
			if got := app.JobNotifyLocation(tc.job); got != tc.want {
				t.Fatalf("JobNotifyLocation(%s) = %q, want %q", tc.name, got, tc.want)
			}
		}

		onlyBrazil := app.MemberFilter{
			UserID:         "member-br",
			Locations:      []app.NotifyLocation{app.NotifyLocationBrazil},
			IncludeNoStack: true,
		}
		if onlyBrazil.IsEmpty() {
			t.Fatal("filter with only locations saved must not be empty")
		}
		for _, tc := range brazilCases {
			wantMatch := tc.want == app.NotifyLocationBrazil
			if got := onlyBrazil.Matches(tc.job); got != wantMatch {
				t.Fatalf("onlyBrazil.Matches(%s) = %v, want %v", tc.name, got, wantMatch)
			}
		}

		onlyIntl := app.MemberFilter{
			UserID:         "member-intl",
			Locations:      []app.NotifyLocation{app.NotifyLocationInternational},
			IncludeNoStack: true,
		}
		for _, tc := range brazilCases {
			wantMatch := tc.want == app.NotifyLocationInternational
			if got := onlyIntl.Matches(tc.job); got != wantMatch {
				t.Fatalf("onlyIntl.Matches(%s) = %v, want %v", tc.name, got, wantMatch)
			}
		}

		bothLocations := app.MemberFilter{
			UserID:         "member-both",
			Locations:      []app.NotifyLocation{app.NotifyLocationBrazil, app.NotifyLocationInternational},
			IncludeNoStack: true,
		}
		for _, tc := range brazilCases {
			if !bothLocations.Matches(tc.job) {
				t.Fatalf("bothLocations.Matches(%s) = false, want true", tc.name)
			}
		}

		onsiteIntl := app.MemberFilter{
			UserID:         "member-onsite-intl",
			WorkModels:     []domain.WorkModel{domain.WorkModelOnsite},
			Locations:      []app.NotifyLocation{app.NotifyLocationInternational},
			IncludeNoStack: true,
		}
		if !onsiteIntl.Matches(onsiteDE) {
			t.Fatal("expected onsite DE to match locations=[international] and work_models=[onsite]")
		}
		if onsiteIntl.Matches(onsiteBR) || onsiteIntl.Matches(hybridPT) || onsiteIntl.Matches(remoteWorldwide) {
			t.Fatal("expected only onsite jobs abroad to match")
		}

		noLocation := buildWithLocation(domain.WorkModelOnsite, domain.Location{})
		if got := app.JobNotifyLocation(noLocation); got != "" {
			t.Fatalf("JobNotifyLocation(zero) = %q, want empty", got)
		}
		if onlyBrazil.Matches(noLocation) || onlyIntl.Matches(noLocation) || bothLocations.Matches(noLocation) {
			t.Fatal("job with no location must not match a locations filter")
		}
		noModelBR := buildWithLocation("", domain.CountryLocation(country("BR")))
		if got := app.JobNotifyLocation(noModelBR); got != app.NotifyLocationBrazil {
			t.Fatalf("JobNotifyLocation(no model BR) = %q, want brazil", got)
		}
	})
}

func TestMemberFilterTreatsSQLAsAComplement(t *testing.T) {
	type languages = []domain.ProgrammingLanguage
	const plainTitle = "Software Engineer"
	csharpSQL := languages{domain.LanguageCSharp, domain.LanguageSQL}
	onlySQL := languages{domain.LanguageSQL}

	tests := []struct {
		name  string
		title string
		area  domain.Area
		stack languages
		saved languages
		want  bool
	}{
		{"backend job, saved C#", plainTitle, domain.AreaBackend, csharpSQL, languages{domain.LanguageCSharp}, true},
		{"backend job, saved SQL", plainTitle, domain.AreaBackend, csharpSQL, onlySQL, false},
		{"backend job, saved Java and SQL", plainTitle, domain.AreaBackend, csharpSQL, languages{domain.LanguageJava, domain.LanguageSQL}, false},
		{"backend job, saved C# and SQL", plainTitle, domain.AreaBackend, csharpSQL, csharpSQL, true},
		{"backend job, no saved stack", plainTitle, domain.AreaBackend, csharpSQL, nil, true},
		{"backend job with only SQL", plainTitle, domain.AreaBackend, onlySQL, onlySQL, true},
		{"frontend job with only SQL", plainTitle, domain.AreaFrontend, onlySQL, onlySQL, true},
		{"data job, saved SQL", plainTitle, domain.AreaData, csharpSQL, onlySQL, true},
		{"ai job, saved SQL", plainTitle, domain.AreaAI, csharpSQL, onlySQL, true},
		{"dba job, saved SQL", plainTitle, domain.AreaDBA, csharpSQL, onlySQL, true},
		{"SQL title, saved SQL", "SQL Developer", domain.AreaBackend, csharpSQL, onlySQL, true},
		{"database title, saved SQL", "Senior DATABASE Engineer", domain.AreaBackend, csharpSQL, onlySQL, true},
		{"part of a word in the title, saved SQL", "NoSQL Engineer", domain.AreaBackend, csharpSQL, onlySQL, false},
		{"SQL title without SQL in the stack", "Database Engineer", domain.AreaBackend, languages{domain.LanguageCSharp}, onlySQL, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			job := buildTitledTestJob(t, tt.title, tt.area, domain.LevelMid, domain.WorkModelRemote, domain.ContractEmployee, tt.stack)
			filter := app.NewMemberFilter("member-sql")
			filter.Stacks = tt.saved
			filter.Levels = []domain.Level{domain.LevelMid}
			if got := filter.Matches(job); got != tt.want {
				t.Fatalf("Matches = %v, want %v", got, tt.want)
			}
			filter.Levels = []domain.Level{domain.LevelSenior}
			if filter.Matches(job) {
				t.Fatal("expected the level filter to still apply")
			}
		})
	}
}

func TestMatchingMembersReturnsOnlyMatchingUsers(t *testing.T) {
	job := buildTestJob(t, domain.AreaBackend, domain.LevelMid, domain.WorkModelRemote, domain.ContractEmployee, []domain.ProgrammingLanguage{domain.LanguageGo})
	filters := []app.MemberFilter{
		{UserID: "user-b", Areas: []domain.Area{domain.AreaBackend}, IncludeNoStack: true},
		{UserID: "user-a", Stacks: []domain.ProgrammingLanguage{domain.LanguageGo}, IncludeNoStack: true},
		{UserID: "user-c", Areas: []domain.Area{domain.AreaFrontend}, IncludeNoStack: true},
		{UserID: "user-d", IncludeNoStack: true},
	}
	got := memberIDs(app.MatchingMembers(job, filters))
	want := []string{"user-a", "user-b"}
	if !slices.Equal(got, want) {
		t.Fatalf("MatchingMembers = %v, want %v", got, want)
	}
}
