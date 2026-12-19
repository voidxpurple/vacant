package storage

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
)

var errNegativeKeep = errors.New("kept backups must not be negative")

var backupNamePattern = regexp.MustCompile(`^vacant-\d{8}T\d{6}Z\.db$`)

func PruneBackups(dir string, keep int) error {
	if keep < 0 {
		return fmt.Errorf("prune backups: %w", errNegativeKeep)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("prune backups: %w", err)
	}
	var names []string
	for _, entry := range entries {
		if entry.Type().IsRegular() && backupNamePattern.MatchString(entry.Name()) {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	if len(names) <= keep {
		return nil
	}
	for _, name := range names[:len(names)-keep] {
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			return fmt.Errorf("prune backups: %w", err)
		}
	}
	return nil
}
