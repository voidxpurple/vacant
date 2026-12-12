package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"vacant/internal/domain"
)

const MaxForumTags = 20

var ErrTooManyTags = errors.New("too many forum tags")

type TooManyTagsError struct {
	Needed int
	Limit  int
	Extra  []string
}

func (e *TooManyTagsError) Error() string {
	return fmt.Sprintf("%v: the forum would need %d tags and holds at most %d; remove by hand: %s",
		ErrTooManyTags, e.Needed, e.Limit, strings.Join(e.Extra, ", "))
}

func (e *TooManyTagsError) Unwrap() error { return ErrTooManyTags }

type TagSyncReport struct {
	Created []string
	Extra   []string
}

type SyncTags struct {
	forum TagForum
}

func NewSyncTags(forum TagForum) *SyncTags {
	return &SyncTags{forum: forum}
}

func WantedTags() []string {
	areas, workModels, contracts := domain.Areas(), domain.WorkModels(), domain.ContractTypes()
	tags := make([]string, 0, len(areas)+len(workModels)+len(contracts))
	for _, area := range areas {
		tags = append(tags, string(area))
	}
	for _, workModel := range workModels {
		tags = append(tags, string(workModel))
	}
	for _, contract := range contracts {
		tags = append(tags, string(contract))
	}
	return tags
}

func (s *SyncTags) Run(ctx context.Context) (TagSyncReport, error) {
	current, err := s.forum.Tags(ctx)
	if err != nil {
		return TagSyncReport{}, fmt.Errorf("read forum tags: %w", err)
	}
	wanted := WantedTags()
	var report TagSyncReport
	for _, name := range wanted {
		if !slices.Contains(current, name) {
			report.Created = append(report.Created, name)
		}
	}
	for _, name := range current {
		if !slices.Contains(wanted, name) {
			report.Extra = append(report.Extra, name)
		}
	}
	if needed := len(current) + len(report.Created); needed > MaxForumTags {
		return TagSyncReport{}, &TooManyTagsError{Needed: needed, Limit: MaxForumTags, Extra: report.Extra}
	}
	if len(report.Created) == 0 {
		return report, nil
	}
	if err := s.forum.AddTags(ctx, report.Created); err != nil {
		return TagSyncReport{}, fmt.Errorf("add %d forum tags: %w", len(report.Created), err)
	}
	return report, nil
}
