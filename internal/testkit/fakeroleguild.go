package testkit

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"vacant/internal/app"
)

var _ app.RoleGuild = (*FakeRoleGuild)(nil)

type FakeRoleGuild struct {
	roles       []app.GuildRole
	botPosition int
	missing     []string
	limit       int
	nextID      int
	err         error

	created []string
	renamed []string
	deleted []string
}

func NewFakeRoleGuild() *FakeRoleGuild {
	return &FakeRoleGuild{botPosition: 1000, nextID: 5000}
}

func (g *FakeRoleGuild) Add(name string, position int) string {
	g.nextID++
	id := strconv.Itoa(g.nextID)
	g.roles = append(g.roles, app.GuildRole{ID: id, Name: name, Position: position})
	return id
}

func (g *FakeRoleGuild) Remove(id string) {
	g.roles = slices.DeleteFunc(g.roles, func(role app.GuildRole) bool { return role.ID == id })
}

func (g *FakeRoleGuild) Raise(id string, position int) {
	for i := range g.roles {
		if g.roles[i].ID == id {
			g.roles[i].Position = position
		}
	}
}

func (g *FakeRoleGuild) SetBotPosition(position int) { g.botPosition = position }

func (g *FakeRoleGuild) SetMissing(permissions ...string) { g.missing = permissions }

func (g *FakeRoleGuild) LimitAt(total int) { g.limit = total }

func (g *FakeRoleGuild) FailWith(err error) { g.err = err }

func (g *FakeRoleGuild) Has(id string) bool {
	return slices.ContainsFunc(g.roles, func(role app.GuildRole) bool { return role.ID == id })
}

func (g *FakeRoleGuild) NameOf(id string) string {
	for _, role := range g.roles {
		if role.ID == id {
			return role.Name
		}
	}
	return ""
}

func (g *FakeRoleGuild) Total() int { return len(g.roles) }

func (g *FakeRoleGuild) Created() []string { return slices.Clone(g.created) }

func (g *FakeRoleGuild) Renamed() []string { return slices.Clone(g.renamed) }

func (g *FakeRoleGuild) Deleted() []string { return slices.Clone(g.deleted) }

func (g *FakeRoleGuild) MissingPermissions(_ context.Context, _, _ string) ([]string, error) {
	return slices.Clone(g.missing), g.err
}

func (g *FakeRoleGuild) Roles(_ context.Context, _ string) ([]app.GuildRole, error) {
	if g.err != nil {
		return nil, g.err
	}
	return slices.Clone(g.roles), nil
}

func (g *FakeRoleGuild) BotPosition(_ context.Context, _ string) (int, error) {
	return g.botPosition, g.err
}

func (g *FakeRoleGuild) CreateRole(_ context.Context, _, name string) (string, error) {
	if g.err != nil {
		return "", g.err
	}
	if g.limit > 0 && len(g.roles) >= g.limit {
		return "", fmt.Errorf("fake role guild: %w", app.ErrRoleLimit)
	}
	g.created = append(g.created, name)
	return g.Add(name, 1), nil
}

func (g *FakeRoleGuild) RenameRole(_ context.Context, _, id, name string) error {
	if g.err != nil {
		return g.err
	}
	for i := range g.roles {
		if g.roles[i].ID == id {
			g.roles[i].Name = name
			g.renamed = append(g.renamed, name)
			return nil
		}
	}
	return fmt.Errorf("fake role guild: no role %q", id)
}

func (g *FakeRoleGuild) DeleteRole(_ context.Context, _, id string) error {
	if g.err != nil {
		return g.err
	}
	g.deleted = append(g.deleted, id)
	g.Remove(id)
	return nil
}
