package testkit

import (
	"context"
	"slices"

	"vacant/internal/app"
)

var _ app.ForumCreator = (*FakeForumCreator)(nil)

type CreatedForum struct {
	GuildID string
	Name    string
}

type FakeForumCreator struct {
	opener  *FakeForumOpener
	forumID string
	created []CreatedForum
	err     error
}

func NewFakeForumCreator(opener *FakeForumOpener, forumID string) *FakeForumCreator {
	return &FakeForumCreator{opener: opener, forumID: forumID}
}

func (c *FakeForumCreator) FailWith(err error) { c.err = err }

func (c *FakeForumCreator) CreateForum(_ context.Context, guildID, name string) (string, error) {
	if c.err != nil {
		return "", c.err
	}
	c.created = append(c.created, CreatedForum{GuildID: guildID, Name: name})
	if c.opener != nil {
		c.opener.Add(c.forumID, NewFakeForumInspector(), NewFakeTagForum())
	}
	return c.forumID, nil
}

func (c *FakeForumCreator) Created() []CreatedForum { return slices.Clone(c.created) }
