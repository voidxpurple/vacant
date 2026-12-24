package domain_test

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"vacant/internal/domain"
)

func mustScope(t *testing.T, scope domain.RemoteScope, err error) domain.RemoteScope {
	t.Helper()
	if err != nil {
		t.Fatalf("scope: %v", err)
	}
	return scope
}

func countriesScope(t *testing.T, codes ...string) domain.RemoteScope {
	t.Helper()
	countries := make([]domain.Country, len(codes))
	for i, code := range codes {
		countries[i] = mustCountry(t, code)
	}
	scope, err := domain.CountriesScope(countries...)
	return mustScope(t, scope, err)
}

func latamScope(t *testing.T) domain.RemoteScope {
	t.Helper()
	scope, err := domain.RegionScope(domain.RegionLatam)
	return mustScope(t, scope, err)
}

func TestRemoteScopeIsOpenToBrazilWhenWorldwideRegionOrListIncludesIt(t *testing.T) {
	tests := []struct {
		name  string
		scope domain.RemoteScope
		want  bool
	}{
		{"worldwide", domain.WorldwideScope(), true},
		{"latam", latamScope(t), true},
		{"a list with Brazil first", countriesScope(t, "BR", "AR", "PT"), true},
		{"a list with Brazil last", countriesScope(t, "AR", "PT", "BR"), true},
		{"Brazil alone", countriesScope(t, "BR"), true},
		{"the United States and Canada", countriesScope(t, "US", "CA"), false},
		{"one country other than Brazil", countriesScope(t, "DE"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.scope.OpenToBrazil(); got != tt.want {
				t.Fatalf("OpenToBrazil = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestScopeKindsAndValues(t *testing.T) {
	if got := domain.WorldwideScope().Kind(); got != domain.ScopeWorldwide {
		t.Fatalf("worldwide kind = %q", got)
	}
	region := latamScope(t)
	if region.Kind() != domain.ScopeRegion || region.Region() != domain.RegionLatam {
		t.Fatalf("region scope = %q %q", region.Kind(), region.Region())
	}
	list := countriesScope(t, "BR", "AR")
	if list.Kind() != domain.ScopeCountries {
		t.Fatalf("list kind = %q", list.Kind())
	}
	var codes []string
	for _, c := range list.Countries() {
		codes = append(codes, c.Code())
	}
	if !slices.Equal(codes, []string{"BR", "AR"}) {
		t.Fatalf("countries = %v, want BR then AR", codes)
	}
}

func TestRegionScopeRejectsAnUnknownRegion(t *testing.T) {
	scope, err := domain.RegionScope("europe")
	if !errors.Is(err, domain.ErrUnknownCatalogValue) {
		t.Fatalf("error = %v, want ErrUnknownCatalogValue", err)
	}
	if scope.Kind() != "" {
		t.Fatalf("scope = %+v, want the zero scope", scope)
	}
}

func TestCountriesScopeNeedsAtLeastOneRealCountry(t *testing.T) {
	br := mustCountry(t, "BR")
	for name, countries := range map[string][]domain.Country{
		"none":              nil,
		"a zero country":    {domain.Country{}},
		"a zero among real": {br, {}},
	} {
		t.Run(name, func(t *testing.T) {
			scope, err := domain.CountriesScope(countries...)
			var ce *domain.CountryError
			if !errors.As(err, &ce) || ce.Reason != domain.ReasonCountryMissing {
				t.Fatalf("error = %v, want country-missing", err)
			}
			if scope.Kind() != "" {
				t.Fatalf("scope = %+v, want the zero scope", scope)
			}
		})
	}
}

func TestCountriesScopeDropsDuplicatesAndKeepsTheOrder(t *testing.T) {
	scope := countriesScope(t, "AR", "BR", "AR", "BR", "PT")
	var codes []string
	for _, c := range scope.Countries() {
		codes = append(codes, c.Code())
	}
	if !slices.Equal(codes, []string{"AR", "BR", "PT"}) {
		t.Fatalf("countries = %v, want AR BR PT", codes)
	}
}

func TestCountriesScopeDoesNotAliasItsInputOrItsOutput(t *testing.T) {
	br, ar := mustCountry(t, "BR"), mustCountry(t, "AR")
	input := []domain.Country{br, ar}
	scope, err := domain.CountriesScope(input...)
	if err != nil {
		t.Fatalf("CountriesScope: %v", err)
	}
	input[0] = ar
	out := scope.Countries()
	out[1] = br
	if got := scope.Countries(); got[0] != br || got[1] != ar {
		t.Fatalf("countries = %v, want BR then AR untouched", got)
	}
}

func TestLocationHoldsACountryOrAScope(t *testing.T) {
	br := mustCountry(t, "BR")
	onsite := domain.CountryLocation(br)
	if got, ok := onsite.Country(); !ok || got != br {
		t.Fatalf("Country = %v, %v", got, ok)
	}
	if scope, ok := onsite.Scope(); ok {
		t.Fatalf("a country location has no scope, got %+v", scope)
	}
	remote := domain.RemoteLocation(domain.WorldwideScope())
	if scope, ok := remote.Scope(); !ok || scope.Kind() != domain.ScopeWorldwide {
		t.Fatalf("Scope = %+v, %v", scope, ok)
	}
	if country, ok := remote.Country(); ok {
		t.Fatalf("a remote location has no country, got %+v", country)
	}
	if !(domain.Location{}).IsZero() || onsite.IsZero() || remote.IsZero() {
		t.Fatal("only the zero location is zero")
	}
}

func candidateIn(t *testing.T, model domain.WorkModel, location domain.Location) domain.JobCandidate {
	t.Helper()
	c := validCandidate(t)
	c.WorkModel = model
	c.Location = location
	return c
}

func TestRemoteJobsOpenToBrazilAreAccepted(t *testing.T) {
	tests := []struct {
		name  string
		scope domain.RemoteScope
	}{
		{"worldwide", domain.WorldwideScope()},
		{"latam", latamScope(t)},
		{"a list that includes Brazil", countriesScope(t, "AR", "BR", "PT")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := domain.RemoteLocation(tt.scope)
			job, err := domain.NewJob(candidateIn(t, domain.WorkModelRemote, want))
			if err != nil {
				t.Fatalf("NewJob: %v", err)
			}
			if got := job.Location(); !reflect.DeepEqual(got, want) {
				t.Fatalf("Location = %+v, want %+v", got, want)
			}
		})
	}
}

func TestRemoteJobsNotOpenToBrazilAreRejectedWithTheReasonOfTheSpec(t *testing.T) {
	if domain.ReasonRemoteNotOpenToBrazil != "remote-not-open-to-brazil" {
		t.Fatalf("reason = %q", domain.ReasonRemoteNotOpenToBrazil)
	}
	for name, scope := range map[string]domain.RemoteScope{
		"the United States and Canada": countriesScope(t, "US", "CA"),
		"one European country":         countriesScope(t, "DE"),
	} {
		t.Run(name, func(t *testing.T) {
			err := reject(t, candidateIn(t, domain.WorkModelRemote, domain.RemoteLocation(scope)))
			var je *domain.JobError
			if !errors.As(err, &je) || je.Reason != domain.ReasonRemoteNotOpenToBrazil {
				t.Fatalf("error = %v, want %s", err, domain.ReasonRemoteNotOpenToBrazil)
			}
		})
	}
}

func TestOnsiteAndHybridJobsKeepOneCountry(t *testing.T) {
	for _, model := range []domain.WorkModel{domain.WorkModelOnsite, domain.WorkModelHybrid} {
		for _, code := range []string{"PT", "BR", "JP"} {
			t.Run(string(model)+" "+code, func(t *testing.T) {
				want := domain.CountryLocation(mustCountry(t, code))
				job, err := domain.NewJob(candidateIn(t, model, want))
				if err != nil {
					t.Fatalf("NewJob: %v", err)
				}
				if got := job.Location(); !reflect.DeepEqual(got, want) {
					t.Fatalf("Location = %+v, want %+v", got, want)
				}
			})
		}
	}
}

func TestAJobWithoutLocationIsAccepted(t *testing.T) {
	for _, model := range []domain.WorkModel{"", domain.WorkModelOnsite, domain.WorkModelHybrid, domain.WorkModelRemote} {
		t.Run("work_model="+string(model), func(t *testing.T) {
			job, err := domain.NewJob(candidateIn(t, model, domain.Location{}))
			if err != nil {
				t.Fatalf("NewJob: %v", err)
			}
			if !job.Location().IsZero() {
				t.Fatalf("Location = %+v, want zero", job.Location())
			}
		})
	}
}

func TestAJobWithoutWorkModelAcceptsACountryLocation(t *testing.T) {
	want := domain.CountryLocation(mustCountry(t, "PT"))
	job, err := domain.NewJob(candidateIn(t, "", want))
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	if got := job.Location(); !reflect.DeepEqual(got, want) {
		t.Fatalf("Location = %+v, want %+v", got, want)
	}
}

func TestRemoteJobWithoutBrazilIsStillRejectedWhenOptionalFieldsAreMissing(t *testing.T) {
	c := candidateIn(t, domain.WorkModelRemote, domain.RemoteLocation(countriesScope(t, "US", "CA")))
	c.ContractType = ""
	c.Level = ""
	err := reject(t, c)
	var je *domain.JobError
	if !errors.As(err, &je) || je.Reason != domain.ReasonRemoteNotOpenToBrazil {
		t.Fatalf("error = %v, want %s", err, domain.ReasonRemoteNotOpenToBrazil)
	}
}

func TestAJobWithMismatchedWorkModelAndLocationIsRejectedWithCountryMissing(t *testing.T) {
	tests := []struct {
		name     string
		model    domain.WorkModel
		location domain.Location
	}{
		{"onsite with a remote scope", domain.WorkModelOnsite, domain.RemoteLocation(domain.WorldwideScope())},
		{"hybrid with a remote scope", domain.WorkModelHybrid, domain.RemoteLocation(domain.WorldwideScope())},
		{"unknown work model with a remote scope", "", domain.RemoteLocation(domain.WorldwideScope())},
		{"remote with only a country", domain.WorkModelRemote, domain.CountryLocation(mustCountry(t, "BR"))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := reject(t, candidateIn(t, tt.model, tt.location))
			var je *domain.JobError
			if !errors.As(err, &je) || je.Reason != domain.ReasonCountryMissing {
				t.Fatalf("error = %v, want %s", err, domain.ReasonCountryMissing)
			}
		})
	}
}

func TestNoPostingLanguageIsRejected(t *testing.T) {
	for _, tag := range []string{"es", "es-AR", "de", "zh", "zh-Hans-CN", "ja", "ar", "pt-BR", "en-US", "sw"} {
		t.Run(tag, func(t *testing.T) {
			c := validCandidate(t)
			c.Language = mustContentLanguage(t, tag)
			job, err := domain.NewJob(c)
			if err != nil {
				t.Fatalf("NewJob with language %q: %v", tag, err)
			}
			if job.Language().Primary() != tag[:2] {
				t.Fatalf("Primary = %q, want %q", job.Language().Primary(), tag[:2])
			}
		})
	}
}

func TestAJobDoesNotShareItsScopeWithTheCaller(t *testing.T) {
	br, ar := mustCountry(t, "BR"), mustCountry(t, "AR")
	countries := []domain.Country{br, ar}
	scope, err := domain.CountriesScope(countries...)
	if err != nil {
		t.Fatalf("CountriesScope: %v", err)
	}
	job, err := domain.NewJob(candidateIn(t, domain.WorkModelRemote, domain.RemoteLocation(scope)))
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	got, ok := job.Location().Scope()
	if !ok {
		t.Fatal("the job has no remote scope")
	}
	got.Countries()[0] = ar
	again, ok := job.Location().Scope()
	if !ok || again.Countries()[0] != br {
		t.Fatal("the job shares its countries with a caller")
	}
}
