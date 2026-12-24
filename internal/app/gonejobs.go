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

type companyObservation struct {
	company  string
	seen     []domain.Fingerprint
	complete bool
}

type goneObservation struct {
	source    string
	closed    []domain.Fingerprint
	seen      []domain.Fingerprint
	fetched   bool
	complete  bool
	byCompany bool
	companies []companyObservation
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
	if err := g.markExpired(ctx, observed.source); err != nil {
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
		if observed.byCompany {
			return g.markCompaniesGone(ctx, observed)
		}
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
	return g.markAllGone(ctx, gone)
}

func (g *GoneJobs) markExpired(ctx context.Context, source string) error {
	expired, err := g.repository.ExpiredJobs(ctx, source, g.clock.Now())
	if err != nil {
		return fmt.Errorf("list the expired jobs of %s: %w", source, err)
	}
	return g.markAllGone(ctx, expired)
}

func (g *GoneJobs) markCompaniesGone(ctx context.Context, observed goneObservation) error {
	repo, ok := g.repository.(CompanyGoneRepository)
	if !ok {
		return fmt.Errorf("record the collection of %s: repository %T lacks per-company tracking",
			observed.source, g.repository)
	}
	var gone []domain.Fingerprint
	var failures []error
	for _, company := range observed.companies {
		if !company.complete {
			continue
		}
		missed, err := repo.RecordCompanyCollection(ctx, observed.source, company.company, company.seen)
		if err != nil {
			failures = append(failures, fmt.Errorf("record the collection of %s (%s): %w",
				observed.source, company.company, err))
			continue
		}
		for _, job := range missed {
			if job.Misses >= g.missedRuns {
				gone = append(gone, job.Fingerprint)
			}
		}
	}
	if err := g.markAllGone(ctx, gone); err != nil {
		failures = append(failures, err)
	}
	return errors.Join(failures...)
}

func (g *GoneJobs) markAllGone(ctx context.Context, gone []domain.Fingerprint) error {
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
		applyErr := g.poster.Apply(ctx, GonePost{
			Job: gone.Job, ThreadID: gone.ThreadID, ClassicPost: gone.ClassicPost, Action: declaration.Action,
		})
		if applyErr != nil {
			failed++
			state = GoneActionPending
			if attempts >= maxGoneActionAttempts {
				state = GoneActionGivenUp
			}
			g.logFailure(ctx, fingerprint, source, gone.ThreadID, state, applyErr)
			failures = append(failures, fmt.Errorf("act on the post of %s: %w", fingerprint, applyErr))
		}
		if err := g.repository.RecordGoneAction(ctx, fingerprint, state, attempts); err != nil {
			failures = append(failures, fmt.Errorf("record the action of %s: %w", fingerprint, err))
		}
	}
	return failed, errors.Join(failures...)
}

func (g *GoneJobs) logFailure(
	ctx context.Context,
	fingerprint domain.Fingerprint,
	source, threadID string,
	state GoneActionState,
	cause error,
) {
	level := slog.LevelWarn
	if state == GoneActionGivenUp {
		level = slog.LevelError
	}
	failed := &GonePostError{Step: "unknown"}
	errors.As(cause, &failed)
	g.logger.Log(ctx, level, "the action on the post of a gone job failed",
		"fingerprint", fingerprint, "source", source, "thread_id", threadID, "state", string(state),
		"step", failed.Step, "status", failed.Status, "code", failed.Code)
}
