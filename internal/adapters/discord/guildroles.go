package discord

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"vacant/internal/app"
)

var _ app.RoleDeleter = (*GuildRoles)(nil)

type GuildRoles struct {
	guilds rest.Guilds
	retry  RetryPolicy
	wait   Wait
}

func NewGuildRoles(guilds rest.Guilds, retry RetryPolicy, wait Wait) (*GuildRoles, error) {
	switch {
	case guilds == nil:
		return nil, errors.New("guild roles need a guilds client")
	case wait == nil:
		return nil, errors.New("guild roles need a wait function")
	case retry.MaxAttempts < 1:
		return nil, fmt.Errorf("guild roles need at least 1 attempt, got %d", retry.MaxAttempts)
	case retry.Backoff <= 0:
		return nil, fmt.Errorf("guild roles need a positive backoff, got %s", retry.Backoff)
	}
	return &GuildRoles{guilds: guilds, retry: retry, wait: wait}, nil
}

func (g *GuildRoles) DeleteRole(ctx context.Context, guildID, id string) error {
	guild, role, err := parseGuildAndRole(guildID, id)
	if err != nil {
		return err
	}
	err = retryOnRateLimit(ctx, g.retry, g.wait, func() error {
		return g.guilds.DeleteRole(guild, role, rest.WithCtx(ctx))
	})
	var restErr *rest.Error
	if statusOf(err) == http.StatusNotFound || (errors.As(err, &restErr) && restErr.Code == rest.JSONErrorCodeUnknownRole) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("delete role %s of guild %s: %w", role, guild, err)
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
