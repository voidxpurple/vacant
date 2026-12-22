package discord_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/disgoorg/disgo/discord"

	adapter "vacant/internal/adapters/discord"
	"vacant/internal/app"
	"vacant/internal/testkit"
)

const (
	setupGuild = "1"
	setupForum = "1000"
)

type setupCommandHarness struct {
	store   *testkit.FakeSetupRecords
	opener  *testkit.FakeForumOpener
	creator *testkit.FakeForumCreator
	forum   *testkit.FakeTagForum

	registrar *testkit.FakeCommandRegistrar
	command   adapter.Command
}

func newSetupCommandHarness(t *testing.T, inspector app.ForumInspector, tags ...string) *setupCommandHarness {
	t.Helper()
	h := &setupCommandHarness{
		store:  testkit.NewFakeSetupRecords(),
		opener: testkit.NewFakeForumOpener(),
		forum:  testkit.NewFakeTagForum(tags...),
	}
	h.opener.Add(setupForum, inspector, h.forum)
	h.creator = testkit.NewFakeForumCreator(h.opener, "77")
	english := testkit.TagMessages()
	english[app.ForumNameKey] = "jobs"
	portuguese := testkit.PrefixedTagMessages("pt-")
	portuguese[app.ForumNameKey] = "vagas"
	setup, err := app.NewSetupForum(h.store, h.opener, h.creator, map[string]app.Messages{
		app.LocaleEnglish:    english,
		app.LocalePortuguese: portuguese,
	}, testkit.TagEmoji(t))
	if err != nil {
		t.Fatalf("NewSetupForum: %v", err)
	}
	h.registrar = testkit.NewFakeCommandRegistrar()
	h.command = adapter.NewSetupCommand(setup, h.registrar)
	return h
}

func (h *setupCommandHarness) run(t *testing.T, call adapter.Call) adapter.Reply {
	t.Helper()
	reply, err := h.command.Handler(t.Context(), call)
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}
	return reply
}

func (h *setupCommandHarness) recorded(t *testing.T) app.SetupRecord {
	t.Helper()
	record, found, err := h.store.ReadSetup(t.Context())
	if err != nil {
		t.Fatalf("ReadSetup: %v", err)
	}
	if !found {
		return app.SetupRecord{}
	}
	return record
}

func (h *setupCommandHarness) hasRecord(t *testing.T) bool {
	return h.recorded(t) != app.SetupRecord{}
}

func forumCall() adapter.Call {
	return adapter.Call{GuildID: setupGuild, Options: map[string]string{adapter.OptionForum: setupForum}}
}

func TestSetupCommandIsNamedSetupWithTheForumAndLocaleOptions(t *testing.T) {
	command := newSetupCommandHarness(t, testkit.NewFakeForumInspector()).command

	if command.Name != "setup" || command.Handler == nil {
		t.Fatalf("command = %+v, want setup with a handler", command)
	}
	want := []adapter.Option{
		{Name: "forum", ChannelTypes: []discord.ChannelType{discord.ChannelTypeGuildForum}},
		{Name: "locale", Choices: []string{app.LocalePortuguese, app.LocaleEnglish}},
	}
	if len(command.Options) != 2 ||
		command.Options[0].Name != want[0].Name || !slices.Equal(command.Options[0].ChannelTypes, want[0].ChannelTypes) ||
		command.Options[1].Name != want[1].Name || !slices.Equal(command.Options[1].Choices, want[1].Choices) {
		t.Fatalf("options = %+v, want %+v", command.Options, want)
	}
}

func TestSetupCommandSummarizesTheTagsItCreatedInAFreshForum(t *testing.T) {
	h := newSetupCommandHarness(t, testkit.NewFakeForumInspector())

	reply := h.run(t, forumCall())

	if reply.Key != adapter.MessageSetupDone {
		t.Fatalf("reply key = %q, want %q", reply.Key, adapter.MessageSetupDone)
	}
	if reply.Values["created"] != "20" || reply.Values["total"] != "20" {
		t.Fatalf("values = %v, want 20 created of 20", reply.Values)
	}
	record, found, err := h.store.ReadSetup(t.Context())
	want := app.SetupRecord{GuildID: setupGuild, ForumID: setupForum, Locale: app.LocaleEnglish}
	if err != nil || !found || record != want {
		t.Fatalf("record = %+v, %v, %v; want %+v", record, found, err, want)
	}
}

func TestSetupCommandRegistersTheCommandsOnceForTheGuildWithTheRecordedLocale(t *testing.T) {
	h := newSetupCommandHarness(t, testkit.NewFakeForumInspector())
	call := forumCall()
	call.Options[adapter.OptionLocale] = app.LocalePortuguese

	reply := h.run(t, call)

	want := []testkit.RegisteredCommands{{Locale: app.LocalePortuguese, GuildID: setupGuild}}
	if got := h.registrar.Calls(); !slices.Equal(got, want) {
		t.Fatalf("registrations = %v, want %v", got, want)
	}
	if reply.Key != adapter.MessageSetupDone {
		t.Fatalf("reply = %+v, want %q", reply, adapter.MessageSetupDone)
	}
}

func TestSetupCommandRegistersInTheRecordedLocaleWhenNoneIsGiven(t *testing.T) {
	h := newSetupCommandHarness(t, testkit.NewFakeForumInspector())
	first := forumCall()
	first.Options[adapter.OptionLocale] = app.LocalePortuguese
	h.run(t, first)

	h.run(t, adapter.Call{GuildID: setupGuild})

	got := h.registrar.Calls()
	if len(got) != 2 || got[1].Locale != app.LocalePortuguese {
		t.Fatalf("registrations = %v, want the second in pt-BR", got)
	}
}

func TestSetupCommandKeepsTheRecordAndNamesTheErrorWhenTheRegistrationFails(t *testing.T) {
	h := newSetupCommandHarness(t, testkit.NewFakeForumInspector())
	h.registrar.FailWith(errors.New("50001 Missing Access"))
	call := forumCall()
	call.Options[adapter.OptionLocale] = app.LocalePortuguese

	reply := h.run(t, call)

	if reply.Key != adapter.MessageSetupCommandsFailed || !strings.Contains(reply.Values["error"], "50001 Missing Access") {
		t.Fatalf("reply = %+v, want commands_failed naming the Discord error", reply)
	}
	want := app.SetupRecord{GuildID: setupGuild, ForumID: setupForum, Locale: app.LocalePortuguese}
	if record := h.recorded(t); record != want {
		t.Fatalf("record = %+v, want %+v", record, want)
	}
}

func TestSetupCommandDoesNotRegisterWhenSetupDoesNotEndWell(t *testing.T) {
	h := newSetupCommandHarness(t, testkit.NewFakeForumInspector("Manage Channels"))

	h.run(t, forumCall())

	if got := h.registrar.Calls(); len(got) != 0 {
		t.Fatalf("registrations = %v, want none", got)
	}
}

func TestSetupCommandRunTwiceChangesNothingTheSecondTime(t *testing.T) {
	h := newSetupCommandHarness(t, testkit.NewFakeForumInspector())
	if first := h.run(t, forumCall()); first.Values["created"] != "20" {
		t.Fatalf("first reply = %+v, want 20 created", first)
	}

	reply := h.run(t, adapter.Call{GuildID: setupGuild})

	if reply.Values["created"] != "0" || h.forum.AddCalls() != 1 || len(h.forum.TagNames()) != 20 {
		t.Fatalf("second run = %v, %d adds, %d tags; want 0 created, 1 add, 20 tags",
			reply.Values, h.forum.AddCalls(), len(h.forum.TagNames()))
	}
}

func TestSetupCommandRecordsTheLocaleOption(t *testing.T) {
	h := newSetupCommandHarness(t, testkit.NewFakeForumInspector())
	call := forumCall()
	call.Options[adapter.OptionLocale] = app.LocalePortuguese

	h.run(t, call)

	if record := h.recorded(t); record.Locale != app.LocalePortuguese {
		t.Fatalf("record locale = %q, want pt-BR", record.Locale)
	}
}

func TestSetupCommandWithNoForumAndNoRecordCreatesTheForumAndRecordsIt(t *testing.T) {
	h := newSetupCommandHarness(t, testkit.NewFakeForumInspector())

	reply := h.run(t, adapter.Call{GuildID: setupGuild})

	if reply.Key != adapter.MessageSetupDone {
		t.Fatalf("reply = %+v, want %q", reply, adapter.MessageSetupDone)
	}
	if got := h.creator.Created(); !slices.Equal(got, []testkit.CreatedForum{{GuildID: setupGuild, Name: "jobs"}}) {
		t.Fatalf("created forums = %v, want one named jobs", got)
	}
	if record := h.recorded(t); record.ForumID != "77" {
		t.Fatalf("record = %+v, want the created forum", record)
	}
}

func TestSetupCommandAnswersForumRefusedWithTheDiscordReasonAndRecordsNothing(t *testing.T) {
	h := newSetupCommandHarness(t, testkit.NewFakeForumInspector())
	h.creator.FailWith(&app.ForumRefusedError{Code: 50013, Message: "Missing Permissions"})

	reply := h.run(t, adapter.Call{GuildID: setupGuild})

	if reply.Key != adapter.MessageSetupForumRefused || reply.Values["reason"] != "50013 Missing Permissions" {
		t.Fatalf("reply = %+v, want forum_refused naming the Discord error", reply)
	}
	if h.hasRecord(t) {
		t.Fatal("setup recorded a forum after the refusal")
	}
}

func TestSetupCommandAnswersForumRefusedNamingTheCommunityReason(t *testing.T) {
	h := newSetupCommandHarness(t, testkit.NewFakeForumInspector())
	h.creator.FailWith(&app.ForumRefusedError{NotCommunity: true})

	reply := h.run(t, adapter.Call{GuildID: setupGuild})

	if reply.Key != adapter.MessageSetupForumRefused ||
		reply.Localized["reason"] != adapter.MessageSetupReasonCommunity {
		t.Fatalf("reply = %+v, want forum_refused with the Community reason", reply)
	}
	if h.hasRecord(t) {
		t.Fatal("setup recorded a forum after the refusal")
	}
}

func TestSetupCommandInAnotherGuildAnswersOtherGuildAndChangesNothing(t *testing.T) {
	h := newSetupCommandHarness(t, testkit.NewFakeForumInspector())
	h.run(t, forumCall())
	other := forumCall()
	other.GuildID = "2"

	reply := h.run(t, other)

	if reply.Key != adapter.MessageSetupOtherGuild {
		t.Fatalf("reply key = %q, want %q", reply.Key, adapter.MessageSetupOtherGuild)
	}
	if record := h.recorded(t); record.GuildID != setupGuild {
		t.Fatalf("record = %+v, want the first guild", record)
	}
}

func TestSetupCommandListsEveryMissingPermission(t *testing.T) {
	h := newSetupCommandHarness(t, testkit.NewFakeForumInspector("ViewChannel", "ManageChannels"))

	reply := h.run(t, forumCall())

	if reply.Key != adapter.MessageSetupMissing || reply.Values["permissions"] != "ViewChannel, ManageChannels" {
		t.Fatalf("reply = %+v, want the missing permissions listed", reply)
	}
	if h.hasRecord(t) || h.forum.AddCalls() != 0 {
		t.Fatal("setup recorded or added tags after a failed check")
	}
}

func TestSetupCommandNamesTheTagsToRemoveWhenTheForumIsFull(t *testing.T) {
	h := newSetupCommandHarness(t, testkit.NewFakeForumInspector(), "legacy-1", "legacy-2", "T-backend")

	reply := h.run(t, forumCall())

	if reply.Key != adapter.MessageSetupTooMany || reply.Values["extra"] != "legacy-1, legacy-2" {
		t.Fatalf("reply = %+v, want the tags to remove named", reply)
	}
	if h.hasRecord(t) || h.forum.AddCalls() != 0 {
		t.Fatal("setup recorded or added tags after a failed check")
	}
}

func TestSetupCommandNamesTheTagsThatWouldGetTheSameNameOnALocaleChange(t *testing.T) {
	h := newSetupCommandHarness(t, testkit.NewFakeForumInspector(), "pt-T-backend", "T-backend")
	record, err := app.NewSetupRecord(setupGuild, setupForum, app.LocalePortuguese)
	if err != nil {
		t.Fatalf("NewSetupRecord: %v", err)
	}
	if err := h.store.WriteSetup(t.Context(), record); err != nil {
		t.Fatalf("WriteSetup: %v", err)
	}
	call := forumCall()
	call.Options[adapter.OptionLocale] = app.LocaleEnglish

	reply := h.run(t, call)

	if reply.Key != adapter.MessageSetupTagCollision || reply.Values["tags"] != "T-backend" {
		t.Fatalf("reply = %+v, want the colliding tags named", reply)
	}
	if h.forum.RenameCalls() != 0 || h.recorded(t).Locale != app.LocalePortuguese {
		t.Fatal("setup renamed or recorded after a failed check")
	}
}

func TestSetupCommandSaysWhenTheChannelIsNotAForum(t *testing.T) {
	inspector := testkit.NewFakeForumInspector()
	inspector.FailWith(adapter.ErrNotAForum)
	h := newSetupCommandHarness(t, inspector)

	reply := h.run(t, forumCall())

	if reply.Key != adapter.MessageSetupNotForum {
		t.Fatalf("reply key = %q, want %q", reply.Key, adapter.MessageSetupNotForum)
	}
}

func TestSetupCommandReturnsAnyOtherFailure(t *testing.T) {
	boom := errors.New("boom")
	inspector := testkit.NewFakeForumInspector()
	inspector.FailWith(boom)
	h := newSetupCommandHarness(t, inspector)

	reply, err := h.command.Handler(t.Context(), forumCall())

	if !errors.Is(err, boom) || reply.Key != "" {
		t.Fatalf("Handler = %+v, %v; want the failure", reply, err)
	}
}

func TestRequireSetupAnswersNeededUntilThereIsARecord(t *testing.T) {
	store := testkit.NewFakeSetupRecords()
	ran := 0
	inner := adapter.Command{Name: "preview", Handler: func(context.Context, adapter.Call) (adapter.Reply, error) {
		ran++
		return adapter.Reply{Key: adapter.MessagePreviewDone}, nil
	}}
	gated := adapter.RequireSetup(store, inner)

	reply, err := gated.Handler(t.Context(), adapter.Call{})
	if err != nil || reply.Key != adapter.MessageSetupNeeded || ran != 0 {
		t.Fatalf("before setup = %+v, %v, ran %d; want the needed reply and no run", reply, err, ran)
	}
	record, err := app.NewSetupRecord(setupGuild, setupForum, app.LocaleEnglish)
	if err != nil {
		t.Fatalf("NewSetupRecord: %v", err)
	}
	if err := store.WriteSetup(t.Context(), record); err != nil {
		t.Fatalf("WriteSetup: %v", err)
	}
	reply, err = gated.Handler(t.Context(), adapter.Call{})
	if err != nil || reply.Key != adapter.MessagePreviewDone || ran != 1 || gated.Name != "preview" {
		t.Fatalf("after setup = %+v, %v, ran %d; want the command to run", reply, err, ran)
	}
}

func TestRequireSetupReturnsAStoreFailure(t *testing.T) {
	store := testkit.NewFakeSetupRecords()
	store.FailWith(errBoom)
	gated := adapter.RequireSetup(store, adapter.Command{Name: "preview", Handler: func(context.Context, adapter.Call) (adapter.Reply, error) {
		return adapter.Reply{}, nil
	}})

	if reply, err := gated.Handler(t.Context(), adapter.Call{}); !errors.Is(err, errBoom) || reply.Key != "" {
		t.Fatalf("Handler error = %v, want the store failure", err)
	}
}

func newSetupCommandWithLog(t *testing.T, logSetup app.LogChannelSetup) *setupCommandHarness {
	t.Helper()
	h := &setupCommandHarness{
		store:  testkit.NewFakeSetupRecords(),
		opener: testkit.NewFakeForumOpener(),
		forum:  testkit.NewFakeTagForum(),
	}
	h.opener.Add(setupForum, testkit.NewFakeForumInspector(), h.forum)
	h.creator = testkit.NewFakeForumCreator(h.opener, "77")
	english := testkit.TagMessages()
	english[app.ForumNameKey] = "jobs"
	english[app.LogChannelNameKey] = "vacant-log"
	portuguese := testkit.PrefixedTagMessages("pt-")
	portuguese[app.ForumNameKey] = "vagas"
	portuguese[app.LogChannelNameKey] = "log-vacant"
	setup, err := app.NewSetupForum(h.store, h.opener, h.creator, map[string]app.Messages{
		app.LocaleEnglish:    english,
		app.LocalePortuguese: portuguese,
	}, testkit.TagEmoji(t), app.WithLogChannelSetup(logSetup))
	if err != nil {
		t.Fatalf("NewSetupForum: %v", err)
	}
	h.registrar = testkit.NewFakeCommandRegistrar()
	h.command = adapter.NewSetupCommand(setup, h.registrar)
	return h
}

func TestSetupCommandAddsLogMissingNoteAndEndsWell(t *testing.T) {
	logSetup := testkit.NewFakeLogChannelSetup("log-1")
	logSetup.SetMissingPermissions("ViewChannel", "ManageChannels")
	h := newSetupCommandWithLog(t, logSetup)

	reply := h.run(t, forumCall())

	if reply.Key != adapter.MessageSetupDone {
		t.Fatalf("reply key = %q, want %q", reply.Key, adapter.MessageSetupDone)
	}
	if len(reply.Extra) != 1 || reply.Extra[0].Key != adapter.MessageSetupLogMissing ||
		reply.Extra[0].Values["permissions"] != "ViewChannel, ManageChannels" {
		t.Fatalf("reply extra = %+v, want MessageSetupLogMissing naming ViewChannel, ManageChannels", reply.Extra)
	}
}

func TestSetupCommandAddsLogRefusedNoteAndEndsWell(t *testing.T) {
	logSetup := testkit.NewFakeLogChannelSetup("log-1")
	logSetup.FailCreateWith(errors.New("50013 Missing Permissions"))
	h := newSetupCommandWithLog(t, logSetup)

	reply := h.run(t, forumCall())

	if reply.Key != adapter.MessageSetupDone {
		t.Fatalf("reply key = %q, want %q", reply.Key, adapter.MessageSetupDone)
	}
	if len(reply.Extra) != 1 || reply.Extra[0].Key != adapter.MessageSetupLogRefused ||
		!strings.Contains(reply.Extra[0].Values["error"], "50013 Missing Permissions") {
		t.Fatalf("reply extra = %+v, want MessageSetupLogRefused naming 50013 Missing Permissions", reply.Extra)
	}
}
