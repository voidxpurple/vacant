package discord

import (
	"context"
	"errors"
	"fmt"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"vacant/internal/app"
)

var ErrTagsNotApplied = errors.New("forum tags were not applied")

var _ app.TagForum = (*ForumTags)(nil)

type ForumTagChannels interface {
	GetChannel(channelID snowflake.ID, opts ...rest.RequestOpt) (discord.Channel, error)
	UpdateChannel(channelID snowflake.ID, update discord.ChannelUpdate, opts ...rest.RequestOpt) (discord.Channel, error)
}

type ForumTags struct {
	forumID  snowflake.ID
	channels ForumTagChannels
}

func NewForumTags(forumID snowflake.ID, channels ForumTagChannels) (*ForumTags, error) {
	if channels == nil {
		return nil, errors.New("forum tags need a channels client")
	}
	return &ForumTags{forumID: forumID, channels: channels}, nil
}

func (f *ForumTags) Tags(ctx context.Context) ([]string, error) {
	current, err := f.current(ctx)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(current))
	for i, tag := range current {
		names[i] = tag.Name
	}
	return names, nil
}

func (f *ForumTags) AddTags(ctx context.Context, names []string) error {
	current, err := f.current(ctx)
	if err != nil {
		return err
	}
	// why: Discord replaces the whole tag list, so the existing tags must be sent back with their ids
	updated := make([]discord.ChannelTag, 0, len(current)+len(names))
	updated = append(updated, current...)
	for _, name := range names {
		updated = append(updated, discord.ChannelTag{Name: name})
	}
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
	channel, err := f.channels.GetChannel(f.forumID, rest.WithCtx(ctx))
	if err != nil {
		return nil, fmt.Errorf("read forum %s: %w", f.forumID, err)
	}
	forum, ok := channel.(discord.GuildForumChannel)
	if !ok {
		return nil, fmt.Errorf("%w: channel %s is %T", ErrNotAForum, f.forumID, channel)
	}
	return forum.AvailableTags, nil
}
