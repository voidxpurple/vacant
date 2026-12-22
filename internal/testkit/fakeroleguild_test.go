package testkit_test

import (
	"errors"
	"slices"
	"testing"

	"vacant/internal/testkit"
)

func TestFakeRoleGuildAddsAndDeletesRoles(t *testing.T) {
	guild := testkit.NewFakeRoleGuild()
	id := guild.Add("first", 1)
	if !guild.Has(id) || guild.Total() != 1 {
		t.Fatalf("has=%v total=%d, want true and 1", guild.Has(id), guild.Total())
	}
	if err := guild.DeleteRole(t.Context(), "1", id); err != nil || guild.Has(id) || guild.Total() != 0 {
		t.Fatalf("DeleteRole = %v, has=%v total=%d", err, guild.Has(id), guild.Total())
	}
	if !slices.Equal(guild.Deleted(), []string{id}) {
		t.Fatalf("deleted = %v, want [%s]", guild.Deleted(), id)
	}
}

func TestFakeRoleGuildFailsWhenToldTo(t *testing.T) {
	guild := testkit.NewFakeRoleGuild()
	guild.FailWith(errBoom)

	if err := guild.DeleteRole(t.Context(), "1", "1"); !errors.Is(err, errBoom) {
		t.Fatalf("DeleteRole = %v, want errBoom", err)
	}
}
