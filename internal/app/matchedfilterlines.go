package app

import (
	"strings"

	"vacant/internal/domain"
)

func NotifyLocationKey(location NotifyLocation) string {
	return "command.notify.location." + string(location)
}

func DMMessageKeys() []string {
	keys := []string{
		MessageDMJobAlert, MessageStack, MessageArea, MessageLevel, MessageWorkModel,
		MessageContract, MessageLocation, MessagePostUnknown,
	}
	for _, area := range domain.Areas() {
		keys = append(keys, AreaTagKey(area))
	}
	for _, level := range domain.Levels() {
		keys = append(keys, RoleKey(RoleKindLevel, string(level)))
	}
	for _, workModel := range domain.WorkModels() {
		keys = append(keys, WorkModelTagKey(workModel))
	}
	for _, contract := range domain.ContractTypes() {
		keys = append(keys, ContractTagKey(contract))
	}
	for _, location := range NotifyLocationsCatalog() {
		keys = append(keys, NotifyLocationKey(location))
	}
	return keys
}

func matchedFilterLines(messages Messages, matched []MatchedFilter) string {
	if len(matched) == 0 {
		return ""
	}
	var lines strings.Builder
	for i, match := range matched {
		label, value := matchedFilterText(messages, match)
		switch {
		case i == 0:
			lines.WriteString(label + ": ")
		case matched[i-1].Filter == match.Filter:
			lines.WriteString(", ")
		default:
			lines.WriteString("\n" + label + ": ")
		}
		lines.WriteString(value)
	}
	return lines.String() + "\n"
}

func matchedFilterText(messages Messages, match MatchedFilter) (string, string) {
	var labelKey, value string
	switch match.Filter {
	case NotifyStacks:
		labelKey, value = MessageStack, match.Value
	case NotifyAreas:
		labelKey, value = MessageArea, messages[AreaTagKey(domain.Area(match.Value))]
	case NotifyLevels:
		labelKey, value = MessageLevel, messages[RoleKey(RoleKindLevel, match.Value)]
	case NotifyWorkModels:
		labelKey, value = MessageWorkModel, messages[WorkModelTagKey(domain.WorkModel(match.Value))]
	case NotifyContractTypes:
		labelKey, value = MessageContract, messages[ContractTagKey(domain.ContractType(match.Value))]
	case NotifyLocations:
		labelKey, value = MessageLocation, messages[NotifyLocationKey(NotifyLocation(match.Value))]
	}
	if value == "" {
		value = messages[MessagePostUnknown]
	}
	return messages[labelKey], value
}
