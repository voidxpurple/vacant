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

var _ app.LogForumSetup = (*LogForumSetup)(nil)

const logForumBotAllowed = discord.PermissionViewChannel |
	discord.PermissionSendMessages |
	discord.PermissionSendMessagesInThreads

func logForumPermissions() []requiredPermission {
	return []requiredPermission{
		{"ViewChannel", discord.PermissionViewChannel},
		{"SendMessages", discord.PermissionSendMessages},
		{"SendMessagesInThreads", discord.PermissionSendMessagesInThreads},
		{"ManageChannels", discord.PermissionManageChannels},
	}
}

type LogForumSetup struct {
	botID    snowflake.ID
	channels rest.Channels
	guilds   rest.Guilds
	members  rest.Members
}

func NewLogForumSetup(
	botID snowflake.ID,
	channels rest.Channels,
	guilds rest.Guilds,
	members rest.Members,
) (*LogForumSetup, error) {
	if channels == nil || guilds == nil || members == nil {
		return nil, errors.New("log forum setup needs a channels, a guilds and a members client")
	}
	return &LogForumSetup{botID: botID, channels: channels, guilds: guilds, members: members}, nil
}

func (s *LogForumSetup) ForumExists(ctx context.Context, forumID string) (bool, error) {
	id, err := snowflake.Parse(forumID)
	if err != nil {
		return false, fmt.Errorf("log forum id %q: %w", forumID, err)
	}
	channel, err := s.channels.GetChannel(id, rest.WithCtx(ctx))
	if err != nil {
		if isUnknownChannel(err) {
			return false, nil
		}
		return false, discordError("read log forum", err)
	}
	return channel != nil, nil
}

func (s *LogForumSetup) MissingPermissions(ctx context.Context, guildID string) ([]string, error) {
	id, err := snowflake.Parse(guildID)
	if err != nil {
		return nil, fmt.Errorf("guild id %q: %w", guildID, err)
	}
	roles, err := s.guilds.GetRoles(id, rest.WithCtx(ctx))
	if err != nil {
		return nil, discordError("read guild roles", err)
	}
	bot, err := s.members.GetMember(id, s.botID, rest.WithCtx(ctx))
	if err != nil {
		return nil, discordError("read bot member", err)
	}
	granted := guildPermissions(id, roles, bot.RoleIDs)
	var missing []string
	for _, required := range logForumPermissions() {
		if !granted.Has(required.bit) {
			missing = append(missing, required.name)
		}
	}
	return missing, nil
}

func (s *LogForumSetup) CreateLogForum(ctx context.Context, guildID, name string) (string, error) {
	id, err := snowflake.Parse(guildID)
	if err != nil {
		return "", fmt.Errorf("guild id %q: %w", guildID, err)
	}
	roles, err := s.guilds.GetRoles(id, rest.WithCtx(ctx))
	if err != nil {
		return "", discordError("read guild roles", err)
	}
	botRoleID, found := findBotRole(roles, s.botID)
	if !found {
		return "", fmt.Errorf("guild %s has no role for bot %s", id, s.botID)
	}
	channel, err := s.guilds.CreateGuildChannel(id, discord.GuildForumChannelCreate{
		Name: name,
		PermissionOverwrites: []discord.PermissionOverwrite{
			discord.RolePermissionOverwrite{
				RoleID: id,
				Deny:   discord.PermissionViewChannel,
			},
			discord.RolePermissionOverwrite{
				RoleID: botRoleID,
				Allow:  logForumBotAllowed,
			},
		},
	}, rest.WithCtx(ctx))
	if err != nil {
		return "", discordError("create log forum", err)
	}
	return channel.ID().String(), nil
}

func discordError(action string, err error) error {
	var restErr *rest.Error
	if errors.As(err, &restErr) {
		code := int(restErr.Code)
		if code == 0 && restErr.Response != nil {
			code = restErr.Response.StatusCode
		}
		return &app.LogForumRefusedError{Code: code, Message: restErr.Message}
	}
	return fmt.Errorf("%s: %w", action, err)
}
