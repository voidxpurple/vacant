package discord_test

import (
	"errors"
	"testing"

	"vacant/internal/adapters/discord"
	"vacant/internal/app"
	"vacant/internal/testkit"
)

func setupCommandFor(inspector app.ForumInspector, forum app.TagForum) discord.Command {
	return discord.NewSetupCommand(app.NewSetupForum(inspector, app.NewSyncTags(forum)))
}

func TestSetupCommandIsNamedSetup(t *testing.T) {
	command := setupCommandFor(testkit.NewFakeForumInspector(), testkit.NewFakeTagForum())

	if command.Name != "setup" || command.Handler == nil {
		t.Fatalf("command = %+v, want setup with a handler", command)
	}
}

func TestSetupCommandSummarizesTheTagsItCreatedInAFreshForum(t *testing.T) {
	forum := testkit.NewFakeTagForum()
	command := setupCommandFor(testkit.NewFakeForumInspector(), forum)

	reply, err := command.Handler(t.Context(), discord.Call{})
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}

	if reply.Key != discord.MessageSetupDone {
		t.Fatalf("reply key = %q, want %q", reply.Key, discord.MessageSetupDone)
	}
	if reply.Values["created"] != "19" || reply.Values["total"] != "19" {
		t.Fatalf("values = %v, want 19 created of 19", reply.Values)
	}
	if len(forum.TagNames()) != 19 {
		t.Fatalf("forum has %d tags, want 19", len(forum.TagNames()))
	}
}

func TestSetupCommandRunTwiceChangesNothingTheSecondTime(t *testing.T) {
	forum := testkit.NewFakeTagForum()
	command := setupCommandFor(testkit.NewFakeForumInspector(), forum)
	first, err := command.Handler(t.Context(), discord.Call{})
	if err != nil || first.Values["created"] != "19" {
		t.Fatalf("first Handler = %+v, %v; want 19 created", first, err)
	}

	reply, err := command.Handler(t.Context(), discord.Call{})
	if err != nil {
		t.Fatalf("second Handler: %v", err)
	}

	if reply.Values["created"] != "0" || forum.AddCalls() != 1 || len(forum.TagNames()) != 19 {
		t.Fatalf("second run = %v, %d adds, %d tags; want 0 created, 1 add, 19 tags",
			reply.Values, forum.AddCalls(), len(forum.TagNames()))
	}
}

func TestSetupCommandListsEveryMissingPermission(t *testing.T) {
	forum := testkit.NewFakeTagForum()
	command := setupCommandFor(testkit.NewFakeForumInspector("ViewChannel", "ManageChannels"), forum)

	reply, err := command.Handler(t.Context(), discord.Call{})
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}

	if reply.Key != discord.MessageSetupMissing || reply.Values["permissions"] != "ViewChannel, ManageChannels" {
		t.Fatalf("reply = %+v, want the missing permissions listed", reply)
	}
	if forum.AddCalls() != 0 {
		t.Fatalf("AddTags called %d times, want 0", forum.AddCalls())
	}
}

func TestSetupCommandReportsTheExtraTagsItKept(t *testing.T) {
	command := setupCommandFor(testkit.NewFakeForumInspector(), testkit.NewFakeTagForum("legacy"))

	reply, err := command.Handler(t.Context(), discord.Call{})
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}

	if reply.Key != discord.MessageSetupDoneExtra || reply.Values["extra"] != "legacy" {
		t.Fatalf("reply = %+v, want the extra tags named", reply)
	}
	if reply.Values["created"] != "19" {
		t.Fatalf("created = %q, want 19", reply.Values["created"])
	}
}

func TestSetupCommandNamesTheTagsToRemoveWhenTheForumIsFull(t *testing.T) {
	forum := testkit.NewFakeTagForum("legacy-1", "legacy-2", "backend")
	command := setupCommandFor(testkit.NewFakeForumInspector(), forum)

	reply, err := command.Handler(t.Context(), discord.Call{})
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}

	if reply.Key != discord.MessageSetupTooMany || reply.Values["extra"] != "legacy-1, legacy-2" {
		t.Fatalf("reply = %+v, want the tags to remove named", reply)
	}
	if forum.AddCalls() != 0 {
		t.Fatalf("AddTags called %d times, want 0", forum.AddCalls())
	}
}

func TestSetupCommandSaysWhenTheChannelIsNotAForum(t *testing.T) {
	inspector := testkit.NewFakeForumInspector()
	inspector.FailWith(discord.ErrNotAForum)
	command := setupCommandFor(inspector, testkit.NewFakeTagForum())

	reply, err := command.Handler(t.Context(), discord.Call{})
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}

	if reply.Key != discord.MessageSetupNotForum {
		t.Fatalf("reply key = %q, want %q", reply.Key, discord.MessageSetupNotForum)
	}
}

func TestSetupCommandReturnsAnyOtherFailure(t *testing.T) {
	boom := errors.New("boom")
	inspector := testkit.NewFakeForumInspector()
	inspector.FailWith(boom)
	command := setupCommandFor(inspector, testkit.NewFakeTagForum())

	reply, err := command.Handler(t.Context(), discord.Call{})

	if !errors.Is(err, boom) || reply.Key != "" {
		t.Fatalf("Handler = %+v, %v; want the failure", reply, err)
	}
}
