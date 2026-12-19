package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"vacant/internal/domain"
)

const maxGoneActionAttempts = 5

type GoneJobs struct {
	repository GoneRepository
	poster     GonePoster
	clock      Clock
	missedRuns int
	logger     *slog.Logger
}

func NewGoneJobs(
	repository GoneRepository, poster GonePoster, clock Clock, missedRuns int, logger *slog.Logger,
) (*GoneJobs, error) {
	if missedRuns < 1 {
		return nil, fmt.Errorf("missed runs must be at least 1, got %d", missedRuns)
	}
	return &GoneJobs{
		repository: repository, poster: poster, clock: clock, missedRuns: missedRuns, logger: logger,
	}, nil
}

type goneObservation struct {
	source   string
	closed   []domain.Fingerprint
	seen     []domain.Fingerprint
	fetched  bool
	complete bool
}

type goneReport struct {
	failed int
	err    error
}

func (g *GoneJobs) run(ctx context.Context, declaration GoneDeclaration, observed goneObservation) goneReport {
	if declaration.Mode == GoneNever || declaration.Action == GoneActionNone {
		return goneReport{}
	}
	var failures []error
	if err := g.markGone(ctx, declaration, observed); err != nil {
		failures = append(failures, err)
	}
	failed, err := g.act(ctx, declaration, observed.source)
	if err != nil {
		failures = append(failures, err)
	}
	return goneReport{failed: failed, err: errors.Join(failures...)}
}

func (g *GoneJobs) markGone(ctx context.Context, declaration GoneDeclaration, observed goneObservation) error {
	var gone []domain.Fingerprint
	switch declaration.Mode {
	case GoneByStatus:
		gone = observed.closed
	case GoneByAbsence:
		if !observed.complete {
			return nil
		}
		missed, err := g.repository.RecordCollection(ctx, observed.source, observed.seen)
		if err != nil {
			return fmt.Errorf("record the collection of %s: %w", observed.source, err)
		}
		for _, job := range missed {
			if job.Misses >= g.missedRuns {
				gone = append(gone, job.Fingerprint)
			}
		}
	case GoneNever:
		return nil
	}
	var failures []error
	for _, fingerprint := range gone {
		if err := g.repository.MarkGone(ctx, fingerprint, g.clock.Now()); err != nil {
			failures = append(failures, fmt.Errorf("mark %s gone: %w", fingerprint, err))
		}
	}
	return errors.Join(failures...)
}

func (g *GoneJobs) act(ctx context.Context, declaration GoneDeclaration, source string) (int, error) {
	pending, err := g.repository.PendingGoneActions(ctx, source)
	if err != nil {
		return 0, fmt.Errorf("list the gone posts of %s: %w", source, err)
	}
	failed := 0
	var failures []error
	for _, gone := range pending {
		if err := ctx.Err(); err != nil {
			return failed, errors.Join(append(failures, fmt.Errorf("act on gone posts: %w", err))...)
		}
		fingerprint := gone.Job.Fingerprint()
		attempts := gone.Attempts + 1
		state := GoneActionDone
		applyErr := g.poster.Apply(ctx, GonePost{Job: gone.Job, ThreadID: gone.ThreadID, Action: declaration.Action})
		if applyErr != nil {
			failed++
			state = GoneActionPending
			if attempts >= maxGoneActionAttempts {
				state = GoneActionGivenUp
			}
			g.logFailure(ctx, fingerprint, source, gone.ThreadID, state)
			failures = append(failures, fmt.Errorf("act on the post of %s: %w", fingerprint, applyErr))
		}
		if err := g.repository.RecordGoneAction(ctx, fingerprint, state, attempts); err != nil {
			failures = append(failures, fmt.Errorf("record the action of %s: %w", fingerprint, err))
		}
	}
	return failed, errors.Join(failures...)
}

func (g *GoneJobs) logFailure(
	ctx context.Context, fingerprint domain.Fingerprint, source, threadID string, state GoneActionState,
) {
	level := slog.LevelWarn
	if state == GoneActionGivenUp {
		level = slog.LevelError
	}
	g.logger.Log(ctx, level, "the action on the post of a gone job failed",
		"fingerprint", fingerprint, "source", source, "thread_id", threadID, "state", string(state))
}
