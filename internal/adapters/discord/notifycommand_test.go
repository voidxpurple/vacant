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

func testNotifySources() []app.SourceOption {
	return []app.SourceOption{
		{Name: "github:backend-br/vagas", Label: "Back-End Brasil (GitHub)"},
		{Name: "weworkremotely", Label: "We Work Remotely"},
		{Name: "lever", Label: "Lever"},
	}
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
	notify, err := app.NewNotify(store, sender, allBundles, testNotifyPolicy(t), testNotifySources(), nil)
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

func TestNotifyCommandsDeclareSetShowClearPublicWithoutOptions(t *testing.T) {
	allBundles := bundles(t)
	store := testkit.NewFakeMemberFilterStore()
	notify, err := app.NewNotify(store, &fakeNotifySender{}, allBundles, testNotifyPolicy(t), testNotifySources(), nil)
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
	if cmds[0].ComponentPrefix != adapter.NotifySetComponentPrefix || cmds[0].ComponentHandler == nil {
		t.Fatalf("set command lacks component handler: %+v", cmds[0])
	}
	for _, cmd := range cmds {
		if len(cmd.Options) != 0 {
			t.Fatalf("%s options = %+v, want none", cmd.Name, cmd.Options)
		}
	}
}

func TestNotifyCommandsRegisterInEnglishAndPortugueseWithoutAdminPermissions(t *testing.T) {
	for _, tc := range []struct {
		locale string
		root   string
		subs   []string
	}{
		{app.LocaleEnglish, "notify", []string{"set", "show", "clear"}},
		{app.LocalePortuguese, "notificar", []string{"definir", "ver", "limpar"}},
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
			if options, ok := subs[0].(map[string]any)["options"].([]any); ok && len(options) != 0 {
				t.Fatalf("set options = %v, want none", options)
			}
		})
	}
}

func notifyMenuIDs() []string {
	return []string{
		adapter.NotifySetStacksID,
		adapter.NotifySetAreasID,
		adapter.NotifySetLevelsID,
		adapter.NotifySetWorkModelsID,
		adapter.NotifySetContractTypesID,
		adapter.NotifySetLocationsID,
		adapter.NotifySetMutedSourcesID,
		adapter.NotifySetIncludeNoStackID,
		adapter.NotifySetIncludeMissingDataID,
	}
}

const (
	notifyFilterMenus      = 6
	notifyMultiSelectMenus = 7
)

type notifyView struct {
	text  string
	menus []map[string]any
}

func notifyMessage(t *testing.T, msg map[string]any) notifyView {
	t.Helper()
	if _, ok := msg["content"]; ok {
		t.Fatalf("content = %v, want none in a Components V2 message", msg["content"])
	}
	if msg["flags"] != float64(disgo.MessageFlagIsComponentsV2) {
		t.Fatalf("flags = %v, want the Components V2 flag", msg["flags"])
	}
	wantIDs := notifyMenuIDs()
	components, ok := msg["components"].([]any)
	if !ok || len(components) != len(wantIDs)+1 {
		t.Fatalf("components = %v, want a text display and %d action rows", msg["components"], len(wantIDs))
	}
	display := components[0].(map[string]any)
	if display["type"] != float64(disgo.ComponentTypeTextDisplay) {
		t.Fatalf("component[0] type = %v, want TextDisplay", display["type"])
	}
	menus := make([]map[string]any, 0, len(wantIDs))
	for i, rawRow := range components[1:] {
		inner := rawRow.(map[string]any)["components"].([]any)
		if len(inner) != 1 {
			t.Fatalf("row[%d] has %d components, want 1", i, len(inner))
		}
		menu := inner[0].(map[string]any)
		if menu["type"] != float64(disgo.ComponentTypeStringSelectMenu) {
			t.Fatalf("menu[%d] type = %v, want StringSelectMenu", i, menu["type"])
		}
		wantMin := 0
		if i >= notifyMultiSelectMenus {
			wantMin = 1
			if menu["max_values"] != float64(1) {
				t.Fatalf("menu[%d] max_values = %v, want 1", i, menu["max_values"])
			}
		}
		if minVal, ok := menu["min_values"].(float64); !ok || int(minVal) != wantMin {
			t.Fatalf("menu[%d] min_values = %v, want %d", i, menu["min_values"], wantMin)
		}
		if menu["custom_id"] != wantIDs[i] {
			t.Fatalf("menu[%d] custom_id = %v, want %q", i, menu["custom_id"], wantIDs[i])
		}
		menus = append(menus, menu)
	}
	return notifyView{text: display["content"].(string), menus: menus}
}

func notifyPrompt(messages app.Messages) string {
	return messages[adapter.MessageNotifySetPrompt] + "\n" + messages[adapter.MessageNotifyLocationsPrompt]
}

func menuLabels(menu map[string]any) []string {
	var labels []string
	for _, rawOpt := range menu["options"].([]any) {
		opt := rawOpt.(map[string]any)
		labels = append(labels, opt["label"].(string))
	}
	return labels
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

func TestNotifySetShowsNineSelectMenusInOneEphemeralMessageWithStoredDefaultsAndNoBannedStacks(t *testing.T) {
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
	if err := store.ReplaceLevels(t.Context(), "42", []domain.Level{domain.LevelSenior}); err != nil {
		t.Fatalf("ReplaceLevels: %v", err)
	}
	workModel := domain.WorkModels()[0]
	if err := store.ReplaceWorkModels(t.Context(), "42", []domain.WorkModel{workModel}); err != nil {
		t.Fatalf("ReplaceWorkModels: %v", err)
	}
	contractType := domain.ContractTypes()[0]
	if err := store.ReplaceContractTypes(t.Context(), "42", []domain.ContractType{contractType}); err != nil {
		t.Fatalf("ReplaceContractTypes: %v", err)
	}
	if err := store.ReplaceLocations(t.Context(), "42", []app.NotifyLocation{app.NotifyLocationBrazil}); err != nil {
		t.Fatalf("ReplaceLocations: %v", err)
	}
	if err := store.ReplaceMutedSources(t.Context(), "42", []string{"weworkremotely"}); err != nil {
		t.Fatalf("ReplaceMutedSources: %v", err)
	}
	if err := store.SetIncludeNoStack(t.Context(), "42", false); err != nil {
		t.Fatalf("SetIncludeNoStack: %v", err)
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
	ptBR := bundles(t)[app.LocalePortuguese]
	view := notifyMessage(t, edits[0])
	menus := view.menus
	if want := notifyPrompt(ptBR); view.text != want {
		t.Fatalf("text = %q, want %q", view.text, want)
	}
	if followups := recorder.sentFollowups(); len(followups) != 0 {
		t.Fatalf("followups = %v, want none", followups)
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
	for i, want := range map[int]string{
		2: string(domain.LevelSenior),
		3: string(workModel),
		4: string(contractType),
		5: string(app.NotifyLocationBrazil),
		6: "weworkremotely",
		7: "no",
		8: "yes",
	} {
		if !slices.Equal(menuDefaults(menus[i]), []string{want}) {
			t.Fatalf("menu[%d] defaults = %v, want [%s]", i, menuDefaults(menus[i]), want)
		}
	}
	if !slices.Equal(menuValues(menus[5]), []string{"brazil", "international"}) {
		t.Fatalf("location menu values = %v, want [brazil international]", menuValues(menus[5]))
	}
	if !slices.Equal(menuValues(menus[6]), []string{"github:backend-br/vagas", "weworkremotely", "lever"}) ||
		!slices.Equal(menuLabels(menus[6]), []string{"Back-End Brasil (GitHub)", "We Work Remotely", "Lever"}) {
		t.Fatalf("sources menu = %v %q, want every source with its label", menuValues(menus[6]), menuLabels(menus[6]))
	}

	areaLabels := map[string]string{}
	for _, rawOpt := range menus[1]["options"].([]any) {
		opt := rawOpt.(map[string]any)
		areaLabels[opt["value"].(string)] = opt["label"].(string)
	}
	if areaLabels["security"] != ptBR["post.tag.area.security"] {
		t.Fatalf("security label = %q, want %q", areaLabels["security"], ptBR["post.tag.area.security"])
	}
	for _, area := range []string{"data", "ai", "dba", "devops", "cloud", "infra-sre"} {
		if label := areaLabels[area]; label == "" || label != ptBR["post.tag.area."+area] {
			t.Fatalf("%s label = %q, want %q", area, label, ptBR["post.tag.area."+area])
		}
	}
	for i, key := range map[int]string{
		7: adapter.MessageNotifyMenuIncludeNoStack,
		8: adapter.MessageNotifyMenuIncludeMissingData,
	} {
		want := []string{
			ptBR[key] + ": " + ptBR[adapter.MessageNotifyYes],
			ptBR[key] + ": " + ptBR[adapter.MessageNotifyNo],
		}
		if !slices.Equal(menuValues(menus[i]), []string{"yes", "no"}) || !slices.Equal(menuLabels(menus[i]), want) {
			t.Fatalf("menu[%d] = %v %q, want yes and no labelled %q", i, menuValues(menus[i]), menuLabels(menus[i]), want)
		}
	}
}

func TestNotifySetShowsYesInBothChoicesToAMemberWithNothingStored(t *testing.T) {
	commands, recorder, store, sender := newNotifyCommandsHarness(t, app.LocaleEnglish)

	if err := commands.Handle(t.Context(), adapter.Call{
		InteractionID: interactionID,
		Token:         interactionTok,
		Root:          "notify",
		Subcommand:    "set",
		GuildID:       "1",
		UserID:        "42",
	}); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	for i, menu := range notifyMessage(t, recorder.edited()[0]).menus {
		var want []string
		if i >= notifyMultiSelectMenus {
			want = []string{"yes"}
		}
		if !slices.Equal(menuDefaults(menu), want) {
			t.Fatalf("menu[%d] defaults = %v, want %v", i, menuDefaults(menu), want)
		}
	}
	saved, found, err := store.ReadFilter(t.Context(), "42")
	if err != nil || found || len(sender.sent) != 0 {
		t.Fatalf("ReadFilter = (%+v, %v, %v) and %d DMs, want nothing stored or sent", saved, found, err, len(sender.sent))
	}
}

func TestNotifyChoiceInAnyMenuSavesThatSettingAndKeepsTheNineMenusInTheSameMessage(t *testing.T) {
	values := []string{
		string(domain.LanguageGo),
		string(domain.AreaBackend),
		string(domain.LevelSenior),
		string(domain.WorkModels()[0]),
		string(domain.ContractTypes()[0]),
		string(app.NotifyLocationInternational),
		"lever",
		"no",
		"no",
	}
	for _, locale := range []string{app.LocaleEnglish, app.LocalePortuguese} {
		for i, customID := range notifyMenuIDs() {
			t.Run(locale+"/"+customID, func(t *testing.T) {
				commands, recorder, store, sender := newNotifyCommandsHarness(t, locale)

				if err := commands.HandleComponent(t.Context(), adapter.ComponentCall{
					InteractionID: interactionID,
					Token:         interactionTok,
					CustomID:      customID,
					GuildID:       "1",
					UserID:        "42",
					Values:        []string{values[i]},
				}); err != nil {
					t.Fatalf("HandleComponent: %v", err)
				}

				if callbacks := recorder.replies(); len(callbacks) != 1 ||
					callbacks[0]["type"] != float64(disgo.InteractionResponseTypeDeferredUpdateMessage) {
					t.Fatalf("callbacks = %v, want deferred update message", callbacks)
				}
				if followups := recorder.sentFollowups(); len(followups) != 0 {
					t.Fatalf("followups = %v, want none", followups)
				}
				saved, found, err := store.ReadFilter(t.Context(), "42")
				if err != nil || !found {
					t.Fatalf("ReadFilter = (%+v, %v, %v), want a record", saved, found, err)
				}
				if i < notifyFilterMenus && (saved.IsEmpty() || len(sender.sent) != 1) {
					t.Fatalf("saved = %+v and %d DMs, want a saved filter and 1 DM", saved, len(sender.sent))
				}
				if i >= notifyFilterMenus && (!saved.IsEmpty() || len(sender.sent) != 0) {
					t.Fatalf("saved = %+v and %d DMs, want no filter and no DM", saved, len(sender.sent))
				}
				view := notifyMessage(t, recorder.edited()[0])
				if want := bundles(t)[locale][adapter.MessageNotifySaved]; view.text != want {
					t.Fatalf("text = %q, want %q", view.text, want)
				}
				for j, menu := range view.menus {
					var want []string
					if j >= notifyMultiSelectMenus {
						want = []string{"yes"}
					}
					if j == i {
						want = []string{values[i]}
					}
					if !slices.Equal(menuDefaults(menu), want) {
						t.Fatalf("menu[%d] defaults = %v, want %v", j, menuDefaults(menu), want)
					}
				}
			})
		}
	}
}

func TestNotifySavedTextsSayOnlyThatTheChoiceWasSavedAndRemindAboutDirectMessages(t *testing.T) {
	for locale, tc := range map[string]struct {
		wanted []string
		banned string
	}{
		app.LocaleEnglish:    {[]string{"choice was saved", "direct messages"}, "filters"},
		app.LocalePortuguese: {[]string{"escolha foi salva", "mensagens diretas"}, "filtros"},
	} {
		for _, key := range []string{adapter.MessageNotifySaved, adapter.MessageNotifyDMBlocked} {
			text := strings.ToLower(bundles(t)[locale][key])
			for _, phrase := range tc.wanted {
				if !strings.Contains(text, phrase) {
					t.Errorf("%s %s = %q, lacks %q", locale, key, text, phrase)
				}
			}
			if strings.Contains(text, tc.banned) {
				t.Errorf("%s %s = %q, must not mention %q", locale, key, text, tc.banned)
			}
		}
	}
}

func TestNotifyLocationsChoiceOnFirstSaveSendsConfirmDMAndCanBeCleared(t *testing.T) {
	commands, recorder, store, sender := newNotifyCommandsHarness(t, app.LocaleEnglish)

	if err := commands.HandleComponent(t.Context(), adapter.ComponentCall{
		InteractionID: interactionID,
		Token:         interactionTok,
		CustomID:      adapter.NotifySetLocationsID,
		GuildID:       "1",
		UserID:        "42",
		Values:        []string{"international"},
	}); err != nil {
		t.Fatalf("HandleComponent locations: %v", err)
	}
	menus := notifyMessage(t, recorder.edited()[0]).menus
	if !slices.Equal(menuDefaults(menus[5]), []string{"international"}) {
		t.Fatalf("location defaults = %v, want [international]", menuDefaults(menus[5]))
	}
	if len(sender.sent) != 1 || sender.sent[0].userID != "42" {
		t.Fatalf("sent DMs = %+v, want 1 confirm DM", sender.sent)
	}

	if err := commands.HandleComponent(t.Context(), adapter.ComponentCall{
		InteractionID: interactionID,
		Token:         interactionTok,
		CustomID:      adapter.NotifySetLocationsID,
		GuildID:       "1",
		UserID:        "42",
		Values:        nil,
	}); err != nil {
		t.Fatalf("HandleComponent clear locations: %v", err)
	}
	saved, found, err := store.ReadFilter(t.Context(), "42")
	if err != nil || !found || len(saved.Locations) != 0 {
		t.Fatalf("ReadFilter = (%+v, %v, %v), want empty locations", saved, found, err)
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
	if got := notifyMessage(t, recorder.edited()[0]).text; got != en[adapter.MessageNotifySaved] {
		t.Fatalf("text = %q, want %q", got, en[adapter.MessageNotifySaved])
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

	menus := notifyMessage(t, recorder.edited()[2]).menus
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
	if got := notifyMessage(t, recorder.edited()[0]).text; got != en[adapter.MessageNotifyDMBlocked] {
		t.Fatalf("text = %q, want %q", got, en[adapter.MessageNotifyDMBlocked])
	}
	saved, found, err := store.ReadFilter(t.Context(), "42")
	if err != nil || !found || len(saved.Areas) != 1 {
		t.Fatalf("ReadFilter = (%+v, %v, %v)", saved, found, err)
	}
}

func TestNotifyYesNoChoiceReplacesOnlyThatSettingAndStaysSelectedOnReopen(t *testing.T) {
	commands, recorder, store, sender := newNotifyCommandsHarness(t, app.LocaleEnglish)
	if err := store.ReplaceAreas(t.Context(), "42", []domain.Area{domain.AreaBackend}); err != nil {
		t.Fatalf("ReplaceAreas: %v", err)
	}

	if err := commands.HandleComponent(t.Context(), adapter.ComponentCall{
		InteractionID: interactionID,
		Token:         interactionTok,
		CustomID:      adapter.NotifySetIncludeMissingDataID,
		GuildID:       "1",
		UserID:        "42",
		Values:        []string{"no"},
	}); err != nil {
		t.Fatalf("HandleComponent: %v", err)
	}
	got, found, err := store.ReadFilter(t.Context(), "42")
	if err != nil || !found || got.IncludeMissingData || !got.IncludeNoStack ||
		!slices.Equal(got.Areas, []domain.Area{domain.AreaBackend}) || len(sender.sent) != 0 {
		t.Fatalf("ReadFilter = (%+v, %v, %v) and %d DMs, want only include_missing_data off",
			got, found, err, len(sender.sent))
	}

	if err := commands.Handle(t.Context(), adapter.Call{
		InteractionID: interactionID,
		Token:         interactionTok,
		Root:          "notify",
		Subcommand:    "set",
		GuildID:       "1",
		UserID:        "42",
	}); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	view := notifyMessage(t, recorder.edited()[1])
	if want := notifyPrompt(bundles(t)[app.LocaleEnglish]); view.text != want {
		t.Fatalf("text = %q, want %q", view.text, want)
	}
	if !slices.Equal(menuDefaults(view.menus[8]), []string{"no"}) {
		t.Fatalf("include_missing_data defaults = %v, want [no]", menuDefaults(view.menus[8]))
	}
}

func TestNotifyShowNamesTheMutedSourcesInBothLocales(t *testing.T) {
	for _, tc := range []struct {
		locale string
		root   string
		show   string
	}{
		{app.LocaleEnglish, "notify", "show"},
		{app.LocalePortuguese, "notificar", "ver"},
	} {
		t.Run(tc.locale, func(t *testing.T) {
			commands, recorder, store, sender := newNotifyCommandsHarness(t, tc.locale)
			messages := bundles(t)[tc.locale]
			show := func() {
				t.Helper()
				if err := commands.Handle(t.Context(), adapter.Call{
					InteractionID: interactionID, Token: interactionTok, Root: tc.root, Subcommand: tc.show, UserID: "42",
				}); err != nil {
					t.Fatalf("Handle show: %v", err)
				}
			}

			muted := []string{"weworkremotely", "lever", "removed-source"}
			if err := store.ReplaceMutedSources(t.Context(), "42", muted); err != nil {
				t.Fatalf("ReplaceMutedSources: %v", err)
			}
			show()
			if got := recorder.deferredReply(t, 0); !strings.Contains(got, "We Work Remotely, Lever, removed-source") {
				t.Fatalf("show = %q, want the label of each muted source", got)
			}

			if err := store.ReplaceMutedSources(t.Context(), "42", nil); err != nil {
				t.Fatalf("ReplaceMutedSources: %v", err)
			}
			if err := store.ReplaceAreas(t.Context(), "42", []domain.Area{domain.AreaBackend}); err != nil {
				t.Fatalf("ReplaceAreas: %v", err)
			}
			show()
			if got := recorder.deferredReply(t, 1); !strings.Contains(got, messages[adapter.MessageNotifyNoSource]) {
				t.Fatalf("show = %q, want %q for no muted source", got, messages[adapter.MessageNotifyNoSource])
			}
			if len(sender.sent) != 0 {
				t.Fatalf("sent DMs = %+v, want none", sender.sent)
			}
		})
	}
}

func TestNotifyShowSaysThatMutesAloneReceiveNothingInBothLocales(t *testing.T) {
	for _, tc := range []struct {
		locale string
		root   string
		show   string
	}{
		{app.LocaleEnglish, "notify", "show"},
		{app.LocalePortuguese, "notificar", "ver"},
	} {
		t.Run(tc.locale, func(t *testing.T) {
			commands, recorder, store, sender := newNotifyCommandsHarness(t, tc.locale)
			notice := bundles(t)[tc.locale]["command.notify.muted_only"]
			if notice == "" {
				t.Fatal("bundle lacks command.notify.muted_only")
			}
			show := func() {
				t.Helper()
				if err := commands.Handle(t.Context(), adapter.Call{
					InteractionID: interactionID, Token: interactionTok, Root: tc.root, Subcommand: tc.show, UserID: "42",
				}); err != nil {
					t.Fatalf("Handle show: %v", err)
				}
			}

			if err := store.ReplaceMutedSources(t.Context(), "42", []string{"lever"}); err != nil {
				t.Fatalf("ReplaceMutedSources: %v", err)
			}
			if err := store.SetIncludeNoStack(t.Context(), "42", false); err != nil {
				t.Fatalf("SetIncludeNoStack: %v", err)
			}
			show()
			got := recorder.deferredReply(t, 0)
			if !strings.Contains(got, "Lever") || !strings.HasSuffix(got, "\n"+notice) {
				t.Fatalf("show = %q, want the muted source and then %q", got, notice)
			}

			if err := store.ReplaceLocations(t.Context(), "42", []app.NotifyLocation{app.NotifyLocationBrazil}); err != nil {
				t.Fatalf("ReplaceLocations: %v", err)
			}
			show()
			if got := recorder.deferredReply(t, 1); strings.Contains(got, notice) {
				t.Fatalf("show = %q, want no notice with a saved filter", got)
			}
			if len(sender.sent) != 0 {
				t.Fatalf("sent DMs = %+v, want none", sender.sent)
			}
		})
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
			if err := store.ReplaceLocations(t.Context(), "42", []app.NotifyLocation{app.NotifyLocationBrazil}); err != nil {
				t.Fatalf("ReplaceLocations: %v", err)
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
				msgs[adapter.MessageNotifyLocationBrazil],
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
	notify, err := app.NewNotify(store, &fakeNotifySender{}, allBundles, testNotifyPolicy(t), testNotifySources(), nil)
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
	notify, err := app.NewNotify(store, &fakeNotifySender{}, allBundles, testNotifyPolicy(t), testNotifySources(), nil)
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
