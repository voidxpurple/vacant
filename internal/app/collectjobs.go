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
	Listed     int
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
	resultLog  ResultLogWriter
	setup      SetupReader
	bundles    map[string]Messages
}

type CollectOption func(*CollectJobs)

func WithResultLog(writer ResultLogWriter, setup SetupReader, bundles map[string]Messages) CollectOption {
	return func(c *CollectJobs) {
		c.resultLog = writer
		c.setup = setup
		c.bundles = bundles
	}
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
	opts ...CollectOption,
) *CollectJobs {
	c := &CollectJobs{
		sources:    sources,
		extract:    extract,
		policy:     policy,
		repository: repository,
		publish:    publish,
		gone:       gone,
		clock:      clock,
		logger:     logger,
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

func declarationOf(source JobSource) GoneDeclaration {
	declarer, ok := source.(GoneDeclarer)
	if !ok {
		return GoneDeclaration{}
	}
	return declarer.Gone()
}

type sourceTraits struct {
	goneByStatus   bool
	keepsApplyLink bool
}

func traitsOf(source JobSource) sourceTraits {
	declarer, ok := source.(ApplyLinkDeclarer)
	return sourceTraits{
		goneByStatus:   declarationOf(source).Mode == GoneByStatus,
		keepsApplyLink: ok && declarer.KeepsApplyLink(),
	}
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
	entriesBySource := make([][]LogEntry, 0, len(c.sources))
	seen := map[domain.Fingerprint]bool{}
	for _, source := range c.sources {
		if err := ctx.Err(); err != nil {
			return report, fmt.Errorf("collect jobs: %w", err)
		}
		sourceReport, queued, observed, entries := c.collect(ctx, source, seen)
		for i := range queued {
			queued[i].source = len(report.Sources)
		}
		queue = append(queue, queued...)
		report.Sources = append(report.Sources, sourceReport)
		observations = append(observations, observed)
		entriesBySource = append(entriesBySource, entries)
	}
	if err := c.publishInOrder(ctx, &report, queue, entriesBySource); err != nil {
		return report, err
	}
	c.handleGone(ctx, &report, observations)
	c.emitResultLogs(ctx, report.Sources, entriesBySource)
	return report, nil
}

func (c *CollectJobs) emitResultLogs(ctx context.Context, sources []SourceReport, entriesBySource [][]LogEntry) {
	if c.resultLog == nil || c.setup == nil || len(c.bundles) == 0 {
		return
	}
	hasEntries := false
	for _, entries := range entriesBySource {
		if len(entries) > 0 {
			hasEntries = true
			break
		}
	}
	if !hasEntries {
		return
	}
	record, found, err := c.setup.ReadSetup(ctx)
	if err != nil {
		if ctx.Err() == nil && c.logger != nil {
			c.logger.WarnContext(ctx, "read setup for result log failed", "error", err)
		}
		return
	}
	if !found || record.LogForumID == "" {
		return
	}
	messages, ok := c.bundles[record.Locale]
	if !ok {
		if c.logger != nil {
			c.logger.WarnContext(ctx, "no message bundle for result log", "locale", record.Locale)
		}
		return
	}
	renderer, err := NewLogRenderer(messages)
	if err != nil {
		if c.logger != nil {
			c.logger.WarnContext(ctx, "result log renderer failed", "error", err)
		}
		return
	}
	for i, entries := range entriesBySource {
		if len(entries) == 0 {
			continue
		}
		batch := renderer.RenderBatch(sources[i].Source, entries)
		if err := c.resultLog.WriteBatch(ctx, batch); err != nil && ctx.Err() == nil && c.logger != nil {
			c.logger.WarnContext(ctx, "result log write failed", "error", err)
		}
	}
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

func (c *CollectJobs) publishInOrder(
	ctx context.Context, report *CollectReport, queue []queuedJob, entriesBySource [][]LogEntry,
) error {
	slices.SortStableFunc(queue, func(a, b queuedJob) int {
		if missing := a.job.MissingFields() - b.job.MissingFields(); missing != 0 {
			return missing
		}
		return SalaryKindRank(a.job.Salary().Kind()) - SalaryKindRank(b.job.Salary().Kind())
	})
	publishFailures := make([][]error, len(report.Sources))
	for _, queued := range queue {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("collect jobs: %w", err)
		}
		sourceReport := &report.Sources[queued.source]
		var res publishResult
		err := c.publish.run(ctx, queued.job, queued.evaluation, &res)
		if res.created || res.listed {
			entry := PublishedLogEntry(queued.job, queued.evaluation, res.queuedDMs, res.queuedDMsKnown)
			if res.listed {
				entry.Result = LogResultListed
			}
			entriesBySource[queued.source] = append(entriesBySource[queued.source], entry)
		}
		if err != nil {
			sourceReport.PublishFailed++
			publishFailures[queued.source] = append(
				publishFailures[queued.source], fmt.Errorf("publish %s: %w", queued.url, err))
			continue
		}
		if res.listed {
			sourceReport.Listed++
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
) (SourceReport, []queuedJob, goneObservation, []LogEntry) {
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
	var batchEntries []LogEntry
	if companies, ok := source.(CompanySource); ok {
		queued, failures, observed, batchEntries = c.collectCompanies(ctx, companies, seen, &report)
	} else {
		queued, failures, observed, batchEntries = c.collectSingle(ctx, source, seen, &report)
	}
	pendingQueued, pendingFailures, pendingEntries := c.collectPending(ctx, report.Source, seen, observed.closed, &report)
	queued, expiredErr := c.dropExpired(ctx, report.Source, append(queued, pendingQueued...))
	if expiredErr != nil {
		failures = append(failures, expiredErr)
	}
	queued = capQueued(queued, maxPublishPerSource)
	failures = append(failures, pendingFailures...)
	report.Err = errors.Join(failures...)
	batchEntries = append(batchEntries, pendingEntries...)
	return report, queued, observed, batchEntries
}

func (c *CollectJobs) collectSingle(
	ctx context.Context, source JobSource, seen map[domain.Fingerprint]bool, report *SourceReport,
) ([]queuedJob, []error, goneObservation, []LogEntry) {
	observed := goneObservation{source: report.Source}
	raws, err := source.Fetch(ctx)
	if err != nil {
		return nil, []error{fmt.Errorf("fetch %s: %w", report.Source, err)}, observed, nil
	}
	observed.fetched = true
	queued, failures, entries := c.processBatch(ctx, raws, seen, &observed, report, traitsOf(source))
	observed.complete = len(failures) == 0
	closed, err := c.closedStoredJobs(ctx, source, observed.seen)
	if err != nil {
		failures = append(failures, err)
	}
	observed.closed = append(observed.closed, closed...)
	return queued, failures, observed, entries
}

func (c *CollectJobs) closedStoredJobs(
	ctx context.Context, source JobSource, listed []domain.Fingerprint,
) ([]domain.Fingerprint, error) {
	checker, ok := source.(StoredJobChecker)
	if !ok || c.gone == nil {
		return nil, nil
	}
	open, err := c.gone.repository.OpenJobs(ctx, source.Name())
	if err != nil {
		return nil, fmt.Errorf("list the open jobs of %s: %w", source.Name(), err)
	}
	unlisted := slices.DeleteFunc(open, func(job OpenJob) bool {
		return slices.Contains(listed, job.Fingerprint)
	})
	if len(unlisted) == 0 {
		return nil, nil
	}
	urls := make([]string, len(unlisted))
	for i, job := range unlisted {
		urls[i] = job.SourceURL
	}
	closedURLs, err := checker.ClosedURLs(ctx, urls)
	if err != nil {
		return nil, fmt.Errorf("check the stored jobs of %s: %w", source.Name(), err)
	}
	var closed []domain.Fingerprint
	for _, job := range unlisted {
		if slices.Contains(closedURLs, job.SourceURL) {
			closed = append(closed, job.Fingerprint)
		}
	}
	return closed, nil
}

func (c *CollectJobs) collectCompanies(
	ctx context.Context, source CompanySource, seen map[domain.Fingerprint]bool, report *SourceReport,
) ([]queuedJob, []error, goneObservation, []LogEntry) {
	observed := goneObservation{source: report.Source, byCompany: true}
	batches, err := source.FetchCompanies(ctx)
	if err != nil {
		return nil, []error{fmt.Errorf("fetch %s: %w", report.Source, err)}, observed, nil
	}
	observed.fetched = true
	traits := traitsOf(source)
	var failures []error
	var queued []queuedJob
	var entries []LogEntry
	for _, batch := range batches {
		if batch.Err != nil {
			failures = append(failures, fmt.Errorf("fetch %s (%s): %w", report.Source, batch.Company, batch.Err))
			continue
		}
		companyObs := goneObservation{source: report.Source}
		beforeFailed := report.Failed
		batchQueued, batchFailures, batchEntries := c.processBatch(ctx, batch.Jobs, seen, &companyObs, report, traits)
		queued = append(queued, batchQueued...)
		failures = append(failures, batchFailures...)
		entries = append(entries, batchEntries...)
		observed.companies = append(observed.companies, companyObservation{
			company:  batch.Company,
			seen:     companyObs.seen,
			complete: batch.Complete && report.Failed == beforeFailed,
		})
	}
	return queued, failures, observed, entries
}

func (c *CollectJobs) collectPending(
	ctx context.Context, source string, seen map[domain.Fingerprint]bool, closed []domain.Fingerprint, report *SourceReport,
) ([]queuedJob, []error, []LogEntry) {
	pendingJobs, err := c.repository.PendingJobs(ctx, source)
	if err != nil {
		return nil, []error{fmt.Errorf("list pending %s: %w", source, err)}, nil
	}
	var queued []queuedJob
	var failures []error
	var entries []LogEntry
	for _, pending := range pendingJobs {
		fingerprint := pending.Job.Fingerprint()
		c.logPending(ctx, fingerprint, source)
		if c.publish != nil && c.publish.HasUnrecordedThread(fingerprint) {
			continue
		}
		if seen[fingerprint] || slices.Contains(closed, fingerprint) {
			continue
		}
		var rejectReason domain.RejectionReason
		var evaluation domain.LanguageEvaluation
		if c.isTooOld(pending.Job.PublishedAt()) {
			rejectReason = domain.ReasonTooOld
		} else {
			evaluation = c.policy.Evaluate(
				pending.Job.Title(), pending.Job.Area(), pending.Job.StackLanguages(), pending.Frameworks,
			)
			if evaluation.Rejected() {
				rejectReason = evaluation.Reason
			}
		}
		if rejectReason != "" {
			entry, err := c.recordJobRejection(ctx, rawFromJob(pending.Job), pending.Job, rejectReason)
			if err != nil {
				report.Failed++
				failures = append(failures, err)
				continue
			}
			report.Rejected++
			if entry != nil {
				entries = append(entries, *entry)
			}
			continue
		}
		seen[fingerprint] = true
		queued = append(queued, queuedJob{
			url:        pending.Job.SourceURL(),
			job:        pending.Job,
			evaluation: evaluation,
		})
	}
	slices.SortFunc(queued, compareByRecency)
	return queued, failures, entries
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

func (c *CollectJobs) isTooOld(publishedAt time.Time) bool {
	return c.clock != nil && c.clock.Now().Sub(publishedAt) > maxJobAge
}

func (c *CollectJobs) dropExpired(ctx context.Context, source string, queued []queuedJob) ([]queuedJob, error) {
	if c.gone == nil {
		return queued, nil
	}
	expired, err := c.gone.repository.ExpiredJobs(ctx, source, c.gone.clock.Now())
	if err != nil {
		return queued, fmt.Errorf("list the expired jobs of %s: %w", source, err)
	}
	return slices.DeleteFunc(queued, func(q queuedJob) bool {
		return slices.Contains(expired, q.job.Fingerprint())
	}), nil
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
	traits sourceTraits,
) ([]queuedJob, []error, []LogEntry) {
	report.Fetched += len(raws)
	var failures []error
	var queued []queuedJob
	var entries []LogEntry
	for _, raw := range raws {
		result, next, entry, err := c.process(ctx, raw, seen, observed, traits)
		switch result {
		case outcomeQueued:
			queued = append(queued, next)
		case outcomeDuplicate:
			report.Duplicates++
		case outcomeRejected:
			report.Rejected++
			if entry != nil {
				entries = append(entries, *entry)
			}
		case outcomeFailed:
			report.Failed++
			failures = append(failures, err)
		case outcomeClosed, outcomeUnrecorded:
		}
	}
	return queued, failures, entries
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

func (c *CollectJobs) recordExpiry(ctx context.Context, job domain.Job) error {
	if c.gone == nil || job.ExpiresAt().IsZero() {
		return nil
	}
	if err := c.gone.repository.RecordExpiry(ctx, job); err != nil {
		return fmt.Errorf("record the expiry of %s: %w", job.Fingerprint(), err)
	}
	return nil
}

func (c *CollectJobs) process(
	ctx context.Context,
	raw RawJob,
	seen map[domain.Fingerprint]bool,
	observed *goneObservation,
	traits sourceTraits,
) (outcome, queuedJob, *LogEntry, error) {
	candidate, err := c.extract(raw)
	if err != nil {
		return outcomeFailed, queuedJob{}, nil, fmt.Errorf("extract %s: %w", raw.SourceURL, err)
	}
	candidate.ExpiresAt = raw.ExpiresAt
	build := domain.NewJob
	if traits.keepsApplyLink {
		build = domain.NewJobKeepingApplyLink
	}
	job, err := build(candidate.JobCandidate)
	if err != nil {
		var invalid *domain.JobError
		if !errors.As(err, &invalid) {
			return outcomeFailed, queuedJob{}, nil, fmt.Errorf("build job %s: %w", raw.SourceURL, err)
		}
		result, entry, rejectErr := c.rejectCandidate(ctx, raw, candidate.JobCandidate, invalid.Reason)
		return result, queuedJob{}, entry, rejectErr
	}
	observed.seen = append(observed.seen, job.Fingerprint())
	if traits.goneByStatus && raw.Closed {
		observed.closed = append(observed.closed, job.Fingerprint())
		return outcomeClosed, queuedJob{}, nil, nil
	}
	gone, err := c.isGone(ctx, job.Fingerprint())
	if err != nil {
		return outcomeFailed, queuedJob{}, nil, err
	}
	if gone {
		return outcomeDuplicate, queuedJob{}, nil, nil
	}
	if err := c.recordExpiry(ctx, job); err != nil {
		return outcomeFailed, queuedJob{}, nil, err
	}
	evaluation := c.policy.Evaluate(job.Title(), job.Area(), job.StackLanguages(), candidate.Frameworks)
	if evaluation.Rejected() {
		result, entry, rejectErr := c.rejectJob(ctx, raw, job, evaluation.Reason)
		return result, queuedJob{}, entry, rejectErr
	}
	if seen[job.Fingerprint()] {
		return outcomeDuplicate, queuedJob{}, nil, nil
	}
	duplicate, err := c.repository.IsDuplicate(ctx, job.Fingerprint())
	if err != nil {
		return outcomeFailed, queuedJob{}, nil, fmt.Errorf("check %s: %w", raw.SourceURL, err)
	}
	if duplicate {
		return outcomeDuplicate, queuedJob{}, nil, nil
	}
	if c.publish != nil && c.publish.HasUnrecordedThread(job.Fingerprint()) {
		return outcomeUnrecorded, queuedJob{}, nil, nil
	}
	if slices.Contains(raw.Labels, staleLabel) {
		result, entry, rejectErr := c.rejectJob(ctx, raw, job, domain.ReasonStale)
		return result, queuedJob{}, entry, rejectErr
	}
	if c.isTooOld(job.PublishedAt()) {
		result, entry, rejectErr := c.rejectJob(ctx, raw, job, domain.ReasonTooOld)
		return result, queuedJob{}, entry, rejectErr
	}
	if err := c.repository.SavePending(ctx, job, candidate.Frameworks); err != nil {
		return outcomeFailed, queuedJob{}, nil, fmt.Errorf("save pending %s: %w", raw.SourceURL, err)
	}
	seen[job.Fingerprint()] = true
	return outcomeQueued, queuedJob{url: raw.SourceURL, job: job, evaluation: evaluation}, nil, nil
}

func (c *CollectJobs) rejectCandidate(
	ctx context.Context, raw RawJob, candidate domain.JobCandidate, reason domain.RejectionReason,
) (outcome, *LogEntry, error) {
	inserted, err := c.repository.SaveRejection(ctx, raw, reason)
	if err != nil {
		return outcomeFailed, nil, fmt.Errorf("record rejection of %s: %w", raw.SourceURL, err)
	}
	if !inserted {
		return outcomeRejected, nil, nil
	}
	entry := RejectedCandidateLogEntry(raw, candidate, reason)
	return outcomeRejected, &entry, nil
}

func (c *CollectJobs) rejectJob(
	ctx context.Context, raw RawJob, job domain.Job, reason domain.RejectionReason,
) (outcome, *LogEntry, error) {
	entry, err := c.recordJobRejection(ctx, raw, job, reason)
	if err != nil {
		return outcomeFailed, nil, err
	}
	return outcomeRejected, entry, nil
}

func (c *CollectJobs) recordJobRejection(
	ctx context.Context, raw RawJob, job domain.Job, reason domain.RejectionReason,
) (*LogEntry, error) {
	inserted, err := c.repository.SaveRejection(ctx, raw, reason)
	if err != nil {
		return nil, fmt.Errorf("record rejection of %s: %w", raw.SourceURL, err)
	}
	if !inserted {
		return nil, nil
	}
	entry := RejectedJobLogEntry(job, reason)
	return &entry, nil
}
