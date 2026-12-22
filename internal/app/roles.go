package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
)

type RoleDeleter interface {
	DeleteRole(ctx context.Context, guildID, id string) error
}

type RoleCleanupStore interface {
	SetupReader
	ListRoles(ctx context.Context) ([]RoleRecord, error)
	DeleteRole(ctx context.Context, kind RoleKind, value string) error
}

func RoleKey(kind RoleKind, value string) string { return "role." + string(kind) + "." + value }

type CleanupRoles struct {
	store   RoleCleanupStore
	deleter RoleDeleter
	logger  *slog.Logger
}

func NewCleanupRoles(store RoleCleanupStore, deleter RoleDeleter, logger *slog.Logger) (*CleanupRoles, error) {
	switch {
	case store == nil:
		return nil, errors.New("cleanup roles needs a store")
	case deleter == nil:
		return nil, errors.New("cleanup roles needs a role deleter")
	}
	return &CleanupRoles{store: store, deleter: deleter, logger: logger}, nil
}

func (c *CleanupRoles) Run(ctx context.Context) error {
	setup, found, err := c.store.ReadSetup(ctx)
	if err != nil {
		return fmt.Errorf("read the setup record: %w", err)
	}
	if !found || setup.GuildID == "" {
		return nil
	}
	recorded, err := c.store.ListRoles(ctx)
	if err != nil {
		return fmt.Errorf("read the role records: %w", err)
	}
	if len(recorded) == 0 {
		return nil
	}
	deleted := 0
	var failures []error
	for _, role := range recorded {
		if err := c.deleter.DeleteRole(ctx, setup.GuildID, role.ID); err != nil {
			if c.logger != nil {
				c.logger.WarnContext(ctx, "cannot delete legacy notification role",
					"kind", role.Kind, "value", role.Value, "role_id", role.ID, "error", err)
			}
			failures = append(failures, fmt.Errorf("delete %s role %q (%s): %w", role.Kind, role.Value, role.ID, err))
			continue
		}
		if err := c.store.DeleteRole(ctx, role.Kind, role.Value); err != nil {
			if c.logger != nil {
				c.logger.WarnContext(ctx, "cannot drop legacy notification role record",
					"kind", role.Kind, "value", role.Value, "role_id", role.ID, "error", err)
			}
			failures = append(failures, fmt.Errorf("drop record for %s role %q: %w", role.Kind, role.Value, err))
			continue
		}
		deleted++
	}
	if deleted > 0 && c.logger != nil {
		c.logger.InfoContext(ctx, "deleted legacy notification roles", "count", deleted)
	}
	return errors.Join(failures...)
}
