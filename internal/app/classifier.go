package app

import (
	"errors"
	"strings"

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
