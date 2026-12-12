package app

import (
	"context"
	"fmt"
)

type SetupReport struct {
	Missing []string
	Tags    TagSyncReport
}

type SetupForum struct {
	inspector ForumInspector
	tags      *SyncTags
}

func NewSetupForum(inspector ForumInspector, tags *SyncTags) *SetupForum {
	return &SetupForum{inspector: inspector, tags: tags}
}

func (s *SetupForum) Run(ctx context.Context) (SetupReport, error) {
	missing, err := s.inspector.MissingPermissions(ctx)
	if err != nil {
		return SetupReport{}, fmt.Errorf("inspect the forum: %w", err)
	}
	if len(missing) > 0 {
		return SetupReport{Missing: missing}, nil
	}
	tags, err := s.tags.Run(ctx)
	if err != nil {
		return SetupReport{}, fmt.Errorf("sync the forum tags: %w", err)
	}
	return SetupReport{Tags: tags}, nil
}
