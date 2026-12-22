package testkit

import (
	"context"
	"fmt"
	"slices"

	"vacant/internal/app"
)

var _ app.LogChannelSetup = (*FakeLogChannelSetup)(nil)

type CreatedLogChannel struct {
	GuildID string
	Name    string
}

type FakeLogChannelSetup struct {
	nextIDs    []string
	existing   map[string]bool
	unreadable map[string]error
	missing    []string
	permErr    error
	createErr  error
	created    []CreatedLogChannel
	checked    []string
}

func NewFakeLogChannelSetup(ids ...string) *FakeLogChannelSetup {
	if len(ids) == 0 {
		ids = []string{"log-1"}
	}
	return &FakeLogChannelSetup{
		nextIDs:    slices.Clone(ids),
		existing:   map[string]bool{},
		unreadable: map[string]error{},
	}
}

func (f *FakeLogChannelSetup) AddChannel(id string) {
	f.existing[id] = true
}

func (f *FakeLogChannelSetup) RemoveChannel(id string) {
	delete(f.existing, id)
}

func (f *FakeLogChannelSetup) FailChannel(id string, err error) {
	f.unreadable[id] = err
}

func (f *FakeLogChannelSetup) SetMissingPermissions(perms ...string) {
	f.missing = slices.Clone(perms)
}

func (f *FakeLogChannelSetup) FailPermissionsWith(err error) {
	f.permErr = err
}

func (f *FakeLogChannelSetup) FailCreateWith(err error) {
	f.createErr = err
}

func (f *FakeLogChannelSetup) ChannelExists(_ context.Context, channelID string) (bool, error) {
	f.checked = append(f.checked, channelID)
	if err, ok := f.unreadable[channelID]; ok {
		return false, err
	}
	return f.existing[channelID], nil
}

func (f *FakeLogChannelSetup) MissingPermissions(_ context.Context, _ string) ([]string, error) {
	if f.permErr != nil {
		return nil, f.permErr
	}
	return slices.Clone(f.missing), nil
}

func (f *FakeLogChannelSetup) CreateLogChannel(_ context.Context, guildID, name string) (string, error) {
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
	f.created = append(f.created, CreatedLogChannel{GuildID: guildID, Name: name})
	return id, nil
}

func (f *FakeLogChannelSetup) Created() []CreatedLogChannel {
	return slices.Clone(f.created)
}

func (f *FakeLogChannelSetup) Checked() []string {
	return slices.Clone(f.checked)
}
