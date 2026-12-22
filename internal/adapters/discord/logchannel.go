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

var _ app.LogChannelSetup = (*LogChannelSetup)(nil)

const logChannelBotAllowed = discord.PermissionViewChannel | discord.PermissionSendMessages

func logChannelPermissions() []requiredPermission {
	return []requiredPermission{
		{"ViewChannel", discord.PermissionViewChannel},
		{"SendMessages", discord.PermissionSendMessages},
		{"ManageChannels", discord.PermissionManageChannels},
	}
}

type LogChannelSetup struct {
	botID    snowflake.ID
	channels rest.Channels
	guilds   rest.Guilds
	members  rest.Members
}

func NewLogChannelSetup(
	botID snowflake.ID,
	channels rest.Channels,
	guilds rest.Guilds,
	members rest.Members,
) (*LogChannelSetup, error) {
	if channels == nil || guilds == nil || members == nil {
		return nil, errors.New("log channel setup needs a channels, a guilds and a members client")
	}
	return &LogChannelSetup{botID: botID, channels: channels, guilds: guilds, members: members}, nil
}

func (s *LogChannelSetup) ChannelExists(ctx context.Context, channelID string) (bool, error) {
	id, err := snowflake.Parse(channelID)
	if err != nil {
		return false, fmt.Errorf("log channel id %q: %w", channelID, err)
	}
	channel, err := s.channels.GetChannel(id, rest.WithCtx(ctx))
	if err != nil {
		if isUnknownChannel(err) {
			return false, nil
		}
		return false, discordError("read log channel", err)
	}
	return channel != nil, nil
}

func (s *LogChannelSetup) MissingPermissions(ctx context.Context, guildID string) ([]string, error) {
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
	for _, required := range logChannelPermissions() {
		if !granted.Has(required.bit) {
			missing = append(missing, required.name)
		}
	}
	return missing, nil
}

func (s *LogChannelSetup) CreateLogChannel(ctx context.Context, guildID, name string) (string, error) {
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
	channel, err := s.guilds.CreateGuildChannel(id, discord.GuildTextChannelCreate{
		Name: name,
		PermissionOverwrites: []discord.PermissionOverwrite{
			discord.RolePermissionOverwrite{
				RoleID: id,
				Deny:   discord.PermissionViewChannel,
			},
			discord.RolePermissionOverwrite{
				RoleID: botRoleID,
				Allow:  logChannelBotAllowed,
			},
		},
	}, rest.WithCtx(ctx))
	if err != nil {
		return "", discordError("create log channel", err)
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
		return &app.LogChannelRefusedError{Code: code, Message: restErr.Message}
	}
	return fmt.Errorf("%s: %w", action, err)
}
