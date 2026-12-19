package app

import (
	"context"
	"fmt"
	"log/slog"
	"slices"

	"vacant/internal/domain"
)

type PublishJob struct {
	renderer   PostRenderer
	roles      RoleReader
	repository JobRepository
	publisher  Publisher
	logger     *slog.Logger
}

func NewPublishJob(
	renderer PostRenderer,
	roles RoleReader,
	repository JobRepository,
	publisher Publisher,
	logger *slog.Logger,
) *PublishJob {
	return &PublishJob{
		renderer:   renderer,
		roles:      roles,
		repository: repository,
		publisher:  publisher,
		logger:     logger,
	}
}

func notificationRoleIDs(records []RoleRecord, job domain.Job) []string {
	var ids []string
	for _, wanted := range []RoleRecord{
		{Kind: RoleKindArea, Value: string(job.Area())},
		{Kind: RoleKindLevel, Value: string(job.Level())},
	} {
		index := slices.IndexFunc(records, func(record RoleRecord) bool {
			return record.Kind == wanted.Kind && record.Value == wanted.Value
		})
		if index >= 0 {
			ids = append(ids, records[index].ID)
		}
	}
	return ids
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
	records, err := p.roles.ListRoles(ctx)
	if err != nil {
		return fmt.Errorf("read the notification roles for %s: %w", fingerprint, err)
	}
	post, err := p.renderer.RenderMentioning(job, evaluation, notificationRoleIDs(records, job))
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
