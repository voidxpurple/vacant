package jobicy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"vacant/internal/adapters/sources/etiquette"
	"vacant/internal/app"
)

const (
	sourceName      = "jobicy"
	feedQuery       = "count=100&geo=latam"
	maxFeedRequests = 3
	maxExcerptUnits = 300
	statusBatchSize = 100
	statusClosed    = "closed"
	listSeparator   = ", "
)

var (
	ErrRateLimited   = errors.New("jobicy rate limit")
	ErrUnexpected    = errors.New("unexpected jobicy response")
	ErrInvalidConfig = errors.New("invalid jobicy source config")
)

var (
	_ app.JobSource        = (*Source)(nil)
	_ app.GoneDeclarer     = (*Source)(nil)
	_ app.StoredJobChecker = (*Source)(nil)
)

type Config struct {
	BaseURL string
	Clock   app.Clock
}

type Source struct {
	client *etiquette.Client
	clock  app.Clock
	base   string

	mu           sync.Mutex
	blockedUntil time.Time
}

type page struct {
	NextCursor *string    `json:"nextCursor"`
	Jobs       *[]listing `json:"jobs"`
}

type feedJob struct {
	id  string
	raw app.RawJob
}

type listing struct {
	ID             json.Number `json:"id"`
	URL            string      `json:"url"`
	Title          string      `json:"jobTitle"`
	Company        string      `json:"companyName"`
	Industry       []string    `json:"jobIndustry"`
	Types          []string    `json:"jobType"`
	Geo            string      `json:"jobGeo"`
	Level          string      `json:"jobLevel"`
	Excerpt        string      `json:"jobExcerpt"`
	PubDate        string      `json:"pubDate"`
	SalaryMin      json.Number `json:"salaryMin"`
	SalaryMax      json.Number `json:"salaryMax"`
	SalaryCurrency string      `json:"salaryCurrency"`
	SalaryPeriod   string      `json:"salaryPeriod"`
}

type statusAnswer struct {
	Jobs *[]struct {
		ID     json.Number `json:"id"`
		Status string      `json:"status"`
	} `json:"jobs"`
}

func NewSource(client *etiquette.Client, cfg Config) (*Source, error) {
	if cfg.BaseURL == "" || cfg.Clock == nil {
		return nil, fmt.Errorf("%w: base URL and clock are required", ErrInvalidConfig)
	}
	return &Source{client: client, clock: cfg.Clock, base: strings.TrimRight(cfg.BaseURL, "/")}, nil
}

func (s *Source) Name() string {
	return sourceName
}

func (s *Source) Gone() app.GoneDeclaration {
	return app.GoneDeclaration{Mode: app.GoneByStatus, Action: app.GoneActionClose}
}

func (s *Source) Fetch(ctx context.Context) ([]app.RawJob, error) {
	var found []feedJob
	cursor := ""
	for requests := 0; requests < maxFeedRequests; requests++ {
		answer, err := s.get(ctx, s.feedURL(cursor), s.client.Get)
		if err != nil {
			return nil, fmt.Errorf("fetch %s: %w", sourceName, err)
		}
		if answer.NotModified {
			if requests == 0 {
				return nil, nil
			}
			break
		}
		batch, next, err := parseFeed(answer.Body)
		if err != nil {
			return nil, fmt.Errorf("fetch %s: %w", sourceName, err)
		}
		found = append(found, batch...)
		if next == "" {
			break
		}
		cursor = next
	}
	jobs, err := s.withStatus(ctx, found)
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", sourceName, err)
	}
	return jobs, nil
}

func (s *Source) feedURL(cursor string) string {
	target := s.base + "/api/jobs?" + feedQuery
	if cursor != "" {
		target += "&cursor=" + url.QueryEscape(cursor)
	}
	return target
}

type request func(ctx context.Context, target string) (etiquette.Response, error)

func (s *Source) get(ctx context.Context, target string, send request) (etiquette.Response, error) {
	if until, blocked := s.blocked(); blocked {
		return etiquette.Response{}, fmt.Errorf("%w: no request before %s", ErrRateLimited, until.Format(time.RFC3339))
	}
	resp, err := send(ctx, target)
	if err != nil {
		return etiquette.Response{}, fmt.Errorf("request %s: %w", target, err)
	}
	if resp.NotModified || resp.StatusCode == http.StatusOK {
		return resp, nil
	}
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable {
		if until, ok := s.retryAfter(resp.Header.Get("Retry-After")); ok {
			s.block(until)
			return etiquette.Response{}, fmt.Errorf("%w: status %d, retry after %s",
				ErrRateLimited, resp.StatusCode, until.Format(time.RFC3339))
		}
		if resp.StatusCode == http.StatusTooManyRequests {
			return etiquette.Response{}, fmt.Errorf("%w: status %d", ErrRateLimited, resp.StatusCode)
		}
	}
	return etiquette.Response{}, fmt.Errorf("%w: status %d", ErrUnexpected, resp.StatusCode)
}

func (s *Source) retryAfter(value string) (time.Time, bool) {
	value = strings.TrimSpace(value)
	if seconds, err := strconv.Atoi(value); err == nil && seconds >= 0 {
		return s.clock.Now().Add(time.Duration(seconds) * time.Second), true
	}
	if date, err := http.ParseTime(value); err == nil {
		return date, true
	}
	return time.Time{}, false
}

func (s *Source) block(until time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if until.After(s.blockedUntil) {
		s.blockedUntil = until
	}
}

func (s *Source) blocked() (time.Time, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.blockedUntil, s.clock.Now().Before(s.blockedUntil)
}

func parseFeed(body []byte) ([]feedJob, string, error) {
	if len(bytes.TrimSpace(body)) == 0 {
		return nil, "", fmt.Errorf("%w: empty body", ErrUnexpected)
	}
	var answer page
	if err := json.Unmarshal(body, &answer); err != nil {
		return nil, "", fmt.Errorf("%w: decode feed: %w", ErrUnexpected, err)
	}
	if answer.Jobs == nil {
		return nil, "", fmt.Errorf("%w: no jobs list", ErrUnexpected)
	}
	jobs := make([]feedJob, 0, len(*answer.Jobs))
	for i, item := range *answer.Jobs {
		raw, err := item.toRawJob()
		if err != nil {
			return nil, "", fmt.Errorf("%w: job %d: %w", ErrUnexpected, i, err)
		}
		jobs = append(jobs, feedJob{id: item.ID.String(), raw: raw})
	}
	next := ""
	if answer.NextCursor != nil {
		next = *answer.NextCursor
	}
	return jobs, next, nil
}

func (l listing) toRawJob() (app.RawJob, error) {
	if l.ID == "" || l.URL == "" || strings.TrimSpace(l.Title) == "" {
		return app.RawJob{}, errors.New("no id, URL or title")
	}
	// why: the stored URL is the only record of the id that the status check needs
	if id, ok := jobID(l.URL); !ok || id != l.ID.String() {
		return app.RawJob{}, fmt.Errorf("URL %s does not hold the id %s", l.URL, l.ID)
	}
	published, err := time.Parse(time.RFC3339, l.PubDate)
	if err != nil {
		return app.RawJob{}, fmt.Errorf("publication date: %w", err)
	}
	return app.RawJob{
		SourceName:     sourceName,
		SourceURL:      l.URL,
		Title:          l.Title,
		Company:        l.Company,
		Body:           cutExcerpt(l.Excerpt),
		PublishedAt:    published.UTC(),
		Location:       l.Geo,
		WorkModel:      "remote",
		Level:          l.Level,
		Type:           strings.Join(l.Types, listSeparator),
		Category:       strings.Join(l.Industry, listSeparator),
		ApplyLink:      l.URL,
		SalaryMin:      l.SalaryMin.String(),
		SalaryMax:      l.SalaryMax.String(),
		SalaryCurrency: l.SalaryCurrency,
		SalaryPeriod:   salaryPeriod(l.SalaryPeriod),
	}, nil
}

func salaryPeriod(period string) string {
	switch strings.ToLower(strings.TrimSpace(period)) {
	case "hourly":
		return "hour"
	case "monthly":
		return "month"
	case "yearly":
		return "year"
	default:
		return ""
	}
}

func cutExcerpt(text string) string {
	units := []rune(text)
	if len(units) <= maxExcerptUnits {
		return text
	}
	return string(units[:maxExcerptUnits])
}

func jobID(jobURL string) (string, bool) {
	parsed, err := url.Parse(jobURL)
	if err != nil {
		return "", false
	}
	id := strings.Split(path.Base(parsed.Path), "-")[0]
	number, err := strconv.ParseUint(id, 10, 64)
	return id, err == nil && number > 0
}

func (s *Source) ClosedURLs(ctx context.Context, sourceURLs []string) ([]string, error) {
	var ids []string
	for _, sourceURL := range sourceURLs {
		if id, ok := jobID(sourceURL); ok {
			ids = append(ids, id)
		}
	}
	closed, err := s.closedAmong(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("check stored jobs of %s: %w", sourceName, err)
	}
	var closedURLs []string
	for _, sourceURL := range sourceURLs {
		if id, ok := jobID(sourceURL); ok && closed[id] {
			closedURLs = append(closedURLs, sourceURL)
		}
	}
	return closedURLs, nil
}

func (s *Source) withStatus(ctx context.Context, found []feedJob) ([]app.RawJob, error) {
	ids := make([]string, len(found))
	for i, item := range found {
		ids[i] = item.id
	}
	closed, err := s.closedAmong(ctx, ids)
	if err != nil {
		return nil, err
	}
	jobs := make([]app.RawJob, len(found))
	for i, item := range found {
		jobs[i] = item.raw
		jobs[i].Closed = closed[item.id]
	}
	return jobs, nil
}

func (s *Source) closedAmong(ctx context.Context, ids []string) (map[string]bool, error) {
	closed := map[string]bool{}
	for batch := range slices.Chunk(ids, statusBatchSize) {
		if err := s.addClosed(ctx, batch, closed); err != nil {
			return nil, err
		}
	}
	return closed, nil
}

func (s *Source) addClosed(ctx context.Context, ids []string, closed map[string]bool) error {
	// why: a 304 would hide a closed answer that an earlier failed run did not store
	resp, err := s.get(ctx, s.base+"/api/jobs/status?ids="+strings.Join(ids, ","), s.client.GetWithoutValidators)
	if err != nil {
		return fmt.Errorf("status check: %w", err)
	}
	var answer statusAnswer
	if err := json.Unmarshal(resp.Body, &answer); err != nil {
		return fmt.Errorf("%w: decode status answer: %w", ErrUnexpected, err)
	}
	if answer.Jobs == nil {
		return fmt.Errorf("%w: status answer has no jobs list", ErrUnexpected)
	}
	for _, item := range *answer.Jobs {
		if item.Status == statusClosed {
			closed[item.ID.String()] = true
		}
	}
	return nil
}
