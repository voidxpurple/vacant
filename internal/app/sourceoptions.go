package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

const maxSourceOptions = 25

type SourceOption struct {
	Name  string
	Label string
}

func validateSourceOptions(sources []SourceOption) error {
	if len(sources) == 0 {
		return errors.New("notify needs at least one source")
	}
	if len(sources) > maxSourceOptions {
		return fmt.Errorf("notify takes at most %d sources, got %d", maxSourceOptions, len(sources))
	}
	for i, source := range sources {
		if strings.TrimSpace(source.Name) == "" || strings.TrimSpace(source.Label) == "" {
			return fmt.Errorf("source %q needs a name and a label, got label %q", source.Name, source.Label)
		}
		if slices.ContainsFunc(sources[:i], func(other SourceOption) bool {
			return other.Name == source.Name || other.Label == source.Label
		}) {
			return fmt.Errorf("source %q repeats a name or a label", source.Name)
		}
	}
	return nil
}
