package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"vacant/internal/adapters/sources/etiquette"
	"vacant/internal/app"
)

const (
	namePrefix      = "github:"
	maxNameLength   = 40
	perPage         = 50
	firstRunPages   = 2
	subsequentPages = 1
	issuesQuery     = "state=open&sort=created&direction=desc&per_page=50"
)

var (
	ErrRateLimited   = errors.New("github rate limit")
	ErrUnexpected    = errors.New("unexpected github response")
	ErrInvalidConfig = errors.New("invalid github source config")
)

var _ app.JobSource = (*Source)(nil)

type Config struct {
	BaseURL string
	Owner   string
	Repo    string
	Clock   app.Clock
}

type Source struct {
	client  *etiquette.Client
	clock   app.Clock
	name    string
	baseURL string

	mu    sync.Mutex
	since time.Time
}

type label struct {
	Name string `json:"name"`
}

type issue struct {
	Number      int             `json:"number"`
	HTMLURL     string          `json:"html_url"`
	Title       string          `json:"title"`
	Labels      []label         `json:"labels"`
	Body        *string         `json:"body"`
	CreatedAt   time.Time       `json:"created_at"`
	PullRequest json.RawMessage `json:"pull_request"`
}

func NewSource(client *etiquette.Client, cfg Config) (*Source, error) {
	if client == nil || cfg.BaseURL == "" || cfg.Owner == "" || cfg.Repo == "" || cfg.Clock == nil {
		return nil, fmt.Errorf("%w: client, base URL, owner, repo and clock are required", ErrInvalidConfig)
	}
	name := namePrefix + cfg.Owner + "/" + cfg.Repo
	if len([]rune(name)) > maxNameLength {
		return nil, fmt.Errorf("%w: name %q is over %d characters", ErrInvalidConfig, name, maxNameLength)
	}
	baseURL := strings.TrimRight(cfg.BaseURL, "/") + "/repos/" +
		url.PathEscape(cfg.Owner) + "/" + url.PathEscape(cfg.Repo) + "/issues?" + issuesQuery
	return &Source{client: client, clock: cfg.Clock, name: name, baseURL: baseURL}, nil
}

func (s *Source) Name() string {
	return s.name
}

func (s *Source) Fetch(ctx context.Context) ([]app.RawJob, error) {
	started := s.clock.Now().UTC().Truncate(time.Second)
	since := s.lastRun()
	maxPages := subsequentPages
	if since.IsZero() {
		maxPages = firstRunPages
	}
	var jobs []app.RawJob
	for page := 1; page <= maxPages; page++ {
		resp, err := s.client.Get(ctx, s.issuesURL(page, since))
		if errors.Is(err, etiquette.ErrHostHeld) {
			return nil, fmt.Errorf("fetch %s: %w: %w", s.name, ErrRateLimited, err)
		}
		if err != nil {
			return nil, fmt.Errorf("fetch %s: %w", s.name, err)
		}
		if resp.NotModified {
			if page == 1 {
				return nil, nil
			}
			break
		}
		if resp.StatusCode != http.StatusOK {
			failure := statusError(resp)
			if errors.Is(failure, ErrRateLimited) {
				s.holdUntilStated(resp)
			}
			return nil, fmt.Errorf("fetch %s: %w", s.name, failure)
		}
		batch, count, err := s.parse(resp.Body)
		if err != nil {
			return nil, fmt.Errorf("fetch %s: %w", s.name, err)
		}
		jobs = append(jobs, batch...)
		if count < perPage {
			break
		}
	}
	s.markGoodRun(started)
	return jobs, nil
}

func (s *Source) issuesURL(page int, since time.Time) string {
	target := s.baseURL + "&page=" + strconv.Itoa(page)
	if !since.IsZero() {
		target += "&since=" + url.QueryEscape(since.Format(time.RFC3339))
	}
	return target
}

func (s *Source) lastRun() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.since
}

func (s *Source) markGoodRun(at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.since = at
}

func (s *Source) holdUntilStated(resp etiquette.Response) {
	if until, ok := etiquette.RetryAfter(resp.Header.Get("Retry-After"), s.clock.Now()); ok {
		s.client.Hold(resp.Host, until)
		return
	}
	if resp.Header.Get("X-RateLimit-Remaining") != "0" {
		return
	}
	if reset, err := strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"), 10, 64); err == nil {
		s.client.Hold(resp.Host, time.Unix(reset, 0))
	}
}

func statusError(resp etiquette.Response) error {
	limited := resp.StatusCode == http.StatusTooManyRequests ||
		resp.StatusCode == http.StatusForbidden &&
			(resp.Header.Get("X-RateLimit-Remaining") == "0" || resp.Header.Get("Retry-After") != "")
	if limited {
		return fmt.Errorf("%w: status %d", ErrRateLimited, resp.StatusCode)
	}
	return fmt.Errorf("%w: status %d", ErrUnexpected, resp.StatusCode)
}

func (s *Source) parse(body []byte) ([]app.RawJob, int, error) {
	if len(bytes.TrimSpace(body)) == 0 {
		return nil, 0, fmt.Errorf("%w: empty body", ErrUnexpected)
	}
	var issues []issue
	if err := json.Unmarshal(body, &issues); err != nil {
		return nil, 0, fmt.Errorf("%w: decode issues: %w", ErrUnexpected, err)
	}
	if issues == nil {
		return nil, 0, fmt.Errorf("%w: null issues list", ErrUnexpected)
	}
	var jobs []app.RawJob
	for i, item := range issues {
		if len(item.PullRequest) > 0 && string(bytes.TrimSpace(item.PullRequest)) != "null" {
			continue
		}
		if item.Number <= 0 || item.HTMLURL == "" || strings.TrimSpace(item.Title) == "" || item.CreatedAt.IsZero() {
			return nil, 0, fmt.Errorf("%w: issue %d lacks a number, a URL, a title or a creation date", ErrUnexpected, i)
		}
		raw := app.RawJob{
			SourceName:  s.name,
			SourceURL:   item.HTMLURL,
			Number:      item.Number,
			Title:       item.Title,
			Labels:      labelNames(item.Labels),
			PublishedAt: item.CreatedAt.UTC(),
		}
		if item.Body != nil {
			raw.Body = *item.Body
		}
		jobs = append(jobs, raw)
	}
	return jobs, len(issues), nil
}

func labelNames(items []label) []string {
	var names []string
	for _, item := range items {
		if name := strings.TrimSpace(item.Name); name != "" {
			names = append(names, name)
		}
	}
	return names
}
