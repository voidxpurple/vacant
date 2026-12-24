package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"

	"vacant/internal/domain"
)

const MessageNotifyConfirmDM = "command.notify.confirm_dm"

type NotifyDimension string

const (
	NotifyStacks        NotifyDimension = "stacks"
	NotifyAreas         NotifyDimension = "areas"
	NotifyLevels        NotifyDimension = "levels"
	NotifyWorkModels    NotifyDimension = "work_models"
	NotifyContractTypes NotifyDimension = "contract_types"
	NotifyLocations     NotifyDimension = "locations"
	NotifyMutedSources  NotifyDimension = "muted_sources"

	NotifyIncludeNoStack     NotifyDimension = "include_no_stack"
	NotifyIncludeMissingData NotifyDimension = "include_missing_data"
)

type NotifyChoice string

const (
	NotifyYes NotifyChoice = "yes"
	NotifyNo  NotifyChoice = "no"
)

func NotifyChoicesCatalog() []NotifyChoice {
	return []NotifyChoice{NotifyYes, NotifyNo}
}

type NotifySetResult struct {
	Filter    MemberFilter
	Saved     bool
	DMBlocked bool
}

type Notify struct {
	store         MemberFilterStore
	sender        DMSender
	bundles       map[string]Messages
	allowedStacks []domain.ProgrammingLanguage
	sources       []SourceOption
	logger        *slog.Logger
}

func NewNotify(
	store MemberFilterStore,
	sender DMSender,
	bundles map[string]Messages,
	policy domain.LanguagePolicy,
	sources []SourceOption,
	logger *slog.Logger,
) (*Notify, error) {
	switch {
	case store == nil:
		return nil, errors.New("notify needs a member filter store")
	case sender == nil:
		return nil, errors.New("notify needs a DM sender")
	case len(bundles) == 0:
		return nil, errors.New("notify needs at least one message bundle")
	}
	if err := validateSourceOptions(sources); err != nil {
		return nil, err
	}
	cloned := make(map[string]Messages, len(bundles))
	for locale, messages := range bundles {
		if strings.TrimSpace(messages[MessageNotifyConfirmDM]) == "" {
			return nil, fmt.Errorf("locale %s: %w: %s", locale, ErrMissingMessage, MessageNotifyConfirmDM)
		}
		cloned[locale] = maps.Clone(messages)
	}
	return &Notify{
		store:         store,
		sender:        sender,
		bundles:       cloned,
		allowedStacks: policy.AllowedLanguages(),
		sources:       slices.Clone(sources),
		logger:        logger,
	}, nil
}

func (n *Notify) AllowedStacks() []domain.ProgrammingLanguage {
	return slices.Clone(n.allowedStacks)
}

func (n *Notify) Sources() []SourceOption {
	return slices.Clone(n.sources)
}

func (n *Notify) OpenSet(ctx context.Context, userID string) (NotifySetResult, error) {
	if err := ValidateUserID(userID); err != nil {
		return NotifySetResult{}, fmt.Errorf("open notify set: %w", err)
	}
	current, found, err := n.store.ReadFilter(ctx, userID)
	if err != nil {
		return NotifySetResult{}, fmt.Errorf("read member filter: %w", err)
	}
	if !found {
		current = NewMemberFilter(userID)
	}
	return NotifySetResult{Filter: current}, nil
}

func (n *Notify) SetDimension(
	ctx context.Context,
	userID string,
	dimension NotifyDimension,
	values []string,
	locale string,
) (NotifySetResult, error) {
	if err := ValidateUserID(userID); err != nil {
		return NotifySetResult{}, fmt.Errorf("set notify filter: %w", err)
	}
	prior, existed, err := n.store.ReadFilter(ctx, userID)
	if err != nil {
		return NotifySetResult{}, fmt.Errorf("read member filter: %w", err)
	}
	if !existed && len(values) == 0 && prior.IsEmpty() {
		if err := n.validateEmptyDimension(dimension); err != nil {
			return NotifySetResult{}, err
		}
		return NotifySetResult{Filter: NewMemberFilter(userID), Saved: true}, nil
	}
	if err := n.replaceDimension(ctx, userID, dimension, values); err != nil {
		return NotifySetResult{}, err
	}
	updated, updatedFound, err := n.store.ReadFilter(ctx, userID)
	if err != nil {
		return NotifySetResult{}, fmt.Errorf("read updated member filter: %w", err)
	}
	if !updatedFound {
		return NotifySetResult{}, errors.New("updated member filter missing after save")
	}
	dmBlocked := false
	if prior.IsEmpty() && !updated.IsEmpty() {
		dmBlocked = n.sendConfirmDM(ctx, locale, userID)
	}
	return NotifySetResult{
		Filter:    updated,
		Saved:     true,
		DMBlocked: dmBlocked,
	}, nil
}

func (n *Notify) validateEmptyDimension(dimension NotifyDimension) error {
	switch dimension {
	case NotifyStacks, NotifyAreas, NotifyLevels, NotifyWorkModels, NotifyContractTypes, NotifyLocations,
		NotifyMutedSources:
		return nil
	case NotifyIncludeNoStack, NotifyIncludeMissingData:
		return fmt.Errorf("%w: %s takes yes or no", ErrInvalidMemberFilter, dimension)
	default:
		return fmt.Errorf("%w: unknown dimension %q", ErrInvalidMemberFilter, dimension)
	}
}

func parseNotifyChoice(values []string) (bool, error) {
	if len(values) == 1 {
		switch NotifyChoice(values[0]) {
		case NotifyYes:
			return true, nil
		case NotifyNo:
			return false, nil
		}
	}
	return false, fmt.Errorf("%w: expected yes or no, got %q", ErrInvalidMemberFilter, values)
}

func saveNotifyChoice(
	ctx context.Context,
	userID string,
	values []string,
	save func(context.Context, string, bool) error,
) error {
	include, err := parseNotifyChoice(values)
	if err != nil {
		return err
	}
	if err := save(ctx, userID, include); err != nil {
		return fmt.Errorf("save choice: %w", err)
	}
	return nil
}

func (n *Notify) replaceDimension(
	ctx context.Context,
	userID string,
	dimension NotifyDimension,
	values []string,
) error {
	switch dimension {
	case NotifyStacks:
		langs, err := n.parseAllowedStacks(values)
		if err != nil {
			return err
		}
		if err := n.store.ReplaceStacks(ctx, userID, langs); err != nil {
			return fmt.Errorf("replace stacks: %w", err)
		}
	case NotifyAreas:
		areas, err := parseDimensionValues(values, domain.ParseArea)
		if err != nil {
			return err
		}
		if err := n.store.ReplaceAreas(ctx, userID, areas); err != nil {
			return fmt.Errorf("replace areas: %w", err)
		}
	case NotifyLevels:
		levels, err := parseDimensionValues(values, domain.ParseLevel)
		if err != nil {
			return err
		}
		if err := n.store.ReplaceLevels(ctx, userID, levels); err != nil {
			return fmt.Errorf("replace levels: %w", err)
		}
	case NotifyWorkModels:
		workModels, err := parseDimensionValues(values, domain.ParseWorkModel)
		if err != nil {
			return err
		}
		if err := n.store.ReplaceWorkModels(ctx, userID, workModels); err != nil {
			return fmt.Errorf("replace work models: %w", err)
		}
	case NotifyContractTypes:
		contractTypes, err := parseDimensionValues(values, domain.ParseContractType)
		if err != nil {
			return err
		}
		if err := n.store.ReplaceContractTypes(ctx, userID, contractTypes); err != nil {
			return fmt.Errorf("replace contract types: %w", err)
		}
	case NotifyLocations:
		locations, err := parseDimensionValues(values, ParseNotifyLocation)
		if err != nil {
			return err
		}
		if err := n.store.ReplaceLocations(ctx, userID, locations); err != nil {
			return fmt.Errorf("replace locations: %w", err)
		}
	case NotifyMutedSources:
		names, err := parseDimensionValues(values, n.parseSourceName)
		if err != nil {
			return err
		}
		if err := n.store.ReplaceMutedSources(ctx, userID, names); err != nil {
			return fmt.Errorf("replace muted sources: %w", err)
		}
	case NotifyIncludeNoStack:
		return saveNotifyChoice(ctx, userID, values, n.store.SetIncludeNoStack)
	case NotifyIncludeMissingData:
		return saveNotifyChoice(ctx, userID, values, n.store.SetIncludeMissingData)
	default:
		return fmt.Errorf("%w: unknown dimension %q", ErrInvalidMemberFilter, dimension)
	}
	return nil
}

func (n *Notify) parseAllowedStacks(values []string) ([]domain.ProgrammingLanguage, error) {
	out := make([]domain.ProgrammingLanguage, 0, len(values))
	for _, raw := range values {
		lang, err := domain.ParseProgrammingLanguage(raw)
		if err != nil || !slices.Contains(n.allowedStacks, lang) {
			return nil, fmt.Errorf("%w: disallowed stack %q", ErrInvalidMemberFilter, raw)
		}
		if !slices.Contains(out, lang) {
			out = append(out, lang)
		}
	}
	return out, nil
}

func (n *Notify) parseSourceName(raw string) (string, error) {
	if !slices.ContainsFunc(n.sources, func(source SourceOption) bool { return source.Name == raw }) {
		return "", fmt.Errorf("unknown source %q", raw)
	}
	return raw, nil
}

func parseDimensionValues[T comparable](values []string, parse func(string) (T, error)) ([]T, error) {
	out := make([]T, 0, len(values))
	for _, raw := range values {
		parsed, err := parse(raw)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalidMemberFilter, err)
		}
		if !slices.Contains(out, parsed) {
			out = append(out, parsed)
		}
	}
	return out, nil
}

func (n *Notify) Show(ctx context.Context, userID string) (MemberFilter, bool, error) {
	if err := ValidateUserID(userID); err != nil {
		return MemberFilter{}, false, fmt.Errorf("show notify filters: %w", err)
	}
	filter, found, err := n.store.ReadFilter(ctx, userID)
	if err != nil {
		return MemberFilter{}, false, fmt.Errorf("read member filter: %w", err)
	}
	if !found || filter.IsEmpty() && len(filter.MutedSources) == 0 {
		return MemberFilter{}, false, nil
	}
	return filter, true, nil
}

func (n *Notify) Clear(ctx context.Context, userID string) error {
	if err := ValidateUserID(userID); err != nil {
		return fmt.Errorf("clear notify filters: %w", err)
	}
	if err := n.store.DeleteFilter(ctx, userID); err != nil {
		return fmt.Errorf("delete member filter: %w", err)
	}
	return nil
}

func (n *Notify) sendConfirmDM(ctx context.Context, locale, userID string) bool {
	messages, ok := n.bundles[locale]
	if !ok {
		return false
	}
	err := n.sender.SendDM(ctx, userID, messages[MessageNotifyConfirmDM])
	if err == nil {
		return false
	}
	if errors.Is(err, ErrDMBlocked) {
		return true
	}
	if n.logger != nil {
		n.logger.WarnContext(ctx, "confirmation DM failed", "error", err)
	}
	return false
}
