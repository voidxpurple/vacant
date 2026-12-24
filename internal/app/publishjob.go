package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"vacant/internal/domain"
)

type unrecordedThread struct {
	source   string
	threadID string
}

type PublishJob struct {
	renderers  RendererSource
	repository JobRepository
	publisher  Publisher
	notifier   DMNotifier
	logger     *slog.Logger

	mu         sync.Mutex
	unrecorded map[domain.Fingerprint]unrecordedThread
}

type PublishOption func(*PublishJob)

func WithDMNotifier(notifier DMNotifier) PublishOption {
	return func(p *PublishJob) { p.notifier = notifier }
}

func NewPublishJob(
	renderers RendererSource,
	repository JobRepository,
	publisher Publisher,
	logger *slog.Logger,
	opts ...PublishOption,
) *PublishJob {
	p := &PublishJob{
		renderers:  renderers,
		repository: repository,
		publisher:  publisher,
		logger:     logger,
		unrecorded: map[domain.Fingerprint]unrecordedThread{},
	}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

type publishResult struct {
	created        bool
	listed         bool
	queuedDMs      int
	queuedDMsKnown bool
}

func (p *PublishJob) Run(ctx context.Context, job domain.Job, evaluation domain.LanguageEvaluation) error {
	return p.run(ctx, job, evaluation, &publishResult{})
}

func (p *PublishJob) run(
	ctx context.Context, job domain.Job, evaluation domain.LanguageEvaluation, result *publishResult,
) error {
	fingerprint := job.Fingerprint()
	duplicate, err := p.repository.IsDuplicate(ctx, fingerprint)
	if err != nil {
		return fmt.Errorf("check %s: %w", fingerprint, err)
	}
	if duplicate {
		p.clearUnrecorded(fingerprint)
		return nil
	}
	if threadID, ok := p.unrecordedThread(fingerprint); ok {
		return p.recordThread(ctx, fingerprint, job.SourceName(), threadID, result)
	}
	if !job.MeetsForumMinimum() {
		return p.list(ctx, job, result)
	}
	renderer, err := p.renderers(ctx)
	if err != nil {
		return fmt.Errorf("render %s: %w", fingerprint, err)
	}
	post, err := renderer.Render(job, evaluation)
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
	result.created = true
	return p.recordThread(ctx, fingerprint, job.SourceName(), threadID, result)
}

func (p *PublishJob) list(ctx context.Context, job domain.Job, result *publishResult) error {
	fingerprint := job.Fingerprint()
	if err := p.repository.SaveJob(ctx, job); err != nil {
		return fmt.Errorf("save %s: %w", fingerprint, err)
	}
	queued, err := p.repository.RecordListed(ctx, fingerprint)
	if errors.Is(err, ErrDMsNotQueued) {
		if p.logger != nil {
			p.logger.ErrorContext(ctx, "job listed, but DMs were not queued", "fingerprint", fingerprint, "error", err)
		}
		result.listed = true
		return nil
	}
	if err != nil {
		return fmt.Errorf("list %s: %w", fingerprint, err)
	}
	if p.notifier != nil {
		p.notifier.NotifyPendingDMs()
	}
	result.listed = true
	result.queuedDMs, result.queuedDMsKnown = queued, true
	return nil
}

func (p *PublishJob) HasUnrecordedThread(fingerprint domain.Fingerprint) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	_, ok := p.unrecorded[fingerprint]
	return ok
}

func (p *PublishJob) RetryPendingThreads(ctx context.Context, source string) (int, int, error) {
	entries := p.unrecordedFor(source)
	recorded := 0
	failed := 0
	var failures []error
	for fingerprint, threadID := range entries {
		if err := p.recordThread(ctx, fingerprint, source, threadID, &publishResult{}); err != nil {
			failed++
			failures = append(failures, err)
			continue
		}
		recorded++
	}
	return recorded, failed, errors.Join(failures...)
}

func (p *PublishJob) unrecordedThread(fingerprint domain.Fingerprint) (string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	entry, ok := p.unrecorded[fingerprint]
	return entry.threadID, ok
}

func (p *PublishJob) unrecordedFor(source string) map[domain.Fingerprint]string {
	p.mu.Lock()
	defer p.mu.Unlock()
	entries := map[domain.Fingerprint]string{}
	for fingerprint, entry := range p.unrecorded {
		if entry.source == source {
			entries[fingerprint] = entry.threadID
		}
	}
	return entries
}

func (p *PublishJob) clearUnrecorded(fingerprint domain.Fingerprint) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.unrecorded, fingerprint)
}

func (p *PublishJob) recordThread(
	ctx context.Context, fingerprint domain.Fingerprint, source, threadID string, result *publishResult,
) error {
	queued, err := p.repository.RecordThread(ctx, fingerprint, threadID)
	if err != nil {
		if errors.Is(err, ErrDMsNotQueued) {
			p.clearUnrecorded(fingerprint)
			if p.logger != nil {
				p.logger.ErrorContext(ctx, "post published and thread recorded, but DMs were not queued",
					"fingerprint", fingerprint, "thread_id", threadID, "error", err)
			}
			return nil
		}
		p.mu.Lock()
		p.unrecorded[fingerprint] = unrecordedThread{source: source, threadID: threadID}
		p.mu.Unlock()
		if p.logger != nil {
			p.logger.ErrorContext(ctx, "post published but its thread was not recorded",
				"fingerprint", fingerprint, "thread_id", threadID, "error", err)
		}
		return fmt.Errorf("record thread %s of %s: %w", threadID, fingerprint, err)
	}
	p.clearUnrecorded(fingerprint)
	if p.notifier != nil {
		p.notifier.NotifyPendingDMs()
	}
	result.queuedDMs, result.queuedDMsKnown = queued, true
	return nil
}
