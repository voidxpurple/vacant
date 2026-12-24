package testkit_test

import (
	"context"
	"errors"
	"testing"

	"vacant/internal/app"
	"vacant/internal/testkit"
)

func TestFakeSetupRecordsPassTheContract(t *testing.T) {
	testkit.RunSetupRoleContract(t, func(testing.TB) testkit.SetupRoleHarness {
		fake := testkit.NewFakeSetupRecords()
		harness := testkit.SetupRoleHarness{Setup: fake, Roles: fake}
		harness.Reopen = func(testing.TB) testkit.SetupRoleHarness { return harness }
		return harness
	})
}

func TestFakeSetupRecordsPassTheLogPostContract(t *testing.T) {
	testkit.RunLogPostContract(t, func(testing.TB) testkit.LogPostHarness {
		fake := testkit.NewFakeSetupRecords()
		harness := testkit.LogPostHarness{Posts: fake}
		harness.Reopen = func(testing.TB) testkit.LogPostHarness { return harness }
		return harness
	})
}

func TestFakeSetupRecordsFailWithTheGivenError(t *testing.T) {
	boom := errors.New("boom")
	fake := testkit.NewFakeSetupRecords()
	fake.FailWith(boom)
	ctx := context.Background()
	role, err := app.NewRoleRecord(app.RoleKindArea, "backend", "role-1")
	if err != nil {
		t.Fatalf("NewRoleRecord: %v", err)
	}
	setup, err := app.NewSetupRecord("guild-1", "forum-1", app.LocaleEnglish)
	if err != nil {
		t.Fatalf("NewSetupRecord: %v", err)
	}
	if got, found, err := fake.ReadSetup(ctx); !errors.Is(err, boom) || found || got != (app.SetupRecord{}) {
		t.Errorf("ReadSetup = %+v %v %v", got, found, err)
	}
	if err := fake.WriteSetup(ctx, setup); !errors.Is(err, boom) {
		t.Errorf("WriteSetup error = %v", err)
	}
	if got, err := fake.ListRoles(ctx); !errors.Is(err, boom) || got != nil {
		t.Errorf("ListRoles = %v %v", got, err)
	}
	if err := fake.AddRole(ctx, role); !errors.Is(err, boom) {
		t.Errorf("AddRole error = %v", err)
	}
	if err := fake.DeleteRole(ctx, role.Kind, role.Value); !errors.Is(err, boom) {
		t.Errorf("DeleteRole error = %v", err)
	}
	if got, found, err := fake.LogPostThread(ctx, "lever"); !errors.Is(err, boom) || found || got != "" {
		t.Errorf("LogPostThread = %q %v %v", got, found, err)
	}
	if err := fake.RecordLogPostThread(ctx, "lever", "thread-1"); !errors.Is(err, boom) {
		t.Errorf("RecordLogPostThread error = %v", err)
	}
}
