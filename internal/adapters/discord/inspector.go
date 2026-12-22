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

var _ app.ForumInspector = (*ForumInspector)(nil)

type requiredPermission struct {
	name string
	bit  discord.Permissions
}

func requiredPermissions() []requiredPermission {
	return []requiredPermission{
		{"ViewChannel", discord.PermissionViewChannel},
		{"SendMessages", discord.PermissionSendMessages},
		{"SendMessagesInThreads", discord.PermissionSendMessagesInThreads},
		{"EmbedLinks", discord.PermissionEmbedLinks},
		{"ManageChannels", discord.PermissionManageChannels},
		{permissionManageThreads, discord.PermissionManageThreads},
	}
}

type ForumInspector struct {
	forumID  snowflake.ID
	botID    snowflake.ID
	channels rest.Channels
	guilds   rest.Guilds
	members  rest.Members
}

func NewForumInspector(
	forumID, botID snowflake.ID,
	channels rest.Channels,
	guilds rest.Guilds,
	members rest.Members,
) (*ForumInspector, error) {
	if channels == nil || guilds == nil || members == nil {
		return nil, errors.New("forum inspector needs a channels, a guilds and a members client")
	}
	return &ForumInspector{forumID: forumID, botID: botID, channels: channels, guilds: guilds, members: members}, nil
}

func (f *ForumInspector) MissingPermissions(ctx context.Context) ([]string, error) {
	granted, err := forumPermissions(ctx, f.forumID, f.botID, f.channels, f.guilds, f.members)
	if err != nil {
		return nil, err
	}
	var missing []string
	for _, required := range requiredPermissions() {
		if !granted.Has(required.bit) {
			missing = append(missing, required.name)
		}
	}
	return missing, nil
}

func forumPermissions(
	ctx context.Context,
	forumID, botID snowflake.ID,
	channels rest.Channels,
	guilds rest.Guilds,
	members rest.Members,
) (discord.Permissions, error) {
	forum, err := readForum(ctx, channels, forumID)
	if err != nil {
		return 0, err
	}
	roles, err := guilds.GetRoles(forum.GuildID(), rest.WithCtx(ctx))
	if err != nil {
		return 0, fmt.Errorf("read the roles of guild %s: %w", forum.GuildID(), err)
	}
	bot, err := members.GetMember(forum.GuildID(), botID, rest.WithCtx(ctx))
	if err != nil {
		return 0, fmt.Errorf("read the bot member of guild %s: %w", forum.GuildID(), err)
	}
	return permissionsIn(forum, botID, roles, bot.RoleIDs), nil
}

func guildPermissions(guildID snowflake.ID, roles []discord.Role, memberRoles []snowflake.ID) discord.Permissions {
	var granted discord.Permissions
	for _, role := range roles {
		if role.ID == guildID || slices.Contains(memberRoles, role.ID) {
			granted = granted.Add(role.Permissions)
		}
	}
	if granted.Has(discord.PermissionAdministrator) {
		return discord.PermissionsAll
	}
	return granted
}

func permissionsIn(forum discord.GuildForumChannel, botID snowflake.ID, roles []discord.Role, memberRoles []snowflake.ID) discord.Permissions {
	granted := guildPermissions(forum.GuildID(), roles, memberRoles)
	if granted == discord.PermissionsAll {
		return granted
	}
	overwrites := forum.PermissionOverwrites()
	granted = apply(granted, overwrites, discord.PermissionOverwriteTypeRole, forum.GuildID())
	var roleDeny, roleAllow discord.Permissions
	for _, overwrite := range overwrites {
		role, isRole := overwrite.(discord.RolePermissionOverwrite)
		if isRole && role.RoleID != forum.GuildID() && slices.Contains(memberRoles, role.RoleID) {
			roleDeny, roleAllow = roleDeny.Add(role.Deny), roleAllow.Add(role.Allow)
		}
	}
	granted = granted&^roleDeny | roleAllow
	return apply(granted, overwrites, discord.PermissionOverwriteTypeMember, botID)
}

func apply(granted discord.Permissions, overwrites discord.PermissionOverwrites, kind discord.PermissionOverwriteType, id snowflake.ID) discord.Permissions {
	overwrite, found := overwrites.Get(kind, id)
	if !found {
		return granted
	}
	switch o := overwrite.(type) {
	case discord.RolePermissionOverwrite:
		return granted&^o.Deny | o.Allow
	case discord.MemberPermissionOverwrite:
		return granted&^o.Deny | o.Allow
	}
	return granted
}
