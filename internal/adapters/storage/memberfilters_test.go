package storage_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"vacant/internal/adapters/storage"
	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

func TestMemberFilterRepositoryPassesTheContract(t *testing.T) {
	testkit.RunMemberFilterContract(t, func(tb testing.TB) testkit.MemberFilterHarness {
		clock := testkit.NewFakeClock(time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC))
		path := filepath.Join(tb.TempDir(), "vacant.db")
		current := openFile(tb, path)

		makeHarness := func() testkit.MemberFilterHarness {
			repo := storage.NewJobRepository(current, clock)
			filters := storage.NewMemberFilterRepository(current, clock)
			return testkit.MemberFilterHarness{
				Jobs:       repo,
				Filters:    filters,
				Deliveries: filters,
				Clock:      clock,
				Reopen: func(tb testing.TB) testkit.MemberFilterHarness {
					if err := current.Close(); err != nil {
						tb.Fatalf("close: %v", err)
					}
					current = openFile(tb, path)
					repo := storage.NewJobRepository(current, clock)
					filters := storage.NewMemberFilterRepository(current, clock)
					return testkit.MemberFilterHarness{
						Jobs:       repo,
						Filters:    filters,
						Deliveries: filters,
						Clock:      clock,
					}
				},
			}
		}
		return makeHarness()
	})
}

func TestMemberFilterRepositoryEdgeCases(t *testing.T) {
	ctx := context.Background()
	clock := testkit.NewFakeClock(time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC))
	db := openFile(t, filepath.Join(t.TempDir(), "vacant.db"))
	repo := storage.NewMemberFilterRepository(db, clock)

	if got, found, err := repo.ReadFilter(ctx, "unknown"); err != nil || found || !got.IsEmpty() {
		t.Fatalf("ReadFilter(unknown) = (%+v, %v, %v), want (empty, false, nil)", got, found, err)
	}
	if got, found, err := repo.ReadFilter(ctx, ""); !errors.Is(err, app.ErrInvalidMemberFilter) || found || !got.IsEmpty() {
		t.Fatalf("ReadFilter('') = (%+v, %v, %v), want ErrInvalidMemberFilter", got, found, err)
	}
	if err := repo.SetIncludeNoStack(ctx, "", true); !errors.Is(err, app.ErrInvalidMemberFilter) {
		t.Fatalf("SetIncludeNoStack('') = %v, want ErrInvalidMemberFilter", err)
	}
	if err := repo.DeleteFilter(ctx, ""); !errors.Is(err, app.ErrInvalidMemberFilter) {
		t.Fatalf("DeleteFilter('') = %v, want ErrInvalidMemberFilter", err)
	}
	if err := repo.RemovePendingDM(ctx, "", "fp"); !errors.Is(err, app.ErrInvalidMemberFilter) {
		t.Fatalf("RemovePendingDM('') = %v, want ErrInvalidMemberFilter", err)
	}
	if err := repo.ReplaceAreas(ctx, "", nil); !errors.Is(err, app.ErrInvalidMemberFilter) {
		t.Fatalf("ReplaceAreas('') = %v, want ErrInvalidMemberFilter", err)
	}
	if err := repo.ReplaceAreas(ctx, "m1", []domain.Area{"not-an-area"}); !errors.Is(err, app.ErrInvalidMemberFilter) {
		t.Fatalf("ReplaceAreas(invalid) = %v, want ErrInvalidMemberFilter", err)
	}

	if err := repo.ReplaceStacks(ctx, "m2", []domain.ProgrammingLanguage{domain.LanguageGo, domain.LanguageGo}); err != nil {
		t.Fatalf("ReplaceStacks: %v", err)
	}
	if err := repo.ReplaceAreas(ctx, "m1", []domain.Area{domain.AreaBackend}); err != nil {
		t.Fatalf("ReplaceAreas: %v", err)
	}
	all, err := repo.ListFilters(ctx)
	if err != nil {
		t.Fatalf("ListFilters: %v", err)
	}
	if len(all) != 2 || all[0].UserID != "m1" || all[1].UserID != "m2" || len(all[1].Stacks) != 1 {
		t.Fatalf("ListFilters = %+v", all)
	}
	if err := repo.DeleteFilter(ctx, "nonexistent"); err != nil {
		t.Fatalf("DeleteFilter(nonexistent): %v", err)
	}
	if err := repo.RemovePendingDM(ctx, "m1", "nonexistent"); err != nil {
		t.Fatalf("RemovePendingDM(nonexistent): %v", err)
	}
}
