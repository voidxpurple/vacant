package discord

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/disgoorg/disgo/discord"

	"vacant/internal/app"
	"vacant/internal/domain"
)

const (
	NotifyRoot           = "notify"
	NotifyRootPortuguese = "notificar"

	NotifySetName   = "set"
	NotifyShowName  = "show"
	NotifyClearName = "clear"

	NotifySetComponentPrefix = "notify:set:"
	NotifySetStacksID        = NotifySetComponentPrefix + string(app.NotifyStacks)
	NotifySetAreasID         = NotifySetComponentPrefix + string(app.NotifyAreas)
	NotifySetLevelsID        = NotifySetComponentPrefix + string(app.NotifyLevels)
	NotifySetWorkModelsID    = NotifySetComponentPrefix + string(app.NotifyWorkModels)
	NotifySetContractTypesID = NotifySetComponentPrefix + string(app.NotifyContractTypes)
	NotifySetLocationsID     = NotifySetComponentPrefix + string(app.NotifyLocations)
	NotifySetMutedSourcesID  = NotifySetComponentPrefix + string(app.NotifyMutedSources)

	NotifySetIncludeNoStackID     = NotifySetComponentPrefix + string(app.NotifyIncludeNoStack)
	NotifySetIncludeMissingDataID = NotifySetComponentPrefix + string(app.NotifyIncludeMissingData)

	MessageNotifyMenuStacks        = "command.notify.menu.stacks"
	MessageNotifyMenuAreas         = "command.notify.menu.areas"
	MessageNotifyMenuLevels        = "command.notify.menu.levels"
	MessageNotifyMenuWorkModels    = "command.notify.menu.work_models"
	MessageNotifyMenuContractTypes = "command.notify.menu.contract_types"
	MessageNotifyMenuLocations     = "command.notify.menu.locations"
	MessageNotifyMenuMutedSources  = "command.notify.menu.muted_sources"

	MessageNotifyMenuIncludeNoStack     = "command.notify.menu.include_no_stack"
	MessageNotifyMenuIncludeMissingData = "command.notify.menu.include_missing_data"

	MessageNotifySetPrompt       = "command.notify.set_prompt"
	MessageNotifyLocationsPrompt = "command.notify.locations_prompt"
	MessageNotifySaved           = "command.notify.saved"
	MessageNotifyDMBlocked       = "command.notify.dm_blocked"
	MessageNotifyConfirmDM       = app.MessageNotifyConfirmDM
	MessageNotifyEmpty           = "command.notify.empty"
	MessageNotifyCleared         = "command.notify.cleared"
	MessageNotifyShow            = "command.notify.show"
	MessageNotifyMutedOnly       = "command.notify.muted_only"
	MessageNotifyAny             = "command.notify.any"
	MessageNotifyNoSource        = "command.notify.no_source"
	MessageNotifyYes             = "command.notify.yes"
	MessageNotifyNo              = "command.notify.no"
	MessageNotifyLocationBrazil  = "command.notify.location.brazil"
	MessageNotifyLocationIntl    = "command.notify.location.international"
)

func NewNotifyCommands(notify *app.Notify, bundles map[string]app.Messages) ([]Command, error) {
	if notify == nil {
		return nil, errors.New("notify commands need a notify use case")
	}
	if len(bundles) == 0 {
		return nil, errors.New("notify commands need at least one message bundle")
	}
	cloned, err := validateNotifyBundles(bundles)
	if err != nil {
		return nil, err
	}
	return []Command{
		{
			Root:             NotifyRoot,
			Name:             NotifySetName,
			Public:           true,
			ComponentPrefix:  NotifySetComponentPrefix,
			Handler:          handleNotifySet(notify, cloned),
			ComponentHandler: handleNotifyComponent(notify, cloned),
		},
		{
			Root:    NotifyRoot,
			Name:    NotifyShowName,
			Public:  true,
			Handler: handleNotifyShow(notify, cloned, sourceLabel(notify.Sources())),
		},
		{
			Root:    NotifyRoot,
			Name:    NotifyClearName,
			Public:  true,
			Handler: handleNotifyClear(notify),
		},
	}, nil
}

func validateNotifyBundles(bundles map[string]app.Messages) (map[string]app.Messages, error) {
	required := []string{
		MessageNotifyMenuStacks,
		MessageNotifyMenuAreas,
		MessageNotifyMenuLevels,
		MessageNotifyMenuWorkModels,
		MessageNotifyMenuContractTypes,
		MessageNotifyMenuLocations,
		MessageNotifyMenuMutedSources,
		MessageNotifyMenuIncludeNoStack,
		MessageNotifyMenuIncludeMissingData,
		MessageNotifySetPrompt,
		MessageNotifyLocationsPrompt,
		MessageNotifySaved,
		MessageNotifyDMBlocked,
		MessageNotifyConfirmDM,
		MessageNotifyEmpty,
		MessageNotifyCleared,
		MessageNotifyShow,
		MessageNotifyMutedOnly,
		MessageNotifyAny,
		MessageNotifyNoSource,
		MessageNotifyYes,
		MessageNotifyNo,
		MessageNotifyLocationBrazil,
		MessageNotifyLocationIntl,
	}
	for _, area := range domain.Areas() {
		required = append(required, app.AreaTagKey(area))
	}
	for _, level := range domain.Levels() {
		required = append(required, app.RoleKey(app.RoleKindLevel, string(level)))
	}
	for _, wm := range domain.WorkModels() {
		required = append(required, app.WorkModelTagKey(wm))
	}
	for _, ct := range domain.ContractTypes() {
		required = append(required, app.ContractTagKey(ct))
	}
	showTokens := []string{
		"{stacks}", "{areas}", "{levels}", "{work_models}", "{contract_types}", "{locations}", "{muted_sources}",
		"{include_no_stack}", "{include_missing_data}",
	}
	cloned := make(map[string]app.Messages, len(bundles))
	for locale, messages := range bundles {
		for _, key := range required {
			if strings.TrimSpace(messages[key]) == "" {
				return nil, fmt.Errorf("locale %s: %w: %s", locale, app.ErrMissingMessage, key)
			}
		}
		for _, token := range showTokens {
			if !strings.Contains(messages[MessageNotifyShow], token) {
				return nil, fmt.Errorf("locale %s: %s must include %s", locale, MessageNotifyShow, token)
			}
		}
		cloned[locale] = maps.Clone(messages)
	}
	return cloned, nil
}

func notifyBundleFor(bundles map[string]app.Messages, locale string) (app.Messages, error) {
	if locale == "" {
		locale = app.LocaleEnglish
	}
	messages, ok := bundles[locale]
	if !ok {
		return nil, fmt.Errorf("notify: no message bundle for locale %q", locale)
	}
	return messages, nil
}

func handleNotifySet(notify *app.Notify, bundles map[string]app.Messages) Handler {
	return func(ctx context.Context, call Call) (Reply, error) {
		messages, err := notifyBundleFor(bundles, call.Locale)
		if err != nil {
			return Reply{}, err
		}
		result, err := notify.OpenSet(ctx, call.UserID)
		if err != nil {
			return Reply{}, fmt.Errorf("notify set: %w", err)
		}
		return notifySetReply(notify, messages, result), nil
	}
}

func handleNotifyComponent(notify *app.Notify, bundles map[string]app.Messages) ComponentHandler {
	return func(ctx context.Context, call ComponentCall) (Reply, error) {
		messages, err := notifyBundleFor(bundles, call.Locale)
		if err != nil {
			return Reply{}, err
		}
		dimension := app.NotifyDimension(strings.TrimPrefix(call.CustomID, NotifySetComponentPrefix))
		result, err := notify.SetDimension(ctx, call.UserID, dimension, call.Values, call.Locale)
		if err != nil {
			return Reply{}, fmt.Errorf("notify component %s: %w", call.CustomID, err)
		}
		return notifySetReply(notify, messages, result), nil
	}
}

func handleNotifyShow(notify *app.Notify, bundles map[string]app.Messages, label func(string) string) Handler {
	return func(ctx context.Context, call Call) (Reply, error) {
		messages, err := notifyBundleFor(bundles, call.Locale)
		if err != nil {
			return Reply{}, err
		}
		filter, found, err := notify.Show(ctx, call.UserID)
		if err != nil {
			return Reply{}, fmt.Errorf("notify show: %w", err)
		}
		if !found {
			return Reply{Key: MessageNotifyEmpty}, nil
		}
		reply := Reply{
			Key:    MessageNotifyShow,
			Values: formatNotifyFilterValues(filter, messages, label),
		}
		if filter.IsEmpty() && len(filter.MutedSources) > 0 {
			reply.Extra = []Reply{{Key: MessageNotifyMutedOnly}}
		}
		return reply, nil
	}
}

func handleNotifyClear(notify *app.Notify) Handler {
	return func(ctx context.Context, call Call) (Reply, error) {
		if err := notify.Clear(ctx, call.UserID); err != nil {
			return Reply{}, fmt.Errorf("notify clear: %w", err)
		}
		return Reply{Key: MessageNotifyCleared}, nil
	}
}

func notifyReplyKey(result app.NotifySetResult) string {
	if !result.Saved {
		return MessageNotifySetPrompt
	}
	if result.DMBlocked {
		return MessageNotifyDMBlocked
	}
	return MessageNotifySaved
}

func notifySetReply(notify *app.Notify, messages app.Messages, result app.NotifySetResult) Reply {
	reply := Reply{
		Key:        notifyReplyKey(result),
		Components: buildNotifySelectMenus(notify.AllowedStacks(), notify.Sources(), result.Filter, messages),
		Layout:     true,
	}
	if !result.Saved {
		reply.Extra = []Reply{{Key: MessageNotifyLocationsPrompt}}
	}
	return reply
}

func notifyLocationLabel(location app.NotifyLocation, messages app.Messages) string {
	switch location {
	case app.NotifyLocationBrazil:
		return messages[MessageNotifyLocationBrazil]
	case app.NotifyLocationInternational:
		return messages[MessageNotifyLocationIntl]
	default:
		return string(location)
	}
}

func sourceNames(sources []app.SourceOption) []string {
	names := make([]string, len(sources))
	for i, source := range sources {
		names[i] = source.Name
	}
	return names
}

func sourceLabel(sources []app.SourceOption) func(string) string {
	return func(name string) string {
		for _, source := range sources {
			if source.Name == name {
				return source.Label
			}
		}
		return name
	}
}

func buildNotifySelectMenus(
	allowedStacks []domain.ProgrammingLanguage,
	sources []app.SourceOption,
	filter app.MemberFilter,
	messages app.Messages,
) []discord.LayoutComponent {
	stacksMenu := buildMenu(
		NotifySetStacksID,
		messages[MessageNotifyMenuStacks],
		allowedStacks,
		filter.Stacks,
		func(l domain.ProgrammingLanguage) string { return string(l) },
	)
	areasMenu := buildMenu(
		NotifySetAreasID,
		messages[MessageNotifyMenuAreas],
		domain.Areas(),
		filter.Areas,
		func(a domain.Area) string { return messages[app.AreaTagKey(a)] },
	)
	levelsMenu := buildMenu(
		NotifySetLevelsID,
		messages[MessageNotifyMenuLevels],
		domain.Levels(),
		filter.Levels,
		func(l domain.Level) string { return messages[app.RoleKey(app.RoleKindLevel, string(l))] },
	)
	workModelsMenu := buildMenu(
		NotifySetWorkModelsID,
		messages[MessageNotifyMenuWorkModels],
		domain.WorkModels(),
		filter.WorkModels,
		func(w domain.WorkModel) string { return messages[app.WorkModelTagKey(w)] },
	)
	contractTypesMenu := buildMenu(
		NotifySetContractTypesID,
		messages[MessageNotifyMenuContractTypes],
		domain.ContractTypes(),
		filter.ContractTypes,
		func(c domain.ContractType) string { return messages[app.ContractTagKey(c)] },
	)
	locationsMenu := buildMenu(
		NotifySetLocationsID,
		messages[MessageNotifyMenuLocations],
		app.NotifyLocationsCatalog(),
		filter.Locations,
		func(l app.NotifyLocation) string { return notifyLocationLabel(l, messages) },
	)
	mutedSourcesMenu := buildMenu(
		NotifySetMutedSourcesID,
		messages[MessageNotifyMenuMutedSources],
		sourceNames(sources),
		filter.MutedSources,
		sourceLabel(sources),
	)
	return []discord.LayoutComponent{
		discord.NewActionRow(stacksMenu),
		discord.NewActionRow(areasMenu),
		discord.NewActionRow(levelsMenu),
		discord.NewActionRow(workModelsMenu),
		discord.NewActionRow(contractTypesMenu),
		discord.NewActionRow(locationsMenu),
		discord.NewActionRow(mutedSourcesMenu),
		discord.NewActionRow(buildChoiceMenu(
			NotifySetIncludeNoStackID, MessageNotifyMenuIncludeNoStack, filter.IncludeNoStack, messages,
		)),
		discord.NewActionRow(buildChoiceMenu(
			NotifySetIncludeMissingDataID, MessageNotifyMenuIncludeMissingData, filter.IncludeMissingData, messages,
		)),
	}
}

func buildChoiceMenu(
	customID string,
	nameKey string,
	include bool,
	messages app.Messages,
) discord.StringSelectMenuComponent {
	selected := app.NotifyNo
	if include {
		selected = app.NotifyYes
	}
	label := func(choice app.NotifyChoice) string {
		if choice == app.NotifyYes {
			return messages[nameKey] + ": " + messages[MessageNotifyYes]
		}
		return messages[nameKey] + ": " + messages[MessageNotifyNo]
	}
	return buildMenu(customID, messages[nameKey], app.NotifyChoicesCatalog(), []app.NotifyChoice{selected}, label).
		WithMinValues(1).
		WithMaxValues(1)
}

func buildMenu[T ~string](
	customID string,
	placeholder string,
	catalog []T,
	selected []T,
	label func(T) string,
) discord.StringSelectMenuComponent {
	options := make([]discord.StringSelectMenuOption, len(catalog))
	for i, item := range catalog {
		options[i] = discord.NewStringSelectMenuOption(label(item), string(item)).
			WithDefault(slices.Contains(selected, item))
	}
	return discord.NewStringSelectMenu(customID, placeholder, options...).
		WithMinValues(0).
		WithMaxValues(len(options))
}

func formatNotifyFilterValues(
	filter app.MemberFilter,
	messages app.Messages,
	label func(string) string,
) map[string]string {
	yesNo := func(value bool) string {
		if value {
			return messages[MessageNotifyYes]
		}
		return messages[MessageNotifyNo]
	}
	return map[string]string{
		"stacks": formatDimensionList(filter.Stacks, messages[MessageNotifyAny], func(l domain.ProgrammingLanguage) string {
			return string(l)
		}),
		"areas": formatDimensionList(filter.Areas, messages[MessageNotifyAny], func(a domain.Area) string {
			return messages[app.AreaTagKey(a)]
		}),
		"levels": formatDimensionList(filter.Levels, messages[MessageNotifyAny], func(l domain.Level) string {
			return messages[app.RoleKey(app.RoleKindLevel, string(l))]
		}),
		"work_models": formatDimensionList(filter.WorkModels, messages[MessageNotifyAny], func(w domain.WorkModel) string {
			return messages[app.WorkModelTagKey(w)]
		}),
		"contract_types": formatDimensionList(filter.ContractTypes, messages[MessageNotifyAny], func(c domain.ContractType) string {
			return messages[app.ContractTagKey(c)]
		}),
		"locations": formatDimensionList(filter.Locations, messages[MessageNotifyAny], func(l app.NotifyLocation) string {
			return notifyLocationLabel(l, messages)
		}),
		"muted_sources":        formatDimensionList(filter.MutedSources, messages[MessageNotifyNoSource], label),
		"include_no_stack":     yesNo(filter.IncludeNoStack),
		"include_missing_data": yesNo(filter.IncludeMissingData),
	}
}

func boolOption(options map[string]string, name string) (*bool, error) {
	raw, ok := options[name]
	if !ok {
		return nil, nil
	}
	parsed, err := strconv.ParseBool(raw)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", name, err)
	}
	return &parsed, nil
}

func formatDimensionList[T any](items []T, fallback string, label func(T) string) string {
	if len(items) == 0 {
		return fallback
	}
	parts := make([]string, len(items))
	for i, item := range items {
		parts[i] = label(item)
	}
	return strings.Join(parts, listSeparator)
}
