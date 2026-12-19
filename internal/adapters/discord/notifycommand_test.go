package discord_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	adapter "vacant/internal/adapters/discord"
	"vacant/internal/app"
	"vacant/internal/domain"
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

func addNotifyRole(t *testing.T, store *testkit.FakeSetupRecords, kind app.RoleKind, value, id string) {
	t.Helper()
	record, err := app.NewRoleRecord(kind, value, id)
	if err != nil {
		t.Fatalf("NewRoleRecord: %v", err)
	}
	if err := store.AddRole(t.Context(), record); err != nil {
		t.Fatalf("AddRole: %v", err)
	}
}

func TestNotifyCommandDeclaresAddAndRemoveWithNoPermissionAndChoices(t *testing.T) {
	store := notifyStore(t)
	command := adapter.NewNotifyCommands(app.NewNotify(store, &fakeMemberRoles{}))

	if len(command) != 2 {
		t.Fatalf("len = %d, want 2", len(command))
	}
	names := []string{command[0].Name, command[1].Name}
	if !slices.Equal(names, []string{adapter.NotifyAddName, adapter.NotifyRemoveName}) {
		t.Fatalf("names = %v, want add/remove", names)
	}
	for _, sub := range command {
		if sub.Root != adapter.NotifyRoot {
			t.Fatalf("root = %q, want %q", sub.Root, adapter.NotifyRoot)
		}
		if !sub.Public {
			t.Fatalf("%s should be public", sub.Name)
		}
		if len(sub.Options) != 2 {
			t.Fatalf("%s options = %d, want 2", sub.Name, len(sub.Options))
		}
		if sub.Options[0].Name != adapter.NotifyOptionArea || sub.Options[1].Name != adapter.NotifyOptionLevel {
			t.Fatalf("%s options = %+v", sub.Name, sub.Options)
		}
		areas := sub.Options[0].Choices
		levels := sub.Options[1].Choices
		if len(areas) != len(domain.Areas()) || len(levels) != len(domain.Levels()) {
			t.Fatalf("%s choices areas=%d levels=%d", sub.Name, len(areas), len(levels))
		}
		if areas[0] != string(domain.AreaBackend) || levels[0] != string(domain.LevelIntern) {
			t.Fatalf("%s first choices = %q %q", sub.Name, areas[0], levels[0])
		}
		if !slices.Contains(areas, string(domain.AreaFullstack)) || !slices.Contains(levels, string(domain.LevelSpecialist)) {
			t.Fatalf("%s missing catalog values", sub.Name)
		}
	}
}

func TestNotifyCommandAddGivesTheRecordedRoleAndRepliesDone(t *testing.T) {
	store := notifyStore(t)
	addNotifyRole(t, store, app.RoleKindArea, "backend", "r-backend")
	members := &fakeMemberRoles{}
	command := adapter.NewNotifyCommands(app.NewNotify(store, members))[0]

	reply, err := command.Handler(context.Background(), adapter.Call{
		GuildID: "1", UserID: "u1", Subcommand: "add", Options: map[string]string{"area": "backend"},
	})

	if err != nil {
		t.Fatalf("Handler: %v", err)
	}
	if reply.Key != adapter.MessageNotifyDone {
		t.Fatalf("key = %q, want %q", reply.Key, adapter.MessageNotifyDone)
	}
	want := []memberRoleCall{{guildID: "1", userID: "u1", roleID: "r-backend"}}
	if !slices.Equal(members.added, want) {
		t.Fatalf("added = %+v, want %+v", members.added, want)
	}
}

func TestNotifyCommandRemoveTakesTheRecordedRoleAway(t *testing.T) {
	store := notifyStore(t)
	addNotifyRole(t, store, app.RoleKindLevel, "senior", "r-senior")
	members := &fakeMemberRoles{}
	command := adapter.NewNotifyCommands(app.NewNotify(store, members))[1]

	reply, err := command.Handler(context.Background(), adapter.Call{
		GuildID: "1", UserID: "u1", Subcommand: "remove", Options: map[string]string{"level": "senior"},
	})

	if err != nil {
		t.Fatalf("Handler: %v", err)
	}
	if reply.Key != adapter.MessageNotifyDone {
		t.Fatalf("key = %q, want %q", reply.Key, adapter.MessageNotifyDone)
	}
	want := []memberRoleCall{{guildID: "1", userID: "u1", roleID: "r-senior"}}
	if !slices.Equal(members.removed, want) {
		t.Fatalf("removed = %+v, want %+v", members.removed, want)
	}
}

func TestNotifyCommandRepliesMissingWhenARoleIsNotRecorded(t *testing.T) {
	store := notifyStore(t)
	members := &fakeMemberRoles{}
	command := adapter.NewNotifyCommands(app.NewNotify(store, members))[0]

	reply, err := command.Handler(context.Background(), adapter.Call{
		GuildID: "1", UserID: "u1", Subcommand: "add", Options: map[string]string{"area": "backend"},
	})

	if err != nil {
		t.Fatalf("Handler: %v", err)
	}
	if reply.Key != adapter.MessageNotifyMissing {
		t.Fatalf("key = %q, want %q", reply.Key, adapter.MessageNotifyMissing)
	}
	if len(members.added) != 0 || len(members.removed) != 0 {
		t.Fatalf("changed roles: added=%+v removed=%+v", members.added, members.removed)
	}
}

func TestNotifyCommandReturnsHandlerError(t *testing.T) {
	store := notifyStore(t)
	addNotifyRole(t, store, app.RoleKindArea, "backend", "r-backend")
	boom := errors.New("boom")
	members := &fakeMemberRoles{err: boom}
	command := adapter.NewNotifyCommands(app.NewNotify(store, members))[0]

	reply, err := command.Handler(context.Background(), adapter.Call{
		GuildID: "1", UserID: "u1", Subcommand: "add", Options: map[string]string{"area": "backend"},
	})

	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	if reply.Key != "" {
		t.Fatalf("reply = %+v, want none", reply)
	}
}

func TestNotifyCommandRejectsWhenNoOptionGiven(t *testing.T) {
	store := notifyStore(t)
	command := adapter.NewNotifyCommands(app.NewNotify(store, &fakeMemberRoles{}))[0]

	reply, err := command.Handler(context.Background(), adapter.Call{
		GuildID: "1", UserID: "u1", Subcommand: "add", Options: map[string]string{},
	})

	if err == nil {
		t.Fatal("err = nil, want an error")
	}
	if reply.Key != "" {
		t.Fatalf("reply = %+v, want none", reply)
	}
}

func TestNotifyCommandsAreRegisteredWithoutDefaultMemberPermissions(t *testing.T) {
	recorder := &discordRecorder{t: t}
	srv := testkit.NewServer(t, recorder)
	bundles := bundles(t)
	store := notifyStore(t)
	addNotifyRole(t, store, app.RoleKindArea, "backend", "r-backend")
	commands, err := adapter.NewCommands(applicationID, app.LocaleEnglish, bundles, clientFor(srv.URL), clientFor(srv.URL), adapter.NewNotifyCommands(app.NewNotify(store, &fakeMemberRoles{}))...)
	if err != nil {
		t.Fatalf("NewCommands: %v", err)
	}
	if err := commands.Register(context.Background(), app.LocaleEnglish, "1"); err != nil {
		t.Fatalf("Register: %v", err)
	}

	var notifyRoot map[string]any
	for _, cmd := range recorder.guildRegistered() {
		if cmd["name"] == "notify" {
			notifyRoot = cmd
			break
		}
	}
	if notifyRoot == nil {
		t.Fatalf("no notify root in %v", recorder.guildRegistered())
	}
	if _, ok := notifyRoot["default_member_permissions"]; ok {
		t.Fatalf("default_member_permissions = %v, want absent", notifyRoot["default_member_permissions"])
	}
}

func TestNotifyInOtherLocaleAnswersUnknown(t *testing.T) {
	recorder := &discordRecorder{t: t}
	srv := testkit.NewServer(t, recorder)
	bundles := bundles(t)
	store := notifyStore(t)
	addNotifyRole(t, store, app.RoleKindArea, "backend", "r-backend")
	commands, err := adapter.NewCommands(applicationID, app.LocaleEnglish, bundles, clientFor(srv.URL), clientFor(srv.URL), adapter.NewNotifyCommands(app.NewNotify(store, &fakeMemberRoles{}))...)
	if err != nil {
		t.Fatalf("NewCommands: %v", err)
	}
	if err := commands.Register(context.Background(), app.LocaleEnglish, "1"); err != nil {
		t.Fatalf("Register: %v", err)
	}

	err = commands.Handle(context.Background(), adapter.Call{
		InteractionID: interactionID,
		Token:         interactionTok,
		Root:          "notificar",
		Subcommand:    "adicionar",
		GuildID:       "1",
		UserID:        "42",
		Options:       map[string]string{"area": "backend"},
	})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if got := recorder.replyText(t); got != bundles[app.LocaleEnglish][adapter.MessageUnknown] {
		t.Fatalf("reply = %q, want %q", got, bundles[app.LocaleEnglish][adapter.MessageUnknown])
	}
}

func TestNonAdminMemberCanRunNotifyCommand(t *testing.T) {
	recorder := &discordRecorder{t: t}
	srv := testkit.NewServer(t, recorder)
	bundles := bundles(t)
	store := notifyStore(t)
	addNotifyRole(t, store, app.RoleKindArea, "backend", "r-backend")
	members := &fakeMemberRoles{}
	commands, err := adapter.NewCommands(applicationID, app.LocaleEnglish, bundles, clientFor(srv.URL), clientFor(srv.URL), adapter.NewNotifyCommands(app.NewNotify(store, members))...)
	if err != nil {
		t.Fatalf("NewCommands: %v", err)
	}
	if err := commands.Register(context.Background(), app.LocaleEnglish, "1"); err != nil {
		t.Fatalf("Register: %v", err)
	}

	err = commands.Handle(context.Background(), adapter.Call{
		InteractionID: interactionID,
		Token:         interactionTok,
		Root:          "notify",
		Subcommand:    "add",
		GuildID:       "1",
		UserID:        "42",
		Administrator: false,
		Options:       map[string]string{"area": "backend"},
	})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if got := recorder.replyText(t); got != bundles[app.LocaleEnglish][adapter.MessageNotifyDone] {
		t.Fatalf("reply = %q, want %q", got, bundles[app.LocaleEnglish][adapter.MessageNotifyDone])
	}
	if len(members.added) != 1 || members.added[0].roleID != "r-backend" {
		t.Fatalf("added = %+v, want role r-backend", members.added)
	}
}
