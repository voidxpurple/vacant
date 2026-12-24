package app_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

func notifySources() []app.SourceOption {
	return []app.SourceOption{
		{Name: "jobicy", Label: "Jobicy"},
		{Name: "lever", Label: "Lever"},
	}
}

func numberedSources(count int) []app.SourceOption {
	sources := make([]app.SourceOption, count)
	for i := range sources {
		sources[i] = app.SourceOption{Name: fmt.Sprintf("source-%d", i), Label: fmt.Sprintf("Source %d", i)}
	}
	return sources
}

func TestNewNotifyTakesOneToTwentyFiveDistinctNamedSources(t *testing.T) {
	for name, tc := range map[string]struct {
		sources []app.SourceOption
		valid   bool
	}{
		"none":           {nil, false},
		"one":            {numberedSources(1), true},
		"twenty-five":    {numberedSources(25), true},
		"twenty-six":     {numberedSources(26), false},
		"blank name":     {[]app.SourceOption{{Name: " ", Label: "Lever"}}, false},
		"blank label":    {[]app.SourceOption{{Name: "lever", Label: " "}}, false},
		"repeated name":  {[]app.SourceOption{{Name: "lever", Label: "A"}, {Name: "lever", Label: "B"}}, false},
		"repeated label": {[]app.SourceOption{{Name: "a", Label: "Lever"}, {Name: "b", Label: "Lever"}}, false},
	} {
		t.Run(name, func(t *testing.T) {
			notify, err := app.NewNotify(testkit.NewFakeMemberFilterStore(), &fakeNotifyDMSender{},
				notifyBundles(), notifyPolicy(t), tc.sources, nil)
			if (err == nil) != tc.valid || (notify != nil) != tc.valid {
				t.Fatalf("NewNotify = (%v, %v), want valid=%v", notify, err, tc.valid)
			}
			if tc.valid && !slices.Equal(notify.Sources(), tc.sources) {
				t.Fatalf("Sources = %v, want %v", notify.Sources(), tc.sources)
			}
		})
	}
}

func TestNotifyMuteWithoutFilterSendsNoDMAndTheFirstFilterStillConfirms(t *testing.T) {
	sender := &fakeNotifyDMSender{}
	notify := newTestNotify(t, testkit.NewFakeMemberFilterStore(), sender, nil)

	muted := setNotify(t, notify, app.NotifyMutedSources, "lever", "lever")
	if !slices.Equal(muted.Filter.MutedSources, []string{"lever"}) || !muted.Filter.IsEmpty() || len(sender.sent) != 0 {
		t.Fatalf("mute = %+v and %d DMs, want only lever muted and no DM", muted, len(sender.sent))
	}

	filtered := setNotify(t, notify, app.NotifyAreas, "backend")
	if !slices.Equal(filtered.Filter.MutedSources, []string{"lever"}) || len(sender.sent) != 1 {
		t.Fatalf("first filter = %+v and %d DMs, want the mute kept and one DM", filtered, len(sender.sent))
	}
}

func TestNotifyMutedSourcesCanBeEmptied(t *testing.T) {
	store := testkit.NewFakeMemberFilterStore()
	notify := newTestNotify(t, store, &fakeNotifyDMSender{}, nil)

	setNotify(t, notify, app.NotifyMutedSources)
	if filter, found, err := store.ReadFilter(t.Context(), "user-1"); err != nil || found {
		t.Fatalf("ReadFilter = (%+v, %v, %v), want no record for an empty menu", filter, found, err)
	}

	setNotify(t, notify, app.NotifyMutedSources, "jobicy")
	if res := setNotify(t, notify, app.NotifyMutedSources); len(res.Filter.MutedSources) != 0 {
		t.Fatalf("unmute = %+v, want no muted source", res)
	}
}

func TestNotifyRefusesToMuteASourceThatIsNotListed(t *testing.T) {
	store := testkit.NewFakeMemberFilterStore()
	notify := newTestNotify(t, store, &fakeNotifyDMSender{}, nil)

	res, err := notify.SetDimension(t.Context(), "user-1", app.NotifyMutedSources, []string{"lever", "acme"}, app.LocaleEnglish)
	if !errors.Is(err, app.ErrInvalidMemberFilter) || res.Saved {
		t.Fatalf("SetDimension = (%+v, %v), want ErrInvalidMemberFilter", res, err)
	}
	if filter, found, err := store.ReadFilter(t.Context(), "user-1"); err != nil || found {
		t.Fatalf("ReadFilter = (%+v, %v, %v), want nothing stored", filter, found, err)
	}
}

var errMuteStore = errors.New("mute store is down")

type failingMuteStore struct {
	*testkit.FakeMemberFilterStore
}

func (*failingMuteStore) ReplaceMutedSources(context.Context, string, []string) error {
	return errMuteStore
}

func TestNotifyMuteReportsAStoreFailure(t *testing.T) {
	store := &failingMuteStore{FakeMemberFilterStore: testkit.NewFakeMemberFilterStore()}
	notify := newTestNotify(t, store, &fakeNotifyDMSender{}, nil)

	res, err := notify.SetDimension(t.Context(), "user-1", app.NotifyMutedSources, []string{"lever"}, app.LocaleEnglish)
	if !errors.Is(err, errMuteStore) || res.Saved {
		t.Fatalf("SetDimension = (%+v, %v), want the store error", res, err)
	}
}

func TestNotifyShowsAMuteWithNoFilterAndClearDeletesIt(t *testing.T) {
	notify := newTestNotify(t, testkit.NewFakeMemberFilterStore(), &fakeNotifyDMSender{}, nil)
	setNotify(t, notify, app.NotifyMutedSources, "lever")

	shown, found, err := notify.Show(t.Context(), "user-1")
	if err != nil || !found || !slices.Equal(shown.MutedSources, []string{"lever"}) {
		t.Fatalf("Show = (%+v, %v, %v), want the muted source", shown, found, err)
	}

	if err := notify.Clear(t.Context(), "user-1"); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if after, found, err := notify.Show(t.Context(), "user-1"); err != nil || found {
		t.Fatalf("Show after clear = (%+v, %v, %v), want nothing", after, found, err)
	}
}

func TestMatchingMembersSkipsOnlyTheMembersWhoMutedTheSourceOfTheJob(t *testing.T) {
	job := buildTestJob(t, domain.AreaBackend, domain.LevelMid, domain.WorkModelRemote, domain.ContractEmployee, nil)
	backend := func(userID string, muted ...string) app.MemberFilter {
		filter := app.NewMemberFilter(userID)
		filter.Areas = []domain.Area{domain.AreaBackend}
		filter.MutedSources = muted
		return filter
	}
	onlyMuted := app.NewMemberFilter("only-muted")
	onlyMuted.MutedSources = []string{"lever"}

	got := memberIDs(app.MatchingMembers(job, []app.MemberFilter{
		backend("muted-it", "lever", job.SourceName()),
		backend("muted-another", "lever"),
		backend("muted-nothing"),
		onlyMuted,
	}))

	if want := []string{"muted-another", "muted-nothing"}; !slices.Equal(got, want) {
		t.Fatalf("MatchingMembers = %v, want %v", got, want)
	}
}

func TestMemberFilterWithOnlyMutedSourcesIsEmpty(t *testing.T) {
	filter := app.NewMemberFilter("user-1")
	filter.MutedSources = []string{"lever"}

	if !filter.IsEmpty() {
		t.Fatalf("IsEmpty(%+v) = false, want true: a mute is not a filter", filter)
	}
}
