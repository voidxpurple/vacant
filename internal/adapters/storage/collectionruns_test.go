package storage_test

import (
	"path/filepath"
	"testing"
	"time"

	"vacant/internal/adapters/storage"
	"vacant/internal/testkit"
)

func TestCollectionRunsPassTheContract(t *testing.T) {
	testkit.RunLastRunContract(t, func(tb testing.TB) testkit.LastRunHarness {
		path := filepath.Join(tb.TempDir(), "vacant.db")
		current := openFile(tb, path)
		return testkit.LastRunHarness{
			Runs: storage.NewCollectionRuns(current),
			Reopen: func(tb testing.TB) testkit.LastRunHarness {
				if err := current.Close(); err != nil {
					tb.Fatalf("close: %v", err)
				}
				current = openFile(tb, path)
				return testkit.LastRunHarness{Runs: storage.NewCollectionRuns(current)}
			},
		}
	})
}

func TestCollectionRunsReportAClosedDatabase(t *testing.T) {
	db := openFile(t, filepath.Join(t.TempDir(), "vacant.db"))
	runs := storage.NewCollectionRuns(db)
	if err := db.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if got, found, err := runs.ReadLastRun(t.Context(), "lever"); err == nil || found || !got.IsZero() {
		t.Fatalf("ReadLastRun = %v %v %v, want an error", got, found, err)
	}
	if err := runs.RecordLastRun(t.Context(), "lever", time.Unix(1700000000, 0)); err == nil {
		t.Fatal("RecordLastRun on a closed database gave no error")
	}
}
