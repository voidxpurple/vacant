package testkit

import (
	"cmp"
	"context"
	"slices"
	"time"

	"vacant/internal/app"
	"vacant/internal/domain"
)

var (
	_ app.GoneRepository        = (*FakeRepository)(nil)
	_ app.CompanyGoneRepository = (*FakeRepository)(nil)
	_ app.GonePoster            = (*FakeGonePoster)(nil)
)

type goneRecord struct {
	at       time.Time
	state    app.GoneActionState
	attempts int
}

func (r *FakeRepository) FailGoneWith(err error) { r.goneErr = err }

func (r *FakeRepository) SetClassicPost(fingerprint domain.Fingerprint, classic bool) {
	r.classic[fingerprint] = classic
}

func (r *FakeRepository) IsGone(_ context.Context, fingerprint domain.Fingerprint) (bool, error) {
	if r.goneErr != nil {
		return false, r.goneErr
	}
	_, found := r.gone[fingerprint]
	return found, nil
}

func (r *FakeRepository) MarkGone(_ context.Context, fingerprint domain.Fingerprint, at time.Time) error {
	if r.goneErr != nil {
		return r.goneErr
	}
	if _, stored := r.jobs[fingerprint]; !stored {
		return nil
	}
	if _, already := r.gone[fingerprint]; already {
		return nil
	}
	r.gone[fingerprint] = goneRecord{at: at, state: app.GoneActionPending}
	return nil
}

func (r *FakeRepository) RecordCollection(
	_ context.Context, source string, seen []domain.Fingerprint,
) ([]app.MissedJob, error) {
	return r.recordMatching(seen, func(job domain.Job) bool { return job.SourceName() == source })
}

func (r *FakeRepository) RecordCompanyCollection(
	_ context.Context, source, company string, seen []domain.Fingerprint,
) ([]app.MissedJob, error) {
	return r.recordMatching(seen, func(job domain.Job) bool {
		return job.SourceName() == source && job.Company() == company
	})
}

func (r *FakeRepository) recordMatching(
	seen []domain.Fingerprint, match func(domain.Job) bool,
) ([]app.MissedJob, error) {
	if r.goneErr != nil {
		return nil, r.goneErr
	}
	var missed []app.MissedJob
	for fingerprint, job := range r.jobs {
		if !match(job) {
			continue
		}
		if _, gone := r.gone[fingerprint]; gone {
			continue
		}
		if slices.Contains(seen, fingerprint) {
			r.missed[fingerprint] = 0
			continue
		}
		r.missed[fingerprint]++
		missed = append(missed, app.MissedJob{Fingerprint: fingerprint, Misses: r.missed[fingerprint]})
	}
	return missed, nil
}

func (r *FakeRepository) RecordExpiry(_ context.Context, job domain.Job) error {
	if r.goneErr != nil {
		return r.goneErr
	}
	fingerprint := job.Fingerprint()
	stored, found := r.jobs[fingerprint]
	if _, gone := r.gone[fingerprint]; !found || gone || stored.SourceName() != job.SourceName() {
		return nil
	}
	r.jobs[fingerprint] = job
	return nil
}

func (r *FakeRepository) ExpiredJobs(
	_ context.Context, source string, now time.Time,
) ([]domain.Fingerprint, error) {
	if r.goneErr != nil {
		return nil, r.goneErr
	}
	var expired []domain.Fingerprint
	for fingerprint, job := range r.jobs {
		_, gone := r.gone[fingerprint]
		if gone || job.SourceName() != source || job.ExpiresAt().IsZero() || job.ExpiresAt().After(now) {
			continue
		}
		expired = append(expired, fingerprint)
	}
	slices.Sort(expired)
	return expired, nil
}

func (r *FakeRepository) OpenJobs(_ context.Context, source string) ([]app.OpenJob, error) {
	if r.goneErr != nil {
		return nil, r.goneErr
	}
	var open []app.OpenJob
	for fingerprint, job := range r.jobs {
		if _, gone := r.gone[fingerprint]; gone || job.SourceName() != source {
			continue
		}
		open = append(open, app.OpenJob{Fingerprint: fingerprint, SourceURL: job.SourceURL()})
	}
	slices.SortFunc(open, func(a, b app.OpenJob) int { return cmp.Compare(a.Fingerprint, b.Fingerprint) })
	return open, nil
}

func (r *FakeRepository) PendingGoneActions(_ context.Context, source string) ([]app.GoneJob, error) {
	if r.goneErr != nil {
		return nil, r.goneErr
	}
	var pending []app.GoneJob
	for fingerprint, record := range r.gone {
		job := r.jobs[fingerprint]
		threadID, posted := r.threads[fingerprint]
		if job.SourceName() != source || !posted || record.state != app.GoneActionPending {
			continue
		}
		pending = append(pending, app.GoneJob{
			Job: job, ThreadID: threadID, ClassicPost: r.classic[fingerprint], Attempts: record.attempts,
		})
	}
	return pending, nil
}

func (r *FakeRepository) RecordGoneAction(
	_ context.Context, fingerprint domain.Fingerprint, state app.GoneActionState, attempts int,
) error {
	if r.goneErr != nil {
		return r.goneErr
	}
	record, found := r.gone[fingerprint]
	if !found {
		return nil
	}
	record.state = state
	record.attempts = attempts
	r.gone[fingerprint] = record
	return nil
}

func (r *FakeRepository) Gone(fingerprint domain.Fingerprint) bool {
	_, found := r.gone[fingerprint]
	return found
}

func (r *FakeRepository) GoneAt(fingerprint domain.Fingerprint) time.Time {
	return r.gone[fingerprint].at
}

func (r *FakeRepository) GoneAction(fingerprint domain.Fingerprint) (app.GoneActionState, int) {
	record := r.gone[fingerprint]
	return record.state, record.attempts
}

func (r *FakeRepository) Misses(fingerprint domain.Fingerprint) int { return r.missed[fingerprint] }

type FakeGonePoster struct {
	calls []app.GonePost
	err   error
	once  error
}

func NewFakeGonePoster() *FakeGonePoster { return &FakeGonePoster{} }

func (p *FakeGonePoster) FailWith(err error) { p.err = err }

func (p *FakeGonePoster) FailOnce(err error) { p.once = err }

func (p *FakeGonePoster) Apply(_ context.Context, post app.GonePost) error {
	p.calls = append(p.calls, post)
	if p.once != nil {
		err := p.once
		p.once = nil
		return err
	}
	return p.err
}

func (p *FakeGonePoster) Calls() []app.GonePost { return slices.Clone(p.calls) }
