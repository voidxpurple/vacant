package app

import (
	"context"
	"errors"
	"fmt"

	"vacant/internal/domain"
)

type Extractor func(raw RawJob) (Candidate, error)

type SourceReport struct {
	Source     string
	Fetched    int
	Published  int
	Duplicates int
	Rejected   int
	Failed     int
	Err        error

	PublishFailed int
	PublishErr    error
}

type CollectReport struct {
	Sources []SourceReport
}

type CollectJobs struct {
	sources    []JobSource
	extract    Extractor
	policy     domain.LanguagePolicy
	repository JobRepository
	publish    *PublishJob
}

func NewCollectJobs(
	sources []JobSource,
	extract Extractor,
	policy domain.LanguagePolicy,
	repository JobRepository,
	publish *PublishJob,
) *CollectJobs {
	return &CollectJobs{
		sources:    sources,
		extract:    extract,
		policy:     policy,
		repository: repository,
		publish:    publish,
	}
}

func (c *CollectJobs) Run(ctx context.Context) (CollectReport, error) {
	var report CollectReport
	for _, source := range c.sources {
		if err := ctx.Err(); err != nil {
			return report, fmt.Errorf("collect jobs: %w", err)
		}
		report.Sources = append(report.Sources, c.collect(ctx, source))
	}
	return report, nil
}

type outcome int

const (
	outcomePublished outcome = iota
	outcomeDuplicate
	outcomeRejected
	outcomeFailed
	outcomePublishFailed
)

func (c *CollectJobs) collect(ctx context.Context, source JobSource) SourceReport {
	report := SourceReport{Source: source.Name()}
	raws, err := source.Fetch(ctx)
	if err != nil {
		report.Err = fmt.Errorf("fetch %s: %w", report.Source, err)
		return report
	}
	report.Fetched = len(raws)
	var failures, publishFailures []error
	for _, raw := range raws {
		result, err := c.process(ctx, raw)
		switch result {
		case outcomePublished:
			report.Published++
		case outcomeDuplicate:
			report.Duplicates++
		case outcomeRejected:
			report.Rejected++
		case outcomeFailed:
			report.Failed++
			failures = append(failures, err)
		case outcomePublishFailed:
			report.PublishFailed++
			publishFailures = append(publishFailures, err)
		}
	}
	report.Err = errors.Join(failures...)
	report.PublishErr = errors.Join(publishFailures...)
	return report
}

func (c *CollectJobs) process(ctx context.Context, raw RawJob) (outcome, error) {
	candidate, err := c.extract(raw)
	if err != nil {
		return outcomeFailed, fmt.Errorf("extract %s: %w", raw.SourceURL, err)
	}
	job, err := domain.NewJob(candidate.JobCandidate)
	if err != nil {
		var invalid *domain.JobError
		if !errors.As(err, &invalid) {
			return outcomeFailed, fmt.Errorf("build job %s: %w", raw.SourceURL, err)
		}
		return c.reject(ctx, raw, invalid.Reason)
	}
	evaluation := c.policy.Evaluate(job.Area(), job.StackLanguages(), candidate.Frameworks)
	if evaluation.Rejected() {
		return c.reject(ctx, raw, evaluation.Reason)
	}
	published, err := c.repository.IsPublished(ctx, job.Fingerprint())
	if err != nil {
		return outcomeFailed, fmt.Errorf("check %s: %w", raw.SourceURL, err)
	}
	if published {
		return outcomeDuplicate, nil
	}
	if err := c.publish.Run(ctx, job, evaluation); err != nil {
		return outcomePublishFailed, fmt.Errorf("publish %s: %w", raw.SourceURL, err)
	}
	return outcomePublished, nil
}

func (c *CollectJobs) reject(ctx context.Context, raw RawJob, reason domain.RejectionReason) (outcome, error) {
	if err := c.repository.SaveRejection(ctx, raw, reason); err != nil {
		return outcomeFailed, fmt.Errorf("record rejection of %s: %w", raw.SourceURL, err)
	}
	return outcomeRejected, nil
}
