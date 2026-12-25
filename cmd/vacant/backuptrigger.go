package main

import (
	"context"
	"fmt"
	"log/slog"

	"vacant/internal/adapters/storage"
	"vacant/internal/app"
	"vacant/internal/domain"
)

type snapshotRequests chan struct{}

func newSnapshotRequests() snapshotRequests {
	return make(snapshotRequests, 1)
}

func (r snapshotRequests) request() {
	select {
	case r <- struct{}{}:
	default:
	}
}

func (r snapshotRequests) discard() {
	select {
	case <-r:
	default:
	}
}

func requestAfter(err error, action string, request func()) error {
	if err != nil {
		return fmt.Errorf("%s: %w", action, err)
	}
	request()
	return nil
}

type triggeringRecords struct {
	*storage.SetupRecords
	request func()
}

func (r triggeringRecords) WriteSetup(ctx context.Context, record app.SetupRecord) error {
	return requestAfter(r.SetupRecords.WriteSetup(ctx, record), "save the setup record", r.request)
}

type triggeringFilters struct {
	*storage.MemberFilterRepository
	request func()
}

func (f triggeringFilters) saved(err error) error {
	return requestAfter(err, "save the member filter", f.request)
}

func (f triggeringFilters) SetIncludeNoStack(ctx context.Context, userID string, include bool) error {
	return f.saved(f.MemberFilterRepository.SetIncludeNoStack(ctx, userID, include))
}

func (f triggeringFilters) SetIncludeMissingData(ctx context.Context, userID string, include bool) error {
	return f.saved(f.MemberFilterRepository.SetIncludeMissingData(ctx, userID, include))
}

func (f triggeringFilters) ReplaceStacks(
	ctx context.Context, userID string, stacks []domain.ProgrammingLanguage,
) error {
	return f.saved(f.MemberFilterRepository.ReplaceStacks(ctx, userID, stacks))
}

func (f triggeringFilters) ReplaceAreas(ctx context.Context, userID string, areas []domain.Area) error {
	return f.saved(f.MemberFilterRepository.ReplaceAreas(ctx, userID, areas))
}

func (f triggeringFilters) ReplaceLevels(ctx context.Context, userID string, levels []domain.Level) error {
	return f.saved(f.MemberFilterRepository.ReplaceLevels(ctx, userID, levels))
}

func (f triggeringFilters) ReplaceWorkModels(
	ctx context.Context, userID string, workModels []domain.WorkModel,
) error {
	return f.saved(f.MemberFilterRepository.ReplaceWorkModels(ctx, userID, workModels))
}

func (f triggeringFilters) ReplaceContractTypes(
	ctx context.Context, userID string, contractTypes []domain.ContractType,
) error {
	return f.saved(f.MemberFilterRepository.ReplaceContractTypes(ctx, userID, contractTypes))
}

func (f triggeringFilters) ReplaceLocations(
	ctx context.Context, userID string, locations []app.NotifyLocation,
) error {
	return f.saved(f.MemberFilterRepository.ReplaceLocations(ctx, userID, locations))
}

func (f triggeringFilters) ReplaceMutedSources(ctx context.Context, userID string, sourceNames []string) error {
	return f.saved(f.MemberFilterRepository.ReplaceMutedSources(ctx, userID, sourceNames))
}

func (f triggeringFilters) DeleteFilter(ctx context.Context, userID string) error {
	return requestAfter(f.MemberFilterRepository.DeleteFilter(ctx, userID), "remove the member filter", f.request)
}

type jobCounter interface {
	CountJobs(ctx context.Context) (int, error)
}

func collectionTrigger(
	ctx context.Context, jobs jobCounter, log *slog.Logger, request func(),
) func(context.Context, app.CollectReport) {
	count := func(ctx context.Context) (int, bool) {
		total, err := jobs.CountJobs(ctx)
		if err != nil && ctx.Err() == nil {
			log.WarnContext(ctx, "cannot count the jobs", "error", err)
		}
		return total, err == nil
	}
	known, hasBaseline := count(ctx)
	return func(ctx context.Context, report app.CollectReport) {
		total, counted := count(ctx)
		stored := !counted || !hasBaseline || total > known
		if counted {
			known, hasBaseline = total, true
		}
		for _, source := range report.Sources {
			stored = stored || source.Published > 0 || source.Listed > 0
		}
		if stored {
			request()
		}
	}
}
