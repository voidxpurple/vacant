package app

import (
	"context"
	"errors"
	"fmt"
)

var (
	ErrOtherGuild = errors.New("setup is recorded for another guild")
	ErrNoForum    = errors.New("setup has no forum to use")
)

type SetupRequest struct {
	GuildID string
	ForumID string
	Locale  string
}

type SetupReport struct {
	Missing []string
	Tags    TagSyncReport
}

type SetupForum struct {
	store  SetupStore
	opener ForumOpener
	names  map[string]TagNames
	emoji  TagEmoji
}

func NewSetupForum(store SetupStore, opener ForumOpener, bundles map[string]Messages, emoji TagEmoji) (*SetupForum, error) {
	names := make(map[string]TagNames, len(bundles))
	for locale, messages := range bundles {
		tagNames, err := NewTagNames(messages)
		if err != nil {
			return nil, fmt.Errorf("tag names of locale %q: %w", locale, err)
		}
		names[locale] = tagNames
	}
	return &SetupForum{store: store, opener: opener, names: names, emoji: emoji}, nil
}

func (s *SetupForum) Run(ctx context.Context, request SetupRequest) (SetupReport, error) {
	recorded, found, err := s.store.ReadSetup(ctx)
	if err != nil {
		return SetupReport{}, fmt.Errorf("read the setup record: %w", err)
	}
	if found && recorded.GuildID != request.GuildID {
		return SetupReport{}, ErrOtherGuild
	}
	record, err := chosenRecord(request, recorded, found)
	if err != nil {
		return SetupReport{}, err
	}
	names, ok := s.names[record.Locale]
	if !ok {
		return SetupReport{}, fmt.Errorf("%w: no tag names for locale %q", ErrInvalidSetupRecord, record.Locale)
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
	tags, err := NewSyncTags(forum, names, s.emoji).Run(ctx)
	if err != nil {
		return SetupReport{}, fmt.Errorf("sync the forum tags: %w", err)
	}
	if err := s.store.WriteSetup(ctx, record); err != nil {
		return SetupReport{}, fmt.Errorf("record the setup: %w", err)
	}
	return SetupReport{Tags: tags}, nil
}

func chosenRecord(request SetupRequest, recorded SetupRecord, found bool) (SetupRecord, error) {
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
	if forumID == "" {
		return SetupRecord{}, ErrNoForum
	}
	return NewSetupRecord(request.GuildID, forumID, locale)
}
