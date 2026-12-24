package testkit

import (
	"vacant/internal/app"
	"vacant/internal/domain"
)

func TagName(value string) string { return "T-" + value }

func PrefixedTagMessages(prefix string) app.Messages {
	messages := app.Messages{}
	for key, text := range TagMessages() {
		messages[key] = prefix + text
	}
	return messages
}

func TagMessages() app.Messages {
	messages := app.Messages{}
	for _, area := range domain.Areas() {
		messages[app.AreaTagKey(area)] = TagName(string(area))
	}
	messages[app.OperationsTagKey] = TagName("operations")
	for _, workModel := range domain.WorkModels() {
		messages[app.WorkModelTagKey(workModel)] = TagName(string(workModel))
	}
	for _, contract := range domain.ContractTypes() {
		messages[app.ContractTagKey(contract)] = TagName(string(contract))
	}
	return messages
}
