package testkit_test

import (
	"errors"
	"testing"

	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

func TestFakesListJobsAndKeepTheMissingDataChoice(t *testing.T) {
	ctx := t.Context()
	filters := testkit.NewFakeMemberFilterStore()
	repository := testkit.NewFakeRepository()
	repository.WithMemberFilters(filters)
	if err := filters.ReplaceAreas(ctx, "member-1", []domain.Area{domain.AreaBackend}); err != nil {
		t.Fatalf("ReplaceAreas: %v", err)
	}
	if err := filters.SetIncludeMissingData(ctx, "member-2", false); err != nil {
		t.Fatalf("SetIncludeMissingData: %v", err)
	}
	got, found, err := filters.ReadFilter(ctx, "member-2")
	if err != nil || !found || got.IncludeMissingData || !got.IncludeNoStack {
		t.Fatalf("ReadFilter = (%+v, %v)", got, err)
	}

	job := testkit.SparseJob(t, "fixture", "Backend", "https://jobs.example/sparse")
	if err := repository.SaveJob(ctx, job); err != nil {
		t.Fatalf("SaveJob: %v", err)
	}
	for i, want := range []int{1, 0} {
		queued, err := repository.RecordListed(ctx, job.Fingerprint())
		if err != nil || queued != want {
			t.Fatalf("RecordListed %d = (%d, %v), want %d", i, queued, err, want)
		}
	}
	result, err := repository.SearchJobs(ctx, app.Query{Page: 1, ExcludeMissingData: true})
	if err != nil || result.Total != 0 {
		t.Fatalf("SearchJobs = (%+v, %v), want nothing", result, err)
	}
	boom := errors.New("boom")
	repository.FailWith(boom)
	queued, err := repository.RecordListed(ctx, job.Fingerprint())
	if !errors.Is(err, boom) || queued != 0 {
		t.Fatalf("RecordListed = (%d, %v), want %v", queued, err, boom)
	}
}
