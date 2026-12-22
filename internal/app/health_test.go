package app_test

import (
	"errors"
	"testing"

	"vacant/internal/app"
	"vacant/internal/testkit"
)

func TestHealthReportsOKWhenAllProbesAreUp(t *testing.T) {
	discord := testkit.NewFakeProbe("discord")
	storage := testkit.NewFakeProbe("storage")
	health := app.NewHealth(discord, storage)

	report := health.Check(t.Context())

	if report.Status != app.HealthStatusOK {
		t.Fatalf("status = %q, want %q", report.Status, app.HealthStatusOK)
	}
	if !report.OK() {
		t.Fatal("OK() = false, want true")
	}
	if len(report.Checks) != 2 {
		t.Fatalf("checks = %d, want 2", len(report.Checks))
	}
	for i, wantName := range []string{"discord", "storage"} {
		if report.Checks[i].Name != wantName || !report.Checks[i].Up || report.Checks[i].Err != nil {
			t.Errorf("check[%d] = %+v, want %s up", i, report.Checks[i], wantName)
		}
	}
}

func TestHealthReportsUnavailableWhenOneProbeIsDown(t *testing.T) {
	discord := testkit.NewFakeProbe("discord")
	storage := testkit.NewFakeProbe("storage")
	storageErr := errors.New("database closed")
	storage.SetDown(storageErr)
	health := app.NewHealth(discord, storage)

	report := health.Check(t.Context())

	if report.Status != app.HealthStatusUnavailable {
		t.Fatalf("status = %q, want %q", report.Status, app.HealthStatusUnavailable)
	}
	if report.OK() {
		t.Fatal("OK() = true, want false")
	}
	if len(report.Checks) != 2 {
		t.Fatalf("checks = %d, want 2", len(report.Checks))
	}
	if report.Checks[0].Name != "discord" || !report.Checks[0].Up {
		t.Errorf("check[0] = %+v, want discord up", report.Checks[0])
	}
	if report.Checks[1].Name != "storage" || report.Checks[1].Up || !errors.Is(report.Checks[1].Err, storageErr) {
		t.Errorf("check[1] = %+v, want storage down with %v", report.Checks[1], storageErr)
	}
}

func TestHealthRecoversWhenDownProbeComesBackUp(t *testing.T) {
	discord := testkit.NewFakeProbe("discord")
	discord.SetDown(errors.New("not ready"))
	storage := testkit.NewFakeProbe("storage")
	health := app.NewHealth(discord, storage)

	first := health.Check(t.Context())
	if first.OK() {
		t.Fatal("first check OK() = true, want false")
	}

	discord.SetUp()
	second := health.Check(t.Context())
	if !second.OK() || second.Status != app.HealthStatusOK {
		t.Fatalf("second check = %+v, want OK", second)
	}
}

func TestHealthSkipsNilProbes(t *testing.T) {
	storage := testkit.NewFakeProbe("storage")
	health := app.NewHealth(nil, storage)

	report := health.Check(t.Context())

	if !report.OK() || len(report.Checks) != 1 || report.Checks[0].Name != "storage" {
		t.Fatalf("report = %+v, want 1 check for storage", report)
	}
}
