package discord

import (
	"context"
	"fmt"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"
)

func readForum(ctx context.Context, channels rest.Channels, forumID snowflake.ID) (discord.GuildForumChannel, error) {
	channel, err := channels.GetChannel(forumID, rest.WithCtx(ctx))
	if err != nil {
		return discord.GuildForumChannel{}, fmt.Errorf("read forum %s: %w", forumID, err)
	}
	forum, ok := channel.(discord.GuildForumChannel)
	if !ok {
		return discord.GuildForumChannel{}, fmt.Errorf("%w: channel %s is %T", ErrNotAForum, forumID, channel)
	}
	return forum, nil
}
