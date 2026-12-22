package weworkremotely

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"net/http"
	"regexp"
	"strings"
	"time"

	"vacant/internal/adapters/sources/etiquette"
	"vacant/internal/app"
)

const (
	sourceName       = "weworkremotely"
	feedPath         = "/remote-jobs.rss"
	listSeparator    = ", "
	companySeparator = ": "
)

var (
	ErrUnexpected    = errors.New("unexpected weworkremotely response")
	ErrInvalidConfig = errors.New("invalid weworkremotely source config")
)

var (
	scriptBlockPattern = regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script>`)
	styleBlockPattern  = regexp.MustCompile(`(?is)<style\b[^>]*>.*?</style>`)
	commentPattern     = regexp.MustCompile(`(?s)<!--.*?-->`)
	paragraphTag       = regexp.MustCompile(`(?i)</?(?:p|div|h[1-6]|blockquote|ul|ol|pre|section|article|header|footer|hr)(?:\s[^>]*)?/?>`)
	listBreakTag       = regexp.MustCompile(`(?i)</(?:li|tr)>\s*<(?:li|tr)(?:\s[^>]*)?>`)
	lineTag            = regexp.MustCompile(`(?i)<(?:br|li|tr)(?:\s[^>]*)?/?>`)
	cellTag            = regexp.MustCompile(`(?i)</?(?:td|th)(?:\s[^>]*)?/?>`)
	anyTag             = regexp.MustCompile(`<[^>]*>`)
	horizontalSpace    = regexp.MustCompile("[\t \u00a0]+")
)

var (
	_ app.JobSource    = (*Source)(nil)
	_ app.GoneDeclarer = (*Source)(nil)
)

type Config struct {
	BaseURL string
}

type Source struct {
	client *etiquette.Client
	base   string
}

type feed struct {
	XMLName xml.Name  `xml:"rss"`
	Items   []listing `xml:"channel>item"`
}

type listing struct {
	Title       string `xml:"title"`
	Region      string `xml:"region"`
	Country     string `xml:"country"`
	State       string `xml:"state"`
	Skills      string `xml:"skills"`
	Category    string `xml:"category"`
	Type        string `xml:"type"`
	Description string `xml:"description"`
	PubDate     string `xml:"pubDate"`
	GUID        string `xml:"guid"`
	Link        string `xml:"link"`
}

func NewSource(client *etiquette.Client, cfg Config) (*Source, error) {
	if cfg.BaseURL == "" {
		return nil, fmt.Errorf("%w: base URL is required", ErrInvalidConfig)
	}
	return &Source{client: client, base: strings.TrimRight(cfg.BaseURL, "/")}, nil
}

func (s *Source) Name() string {
	return sourceName
}

func (s *Source) Gone() app.GoneDeclaration {
	return app.GoneDeclaration{Mode: app.GoneNever, Action: app.GoneActionNone}
}

func (s *Source) Fetch(ctx context.Context) ([]app.RawJob, error) {
	target := s.base + feedPath
	resp, err := s.client.Get(ctx, target)
	if err != nil {
		return nil, fmt.Errorf("fetch %s: request %s: %w", sourceName, target, err)
	}
	if resp.NotModified {
		return nil, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch %s: %w: status %d", sourceName, ErrUnexpected, resp.StatusCode)
	}
	jobs, err := parse(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", sourceName, err)
	}
	return jobs, nil
}

func parse(body []byte) ([]app.RawJob, error) {
	if len(bytes.TrimSpace(body)) == 0 {
		return nil, fmt.Errorf("%w: empty body", ErrUnexpected)
	}
	var answer feed
	if err := xml.Unmarshal(body, &answer); err != nil {
		return nil, fmt.Errorf("%w: decode feed: %w", ErrUnexpected, err)
	}
	if len(answer.Items) == 0 {
		return nil, fmt.Errorf("%w: no items", ErrUnexpected)
	}
	jobs := make([]app.RawJob, 0, len(answer.Items))
	for i, item := range answer.Items {
		raw, err := item.toRawJob()
		if err != nil {
			return nil, fmt.Errorf("%w: item %d: %w", ErrUnexpected, i, err)
		}
		jobs = append(jobs, raw)
	}
	return jobs, nil
}

func (l listing) toRawJob() (app.RawJob, error) {
	guid, link := strings.TrimSpace(l.GUID), strings.TrimSpace(l.Link)
	if guid == "" || link == "" {
		return app.RawJob{}, errors.New("no guid or link")
	}
	company, title, found := strings.Cut(l.Title, companySeparator)
	company, title = strings.TrimSpace(company), strings.TrimSpace(title)
	if !found || company == "" || title == "" {
		return app.RawJob{}, errors.New("title is not in the form company: role")
	}
	published, err := time.Parse(time.RFC1123Z, strings.TrimSpace(l.PubDate))
	if err != nil {
		return app.RawJob{}, fmt.Errorf("publication date: %w", err)
	}
	return app.RawJob{
		SourceName:  sourceName,
		SourceURL:   guid,
		Title:       title,
		Company:     company,
		Body:        buildBody(l.Description, l.Skills),
		PublishedAt: published.UTC(),
		Location:    joinNonEmpty(l.Region, l.Country, l.State),
		WorkModel:   "remote",
		Type:        strings.TrimSpace(l.Type),
		Category:    strings.TrimSpace(l.Category),
		ApplyLink:   link,
	}, nil
}

func joinNonEmpty(parts ...string) string {
	kept := make([]string, 0, len(parts))
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			kept = append(kept, part)
		}
	}
	return strings.Join(kept, listSeparator)
}

func buildBody(description, skills string) string {
	desc := descriptionText(description)
	skills = strings.TrimSpace(skills)
	switch {
	case desc == "":
		return skills
	case skills == "":
		return desc
	default:
		return desc + "\n\n" + skills
	}
}

func descriptionText(raw string) string {
	text := scriptBlockPattern.ReplaceAllString(raw, "")
	text = styleBlockPattern.ReplaceAllString(text, "")
	text = commentPattern.ReplaceAllString(text, "")
	text = paragraphTag.ReplaceAllString(text, "\n\n")
	text = listBreakTag.ReplaceAllString(text, "\n")
	text = lineTag.ReplaceAllString(text, "\n")
	text = cellTag.ReplaceAllString(text, " ")
	text = anyTag.ReplaceAllString(text, "")
	text = html.UnescapeString(text)
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")

	var lines []string
	pendingBlank := false
	for _, rawLine := range strings.Split(text, "\n") {
		line := strings.TrimSpace(horizontalSpace.ReplaceAllString(rawLine, " "))
		if line == "" {
			if len(lines) > 0 {
				pendingBlank = true
			}
			continue
		}
		if isMetadataLine(line) {
			continue
		}
		if pendingBlank {
			lines = append(lines, "")
			pendingBlank = false
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func isMetadataLine(line string) bool {
	lowered := strings.ToLower(line)
	return strings.HasPrefix(lowered, "headquarters:") || strings.HasPrefix(lowered, "url:")
}
