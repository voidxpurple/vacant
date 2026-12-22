package app

import (
	"context"
	"errors"
	"fmt"
)

var (
	ErrOtherGuild = errors.New("setup is recorded for another guild")
)

const ForumNameKey = "forum.name"

type ForumRefusedError struct {
	NotCommunity bool
	Code         int
	Message      string
}

func (e *ForumRefusedError) Error() string {
	if e.NotCommunity {
		return "discord refused the forum: the guild is not a Community guild"
	}
	return fmt.Sprintf("discord refused the forum: %d %s", e.Code, e.Message)
}

type SetupRequest struct {
	GuildID string
	ForumID string
	Locale  string
}

type SetupReport struct {
	Missing []string
	Tags    TagSyncReport
	Locale  string
}

type SetupForum struct {
	store   SetupStore
	opener  ForumOpener
	creator ForumCreator
	bundles map[string]Messages
	names   map[string]TagNames
	emoji   TagEmoji
	roles   *RolesRename
}

type SetupOption func(*SetupForum)

func WithRolesRename(roles *RolesRename) SetupOption {
	return func(s *SetupForum) { s.roles = roles }
}

func NewSetupForum(store SetupStore, opener ForumOpener, creator ForumCreator, bundles map[string]Messages, emoji TagEmoji, options ...SetupOption) (*SetupForum, error) {
	names := make(map[string]TagNames, len(bundles))
	for locale, messages := range bundles {
		tagNames, err := NewTagNames(messages)
		if err != nil {
			return nil, fmt.Errorf("tag names of locale %q: %w", locale, err)
		}
		names[locale] = tagNames
	}
	setup := &SetupForum{store: store, opener: opener, creator: creator, bundles: bundles, names: names, emoji: emoji}
	for _, option := range options {
		option(setup)
	}
	return setup, nil
}

func (s *SetupForum) Run(ctx context.Context, request SetupRequest) (SetupReport, error) {
	recorded, found, err := s.store.ReadSetup(ctx)
	if err != nil {
		return SetupReport{}, fmt.Errorf("read the setup record: %w", err)
	}
	if found && recorded.GuildID != request.GuildID {
		return SetupReport{}, ErrOtherGuild
	}
	forumID, locale := chosenForumAndLocale(request, recorded, found)
	names, ok := s.names[locale]
	if !ok {
		return SetupReport{}, fmt.Errorf("%w: no tag names for locale %q", ErrInvalidSetupRecord, locale)
	}
	if forumID == "" {
		forumID, err = s.createForum(ctx, request.GuildID, locale)
		if err != nil {
			return SetupReport{}, err
		}
	}
	record, err := NewSetupRecord(request.GuildID, forumID, locale)
	if err != nil {
		return SetupReport{}, err
	}
	inspector, forum, err := s.opener.OpenForum(record.ForumID)
	if err != nil {
		return SetupReport{}, fmt.Errorf("open forum %s: %w", record.ForumID, err)
	}
	missing, err := inspector.MissingPermissions(ctx)
	if err != nil {
		return SetupReport{}, fmt.Errorf("inspect the forum: %w", err)
	}
	if len(missing) > 0 {
		return SetupReport{Missing: missing}, nil
	}
	ptBRNames, hasPTBR := s.names[LocalePortuguese]
	if hasPTBR && (locale == LocalePortuguese || (found && recorded.Locale == LocalePortuguese)) {
		if err := RenameContractTags(ctx, forum, ptBRNames); err != nil {
			return SetupReport{}, err
		}
	}
	changed := found && recorded.Locale != locale
	var rolePlan RolesRenamePlan
	if changed && s.roles != nil {
		rolePlan, err = s.roles.Plan(ctx, record.GuildID, locale)
		if err != nil {
			return SetupReport{}, err
		}
	}
	if changed {
		if err := s.renameTags(ctx, forum, s.names[recorded.Locale], names); err != nil {
			return SetupReport{}, err
		}
	}
	tags, err := NewSyncTags(forum, names, s.emoji).Run(ctx)
	if err != nil {
		return SetupReport{}, fmt.Errorf("sync the forum tags: %w", err)
	}
	if changed && s.roles != nil {
		if err := s.roles.Apply(ctx, record.GuildID, rolePlan); err != nil {
			return SetupReport{}, err
		}
	}
	if err := s.store.WriteSetup(ctx, record); err != nil {
		return SetupReport{}, fmt.Errorf("record the setup: %w", err)
	}
	return SetupReport{Tags: tags, Locale: record.Locale}, nil
}

func (s *SetupForum) renameTags(ctx context.Context, forum TagForum, from, to TagNames) error {
	current, err := forum.Tags(ctx)
	if err != nil {
		return fmt.Errorf("read forum tags: %w", err)
	}
	renames, err := PlanTagRenames(current, from, to)
	if err != nil {
		return err
	}
	if len(renames) == 0 {
		return nil
	}
	if err := forum.RenameTags(ctx, renames); err != nil {
		return fmt.Errorf("rename %d forum tags: %w", len(renames), err)
	}
	return nil
}

func (s *SetupForum) createForum(ctx context.Context, guildID, locale string) (string, error) {
	name := s.bundles[locale][ForumNameKey]
	if name == "" {
		return "", fmt.Errorf("%w: %s", ErrMissingMessage, ForumNameKey)
	}
	forumID, err := s.creator.CreateForum(ctx, guildID, name)
	if err != nil {
		return "", fmt.Errorf("create the forum: %w", err)
	}
	return forumID, nil
}

func chosenForumAndLocale(request SetupRequest, recorded SetupRecord, found bool) (string, string) {
	forumID, locale := request.ForumID, request.Locale
	if forumID == "" && found {
		forumID = recorded.ForumID
	}
	if locale == "" && found {
		locale = recorded.Locale
	}
	if locale == "" {
		locale = LocaleEnglish
	}
	return forumID, locale
}
