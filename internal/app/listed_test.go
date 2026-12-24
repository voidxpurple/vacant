package app_test

import (
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

func TestPublishJobListsAJobBelowTheForumMinimum(t *testing.T) {
	h := newPublishHarness(t)
	filters := testkit.NewFakeMemberFilterStore()
	h.repository.WithMemberFilters(filters)
	if err := filters.ReplaceAreas(t.Context(), "member-1", []domain.Area{domain.AreaBackend}); err != nil {
		t.Fatalf("ReplaceAreas: %v", err)
	}
	job := testkit.SparseJob(t, "fixture", "Backend", "https://jobs.example/sparse")

	for range 2 {
		if err := h.useCase.Run(t.Context(), job, domain.LanguageEvaluation{}); err != nil {
			t.Fatalf("Run: %v", err)
		}
	}

	if got := len(h.publisher.Published()); got != 0 {
		t.Fatalf("published = %d posts, want none", got)
	}
	duplicate, err := h.repository.IsDuplicate(t.Context(), job.Fingerprint())
	if err != nil || !duplicate {
		t.Fatalf("IsDuplicate = %v, %v, want true", duplicate, err)
	}
	if len(h.repository.Threads()) != 0 {
		t.Fatalf("threads = %v, want none", h.repository.Threads())
	}
}

func TestCollectJobsSharesTheCapBetweenPostedAndListedJobs(t *testing.T) {
	candidates := map[string]app.Candidate{}
	var raws []app.RawJob
	for i := range 17 {
		url := fmt.Sprintf("https://jobs.example/%02d", i)
		candidate := candidateFor(t, url, domain.LanguageGo)
		candidate.PublishedAt = candidate.PublishedAt.Add(-time.Duration(i) * time.Minute)
		if i%2 == 0 {
			candidate.ContractType, candidate.WorkModel, candidate.Level = "", "", ""
			candidate.Location = domain.Location{}
		}
		candidates[url] = candidate
		raws = append(raws, rawAt(url))
	}
	source := testkit.NewFakeSource("fake", raws, nil)
	h := newLogCollectHarness(t, candidates, "9900", app.LocaleEnglish, source)

	report, err := h.useCase.Run(t.Context())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	got := report.Sources[0]
	if got.Published != 7 || got.Listed != 8 {
		t.Fatalf("published = %d, listed = %d, want 7 and 8", got.Published, got.Listed)
	}
	pending, err := h.repository.PendingJobs(t.Context(), "fake")
	if err != nil || len(pending) != 2 {
		t.Fatalf("pending = %d, %v, want 2", len(pending), err)
	}
	listed := 0
	for _, entry := range h.entries() {
		if strings.Contains(entry, "Result: Listed") {
			listed++
		}
	}
	if listed != 8 {
		t.Fatalf("listed log entries = %d, want 8", listed)
	}

	second, err := h.useCase.Run(t.Context())
	if err != nil {
		t.Fatalf("second Run: %v", err)
	}
	if got := second.Sources[0]; got.Published+got.Listed != 2 || got.Duplicates != 15 {
		t.Fatalf("second report = %+v, want the 2 left over and 15 duplicates", got)
	}
}

func TestMemberFilterWithMissingDataPassesUnknownFields(t *testing.T) {
	sparse := testkit.SparseJob(t, "fixture", "Backend", "https://jobs.example/sparse")
	filter := app.MemberFilter{
		UserID:             "member-1",
		WorkModels:         []domain.WorkModel{domain.WorkModelRemote},
		ContractTypes:      []domain.ContractType{domain.ContractEmployee},
		Locations:          []app.NotifyLocation{app.NotifyLocationBrazil},
		IncludeMissingData: true,
	}
	if !filter.Matches(sparse) {
		t.Fatal("a job with unknown fields was not matched with the option on")
	}
	filter.Levels = []domain.Level{domain.LevelJunior}
	if filter.Matches(sparse) {
		t.Fatal("a senior job matched a junior filter")
	}
	filter.Levels = nil
	filter.IncludeMissingData = false
	if filter.Matches(sparse) {
		t.Fatal("a job with missing data matched with the option off")
	}
	full := testkit.ContractJob(t, "Backend", "https://jobs.example/full")
	if !(app.MemberFilter{UserID: "m", Areas: []domain.Area{domain.AreaBackend}}).Matches(full) {
		t.Fatal("a complete job did not match with the option off")
	}
}

func listedHit(t *testing.T, title, url string) app.SearchHit {
	t.Helper()
	return app.SearchHit{Job: testkit.SparseJob(t, "lever", title, url), Listed: true}
}

func TestSearchResultRendererLinksAListedHitToItsSource(t *testing.T) {
	text := renderSearch(t, searchRendererFor(t, searchMessages()), app.SearchResult{
		Hits: []app.SearchHit{listedHit(t, "Go [Senior] *dev*", "https://jobs.example/1")}, Total: 1, Page: 1,
	})
	want := `1. [Go \[Senior\] \*dev\*](https://jobs.example/1) · lever · ` + searchMessages()[app.MessageSalaryNone]
	if line := strings.Split(text, "\n")[0]; line != want {
		t.Fatalf("line = %q, want %q", line, want)
	}
}

func TestSearchResultRendererCutsOnlyListedTitlesToFitThePage(t *testing.T) {
	var hits []app.SearchHit
	var urls []string
	for i := range app.SearchPageSize {
		url := fmt.Sprintf("https://jobs.example/%d/", i)
		url += strings.Repeat("a", domain.MaxSourceURLLength-len(url))
		urls = append(urls, url)
		hits = append(hits, listedHit(t, strings.Repeat("*", domain.MaxTitleLength), url))
	}

	text := renderSearch(t, searchRendererFor(t, searchMessages()), app.SearchResult{Hits: hits, Total: 10, Page: 1})

	if got := len(utf16.Encode([]rune(text))); got > 4000 {
		t.Fatalf("page = %d units, want at most 4000", got)
	}
	for _, url := range urls {
		if !strings.Contains(text, "…]("+url+") · lever · ") {
			t.Fatalf("link or source of %s is not whole", url)
		}
	}
}

func TestDeliverDMsLinksAListedJobToItsSource(t *testing.T) {
	h := newDMHarness(t)
	h.queue.entries = []app.PendingDM{{
		UserID: "member-1", Fingerprint: "fp", Title: "Backend", Listed: true,
		SourceName: "lever", SourceURL: "https://jobs.example/1", CreatedAt: h.clock.Now(),
	}}

	if err := h.useCase.DeliverPending(t.Context()); err != nil {
		t.Fatalf("DeliverPending: %v", err)
	}

	sent := h.sender.messages()
	if len(sent) != 1 || !strings.Contains(sent[0].message, "[lever](https://jobs.example/1)") {
		t.Fatalf("sent = %+v, want the source link", sent)
	}
}
