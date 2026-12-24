package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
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
	Wanted  int
}

type SyncTags struct {
	forum TagForum
	names TagNames
	emoji TagEmoji
}

func NewSyncTags(forum TagForum, names TagNames, emoji TagEmoji) *SyncTags {
	return &SyncTags{forum: forum, names: names, emoji: emoji}
}

type tagSyncPlan struct {
	create []ForumTag
	fill   []ForumTag
	needed int
	report TagSyncReport
}

func (s *SyncTags) Run(ctx context.Context) (TagSyncReport, error) {
	current, err := s.forum.Tags(ctx)
	if err != nil {
		return TagSyncReport{}, fmt.Errorf("read forum tags: %w", err)
	}
	plan := s.plan(current)
	if err := plan.checkRoom(); err != nil {
		return TagSyncReport{}, err
	}
	if len(plan.create) > 0 {
		if err := s.forum.AddTags(ctx, plan.create); err != nil {
			return TagSyncReport{}, fmt.Errorf("add %d forum tags: %w", len(plan.create), err)
		}
	}
	if len(plan.fill) > 0 {
		if err := s.forum.SetEmoji(ctx, plan.fill); err != nil {
			return TagSyncReport{}, fmt.Errorf("set the emoji of %d forum tags: %w", len(plan.fill), err)
		}
	}
	return plan.report, nil
}

func (s *SyncTags) plan(current []ForumTag) tagSyncPlan {
	wanted := s.names.Tags(s.emoji)
	plan := tagSyncPlan{report: TagSyncReport{Wanted: len(wanted)}}
	for _, tag := range wanted {
		found := slices.IndexFunc(current, func(have ForumTag) bool { return have.Name == tag.Name })
		switch {
		case found < 0:
			plan.create = append(plan.create, tag)
			plan.report.Created = append(plan.report.Created, tag.Name)
		case !current[found].HasEmoji:
			plan.fill = append(plan.fill, tag)
		}
	}
	for _, have := range current {
		if !slices.ContainsFunc(wanted, func(tag ForumTag) bool { return tag.Name == have.Name }) {
			plan.report.Extra = append(plan.report.Extra, have.Name)
		}
	}
	plan.needed = len(current) + len(plan.create)
	return plan
}

func (p tagSyncPlan) checkRoom() error {
	if p.needed > MaxForumTags {
		return &TooManyTagsError{Needed: p.needed, Limit: MaxForumTags, Extra: p.report.Extra}
	}
	return nil
}
