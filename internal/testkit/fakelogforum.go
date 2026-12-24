package testkit

import (
	"context"
	"fmt"
	"slices"

	"vacant/internal/app"
)

var _ app.LogForumSetup = (*FakeLogForumSetup)(nil)

type CreatedLogForum struct {
	GuildID string
	Name    string
}

type FakeLogForumSetup struct {
	nextIDs    []string
	existing   map[string]bool
	unreadable map[string]error
	missing    []string
	permErr    error
	createErr  error
	created    []CreatedLogForum
	checked    []string
}

func NewFakeLogForumSetup(ids ...string) *FakeLogForumSetup {
	if len(ids) == 0 {
		ids = []string{"log-1"}
	}
	return &FakeLogForumSetup{
		nextIDs:    slices.Clone(ids),
		existing:   map[string]bool{},
		unreadable: map[string]error{},
	}
}

func (f *FakeLogForumSetup) AddForum(id string) {
	f.existing[id] = true
}

func (f *FakeLogForumSetup) RemoveForum(id string) {
	delete(f.existing, id)
}

func (f *FakeLogForumSetup) FailForum(id string, err error) {
	f.unreadable[id] = err
}

func (f *FakeLogForumSetup) SetMissingPermissions(perms ...string) {
	f.missing = slices.Clone(perms)
}

func (f *FakeLogForumSetup) FailPermissionsWith(err error) {
	f.permErr = err
}

func (f *FakeLogForumSetup) FailCreateWith(err error) {
	f.createErr = err
}

func (f *FakeLogForumSetup) ForumExists(_ context.Context, channelID string) (bool, error) {
	f.checked = append(f.checked, channelID)
	if err, ok := f.unreadable[channelID]; ok {
		return false, err
	}
	return f.existing[channelID], nil
}

func (f *FakeLogForumSetup) MissingPermissions(_ context.Context, _ string) ([]string, error) {
	if f.permErr != nil {
		return nil, f.permErr
	}
	return slices.Clone(f.missing), nil
}

func (f *FakeLogForumSetup) CreateLogForum(_ context.Context, guildID, name string) (string, error) {
	if f.createErr != nil {
		return "", f.createErr
	}
	var id string
	if len(f.nextIDs) > 0 {
		id = f.nextIDs[0]
		f.nextIDs = f.nextIDs[1:]
	} else {
		id = fmt.Sprintf("log-%d", len(f.created)+1)
	}
	f.existing[id] = true
	f.created = append(f.created, CreatedLogForum{GuildID: guildID, Name: name})
	return id, nil
}

func (f *FakeLogForumSetup) Created() []CreatedLogForum {
	return slices.Clone(f.created)
}

func (f *FakeLogForumSetup) Checked() []string {
	return slices.Clone(f.checked)
}
