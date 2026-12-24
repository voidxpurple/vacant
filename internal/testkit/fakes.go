package testkit

import (
	"cmp"
	"context"
	"errors"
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

func (s *FakeSource) SetJobs(jobs []app.RawJob) { s.jobs = jobs }

func (s *FakeSource) FailWith(err error) { s.err = err }

type StoredRejection struct {
	Raw    app.RawJob
	Reason domain.RejectionReason
	At     time.Time
}

type FakeRepository struct {
	jobs          map[domain.Fingerprint]domain.Job
	frameworks    map[domain.Fingerprint][]domain.Framework
	threads       map[domain.Fingerprint]string
	listed        map[domain.Fingerprint]bool
	rejections    []StoredRejection
	clock         app.Clock
	memberFilters app.MemberFilterStore
	err           error
	recordThread  error

	gone    map[domain.Fingerprint]goneRecord
	classic map[domain.Fingerprint]bool
	missed  map[domain.Fingerprint]int
	goneErr error
}

func NewFakeRepository() *FakeRepository {
	return &FakeRepository{
		jobs:       map[domain.Fingerprint]domain.Job{},
		frameworks: map[domain.Fingerprint][]domain.Framework{},
		threads:    map[domain.Fingerprint]string{},
		listed:     map[domain.Fingerprint]bool{},
		gone:       map[domain.Fingerprint]goneRecord{},
		classic:    map[domain.Fingerprint]bool{},
		missed:     map[domain.Fingerprint]int{},
	}
}

func NewFakeRepositoryWithClock(clock app.Clock) *FakeRepository {
	r := NewFakeRepository()
	r.clock = clock
	return r
}

func (r *FakeRepository) FailWith(err error) { r.err = err }

func (r *FakeRepository) FailRecordThreadWith(err error) { r.recordThread = err }

func (r *FakeRepository) WithMemberFilters(store app.MemberFilterStore) { r.memberFilters = store }

func (r *FakeRepository) IsDuplicate(_ context.Context, fingerprint domain.Fingerprint) (bool, error) {
	if r.err != nil {
		return false, r.err
	}
	_, found := r.threads[fingerprint]
	return found || r.listed[fingerprint], nil
}

func (r *FakeRepository) SaveJob(ctx context.Context, job domain.Job) error {
	return r.SavePending(ctx, job, nil)
}

func (r *FakeRepository) SavePending(_ context.Context, job domain.Job, frameworks []domain.Framework) error {
	if r.err != nil {
		return r.err
	}
	if _, found := r.jobs[job.Fingerprint()]; !found {
		r.jobs[job.Fingerprint()] = job
		r.frameworks[job.Fingerprint()] = slices.Clone(frameworks)
	}
	return nil
}

func (r *FakeRepository) PendingJobs(_ context.Context, source string) ([]app.PendingJob, error) {
	if r.err != nil {
		return nil, r.err
	}
	var pending []app.PendingJob
	for fp, job := range r.jobs {
		if job.SourceName() != source {
			continue
		}
		if _, published := r.threads[fp]; published || r.listed[fp] {
			continue
		}
		if _, gone := r.gone[fp]; gone {
			continue
		}
		if r.hasBlockingRejection(job) {
			continue
		}
		pending = append(pending, app.PendingJob{
			Job:        job,
			Frameworks: slices.Clone(r.frameworks[fp]),
		})
	}
	slices.SortFunc(pending, func(a, b app.PendingJob) int {
		if c := b.Job.PublishedAt().Compare(a.Job.PublishedAt()); c != 0 {
			return c
		}
		return cmp.Compare(a.Job.Fingerprint(), b.Job.Fingerprint())
	})
	return pending, nil
}

func (r *FakeRepository) hasBlockingRejection(job domain.Job) bool {
	for _, rej := range r.rejections {
		if rej.Raw.SourceName == job.SourceName() && rej.Raw.SourceURL == job.SourceURL() &&
			(rej.Reason == domain.ReasonStale || rej.Reason == domain.ReasonTooOld) {
			return true
		}
	}
	return false
}

func (r *FakeRepository) SaveRejection(_ context.Context, raw app.RawJob, reason domain.RejectionReason) (bool, error) {
	if r.err != nil {
		return false, r.err
	}
	var at time.Time
	if r.clock != nil {
		at = r.clock.Now()
	}
	for i, stored := range r.rejections {
		if stored.Raw.SourceName == raw.SourceName && stored.Raw.SourceURL == raw.SourceURL &&
			stored.Reason == reason {
			r.rejections[i].At = at
			return false, nil
		}
	}
	r.rejections = append(r.rejections, StoredRejection{Raw: raw, Reason: reason, At: at})
	return true, nil
}

func (r *FakeRepository) RecordThread(ctx context.Context, fingerprint domain.Fingerprint, threadID string) (int, error) {
	if r.err != nil {
		return 0, r.err
	}
	if r.recordThread != nil {
		if errors.Is(r.recordThread, app.ErrDMsNotQueued) {
			r.threads[fingerprint] = threadID
		}
		return 0, r.recordThread
	}
	_, already := r.threads[fingerprint]
	r.threads[fingerprint] = threadID
	if already {
		return 0, nil
	}
	return r.matchingMembers(ctx, fingerprint)
}

func (r *FakeRepository) RecordListed(ctx context.Context, fingerprint domain.Fingerprint) (int, error) {
	if r.err != nil {
		return 0, r.err
	}
	if _, published := r.threads[fingerprint]; published || r.listed[fingerprint] {
		return 0, nil
	}
	r.listed[fingerprint] = true
	return r.matchingMembers(ctx, fingerprint)
}

func (r *FakeRepository) matchingMembers(ctx context.Context, fingerprint domain.Fingerprint) (int, error) {
	if r.memberFilters == nil {
		return 0, nil
	}
	job, ok := r.jobs[fingerprint]
	if !ok {
		return 0, nil
	}
	filters, err := r.memberFilters.ListFilters(ctx)
	if err != nil {
		return 0, fmt.Errorf("%w: %w", app.ErrDMsNotQueued, err)
	}
	return len(app.MatchingMembers(job, filters)), nil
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
	tags       []app.ForumTag
	addCalls   int
	emojiCalls int
	readErr    error
	addErr     error
	emojiErr   error

	renameCalls int
	renameErr   error
}

func NewFakeTagForum(names ...string) *FakeTagForum {
	tags := make([]app.ForumTag, len(names))
	for i, name := range names {
		tags[i] = app.ForumTag{Name: name}
	}
	return NewFakeTagForumWith(tags...)
}

func NewFakeTagForumWith(tags ...app.ForumTag) *FakeTagForum {
	return &FakeTagForum{tags: slices.Clone(tags)}
}

func (f *FakeTagForum) Tags(_ context.Context) ([]app.ForumTag, error) {
	if f.readErr != nil {
		return nil, f.readErr
	}
	return slices.Clone(f.tags), nil
}

func (f *FakeTagForum) AddTags(_ context.Context, tags []app.ForumTag) error {
	if f.addErr != nil {
		return f.addErr
	}
	f.addCalls++
	for _, tag := range tags {
		tag.HasEmoji = tag.Emoji != ""
		f.tags = append(f.tags, tag)
	}
	return nil
}

func (f *FakeTagForum) SetEmoji(_ context.Context, tags []app.ForumTag) error {
	if f.emojiErr != nil {
		return f.emojiErr
	}
	f.emojiCalls++
	for _, tag := range tags {
		for i := range f.tags {
			if f.tags[i].Name == tag.Name && !f.tags[i].HasEmoji {
				f.tags[i].Emoji = tag.Emoji
				f.tags[i].HasEmoji = true
			}
		}
	}
	return nil
}

func (f *FakeTagForum) RenameTags(_ context.Context, renames []app.TagRename) error {
	if f.renameErr != nil {
		return f.renameErr
	}
	f.renameCalls++
	for _, rename := range renames {
		for i := range f.tags {
			if f.tags[i].Name == rename.From {
				f.tags[i].Name = rename.To
				break
			}
		}
	}
	return nil
}

func (f *FakeTagForum) RenameCalls() int { return f.renameCalls }

func (f *FakeTagForum) FailRenameWith(err error) { f.renameErr = err }

func (f *FakeTagForum) ForumTags() []app.ForumTag { return slices.Clone(f.tags) }

func (f *FakeTagForum) TagNames() []string {
	names := make([]string, len(f.tags))
	for i, tag := range f.tags {
		names[i] = tag.Name
	}
	return names
}

func (f *FakeTagForum) AddCalls() int { return f.addCalls }

func (f *FakeTagForum) EmojiCalls() int { return f.emojiCalls }

func (f *FakeTagForum) FailReadWith(err error) { f.readErr = err }

func (f *FakeTagForum) FailAddWith(err error) { f.addErr = err }

func (f *FakeTagForum) FailEmojiWith(err error) { f.emojiErr = err }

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
