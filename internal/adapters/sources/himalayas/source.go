package himalayas

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"vacant/internal/adapters/sources/etiquette"
	"vacant/internal/app"
)

const (
	sourceName      = "himalayas"
	searchPath      = "/jobs/api/search"
	searchQuery     = "country=BR"
	maxRequests     = 3
	maxExcerptUnits = 300
	listSeparator   = ", "
)

var (
	ErrRateLimited   = errors.New("himalayas rate limit")
	ErrUnexpected    = errors.New("unexpected himalayas response")
	ErrInvalidConfig = errors.New("invalid himalayas source config")
)

var (
	_ app.JobSource         = (*Source)(nil)
	_ app.GoneDeclarer      = (*Source)(nil)
	_ app.ApplyLinkDeclarer = (*Source)(nil)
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
	Jobs *[]listing `json:"jobs"`
}

type listing struct {
	Title          string      `json:"title"`
	Excerpt        string      `json:"excerpt"`
	Company        string      `json:"companyName"`
	EmploymentType string      `json:"employmentType"`
	Seniority      []string    `json:"seniority"`
	MinSalary      json.Number `json:"minSalary"`
	MaxSalary      json.Number `json:"maxSalary"`
	Currency       string      `json:"currency"`
	SalaryPeriod   string      `json:"salaryPeriod"`
	Locations      []string    `json:"locationRestrictions"`
	PubDate        *int64      `json:"pubDate"`
	ExpiryDate     int64       `json:"expiryDate"`
	ApplicationURL string      `json:"applicationLink"`
	GUID           string      `json:"guid"`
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
	return app.GoneDeclaration{Mode: app.GoneByStatus, Action: app.GoneActionDelete}
}

func (s *Source) KeepsApplyLink() bool {
	return true
}

func (s *Source) Fetch(ctx context.Context) ([]app.RawJob, error) {
	var jobs []app.RawJob
	seen := make(map[string]bool)
	for number := 1; number <= maxRequests; number++ {
		body, notModified, err := s.get(ctx, s.searchURL(number))
		if err != nil {
			return nil, fmt.Errorf("fetch %s: %w", sourceName, err)
		}
		if notModified {
			if number == 1 {
				return nil, nil
			}
			break
		}
		batch, err := s.parse(body)
		if err != nil {
			return nil, fmt.Errorf("fetch %s: %w", sourceName, err)
		}
		if len(batch) == 0 {
			break
		}
		for _, job := range batch {
			if !seen[job.SourceURL] {
				seen[job.SourceURL] = true
				jobs = append(jobs, job)
			}
		}
	}
	return jobs, nil
}

func (s *Source) searchURL(number int) string {
	return s.base + searchPath + "?" + searchQuery + "&page=" + strconv.Itoa(number)
}

func (s *Source) get(ctx context.Context, target string) ([]byte, bool, error) {
	if until, blocked := s.blocked(); blocked {
		return nil, false, fmt.Errorf("%w: no request before %s", ErrRateLimited, until.Format(time.RFC3339))
	}
	resp, err := s.client.Get(ctx, target)
	if err != nil {
		return nil, false, fmt.Errorf("request %s: %w", target, err)
	}
	if resp.NotModified {
		return nil, true, nil
	}
	if resp.StatusCode == http.StatusOK {
		return resp.Body, false, nil
	}
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable {
		if until, ok := s.retryAfter(resp.Header.Get("Retry-After")); ok {
			s.block(until)
			return nil, false, fmt.Errorf("%w: status %d, retry after %s",
				ErrRateLimited, resp.StatusCode, until.Format(time.RFC3339))
		}
		if resp.StatusCode == http.StatusTooManyRequests {
			return nil, false, fmt.Errorf("%w: status %d", ErrRateLimited, resp.StatusCode)
		}
	}
	return nil, false, fmt.Errorf("%w: status %d", ErrUnexpected, resp.StatusCode)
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

func (s *Source) parse(body []byte) ([]app.RawJob, error) {
	if len(bytes.TrimSpace(body)) == 0 {
		return nil, fmt.Errorf("%w: empty body", ErrUnexpected)
	}
	var answer page
	if err := json.Unmarshal(body, &answer); err != nil {
		return nil, fmt.Errorf("%w: decode search answer: %w", ErrUnexpected, err)
	}
	if answer.Jobs == nil {
		return nil, fmt.Errorf("%w: no jobs list", ErrUnexpected)
	}
	jobs := make([]app.RawJob, 0, len(*answer.Jobs))
	for i, item := range *answer.Jobs {
		raw, err := item.toRawJob(s.clock.Now())
		if err != nil {
			return nil, fmt.Errorf("%w: job %d: %w", ErrUnexpected, i, err)
		}
		jobs = append(jobs, raw)
	}
	return jobs, nil
}

func (l listing) toRawJob(now time.Time) (app.RawJob, error) {
	if l.GUID == "" || l.ApplicationURL == "" || strings.TrimSpace(l.Title) == "" {
		return app.RawJob{}, errors.New("no guid, application link or title")
	}
	if l.PubDate == nil {
		return app.RawJob{}, errors.New("no publication date")
	}
	raw := app.RawJob{
		SourceName:  sourceName,
		SourceURL:   l.GUID,
		Title:       l.Title,
		Company:     l.Company,
		Body:        cutExcerpt(l.Excerpt),
		PublishedAt: time.Unix(*l.PubDate, 0).UTC(),
		Location:    strings.Join(l.Locations, listSeparator),
		WorkModel:   "remote",
		Level:       strings.Join(l.Seniority, listSeparator),
		Type:        l.EmploymentType,
		ApplyLink:   l.ApplicationURL,
	}
	if l.ExpiryDate != 0 {
		raw.ExpiresAt = time.Unix(l.ExpiryDate, 0).UTC()
		raw.Closed = !raw.ExpiresAt.After(now)
	}
	if l.MinSalary != "" || l.MaxSalary != "" {
		raw.SalaryMin = l.MinSalary.String()
		raw.SalaryMax = l.MaxSalary.String()
		raw.SalaryCurrency = l.Currency
		raw.SalaryPeriod = salaryPeriod(l.SalaryPeriod)
	}
	return raw, nil
}

func salaryPeriod(period string) string {
	switch period {
	case "hourly":
		return "hour"
	case "monthly":
		return "month"
	case "annual":
		return "year"
	}
	return period
}

func cutExcerpt(text string) string {
	units := []rune(text)
	if len(units) <= maxExcerptUnits {
		return text
	}
	return string(units[:maxExcerptUnits])
}
