package testkit_test

import (
	"errors"
	"slices"
	"testing"

	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

func TestFakeMemberFilterStorePersistsAndClearsFilters(t *testing.T) {
	store := testkit.NewFakeMemberFilterStore()
	ctx := t.Context()

	if err := store.ReplaceStacks(ctx, "u1", []domain.ProgrammingLanguage{domain.LanguageGo, domain.LanguageJava}); err != nil {
		t.Fatalf("ReplaceStacks: %v", err)
	}
	if err := store.ReplaceAreas(ctx, "u1", []domain.Area{domain.AreaBackend}); err != nil {
		t.Fatalf("ReplaceAreas: %v", err)
	}
	if err := store.ReplaceLevels(ctx, "u1", []domain.Level{domain.LevelSenior}); err != nil {
		t.Fatalf("ReplaceLevels: %v", err)
	}
	if err := store.ReplaceWorkModels(ctx, "u1", []domain.WorkModel{domain.WorkModelRemote}); err != nil {
		t.Fatalf("ReplaceWorkModels: %v", err)
	}
	if err := store.ReplaceContractTypes(ctx, "u1", []domain.ContractType{domain.ContractEmployee}); err != nil {
		t.Fatalf("ReplaceContractTypes: %v", err)
	}
	if err := store.ReplaceLocations(ctx, "u1", []app.NotifyLocation{app.NotifyLocationBrazil}); err != nil {
		t.Fatalf("ReplaceLocations: %v", err)
	}
	if err := store.ReplaceMutedSources(ctx, "u1", []string{"lever"}); err != nil {
		t.Fatalf("ReplaceMutedSources: %v", err)
	}

	got, found, err := store.ReadFilter(ctx, "u1")
	if err != nil || !found || !got.IncludeNoStack {
		t.Fatalf("ReadFilter = (%+v, %v, %v)", got, found, err)
	}
	if !slices.Equal(got.Stacks, []domain.ProgrammingLanguage{domain.LanguageJava, domain.LanguageGo}) {
		t.Fatalf("Stacks = %v", got.Stacks)
	}
	if !slices.Equal(got.Locations, []app.NotifyLocation{app.NotifyLocationBrazil}) {
		t.Fatalf("Locations = %v", got.Locations)
	}
	if !slices.Equal(got.MutedSources, []string{"lever"}) {
		t.Fatalf("MutedSources = %v", got.MutedSources)
	}

	if err := store.SetIncludeNoStack(ctx, "u1", false); err != nil {
		t.Fatalf("SetIncludeNoStack: %v", err)
	}
	listed, err := store.ListFilters(ctx)
	if err != nil || len(listed) != 1 || listed[0].IncludeNoStack {
		t.Fatalf("ListFilters = (%+v, %v)", listed, err)
	}

	if err := store.DeleteFilter(ctx, "u1"); err != nil {
		t.Fatalf("DeleteFilter: %v", err)
	}
	deleted, found, err := store.ReadFilter(ctx, "u1")
	if err != nil || found || !deleted.IsEmpty() {
		t.Fatalf("after delete: filter=%+v found=%v err=%v", deleted, found, err)
	}

	if err := store.SetIncludeNoStack(ctx, "", true); !errors.Is(err, app.ErrInvalidMemberFilter) {
		t.Fatalf("empty user err = %v", err)
	}
	boom := errors.New("boom")
	store.FailWith(boom)
	if f, ok, err := store.ReadFilter(ctx, "u1"); !errors.Is(err, boom) || ok || !f.IsEmpty() {
		t.Fatalf("ReadFilter fail = (%+v, %v, %v)", f, ok, err)
	}
	if list, err := store.ListFilters(ctx); !errors.Is(err, boom) || list != nil {
		t.Fatalf("ListFilters fail = (%v, %v)", list, err)
	}
	if err := store.SetIncludeNoStack(ctx, "u1", true); !errors.Is(err, boom) {
		t.Fatalf("SetIncludeNoStack fail err = %v", err)
	}
	if err := store.ReplaceAreas(ctx, "u1", nil); !errors.Is(err, boom) {
		t.Fatalf("ReplaceAreas fail err = %v", err)
	}
	if err := store.ReplaceLocations(ctx, "u1", nil); !errors.Is(err, boom) {
		t.Fatalf("ReplaceLocations fail err = %v", err)
	}
	if err := store.DeleteFilter(ctx, "u1"); !errors.Is(err, boom) {
		t.Fatalf("DeleteFilter fail err = %v", err)
	}
}
