package app

import (
	"context"
	"errors"
	"fmt"
)

var (
	ErrOtherGuild = errors.New("setup is recorded for another guild")
)

const (
	ForumNameKey    = "forum.name"
	LogForumNameKey = "log.forum.name"
)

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

type LogForumRefusedError struct {
	Code    int
	Message string
}

func (e *LogForumRefusedError) Error() string {
	if e.Code != 0 {
		return fmt.Sprintf("%d %s", e.Code, e.Message)
	}
	return e.Message
}

type LogForumSetup interface {
	ForumExists(ctx context.Context, channelID string) (bool, error)
	MissingPermissions(ctx context.Context, guildID string) ([]string, error)
	CreateLogForum(ctx context.Context, guildID, name string) (string, error)
}

type SetupReport struct {
	Missing    []string
	Tags       TagSyncReport
	Locale     string
	LogMissing []string
	LogRefused string
}

type SetupOption func(*SetupForum)

func WithLogForumSetup(logForums LogForumSetup) SetupOption {
	return func(s *SetupForum) {
		s.logForums = logForums
	}
}

func WithGuidePost(guide *GuidePost) SetupOption {
	return func(s *SetupForum) {
		s.guide = guide
	}
}

type SetupForum struct {
	store     SetupStore
	opener    ForumOpener
	creator   ForumCreator
	logForums LogForumSetup
	guide     *GuidePost
	bundles   map[string]Messages
	names     map[string]TagNames
	emoji     TagEmoji
}

func NewSetupForum(
	store SetupStore,
	opener ForumOpener,
	creator ForumCreator,
	bundles map[string]Messages,
	emoji TagEmoji,
	opts ...SetupOption,
) (*SetupForum, error) {
	names := make(map[string]TagNames, len(bundles))
	for locale, messages := range bundles {
		tagNames, err := NewTagNames(messages)
		if err != nil {
			return nil, fmt.Errorf("tag names of locale %q: %w", locale, err)
		}
		names[locale] = tagNames
	}
	s := &SetupForum{store: store, opener: opener, creator: creator, bundles: bundles, names: names, emoji: emoji}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	return s, nil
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
	current := names
	if found {
		current = s.names[recorded.Locale]
	}
	if err := RenameOperationsTag(ctx, forum, current); err != nil {
		return SetupReport{}, err
	}
	syncTags := NewSyncTags(forum, names, s.emoji)
	changed := found && recorded.Locale != locale
	if changed {
		if err := renameTagsForSync(ctx, forum, s.names[recorded.Locale], syncTags); err != nil {
			return SetupReport{}, err
		}
	}
	tags, err := syncTags.Run(ctx)
	if err != nil {
		return SetupReport{}, fmt.Errorf("sync the forum tags: %w", err)
	}
	if found {
		record.LogForumID = recorded.LogForumID
		if recorded.ForumID == record.ForumID {
			record.GuideThreadID = recorded.GuideThreadID
			record.GuideTextHash = recorded.GuideTextHash
		}
	}
	var logMissing []string
	var logRefused string
	record.LogForumID, logMissing, logRefused = s.ensureLogForum(ctx, record)
	if err := s.store.WriteSetup(ctx, record); err != nil {
		return SetupReport{}, fmt.Errorf("record the setup: %w", err)
	}
	if s.guide != nil {
		s.guide.Ensure(ctx)
	}
	return SetupReport{
		Tags:       tags,
		Locale:     record.Locale,
		LogMissing: logMissing,
		LogRefused: logRefused,
	}, nil
}

func (s *SetupForum) ensureLogForum(ctx context.Context, record SetupRecord) (string, []string, string) {
	if s.logForums == nil {
		return record.LogForumID, nil, ""
	}
	if record.LogForumID != "" {
		exists, err := s.logForums.ForumExists(ctx, record.LogForumID)
		if err != nil {
			return record.LogForumID, nil, err.Error()
		}
		if exists {
			return record.LogForumID, nil, ""
		}
	}
	missing, err := s.logForums.MissingPermissions(ctx, record.GuildID)
	if err != nil {
		return "", nil, err.Error()
	}
	if len(missing) > 0 {
		return "", missing, ""
	}
	name := s.bundles[record.Locale][LogForumNameKey]
	if name == "" {
		return "", nil, fmt.Errorf("%w: %s", ErrMissingMessage, LogForumNameKey).Error()
	}
	channelID, err := s.logForums.CreateLogForum(ctx, record.GuildID, name)
	if err != nil {
		return "", nil, err.Error()
	}
	return channelID, nil, ""
}

func renameTagsForSync(ctx context.Context, forum TagForum, from TagNames, syncTags *SyncTags) error {
	current, err := forum.Tags(ctx)
	if err != nil {
		return fmt.Errorf("read forum tags: %w", err)
	}
	renames, err := PlanTagRenames(current, from, syncTags.names)
	if err != nil {
		return err
	}
	if len(renames) == 0 {
		return nil
	}
	if err := syncTags.plan(renamedTags(current, renames)).checkRoom(); err != nil {
		return fmt.Errorf("sync the forum tags: %w", err)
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
