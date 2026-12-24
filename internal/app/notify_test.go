package app_test

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

type notifySentDM struct {
	userID  string
	message string
}

type fakeNotifyDMSender struct {
	sent []notifySentDM
	err  error
}

func (f *fakeNotifyDMSender) SendDM(_ context.Context, userID, message string) error {
	if f.err != nil {
		return f.err
	}
	f.sent = append(f.sent, notifySentDM{userID: userID, message: message})
	return nil
}

func notifyBundles() map[string]app.Messages {
	return map[string]app.Messages{
		app.LocaleEnglish: {
			app.MessageNotifyConfirmDM: "Your filters are active.",
		},
		app.LocalePortuguese: {
			app.MessageNotifyConfirmDM: "Seus filtros estao ativos.",
		},
	}
}

func notifyPolicy(t *testing.T) domain.LanguagePolicy {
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

func newTestNotify(t *testing.T, store app.MemberFilterStore, sender app.DMSender, logs *strings.Builder) *app.Notify {
	t.Helper()
	var logger *slog.Logger
	if logs != nil {
		logger = slog.New(slog.NewTextHandler(logs, nil))
	}
	notify, err := app.NewNotify(store, sender, notifyBundles(), notifyPolicy(t), logger)
	if err != nil {
		t.Fatalf("NewNotify: %v", err)
	}
	return notify
}

func TestNewNotifyValidatesInputsAndBundles(t *testing.T) {
	store := testkit.NewFakeMemberFilterStore()
	sender := &fakeNotifyDMSender{}
	policy := notifyPolicy(t)

	if n, err := app.NewNotify(nil, sender, notifyBundles(), policy, nil); err == nil || n != nil {
		t.Fatalf("expected error for nil store, got %v", n)
	}
	if n, err := app.NewNotify(store, nil, notifyBundles(), policy, nil); err == nil || n != nil {
		t.Fatalf("expected error for nil sender, got %v", n)
	}
	if n, err := app.NewNotify(store, sender, nil, policy, nil); err == nil || n != nil {
		t.Fatalf("expected error for empty bundles, got %v", n)
	}
	bad := map[string]app.Messages{app.LocaleEnglish: {}}
	if n, err := app.NewNotify(store, sender, bad, policy, nil); !errors.Is(err, app.ErrMissingMessage) || n != nil {
		t.Fatalf("got (%v, %v), want ErrMissingMessage", n, err)
	}
}

func TestNotifyAllowedStacksExcludesBannedEverywhere(t *testing.T) {
	notify := newTestNotify(t, testkit.NewFakeMemberFilterStore(), &fakeNotifyDMSender{}, nil)
	got := notify.AllowedStacks()
	if len(got) != 13 {
		t.Fatalf("len(AllowedStacks) = %d, want 13", len(got))
	}
	if slices.Contains(got, domain.LanguagePHP) || slices.Contains(got, domain.LanguageRuby) {
		t.Fatalf("AllowedStacks contains banned language: %v", got)
	}
}

func TestNotifyFirstSaveSendsOneConfirmationDMAndDefaultsIncludeNoStackToTrue(t *testing.T) {
	store := testkit.NewFakeMemberFilterStore()
	sender := &fakeNotifyDMSender{}
	notify := newTestNotify(t, store, sender, nil)
	ctx := t.Context()

	opened, err := notify.OpenSet(ctx, "user-1", nil, nil, app.LocaleEnglish)
	if err != nil {
		t.Fatalf("OpenSet: %v", err)
	}
	if opened.Saved || opened.DMBlocked || !opened.Filter.IncludeNoStack || len(sender.sent) != 0 {
		t.Fatalf("unexpected OpenSet result: %+v sent=%d", opened, len(sender.sent))
	}
	if f, found, err := store.ReadFilter(ctx, "user-1"); err != nil || found || !f.IsEmpty() {
		t.Fatalf("OpenSet without option should not write record: f=%+v found=%v err=%v", f, found, err)
	}

	res, err := notify.SetDimension(ctx, "user-1", app.NotifyStacks, []string{"Go", "Java"}, app.LocaleEnglish)
	if err != nil {
		t.Fatalf("SetDimension stacks: %v", err)
	}
	if !res.Saved || res.DMBlocked || !res.Filter.IncludeNoStack {
		t.Fatalf("unexpected first save result: %+v", res)
	}
	if len(sender.sent) != 1 || sender.sent[0].userID != "user-1" ||
		sender.sent[0].message != notifyBundles()[app.LocaleEnglish][app.MessageNotifyConfirmDM] {
		t.Fatalf("sent DMs = %+v, want 1 confirm DM", sender.sent)
	}

	res2, err := notify.SetDimension(ctx, "user-1", app.NotifyAreas, []string{"backend"}, app.LocaleEnglish)
	if err != nil {
		t.Fatalf("SetDimension areas: %v", err)
	}
	if !res2.Saved || res2.DMBlocked || len(sender.sent) != 1 {
		t.Fatalf("second save should not send another confirm DM: %+v sent=%d", res2, len(sender.sent))
	}
	if !slices.Equal(res2.Filter.Stacks, []domain.ProgrammingLanguage{domain.LanguageJava, domain.LanguageGo}) {
		t.Fatalf("Stacks changed after replacing areas: %v", res2.Filter.Stacks)
	}
	if !slices.Equal(res2.Filter.Areas, []domain.Area{domain.AreaBackend}) {
		t.Fatalf("Areas = %v, want [backend]", res2.Filter.Areas)
	}
}

func TestNotifySetDimensionReplacesAndClearsEachDimensionIndependently(t *testing.T) {
	store := testkit.NewFakeMemberFilterStore()
	sender := &fakeNotifyDMSender{}
	notify := newTestNotify(t, store, sender, nil)
	ctx := t.Context()

	cases := []struct {
		dim    app.NotifyDimension
		values []string
	}{
		{app.NotifyStacks, []string{"Rust"}},
		{app.NotifyAreas, []string{"backend", "devops"}},
		{app.NotifyLevels, []string{"senior"}},
		{app.NotifyWorkModels, []string{"remote"}},
		{app.NotifyContractTypes, []string{"employee"}},
		{app.NotifyLocations, []string{"brazil"}},
	}
	for _, tc := range cases {
		res, err := notify.SetDimension(ctx, "user-1", tc.dim, tc.values, app.LocaleEnglish)
		if err != nil || !res.Saved {
			t.Fatalf("SetDimension %s: (%+v, %v)", tc.dim, res, err)
		}
	}

	res, err := notify.SetDimension(ctx, "user-1", app.NotifyAreas, nil, app.LocaleEnglish)
	if err != nil {
		t.Fatalf("clear areas: %v", err)
	}
	if len(res.Filter.Areas) != 0 {
		t.Fatalf("Areas = %v, want empty", res.Filter.Areas)
	}
	if len(res.Filter.Stacks) != 1 || len(res.Filter.Levels) != 1 || len(res.Filter.WorkModels) != 1 ||
		len(res.Filter.ContractTypes) != 1 || len(res.Filter.Locations) != 1 {
		t.Fatalf("other dimensions were cleared unexpectedly: %+v", res.Filter)
	}

	res, err = notify.SetDimension(ctx, "user-1", app.NotifyLocations, nil, app.LocaleEnglish)
	if err != nil || len(res.Filter.Locations) != 0 {
		t.Fatalf("clear locations: (%+v, %v)", res, err)
	}
	if len(res.Filter.Stacks) != 1 {
		t.Fatalf("clearing locations affected stacks: %+v", res.Filter)
	}
}

func TestNotifyIncludeNoStackPreservedWhenOmittedAndUpdatedWhenGiven(t *testing.T) {
	store := testkit.NewFakeMemberFilterStore()
	sender := &fakeNotifyDMSender{}
	notify := newTestNotify(t, store, sender, nil)
	ctx := t.Context()

	off := false
	res, err := notify.OpenSet(ctx, "user-1", &off, nil, app.LocalePortuguese)
	if err != nil {
		t.Fatalf("OpenSet false: %v", err)
	}
	if !res.Saved || res.Filter.IncludeNoStack || len(sender.sent) != 1 ||
		sender.sent[0].message != notifyBundles()[app.LocalePortuguese][app.MessageNotifyConfirmDM] {
		t.Fatalf("OpenSet false = %+v sent=%+v", res, sender.sent)
	}

	res2, err := notify.SetDimension(ctx, "user-1", app.NotifyLevels, []string{"mid"}, app.LocalePortuguese)
	if err != nil {
		t.Fatalf("SetDimension levels: %v", err)
	}
	if res2.Filter.IncludeNoStack {
		t.Fatal("IncludeNoStack should stay false after dimension update")
	}

	opened, err := notify.OpenSet(ctx, "user-1", nil, nil, app.LocalePortuguese)
	if err != nil {
		t.Fatalf("OpenSet omitted: %v", err)
	}
	if opened.Saved || opened.Filter.IncludeNoStack {
		t.Fatalf("OpenSet omitted = %+v, want Saved=false and IncludeNoStack=false", opened)
	}

	on := true
	res3, err := notify.OpenSet(ctx, "user-1", &on, nil, app.LocalePortuguese)
	if err != nil {
		t.Fatalf("OpenSet true: %v", err)
	}
	if !res3.Saved || !res3.Filter.IncludeNoStack || len(sender.sent) != 1 {
		t.Fatalf("OpenSet true = %+v sent=%d", res3, len(sender.sent))
	}
}

func TestNotifyReportsBlockedDMAndLogsTransientFailureWithoutUserID(t *testing.T) {
	ctx := t.Context()

	store := testkit.NewFakeMemberFilterStore()
	blockedSender := &fakeNotifyDMSender{err: app.ErrDMBlocked}
	notify := newTestNotify(t, store, blockedSender, nil)
	res, err := notify.SetDimension(ctx, "secret-user-999", app.NotifyAreas, []string{"backend"}, app.LocaleEnglish)
	if err != nil {
		t.Fatalf("SetDimension blocked: %v", err)
	}
	if !res.Saved || !res.DMBlocked {
		t.Fatalf("result = %+v, want Saved=true DMBlocked=true", res)
	}

	var logs strings.Builder
	transientSender := &fakeNotifyDMSender{err: errors.New("temporary outage")}
	notify2 := newTestNotify(t, testkit.NewFakeMemberFilterStore(), transientSender, &logs)
	res2, err := notify2.SetDimension(ctx, "secret-user-999", app.NotifyAreas, []string{"backend"}, app.LocaleEnglish)
	if err != nil {
		t.Fatalf("SetDimension transient: %v", err)
	}
	if !res2.Saved || res2.DMBlocked {
		t.Fatalf("result = %+v, want Saved=true DMBlocked=false", res2)
	}
	if strings.Contains(logs.String(), "secret-user-999") {
		t.Fatalf("log leaked user id: %s", logs.String())
	}
}

func TestNotifyShowAndClearAndValidation(t *testing.T) {
	store := testkit.NewFakeMemberFilterStore()
	sender := &fakeNotifyDMSender{}
	notify := newTestNotify(t, store, sender, nil)
	ctx := t.Context()

	if f, found, err := notify.Show(ctx, "u1"); err != nil || found || !f.IsEmpty() {
		t.Fatalf("empty Show = (%+v, %v, %v)", f, found, err)
	}

	if res, err := notify.SetDimension(ctx, "u1", app.NotifyStacks, []string{"PHP"}, app.LocaleEnglish); !errors.Is(err, app.ErrInvalidMemberFilter) || res.Saved {
		t.Fatalf("banned language = (%+v, %v), want ErrInvalidMemberFilter", res, err)
	}
	if res, err := notify.SetDimension(ctx, "u1", app.NotifyAreas, []string{"space"}, app.LocaleEnglish); !errors.Is(err, app.ErrInvalidMemberFilter) || res.Saved {
		t.Fatalf("unknown area = (%+v, %v), want ErrInvalidMemberFilter", res, err)
	}
	if res, err := notify.SetDimension(ctx, "u1", app.NotifyLocations, []string{"mars"}, app.LocaleEnglish); !errors.Is(err, app.ErrInvalidMemberFilter) || res.Saved {
		t.Fatalf("unknown location = (%+v, %v), want ErrInvalidMemberFilter", res, err)
	}
	if res, err := notify.SetDimension(ctx, "u1", app.NotifyDimension("unknown"), nil, app.LocaleEnglish); !errors.Is(err, app.ErrInvalidMemberFilter) || res.Saved {
		t.Fatalf("unknown dimension = (%+v, %v), want ErrInvalidMemberFilter", res, err)
	}

	if res, err := notify.SetDimension(ctx, "u1", app.NotifyAreas, []string{"backend"}, app.LocaleEnglish); err != nil || !res.Saved {
		t.Fatalf("SetDimension: (%+v, %v)", res, err)
	}
	got, found, err := notify.Show(ctx, "u1")
	if err != nil || !found || !slices.Equal(got.Areas, []domain.Area{domain.AreaBackend}) {
		t.Fatalf("Show = (%+v, %v, %v)", got, found, err)
	}

	if err := notify.Clear(ctx, "u1"); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if f, found, err := notify.Show(ctx, "u1"); err != nil || found || !f.IsEmpty() {
		t.Fatalf("Show after clear = (%+v, %v, %v)", f, found, err)
	}
}
