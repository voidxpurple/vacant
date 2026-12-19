package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

var ErrRoleNameCollision = errors.New("notification roles would get the same name")

type RoleNameCollisionError struct {
	Names []string
}

func (e *RoleNameCollisionError) Error() string {
	return fmt.Sprintf("%v: %s", ErrRoleNameCollision, strings.Join(e.Names, ", "))
}

func (e *RoleNameCollisionError) Unwrap() error { return ErrRoleNameCollision }

type roleRename struct {
	id   string
	name string
}

type RolesRenamePlan struct {
	renames []roleRename
	ids     []string
	missing bool
}

type RolesRename struct {
	store   RoleStore
	guild   RoleGuild
	bundles map[string]Messages
}

func NewRolesRename(store RoleStore, guild RoleGuild, bundles map[string]Messages) (*RolesRename, error) {
	for locale, messages := range bundles {
		for _, slot := range roleSlots() {
			if key := RoleKey(slot.kind, slot.value); strings.TrimSpace(messages[key]) == "" {
				return nil, fmt.Errorf("role names of locale %q: %w: %s", locale, ErrMissingMessage, key)
			}
		}
	}
	return &RolesRename{store: store, guild: guild, bundles: bundles}, nil
}

func (r *RolesRename) Plan(ctx context.Context, guildID, locale string) (RolesRenamePlan, error) {
	messages, ok := r.bundles[locale]
	if !ok {
		return RolesRenamePlan{}, fmt.Errorf("%w: no role names for locale %q", ErrInvalidSetupRecord, locale)
	}
	recorded, err := r.store.ListRoles(ctx)
	if err != nil {
		return RolesRenamePlan{}, fmt.Errorf("read the role records: %w", err)
	}
	existing, err := r.guild.Roles(ctx, guildID)
	if err != nil {
		return RolesRenamePlan{}, fmt.Errorf("read the roles of the guild: %w", err)
	}
	plan := RolesRenamePlan{ids: make([]string, len(existing))}
	for i, role := range existing {
		plan.ids[i] = role.ID
	}
	var names []string
	for _, record := range recorded {
		index := slices.IndexFunc(existing, func(role GuildRole) bool { return role.ID == record.ID })
		if index < 0 {
			plan.missing = true
			continue
		}
		name := messages[RoleKey(record.Kind, record.Value)]
		names = append(names, name)
		if existing[index].Name != name {
			plan.renames = append(plan.renames, roleRename{id: record.ID, name: name})
		}
	}
	if repeated := duplicates(names); len(repeated) > 0 {
		return RolesRenamePlan{}, &RoleNameCollisionError{Names: repeated}
	}
	return plan, nil
}

func (r *RolesRename) Apply(ctx context.Context, guildID string, plan RolesRenamePlan) error {
	if plan.missing {
		if err := r.store.DropMissingRoles(ctx, plan.ids); err != nil {
			return fmt.Errorf("drop the records of deleted roles: %w", err)
		}
	}
	for _, rename := range plan.renames {
		if err := r.guild.RenameRole(ctx, guildID, rename.id, rename.name); err != nil {
			return fmt.Errorf("rename role %s: %w", rename.id, err)
		}
	}
	return nil
}
