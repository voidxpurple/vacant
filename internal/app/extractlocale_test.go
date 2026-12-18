package app_test

import (
	"testing"

	"vacant/internal/app"
)

func TestExtractCountry(t *testing.T) {
	cases := []struct {
		location string
		want     string
	}{
		{"Sao Paulo, Brasil", "BR"},
		{"Remote, Portugal", "PT"},
		{"S\xc3\xa3o Paulo, Brasil", "BR"},
		{"Brazil", "BR"},
		{"BRAZIL (Remote)", "BR"},
		{"Rio de Janeiro - Brasil", "BR"},
		{"Lisboa / Portugal", "PT"},
		{"Remote - United States", "US"},
		{"New York, USA", "US"},
		{"London, United Kingdom", "GB"},
		{"Berlin, Germany", "DE"},
		{"Berlim, Alemanha", "DE"},
		{"Madrid, Espa\xc3\xb1a", "ES"},
		{"Ciudad de M\xc3\xa9xico, M\xc3\xa9xico", "MX"},
		{"Toronto, Canada", "CA"},
		{"Buenos Aires, Argentina", "AR"},
		{"Tokyo, Japan", "JP"},
		{"  portugal  ", "PT"},
		{"Brasil; Brasil", "BR"},
	}
	for _, c := range cases {
		t.Run(c.location, func(t *testing.T) {
			country, ok := app.ExtractCountry(c.location)
			if !ok {
				t.Fatalf("ExtractCountry(%q) found no country", c.location)
			}
			if country.Code() != c.want {
				t.Fatalf("ExtractCountry(%q) = %s, want %s", c.location, country.Code(), c.want)
			}
		})
	}
}

func TestExtractCountryFindsNoCountryWhenNothingIsClear(t *testing.T) {
	locations := []string{
		"",
		"   ",
		"Remote",
		"Worldwide",
		"Anywhere",
		"Austin, TX",
		"Remote, CA",
		"Brazil or Portugal",
		"Brasil, Portugal",
		"Sao Paulo",
		"Atlantis",
	}
	for _, location := range locations {
		t.Run(location, func(t *testing.T) {
			if country, ok := app.ExtractCountry(location); ok {
				t.Fatalf("ExtractCountry(%q) = %s, want no country", location, country.Code())
			}
		})
	}
}

func TestExtractContentLanguage(t *testing.T) {
	cases := []struct {
		name string
		text string
		want string
	}{
		{
			"portuguese posting",
			"Estamos buscando uma pessoa desenvolvedora para atuar com Java em nossa equipe. Voce vai trabalhar remoto.",
			"pt",
		},
		{
			"portuguese with accents",
			"Somos uma empresa de tecnologia e buscamos algu\xc3\xa9m com experi\xc3\xaancia em backend para a nossa equipe.",
			"pt",
		},
		{
			"english posting",
			"We are looking for a backend engineer to join our team. You will work with Java and SQL.",
			"en",
		},
		{
			"english job description",
			"About the role: the company is hiring and you have experience with the stack of our product.",
			"en",
		},
		{
			"spanish posting",
			"Buscamos un desarrollador con experiencia en backend para nuestro equipo. Usted trabajara con los datos del cliente.",
			"es",
		},
		{
			"german posting",
			"Wir suchen einen Entwickler f\xc3\xbcr unser Team in Berlin mit Erfahrung in Java und SQL.",
			"de",
		},
		{
			"chinese posting",
			"\xe6\x88\x91\xe4\xbb\xac\xe6\xad\xa3\xe5\x9c\xa8\xe5\xaf\xbb\xe6\x89\xbe\xe4\xb8\x80\xe5\x90\x8d\xe5\x90\x8e\xe7\xab\xaf\xe5\xb7\xa5\xe7\xa8\x8b\xe5\xb8\x88\xef\xbc\x8c\xe8\xa6\x81\xe6\xb1\x82\xe6\x9c\x89Java\xe5\x92\x8cSQL\xe7\xbb\x8f\xe9\xaa\x8c\xe3\x80\x82",
			"zh",
		},
		{
			"mostly english with a portuguese word",
			"We are looking for a developer to join our team. You will work with the platform for remoto clients.",
			"en",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			language, ok := app.ExtractContentLanguage(c.text)
			if !ok {
				t.Fatalf("ExtractContentLanguage(%q) found no language", c.text)
			}
			if language.Primary() != c.want {
				t.Fatalf("language %s, want %s", language.Primary(), c.want)
			}
		})
	}
}

func TestExtractContentLanguageFindsNoLanguageWhenNothingIsClear(t *testing.T) {
	cases := map[string]string{
		"empty":              "",
		"spaces":             "   ",
		"only a title":       "Java Developer",
		"too few words":      "backend remoto",
		"digits":             "12345 67890",
		"other language":     "Nous recherchons un d\xc3\xa9veloppeur pour notre \xc3\xa9quipe \xc3\xa0 Paris avec de l'exp\xc3\xa9rience en Java et SQL.",
		"japanese":           "\xe7\xa7\x81\xe3\x81\x9f\xe3\x81\xa1\xe3\x81\xaf\xe3\x83\x90\xe3\x83\x83\xe3\x82\xaf\xe3\x82\xa8\xe3\x83\xb3\xe3\x83\x89\xe3\x82\xa8\xe3\x83\xb3\xe3\x82\xb8\xe3\x83\x8b\xe3\x82\xa2\xe3\x82\x92\xe5\x8b\x9f\xe9\x9b\x86\xe3\x81\x97\xe3\x81\xa6\xe3\x81\x84\xe3\x81\xbe\xe3\x81\x99\xe3\x80\x82Java\xe3\x81\xae\xe7\xb5\x8c\xe9\xa8\x93\xe3\x81\x8c\xe5\xbf\x85\xe8\xa6\x81\xe3\x81\xa7\xe3\x81\x99\xe3\x80\x82",
		"korean":             "\xeb\xb0\xb1\xec\x97\x94\xeb\x93\x9c \xea\xb0\x9c\xeb\xb0\x9c\xec\x9e\x90\xeb\xa5\xbc \xec\xb0\xbe\xea\xb3\xa0 \xec\x9e\x88\xec\x8a\xb5\xeb\x8b\x88\xeb\x8b\xa4. Java \xea\xb2\xbd\xed\x97\x98\xec\x9d\xb4 \xed\x95\x84\xec\x9a\x94\xed\x95\xa9\xeb\x8b\x88\xeb\x8b\xa4.",
		"chinese in english": "We are hiring a backend engineer \xe5\xb7\xa5\xe7\xa8\x8b",
		"mixed postings":     "We are looking for a developer with experience in the team. Estamos buscando uma pessoa para a equipe com voce.",
		"proper nouns":       "Kubernetes Terraform Docker PostgreSQL Redis Kafka",
		"two weak signal":    "para the",
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			if language, ok := app.ExtractContentLanguage(text); ok {
				t.Fatalf("ExtractContentLanguage(%q) = %s, want no language", text, language.Primary())
			}
		})
	}
}
