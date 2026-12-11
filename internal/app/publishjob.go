package app

import (
	"context"
	"fmt"
	"log/slog"

	"vacant/internal/domain"
)

type PublishJob struct {
	renderer   PostRenderer
	repository JobRepository
	publisher  Publisher
	logger     *slog.Logger
}

func NewPublishJob(
	renderer PostRenderer,
	repository JobRepository,
	publisher Publisher,
	logger *slog.Logger,
) *PublishJob {
	return &PublishJob{
		renderer:   renderer,
		repository: repository,
		publisher:  publisher,
		logger:     logger,
	}
}

func (p *PublishJob) Run(ctx context.Context, job domain.Job, evaluation domain.LanguageEvaluation) error {
	fingerprint := job.Fingerprint()
	published, err := p.repository.IsPublished(ctx, fingerprint)
	if err != nil {
		return fmt.Errorf("check %s: %w", fingerprint, err)
	}
	if published {
		return nil
	}
	post, err := p.renderer.Render(job, evaluation)
	if err != nil {
		return fmt.Errorf("render %s: %w", fingerprint, err)
	}
	if err := p.repository.SaveJob(ctx, job); err != nil {
		return fmt.Errorf("save %s: %w", fingerprint, err)
	}
	threadID, err := p.publisher.Publish(ctx, post)
	if err != nil {
		return fmt.Errorf("publish %s: %w", fingerprint, err)
	}
	if err := p.repository.RecordThread(ctx, fingerprint, threadID); err != nil {
		p.logger.ErrorContext(ctx, "post published but its thread was not recorded",
			"fingerprint", fingerprint, "thread_id", threadID, "error", err)
		return fmt.Errorf("record thread %s of %s: %w", threadID, fingerprint, err)
	}
	return nil
}
