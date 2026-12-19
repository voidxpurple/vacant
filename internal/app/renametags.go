package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

var ErrTagNameCollision = errors.New("forum tags would get the same name")

type TagNameCollisionError struct {
	Names []string
}

func (e *TagNameCollisionError) Error() string {
	return fmt.Sprintf("%v: %s", ErrTagNameCollision, strings.Join(e.Names, ", "))
}

func (e *TagNameCollisionError) Unwrap() error { return ErrTagNameCollision }

func PlanTagRenames(current []ForumTag, from, to TagNames) ([]TagRename, error) {
	oldNames, newNames := from.All(), to.All()
	final := make([]string, len(current))
	for i, tag := range current {
		final[i] = tag.Name
	}
	var renames []TagRename
	for i, oldName := range oldNames {
		newName := newNames[i]
		if oldName == newName {
			continue
		}
		found := slices.IndexFunc(current, func(tag ForumTag) bool { return tag.Name == oldName })
		if found < 0 {
			continue
		}
		final[found] = newName
		renames = append(renames, TagRename{From: oldName, To: newName})
	}
	if names := duplicates(final); len(names) > 0 {
		return nil, &TagNameCollisionError{Names: names}
	}
	return renames, nil
}

func duplicates(names []string) []string {
	seen := map[string]bool{}
	var repeated []string
	for _, name := range names {
		if seen[name] && !slices.Contains(repeated, name) {
			repeated = append(repeated, name)
		}
		seen[name] = true
	}
	return repeated
}
