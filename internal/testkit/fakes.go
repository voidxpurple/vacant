package testkit

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"vacant/internal/app"
	"vacant/internal/domain"
)

var (
	_ app.Clock         = (*FakeClock)(nil)
	_ app.JobSource     = (*FakeSource)(nil)
	_ app.JobRepository = (*FakeRepository)(nil)
	_ app.Publisher     = (*FakePublisher)(nil)
	_ app.Probe         = (*FakeProbe)(nil)
	_ app.RateLimiter   = (*FakeRateLimiter)(nil)
	_ app.TagForum      = (*FakeTagForum)(nil)

	_ app.ForumInspector = (*FakeForumInspector)(nil)
)

type FakeClock struct {
	now time.Time
}

func NewFakeClock(start time.Time) *FakeClock {
	return &FakeClock{now: start}
}

func (c *FakeClock) Now() time.Time { return c.now }

func (c *FakeClock) Advance(d time.Duration) { c.now = c.now.Add(d) }

type FakeSource struct {
	name    string
	jobs    []app.RawJob
	err     error
	fetches int
}

func NewFakeSource(name string, jobs []app.RawJob, err error) *FakeSource {
	return &FakeSource{name: name, jobs: jobs, err: err}
}

func (s *FakeSource) Name() string { return s.name }

func (s *FakeSource) Fetch(ctx context.Context) ([]app.RawJob, error) {
	s.fetches++
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("fetch %s: %w", s.name, err)
	}
	if s.err != nil {
		return nil, s.err
	}
	return slices.Clone(s.jobs), nil
}

func (s *FakeSource) Fetches() int { return s.fetches }

type StoredRejection struct {
	Raw    app.RawJob
	Reason domain.RejectionReason
}

type FakeRepository struct {
	jobs         map[domain.Fingerprint]domain.Job
	threads      map[domain.Fingerprint]string
	rejections   []StoredRejection
	err          error
	recordThread error
}

func NewFakeRepository() *FakeRepository {
	return &FakeRepository{
		jobs:    map[domain.Fingerprint]domain.Job{},
		threads: map[domain.Fingerprint]string{},
	}
}

func (r *FakeRepository) FailWith(err error) { r.err = err }

func (r *FakeRepository) FailRecordThreadWith(err error) { r.recordThread = err }

func (r *FakeRepository) IsPublished(_ context.Context, fingerprint domain.Fingerprint) (bool, error) {
	if r.err != nil {
		return false, r.err
	}
	_, found := r.threads[fingerprint]
	return found, nil
}

func (r *FakeRepository) SaveJob(_ context.Context, job domain.Job) error {
	if r.err != nil {
		return r.err
	}
	if _, found := r.jobs[job.Fingerprint()]; !found {
		r.jobs[job.Fingerprint()] = job
	}
	return nil
}

func (r *FakeRepository) SaveRejection(_ context.Context, raw app.RawJob, reason domain.RejectionReason) error {
	if r.err != nil {
		return r.err
	}
	r.rejections = append(r.rejections, StoredRejection{Raw: raw, Reason: reason})
	return nil
}

func (r *FakeRepository) RecordThread(_ context.Context, fingerprint domain.Fingerprint, threadID string) error {
	if r.err != nil {
		return r.err
	}
	if r.recordThread != nil {
		return r.recordThread
	}
	r.threads[fingerprint] = threadID
	return nil
}

func (r *FakeRepository) JobCount() int { return len(r.jobs) }

func (r *FakeRepository) Threads() map[domain.Fingerprint]string {
	return maps.Clone(r.threads)
}

func (r *FakeRepository) Rejections() []StoredRejection {
	return slices.Clone(r.rejections)
}

type PublishedJob struct {
	Post     app.Post
	ThreadID string
}

type FakePublisher struct {
	published []PublishedJob
	err       error
}

func NewFakePublisher() *FakePublisher { return &FakePublisher{} }

func (p *FakePublisher) FailWith(err error) { p.err = err }

func (p *FakePublisher) Publish(_ context.Context, post app.Post) (string, error) {
	if p.err != nil {
		return "", p.err
	}
	threadID := fmt.Sprintf("thread-%d", len(p.published)+1)
	p.published = append(p.published, PublishedJob{Post: post, ThreadID: threadID})
	return threadID, nil
}

func (p *FakePublisher) Published() []PublishedJob { return slices.Clone(p.published) }

type FakeProbe struct {
	name string
	err  error
}

func NewFakeProbe(name string) *FakeProbe { return &FakeProbe{name: name} }

func (p *FakeProbe) Name() string { return p.name }

func (p *FakeProbe) Check(_ context.Context) error { return p.err }

func (p *FakeProbe) SetDown(err error) { p.err = err }

func (p *FakeProbe) SetUp() { p.err = nil }

type FakeRateLimiter struct {
	hosts []string
}

func NewFakeRateLimiter() *FakeRateLimiter { return &FakeRateLimiter{} }

func (l *FakeRateLimiter) Wait(ctx context.Context, host string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("wait for %s: %w", host, err)
	}
	l.hosts = append(l.hosts, host)
	return nil
}

func (l *FakeRateLimiter) Hosts() []string { return slices.Clone(l.hosts) }

type FakeTagForum struct {
	tags     []string
	addCalls int
	readErr  error
	addErr   error
}

func NewFakeTagForum(tags ...string) *FakeTagForum {
	return &FakeTagForum{tags: slices.Clone(tags)}
}

func (f *FakeTagForum) Tags(_ context.Context) ([]string, error) {
	if f.readErr != nil {
		return nil, f.readErr
	}
	return slices.Clone(f.tags), nil
}

func (f *FakeTagForum) AddTags(_ context.Context, names []string) error {
	if f.addErr != nil {
		return f.addErr
	}
	f.addCalls++
	f.tags = append(f.tags, names...)
	return nil
}

func (f *FakeTagForum) TagNames() []string { return slices.Clone(f.tags) }

func (f *FakeTagForum) AddCalls() int { return f.addCalls }

func (f *FakeTagForum) FailReadWith(err error) { f.readErr = err }

func (f *FakeTagForum) FailAddWith(err error) { f.addErr = err }

type FakeForumInspector struct {
	missing []string
	err     error
}

func NewFakeForumInspector(missing ...string) *FakeForumInspector {
	return &FakeForumInspector{missing: slices.Clone(missing)}
}

func (f *FakeForumInspector) MissingPermissions(_ context.Context) ([]string, error) {
	if f.err != nil {
		return nil, f.err
	}
	return slices.Clone(f.missing), nil
}

func (f *FakeForumInspector) FailWith(err error) { f.err = err }
