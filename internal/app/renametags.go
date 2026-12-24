package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"vacant/internal/domain"
)

var ErrTagNameCollision = errors.New("forum tags would get the same name")

type TagNameCollisionError struct {
	Names []string
}

func (e *TagNameCollisionError) Error() string {
	return fmt.Sprintf("%v: %s", ErrTagNameCollision, strings.Join(e.Names, ", "))
}

func (e *TagNameCollisionError) Unwrap() error { return ErrTagNameCollision }

type ContractTagRenameError struct {
	Tags []string
	Err  error
}

func (e *ContractTagRenameError) Error() string {
	return fmt.Sprintf("rename contract tags %s: %v", strings.Join(e.Tags, ", "), e.Err)
}

func (e *ContractTagRenameError) Unwrap() error { return e.Err }

type OperationsTagRenameError struct {
	Tag string
	Err error
}

func (e *OperationsTagRenameError) Error() string {
	return fmt.Sprintf("rename the tag %s: %v", e.Tag, e.Err)
}

func (e *OperationsTagRenameError) Unwrap() error { return e.Err }

type legacyContractTag struct {
	key string
	old string
}

func legacyPortugueseContractTags() []legacyContractTag {
	return []legacyContractTag{
		{key: ContractTagKey(domain.ContractEmployee), old: "Empregado"},
		{key: ContractTagKey(domain.ContractContractor), old: "Contratado"},
	}
}

func RenameContractTags(ctx context.Context, forum TagForum, ptBR TagNames) error {
	current, err := forum.Tags(ctx)
	if err != nil {
		return &ContractTagRenameError{
			Tags: legacyContractTagNames(),
			Err:  fmt.Errorf("read forum tags: %w", err),
		}
	}
	oldNames, newNames := legacyContractTagPairs(ptBR)
	renames, err := planRenamesFromPairs(current, oldNames, newNames)
	if err != nil {
		return &ContractTagRenameError{
			Tags: legacyContractTagNames(),
			Err:  err,
		}
	}
	if len(renames) == 0 {
		return nil
	}
	if err := forum.RenameTags(ctx, renames); err != nil {
		return &ContractTagRenameError{
			Tags: renameSourceNames(renames),
			Err:  err,
		}
	}
	return nil
}

func RenameOperationsTag(ctx context.Context, forum TagForum, names TagNames) error {
	old, shared := names.messages[AreaTagKey(domain.AreaDevops)], names.messages[OperationsTagKey]
	current, err := forum.Tags(ctx)
	if err != nil {
		return &OperationsTagRenameError{Tag: old, Err: fmt.Errorf("read forum tags: %w", err)}
	}
	renames, err := planRenamesFromPairs(current, []string{old}, []string{shared})
	if err != nil {
		return &OperationsTagRenameError{Tag: old, Err: err}
	}
	if len(renames) == 0 {
		return nil
	}
	if err := forum.RenameTags(ctx, renames); err != nil {
		return &OperationsTagRenameError{Tag: old, Err: err}
	}
	return nil
}

func legacyContractTagNames() []string {
	entries := legacyPortugueseContractTags()
	names := make([]string, len(entries))
	for i, entry := range entries {
		names[i] = entry.old
	}
	return names
}

func legacyContractTagPairs(ptBR TagNames) (oldNames, newNames []string) {
	entries := legacyPortugueseContractTags()
	oldNames = make([]string, len(entries))
	newNames = make([]string, len(entries))
	for i, entry := range entries {
		oldNames[i] = entry.old
		newNames[i] = ptBR.messages[entry.key]
	}
	return oldNames, newNames
}

func renameSourceNames(renames []TagRename) []string {
	names := make([]string, len(renames))
	for i, rename := range renames {
		names[i] = rename.From
	}
	return names
}

func PlanTagRenames(current []ForumTag, from, to TagNames) ([]TagRename, error) {
	return planRenamesFromPairs(current, from.All(), to.All())
}

func planRenamesFromPairs(current []ForumTag, oldNames, newNames []string) ([]TagRename, error) {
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

func renamedTags(current []ForumTag, renames []TagRename) []ForumTag {
	renamed := slices.Clone(current)
	for i, tag := range current {
		found := slices.IndexFunc(renames, func(rename TagRename) bool { return rename.From == tag.Name })
		if found >= 0 {
			renamed[i].Name = renames[found].To
		}
	}
	return renamed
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
