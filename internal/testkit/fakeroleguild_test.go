package testkit_test

import (
	"errors"
	"slices"
	"testing"

	"vacant/internal/app"
	"vacant/internal/testkit"
)

func TestFakeRoleGuildCreatesRenamesAndDeletesRoles(t *testing.T) {
	guild := testkit.NewFakeRoleGuild()
	id, err := guild.CreateRole(t.Context(), "1", "first")
	if err != nil {
		t.Fatalf("CreateRole: %v", err)
	}
	if err := guild.RenameRole(t.Context(), "1", id, "second"); err != nil {
		t.Fatalf("RenameRole: %v", err)
	}
	if guild.NameOf(id) != "second" || guild.NameOf("0") != "" || !guild.Has(id) || guild.Total() != 1 {
		t.Fatalf("name %q, total %d; want second and 1", guild.NameOf(id), guild.Total())
	}
	if err := guild.RenameRole(t.Context(), "1", "0", "x"); err == nil {
		t.Fatal("RenameRole of an unknown role succeeded")
	}
	if err := guild.DeleteRole(t.Context(), "1", id); err != nil || guild.Has(id) {
		t.Fatalf("DeleteRole = %v, still there %v", err, guild.Has(id))
	}
	if !slices.Equal(guild.Created(), []string{"first"}) ||
		!slices.Equal(guild.Renamed(), []string{"second"}) ||
		!slices.Equal(guild.Deleted(), []string{id}) {
		t.Fatalf("calls = %v %v %v", guild.Created(), guild.Renamed(), guild.Deleted())
	}
}

func TestFakeRoleGuildReportsPositionsPermissionsAndLimits(t *testing.T) {
	guild := testkit.NewFakeRoleGuild()
	id := guild.Add("a", 2)
	guild.Raise(id, 7)
	guild.SetBotPosition(5)
	guild.SetMissing("ManageRoles")
	guild.LimitAt(1)

	roles, err := guild.Roles(t.Context(), "1")
	position, positionErr := guild.BotPosition(t.Context(), "1")
	missing, missingErr := guild.MissingPermissions(t.Context(), "1", "2")
	created, createErr := guild.CreateRole(t.Context(), "1", "b")

	if created != "" || err != nil || positionErr != nil || missingErr != nil {
		t.Fatalf("errors = %v %v %v", err, positionErr, missingErr)
	}
	if len(roles) != 1 || roles[0].Position != 7 || position != 5 || !slices.Equal(missing, []string{"ManageRoles"}) {
		t.Fatalf("roles %+v, position %d, missing %v", roles, position, missing)
	}
	if !errors.Is(createErr, app.ErrRoleLimit) {
		t.Fatalf("CreateRole = %v, want ErrRoleLimit", createErr)
	}
}

func TestFakeRoleGuildFailsEveryCallWhenToldTo(t *testing.T) {
	guild := testkit.NewFakeRoleGuild()
	guild.FailWith(errBoom)

	roles, rolesErr := guild.Roles(t.Context(), "1")
	position, positionErr := guild.BotPosition(t.Context(), "1")
	missing, missingErr := guild.MissingPermissions(t.Context(), "1", "2")
	created, createErr := guild.CreateRole(t.Context(), "1", "a")
	renameErr := guild.RenameRole(t.Context(), "1", "1", "a")
	deleteErr := guild.DeleteRole(t.Context(), "1", "1")

	if roles != nil || position != 1000 || missing != nil || created != "" {
		t.Fatalf("results = %v %d %v %q, want none", roles, position, missing, created)
	}
	for i, err := range []error{rolesErr, positionErr, missingErr, createErr, renameErr, deleteErr} {
		if !errors.Is(err, errBoom) {
			t.Errorf("call %d = %v, want errBoom", i, err)
		}
	}
}
