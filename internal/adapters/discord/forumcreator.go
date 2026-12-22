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

var _ app.ForumCreator = (*ForumCreator)(nil)

const everyoneDenied = discord.PermissionSendMessages | discord.PermissionSendMessagesInThreads

const botAllowed = discord.PermissionViewChannel |
	discord.PermissionSendMessages |
	discord.PermissionSendMessagesInThreads |
	discord.PermissionEmbedLinks |
	discord.PermissionManageChannels |
	discord.PermissionManageThreads

type ForumCreator struct {
	botID  snowflake.ID
	guilds rest.Guilds
}

func NewForumCreator(botID snowflake.ID, guilds rest.Guilds) (*ForumCreator, error) {
	if guilds == nil {
		return nil, errors.New("forum creator needs a guilds client")
	}
	return &ForumCreator{botID: botID, guilds: guilds}, nil
}

func (c *ForumCreator) CreateForum(ctx context.Context, guildID, name string) (string, error) {
	id, err := snowflake.Parse(guildID)
	if err != nil {
		return "", fmt.Errorf("guild id %q: %w", guildID, err)
	}
	roles, err := c.guilds.GetRoles(id, rest.WithCtx(ctx))
	if err != nil {
		return "", fmt.Errorf("read the roles of guild %s: %w", id, err)
	}
	botRoleID, found := findBotRole(roles, c.botID)
	if !found {
		return "", fmt.Errorf("guild %s has no role for bot %s", id, c.botID)
	}
	channel, err := c.guilds.CreateGuildChannel(id, discord.GuildForumChannelCreate{
		Name: name,
		PermissionOverwrites: []discord.PermissionOverwrite{
			discord.RolePermissionOverwrite{
				RoleID: id,
				Allow:  discord.PermissionViewChannel,
				Deny:   everyoneDenied,
			},
			discord.RolePermissionOverwrite{RoleID: botRoleID, Allow: botAllowed},
		},
	}, rest.WithCtx(ctx))
	if err != nil {
		return "", c.refusal(ctx, id, err)
	}
	return channel.ID().String(), nil
}

func findBotRole(roles []discord.Role, botID snowflake.ID) (snowflake.ID, bool) {
	index := slices.IndexFunc(roles, func(role discord.Role) bool {
		return role.Tags != nil && role.Tags.BotID != nil && *role.Tags.BotID == botID
	})
	if index < 0 {
		return 0, false
	}
	return roles[index].ID, true
}

func (c *ForumCreator) refusal(ctx context.Context, guildID snowflake.ID, err error) error {
	var restErr *rest.Error
	if !errors.As(err, &restErr) {
		return fmt.Errorf("create the forum in guild %s: %w", guildID, err)
	}
	guild, guildErr := c.guilds.GetGuild(guildID, false, rest.WithCtx(ctx))
	if guildErr != nil {
		return fmt.Errorf("read guild %s after a refusal (%w): %w", guildID, err, guildErr)
	}
	if !slices.Contains(guild.Features, discord.GuildFeatureCommunity) {
		return &app.ForumRefusedError{NotCommunity: true}
	}
	return &app.ForumRefusedError{Code: int(restErr.Code), Message: restErr.Message}
}
