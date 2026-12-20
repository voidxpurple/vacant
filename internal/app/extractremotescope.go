package app

import (
	"strings"

	"vacant/internal/domain"
)

func worldwidePhrases() []string {
	return []string{
		"worldwide", "anywhere", "anywhere in the world", "global", "globally",
		"qualquer lugar", "qualquer lugar do mundo", "mundo todo", "todo o mundo",
	}
}

func regionPhrases() map[string]domain.Region {
	return map[string]domain.Region{
		"latam":          domain.RegionLatam,
		"latin america":  domain.RegionLatam,
		"america latina": domain.RegionLatam,
		"latinoamerica":  domain.RegionLatam,
	}
}

func scopeFillerWords() []string {
	return []string{
		"only", "somente", "apenas", "solo", "remote", "remoto", "remota", "remotely",
		"in", "em", "from", "within", "for", "para", "open", "to",
	}
}

func ExtractRemoteScope(location string) (domain.RemoteScope, bool) {
	worldwide := false
	var regions []domain.Region
	var countries []domain.Country
	for _, phrase := range scopePhrases(location) {
		if isWorldwidePhrase(phrase) {
			worldwide = true
			continue
		}
		phrase = stripAnywhereIn(phrase)
		switch {
		case regionPhrases()[phrase] != "":
			regions = append(regions, regionPhrases()[phrase])
		default:
			if code, ok := countryCodeByName(phrase); ok {
				country, err := domain.NewCountry(code)
				if err != nil {
					return domain.RemoteScope{}, false
				}
				countries = append(countries, country)
			}
		}
	}
	kinds := 0
	for _, found := range []bool{worldwide, len(regions) > 0, len(countries) > 0} {
		if found {
			kinds++
		}
	}
	if kinds != 1 {
		return domain.RemoteScope{}, false
	}
	switch {
	case worldwide:
		return domain.WorldwideScope(), true
	case len(regions) > 0:
		scope, err := domain.RegionScope(regions[0])
		return scope, err == nil
	default:
		scope, err := domain.CountriesScope(countries...)
		return scope, err == nil
	}
}

func scopePhrases(location string) []string {
	folded := foldAccents(strings.ToLower(location))
	joined := strings.NewReplacer(" and ", ",", " e ", ",", " y ", ",", " or ", ",", " ou ", ",").Replace(folded)
	var phrases []string
	for _, segment := range strings.FieldsFunc(joined, isLocationSeparator) {
		words := trimScopeFiller(strings.Fields(segment))
		if len(words) > 0 {
			phrases = append(phrases, strings.Join(words, " "))
		}
	}
	return phrases
}

func trimScopeFiller(words []string) []string {
	filler := scopeFillerWords()
	for len(words) > 0 && containsWord(filler, words[0]) {
		words = words[1:]
	}
	for len(words) > 0 && containsWord(filler, words[len(words)-1]) {
		words = words[:len(words)-1]
	}
	return words
}

func stripAnywhereIn(phrase string) string {
	rest, ok := strings.CutPrefix(phrase, "anywhere in ")
	if !ok {
		return phrase
	}
	words := trimScopeFiller(strings.Fields(rest))
	if len(words) == 0 {
		return phrase
	}
	return strings.Join(words, " ")
}

func isWorldwidePhrase(phrase string) bool {
	return containsWord(worldwidePhrases(), phrase)
}

func containsWord(list []string, word string) bool {
	for _, item := range list {
		if item == word {
			return true
		}
	}
	return false
}
