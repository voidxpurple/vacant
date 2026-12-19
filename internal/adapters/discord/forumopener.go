package discord

import (
	"errors"
	"fmt"

	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"vacant/internal/app"
)

var _ app.ForumOpener = (*ForumOpener)(nil)

type ForumOpener struct {
	botID    snowflake.ID
	channels rest.Channels
	guilds   rest.Guilds
	members  rest.Members
}

func NewForumOpener(botID snowflake.ID, channels rest.Channels, guilds rest.Guilds, members rest.Members) (*ForumOpener, error) {
	if channels == nil || guilds == nil || members == nil {
		return nil, errors.New("forum opener needs a channels, a guilds and a members client")
	}
	return &ForumOpener{botID: botID, channels: channels, guilds: guilds, members: members}, nil
}

func (o *ForumOpener) OpenForum(forumID string) (app.ForumInspector, app.TagForum, error) {
	id, err := snowflake.Parse(forumID)
	if err != nil {
		return nil, nil, fmt.Errorf("forum id %q: %w", forumID, err)
	}
	inspector, err := NewForumInspector(id, o.botID, o.channels, o.guilds, o.members)
	if err != nil {
		return nil, nil, fmt.Errorf("forum inspector: %w", err)
	}
	tags, err := NewForumTags(id, o.channels)
	if err != nil {
		return nil, nil, fmt.Errorf("forum tags: %w", err)
	}
	return inspector, tags, nil
}
