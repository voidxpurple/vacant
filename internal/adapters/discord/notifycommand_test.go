package discord_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	disgo "github.com/disgoorg/disgo/discord"

	adapter "vacant/internal/adapters/discord"
	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

type sentNotifyDM struct {
	userID  string
	message string
}

type fakeNotifySender struct {
	sent []sentNotifyDM
	err  error
}

func (f *fakeNotifySender) SendDM(_ context.Context, userID, message string) error {
	if f.err != nil {
		return f.err
	}
	f.sent = append(f.sent, sentNotifyDM{userID: userID, message: message})
	return nil
}

func testNotifyPolicy(t *testing.T) domain.LanguagePolicy {
	t.Helper()
	policy, err := domain.NewLanguagePolicy(
		[]domain.ProgrammingLanguage{domain.LanguagePHP, domain.LanguageRuby},
		nil,
	)
	if err != nil {
		t.Fatalf("NewLanguagePolicy: %v", err)
	}
	return policy
}

func newNotifyCommandsHarness(t *testing.T, locale string) (
	*adapter.Commands,
	*discordRecorder,
	*testkit.FakeMemberFilterStore,
	*fakeNotifySender,
) {
	t.Helper()
	recorder := &discordRecorder{t: t}
	srv := testkit.NewServer(t, recorder)
	allBundles := bundles(t)
	store := testkit.NewFakeMemberFilterStore()
	sender := &fakeNotifySender{}
	notify, err := app.NewNotify(store, sender, allBundles, testNotifyPolicy(t), nil)
	if err != nil {
		t.Fatalf("NewNotify: %v", err)
	}
	cmds, err := adapter.NewNotifyCommands(notify, allBundles)
	if err != nil {
		t.Fatalf("NewNotifyCommands: %v", err)
	}
	commands, err := adapter.NewCommands(applicationID, locale, allBundles, clientFor(srv.URL), clientFor(srv.URL), cmds...)
	if err != nil {
		t.Fatalf("NewCommands: %v", err)
	}
	return commands, recorder, store, sender
}

func TestNotifyCommandsDeclareSetShowClearPublicWithIncludeNoStackBoolOption(t *testing.T) {
	allBundles := bundles(t)
	store := testkit.NewFakeMemberFilterStore()
	notify, err := app.NewNotify(store, &fakeNotifySender{}, allBundles, testNotifyPolicy(t), nil)
	if err != nil {
		t.Fatalf("NewNotify: %v", err)
	}
	cmds, err := adapter.NewNotifyCommands(notify, allBundles)
	if err != nil {
		t.Fatalf("NewNotifyCommands: %v", err)
	}
	if len(cmds) != 3 {
		t.Fatalf("len = %d, want 3", len(cmds))
	}
	names := []string{cmds[0].Name, cmds[1].Name, cmds[2].Name}
	if !slices.Equal(names, []string{adapter.NotifySetName, adapter.NotifyShowName, adapter.NotifyClearName}) {
		t.Fatalf("names = %v, want set/show/clear", names)
	}
	for _, cmd := range cmds {
		if cmd.Root != adapter.NotifyRoot {
			t.Fatalf("root = %q, want %q", cmd.Root, adapter.NotifyRoot)
		}
		if !cmd.Public {
			t.Fatalf("%s must be public", cmd.Name)
		}
	}
	if len(cmds[0].Options) != 1 || cmds[0].Options[0].Name != adapter.NotifyOptionIncludeNoStack ||
		cmds[0].Options[0].Kind != disgo.ApplicationCommandOptionTypeBool {
		t.Fatalf("set options = %+v, want optional bool include_no_stack", cmds[0].Options)
	}
	if cmds[0].ComponentPrefix != adapter.NotifySetComponentPrefix || cmds[0].ComponentHandler == nil {
		t.Fatalf("set command lacks component handler: %+v", cmds[0])
	}
	if len(cmds[1].Options) != 0 || len(cmds[2].Options) != 0 {
		t.Fatalf("show/clear options = %+v %+v, want none", cmds[1].Options, cmds[2].Options)
	}
}

func TestNotifyCommandsRegisterInEnglishAndPortugueseWithoutAdminPermissions(t *testing.T) {
	for _, tc := range []struct {
		locale string
		root   string
		subs   []string
		opt    string
	}{
		{app.LocaleEnglish, "notify", []string{"set", "show", "clear"}, "include_no_stack"},
		{app.LocalePortuguese, "notificar", []string{"definir", "ver", "limpar"}, "incluir_sem_stack"},
	} {
		t.Run(tc.locale, func(t *testing.T) {
			commands, recorder, store, sender := newNotifyCommandsHarness(t, tc.locale)
			if store == nil || sender == nil {
				t.Fatal("missing test harness dependencies")
			}
			if err := commands.Register(t.Context(), tc.locale, "1"); err != nil {
				t.Fatalf("Register: %v", err)
			}
			registered := recorder.guildRegistered()
			if len(registered) != 1 {
				t.Fatalf("registered = %v, want 1 root", registered)
			}
			root := registered[0]
			if root["name"] != tc.root {
				t.Fatalf("root name = %v, want %q", root["name"], tc.root)
			}
			if _, ok := root["default_member_permissions"]; ok {
				t.Fatalf("default_member_permissions = %v, want absent", root["default_member_permissions"])
			}
			subs, _ := root["options"].([]any)
			if len(subs) != 3 {
				t.Fatalf("subs = %v, want 3", subs)
			}
			for i, wantName := range tc.subs {
				sub := subs[i].(map[string]any)
				if sub["name"] != wantName {
					t.Fatalf("sub[%d] = %v, want %q", i, sub["name"], wantName)
				}
			}
			setOpts := subs[0].(map[string]any)["options"].([]any)
			if len(setOpts) != 1 || setOpts[0].(map[string]any)["name"] != tc.opt ||
				setOpts[0].(map[string]any)["type"] != float64(disgo.ApplicationCommandOptionTypeBool) {
				t.Fatalf("set options = %v, want bool %q", setOpts, tc.opt)
			}
		})
	}
}

func selectMenusFromEdit(t *testing.T, edit map[string]any) []map[string]any {
	t.Helper()
	rows, ok := edit["components"].([]any)
	if !ok || len(rows) != 5 {
		t.Fatalf("components = %v, want 5 action rows", edit["components"])
	}
	menus := make([]map[string]any, 0, len(rows))
	for i, rawRow := range rows {
		row := rawRow.(map[string]any)
		inner := row["components"].([]any)
		if len(inner) != 1 {
			t.Fatalf("row[%d] has %d components, want 1", i, len(inner))
		}
		menu := inner[0].(map[string]any)
		if menu["type"] != float64(disgo.ComponentTypeStringSelectMenu) {
			t.Fatalf("menu[%d] type = %v, want StringSelectMenu", i, menu["type"])
		}
		if minVal, ok := menu["min_values"].(float64); !ok || int(minVal) != 0 {
			t.Fatalf("menu[%d] min_values = %v, want 0", i, menu["min_values"])
		}
		menus = append(menus, menu)
	}
	return menus
}

func menuDefaults(menu map[string]any) []string {
	var defaults []string
	for _, rawOpt := range menu["options"].([]any) {
		opt := rawOpt.(map[string]any)
		if def, _ := opt["default"].(bool); def {
			defaults = append(defaults, opt["value"].(string))
		}
	}
	return defaults
}

func menuValues(menu map[string]any) []string {
	var values []string
	for _, rawOpt := range menu["options"].([]any) {
		opt := rawOpt.(map[string]any)
		values = append(values, opt["value"].(string))
	}
	return values
}

func TestNotifySetShowsFiveSelectMenusWithStoredDefaultsAndNoBannedStacks(t *testing.T) {
	commands, recorder, store, sender := newNotifyCommandsHarness(t, app.LocalePortuguese)
	if len(sender.sent) != 0 {
		t.Fatalf("unexpected DMs: %+v", sender.sent)
	}
	if err := store.ReplaceStacks(t.Context(), "42", []domain.ProgrammingLanguage{domain.LanguageGo, domain.LanguageJava}); err != nil {
		t.Fatalf("ReplaceStacks: %v", err)
	}
	if err := store.ReplaceAreas(t.Context(), "42", []domain.Area{domain.AreaBackend}); err != nil {
		t.Fatalf("ReplaceAreas: %v", err)
	}

	err := commands.Handle(t.Context(), adapter.Call{
		InteractionID: interactionID,
		Token:         interactionTok,
		Root:          "notificar",
		Subcommand:    "definir",
		GuildID:       "1",
		UserID:        "42",
	})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	replies := recorder.replies()
	if len(replies) != 1 || replies[0]["type"] != callbackDeferredMessage {
		t.Fatalf("replies = %v, want deferred ephemeral reply", replies)
	}
	flags, _ := replies[0]["data"].(map[string]any)["flags"].(float64)
	if int(flags)&64 == 0 {
		t.Fatalf("flags = %v, want ephemeral", flags)
	}

	edits := recorder.edited()
	if len(edits) != 1 {
		t.Fatalf("edits = %v, want 1", edits)
	}
	menus := selectMenusFromEdit(t, edits[0])
	wantIDs := []string{
		adapter.NotifySetStacksID,
		adapter.NotifySetAreasID,
		adapter.NotifySetLevelsID,
		adapter.NotifySetWorkModelsID,
		adapter.NotifySetContractTypesID,
	}
	for i, wantID := range wantIDs {
		if menus[i]["custom_id"] != wantID {
			t.Fatalf("menu[%d] custom_id = %v, want %q", i, menus[i]["custom_id"], wantID)
		}
	}

	stacks := menuValues(menus[0])
	if len(stacks) != 13 || slices.Contains(stacks, "PHP") || slices.Contains(stacks, "Ruby") {
		t.Fatalf("stacks options = %v, want 13 without PHP and Ruby", stacks)
	}
	if !slices.Equal(menuDefaults(menus[0]), []string{"Java", "Go"}) {
		t.Fatalf("stacks defaults = %v, want [Java Go]", menuDefaults(menus[0]))
	}
	if !slices.Equal(menuDefaults(menus[1]), []string{"backend"}) {
		t.Fatalf("areas defaults = %v, want [backend]", menuDefaults(menus[1]))
	}
	if len(menuDefaults(menus[2])) != 0 || len(menuDefaults(menus[3])) != 0 || len(menuDefaults(menus[4])) != 0 {
		t.Fatalf("expected remaining menus empty")
	}

	areaLabels := map[string]string{}
	for _, rawOpt := range menus[1]["options"].([]any) {
		opt := rawOpt.(map[string]any)
		areaLabels[opt["value"].(string)] = opt["label"].(string)
	}
	ptBR := bundles(t)[app.LocalePortuguese]
	if areaLabels["security"] != ptBR["post.tag.area.security"] {
		t.Fatalf("security label = %q, want %q", areaLabels["security"], ptBR["post.tag.area.security"])
	}
}

func TestNotifyMenuSelectionUpdatesOneFilterClearsOneAndSendsFirstSaveConfirmDM(t *testing.T) {
	commands, recorder, store, sender := newNotifyCommandsHarness(t, app.LocaleEnglish)
	en := bundles(t)[app.LocaleEnglish]

	if err := commands.HandleComponent(t.Context(), adapter.ComponentCall{
		InteractionID: interactionID,
		Token:         interactionTok,
		CustomID:      adapter.NotifySetStacksID,
		GuildID:       "1",
		UserID:        "42",
		Values:        []string{"Go", "Java"},
	}); err != nil {
		t.Fatalf("HandleComponent stacks: %v", err)
	}
	if len(sender.sent) != 1 || sender.sent[0].userID != "42" || sender.sent[0].message != en[adapter.MessageNotifyConfirmDM] {
		t.Fatalf("sent DMs = %+v, want 1 confirm DM", sender.sent)
	}
	if got := recorder.edited()[0]["content"]; got != en[adapter.MessageNotifySaved] {
		t.Fatalf("content = %q, want %q", got, en[adapter.MessageNotifySaved])
	}
	if callbacks := recorder.replies(); len(callbacks) != 1 || callbacks[0]["type"] != float64(disgo.InteractionResponseTypeDeferredUpdateMessage) {
		t.Fatalf("callbacks = %v, want deferred update message", callbacks)
	}

	if err := commands.HandleComponent(t.Context(), adapter.ComponentCall{
		InteractionID: interactionID,
		Token:         interactionTok,
		CustomID:      adapter.NotifySetAreasID,
		GuildID:       "1",
		UserID:        "42",
		Values:        []string{"backend"},
	}); err != nil {
		t.Fatalf("HandleComponent areas: %v", err)
	}
	if len(sender.sent) != 1 {
		t.Fatalf("second save sent %d DMs, want 1 total", len(sender.sent))
	}

	if err := commands.HandleComponent(t.Context(), adapter.ComponentCall{
		InteractionID: interactionID,
		Token:         interactionTok,
		CustomID:      adapter.NotifySetStacksID,
		GuildID:       "1",
		UserID:        "42",
		Values:        nil,
	}); err != nil {
		t.Fatalf("HandleComponent clear stacks: %v", err)
	}

	saved, found, err := store.ReadFilter(t.Context(), "42")
	if err != nil || !found {
		t.Fatalf("ReadFilter = (%+v, %v, %v)", saved, found, err)
	}
	if !saved.IncludeNoStack {
		t.Fatal("IncludeNoStack should default to true on first save")
	}
	if len(saved.Stacks) != 0 || !slices.Equal(saved.Areas, []domain.Area{domain.AreaBackend}) {
		t.Fatalf("saved = %+v, want empty stacks and [backend] areas", saved)
	}

	lastEdit := recorder.edited()[2]
	menus := selectMenusFromEdit(t, lastEdit)
	if len(menuDefaults(menus[0])) != 0 || !slices.Equal(menuDefaults(menus[1]), []string{"backend"}) {
		t.Fatalf("updated defaults stacks=%v areas=%v", menuDefaults(menus[0]), menuDefaults(menus[1]))
	}
}

func TestNotifyFirstSaveWithBlockedDMRepliesDMBlocked(t *testing.T) {
	commands, recorder, store, sender := newNotifyCommandsHarness(t, app.LocaleEnglish)
	sender.err = app.ErrDMBlocked
	en := bundles(t)[app.LocaleEnglish]

	if err := commands.HandleComponent(t.Context(), adapter.ComponentCall{
		InteractionID: interactionID,
		Token:         interactionTok,
		CustomID:      adapter.NotifySetAreasID,
		GuildID:       "1",
		UserID:        "42",
		Values:        []string{"backend"},
	}); err != nil {
		t.Fatalf("HandleComponent: %v", err)
	}
	if got := recorder.edited()[0]["content"]; got != en[adapter.MessageNotifyDMBlocked] {
		t.Fatalf("content = %q, want %q", got, en[adapter.MessageNotifyDMBlocked])
	}
	saved, found, err := store.ReadFilter(t.Context(), "42")
	if err != nil || !found || len(saved.Areas) != 1 {
		t.Fatalf("ReadFilter = (%+v, %v, %v)", saved, found, err)
	}
}

func TestNotifySetIncludeNoStackStaysWhenOmittedAndUpdatesWhenGiven(t *testing.T) {
	commands, recorder, store, sender := newNotifyCommandsHarness(t, app.LocaleEnglish)
	en := bundles(t)[app.LocaleEnglish]

	if err := commands.Handle(t.Context(), adapter.Call{
		InteractionID: interactionID,
		Token:         interactionTok,
		Root:          "notify",
		Subcommand:    "set",
		GuildID:       "1",
		UserID:        "42",
		Options:       map[string]string{"include_no_stack": "false"},
	}); err != nil {
		t.Fatalf("Handle set false: %v", err)
	}
	if len(sender.sent) != 1 || recorder.edited()[0]["content"] != en[adapter.MessageNotifySaved] {
		t.Fatalf("first save with include_no_stack=false: sent=%d content=%v", len(sender.sent), recorder.edited()[0]["content"])
	}

	if err := commands.Handle(t.Context(), adapter.Call{
		InteractionID: interactionID,
		Token:         interactionTok,
		Root:          "notify",
		Subcommand:    "set",
		GuildID:       "1",
		UserID:        "42",
	}); err != nil {
		t.Fatalf("Handle set omitted: %v", err)
	}
	if recorder.edited()[1]["content"] != en[adapter.MessageNotifySetPrompt] {
		t.Fatalf("prompt content = %v, want %q", recorder.edited()[1]["content"], en[adapter.MessageNotifySetPrompt])
	}
	got, found, err := store.ReadFilter(t.Context(), "42")
	if err != nil || !found || got.IncludeNoStack {
		t.Fatalf("ReadFilter = (%+v, %v, %v), want IncludeNoStack=false preserved", got, found, err)
	}
}

func TestNotifyShowAndClearInBothLocales(t *testing.T) {
	for _, tc := range []struct {
		locale string
		root   string
		show   string
		clear  string
	}{
		{app.LocaleEnglish, "notify", "show", "clear"},
		{app.LocalePortuguese, "notificar", "ver", "limpar"},
	} {
		t.Run(tc.locale, func(t *testing.T) {
			commands, recorder, store, sender := newNotifyCommandsHarness(t, tc.locale)
			msgs := bundles(t)[tc.locale]
			if len(sender.sent) != 0 {
				t.Fatalf("unexpected DMs: %+v", sender.sent)
			}

			if err := commands.Handle(t.Context(), adapter.Call{
				InteractionID: interactionID, Token: interactionTok, Root: tc.root, Subcommand: tc.show, UserID: "42",
			}); err != nil {
				t.Fatalf("Handle show empty: %v", err)
			}
			if got := recorder.deferredReply(t, 0); got != msgs[adapter.MessageNotifyEmpty] {
				t.Fatalf("empty show = %q, want %q", got, msgs[adapter.MessageNotifyEmpty])
			}

			if err := store.ReplaceStacks(t.Context(), "42", []domain.ProgrammingLanguage{domain.LanguageGo}); err != nil {
				t.Fatalf("ReplaceStacks: %v", err)
			}
			if err := store.ReplaceAreas(t.Context(), "42", []domain.Area{domain.AreaSecurity}); err != nil {
				t.Fatalf("ReplaceAreas: %v", err)
			}
			if err := store.ReplaceLevels(t.Context(), "42", []domain.Level{domain.LevelSenior}); err != nil {
				t.Fatalf("ReplaceLevels: %v", err)
			}

			if err := commands.Handle(t.Context(), adapter.Call{
				InteractionID: interactionID, Token: interactionTok, Root: tc.root, Subcommand: tc.show, UserID: "42",
			}); err != nil {
				t.Fatalf("Handle show saved: %v", err)
			}
			shown := recorder.deferredReply(t, 1)
			for _, want := range []string{
				"Go",
				msgs["post.tag.area.security"],
				msgs["role.level.senior"],
				msgs[adapter.MessageNotifyAny],
				msgs[adapter.MessageNotifyYes],
			} {
				if !strings.Contains(shown, want) {
					t.Fatalf("shown = %q, lacks %q", shown, want)
				}
			}

			if err := commands.Handle(t.Context(), adapter.Call{
				InteractionID: interactionID, Token: interactionTok, Root: tc.root, Subcommand: tc.clear, UserID: "42",
			}); err != nil {
				t.Fatalf("Handle clear: %v", err)
			}
			if got := recorder.deferredReply(t, 2); got != msgs[adapter.MessageNotifyCleared] {
				t.Fatalf("clear reply = %q, want %q", got, msgs[adapter.MessageNotifyCleared])
			}
			if cleared, found, err := store.ReadFilter(t.Context(), "42"); err != nil || found || !cleared.IsEmpty() {
				t.Fatalf("after clear: cleared=%+v found=%v err=%v", cleared, found, err)
			}
		})
	}
}

func TestNewNotifyCommandsValidatesInputsAndBundles(t *testing.T) {
	allBundles := bundles(t)
	store := testkit.NewFakeMemberFilterStore()
	notify, err := app.NewNotify(store, &fakeNotifySender{}, allBundles, testNotifyPolicy(t), nil)
	if err != nil {
		t.Fatalf("NewNotify: %v", err)
	}
	if cmds, err := adapter.NewNotifyCommands(nil, allBundles); err == nil || cmds != nil {
		t.Fatalf("expected error for nil notify, got %v", cmds)
	}
	if cmds, err := adapter.NewNotifyCommands(notify, nil); err == nil || cmds != nil {
		t.Fatalf("expected error for empty bundles, got %v", cmds)
	}
	broken := bundles(t)
	delete(broken[app.LocaleEnglish], adapter.MessageNotifyCleared)
	if cmds, err := adapter.NewNotifyCommands(notify, broken); !errors.Is(err, app.ErrMissingMessage) || cmds != nil {
		t.Fatalf("got (%v, %v), want ErrMissingMessage", cmds, err)
	}
}

func TestNotifyRequiresSetupWhenWrapped(t *testing.T) {
	allBundles := bundles(t)
	setupStore := testkit.NewFakeSetupRecords()
	store := testkit.NewFakeMemberFilterStore()
	notify, err := app.NewNotify(store, &fakeNotifySender{}, allBundles, testNotifyPolicy(t), nil)
	if err != nil {
		t.Fatalf("NewNotify: %v", err)
	}
	cmds, err := adapter.NewNotifyCommands(notify, allBundles)
	if err != nil {
		t.Fatalf("NewNotifyCommands: %v", err)
	}
	wrapped := make([]adapter.Command, len(cmds))
	for i, cmd := range cmds {
		wrapped[i] = adapter.RequireSetup(setupStore, cmd)
	}
	recorder := &discordRecorder{t: t}
	srv := testkit.NewServer(t, recorder)
	commands, err := adapter.NewCommands(applicationID, app.LocaleEnglish, allBundles, clientFor(srv.URL), clientFor(srv.URL), wrapped...)
	if err != nil {
		t.Fatalf("NewCommands: %v", err)
	}

	if err := commands.Handle(t.Context(), adapter.Call{
		InteractionID: interactionID, Token: interactionTok, Root: "notify", Subcommand: "set", UserID: "42",
	}); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if got := recorder.replyText(t); got != allBundles[app.LocaleEnglish][adapter.MessageSetupNeeded] {
		t.Fatalf("reply = %q, want %q", got, allBundles[app.LocaleEnglish][adapter.MessageSetupNeeded])
	}
	if _, hasComponents := recorder.edited()[0]["components"]; hasComponents {
		t.Fatalf("unexpected components before setup: %v", recorder.edited()[0])
	}
}
