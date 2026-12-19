package discord_test

import (
	"errors"
	"testing"

	adapter "vacant/internal/adapters/discord"
	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

type rolesCommandHarness struct {
	store  *testkit.FakeSetupRecords
	guild  *testkit.FakeRoleGuild
	setup  adapter.Command
	delete adapter.Command
}

func roleNames(prefix string) app.Messages {
	messages := app.Messages{}
	for _, area := range domain.Areas() {
		messages[app.RoleKey(app.RoleKindArea, string(area))] = prefix + string(area)
	}
	for _, level := range domain.Levels() {
		messages[app.RoleKey(app.RoleKindLevel, string(level))] = prefix + string(level)
	}
	return messages
}

func newRolesCommandHarness(t *testing.T) *rolesCommandHarness {
	t.Helper()
	h := &rolesCommandHarness{store: testkit.NewFakeSetupRecords(), guild: testkit.NewFakeRoleGuild()}
	record, err := app.NewSetupRecord("1", "1000", app.LocaleEnglish)
	if err != nil {
		t.Fatalf("NewSetupRecord: %v", err)
	}
	if err := h.store.WriteSetup(t.Context(), record); err != nil {
		t.Fatalf("WriteSetup: %v", err)
	}
	setup, err := app.NewRolesSetup(h.store, h.guild, map[string]app.Messages{app.LocaleEnglish: roleNames("en-")})
	if err != nil {
		t.Fatalf("NewRolesSetup: %v", err)
	}
	h.setup = adapter.NewRolesSetupCommand(setup)
	h.delete = adapter.NewRolesDeleteCommand(app.NewRolesDelete(h.store, h.guild))
	return h
}

func (h *rolesCommandHarness) call(t *testing.T, command adapter.Command, guild string) adapter.Reply {
	t.Helper()
	reply, err := command.Handler(t.Context(), adapter.Call{GuildID: guild})
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}
	return reply
}

func TestTheRolesCommandsAreInTheRolesGroupUnderTheirNames(t *testing.T) {
	h := newRolesCommandHarness(t)

	if h.setup.Group != "roles" || h.setup.Name != "setup" || h.delete.Group != "roles" || h.delete.Name != "delete" {
		t.Fatalf("setup = %q %q, delete = %q %q; want roles setup and roles delete",
			h.setup.Group, h.setup.Name, h.delete.Group, h.delete.Name)
	}
}

func TestRolesSetupRepliesWithTheCounts(t *testing.T) {
	h := newRolesCommandHarness(t)

	reply := h.call(t, h.setup, "1")

	want := map[string]string{"created": "20", "renamed": "0", "dropped": "0", "total": "20"}
	if reply.Key != adapter.MessageRolesSetupDone || len(reply.Values) != len(want) {
		t.Fatalf("reply = %+v, want %s with the counts", reply, adapter.MessageRolesSetupDone)
	}
	for name, value := range want {
		if reply.Values[name] != value {
			t.Errorf("%s = %q, want %q", name, reply.Values[name], value)
		}
	}
}

func TestRolesSetupNamesTheMissingPermissionsLikeSetup(t *testing.T) {
	h := newRolesCommandHarness(t)
	h.guild.SetMissing("ManageRoles", "MentionEveryone")

	reply := h.call(t, h.setup, "1")

	if reply.Key != adapter.MessageSetupMissing || reply.Values["permissions"] != "ManageRoles, MentionEveryone" {
		t.Fatalf("reply = %+v, want the missing permissions", reply)
	}
	if h.guild.Total() != 0 {
		t.Fatal("a role was created with a permission missing")
	}
}

func TestRolesSetupNamesTheRolesTheBotCannotManage(t *testing.T) {
	h := newRolesCommandHarness(t)
	h.call(t, h.setup, "1")
	records, err := h.store.ListRoles(t.Context())
	if err != nil || len(records) == 0 {
		t.Fatalf("ListRoles = %v, %v; want records", records, err)
	}
	h.guild.Raise(records[0].ID, 2000)

	reply := h.call(t, h.setup, "1")

	if reply.Key != adapter.MessageRolesTooHigh || reply.Values["roles"] != "en-backend" {
		t.Fatalf("reply = %+v, want too high naming en-backend", reply)
	}
}

func TestRolesSetupAnswersTheRoleLimitWithWhatWasCreated(t *testing.T) {
	h := newRolesCommandHarness(t)
	h.guild.LimitAt(5)

	reply := h.call(t, h.setup, "1")

	if reply.Key != adapter.MessageRolesLimit || reply.Values["created"] != "5" {
		t.Fatalf("reply = %+v, want the limit with 5 created", reply)
	}
}

func TestRolesCommandsAnswerAnotherGuildAndAMissingSetup(t *testing.T) {
	h := newRolesCommandHarness(t)
	fresh := testkit.NewFakeSetupRecords()
	setup, err := app.NewRolesSetup(fresh, h.guild, map[string]app.Messages{app.LocaleEnglish: roleNames("en-")})
	if err != nil {
		t.Fatalf("NewRolesSetup: %v", err)
	}
	unset := adapter.NewRolesSetupCommand(setup)

	for name, reply := range map[string]adapter.Reply{
		"setup, another guild":  h.call(t, h.setup, "2"),
		"delete, another guild": h.call(t, h.delete, "2"),
	} {
		if reply.Key != adapter.MessageSetupOtherGuild {
			t.Errorf("%s: reply = %+v, want %s", name, reply, adapter.MessageSetupOtherGuild)
		}
	}
	if reply := h.call(t, unset, "1"); reply.Key != adapter.MessageSetupNeeded {
		t.Errorf("setup without a record: reply = %+v, want %s", reply, adapter.MessageSetupNeeded)
	}
}

func TestRolesDeleteRepliesWithTheNumberDeleted(t *testing.T) {
	h := newRolesCommandHarness(t)
	h.call(t, h.setup, "1")

	reply := h.call(t, h.delete, "1")

	if reply.Key != adapter.MessageRolesDeleteDone || reply.Values["deleted"] != "20" {
		t.Fatalf("reply = %+v, want delete done with 20", reply)
	}
}

func TestRolesCommandsReturnTheErrorsTheyCannotAnswer(t *testing.T) {
	h := newRolesCommandHarness(t)
	boom := errors.New("boom")
	h.guild.FailWith(boom)

	for name, command := range map[string]adapter.Command{"setup": h.setup, "delete": h.delete} {
		reply, err := command.Handler(t.Context(), adapter.Call{GuildID: "1"})

		if !errors.Is(err, boom) || reply.Key != "" {
			t.Errorf("%s: reply = %+v, err = %v; want the error and no reply", name, reply, err)
		}
	}
}
