package storage_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"vacant/internal/adapters/storage"
)

func writeFiles(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
}

func listNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func TestPruneBackupsDeletesTheOldestUntilTheKeptCountRemains(t *testing.T) {
	dir := t.TempDir()
	var names []string
	for day := 1; day <= 8; day++ {
		names = append(names, fmt.Sprintf("vacant-202612%02dT030000Z.db", day))
	}
	writeFiles(t, dir, names...)

	if err := storage.PruneBackups(dir, 7); err != nil {
		t.Fatalf("PruneBackups: %v", err)
	}

	if got := listNames(t, dir); !reflect.DeepEqual(got, names[1:]) {
		t.Fatalf("remaining = %v, want %v", got, names[1:])
	}
}

func TestPruneBackupsNeverDeletesOtherFiles(t *testing.T) {
	dir := t.TempDir()
	other := []string{"notes.txt", "vacant-latest.db", "vacant-20261201T030000Z.db.bak", "vacant-20261201.db"}
	writeFiles(t, dir, other...)
	writeFiles(t, dir, "vacant-20261201T030000Z.db", "vacant-20261202T030000Z.db")
	if err := os.Mkdir(filepath.Join(dir, "vacant-20261129T030000Z.db"), 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	if err := storage.PruneBackups(dir, 1); err != nil {
		t.Fatalf("PruneBackups: %v", err)
	}

	want := []string{
		"notes.txt",
		"vacant-20261129T030000Z.db",
		"vacant-20261201.db",
		"vacant-20261201T030000Z.db.bak",
		"vacant-20261202T030000Z.db",
		"vacant-latest.db",
	}
	if got := listNames(t, dir); !reflect.DeepEqual(got, want) {
		t.Fatalf("remaining = %v, want %v", got, want)
	}
}

func TestPruneBackupsKeepsEverythingUnderTheLimit(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, "vacant-20261201T030000Z.db", "vacant-20261202T030000Z.db")

	if err := storage.PruneBackups(dir, 7); err != nil {
		t.Fatalf("PruneBackups: %v", err)
	}

	if got := listNames(t, dir); len(got) != 2 {
		t.Fatalf("remaining = %v, want 2 files", got)
	}
}

func TestPruneBackupsFailsOnAMissingDirectory(t *testing.T) {
	if err := storage.PruneBackups(filepath.Join(t.TempDir(), "missing"), 7); err == nil {
		t.Fatal("PruneBackups = nil, want an error")
	}
}

func TestPruneBackupsRejectsANegativeKeptCount(t *testing.T) {
	if err := storage.PruneBackups(t.TempDir(), -1); err == nil {
		t.Fatal("PruneBackups = nil, want an error")
	}
}
