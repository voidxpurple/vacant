package testkit

import (
	"context"
	"fmt"
	"slices"

	"vacant/internal/app"
)

var _ app.GuideForum = (*FakeGuideForum)(nil)

type FakeGuidePost struct {
	ForumID  string
	Title    string
	Body     string
	Pinned   bool
	Archived bool
	Deleted  bool
	Missing  bool
}

type FakeGuideForum struct {
	posts              map[string]*FakeGuidePost
	nextID             int
	readMessageHistory bool
	readHistoryErr     error
	readThreadErr      error
	starterCheckErr    error
	createErr          error
	unarchiveErr       error
	editErr            error
	pinErr             error
	unpinErr           error
	calls              []string
}

func NewFakeGuideForum() *FakeGuideForum {
	return &FakeGuideForum{posts: map[string]*FakeGuidePost{}}
}

func (f *FakeGuideForum) Seed(id string, post FakeGuidePost) {
	copyPost := post
	f.posts[id] = &copyPost
}

func (f *FakeGuideForum) Post(id string) (FakeGuidePost, bool) {
	post, ok := f.posts[id]
	if !ok {
		return FakeGuidePost{}, false
	}
	return *post, true
}

func (f *FakeGuideForum) SetReadMessageHistory(allowed bool) {
	f.readMessageHistory = allowed
}

func (f *FakeGuideForum) FailReadHistoryWith(err error) { f.readHistoryErr = err }
func (f *FakeGuideForum) FailReadThreadWith(err error)  { f.readThreadErr = err }
func (f *FakeGuideForum) FailStarterWith(err error)     { f.starterCheckErr = err }
func (f *FakeGuideForum) FailCreateWith(err error)      { f.createErr = err }
func (f *FakeGuideForum) FailUnarchiveWith(err error)   { f.unarchiveErr = err }
func (f *FakeGuideForum) FailEditWith(err error)        { f.editErr = err }
func (f *FakeGuideForum) FailPinWith(err error)         { f.pinErr = err }
func (f *FakeGuideForum) FailUnpinWith(err error)       { f.unpinErr = err }

func (f *FakeGuideForum) Calls() []string {
	return slices.Clone(f.calls)
}

func (f *FakeGuideForum) ReadThread(_ context.Context, threadID string) (app.GuideThread, error) {
	f.calls = append(f.calls, "read-thread:"+threadID)
	if f.readThreadErr != nil {
		return app.GuideThread{}, f.readThreadErr
	}
	post, ok := f.posts[threadID]
	if !ok || post.Deleted {
		return app.GuideThread{}, &app.GuideDiscordError{Kind: app.GuideErrorUnknownThread, Status: 404, Code: 10003}
	}
	return app.GuideThread{ID: threadID, Pinned: post.Pinned, Archived: post.Archived}, nil
}

func (f *FakeGuideForum) HasReadMessageHistory(_ context.Context, forumID string) (bool, error) {
	f.calls = append(f.calls, "has-history:"+forumID)
	if f.readHistoryErr != nil {
		return false, f.readHistoryErr
	}
	return f.readMessageHistory, nil
}

func (f *FakeGuideForum) StarterMessageExists(_ context.Context, threadID string) (bool, error) {
	f.calls = append(f.calls, "read-message:"+threadID)
	if f.starterCheckErr != nil {
		return false, f.starterCheckErr
	}
	post, ok := f.posts[threadID]
	if !ok || post.Deleted {
		return false, &app.GuideDiscordError{Kind: app.GuideErrorUnknownThread, Status: 404, Code: 10003}
	}
	return !post.Missing, nil
}

func (f *FakeGuideForum) CreateGuide(_ context.Context, forumID, title, body string) (string, error) {
	f.calls = append(f.calls, "create:"+forumID)
	if f.createErr != nil {
		return "", f.createErr
	}
	var id string
	for {
		f.nextID++
		id = fmt.Sprintf("guide-%d", f.nextID)
		if _, taken := f.posts[id]; !taken {
			break
		}
	}
	f.posts[id] = &FakeGuidePost{ForumID: forumID, Title: title, Body: body}
	return id, nil
}

func (f *FakeGuideForum) UnarchiveThread(_ context.Context, threadID string) error {
	f.calls = append(f.calls, "unarchive:"+threadID)
	if f.unarchiveErr != nil {
		return f.unarchiveErr
	}
	post, ok := f.posts[threadID]
	if !ok || post.Deleted {
		return &app.GuideDiscordError{Kind: app.GuideErrorUnknownThread, Status: 404, Code: 10003}
	}
	post.Archived = false
	return nil
}

func (f *FakeGuideForum) EditGuide(_ context.Context, threadID, title, body string) error {
	f.calls = append(f.calls, "edit:"+threadID)
	if f.editErr != nil {
		return f.editErr
	}
	post, ok := f.posts[threadID]
	if !ok || post.Deleted {
		return &app.GuideDiscordError{Kind: app.GuideErrorUnknownThread, Status: 404, Code: 10003}
	}
	if post.Missing {
		return &app.GuideDiscordError{Kind: app.GuideErrorUnknownMessage, Status: 404, Code: 10008}
	}
	post.Title = title
	post.Body = body
	return nil
}

func (f *FakeGuideForum) PinThread(_ context.Context, threadID string) error {
	f.calls = append(f.calls, "pin:"+threadID)
	if f.pinErr != nil {
		return f.pinErr
	}
	post, ok := f.posts[threadID]
	if !ok || post.Deleted {
		return &app.GuideDiscordError{Kind: app.GuideErrorUnknownThread, Status: 404, Code: 10003}
	}
	post.Pinned = true
	return nil
}

func (f *FakeGuideForum) UnpinThread(_ context.Context, threadID string) error {
	f.calls = append(f.calls, "unpin:"+threadID)
	if f.unpinErr != nil {
		return f.unpinErr
	}
	post, ok := f.posts[threadID]
	if !ok || post.Deleted {
		return &app.GuideDiscordError{Kind: app.GuideErrorUnknownThread, Status: 404, Code: 10003}
	}
	post.Pinned = false
	return nil
}
