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

		h = h.Reopen(t)
		got, found, err := h.Filters.ReadFilter(ctx, "member-1")
		mustNil(t, "ReadFilter", err)
		if !found {
			t.Fatal("expected saved filter to exist after reopen")
		}
		if !got.IncludeNoStack {
			t.Fatal("expected IncludeNoStack to default to true")
		}
		if !slices.Equal(got.Stacks, []domain.ProgrammingLanguage{domain.LanguageJava, domain.LanguageGo}) {
			t.Fatalf("Stacks = %v", got.Stacks)
		}
		if !slices.Equal(got.Areas, []domain.Area{domain.AreaBackend}) {
			t.Fatalf("Areas = %v", got.Areas)
		}
		if !slices.Equal(got.Levels, []domain.Level{domain.LevelMid, domain.LevelSenior}) {
			t.Fatalf("Levels = %v", got.Levels)
		}
		if !slices.Equal(got.WorkModels, []domain.WorkModel{domain.WorkModelRemote}) {
			t.Fatalf("WorkModels = %v", got.WorkModels)
		}
		if !slices.Equal(got.ContractTypes, []domain.ContractType{domain.ContractEmployee}) {
			t.Fatalf("ContractTypes = %v", got.ContractTypes)
		}

		mustNil(t, "ReplaceAreas empty", h.Filters.ReplaceAreas(ctx, "member-1", nil))
		mustNil(t, "SetIncludeNoStack false", h.Filters.SetIncludeNoStack(ctx, "member-1", false))

		got, found, err = h.Filters.ReadFilter(ctx, "member-1")
		mustNil(t, "ReadFilter after partial update", err)
		if !found {
			t.Fatal("expected filter record to exist")
		}
		if got.IncludeNoStack {
			t.Fatal("expected IncludeNoStack to be false")
		}
		if len(got.Areas) != 0 {
			t.Fatalf("expected Areas to be cleared, got %v", got.Areas)
		}
		if !slices.Equal(got.Stacks, []domain.ProgrammingLanguage{domain.LanguageJava, domain.LanguageGo}) {
			t.Fatalf("expected Stacks unchanged, got %v", got.Stacks)
		}
	})

	t.Run("deleting member filters deletes pending deliveries too", func(t *testing.T) {
		h := open(t)
		mustNil(t, "ReplaceAreas m1", h.Filters.ReplaceAreas(ctx, "member-1", []domain.Area{domain.AreaBackend}))
		mustNil(t, "ReplaceAreas m2", h.Filters.ReplaceAreas(ctx, "member-2", []domain.Area{domain.AreaBackend}))

		job := ContractJob(t, "Backend Engineer", "https://jobs.example/1")
		mustNil(t, "SaveJob", h.Jobs.SaveJob(ctx, job))
		mustNil(t, "RecordThread", h.Jobs.RecordThread(ctx, job.Fingerprint(), "thread-1"))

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
		mustNil(t, "RecordThread first", h.Jobs.RecordThread(ctx, job.Fingerprint(), "thread-1"))
		mustNil(t, "RecordThread second", h.Jobs.RecordThread(ctx, job.Fingerprint(), "thread-1"))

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
		mustNil(t, "RecordThread after removal", h.Jobs.RecordThread(ctx, job.Fingerprint(), "thread-1"))

		pending, err = h.Deliveries.PendingDMs(ctx)
		mustNil(t, "PendingDMs after removal", err)
		if len(pending) != 0 {
			t.Fatalf("expected 0 pending DMs, got %+v", pending)
		}
	})

	t.Run("deliveries unsent for 24 hours are removed and not returned", func(t *testing.T) {
		h := open(t)
		mustNil(t, "ReplaceAreas m1", h.Filters.ReplaceAreas(ctx, "member-1", []domain.Area{domain.AreaBackend}))

		job := ContractJob(t, "Backend Engineer", "https://jobs.example/1")
		mustNil(t, "SaveJob", h.Jobs.SaveJob(ctx, job))
		mustNil(t, "RecordThread", h.Jobs.RecordThread(ctx, job.Fingerprint(), "thread-1"))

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
