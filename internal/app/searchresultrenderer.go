package app

import (
	"fmt"
	"maps"
	"strconv"
	"strings"
)

const (
	MessageSearchPage           = "search.page"
	MessageSearchNone           = "search.none"
	MessageSearchPageOutOfRange = "search.page_out_of_range"
)

type SearchResultRenderer struct {
	messages Messages
}

func SearchMessageKeys() []string {
	return []string{
		MessageSalaryNone,
		MessageSearchPage,
		MessageSearchNone,
		MessageSearchPageOutOfRange,
	}
}

func NewSearchResultRenderer(messages Messages) (SearchResultRenderer, error) {
	for _, key := range SearchMessageKeys() {
		if strings.TrimSpace(messages[key]) == "" {
			return SearchResultRenderer{}, fmt.Errorf("%w: %s", ErrMissingMessage, key)
		}
	}
	return SearchResultRenderer{messages: maps.Clone(messages)}, nil
}

func (r SearchResultRenderer) Render(result SearchResult) (string, error) {
	text, err := r.renderText(result)
	if err != nil {
		return "", err
	}
	if units(text) > maxPostBodyUnits {
		return "", fmt.Errorf("search results page %d: %w", result.Page, ErrPostTooLong)
	}
	return text, nil
}

func (r SearchResultRenderer) renderText(result SearchResult) (string, error) {
	if result.Total < 0 {
		return "", &QueryError{Field: "total", Reason: "must-not-be-negative"}
	}
	if result.Total == 0 && len(result.Hits) == 0 {
		if result.Page < 0 {
			return "", &QueryError{Field: "page", Reason: "must-be-positive"}
		}
		return r.messages[MessageSearchNone], nil
	}
	if result.Page < 1 {
		return "", &QueryError{Field: "page", Reason: "must-be-positive"}
	}
	pages := (result.Total + SearchPageSize - 1) / SearchPageSize
	if result.Total > 0 && result.Page > pages {
		if len(result.Hits) > 0 {
			return "", fmt.Errorf("%w: unexpected hits on page %d of %d", ErrInvalidQuery, result.Page, pages)
		}
		return fillSearchTokens(
			r.messages[MessageSearchPageOutOfRange],
			"{page}", strconv.Itoa(result.Page),
			"{pages}", strconv.Itoa(pages),
		), nil
	}
	if len(result.Hits) == 0 {
		return "", fmt.Errorf("%w: missing hits for page %d of %d", ErrInvalidQuery, result.Page, pages)
	}
	if result.Total < (result.Page-1)*SearchPageSize+len(result.Hits) {
		return "", fmt.Errorf("%w: total %d is below hits up to page %d", ErrInvalidQuery, result.Total, result.Page)
	}

	start := (result.Page - 1) * SearchPageSize
	lines := make([]string, 0, len(result.Hits)+1)
	for i, hit := range result.Hits {
		if strings.TrimSpace(hit.ThreadID) == "" {
			return "", fmt.Errorf("%w: search hit %s has no thread id", ErrInvalidQuery, hit.Job.Fingerprint())
		}
		line := fmt.Sprintf("%d. <#%s> · %s", start+i+1, hit.ThreadID, salaryText(r.messages, hit.Job.Salary()))
		lines = append(lines, line)
	}
	lines = append(lines, fillSearchTokens(
		r.messages[MessageSearchPage],
		"{page}", strconv.Itoa(result.Page),
		"{pages}", strconv.Itoa(pages),
		"{total}", strconv.Itoa(result.Total),
	))
	return strings.Join(lines, "\n"), nil
}

func fillSearchTokens(template string, pairs ...string) string {
	return strings.NewReplacer(pairs...).Replace(template)
}
