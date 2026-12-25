package app

import (
	"context"
	"fmt"
	"time"

	"vacant/internal/domain"
)

type RawJob struct {
	SourceName  string
	SourceURL   string
	Number      int
	Title       string
	Company     string
	Body        string
	Labels      []string
	PublishedAt time.Time
	ExpiresAt   time.Time

	Location       string
	Country        string
	WorkModel      string
	Level          string
	Type           string
	Category       string
	ApplyLink      string
	Closed         bool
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

type ApplyLinkDeclarer interface {
	KeepsApplyLink() bool
}

type CompanyCollection struct {
	Company  string
	Jobs     []RawJob
	Complete bool
	Err      error
}

type CompanySource interface {
	JobSource
	FetchCompanies(ctx context.Context) ([]CompanyCollection, error)
}

type GoneMode int

const (
	GoneNever GoneMode = iota
	GoneByStatus
	GoneByAbsence
)

type GoneAction int

const (
	GoneActionNone GoneAction = iota
	GoneActionClose
	GoneActionDelete
)

type GoneDeclaration struct {
	Mode   GoneMode
	Action GoneAction
}

type GoneDeclarer interface {
	Gone() GoneDeclaration
}

type StoredJobChecker interface {
	ClosedURLs(ctx context.Context, sourceURLs []string) ([]string, error)
}

type GoneActionState string

const (
	GoneActionPending GoneActionState = "pending"
	GoneActionDone    GoneActionState = "done"
	GoneActionGivenUp GoneActionState = "given-up"
)

type MissedJob struct {
	Fingerprint domain.Fingerprint
	Misses      int
}

type OpenJob struct {
	Fingerprint domain.Fingerprint
	SourceURL   string
}

type GoneJob struct {
	Job         domain.Job
	ThreadID    string
	ClassicPost bool
	Attempts    int
}

type GonePost struct {
	Job         domain.Job
	ThreadID    string
	ClassicPost bool
	Action      GoneAction
}

type GonePostError struct {
	Step   string
	Status int
	Code   int
	Err    error
}

func (e *GonePostError) Error() string {
	return fmt.Sprintf("step %s: %v", e.Step, e.Err)
}

func (e *GonePostError) Unwrap() error { return e.Err }

type GoneRepository interface {
	IsGone(ctx context.Context, fingerprint domain.Fingerprint) (bool, error)
	MarkGone(ctx context.Context, fingerprint domain.Fingerprint, at time.Time) error
	RecordCollection(ctx context.Context, source string, seen []domain.Fingerprint) ([]MissedJob, error)
	RecordExpiry(ctx context.Context, job domain.Job) error
	ExpiredJobs(ctx context.Context, source string, now time.Time) ([]domain.Fingerprint, error)
	OpenJobs(ctx context.Context, source string) ([]OpenJob, error)
	PendingGoneActions(ctx context.Context, source string) ([]GoneJob, error)
	RecordGoneAction(ctx context.Context, fingerprint domain.Fingerprint, state GoneActionState, attempts int) error
}

type CompanyGoneRepository interface {
	RecordCompanyCollection(ctx context.Context, source, company string, seen []domain.Fingerprint) ([]MissedJob, error)
}

type GonePoster interface {
	Apply(ctx context.Context, post GonePost) error
}

type PendingJob struct {
	Job        domain.Job
	Frameworks []domain.Framework
}

type JobRepository interface {
	IsDuplicate(ctx context.Context, fingerprint domain.Fingerprint) (bool, error)
	SaveJob(ctx context.Context, job domain.Job) error
	SavePending(ctx context.Context, job domain.Job, frameworks []domain.Framework) error
	PendingJobs(ctx context.Context, source string) ([]PendingJob, error)
	SaveRejection(ctx context.Context, raw RawJob, reason domain.RejectionReason) (bool, error)
	RecordThread(ctx context.Context, fingerprint domain.Fingerprint, threadID string) (int, error)
	RecordListed(ctx context.Context, fingerprint domain.Fingerprint) (int, error)
}

type SearchRepository interface {
	SearchJobs(ctx context.Context, query Query) (SearchResult, error)
}

type Publisher interface {
	Publish(ctx context.Context, post Post) (string, error)
}

type ResultBatch struct {
	Source  string
	Title   string
	Intro   string
	Entries []string
}

type ResultLogWriter interface {
	WriteBatch(ctx context.Context, batch ResultBatch) error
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

type LastRunStore interface {
	ReadLastRun(ctx context.Context, source string) (time.Time, bool, error)
	RecordLastRun(ctx context.Context, source string, at time.Time) error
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
