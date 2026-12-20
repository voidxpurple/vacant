package app_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

func searchMessages() app.Messages {
	return app.Messages{
		app.MessageSalaryNone:           "Not informed",
		app.MessageSearchPage:           "Page {page} of {pages} · total: {total}",
		app.MessageSearchNone:           "No jobs match this search.",
		app.MessageSearchPageOutOfRange: "There is no page {page}. The last page is {pages}.",
	}
}

func portugueseSearchMessages() app.Messages {
	return app.Messages{
		app.MessageSalaryNone:           "N\u00e3o informado",
		app.MessageSearchPage:           "P\u00e1gina {page} de {pages} · total: {total}",
		app.MessageSearchNone:           "Nenhuma vaga encontrada para esta busca.",
		app.MessageSearchPageOutOfRange: "A p\u00e1gina {page} n\u00e3o existe. A \u00faltima p\u00e1gina \u00e9 {pages}.",
	}
}

func searchRendererFor(t *testing.T, messages app.Messages) app.SearchResultRenderer {
	t.Helper()
	renderer, err := app.NewSearchResultRenderer(messages)
	if err != nil {
		t.Fatalf("NewSearchResultRenderer: %v", err)
	}
	return renderer
}

func renderSearch(t *testing.T, renderer app.SearchResultRenderer, result app.SearchResult) string {
	t.Helper()
	rendered, err := renderer.Render(result)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	return rendered
}

func searchHitWithSalary(t *testing.T, threadID string, salary domain.Salary) app.SearchHit {
	t.Helper()
	return app.SearchHit{
		Job: buildJob(t, jobSpec{
			title:   "Unique Job Title " + threadID,
			company: "Unique Company " + threadID,
			url:     "https://jobs.example/search/" + threadID,
			area:    domain.AreaFullstack,
			level:   domain.LevelSpecialist,
			salary:  salary,
		}),
		ThreadID: threadID,
	}
}

func tenSearchHits(t *testing.T) []app.SearchHit {
	t.Helper()
	return []app.SearchHit{
		searchHitWithSalary(t, "1001", mustFixedSalary(t, 5000, "USD", domain.PeriodHour)),
		searchHitWithSalary(t, "1002", mustFixedSalary(t, 900000, "BRL", domain.PeriodMonth)),
		searchHitWithSalary(t, "1003", mustFixedSalary(t, 1500500, "KWD", domain.PeriodYear)),
		searchHitWithSalary(t, "1004", mustRangeSalary(t, 900000, 1200000, "BRL", domain.PeriodMonth)),
		searchHitWithSalary(t, "1005", mustRangeSalary(t, 4500000, 6000000, "EUR", domain.PeriodYear)),
		searchHitWithSalary(t, "1006", mustRangeSalary(t, 600000, 900000, "JPY", domain.PeriodMonth)),
		searchHitWithSalary(t, "1007", mustRangeSalary(t, 8000, 12000, "USD", domain.PeriodHour)),
		searchHitWithSalary(t, "1008", domain.Salary{}),
		searchHitWithSalary(t, "1009", domain.Salary{}),
		searchHitWithSalary(t, "1010", domain.Salary{}),
	}
}

func pageTwoSearchHits(t *testing.T) []app.SearchHit {
	t.Helper()
	return []app.SearchHit{
		searchHitWithSalary(t, "1011", mustFixedSalary(t, 1100000, "BRL", domain.PeriodMonth)),
		searchHitWithSalary(t, "1012", mustRangeSalary(t, 600000, 800000, "USD", domain.PeriodMonth)),
		searchHitWithSalary(t, "1013", domain.Salary{}),
	}
}

type goldenSearchCase struct {
	name   string
	result app.SearchResult
}

func goldenSearchCases(t *testing.T) []goldenSearchCase {
	t.Helper()
	return []goldenSearchCase{
		{
			name:   "search_page1_ten_jobs",
			result: app.SearchResult{Hits: tenSearchHits(t), Total: 25, Page: 1},
		},
		{
			name:   "search_page2_partial",
			result: app.SearchResult{Hits: pageTwoSearchHits(t), Total: 13, Page: 2},
		},
		{
			name:   "search_empty",
			result: app.SearchResult{Total: 0, Page: 1},
		},
		{
			name:   "search_page_out_of_range",
			result: app.SearchResult{Total: 13, Page: 3},
		},
	}
}

func TestSearchResultRendererMatchesTheGoldenFiles(t *testing.T) {
	renderer := searchRendererFor(t, searchMessages())
	for _, tc := range goldenSearchCases(t) {
		t.Run(tc.name, func(t *testing.T) {
			got := renderSearch(t, renderer, tc.result)
			if strings.HasSuffix(got, "\n") {
				t.Fatalf("rendered output ends with a trailing newline: %q", got)
			}
			testkit.AssertGolden(t, tc.name, []byte(got+"\n"))
		})
	}
}

func TestSearchResultRendererTenJobsFitLimitLinkPostsAndOmitJobMetadata(t *testing.T) {
	renderer := searchRendererFor(t, searchMessages())
	result := app.SearchResult{Hits: tenSearchHits(t), Total: 25, Page: 1}

	got := renderSearch(t, renderer, result)

	if n := units(got); n > maxBodyUnits {
		t.Fatalf("output has %d UTF-16 units, want at most %d", n, maxBodyUnits)
	}
	lines := strings.Split(got, "\n")
	if len(lines) != 11 {
		t.Fatalf("got %d lines, want 10 hit lines + 1 page line:\n%s", len(lines), got)
	}
	for i, hit := range result.Hits {
		link := "<#" + hit.ThreadID + ">"
		if !strings.Contains(lines[i], link) {
			t.Fatalf("line %d = %q, want link %s", i+1, lines[i], link)
		}
		for _, omitted := range []string{
			hit.Job.Title(), hit.Job.Company(), string(hit.Job.Level()), string(hit.Job.Area()),
		} {
			if strings.Contains(lines[i], omitted) {
				t.Fatalf("line %d = %q should not include %q", i+1, lines[i], omitted)
			}
		}
	}
}

func TestSearchResultRendererIsDeterministic(t *testing.T) {
	renderer := searchRendererFor(t, searchMessages())
	for _, tc := range goldenSearchCases(t) {
		t.Run(tc.name, func(t *testing.T) {
			first := renderSearch(t, renderer, tc.result)
			second := renderSearch(t, renderer, tc.result)
			if first != second {
				t.Fatalf("two renders differ:\n%s\n---\n%s", first, second)
			}
		})
	}
}

func TestSearchResultRendererShowsLocalizedNoSalaryAndStatusMessagesInBothLocales(t *testing.T) {
	cases := []struct {
		name           string
		messages       app.Messages
		wantNoSalary   string
		wantPage       string
		wantNone       string
		wantOutOfRange string
	}{
		{
			name:           "en",
			messages:       searchMessages(),
			wantNoSalary:   "1. <#1008> · Not informed",
			wantPage:       "Page 1 of 1 · total: 1",
			wantNone:       "No jobs match this search.",
			wantOutOfRange: "There is no page 3. The last page is 2.",
		},
		{
			name:           "pt-BR",
			messages:       portugueseSearchMessages(),
			wantNoSalary:   "1. <#1008> · N\u00e3o informado",
			wantPage:       "P\u00e1gina 1 de 1 · total: 1",
			wantNone:       "Nenhuma vaga encontrada para esta busca.",
			wantOutOfRange: "A p\u00e1gina 3 n\u00e3o existe. A \u00faltima p\u00e1gina \u00e9 2.",
		},
	}
	noSalaryHit := searchHitWithSalary(t, "1008", domain.Salary{})
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			renderer := searchRendererFor(t, tc.messages)

			single := renderSearch(t, renderer, app.SearchResult{
				Hits:  []app.SearchHit{noSalaryHit},
				Total: 1,
				Page:  1,
			})
			wantSingle := tc.wantNoSalary + "\n" + tc.wantPage
			if single != wantSingle {
				t.Fatalf("single = %q, want %q", single, wantSingle)
			}

			empty := renderSearch(t, renderer, app.SearchResult{Total: 0, Page: 1})
			if empty != tc.wantNone {
				t.Fatalf("empty = %q, want %q", empty, tc.wantNone)
			}

			zeroValue := renderSearch(t, renderer, app.SearchResult{})
			if zeroValue != tc.wantNone {
				t.Fatalf("zero value = %q, want %q", zeroValue, tc.wantNone)
			}

			outOfRange := renderSearch(t, renderer, app.SearchResult{Total: 13, Page: 3})
			if outOfRange != tc.wantOutOfRange {
				t.Fatalf("outOfRange = %q, want %q", outOfRange, tc.wantOutOfRange)
			}
		})
	}
}

func TestSearchResultRendererComputesPagesWithCeilingDivision(t *testing.T) {
	renderer := searchRendererFor(t, searchMessages())
	hit := searchHitWithSalary(t, "2001", domain.Salary{})

	cases := []struct {
		total     int
		wantPages int
	}{
		{1, 1},
		{10, 1},
		{11, 2},
		{20, 2},
		{21, 3},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("total-%d", tc.total), func(t *testing.T) {
			got := renderSearch(t, renderer, app.SearchResult{
				Hits:  []app.SearchHit{hit},
				Total: tc.total,
				Page:  1,
			})
			wantLast := fmt.Sprintf("Page 1 of %d · total: %d", tc.wantPages, tc.total)
			lines := strings.Split(got, "\n")
			if lines[len(lines)-1] != wantLast {
				t.Fatalf("last line = %q, want %q", lines[len(lines)-1], wantLast)
			}
		})
	}
}

func TestSearchResultRendererWorstCaseTenJobsFitsInsideADR005Limit(t *testing.T) {
	renderer := searchRendererFor(t, searchMessages())
	widestSalary := salaryOf(t, "USD", 9223372036854775806, 9223372036854775807, domain.PeriodMonth)
	hits := make([]app.SearchHit, app.SearchPageSize)
	for i := range hits {
		threadID := fmt.Sprintf("999999999999999999%d", i)
		hits[i] = searchHitWithSalary(t, threadID, widestSalary)
	}

	got := renderSearch(t, renderer, app.SearchResult{
		Hits:  hits,
		Total: 1000,
		Page:  100,
	})

	if n := units(got); n > maxBodyUnits {
		t.Fatalf("worst-case page has %d UTF-16 units, want at most %d", n, maxBodyUnits)
	}
	lines := strings.Split(got, "\n")
	if len(lines) != 11 {
		t.Fatalf("got %d lines, want 11", len(lines))
	}
	if !strings.HasPrefix(lines[0], "991. <#9999999999999999990> · ") {
		t.Fatalf("first line = %q, want number 991", lines[0])
	}
	if !strings.HasPrefix(lines[9], "1000. <#9999999999999999999> · ") {
		t.Fatalf("tenth line = %q, want number 1000", lines[9])
	}
	if lines[10] != "Page 100 of 100 · total: 1000" {
		t.Fatalf("last line = %q", lines[10])
	}
}

func TestSearchResultRendererFailsWhenOutputExceedsLimit(t *testing.T) {
	emoji := string(rune(0x1F600))
	hit := searchHitWithSalary(t, "1001", domain.Salary{})

	cases := []struct {
		name   string
		mutate func(m app.Messages)
		result app.SearchResult
	}{
		{
			name: "results page over 2000 units",
			mutate: func(m app.Messages) {
				m[app.MessageSearchPage] = strings.Repeat("x", maxBodyUnits)
			},
			result: app.SearchResult{Hits: []app.SearchHit{hit}, Total: 1, Page: 1},
		},
		{
			name: "surrogate pairs count as two UTF-16 units",
			mutate: func(m app.Messages) {
				m[app.MessageSearchNone] = strings.Repeat(emoji, 1001)
			},
			result: app.SearchResult{Total: 0, Page: 1},
		},
		{
			name: "out-of-range message over 2000 units",
			mutate: func(m app.Messages) {
				m[app.MessageSearchPageOutOfRange] = strings.Repeat("x", maxBodyUnits+1)
			},
			result: app.SearchResult{Total: 10, Page: 2},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			messages := searchMessages()
			tc.mutate(messages)
			renderer := searchRendererFor(t, messages)

			got, err := renderer.Render(tc.result)
			if !errors.Is(err, app.ErrPostTooLong) {
				t.Fatalf("Render = (%q, %v), want ErrPostTooLong", got, err)
			}
			if got != "" {
				t.Fatalf("failed render returned %q, want empty", got)
			}
		})
	}
}

func TestNewSearchResultRendererRequiresEveryMessage(t *testing.T) {
	for _, key := range app.SearchMessageKeys() {
		t.Run(key, func(t *testing.T) {
			missing := searchMessages()
			delete(missing, key)
			if renderer, err := app.NewSearchResultRenderer(missing); !errors.Is(err, app.ErrMissingMessage) {
				t.Fatalf("missing %s: renderer %+v, err = %v, want ErrMissingMessage", key, renderer, err)
			}

			blank := searchMessages()
			blank[key] = "  "
			if renderer, err := app.NewSearchResultRenderer(blank); !errors.Is(err, app.ErrMissingMessage) {
				t.Fatalf("blank %s: renderer %+v, err = %v, want ErrMissingMessage", key, renderer, err)
			}
		})
	}
}

func TestSearchMessageKeysAreDistinct(t *testing.T) {
	keys := app.SearchMessageKeys()
	want := []string{
		app.MessageSalaryNone,
		app.MessageSearchPage,
		app.MessageSearchNone,
		app.MessageSearchPageOutOfRange,
	}
	if !slices.Equal(keys, want) {
		t.Fatalf("SearchMessageKeys() = %v, want %v", keys, want)
	}
}

func TestSearchResultRendererKeepsItsOwnCopyOfTheMessages(t *testing.T) {
	messages := searchMessages()
	renderer := searchRendererFor(t, messages)
	messages[app.MessageSearchNone] = "Changed"
	messages[app.MessageSalaryNone] = "Changed"

	if got := renderSearch(t, renderer, app.SearchResult{Total: 0, Page: 1}); got != "No jobs match this search." {
		t.Fatalf("empty output = %q, want original message", got)
	}
}

func TestSearchResultRendererRejectsInvalidResults(t *testing.T) {
	renderer := searchRendererFor(t, searchMessages())
	hit := searchHitWithSalary(t, "1001", domain.Salary{})
	noThreadHit := searchHitWithSalary(t, "1002", domain.Salary{})
	noThreadHit.ThreadID = ""

	cases := []struct {
		name   string
		result app.SearchResult
	}{
		{"negative total", app.SearchResult{Total: -1, Page: 1}},
		{"negative page when empty", app.SearchResult{Total: 0, Page: -1}},
		{"zero page with hits", app.SearchResult{Hits: []app.SearchHit{hit}, Total: 1, Page: 0}},
		{"zero page with total", app.SearchResult{Total: 5, Page: 0}},
		{"missing hits on in-range page", app.SearchResult{Total: 5, Page: 1}},
		{"hits on out-of-range page", app.SearchResult{Hits: []app.SearchHit{hit}, Total: 10, Page: 2}},
		{"total smaller than page offset plus hits", app.SearchResult{Hits: []app.SearchHit{hit, hit}, Total: 11, Page: 2}},
		{"zero total with hits", app.SearchResult{Hits: []app.SearchHit{hit}, Total: 0, Page: 1}},
		{"hit without thread id", app.SearchResult{Hits: []app.SearchHit{noThreadHit}, Total: 1, Page: 1}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := renderer.Render(tc.result)
			if err == nil {
				t.Fatalf("Render(%+v) = %q, want an error", tc.result, got)
			}
		})
	}
}
