package app_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"testing"

	"vacant/internal/app"
	"vacant/internal/testkit"
)

const cleanupGuild = "1"

type failingRoleDeleter struct {
	inner   *testkit.FakeRoleGuild
	failIDs map[string]error
}

func (f *failingRoleDeleter) DeleteRole(ctx context.Context, guildID, id string) error {
	if err := f.failIDs[id]; err != nil {
		return err
	}
	if err := f.inner.DeleteRole(ctx, guildID, id); err != nil {
		return fmt.Errorf("delete role %s: %w", id, err)
	}
	return nil
}

type cleanupHarness struct {
	store   *testkit.FakeSetupRecords
	guild   *testkit.FakeRoleGuild
	deleter app.RoleDeleter
	logs    *bytes.Buffer
}

func newCleanupHarness(t *testing.T, withSetup bool) *cleanupHarness {
	t.Helper()
	store := testkit.NewFakeSetupRecords()
	if withSetup {
		record, err := app.NewSetupRecord(cleanupGuild, "1000", app.LocaleEnglish)
		if err != nil {
			t.Fatalf("NewSetupRecord: %v", err)
		}
		if err := store.WriteSetup(t.Context(), record); err != nil {
			t.Fatalf("WriteSetup: %v", err)
		}
	}
	guild := testkit.NewFakeRoleGuild()
	return &cleanupHarness{
		store:   store,
		guild:   guild,
		deleter: guild,
		logs:    &bytes.Buffer{},
	}
}

func (h *cleanupHarness) addRecordedRole(t *testing.T, kind app.RoleKind, value, name string) string {
	t.Helper()
	id := h.guild.Add(name, 1)
	record, err := app.NewRoleRecord(kind, value, id)
	if err != nil {
		t.Fatalf("NewRoleRecord: %v", err)
	}
	if err := h.store.AddRole(t.Context(), record); err != nil {
		t.Fatalf("AddRole: %v", err)
	}
	return id
}

func TestCleanupRolesDeletesOnlyRecordedRolesAndDropsTheirRecords(t *testing.T) {
	h := newCleanupHarness(t, true)
	foreign := h.guild.Add("Moderator", 3)
	backend := h.addRecordedRole(t, app.RoleKindArea, "backend", "Backend")
	senior := h.addRecordedRole(t, app.RoleKindLevel, "senior", "Senior")

	cleaner, err := app.NewCleanupRoles(h.store, h.deleter, slog.New(slog.NewTextHandler(h.logs, nil)))
	if err != nil {
		t.Fatalf("NewCleanupRoles: %v", err)
	}
	if err := cleaner.Run(t.Context()); err != nil {
		t.Fatalf("Run: %v", err)
	}

	if h.guild.Has(backend) || h.guild.Has(senior) {
		t.Fatalf("recorded roles still exist in guild: deleted=%v", h.guild.Deleted())
	}
	if !h.guild.Has(foreign) || h.guild.Total() != 1 {
		t.Fatalf("guild total = %d, has foreign = %v; want only foreign kept", h.guild.Total(), h.guild.Has(foreign))
	}
	records, err := h.store.ListRoles(t.Context())
	if err != nil {
		t.Fatalf("ListRoles: %v", err)
	}
	if len(records) != 0 {
		t.Fatalf("recorded roles = %v, want empty", records)
	}
}

func TestCleanupRolesDoesNothingWithoutSetupOrRecordedRoles(t *testing.T) {
	for name, withSetup := range map[string]bool{"no setup": false, "no roles": true} {
		t.Run(name, func(t *testing.T) {
			h := newCleanupHarness(t, withSetup)
			foreign := h.guild.Add("Member", 1)
			cleaner, err := app.NewCleanupRoles(h.store, h.deleter, slog.New(slog.NewTextHandler(h.logs, nil)))
			if err != nil {
				t.Fatalf("NewCleanupRoles: %v", err)
			}
			if err := cleaner.Run(t.Context()); err != nil {
				t.Fatalf("Run: %v", err)
			}
			if len(h.guild.Deleted()) != 0 || !h.guild.Has(foreign) {
				t.Fatalf("deleted = %v, has foreign = %v; want nothing touched", h.guild.Deleted(), h.guild.Has(foreign))
			}
		})
	}
}

func TestCleanupRolesKeepsFailedRoleRecordAndRetriesOnNextStart(t *testing.T) {
	h := newCleanupHarness(t, true)
	backend := h.addRecordedRole(t, app.RoleKindArea, "backend", "Backend")
	senior := h.addRecordedRole(t, app.RoleKindLevel, "senior", "Senior")
	deleter := &failingRoleDeleter{
		inner:   h.guild,
		failIDs: map[string]error{backend: errors.New("forbidden")},
	}
	cleaner, err := app.NewCleanupRoles(h.store, deleter, slog.New(slog.NewTextHandler(h.logs, nil)))
	if err != nil {
		t.Fatalf("NewCleanupRoles: %v", err)
	}

	if err := cleaner.Run(t.Context()); err == nil {
		t.Fatal("first Run = nil, want error for failed role deletion")
	}

	records, err := h.store.ListRoles(t.Context())
	if err != nil {
		t.Fatalf("ListRoles: %v", err)
	}
	if len(records) != 1 || records[0].ID != backend {
		t.Fatalf("records after partial failure = %+v, want only %q kept", records, backend)
	}
	if h.guild.Has(senior) || !h.guild.Has(backend) {
		t.Fatalf("guild state wrong: senior=%v, backend=%v", h.guild.Has(senior), h.guild.Has(backend))
	}

	delete(deleter.failIDs, backend)
	if err := cleaner.Run(t.Context()); err != nil {
		t.Fatalf("second Run: %v", err)
	}
	records, err = h.store.ListRoles(t.Context())
	if err != nil {
		t.Fatalf("ListRoles after retry: %v", err)
	}
	if len(records) != 0 || h.guild.Has(backend) || !slices.Equal(h.guild.Deleted(), []string{senior, backend}) {
		t.Fatalf("records=%+v, deleted=%v, want empty records and both deleted", records, h.guild.Deleted())
	}
}

func TestCleanupRolesDropsRecordWhenRoleIsAlreadyMissingInGuild(t *testing.T) {
	h := newCleanupHarness(t, true)
	missing := h.addRecordedRole(t, app.RoleKindArea, "backend", "Backend")
	h.guild.Remove(missing)

	cleaner, err := app.NewCleanupRoles(h.store, h.deleter, slog.New(slog.NewTextHandler(h.logs, nil)))
	if err != nil {
		t.Fatalf("NewCleanupRoles: %v", err)
	}
	if err := cleaner.Run(t.Context()); err != nil {
		t.Fatalf("Run: %v", err)
	}

	records, err := h.store.ListRoles(t.Context())
	if err != nil {
		t.Fatalf("ListRoles: %v", err)
	}
	if len(records) != 0 {
		t.Fatalf("records = %+v, want empty", records)
	}
}

func TestNewCleanupRolesRequiresStoreAndDeleter(t *testing.T) {
	store := testkit.NewFakeSetupRecords()
	guild := testkit.NewFakeRoleGuild()
	if cleaner, err := app.NewCleanupRoles(nil, guild, nil); err == nil || cleaner != nil {
		t.Fatalf("NewCleanupRoles(nil, guild) = %v, %v; want error", cleaner, err)
	}
	if cleaner, err := app.NewCleanupRoles(store, nil, nil); err == nil || cleaner != nil {
		t.Fatalf("NewCleanupRoles(store, nil) = %v, %v; want error", cleaner, err)
	}
}

func TestCleanupRolesReturnsStoreErrors(t *testing.T) {
	dbDown := errors.New("db down")
	h := newCleanupHarness(t, true)
	h.store.FailWith(dbDown)
	cleaner, err := app.NewCleanupRoles(h.store, h.deleter, slog.New(slog.NewTextHandler(h.logs, nil)))
	if err != nil {
		t.Fatalf("NewCleanupRoles: %v", err)
	}
	if err := cleaner.Run(t.Context()); !errors.Is(err, dbDown) {
		t.Fatalf("Run = %v, want dbDown", err)
	}
}
