package app

import (
	"context"
	"time"

	"vacant/internal/domain"
)

type RawJob struct {
	SourceName  string
	SourceURL   string
	Title       string
	Company     string
	Body        string
	PublishedAt time.Time
}

type Candidate struct {
	domain.JobCandidate
	Frameworks []domain.Framework
}

type JobSource interface {
	Name() string
	Fetch(ctx context.Context) ([]RawJob, error)
}

type JobRepository interface {
	IsPublished(ctx context.Context, fingerprint domain.Fingerprint) (bool, error)
	SaveJob(ctx context.Context, job domain.Job) error
	SaveRejection(ctx context.Context, raw RawJob, reason domain.RejectionReason) error
	RecordThread(ctx context.Context, fingerprint domain.Fingerprint, threadID string) error
}

type Publisher interface {
	Publish(ctx context.Context, post Post) (string, error)
}

type TagForum interface {
	Tags(ctx context.Context) ([]string, error)
	AddTags(ctx context.Context, names []string) error
}

type ForumInspector interface {
	MissingPermissions(ctx context.Context) ([]string, error)
}

type Clock interface {
	Now() time.Time
}

type Probe interface {
	Name() string
	Check(ctx context.Context) error
}

type RateLimiter interface {
	Wait(ctx context.Context, host string) error
}
