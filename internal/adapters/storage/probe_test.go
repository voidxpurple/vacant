package storage_test

import (
	"context"
	"testing"

	"vacant/internal/adapters/storage"
)

func TestProbeReportsUpWhenDatabaseIsOpenAndDownWhenClosed(t *testing.T) {
	db, err := storage.Open(context.Background(), "file::memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	probe := storage.NewProbe(db)

	if probe.Name() != "storage" {
		t.Fatalf("Name() = %q, want %q", probe.Name(), "storage")
	}
	if err := probe.Check(context.Background()); err != nil {
		t.Fatalf("Check on open db = %v, want nil", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := probe.Check(context.Background()); err == nil {
		t.Fatal("Check on closed db = nil, want error")
	}
}

func TestProbeReportsDownWhenDatabaseIsNil(t *testing.T) {
	probe := storage.NewProbe(nil)
	if err := probe.Check(context.Background()); err == nil {
		t.Fatal("Check on nil db = nil, want error")
	}
}
