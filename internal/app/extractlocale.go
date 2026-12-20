package app

import (
	"strings"
	"unicode"

	"vacant/internal/domain"
)

const minLanguageHits = 3

type countryName struct {
	name string
	code string
}

type languageWords struct {
	tag   string
	words string
}

func countryNames() []countryName {
	return []countryName{
		{"brasil", "BR"}, {"brazil", "BR"},
		{"portugal", "PT"},
		{"united states", "US"}, {"united states of america", "US"}, {"usa", "US"}, {"us", "US"},
		{"estados unidos", "US"}, {"eua", "US"},
		{"united kingdom", "GB"}, {"uk", "GB"}, {"great britain", "GB"},
		{"england", "GB"}, {"reino unido", "GB"},
		{"germany", "DE"}, {"alemanha", "DE"}, {"alemania", "DE"}, {"deutschland", "DE"},
		{"spain", "ES"}, {"espana", "ES"},
		{"mexico", "MX"},
		{"canada", "CA"},
		{"argentina", "AR"},
		{"japan", "JP"}, {"japao", "JP"}, {"japon", "JP"},
		{"france", "FR"}, {"franca", "FR"}, {"francia", "FR"},
		{"italy", "IT"}, {"italia", "IT"},
		{"netherlands", "NL"}, {"holland", "NL"}, {"holanda", "NL"}, {"paises baixos", "NL"},
		{"ireland", "IE"}, {"irlanda", "IE"},
		{"chile", "CL"},
		{"colombia", "CO"},
		{"uruguay", "UY"}, {"uruguai", "UY"},
		{"peru", "PE"},
		{"paraguay", "PY"}, {"paraguai", "PY"},
		{"bolivia", "BO"},
		{"ecuador", "EC"}, {"equador", "EC"},
		{"venezuela", "VE"},
		{"costa rica", "CR"},
		{"panama", "PA"},
		{"australia", "AU"},
		{"new zealand", "NZ"}, {"nova zelandia", "NZ"},
		{"india", "IN"},
		{"china", "CN"},
		{"singapore", "SG"}, {"singapura", "SG"},
		{"south korea", "KR"}, {"coreia do sul", "KR"},
		{"israel", "IL"},
		{"united arab emirates", "AE"}, {"emirados arabes unidos", "AE"},
		{"south africa", "ZA"}, {"africa do sul", "ZA"},
		{"poland", "PL"}, {"polonia", "PL"},
		{"switzerland", "CH"}, {"suica", "CH"}, {"suiza", "CH"},
		{"sweden", "SE"}, {"suecia", "SE"},
		{"norway", "NO"}, {"noruega", "NO"},
		{"denmark", "DK"}, {"dinamarca", "DK"},
		{"finland", "FI"}, {"finlandia", "FI"},
		{"belgium", "BE"}, {"belgica", "BE"},
		{"austria", "AT"},
		{"romania", "RO"},
		{"ukraine", "UA"}, {"ucrania", "UA"},
		{"turkey", "TR"}, {"turquia", "TR"},
		{"angola", "AO"},
		{"mozambique", "MZ"}, {"mocambique", "MZ"},
		{"cabo verde", "CV"},
	}
}

func languageWordLists() []languageWords {
	return []languageWords{
		{"pt", "da dos das em para com uma nao voce vaga experiencia trabalhar trabalho " +
			"empresa equipe somos buscamos buscando requisitos conhecimento desenvolvedor " +
			"desenvolvedora remoto beneficios atividades nossa nosso seu sua pelo pela mais como"},
		{"en", "the and for with you our are will have your this that from about looking " +
			"join company experience skills role work we"},
		{"es", "el los las con del un una usted nosotros buscamos buscando experiencia " +
			"trabajo empresa equipo requisitos conocimiento desarrollador desarrolladora " +
			"remoto beneficios actividades nuestro nuestra su"},
		{"de", "der die das und mit fur wir sie ein eine einen nicht auf auch erfahrung " +
			"unser unsere suchen entwickler team unternehmen aufgaben kenntnisse"},
	}
}

func isChineseText(text string) bool {
	han, letters := 0, 0
	for _, r := range text {
		switch {
		case unicode.In(r, unicode.Hiragana, unicode.Katakana, unicode.Hangul):
			return false
		case unicode.Is(unicode.Han, r):
			han++
			letters++
		case unicode.IsLetter(r):
			letters++
		}
	}
	return han >= minLanguageHits && 2*han > letters
}

func ExtractCountry(location string) (domain.Country, bool) {
	found := ""
	for _, segment := range strings.FieldsFunc(foldAccents(strings.ToLower(location)), isLocationSeparator) {
		code, ok := countryCodeByName(strings.TrimSpace(segment))
		if !ok {
			continue
		}
		if found != "" && found != code {
			return domain.Country{}, false
		}
		found = code
	}
	country, err := domain.NewCountry(found)
	return country, err == nil
}

func countryCodeByName(name string) (string, bool) {
	for _, entry := range countryNames() {
		if entry.name == name {
			return entry.code, true
		}
	}
	return "", false
}

func isLocationSeparator(r rune) bool {
	return strings.ContainsRune(",;/|()-–—\n", r)
}

func foldAccents(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 0xe0 && r <= 0xe5:
			return 'a'
		case r == 0xe7:
			return 'c'
		case r >= 0xe8 && r <= 0xeb:
			return 'e'
		case r >= 0xec && r <= 0xef:
			return 'i'
		case r == 0xf1:
			return 'n'
		case r >= 0xf2 && r <= 0xf6:
			return 'o'
		case r >= 0xf9 && r <= 0xfc:
			return 'u'
		case r == 0xfd || r == 0xff:
			return 'y'
		}
		return r
	}, s)
}

func ExtractContentLanguage(text string) (domain.ContentLanguage, bool) {
	if isChineseText(text) {
		language, err := domain.NewContentLanguage("zh")
		return language, err == nil
	}
	words := strings.FieldsFunc(foldAccents(strings.ToLower(text)), func(r rune) bool { return !unicode.IsLetter(r) })
	best, bestHits, runnerUp := "", 0, 0
	for _, list := range languageWordLists() {
		hits := countLanguageHits(words, list.words)
		switch {
		case hits > bestHits:
			best, bestHits, runnerUp = list.tag, hits, bestHits
		case hits > runnerUp:
			runnerUp = hits
		}
	}
	if bestHits < minLanguageHits || bestHits < 2*runnerUp {
		return domain.ContentLanguage{}, false
	}
	language, err := domain.NewContentLanguage(best)
	return language, err == nil
}

func countLanguageHits(words []string, list string) int {
	known := map[string]bool{}
	for _, word := range strings.Fields(list) {
		known[word] = true
	}
	hits := 0
	for _, word := range words {
		if known[word] {
			hits++
		}
	}
	return hits
}
