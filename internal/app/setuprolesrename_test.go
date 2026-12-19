package app_test

import (
	"errors"
	"slices"
	"testing"

	"vacant/internal/app"
	"vacant/internal/testkit"
)

type renameRolesHarness struct {
	*setupHarness
	roles *testkit.FakeRoleGuild
}

func newRenameRolesHarness(t *testing.T, english app.Messages) *renameRolesHarness {
	t.Helper()
	h := newSetupHarness(t)
	roles := testkit.NewFakeRoleGuild()
	bundles := map[string]app.Messages{app.LocaleEnglish: english, app.LocalePortuguese: roleBundle("pt-")}
	renamer, err := app.NewRolesRename(h.store, roles, bundles)
	if err != nil {
		t.Fatalf("NewRolesRename: %v", err)
	}
	tagBundles := map[string]app.Messages{
		app.LocaleEnglish:    testkit.TagMessages(),
		app.LocalePortuguese: testkit.PrefixedTagMessages("pt-"),
	}
	for locale, messages := range tagBundles {
		messages[app.ForumNameKey] = "forum"
		for key, value := range bundles[locale] {
			messages[key] = value
		}
	}
	h.setup, err = app.NewSetupForum(h.store, h.opener, h.creator, tagBundles, testkit.TagEmoji(t), app.WithRolesRename(renamer))
	if err != nil {
		t.Fatalf("NewSetupForum: %v", err)
	}
	h.mustRun(t, app.SetupRequest{GuildID: guildOne, ForumID: forumOne, Locale: app.LocalePortuguese})
	return &renameRolesHarness{setupHarness: h, roles: roles}
}

func (h *renameRolesHarness) addRole(t *testing.T, kind app.RoleKind, value string) string {
	t.Helper()
	id := h.roles.Add("pt-"+value, 1)
	record, err := app.NewRoleRecord(kind, value, id)
	if err != nil {
		t.Fatalf("NewRoleRecord: %v", err)
	}
	if err := h.store.AddRole(t.Context(), record); err != nil {
		t.Fatalf("AddRole: %v", err)
	}
	return id
}

func (h *renameRolesHarness) toEnglish() app.SetupRequest {
	return app.SetupRequest{GuildID: guildOne, Locale: app.LocaleEnglish}
}

func TestSetupForumRenamesTheRecordedRolesOnAChangeOfLocale(t *testing.T) {
	h := newRenameRolesHarness(t, roleBundle("en-"))
	backend := h.addRole(t, app.RoleKindArea, "backend")
	senior := h.addRole(t, app.RoleKindLevel, "senior")

	h.mustRun(t, h.toEnglish())

	if h.roles.NameOf(backend) != "en-backend" || h.roles.NameOf(senior) != "en-senior" {
		t.Fatalf("names = %q, %q; want the en names", h.roles.NameOf(backend), h.roles.NameOf(senior))
	}
	records, err := h.store.ListRoles(t.Context())
	if err != nil {
		t.Fatalf("ListRoles: %v", err)
	}
	if len(records) != 2 || records[0].ID != backend || records[1].ID != senior {
		t.Fatalf("records = %+v, want the same two ids", records)
	}
	if len(h.roles.Created()) != 0 || len(h.roles.Deleted()) != 0 {
		t.Fatalf("created %v, deleted %v; want none", h.roles.Created(), h.roles.Deleted())
	}
}

func TestSetupForumDoesNotRenameTheRolesWhenTheLocaleStays(t *testing.T) {
	h := newRenameRolesHarness(t, roleBundle("en-"))
	h.addRole(t, app.RoleKindArea, "backend")

	h.mustRun(t, app.SetupRequest{GuildID: guildOne, Locale: app.LocalePortuguese})

	if len(h.roles.Renamed()) != 0 {
		t.Fatalf("renamed = %v, want none", h.roles.Renamed())
	}
}

func TestSetupForumDropsARecordedRoleThatDiscordNoLongerHasAndRenamesTheOthers(t *testing.T) {
	h := newRenameRolesHarness(t, roleBundle("en-"))
	gone := h.addRole(t, app.RoleKindArea, "backend")
	kept := h.addRole(t, app.RoleKindLevel, "senior")
	h.roles.Remove(gone)

	h.mustRun(t, h.toEnglish())

	records, err := h.store.ListRoles(t.Context())
	if err != nil {
		t.Fatalf("ListRoles: %v", err)
	}
	if len(records) != 1 || records[0].ID != kept {
		t.Fatalf("records = %+v, want only the role that still exists", records)
	}
	if h.roles.NameOf(kept) != "en-senior" {
		t.Fatalf("name = %q, want en-senior", h.roles.NameOf(kept))
	}
	if h.recorded(t).Locale != app.LocaleEnglish {
		t.Fatal("the locale was not recorded")
	}
}

func TestSetupForumFailsBeforeChangingAnythingWhenTwoRolesWouldShareAName(t *testing.T) {
	english := roleBundle("en-")
	english[app.RoleKey(app.RoleKindArea, "backend")] = "same"
	english[app.RoleKey(app.RoleKindLevel, "senior")] = "same"
	h := newRenameRolesHarness(t, english)
	backend := h.addRole(t, app.RoleKindArea, "backend")
	senior := h.addRole(t, app.RoleKindLevel, "senior")
	tags := h.forum.TagNames()

	err := h.fails(t, h.toEnglish())

	var collision *app.RoleNameCollisionError
	if !errors.As(err, &collision) || !slices.Equal(collision.Names, []string{"same"}) {
		t.Fatalf("err = %v, want a collision naming same", err)
	}
	if h.roles.NameOf(backend) != "pt-backend" || h.roles.NameOf(senior) != "pt-senior" || len(h.roles.Renamed()) != 0 {
		t.Fatal("a role was renamed after the collision")
	}
	if !slices.Equal(h.forum.TagNames(), tags) || h.recorded(t).Locale != app.LocalePortuguese {
		t.Fatal("the tags or the record changed after the collision")
	}
}

func TestNewRolesRenameNeedsTheRoleNamesOfEachLocale(t *testing.T) {
	bundles := map[string]app.Messages{app.LocaleEnglish: {}}

	renamer, err := app.NewRolesRename(testkit.NewFakeSetupRecords(), testkit.NewFakeRoleGuild(), bundles)

	if !errors.Is(err, app.ErrMissingMessage) || renamer != nil {
		t.Fatalf("NewRolesRename = %v, %v; want ErrMissingMessage", renamer, err)
	}
}
