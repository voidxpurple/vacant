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

	Location       string
	ApplyLink      string
	SalaryMin      string
	SalaryMax      string
	SalaryCurrency string
	SalaryPeriod   string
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

type ForumTag struct {
	Name     string
	Emoji    string
	HasEmoji bool
}

type TagRename struct {
	From string
	To   string
}

type TagForum interface {
	Tags(ctx context.Context) ([]ForumTag, error)
	AddTags(ctx context.Context, tags []ForumTag) error
	SetEmoji(ctx context.Context, tags []ForumTag) error
	RenameTags(ctx context.Context, renames []TagRename) error
}

type ForumInspector interface {
	MissingPermissions(ctx context.Context) ([]string, error)
}

type ForumOpener interface {
	OpenForum(forumID string) (ForumInspector, TagForum, error)
}

type ForumCreator interface {
	CreateForum(ctx context.Context, guildID, name string) (string, error)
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
