package app_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

const rolesGuild = "1"

type rolesHarness struct {
	store *testkit.FakeSetupRecords
	guild *testkit.FakeRoleGuild
	setup *app.RolesSetup
	drop  *app.RolesDelete
}

func roleBundle(prefix string) app.Messages {
	messages := app.Messages{}
	for _, area := range domain.Areas() {
		messages[app.RoleKey(app.RoleKindArea, string(area))] = prefix + string(area)
	}
	for _, level := range domain.Levels() {
		messages[app.RoleKey(app.RoleKindLevel, string(level))] = prefix + string(level)
	}
	return messages
}

func newRolesHarness(t *testing.T) *rolesHarness {
	t.Helper()
	h := &rolesHarness{store: testkit.NewFakeSetupRecords(), guild: testkit.NewFakeRoleGuild()}
	record, err := app.NewSetupRecord(rolesGuild, "1000", app.LocaleEnglish)
	if err != nil {
		t.Fatalf("NewSetupRecord: %v", err)
	}
	if err := h.store.WriteSetup(t.Context(), record); err != nil {
		t.Fatalf("WriteSetup: %v", err)
	}
	bundles := map[string]app.Messages{
		app.LocaleEnglish:    roleBundle("en-"),
		app.LocalePortuguese: roleBundle("pt-"),
	}
	h.setup, err = app.NewRolesSetup(h.store, h.guild, bundles)
	if err != nil {
		t.Fatalf("NewRolesSetup: %v", err)
	}
	h.drop = app.NewRolesDelete(h.store, h.guild)
	return h
}

type unrecordable struct{ *testkit.FakeSetupRecords }

func (unrecordable) AddRole(context.Context, app.RoleRecord) error { return errors.New("disk full") }

func (h *rolesHarness) runSetup(t *testing.T) app.RolesSetupReport {
	t.Helper()
	report, err := h.setup.Run(t.Context(), rolesGuild)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return report
}

func (h *rolesHarness) records(t *testing.T) []app.RoleRecord {
	t.Helper()
	records, err := h.store.ListRoles(t.Context())
	if err != nil {
		t.Fatalf("ListRoles: %v", err)
	}
	return records
}

func (h *rolesHarness) record(t *testing.T, kind app.RoleKind, value string) app.RoleRecord {
	t.Helper()
	for _, record := range h.records(t) {
		if record.Kind == kind && record.Value == value {
			return record
		}
	}
	t.Fatalf("no record for %s %s", kind, value)
	return app.RoleRecord{}
}

func TestRolesSetupCreatesTheTwentyRolesAndRecordsThem(t *testing.T) {
	h := newRolesHarness(t)

	report, err := h.setup.Run(t.Context(), rolesGuild)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if report.Created != 20 || report.Total != 20 {
		t.Fatalf("report = %+v, want 20 created and 20 in place", report)
	}
	if got := h.guild.Created(); len(got) != 20 || got[0] != "en-backend" || got[19] != "en-specialist" {
		t.Fatalf("created = %v, want the 14 areas then the 6 levels, named in en", got)
	}
	records := h.records(t)
	if len(records) != 20 {
		t.Fatalf("recorded %d roles, want 20", len(records))
	}
	for _, record := range records {
		if !h.guild.Has(record.ID) {
			t.Errorf("record %+v has no role in the guild", record)
		}
	}
}

func TestRolesSetupTwiceCreatesAndEditsNothingTheSecondTime(t *testing.T) {
	h := newRolesHarness(t)
	h.runSetup(t)

	report, err := h.setup.Run(t.Context(), rolesGuild)
	if err != nil {
		t.Fatalf("second Run: %v", err)
	}

	if report.Created != 0 || report.Renamed != 0 || report.Dropped != 0 || report.Total != 20 {
		t.Fatalf("report = %+v, want nothing changed and 20 in place", report)
	}
	if len(h.guild.Created()) != 20 || len(h.guild.Renamed()) != 0 || h.guild.Total() != 20 {
		t.Fatalf("created %d, renamed %d, total %d; want 20, 0, 20",
			len(h.guild.Created()), len(h.guild.Renamed()), h.guild.Total())
	}
	if len(h.records(t)) != 20 {
		t.Fatalf("recorded %d roles, want 20", len(h.records(t)))
	}
}

func TestRolesSetupLeavesARoleOfAnotherAuthorAloneAndCreatesItsOwn(t *testing.T) {
	h := newRolesHarness(t)
	foreign := h.guild.Add("en-backend", 3)

	h.runSetup(t)

	own := h.record(t, app.RoleKindArea, "backend")
	if own.ID == foreign {
		t.Fatal("the bot recorded the role of another author")
	}
	if !h.guild.Has(foreign) || h.guild.NameOf(foreign) != "en-backend" {
		t.Fatal("the role of another author was changed")
	}
	if slices.Contains(h.guild.Deleted(), foreign) || len(h.guild.Renamed()) != 0 {
		t.Fatalf("deleted %v, renamed %v; want nothing touched", h.guild.Deleted(), h.guild.Renamed())
	}
	if h.guild.Total() != 21 {
		t.Fatalf("guild holds %d roles, want 21", h.guild.Total())
	}
}

func TestRolesSetupDropsARecordWhoseRoleWasDeletedByHandAndCreatesItAgain(t *testing.T) {
	h := newRolesHarness(t)
	h.runSetup(t)
	gone := h.record(t, app.RoleKindLevel, "senior")
	h.guild.Remove(gone.ID)

	report, err := h.setup.Run(t.Context(), rolesGuild)
	if err != nil {
		t.Fatalf("second Run: %v", err)
	}

	if report.Dropped != 1 || report.Created != 1 || report.Total != 20 {
		t.Fatalf("report = %+v, want 1 dropped, 1 created, 20 in place", report)
	}
	fresh := h.record(t, app.RoleKindLevel, "senior")
	if fresh.ID == gone.ID || !h.guild.Has(fresh.ID) {
		t.Fatalf("record = %+v, want a new role that exists", fresh)
	}
}

func TestRolesSetupRenamesARecordedRoleToTheNameOfTheRecordedLocale(t *testing.T) {
	h := newRolesHarness(t)
	h.runSetup(t)
	mid := h.record(t, app.RoleKindLevel, "mid")
	h.guild.Remove(mid.ID)
	renamedByHand := h.guild.Add("edited by hand", 1)
	if err := h.store.DeleteRole(t.Context(), app.RoleKindLevel, "mid"); err != nil {
		t.Fatalf("DeleteRole: %v", err)
	}
	record, err := app.NewRoleRecord(app.RoleKindLevel, "mid", renamedByHand)
	if err != nil {
		t.Fatalf("NewRoleRecord: %v", err)
	}
	if err := h.store.AddRole(t.Context(), record); err != nil {
		t.Fatalf("AddRole: %v", err)
	}

	report, err := h.setup.Run(t.Context(), rolesGuild)
	if err != nil {
		t.Fatalf("second Run: %v", err)
	}

	if report.Renamed != 1 || report.Created != 0 {
		t.Fatalf("report = %+v, want 1 renamed and none created", report)
	}
	if got := h.guild.NameOf(renamedByHand); got != "en-mid" {
		t.Fatalf("name = %q, want en-mid", got)
	}
}

func TestRolesSetupNamesTheMissingPermissionsAndChangesNothing(t *testing.T) {
	h := newRolesHarness(t)
	h.guild.SetMissing("ManageRoles", "MentionEveryone")

	report, err := h.setup.Run(t.Context(), rolesGuild)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if !slices.Equal(report.Missing, []string{"ManageRoles", "MentionEveryone"}) {
		t.Fatalf("missing = %v, want both permissions", report.Missing)
	}
	if len(h.guild.Created()) != 0 || len(h.records(t)) != 0 {
		t.Fatal("setup changed something with a permission missing")
	}
}

func TestRolesSetupNamesTheRecordedRolesNotBelowTheBotAndChangesNothing(t *testing.T) {
	h := newRolesHarness(t)
	h.runSetup(t)
	h.guild.Remove(h.record(t, app.RoleKindLevel, "junior").ID)
	h.guild.SetBotPosition(5)
	h.guild.Raise(h.record(t, app.RoleKindArea, "qa").ID, 5)
	h.guild.Raise(h.record(t, app.RoleKindArea, "cloud").ID, 9)
	createdBefore, recordsBefore := len(h.guild.Created()), len(h.records(t))

	report, err := h.setup.Run(t.Context(), rolesGuild)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if !slices.Equal(report.TooHigh, []string{"en-cloud", "en-qa"}) {
		t.Fatalf("too high = %v, want [en-cloud en-qa]", report.TooHigh)
	}
	if len(h.guild.Created()) != createdBefore || len(h.records(t)) != recordsBefore || report.Dropped != 0 {
		t.Fatalf("setup changed something: report %+v", report)
	}
}

func TestRolesSetupStopsAtTheRoleLimitAndKeepsWhatItCreated(t *testing.T) {
	h := newRolesHarness(t)
	h.guild.Add("existing", 1)
	h.guild.LimitAt(13)

	report, err := h.setup.Run(t.Context(), rolesGuild)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if !report.LimitReached || report.Created != 12 {
		t.Fatalf("report = %+v, want the limit reached after 12 roles", report)
	}
	if len(h.records(t)) != 12 {
		t.Fatalf("recorded %d roles, want the 12 that exist", len(h.records(t)))
	}
	h.guild.LimitAt(0)
	again, err := h.setup.Run(t.Context(), rolesGuild)
	if err != nil {
		t.Fatalf("second Run: %v", err)
	}
	if again.Created != 8 || again.Total != 20 || again.LimitReached {
		t.Fatalf("second report = %+v, want 8 created and 20 in place", again)
	}
}

func TestRolesSetupDeletesTheRoleItCreatedWhenItCannotRecordIt(t *testing.T) {
	h := newRolesHarness(t)
	setup, err := app.NewRolesSetup(unrecordable{h.store}, h.guild, map[string]app.Messages{
		app.LocaleEnglish: roleBundle("en-"),
	})
	if err != nil {
		t.Fatalf("NewRolesSetup: %v", err)
	}

	report, err := setup.Run(t.Context(), rolesGuild)

	if err == nil || report.Created != 0 {
		t.Fatal("Run succeeded with a store that fails")
	}
	if h.guild.Total() != 0 {
		t.Fatalf("guild holds %d roles, want the unrecorded one deleted", h.guild.Total())
	}
}

func TestRolesSetupRefusesAGuildThatIsNotTheRecordedOne(t *testing.T) {
	h := newRolesHarness(t)

	report, err := h.setup.Run(t.Context(), "2")

	if !errors.Is(err, app.ErrOtherGuild) || report.Created != 0 {
		t.Fatalf("report = %+v, err = %v, want ErrOtherGuild and nothing created", report, err)
	}
}

func TestRolesSetupNeedsASetupRecord(t *testing.T) {
	h := newRolesHarness(t)
	empty, err := app.NewRolesSetup(testkit.NewFakeSetupRecords(), h.guild, map[string]app.Messages{
		app.LocaleEnglish: roleBundle("en-"),
	})
	if err != nil {
		t.Fatalf("NewRolesSetup: %v", err)
	}

	report, err := empty.Run(t.Context(), rolesGuild)

	if !errors.Is(err, app.ErrSetupNeeded) || report.Created != 0 {
		t.Fatalf("report = %+v, err = %v, want ErrSetupNeeded and nothing created", report, err)
	}
}

func TestNewRolesSetupNamesTheMissingRoleMessage(t *testing.T) {
	h := newRolesHarness(t)
	bundle := roleBundle("en-")
	delete(bundle, app.RoleKey(app.RoleKindLevel, "mid"))

	setup, err := app.NewRolesSetup(h.store, h.guild, map[string]app.Messages{app.LocaleEnglish: bundle})

	if !errors.Is(err, app.ErrMissingMessage) || setup != nil {
		t.Fatalf("setup = %v, err = %v, want ErrMissingMessage and no setup", setup, err)
	}
}

func TestRolesDeleteDeletesOnlyTheRecordedRolesAndEmptiesTheRecord(t *testing.T) {
	h := newRolesHarness(t)
	foreign := h.guild.Add("en-backend", 3)
	h.runSetup(t)

	report, err := h.drop.Run(t.Context(), rolesGuild)
	if err != nil {
		t.Fatalf("delete Run: %v", err)
	}

	if report.Deleted != 20 {
		t.Fatalf("report = %+v, want 20 deleted", report)
	}
	if len(h.records(t)) != 0 {
		t.Fatalf("recorded %d roles, want none", len(h.records(t)))
	}
	if h.guild.Total() != 1 || !h.guild.Has(foreign) {
		t.Fatalf("guild holds %d roles, want only the one of another author", h.guild.Total())
	}
}

func TestRolesDeleteDropsARecordWhoseRoleWasDeletedByHand(t *testing.T) {
	h := newRolesHarness(t)
	h.runSetup(t)
	h.guild.Remove(h.record(t, app.RoleKindArea, "cloud").ID)

	report, err := h.drop.Run(t.Context(), rolesGuild)
	if err != nil {
		t.Fatalf("delete Run: %v", err)
	}

	if report.Deleted != 19 || len(h.records(t)) != 0 {
		t.Fatalf("report = %+v with %d records, want 19 deleted and none recorded", report, len(h.records(t)))
	}
}

func TestRolesDeleteKeepsTheRecordOfARoleDiscordWouldNotDelete(t *testing.T) {
	h := newRolesHarness(t)
	h.runSetup(t)
	h.guild.FailWith(errors.New("forbidden"))

	report, err := h.drop.Run(t.Context(), rolesGuild)

	if err == nil || report.Deleted != 0 {
		t.Fatalf("report = %+v, err = %v, want an error and nothing deleted", report, err)
	}

	if len(h.records(t)) != 20 {
		t.Fatalf("recorded %d roles, want the 20 kept", len(h.records(t)))
	}
}

func TestRolesDeleteRefusesAGuildThatIsNotTheRecordedOne(t *testing.T) {
	h := newRolesHarness(t)

	report, err := h.drop.Run(t.Context(), "2")

	if !errors.Is(err, app.ErrOtherGuild) || report.Deleted != 0 {
		t.Fatalf("report = %+v, err = %v, want ErrOtherGuild and nothing deleted", report, err)
	}
}
