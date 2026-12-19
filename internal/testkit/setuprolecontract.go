package testkit

import (
	"context"
	"errors"
	"slices"
	"testing"

	"vacant/internal/app"
)

type SetupRoleHarness struct {
	Setup  app.SetupStore
	Roles  app.RoleStore
	Reopen func(tb testing.TB) SetupRoleHarness
}

func mustSetup(tb testing.TB, guildID, forumID, locale string) app.SetupRecord {
	tb.Helper()
	record, err := app.NewSetupRecord(guildID, forumID, locale)
	if err != nil {
		tb.Fatalf("NewSetupRecord: %v", err)
	}
	return record
}

func mustRole(tb testing.TB, kind app.RoleKind, value, id string) app.RoleRecord {
	tb.Helper()
	record, err := app.NewRoleRecord(kind, value, id)
	if err != nil {
		tb.Fatalf("NewRoleRecord: %v", err)
	}
	return record
}

func listRoles(tb testing.TB, roles app.RoleStore) []app.RoleRecord {
	tb.Helper()
	got, err := roles.ListRoles(context.Background())
	if err != nil {
		tb.Fatalf("ListRoles: %v", err)
	}
	return got
}

func assertRoles(tb testing.TB, roles app.RoleStore, want ...app.RoleRecord) {
	tb.Helper()
	got := listRoles(tb, roles)
	if len(got) != len(want) {
		tb.Fatalf("roles = %v, want %v", got, want)
	}
	for _, record := range want {
		if !slices.Contains(got, record) {
			tb.Fatalf("roles = %v, want %v", got, want)
		}
	}
}

func RunSetupRoleContract(t *testing.T, open func(tb testing.TB) SetupRoleHarness) {
	t.Helper()
	ctx := context.Background()

	t.Run("an empty database has no setup record", func(t *testing.T) {
		h := open(t)
		got, found, err := h.Setup.ReadSetup(ctx)
		mustNil(t, "ReadSetup", err)
		if found || got != (app.SetupRecord{}) {
			t.Fatalf("setup = %+v found %v in an empty database", got, found)
		}
	})

	t.Run("a written setup record is the same after a reopen", func(t *testing.T) {
		h := open(t)
		want := mustSetup(t, "guild-1", "forum-1", app.LocalePortuguese)
		mustNil(t, "WriteSetup", h.Setup.WriteSetup(ctx, want))
		got, found, err := h.Reopen(t).Setup.ReadSetup(ctx)
		mustNil(t, "ReadSetup", err)
		if !found || got != want {
			t.Fatalf("setup = %+v found %v, want %+v", got, found, want)
		}
	})

	t.Run("writing another setup record keeps one record with the new values", func(t *testing.T) {
		h := open(t)
		mustNil(t, "first WriteSetup", h.Setup.WriteSetup(ctx, mustSetup(t, "guild-1", "forum-1", app.LocaleEnglish)))
		want := mustSetup(t, "guild-2", "forum-2", app.LocalePortuguese)
		mustNil(t, "second WriteSetup", h.Setup.WriteSetup(ctx, want))
		got, found, err := h.Setup.ReadSetup(ctx)
		mustNil(t, "ReadSetup", err)
		if !found || got != want {
			t.Fatalf("setup = %+v found %v, want %+v", got, found, want)
		}
	})

	t.Run("an added role is listed with its kind, value and id after a reopen", func(t *testing.T) {
		h := open(t)
		backend := mustRole(t, app.RoleKindArea, "backend", "role-1")
		senior := mustRole(t, app.RoleKindLevel, "senior", "role-2")
		mustNil(t, "AddRole backend", h.Roles.AddRole(ctx, backend))
		mustNil(t, "AddRole senior", h.Roles.AddRole(ctx, senior))
		assertRoles(t, h.Roles, backend, senior)
		assertRoles(t, h.Reopen(t).Roles, backend, senior)
	})

	t.Run("an empty database lists no role", func(t *testing.T) {
		h := open(t)
		assertRoles(t, h.Roles)
	})

	t.Run("two records with the same kind and value are refused", func(t *testing.T) {
		h := open(t)
		first := mustRole(t, app.RoleKindArea, "backend", "role-1")
		mustNil(t, "AddRole", h.Roles.AddRole(ctx, first))
		err := h.Roles.AddRole(ctx, mustRole(t, app.RoleKindArea, "backend", "role-2"))
		if !errors.Is(err, app.ErrRoleRecordExists) {
			t.Fatalf("AddRole error = %v, want ErrRoleRecordExists", err)
		}
		assertRoles(t, h.Roles, first)
	})

	t.Run("two records with the same id are refused", func(t *testing.T) {
		h := open(t)
		first := mustRole(t, app.RoleKindArea, "backend", "role-1")
		mustNil(t, "AddRole", h.Roles.AddRole(ctx, first))
		err := h.Roles.AddRole(ctx, mustRole(t, app.RoleKindLevel, "senior", "role-1"))
		if !errors.Is(err, app.ErrRoleRecordExists) {
			t.Fatalf("AddRole error = %v, want ErrRoleRecordExists", err)
		}
		assertRoles(t, h.Roles, first)
	})

	t.Run("an area and a level with the same value text are two records", func(t *testing.T) {
		h := open(t)
		area := mustRole(t, app.RoleKindArea, "mobile", "role-1")
		level := mustRole(t, app.RoleKindLevel, "mid", "role-2")
		mustNil(t, "AddRole area", h.Roles.AddRole(ctx, area))
		mustNil(t, "AddRole level", h.Roles.AddRole(ctx, level))
		assertRoles(t, h.Roles, area, level)
	})

	t.Run("a deleted role is no longer listed and no other record changes", func(t *testing.T) {
		h := open(t)
		backend := mustRole(t, app.RoleKindArea, "backend", "role-1")
		senior := mustRole(t, app.RoleKindLevel, "senior", "role-2")
		mustNil(t, "AddRole backend", h.Roles.AddRole(ctx, backend))
		mustNil(t, "AddRole senior", h.Roles.AddRole(ctx, senior))
		mustNil(t, "DeleteRole", h.Roles.DeleteRole(ctx, app.RoleKindArea, "backend"))
		assertRoles(t, h.Roles, senior)
		assertRoles(t, h.Reopen(t).Roles, senior)
	})

	t.Run("deleting a role that is not recorded changes nothing", func(t *testing.T) {
		h := open(t)
		backend := mustRole(t, app.RoleKindArea, "backend", "role-1")
		mustNil(t, "AddRole", h.Roles.AddRole(ctx, backend))
		mustNil(t, "DeleteRole", h.Roles.DeleteRole(ctx, app.RoleKindLevel, "senior"))
		assertRoles(t, h.Roles, backend)
	})

	t.Run("a deleted role can be recorded again", func(t *testing.T) {
		h := open(t)
		mustNil(t, "AddRole", h.Roles.AddRole(ctx, mustRole(t, app.RoleKindArea, "backend", "role-1")))
		mustNil(t, "DeleteRole", h.Roles.DeleteRole(ctx, app.RoleKindArea, "backend"))
		again := mustRole(t, app.RoleKindArea, "backend", "role-9")
		mustNil(t, "AddRole again", h.Roles.AddRole(ctx, again))
		assertRoles(t, h.Roles, again)
	})

	t.Run("dropping the missing roles keeps only the ids Discord still has", func(t *testing.T) {
		h := open(t)
		backend := mustRole(t, app.RoleKindArea, "backend", "role-1")
		senior := mustRole(t, app.RoleKindLevel, "senior", "role-2")
		junior := mustRole(t, app.RoleKindLevel, "junior", "role-3")
		for _, record := range []app.RoleRecord{backend, senior, junior} {
			mustNil(t, "AddRole", h.Roles.AddRole(ctx, record))
		}
		mustNil(t, "DropMissingRoles", h.Roles.DropMissingRoles(ctx, []string{"role-1", "role-3", "role-7"}))
		assertRoles(t, h.Roles, backend, junior)
	})

	t.Run("dropping with no existing id empties the roles and keeps the setup", func(t *testing.T) {
		h := open(t)
		setup := mustSetup(t, "guild-1", "forum-1", app.LocaleEnglish)
		mustNil(t, "WriteSetup", h.Setup.WriteSetup(ctx, setup))
		mustNil(t, "AddRole", h.Roles.AddRole(ctx, mustRole(t, app.RoleKindArea, "backend", "role-1")))
		mustNil(t, "DropMissingRoles", h.Roles.DropMissingRoles(ctx, nil))
		assertRoles(t, h.Roles)
		got, found, err := h.Setup.ReadSetup(ctx)
		mustNil(t, "ReadSetup", err)
		if !found || got != setup {
			t.Fatalf("setup = %+v found %v, want %+v", got, found, setup)
		}
	})
}
