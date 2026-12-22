package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"vacant/internal/domain"
)

const (
	maxJobAge           = 30 * 24 * time.Hour
	maxPublishPerSource = 15
	staleLabel          = "Stale"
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

	GoneFailed int
	GoneErr    error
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
	gone       *GoneJobs
	clock      Clock
	logger     *slog.Logger
}

func NewCollectJobs(
	sources []JobSource,
	extract Extractor,
	policy domain.LanguagePolicy,
	repository JobRepository,
	publish *PublishJob,
	gone *GoneJobs,
	clock Clock,
	logger *slog.Logger,
) *CollectJobs {
	return &CollectJobs{
		sources:    sources,
		extract:    extract,
		policy:     policy,
		repository: repository,
		publish:    publish,
		gone:       gone,
		clock:      clock,
		logger:     logger,
	}
}

func declarationOf(source JobSource) GoneDeclaration {
	declarer, ok := source.(GoneDeclarer)
	if !ok {
		return GoneDeclaration{}
	}
	return declarer.Gone()
}

type queuedJob struct {
	source     int
	url        string
	job        domain.Job
	evaluation domain.LanguageEvaluation
}

func (c *CollectJobs) Run(ctx context.Context) (CollectReport, error) {
	var report CollectReport
	var queue []queuedJob
	var observations []goneObservation
	seen := map[domain.Fingerprint]bool{}
	for _, source := range c.sources {
		if err := ctx.Err(); err != nil {
			return report, fmt.Errorf("collect jobs: %w", err)
		}
		sourceReport, queued, observed := c.collect(ctx, source, seen)
		for i := range queued {
			queued[i].source = len(report.Sources)
		}
		queue = append(queue, queued...)
		report.Sources = append(report.Sources, sourceReport)
		observations = append(observations, observed)
	}
	if err := c.publishInOrder(ctx, &report, queue); err != nil {
		return report, err
	}
	c.handleGone(ctx, &report, observations)
	return report, nil
}

func (c *CollectJobs) handleGone(ctx context.Context, report *CollectReport, observations []goneObservation) {
	if c.gone == nil {
		return
	}
	for i, source := range c.sources {
		if !observations[i].fetched {
			continue
		}
		result := c.gone.run(ctx, declarationOf(source), observations[i])
		report.Sources[i].GoneFailed = result.failed
		report.Sources[i].GoneErr = result.err
	}
}

func SalaryKindRank(kind domain.SalaryKind) int {
	switch kind {
	case domain.SalaryFixed:
		return 0
	case domain.SalaryRange:
		return 1
	default:
		return 2
	}
}

func (c *CollectJobs) publishInOrder(ctx context.Context, report *CollectReport, queue []queuedJob) error {
	slices.SortStableFunc(queue, func(a, b queuedJob) int {
		return SalaryKindRank(a.job.Salary().Kind()) - SalaryKindRank(b.job.Salary().Kind())
	})
	publishFailures := make([][]error, len(report.Sources))
	for _, queued := range queue {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("collect jobs: %w", err)
		}
		sourceReport := &report.Sources[queued.source]
		if err := c.publish.Run(ctx, queued.job, queued.evaluation); err != nil {
			sourceReport.PublishFailed++
			publishFailures[queued.source] = append(
				publishFailures[queued.source], fmt.Errorf("publish %s: %w", queued.url, err))
			continue
		}
		sourceReport.Published++
	}
	for i, failures := range publishFailures {
		if joined := errors.Join(failures...); joined != nil {
			report.Sources[i].PublishErr = errors.Join(report.Sources[i].PublishErr, joined)
		}
	}
	return nil
}

type outcome int

const (
	outcomeQueued outcome = iota
	outcomeDuplicate
	outcomeRejected
	outcomeFailed
	outcomeClosed
	outcomeUnrecorded
)

func (c *CollectJobs) collect(
	ctx context.Context, source JobSource, seen map[domain.Fingerprint]bool,
) (SourceReport, []queuedJob, goneObservation) {
	report := SourceReport{Source: source.Name()}
	if c.publish != nil {
		recorded, retryFailed, retryErr := c.publish.RetryPendingThreads(ctx, report.Source)
		report.Published += recorded
		report.PublishFailed += retryFailed
		report.PublishErr = retryErr
	}
	var queued []queuedJob
	var failures []error
	var observed goneObservation
	if companies, ok := source.(CompanySource); ok {
		queued, failures, observed = c.collectCompanies(ctx, companies, seen, &report)
	} else {
		queued, failures, observed = c.collectSingle(ctx, source, seen, &report)
	}
	pendingQueued, pendingFailures := c.collectPending(ctx, report.Source, seen, observed.closed, &report)
	queued = append(queued, pendingQueued...)
	queued = capQueued(queued, maxPublishPerSource)
	failures = append(failures, pendingFailures...)
	report.Err = errors.Join(failures...)
	return report, queued, observed
}

func (c *CollectJobs) collectSingle(
	ctx context.Context, source JobSource, seen map[domain.Fingerprint]bool, report *SourceReport,
) ([]queuedJob, []error, goneObservation) {
	observed := goneObservation{source: report.Source}
	raws, err := source.Fetch(ctx)
	if err != nil {
		return nil, []error{fmt.Errorf("fetch %s: %w", report.Source, err)}, observed
	}
	observed.fetched = true
	byStatus := declarationOf(source).Mode == GoneByStatus
	queued, failures := c.processBatch(ctx, raws, seen, &observed, report, byStatus)
	observed.complete = len(failures) == 0
	return queued, failures, observed
}

func (c *CollectJobs) collectCompanies(
	ctx context.Context, source CompanySource, seen map[domain.Fingerprint]bool, report *SourceReport,
) ([]queuedJob, []error, goneObservation) {
	observed := goneObservation{source: report.Source, byCompany: true}
	batches, err := source.FetchCompanies(ctx)
	if err != nil {
		return nil, []error{fmt.Errorf("fetch %s: %w", report.Source, err)}, observed
	}
	observed.fetched = true
	byStatus := declarationOf(source).Mode == GoneByStatus
	var failures []error
	var queued []queuedJob
	for _, batch := range batches {
		if batch.Err != nil {
			failures = append(failures, fmt.Errorf("fetch %s (%s): %w", report.Source, batch.Company, batch.Err))
			continue
		}
		companyObs := goneObservation{source: report.Source}
		beforeFailed := report.Failed
		batchQueued, batchFailures := c.processBatch(ctx, batch.Jobs, seen, &companyObs, report, byStatus)
		queued = append(queued, batchQueued...)
		failures = append(failures, batchFailures...)
		observed.companies = append(observed.companies, companyObservation{
			company:  batch.Company,
			seen:     companyObs.seen,
			complete: batch.Complete && report.Failed == beforeFailed,
		})
	}
	return queued, failures, observed
}

func (c *CollectJobs) collectPending(
	ctx context.Context, source string, seen map[domain.Fingerprint]bool, closed []domain.Fingerprint, report *SourceReport,
) ([]queuedJob, []error) {
	pendingJobs, err := c.repository.PendingJobs(ctx, source)
	if err != nil {
		return nil, []error{fmt.Errorf("list pending %s: %w", source, err)}
	}
	var queued []queuedJob
	var failures []error
	for _, pending := range pendingJobs {
		fingerprint := pending.Job.Fingerprint()
		c.logPending(ctx, fingerprint, source)
		if c.publish != nil && c.publish.HasUnrecordedThread(fingerprint) {
			continue
		}
		if seen[fingerprint] || slices.Contains(closed, fingerprint) {
			continue
		}
		if c.isTooOld(pending.Job.PublishedAt()) {
			if err := c.repository.SaveRejection(ctx, rawFromJob(pending.Job), domain.ReasonTooOld); err != nil {
				report.Failed++
				failures = append(failures, fmt.Errorf("record rejection of %s: %w", pending.Job.SourceURL(), err))
				continue
			}
			report.Rejected++
			continue
		}
		evaluation := c.evaluatePending(pending.Job, pending.Frameworks)
		seen[fingerprint] = true
		queued = append(queued, queuedJob{
			url:        pending.Job.SourceURL(),
			job:        pending.Job,
			evaluation: evaluation,
		})
	}
	slices.SortFunc(queued, compareByRecency)
	return queued, failures
}

func compareByRecency(a, b queuedJob) int {
	if aTime, bTime := a.job.PublishedAt(), b.job.PublishedAt(); !aTime.Equal(bTime) {
		if aTime.After(bTime) {
			return -1
		}
		return 1
	}
	return cmp.Compare(a.job.Fingerprint(), b.job.Fingerprint())
}

func capQueued(queued []queuedJob, limit int) []queuedJob {
	if len(queued) <= limit {
		return queued
	}
	indices := make([]int, len(queued))
	for i := range indices {
		indices[i] = i
	}
	slices.SortFunc(indices, func(a, b int) int {
		return compareByRecency(queued[a], queued[b])
	})
	chosen := make([]bool, len(queued))
	for _, idx := range indices[:limit] {
		chosen[idx] = true
	}
	result := make([]queuedJob, 0, limit)
	for i, item := range queued {
		if chosen[i] {
			result = append(result, item)
		}
	}
	return result
}

func (c *CollectJobs) evaluatePending(job domain.Job, frameworks []domain.Framework) domain.LanguageEvaluation {
	evaluation := c.policy.Evaluate(job.Area(), job.StackLanguages(), frameworks)
	if evaluation.Rejected() {
		return domain.LanguageEvaluation{}
	}
	return evaluation
}

func (c *CollectJobs) isTooOld(publishedAt time.Time) bool {
	return c.clock != nil && c.clock.Now().Sub(publishedAt) > maxJobAge
}

func (c *CollectJobs) logPending(ctx context.Context, fingerprint domain.Fingerprint, source string) {
	if c.logger == nil {
		return
	}
	c.logger.InfoContext(ctx, "pending job found", "fingerprint", fingerprint, "source", source)
}

func rawFromJob(job domain.Job) RawJob {
	return RawJob{
		SourceName: job.SourceName(),
		SourceURL:  job.SourceURL(),
	}
}

func (c *CollectJobs) processBatch(
	ctx context.Context,
	raws []RawJob,
	seen map[domain.Fingerprint]bool,
	observed *goneObservation,
	report *SourceReport,
	byStatus bool,
) ([]queuedJob, []error) {
	report.Fetched += len(raws)
	var failures []error
	var queued []queuedJob
	for _, raw := range raws {
		result, next, err := c.process(ctx, raw, seen, observed, byStatus)
		switch result {
		case outcomeQueued:
			queued = append(queued, next)
		case outcomeDuplicate:
			report.Duplicates++
		case outcomeRejected:
			report.Rejected++
		case outcomeFailed:
			report.Failed++
			failures = append(failures, err)
		case outcomeClosed, outcomeUnrecorded:
		}
	}
	return queued, failures
}

func (c *CollectJobs) isGone(ctx context.Context, fingerprint domain.Fingerprint) (bool, error) {
	if c.gone == nil {
		return false, nil
	}
	gone, err := c.gone.repository.IsGone(ctx, fingerprint)
	if err != nil {
		return false, fmt.Errorf("check gone %s: %w", fingerprint, err)
	}
	return gone, nil
}

func (c *CollectJobs) process(
	ctx context.Context, raw RawJob, seen map[domain.Fingerprint]bool, observed *goneObservation, byStatus bool,
) (outcome, queuedJob, error) {
	candidate, err := c.extract(raw)
	if err != nil {
		return outcomeFailed, queuedJob{}, fmt.Errorf("extract %s: %w", raw.SourceURL, err)
	}
	job, err := domain.NewJob(candidate.JobCandidate)
	if err != nil {
		var invalid *domain.JobError
		if !errors.As(err, &invalid) {
			return outcomeFailed, queuedJob{}, fmt.Errorf("build job %s: %w", raw.SourceURL, err)
		}
		result, rejectErr := c.reject(ctx, raw, invalid.Reason)
		return result, queuedJob{}, rejectErr
	}
	observed.seen = append(observed.seen, job.Fingerprint())
	if byStatus && raw.Closed {
		observed.closed = append(observed.closed, job.Fingerprint())
		return outcomeClosed, queuedJob{}, nil
	}
	gone, err := c.isGone(ctx, job.Fingerprint())
	if err != nil {
		return outcomeFailed, queuedJob{}, err
	}
	if gone {
		return outcomeDuplicate, queuedJob{}, nil
	}
	evaluation := c.policy.Evaluate(job.Area(), job.StackLanguages(), candidate.Frameworks)
	if evaluation.Rejected() {
		result, rejectErr := c.reject(ctx, raw, evaluation.Reason)
		return result, queuedJob{}, rejectErr
	}
	if seen[job.Fingerprint()] {
		return outcomeDuplicate, queuedJob{}, nil
	}
	published, err := c.repository.IsPublished(ctx, job.Fingerprint())
	if err != nil {
		return outcomeFailed, queuedJob{}, fmt.Errorf("check %s: %w", raw.SourceURL, err)
	}
	if published {
		return outcomeDuplicate, queuedJob{}, nil
	}
	if c.publish != nil && c.publish.HasUnrecordedThread(job.Fingerprint()) {
		return outcomeUnrecorded, queuedJob{}, nil
	}
	if slices.Contains(raw.Labels, staleLabel) {
		result, rejectErr := c.reject(ctx, raw, domain.ReasonStale)
		return result, queuedJob{}, rejectErr
	}
	if c.isTooOld(job.PublishedAt()) {
		result, rejectErr := c.reject(ctx, raw, domain.ReasonTooOld)
		return result, queuedJob{}, rejectErr
	}
	if err := c.repository.SavePending(ctx, job, candidate.Frameworks); err != nil {
		return outcomeFailed, queuedJob{}, fmt.Errorf("save pending %s: %w", raw.SourceURL, err)
	}
	seen[job.Fingerprint()] = true
	return outcomeQueued, queuedJob{url: raw.SourceURL, job: job, evaluation: evaluation}, nil
}

func (c *CollectJobs) reject(ctx context.Context, raw RawJob, reason domain.RejectionReason) (outcome, error) {
	if err := c.repository.SaveRejection(ctx, raw, reason); err != nil {
		return outcomeFailed, fmt.Errorf("record rejection of %s: %w", raw.SourceURL, err)
	}
	return outcomeRejected, nil
}
