package testkit

import (
	"fmt"
	"slices"

	"vacant/internal/app"
)

var _ app.ForumOpener = (*FakeForumOpener)(nil)

type FakeForumOpener struct {
	inspectors map[string]app.ForumInspector
	forums     map[string]app.TagForum
	opened     []string
}

func NewFakeForumOpener() *FakeForumOpener {
	return &FakeForumOpener{
		inspectors: map[string]app.ForumInspector{},
		forums:     map[string]app.TagForum{},
	}
}

func (o *FakeForumOpener) Add(forumID string, inspector app.ForumInspector, forum app.TagForum) {
	o.inspectors[forumID] = inspector
	o.forums[forumID] = forum
}

func (o *FakeForumOpener) OpenForum(forumID string) (app.ForumInspector, app.TagForum, error) {
	o.opened = append(o.opened, forumID)
	inspector, found := o.inspectors[forumID]
	if !found {
		return nil, nil, fmt.Errorf("fake forum opener: no forum %q", forumID)
	}
	return inspector, o.forums[forumID], nil
}

func (o *FakeForumOpener) Opened() []string { return slices.Clone(o.opened) }
