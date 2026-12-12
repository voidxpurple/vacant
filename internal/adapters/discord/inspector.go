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
	}
}

type ForumPermissionClient interface {
	GetChannel(channelID snowflake.ID, opts ...rest.RequestOpt) (discord.Channel, error)
	GetRoles(guildID snowflake.ID, opts ...rest.RequestOpt) ([]discord.Role, error)
	GetMember(guildID snowflake.ID, userID snowflake.ID, opts ...rest.RequestOpt) (*discord.Member, error)
}

type ForumInspector struct {
	forumID snowflake.ID
	botID   snowflake.ID
	client  ForumPermissionClient
}

func NewForumInspector(forumID, botID snowflake.ID, client ForumPermissionClient) (*ForumInspector, error) {
	if client == nil {
		return nil, errors.New("forum inspector needs a client")
	}
	return &ForumInspector{forumID: forumID, botID: botID, client: client}, nil
}

func (f *ForumInspector) MissingPermissions(ctx context.Context) ([]string, error) {
	channel, err := f.client.GetChannel(f.forumID, rest.WithCtx(ctx))
	if err != nil {
		return nil, fmt.Errorf("read forum %s: %w", f.forumID, err)
	}
	forum, ok := channel.(discord.GuildForumChannel)
	if !ok {
		return nil, fmt.Errorf("%w: channel %s is %T", ErrNotAForum, f.forumID, channel)
	}
	roles, err := f.client.GetRoles(forum.GuildID(), rest.WithCtx(ctx))
	if err != nil {
		return nil, fmt.Errorf("read the roles of guild %s: %w", forum.GuildID(), err)
	}
	bot, err := f.client.GetMember(forum.GuildID(), f.botID, rest.WithCtx(ctx))
	if err != nil {
		return nil, fmt.Errorf("read the bot member of guild %s: %w", forum.GuildID(), err)
	}
	granted := f.permissionsIn(forum, roles, bot.RoleIDs)
	var missing []string
	for _, required := range requiredPermissions() {
		if !granted.Has(required.bit) {
			missing = append(missing, required.name)
		}
	}
	return missing, nil
}

func (f *ForumInspector) permissionsIn(forum discord.GuildForumChannel, roles []discord.Role, memberRoles []snowflake.ID) discord.Permissions {
	var granted discord.Permissions
	for _, role := range roles {
		if role.ID == forum.GuildID() || slices.Contains(memberRoles, role.ID) {
			granted = granted.Add(role.Permissions)
		}
	}
	if granted.Has(discord.PermissionAdministrator) {
		return discord.PermissionsAll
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
	return apply(granted, overwrites, discord.PermissionOverwriteTypeMember, f.botID)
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
