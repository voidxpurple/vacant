package app

import (
	"context"
	"errors"
	"fmt"
	"slices"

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
}

func NewCollectJobs(
	sources []JobSource,
	extract Extractor,
	policy domain.LanguagePolicy,
	repository JobRepository,
	publish *PublishJob,
	gone *GoneJobs,
) *CollectJobs {
	return &CollectJobs{
		sources:    sources,
		extract:    extract,
		policy:     policy,
		repository: repository,
		publish:    publish,
		gone:       gone,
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
		report.Sources[i].PublishErr = errors.Join(failures...)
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
)

func (c *CollectJobs) collect(
	ctx context.Context, source JobSource, seen map[domain.Fingerprint]bool,
) (SourceReport, []queuedJob, goneObservation) {
	if companies, ok := source.(CompanySource); ok {
		return c.collectByCompany(ctx, companies, seen)
	}
	report := SourceReport{Source: source.Name()}
	observed := goneObservation{source: report.Source}
	raws, err := source.Fetch(ctx)
	if err != nil {
		report.Err = fmt.Errorf("fetch %s: %w", report.Source, err)
		return report, nil, observed
	}
	observed.fetched = true
	byStatus := declarationOf(source).Mode == GoneByStatus
	queued, failures := c.processBatch(ctx, raws, seen, &observed, &report, byStatus)
	report.Err = errors.Join(failures...)
	observed.complete = report.Failed == 0
	return report, queued, observed
}

func (c *CollectJobs) collectByCompany(
	ctx context.Context, source CompanySource, seen map[domain.Fingerprint]bool,
) (SourceReport, []queuedJob, goneObservation) {
	report := SourceReport{Source: source.Name()}
	observed := goneObservation{source: report.Source, byCompany: true}
	batches, err := source.FetchCompanies(ctx)
	if err != nil {
		report.Err = fmt.Errorf("fetch %s: %w", report.Source, err)
		return report, nil, observed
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
		batchQueued, batchFailures := c.processBatch(ctx, batch.Jobs, seen, &companyObs, &report, byStatus)
		queued = append(queued, batchQueued...)
		failures = append(failures, batchFailures...)
		observed.companies = append(observed.companies, companyObservation{
			company:  batch.Company,
			seen:     companyObs.seen,
			complete: batch.Complete && report.Failed == beforeFailed,
		})
	}
	report.Err = errors.Join(failures...)
	return report, queued, observed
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
		case outcomeClosed:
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
	seen[job.Fingerprint()] = true
	return outcomeQueued, queuedJob{url: raw.SourceURL, job: job, evaluation: evaluation}, nil
}

func (c *CollectJobs) reject(ctx context.Context, raw RawJob, reason domain.RejectionReason) (outcome, error) {
	if err := c.repository.SaveRejection(ctx, raw, reason); err != nil {
		return outcomeFailed, fmt.Errorf("record rejection of %s: %w", raw.SourceURL, err)
	}
	return outcomeRejected, nil
}
