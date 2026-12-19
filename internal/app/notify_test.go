package app_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"vacant/internal/app"
	"vacant/internal/testkit"
)

type fakeMemberRoles struct {
	added   []memberRoleCall
	removed []memberRoleCall
	err     error
}

type memberRoleCall struct {
	guildID string
	userID  string
	roleID  string
}

func (f *fakeMemberRoles) AddMemberRole(_ context.Context, guildID, userID, roleID string) error {
	if f.err != nil {
		return f.err
	}
	f.added = append(f.added, memberRoleCall{guildID: guildID, userID: userID, roleID: roleID})
	return nil
}

func (f *fakeMemberRoles) RemoveMemberRole(_ context.Context, guildID, userID, roleID string) error {
	if f.err != nil {
		return f.err
	}
	f.removed = append(f.removed, memberRoleCall{guildID: guildID, userID: userID, roleID: roleID})
	return nil
}

func notifyStore(t *testing.T) *testkit.FakeSetupRecords {
	t.Helper()
	store := testkit.NewFakeSetupRecords()
	record, err := app.NewSetupRecord("1", "1000", app.LocaleEnglish)
	if err != nil {
		t.Fatalf("NewSetupRecord: %v", err)
	}
	if err := store.WriteSetup(t.Context(), record); err != nil {
		t.Fatalf("WriteSetup: %v", err)
	}
	return store
}

func addRole(t *testing.T, store *testkit.FakeSetupRecords, kind app.RoleKind, value, id string) {
	t.Helper()
	record, err := app.NewRoleRecord(kind, value, id)
	if err != nil {
		t.Fatalf("NewRoleRecord: %v", err)
	}
	if err := store.AddRole(t.Context(), record); err != nil {
		t.Fatalf("AddRole: %v", err)
	}
}

func TestNotifyAddGivesTheRecordedRolesToTheMember(t *testing.T) {
	store := notifyStore(t)
	addRole(t, store, app.RoleKindArea, "backend", "r-backend")
	addRole(t, store, app.RoleKindLevel, "senior", "r-senior")
	members := &fakeMemberRoles{}
	notify := app.NewNotify(store, members)

	missing, err := notify.Run(t.Context(), app.NotifyRequest{
		GuildID: "1",
		UserID:  "u1",
		Action:  app.NotifyActionAdd,
		Area:    "backend",
		Level:   "senior",
	})

	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if missing {
		t.Fatal("missing = true, want false")
	}
	want := []memberRoleCall{{guildID: "1", userID: "u1", roleID: "r-backend"}, {guildID: "1", userID: "u1", roleID: "r-senior"}}
	if !slices.Equal(members.added, want) {
		t.Fatalf("added = %+v, want %+v", members.added, want)
	}
	if len(members.removed) != 0 {
		t.Fatalf("removed = %+v, want none", members.removed)
	}
}

func TestNotifyRemoveTakesTheRecordedRolesAway(t *testing.T) {
	store := notifyStore(t)
	addRole(t, store, app.RoleKindArea, "backend", "r-backend")
	addRole(t, store, app.RoleKindLevel, "senior", "r-senior")
	members := &fakeMemberRoles{}
	notify := app.NewNotify(store, members)

	missing, err := notify.Run(t.Context(), app.NotifyRequest{
		GuildID: "1",
		UserID:  "u1",
		Action:  app.NotifyActionRemove,
		Area:    "backend",
		Level:   "senior",
	})

	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if missing {
		t.Fatal("missing = true, want false")
	}
	want := []memberRoleCall{{guildID: "1", userID: "u1", roleID: "r-backend"}, {guildID: "1", userID: "u1", roleID: "r-senior"}}
	if !slices.Equal(members.removed, want) {
		t.Fatalf("removed = %+v, want %+v", members.removed, want)
	}
	if len(members.added) != 0 {
		t.Fatalf("added = %+v, want none", members.added)
	}
}

func TestNotifyReportsMissingWhenAChosenValueHasNoRecordedRole(t *testing.T) {
	store := notifyStore(t)
	addRole(t, store, app.RoleKindArea, "backend", "r-backend")
	members := &fakeMemberRoles{}
	notify := app.NewNotify(store, members)

	missing, err := notify.Run(t.Context(), app.NotifyRequest{
		GuildID: "1",
		UserID:  "u1",
		Action:  app.NotifyActionAdd,
		Area:    "backend",
		Level:   "senior",
	})

	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !missing {
		t.Fatal("missing = false, want true")
	}
	if len(members.added) != 0 || len(members.removed) != 0 {
		t.Fatalf("changed roles: added=%+v removed=%+v", members.added, members.removed)
	}
}

func TestNotifyReturnsAnErrorFromTheMemberPort(t *testing.T) {
	store := notifyStore(t)
	addRole(t, store, app.RoleKindArea, "backend", "r-backend")
	boom := errors.New("boom")
	members := &fakeMemberRoles{err: boom}
	notify := app.NewNotify(store, members)

	missing, err := notify.Run(t.Context(), app.NotifyRequest{
		GuildID: "1",
		UserID:  "u1",
		Action:  app.NotifyActionAdd,
		Area:    "backend",
	})

	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	if missing {
		t.Fatal("missing = true, want false")
	}
}
