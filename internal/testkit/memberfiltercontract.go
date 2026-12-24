package testkit

import (
	"context"
	"slices"
	"testing"
	"time"

	"vacant/internal/app"
	"vacant/internal/domain"
)

type MemberFilterHarness struct {
	Jobs       app.JobRepository
	Filters    app.MemberFilterStore
	Deliveries app.PendingDMStore
	Clock      *FakeClock
	Reopen     func(tb testing.TB) MemberFilterHarness
}

func RunMemberFilterContract(t *testing.T, open func(tb testing.TB) MemberFilterHarness) {
	t.Helper()
	ctx := context.Background()

	t.Run("saved filters survive a restart and each dimension can be replaced on its own", func(t *testing.T) {
		h := open(t)
		mustNil(t, "ReplaceStacks", h.Filters.ReplaceStacks(ctx, "member-1", []domain.ProgrammingLanguage{domain.LanguageGo, domain.LanguageJava}))
		mustNil(t, "ReplaceAreas", h.Filters.ReplaceAreas(ctx, "member-1", []domain.Area{domain.AreaBackend}))
		mustNil(t, "ReplaceLevels", h.Filters.ReplaceLevels(ctx, "member-1", []domain.Level{domain.LevelMid, domain.LevelSenior}))
		mustNil(t, "ReplaceWorkModels", h.Filters.ReplaceWorkModels(ctx, "member-1", []domain.WorkModel{domain.WorkModelRemote}))
		mustNil(t, "ReplaceContractTypes", h.Filters.ReplaceContractTypes(ctx, "member-1", []domain.ContractType{domain.ContractEmployee}))
		mustNil(t, "ReplaceLocations", h.Filters.ReplaceLocations(ctx, "member-1", []app.NotifyLocation{app.NotifyLocationBrazil}))

		h = h.Reopen(t)
		got, found, err := h.Filters.ReadFilter(ctx, "member-1")
		mustNil(t, "ReadFilter", err)
		if !found {
			t.Fatal("expected saved filter to exist after reopen")
		}
		if !got.IncludeNoStack {
			t.Fatal("expected IncludeNoStack to default to true")
		}
		assertEqualSlice(t, "Stacks", got.Stacks, []domain.ProgrammingLanguage{domain.LanguageJava, domain.LanguageGo})
		assertEqualSlice(t, "Areas", got.Areas, []domain.Area{domain.AreaBackend})
		assertEqualSlice(t, "Levels", got.Levels, []domain.Level{domain.LevelMid, domain.LevelSenior})
		assertEqualSlice(t, "WorkModels", got.WorkModels, []domain.WorkModel{domain.WorkModelRemote})
		assertEqualSlice(t, "ContractTypes", got.ContractTypes, []domain.ContractType{domain.ContractEmployee})
		assertEqualSlice(t, "Locations", got.Locations, []app.NotifyLocation{app.NotifyLocationBrazil})

		mustNil(t, "ReplaceAreas empty", h.Filters.ReplaceAreas(ctx, "member-1", nil))
		mustNil(t, "SetIncludeNoStack false", h.Filters.SetIncludeNoStack(ctx, "member-1", false))

		got, found, err = h.Filters.ReadFilter(ctx, "member-1")
		mustNil(t, "ReadFilter after partial update", err)
		if !found || got.IncludeNoStack || len(got.Areas) != 0 {
			t.Fatalf("after partial update = (%+v, %v)", got, found)
		}
		assertEqualSlice(t, "Stacks", got.Stacks, []domain.ProgrammingLanguage{domain.LanguageJava, domain.LanguageGo})
		assertEqualSlice(t, "Locations", got.Locations, []app.NotifyLocation{app.NotifyLocationBrazil})

		mustNil(t, "ReplaceLocations empty", h.Filters.ReplaceLocations(ctx, "member-1", nil))
		got, found, err = h.Filters.ReadFilter(ctx, "member-1")
		mustNil(t, "ReadFilter after clearing locations", err)
		if !found || len(got.Locations) != 0 {
			t.Fatalf("expected Locations cleared, got (%+v, %v)", got, found)
		}
	})

	t.Run("deleting member filters deletes pending deliveries too", func(t *testing.T) {
		h := open(t)
		mustNil(t, "ReplaceAreas m1", h.Filters.ReplaceAreas(ctx, "member-1", []domain.Area{domain.AreaBackend}))
		mustNil(t, "ReplaceAreas m2", h.Filters.ReplaceAreas(ctx, "member-2", []domain.Area{domain.AreaBackend}))

		job := ContractJob(t, "Backend Engineer", "https://jobs.example/1")
		mustNil(t, "SaveJob", h.Jobs.SaveJob(ctx, job))
		MustRecordThread(t, h.Jobs, job.Fingerprint(), "thread-1")

		mustNil(t, "DeleteFilter m1", h.Filters.DeleteFilter(ctx, "member-1"))
		deleted, found, err := h.Filters.ReadFilter(ctx, "member-1")
		mustNil(t, "ReadFilter m1", err)
		if found || !deleted.IsEmpty() {
			t.Fatalf("expected deleted filter not to be found, got (%+v, %v)", deleted, found)
		}

		h = h.Reopen(t)
		pending, err := h.Deliveries.PendingDMs(ctx)
		mustNil(t, "PendingDMs", err)
		if len(pending) != 1 || pending[0].UserID != "member-2" {
			t.Fatalf("PendingDMs = %+v, want only member-2", pending)
		}
	})

	t.Run("recording a thread queues one delivery per matching member atomically and only once", func(t *testing.T) {
		h := open(t)
		mustNil(t, "ReplaceAreas m1", h.Filters.ReplaceAreas(ctx, "member-1", []domain.Area{domain.AreaBackend}))
		mustNil(t, "ReplaceAreas m2", h.Filters.ReplaceAreas(ctx, "member-2", []domain.Area{domain.AreaFrontend}))

		job := ContractJob(t, "Backend Engineer", "https://jobs.example/1")
		mustNil(t, "SaveJob", h.Jobs.SaveJob(ctx, job))
		queued, err := h.Jobs.RecordThread(ctx, job.Fingerprint(), "thread-1")
		mustNil(t, "RecordThread first", err)
		if queued != 1 {
			t.Fatalf("RecordThread first queued = %d, want 1", queued)
		}
		queuedSecond, err := h.Jobs.RecordThread(ctx, job.Fingerprint(), "thread-1")
		mustNil(t, "RecordThread second", err)
		if queuedSecond != 0 {
			t.Fatalf("RecordThread second queued = %d, want 0", queuedSecond)
		}

		h = h.Reopen(t)
		pending, err := h.Deliveries.PendingDMs(ctx)
		mustNil(t, "PendingDMs", err)
		if len(pending) != 1 {
			t.Fatalf("PendingDMs = %+v, want 1 delivery", pending)
		}
		if pending[0].UserID != "member-1" || pending[0].Fingerprint != job.Fingerprint() ||
			pending[0].ThreadID != "thread-1" || pending[0].Title != job.Title() {
			t.Fatalf("pending[0] = %+v", pending[0])
		}

		mustNil(t, "RemovePendingDM", h.Deliveries.RemovePendingDM(ctx, "member-1", job.Fingerprint()))
		MustRecordThread(t, h.Jobs, job.Fingerprint(), "thread-1")

		pending, err = h.Deliveries.PendingDMs(ctx)
		mustNil(t, "PendingDMs after removal", err)
		if len(pending) != 0 {
			t.Fatalf("expected 0 pending DMs, got %+v", pending)
		}
	})

	t.Run("muted sources survive a restart, are replaced on their own and go with the filters", func(t *testing.T) {
		h := open(t)
		mustNil(t, "ReplaceAreas", h.Filters.ReplaceAreas(ctx, "member-1", []domain.Area{domain.AreaBackend}))
		mustNil(t, "ReplaceMutedSources", h.Filters.ReplaceMutedSources(ctx, "member-1", []string{"himalayas", "lever"}))

		h = h.Reopen(t)
		got, found, err := h.Filters.ReadFilter(ctx, "member-1")
		mustNil(t, "ReadFilter", err)
		if !found {
			t.Fatal("expected the member to exist after reopen")
		}
		assertEqualSlice(t, "MutedSources", got.MutedSources, []string{"himalayas", "lever"})
		assertEqualSlice(t, "Areas", got.Areas, []domain.Area{domain.AreaBackend})

		mustNil(t, "ReplaceMutedSources empty", h.Filters.ReplaceMutedSources(ctx, "member-1", nil))
		got, found, err = h.Filters.ReadFilter(ctx, "member-1")
		mustNil(t, "ReadFilter after unmuting", err)
		if !found || len(got.MutedSources) != 0 || len(got.Areas) != 1 {
			t.Fatalf("after unmuting = (%+v, %v), want only the area", got, found)
		}

		mustNil(t, "ReplaceMutedSources again", h.Filters.ReplaceMutedSources(ctx, "member-1", []string{"lever"}))
		mustNil(t, "DeleteFilter", h.Filters.DeleteFilter(ctx, "member-1"))
		mustNil(t, "ReplaceAreas after delete", h.Filters.ReplaceAreas(ctx, "member-1", []domain.Area{domain.AreaBackend}))
		got, found, err = h.Filters.ReadFilter(ctx, "member-1")
		mustNil(t, "ReadFilter after delete", err)
		if !found || len(got.MutedSources) != 0 {
			t.Fatalf("after delete = (%+v, %v), want no muted source", got, found)
		}
	})

	t.Run("a job of a muted source queues a delivery only for the other matching members", func(t *testing.T) {
		h := open(t)
		for _, member := range []string{"member-1", "member-2"} {
			mustNil(t, "ReplaceAreas "+member, h.Filters.ReplaceAreas(ctx, member, []domain.Area{domain.AreaBackend}))
		}
		mustNil(t, "ReplaceMutedSources m1", h.Filters.ReplaceMutedSources(ctx, "member-1", []string{"lever"}))
		mustNil(t, "ReplaceMutedSources m3", h.Filters.ReplaceMutedSources(ctx, "member-3", []string{"himalayas"}))

		muted := ContractJobFrom(t, "lever", "Backend Engineer", "https://jobs.example/muted")
		other := ContractJobFrom(t, "jobicy", "Backend Developer", "https://jobs.example/other")
		for thread, job := range map[string]domain.Job{"thread-1": muted, "thread-2": other} {
			mustNil(t, "SaveJob", h.Jobs.SaveJob(ctx, job))
			MustRecordThread(t, h.Jobs, job.Fingerprint(), thread)
		}

		pending, err := h.Deliveries.PendingDMs(ctx)
		mustNil(t, "PendingDMs", err)
		receivers := map[domain.Fingerprint][]string{}
		for _, dm := range pending {
			receivers[dm.Fingerprint] = append(receivers[dm.Fingerprint], dm.UserID)
		}
		assertEqualSlice(t, "receivers of the muted source", receivers[muted.Fingerprint()], []string{"member-2"})
		assertEqualSlice(t, "receivers of the other source", receivers[other.Fingerprint()], []string{"member-1", "member-2"})
	})

	t.Run("deliveries unsent for 24 hours are removed and not returned", func(t *testing.T) {
		h := open(t)
		mustNil(t, "ReplaceAreas m1", h.Filters.ReplaceAreas(ctx, "member-1", []domain.Area{domain.AreaBackend}))

		job := ContractJob(t, "Backend Engineer", "https://jobs.example/1")
		mustNil(t, "SaveJob", h.Jobs.SaveJob(ctx, job))
		MustRecordThread(t, h.Jobs, job.Fingerprint(), "thread-1")

		h.Clock.Advance(23 * time.Hour)
		pending, err := h.Deliveries.PendingDMs(ctx)
		mustNil(t, "PendingDMs before 24h", err)
		if len(pending) != 1 {
			t.Fatalf("expected 1 pending DM before 24h, got %d", len(pending))
		}

		h.Clock.Advance(time.Hour)
		pending, err = h.Deliveries.PendingDMs(ctx)
		mustNil(t, "PendingDMs at 24h", err)
		if len(pending) != 0 {
			t.Fatalf("expected 0 pending DMs at 24h, got %+v", pending)
		}

		h = h.Reopen(t)
		pending, err = h.Deliveries.PendingDMs(ctx)
		mustNil(t, "PendingDMs after reopen", err)
		if len(pending) != 0 {
			t.Fatalf("expected expired DM to stay removed after reopen, got %+v", pending)
		}
	})
}

func assertEqualSlice[T comparable](t *testing.T, name string, got, want []T) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("%s = %v, want %v", name, got, want)
	}
}
