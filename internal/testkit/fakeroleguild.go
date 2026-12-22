package testkit

import (
	"context"
	"slices"
	"strconv"

	"vacant/internal/app"
)

var _ app.RoleDeleter = (*FakeRoleGuild)(nil)

type fakeGuildRole struct {
	id       string
	name     string
	position int
}

type FakeRoleGuild struct {
	roles   []fakeGuildRole
	nextID  int
	err     error
	deleted []string
}

func NewFakeRoleGuild() *FakeRoleGuild {
	return &FakeRoleGuild{nextID: 5000}
}

func (g *FakeRoleGuild) Add(name string, position int) string {
	g.nextID++
	id := strconv.Itoa(g.nextID)
	g.roles = append(g.roles, fakeGuildRole{id: id, name: name, position: position})
	return id
}

func (g *FakeRoleGuild) Remove(id string) {
	g.roles = slices.DeleteFunc(g.roles, func(role fakeGuildRole) bool { return role.id == id })
}

func (g *FakeRoleGuild) FailWith(err error) { g.err = err }

func (g *FakeRoleGuild) Has(id string) bool {
	return slices.ContainsFunc(g.roles, func(role fakeGuildRole) bool { return role.id == id })
}

func (g *FakeRoleGuild) Total() int { return len(g.roles) }

func (g *FakeRoleGuild) Deleted() []string { return slices.Clone(g.deleted) }

func (g *FakeRoleGuild) DeleteRole(_ context.Context, _, id string) error {
	if g.err != nil {
		return g.err
	}
	g.deleted = append(g.deleted, id)
	g.Remove(id)
	return nil
}
