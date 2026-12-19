package discord

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"vacant/internal/app"
)

var ErrTagsNotApplied = errors.New("forum tags were not applied")

var _ app.TagForum = (*ForumTags)(nil)

type ForumTags struct {
	forumID  snowflake.ID
	channels rest.Channels
}

func NewForumTags(forumID snowflake.ID, channels rest.Channels) (*ForumTags, error) {
	if channels == nil {
		return nil, errors.New("forum tags need a channels client")
	}
	return &ForumTags{forumID: forumID, channels: channels}, nil
}

func (f *ForumTags) Tags(ctx context.Context) ([]app.ForumTag, error) {
	current, err := f.current(ctx)
	if err != nil {
		return nil, err
	}
	tags := make([]app.ForumTag, len(current))
	for i, tag := range current {
		tags[i] = app.ForumTag{Name: tag.Name, HasEmoji: tag.EmojiID != nil || tag.EmojiName != nil}
		if tag.EmojiName != nil {
			tags[i].Emoji = *tag.EmojiName
		}
	}
	return tags, nil
}

func (f *ForumTags) AddTags(ctx context.Context, tags []app.ForumTag) error {
	current, err := f.current(ctx)
	if err != nil {
		return err
	}
	// why: Discord replaces the whole tag list, so the existing tags must be sent back with their ids
	updated := make([]discord.ChannelTag, 0, len(current)+len(tags))
	updated = append(updated, current...)
	for _, tag := range tags {
		added := discord.ChannelTag{Name: tag.Name}
		if tag.Emoji != "" {
			added.EmojiName = &tag.Emoji
		}
		updated = append(updated, added)
	}
	return f.replace(ctx, updated)
}

func (f *ForumTags) SetEmoji(ctx context.Context, tags []app.ForumTag) error {
	current, err := f.current(ctx)
	if err != nil {
		return err
	}
	updated := slices.Clone(current)
	changed := false
	for i := range updated {
		if updated[i].EmojiID != nil || updated[i].EmojiName != nil {
			continue
		}
		for _, tag := range tags {
			if tag.Name == updated[i].Name && tag.Emoji != "" {
				updated[i].EmojiName = &tag.Emoji
				changed = true
				break
			}
		}
	}
	if !changed {
		return nil
	}
	return f.replace(ctx, updated)
}

func (f *ForumTags) RenameTags(ctx context.Context, renames []app.TagRename) error {
	current, err := f.current(ctx)
	if err != nil {
		return err
	}
	updated := slices.Clone(current)
	changed := false
	for i := range updated {
		for _, rename := range renames {
			if rename.From == current[i].Name {
				updated[i].Name = rename.To
				changed = true
				break
			}
		}
	}
	if !changed {
		return nil
	}
	return f.replace(ctx, updated)
}

func (f *ForumTags) replace(ctx context.Context, updated []discord.ChannelTag) error {
	update := discord.GuildForumChannelUpdate{AvailableTags: &updated}
	after, err := f.channels.UpdateChannel(f.forumID, update, rest.WithCtx(ctx))
	if err != nil {
		return fmt.Errorf("update tags of forum %s: %w", f.forumID, err)
	}
	forum, ok := after.(discord.GuildForumChannel)
	if !ok || len(forum.AvailableTags) != len(updated) {
		return fmt.Errorf("%w: forum %s did not keep the %d tags sent", ErrTagsNotApplied, f.forumID, len(updated))
	}
	return nil
}

func (f *ForumTags) current(ctx context.Context) ([]discord.ChannelTag, error) {
	forum, err := readForum(ctx, f.channels, f.forumID)
	if err != nil {
		return nil, err
	}
	return forum.AvailableTags, nil
}
