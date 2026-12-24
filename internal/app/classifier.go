package app

import (
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"vacant/internal/domain"
)

var ErrInvalidClassifierAliases = errors.New("invalid classifier aliases")

type ClassifierAliases struct {
	Areas         map[domain.Area]AliasSet
	Levels        map[domain.Level]AliasSet
	ContractTypes map[domain.ContractType]AliasSet
	WorkModels    map[domain.WorkModel]AliasSet
}

type Classification struct {
	Area         domain.Area
	Level        domain.Level
	ContractType domain.ContractType
	WorkModel    domain.WorkModel
}

type Classifier struct {
	areas         map[domain.Area]aliasEntry
	levels        map[domain.Level]aliasEntry
	contractTypes map[domain.ContractType]aliasEntry
	workModels    map[domain.WorkModel]aliasEntry
}

func NewClassifier(aliases ClassifierAliases) (*Classifier, error) {
	areas, err := compileAliases(ErrInvalidClassifierAliases, "area", aliases.Areas, domain.Areas())
	if err != nil {
		return nil, err
	}
	levels, err := compileAliases(ErrInvalidClassifierAliases, "level", aliases.Levels, domain.Levels())
	if err != nil {
		return nil, err
	}
	contractTypes, err := compileAliases(ErrInvalidClassifierAliases, "contract type", aliases.ContractTypes, domain.ContractTypes())
	if err != nil {
		return nil, err
	}
	workModels, err := compileAliases(ErrInvalidClassifierAliases, "work model", aliases.WorkModels, domain.WorkModels())
	if err != nil {
		return nil, err
	}
	return &Classifier{areas: areas, levels: levels, contractTypes: contractTypes, workModels: workModels}, nil
}

func (c *Classifier) Classify(text string) Classification {
	normalized := collapseSpaces(text)
	lowered := foldAccents(strings.ToLower(normalized))
	return Classification{
		Area:         soleValue(normalized, lowered, c.areas, domain.Areas()),
		Level:        soleValue(normalized, lowered, c.levels, domain.Levels()),
		ContractType: soleValue(normalized, lowered, c.contractTypes, domain.ContractTypes()),
		WorkModel:    soleValue(normalized, lowered, c.workModels, domain.WorkModels()),
	}
}

func (c *Classifier) ClassifyTitleArea(title string) domain.Area {
	normalized := collapseSpaces(title)
	lowered := foldAccents(strings.ToLower(normalized))
	return firstArea(normalized, lowered, c.areas, domain.Areas())
}

func (c *Classifier) ClassifyBodyArea(body string) domain.Area {
	normalized := collapseSpaces(body)
	lowered := foldAccents(strings.ToLower(normalized))
	return soleValue(normalized, lowered, c.areas, areasNamedByBodyText())
}

func areasNamedByBodyText() []domain.Area {
	return slices.DeleteFunc(domain.Areas(), func(area domain.Area) bool {
		return area == domain.AreaData || area == domain.AreaAI || area == domain.AreaDBA
	})
}

func (c *Classifier) isFallbackArea(area domain.Area) bool {
	return area != "" && c.areas[area].fallback
}

func soleValue[K comparable](normalized, lowered string, entries map[K]aliasEntry, catalog []K) K {
	var specific, generic []K
	for _, value := range catalog {
		entry := entries[value]
		if !mentionsAny(normalized, lowered, entry.aliases) {
			continue
		}
		if entry.fallback {
			generic = append(generic, value)
		} else {
			specific = append(specific, value)
		}
	}
	matched := specific
	if len(matched) == 0 {
		matched = generic
	}
	var unknown K
	if len(matched) != 1 {
		return unknown
	}
	return matched[0]
}

func firstArea(normalized, lowered string, entries map[domain.Area]aliasEntry, catalog []domain.Area) domain.Area {
	var bestSpecific, bestFallback domain.Area
	var bestSpecificPos, bestFallbackPos int
	for _, value := range catalog {
		entry := entries[value]
		pos, ok := earliestMention(normalized, lowered, entry.aliases)
		if !ok {
			continue
		}
		if entry.fallback {
			if bestFallback == "" || pos < bestFallbackPos {
				bestFallback = value
				bestFallbackPos = pos
			}
			continue
		}
		if bestSpecific == "" || pos < bestSpecificPos {
			bestSpecific = value
			bestSpecificPos = pos
		}
	}
	if bestSpecific != "" {
		return bestSpecific
	}
	return bestFallback
}

func earliestMention(normalized, lowered string, aliases []stackAlias) (int, bool) {
	earliest := 0
	found := false
	for _, alias := range aliases {
		haystack := haystackFor(alias, normalized, lowered)
		spans := findMentions(haystack, alias)
		if len(spans) == 0 {
			continue
		}
		pos := utf8.RuneCountInString(haystack[:spans[0][0]])
		if !found || pos < earliest {
			earliest = pos
			found = true
		}
	}
	return earliest, found
}
