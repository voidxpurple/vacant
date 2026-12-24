package app_test

import (
	"slices"
	"testing"

	"vacant/internal/app"
	"vacant/internal/domain"
)

func codesOf(countries []domain.Country) []string {
	codes := make([]string, len(countries))
	for i, country := range countries {
		codes[i] = country.Code()
	}
	return codes
}

func TestExtractRemoteScopeWorldwide(t *testing.T) {
	cases := []string{
		"Remote, worldwide",
		"Worldwide",
		"Remoto, qualquer lugar",
		"Remote - Anywhere",
		"Anywhere",
		"Remote, anywhere in the world",
		"Anywhere in the world",
		"Remote (Global)",
		"Remoto, qualquer lugar do mundo",
		"WORLDWIDE",
		"Remoto, mundo todo",
		"Remote, globally",
		"Remoto (em qualquer lugar)",
		"Remote, Worldwide (any timezone)",
	}
	for _, text := range cases {
		t.Run(text, func(t *testing.T) {
			scope, ok := app.ExtractRemoteScope(text)
			if !ok {
				t.Fatalf("ExtractRemoteScope(%q) found no scope", text)
			}
			if scope.Kind() != domain.ScopeWorldwide {
				t.Fatalf("ExtractRemoteScope(%q) kind = %q, want worldwide", text, scope.Kind())
			}
		})
	}
}

func TestExtractRemoteScopeRegion(t *testing.T) {
	cases := []string{
		"Remote, LATAM",
		"Remote, Latin America",
		"Remoto, America Latina",
		"Remoto - Am\xc3\xa9rica Latina",
		"Remote (LatAm)",
		"Remoto, Latinoamerica",
		"LATAM, Latin America",
		"Anywhere in Latin America",
		"Anywhere in LATAM",
	}
	for _, text := range cases {
		t.Run(text, func(t *testing.T) {
			scope, ok := app.ExtractRemoteScope(text)
			if !ok {
				t.Fatalf("ExtractRemoteScope(%q) found no scope", text)
			}
			if scope.Kind() != domain.ScopeRegion || scope.Region() != domain.RegionLatam {
				t.Fatalf("ExtractRemoteScope(%q) = %q %q, want region latam", text, scope.Kind(), scope.Region())
			}
			if !scope.OpenToBrazil() {
				t.Fatalf("ExtractRemoteScope(%q) is not open to Brazil", text)
			}
		})
	}
}

func TestExtractRemoteScopeCountries(t *testing.T) {
	cases := []struct {
		text string
		want []string
	}{
		{"Remote, US only", []string{"US"}},
		{"Remote, Portugal and Spain", []string{"PT", "ES"}},
		{"Remoto, Brasil e Portugal", []string{"BR", "PT"}},
		{"Remote, Brazil, Argentina, Portugal", []string{"BR", "AR", "PT"}},
		{"Remote, United States and Canada only", []string{"US", "CA"}},
		{"Remoto, somente Portugal", []string{"PT"}},
		{"Remote, UK", []string{"GB"}},
		{"Anywhere in UK", []string{"GB"}},
		{"Remote - Brazil only", []string{"BR"}},
		{"Remote, Portugal; Spain", []string{"PT", "ES"}},
		{"Remoto, apenas Brasil", []string{"BR"}},
		{"Remote (Germany or France)", []string{"DE", "FR"}},
		{"Remote, Portugal, Portugal", []string{"PT"}},
		{"Remote, open to Brazil", []string{"BR"}},
		{"Remote, Sao Paulo, Brasil", []string{"BR"}},
	}
	for _, c := range cases {
		t.Run(c.text, func(t *testing.T) {
			scope, ok := app.ExtractRemoteScope(c.text)
			if !ok {
				t.Fatalf("ExtractRemoteScope(%q) found no scope", c.text)
			}
			if scope.Kind() != domain.ScopeCountries {
				t.Fatalf("ExtractRemoteScope(%q) kind = %q, want countries", c.text, scope.Kind())
			}
			if got := codesOf(scope.Countries()); !slices.Equal(got, c.want) {
				t.Fatalf("ExtractRemoteScope(%q) countries = %v, want %v", c.text, got, c.want)
			}
		})
	}
}

func TestExtractRemoteScopeKeepsBrazilOutOfAListThatDoesNotNameIt(t *testing.T) {
	for _, text := range []string{"Remote, US only", "Remote, Portugal and Spain", "Anywhere in UK"} {
		scope, ok := app.ExtractRemoteScope(text)
		if !ok {
			t.Fatalf("ExtractRemoteScope(%q) found no scope", text)
		}
		if slices.Contains(codesOf(scope.Countries()), "BR") {
			t.Fatalf("ExtractRemoteScope(%q) includes BR", text)
		}
		if scope.OpenToBrazil() {
			t.Fatalf("ExtractRemoteScope(%q) is open to Brazil", text)
		}
	}
}

func TestExtractRemoteScopeForeignRegionsExcludeBrazil(t *testing.T) {
	cases := []string{
		"Remote, Europe only",
		"Anywhere in Europe",
		"Europa",
		"EMEA",
		"APAC",
		"Asia",
		"Africa",
		"Oceania",
		"North America",
		"America do Norte",
		"European Union",
		"Remote (EMEA & APAC)",
		"Remote, Europe and US",
		"Remote, EU only",
	}
	for _, text := range cases {
		t.Run(text, func(t *testing.T) {
			scope, ok := app.ExtractRemoteScope(text)
			if !ok {
				t.Fatalf("ExtractRemoteScope(%q) found no scope", text)
			}
			if scope.OpenToBrazil() {
				t.Fatalf("ExtractRemoteScope(%q) is open to Brazil", text)
			}
		})
	}
}

func TestExtractRemoteScopeForeignRegionWithBrazilLatamOrWorldwideIsOpen(t *testing.T) {
	cases := []string{
		"Remote, Europe and Brazil",
		"Remote, EMEA or Brazil",
		"Remote, Europe and LATAM",
		"Remote, APAC or Worldwide",
	}
	for _, text := range cases {
		t.Run(text, func(t *testing.T) {
			scope, ok := app.ExtractRemoteScope(text)
			if !ok {
				t.Fatalf("ExtractRemoteScope(%q) found no scope", text)
			}
			if !scope.OpenToBrazil() {
				t.Fatalf("ExtractRemoteScope(%q) is not open to Brazil", text)
			}
		})
	}
}

func TestExtractRemoteScopeFindsNoScopeWhenNothingIsClear(t *testing.T) {
	cases := []string{
		"",
		"Remote",
		"Remoto",
		"Hybrid",
		"Sao Paulo",
		"Remote, any timezone",
		"Americas",
		"Remote, Americas",
		"Anywhere in the Americas",
		"Americas, Europe",
		"South America or Europe",
		"Remote, America do Sul e Europa",
		"Remote, Sul America or Europe",
		"Remote, worldwide or Brazil",
		"Remote, LATAM or Portugal",
		"Anywhere in Latin America or Portugal",
		"Remote, worldwide, LATAM",
		"Worldwide, Anywhere in Latin America",
		"Remote, Brazil, Latin America",
		"Remote, somewhere nice",
	}
	for _, text := range cases {
		t.Run(text, func(t *testing.T) {
			if scope, ok := app.ExtractRemoteScope(text); ok {
				t.Fatalf("ExtractRemoteScope(%q) = %q, want no scope", text, scope.Kind())
			}
		})
	}
}
