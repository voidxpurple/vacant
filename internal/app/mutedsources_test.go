package app_test

import (
	"slices"
	"testing"

	"vacant/internal/app"
	"vacant/internal/domain"
)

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

	got := app.MatchingMembers(job, []app.MemberFilter{
		backend("muted-it", "lever", job.SourceName()),
		backend("muted-another", "lever"),
		backend("muted-nothing"),
		onlyMuted,
	})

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
