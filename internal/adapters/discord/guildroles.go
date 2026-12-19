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

var _ app.RoleGuild = (*GuildRoles)(nil)

type GuildRoles struct {
	botID    snowflake.ID
	channels rest.Channels
	guilds   rest.Guilds
	members  rest.Members
}

func NewGuildRoles(botID snowflake.ID, channels rest.Channels, guilds rest.Guilds, members rest.Members) (*GuildRoles, error) {
	if channels == nil || guilds == nil || members == nil {
		return nil, errors.New("guild roles need a channels, a guilds and a members client")
	}
	return &GuildRoles{botID: botID, channels: channels, guilds: guilds, members: members}, nil
}

func (g *GuildRoles) MissingPermissions(ctx context.Context, guildID, forumID string) ([]string, error) {
	guild, err := snowflake.Parse(guildID)
	if err != nil {
		return nil, fmt.Errorf("guild id %q: %w", guildID, err)
	}
	forumSnowflake, err := snowflake.Parse(forumID)
	if err != nil {
		return nil, fmt.Errorf("forum id %q: %w", forumID, err)
	}
	forum, err := readForum(ctx, g.channels, forumSnowflake)
	if err != nil {
		return nil, err
	}
	roles, bot, err := g.readBot(ctx, guild)
	if err != nil {
		return nil, err
	}
	inspector := ForumInspector{forumID: forumSnowflake, botID: g.botID}
	inForum := inspector.permissionsIn(forum, roles, bot.RoleIDs)
	var missing []string
	if !guildPermissions(guild, roles, bot.RoleIDs).Has(discord.PermissionManageRoles) {
		missing = append(missing, "ManageRoles")
	}
	if !inForum.Has(discord.PermissionMentionEveryone) {
		missing = append(missing, "MentionEveryone")
	}
	return missing, nil
}

func (g *GuildRoles) readBot(ctx context.Context, guild snowflake.ID) ([]discord.Role, *discord.Member, error) {
	roles, err := g.guilds.GetRoles(guild, rest.WithCtx(ctx))
	if err != nil {
		return nil, nil, fmt.Errorf("read the roles of guild %s: %w", guild, err)
	}
	bot, err := g.members.GetMember(guild, g.botID, rest.WithCtx(ctx))
	if err != nil {
		return nil, nil, fmt.Errorf("read the bot member of guild %s: %w", guild, err)
	}
	return roles, bot, nil
}

func (g *GuildRoles) Roles(ctx context.Context, guildID string) ([]app.GuildRole, error) {
	guild, err := snowflake.Parse(guildID)
	if err != nil {
		return nil, fmt.Errorf("guild id %q: %w", guildID, err)
	}
	roles, err := g.guilds.GetRoles(guild, rest.WithCtx(ctx))
	if err != nil {
		return nil, fmt.Errorf("read the roles of guild %s: %w", guild, err)
	}
	listed := make([]app.GuildRole, len(roles))
	for i, role := range roles {
		listed[i] = app.GuildRole{ID: role.ID.String(), Name: role.Name, Position: role.Position}
	}
	return listed, nil
}

func (g *GuildRoles) BotPosition(ctx context.Context, guildID string) (int, error) {
	guild, err := snowflake.Parse(guildID)
	if err != nil {
		return 0, fmt.Errorf("guild id %q: %w", guildID, err)
	}
	roles, bot, err := g.readBot(ctx, guild)
	if err != nil {
		return 0, err
	}
	position := 0
	for _, role := range roles {
		if slices.Contains(bot.RoleIDs, role.ID) {
			position = max(position, role.Position)
		}
	}
	return position, nil
}

func (g *GuildRoles) CreateRole(ctx context.Context, guildID, name string) (string, error) {
	guild, err := snowflake.Parse(guildID)
	if err != nil {
		return "", fmt.Errorf("guild id %q: %w", guildID, err)
	}
	nothing := discord.PermissionsNone
	role, err := g.guilds.CreateRole(guild, discord.RoleCreate{Name: name, Permissions: &nothing}, rest.WithCtx(ctx))
	if err != nil {
		return "", roleError(fmt.Sprintf("create the role %q in guild %s", name, guild), err)
	}
	return role.ID.String(), nil
}

func (g *GuildRoles) RenameRole(ctx context.Context, guildID, id, name string) error {
	guild, role, err := parseGuildAndRole(guildID, id)
	if err != nil {
		return err
	}
	updated, err := g.guilds.UpdateRole(guild, role, discord.RoleUpdate{Name: &name}, rest.WithCtx(ctx))
	if err != nil {
		return roleError(fmt.Sprintf("rename role %s of guild %s", role, guild), err)
	}
	if updated == nil {
		return fmt.Errorf("rename role %s of guild %s: discord returned no role", role, guild)
	}
	return nil
}

func (g *GuildRoles) DeleteRole(ctx context.Context, guildID, id string) error {
	guild, role, err := parseGuildAndRole(guildID, id)
	if err != nil {
		return err
	}
	err = g.guilds.DeleteRole(guild, role, rest.WithCtx(ctx))
	var restErr *rest.Error
	if errors.As(err, &restErr) && restErr.Code == rest.JSONErrorCodeUnknownRole {
		return nil
	}
	if err != nil {
		return roleError(fmt.Sprintf("delete role %s of guild %s", role, guild), err)
	}
	return nil
}

func parseGuildAndRole(guildID, roleID string) (snowflake.ID, snowflake.ID, error) {
	guild, err := snowflake.Parse(guildID)
	if err != nil {
		return 0, 0, fmt.Errorf("guild id %q: %w", guildID, err)
	}
	role, err := snowflake.Parse(roleID)
	if err != nil {
		return 0, 0, fmt.Errorf("role id %q: %w", roleID, err)
	}
	return guild, role, nil
}

func roleError(action string, err error) error {
	var restErr *rest.Error
	if errors.As(err, &restErr) && restErr.Code == rest.JSONErrorCodeMaximumGuildRolesReached {
		return fmt.Errorf("%s: %w: %w", action, app.ErrRoleLimit, err)
	}
	return fmt.Errorf("%s: %w", action, err)
}

func (g *GuildRoles) AddMemberRole(ctx context.Context, guildID, userID, roleID string) error {
	guild, role, err := parseGuildAndRole(guildID, roleID)
	if err != nil {
		return err
	}
	user, err := snowflake.Parse(userID)
	if err != nil {
		return fmt.Errorf("user id %q: %w", userID, err)
	}
	if err := g.members.AddMemberRole(guild, user, role, rest.WithCtx(ctx)); err != nil {
		return fmt.Errorf("add role %s to member %s of guild %s: %w", role, user, guild, err)
	}
	return nil
}

func (g *GuildRoles) RemoveMemberRole(ctx context.Context, guildID, userID, roleID string) error {
	guild, role, err := parseGuildAndRole(guildID, roleID)
	if err != nil {
		return err
	}
	user, err := snowflake.Parse(userID)
	if err != nil {
		return fmt.Errorf("user id %q: %w", userID, err)
	}
	if err := g.members.RemoveMemberRole(guild, user, role, rest.WithCtx(ctx)); err != nil {
		return fmt.Errorf("remove role %s from member %s of guild %s: %w", role, user, guild, err)
	}
	return nil
}
