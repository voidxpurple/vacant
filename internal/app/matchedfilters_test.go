package app_test

import (
	"slices"
	"testing"

	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

func memberIDs(filters []app.MemberFilter) []string {
	ids := make([]string, len(filters))
	for i, filter := range filters {
		ids[i] = filter.UserID
	}
	return ids
}

func TestMatchedFiltersNameEachSavedFilterWithTheJobValue(t *testing.T) {
	type languages = []domain.ProgrammingLanguage
	csharpSQL := languages{domain.LanguageCSharp, domain.LanguageSQL}
	dataJob := buildTestJob(t, domain.AreaData, domain.LevelSenior, domain.WorkModelRemote, domain.ContractEmployee, csharpSQL)
	backendJob := buildTestJob(t, domain.AreaBackend, domain.LevelSenior, domain.WorkModelRemote, domain.ContractEmployee, csharpSQL)
	noStackJob := testkit.SparseJob(t, "fixture", "Backend", "https://jobs.example/sparse")

	tests := []struct {
		name   string
		job    domain.Job
		filter app.MemberFilter
		want   []app.MatchedFilter
	}{
		{
			"only the saved stacks and no line for an empty filter", dataJob,
			app.MemberFilter{
				Stacks: languages{domain.LanguageJava, domain.LanguageSQL},
				Areas:  []domain.Area{domain.AreaData},
			},
			[]app.MatchedFilter{
				{Filter: app.NotifyStacks, Value: "SQL"},
				{Filter: app.NotifyAreas, Value: "data"},
			},
		},
		{
			"every saved stack in the order of the job", dataJob,
			app.MemberFilter{Stacks: languages{domain.LanguageSQL, domain.LanguageCSharp}},
			[]app.MatchedFilter{
				{Filter: app.NotifyStacks, Value: string(dataJob.StackLanguages()[0])},
				{Filter: app.NotifyStacks, Value: string(dataJob.StackLanguages()[1])},
			},
		},
		{
			"no SQL when it is a complement", backendJob,
			app.MemberFilter{Stacks: csharpSQL},
			[]app.MatchedFilter{{Filter: app.NotifyStacks, Value: "C#"}},
		},
		{
			"all six filters in the order of the spec", backendJob,
			app.MemberFilter{
				Stacks:        languages{domain.LanguageCSharp},
				Areas:         []domain.Area{domain.AreaFrontend, domain.AreaBackend},
				Levels:        []domain.Level{domain.LevelMid, domain.LevelSenior},
				WorkModels:    []domain.WorkModel{domain.WorkModelRemote},
				ContractTypes: []domain.ContractType{domain.ContractEmployee},
				Locations:     []app.NotifyLocation{app.NotifyLocationBrazil},
				MutedSources:  []string{"lever"},
			},
			[]app.MatchedFilter{
				{Filter: app.NotifyStacks, Value: "C#"},
				{Filter: app.NotifyAreas, Value: "backend"},
				{Filter: app.NotifyLevels, Value: "senior"},
				{Filter: app.NotifyWorkModels, Value: "remote"},
				{Filter: app.NotifyContractTypes, Value: "employee"},
				{Filter: app.NotifyLocations, Value: "brazil"},
			},
		},
		{
			"a filter passed with no value", noStackJob,
			app.MemberFilter{
				Stacks:             languages{domain.LanguageJava},
				WorkModels:         []domain.WorkModel{domain.WorkModelRemote},
				Locations:          []app.NotifyLocation{app.NotifyLocationBrazil},
				IncludeNoStack:     true,
				IncludeMissingData: true,
			},
			[]app.MatchedFilter{
				{Filter: app.NotifyStacks},
				{Filter: app.NotifyWorkModels},
				{Filter: app.NotifyLocations},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.filter.MatchedFilters(tt.job); !slices.Equal(got, tt.want) {
				t.Fatalf("MatchedFilters = %+v, want %+v", got, tt.want)
			}
		})
	}
}
