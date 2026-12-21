package github_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"vacant/internal/adapters/sources/etiquette"
	"vacant/internal/adapters/sources/github"
	"vacant/internal/app"
	"vacant/internal/testkit"
)

var testStart = time.Date(2026, time.December, 14, 9, 0, 0, 0, time.UTC)

type seenRequest struct {
	path        string
	query       string
	userAgent   string
	ifNoneMatch string
	at          time.Time
}

type issuesHost struct {
	base    string
	clock   *testkit.FakeClock
	mu      sync.Mutex
	seen    []seenRequest
	respond func(w http.ResponseWriter, r *http.Request, call int)
}

func (h *issuesHost) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/robots.txt" {
		http.NotFound(w, r)
		return
	}
	h.mu.Lock()
	var at time.Time
	if h.clock != nil {
		at = h.clock.Now()
	}
	h.seen = append(h.seen, seenRequest{
		path:        r.URL.Path,
		query:       r.URL.RawQuery,
		userAgent:   r.Header.Get("User-Agent"),
		ifNoneMatch: r.Header.Get("If-None-Match"),
		at:          at,
	})
	call := len(h.seen)
	h.mu.Unlock()
	h.respond(w, r, call)
}

func (h *issuesHost) requests() []seenRequest {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]seenRequest(nil), h.seen...)
}

func startHost(t *testing.T, respond func(w http.ResponseWriter, r *http.Request, call int)) *issuesHost {
	t.Helper()
	host := &issuesHost{respond: respond}
	host.base = testkit.NewServer(t, host).URL
	return host
}

func writeText(t *testing.T, w http.ResponseWriter, body []byte) {
	t.Helper()
	if written, err := w.Write(body); err != nil || written != len(body) {
		t.Errorf("write body: %d of %d bytes: %v", written, len(body), err)
	}
}

func answerFixture(t *testing.T, name string) func(http.ResponseWriter, *http.Request, int) {
	body := testkit.LoadFixture(t, name)
	return func(w http.ResponseWriter, _ *http.Request, _ int) {
		writeText(t, w, body)
	}
}

type rig struct {
	source *github.Source
	clock  *testkit.FakeClock
	host   *issuesHost
	sleeps []time.Duration
}

func newRig(t *testing.T, host *issuesHost) *rig {
	t.Helper()
	return newRigAt(t, host, testStart)
}

func newRigAt(t *testing.T, host *issuesHost, start time.Time) *rig {
	t.Helper()
	clock := testkit.NewFakeClock(start)
	host.mu.Lock()
	host.clock = clock
	host.mu.Unlock()
	r := &rig{clock: clock, host: host}
	sleep := func(_ context.Context, d time.Duration) error {
		r.sleeps = append(r.sleeps, d)
		clock.Advance(d)
		return nil
	}
	client := etiquette.NewClient(etiquette.DefaultClientConfig("1.2.3"), clock, sleep)
	source, err := github.NewSource(client, github.Config{
		BaseURL: host.base,
		Owner:   "example-org",
		Repo:    "jobs",
		Clock:   clock,
	})
	if err != nil {
		t.Fatalf("new source: %v", err)
	}
	r.source = source
	return r
}

func (r *rig) fetch(t *testing.T) []app.RawJob {
	t.Helper()
	jobs, err := r.source.Fetch(context.Background())
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	return jobs
}

func (r *rig) fetchError(t *testing.T) error {
	t.Helper()
	jobs, err := r.source.Fetch(context.Background())
	if err == nil {
		t.Fatal("fetch succeeded, want an error")
	}
	if jobs != nil {
		t.Errorf("raw jobs = %+v, want none with an error", jobs)
	}
	return fmt.Errorf("fetch in test: %w", err)
}

func newConfigError(t *testing.T, client *etiquette.Client, cfg github.Config) error {
	t.Helper()
	source, err := github.NewSource(client, cfg)
	if err == nil {
		t.Errorf("config %+v accepted as %v, want an error", cfg, source)
	}
	return fmt.Errorf("new source in test: %w", err)
}

func idleClient() *etiquette.Client {
	return etiquette.NewClient(etiquette.DefaultClientConfig("1"), testkit.NewFakeClock(testStart), nil)
}

func queryOf(t *testing.T, raw string) url.Values {
	t.Helper()
	values, err := url.ParseQuery(raw)
	if err != nil {
		t.Fatalf("parse query %q: %v", raw, err)
	}
	return values
}

type issuePayload struct {
	Number      int              `json:"number"`
	HTMLURL     string           `json:"html_url"`
	Title       string           `json:"title"`
	Labels      []map[string]any `json:"labels,omitempty"`
	Body        *string          `json:"body,omitempty"`
	CreatedAt   string           `json:"created_at"`
	PullRequest *map[string]any  `json:"pull_request,omitempty"`
}

func buildIssuesJSON(t *testing.T, startNumber, count, prEvery int) []byte {
	t.Helper()
	items := make([]issuePayload, 0, count)
	for i := range count {
		num := startNumber + i
		item := issuePayload{
			Number:    num,
			HTMLURL:   fmt.Sprintf("https://jobs.example/issues/%d", num),
			Title:     fmt.Sprintf("Role %d at Example Co", num),
			Labels:    []map[string]any{{"name": "Pleno"}},
			CreatedAt: "2026-12-10T10:00:00Z",
		}
		if prEvery > 0 && (i+1)%prEvery == 0 {
			pr := map[string]any{"url": fmt.Sprintf("https://jobs.example/api/pulls/%d", num)}
			item.PullRequest = &pr
			item.HTMLURL = fmt.Sprintf("https://jobs.example/pull/%d", num)
		}
		items = append(items, item)
	}
	data, err := json.Marshal(items)
	if err != nil {
		t.Fatalf("marshal issues: %v", err)
	}
	return data
}

func TestSourceNameFollowsADR010(t *testing.T) {
	host := startHost(t, answerFixture(t, "issues.json"))

	if got := newRig(t, host).source.Name(); got != "github:example-org/jobs" {
		t.Errorf("name = %q, want github:example-org/jobs", got)
	}
}

func TestNewSourceRejectsANameOverTheLimit(t *testing.T) {
	cfg := github.Config{
		BaseURL: "http://127.0.0.1",
		Owner:   strings.Repeat("o", 20),
		Repo:    strings.Repeat("r", 14),
		Clock:   testkit.NewFakeClock(testStart),
	}

	if err := newConfigError(t, idleClient(), cfg); !errors.Is(err, github.ErrInvalidConfig) {
		t.Errorf("error = %v, want ErrInvalidConfig", err)
	}
}

func TestNewSourceRejectsAnIncompleteConfig(t *testing.T) {
	clock := testkit.NewFakeClock(testStart)
	for _, cfg := range []github.Config{
		{BaseURL: "http://127.0.0.1", Repo: "jobs", Clock: clock},
		{BaseURL: "http://127.0.0.1", Owner: "example-org", Clock: clock},
		{Owner: "example-org", Repo: "jobs", Clock: clock},
		{BaseURL: "http://127.0.0.1", Owner: "example-org", Repo: "jobs"},
	} {
		if err := newConfigError(t, idleClient(), cfg); !errors.Is(err, github.ErrInvalidConfig) {
			t.Errorf("error = %v, want ErrInvalidConfig", err)
		}
	}
	valid := github.Config{BaseURL: "http://127.0.0.1", Owner: "example-org", Repo: "jobs", Clock: clock}
	if err := newConfigError(t, nil, valid); !errors.Is(err, github.ErrInvalidConfig) {
		t.Errorf("nil client error = %v, want ErrInvalidConfig", err)
	}
}

func TestFetchReturnsTheRawJobsOfTheIssues(t *testing.T) {
	host := startHost(t, answerFixture(t, "issues.json"))

	got := newRig(t, host).fetch(t)

	want := []app.RawJob{
		{
			SourceName:  "github:example-org/jobs",
			SourceURL:   "https://jobs.example/issues/101",
			Number:      101,
			Title:       "[Remote] Backend Developer at Example Co",
			Body:        "### Location\n\nBrazil\n\n### Salary\n\n5000 BRL per month",
			Labels:      []string{"Junior", "PJ"},
			PublishedAt: time.Date(2026, time.November, 7, 10, 30, 0, 0, time.UTC),
		},
		{
			SourceName:  "github:example-org/jobs",
			SourceURL:   "https://jobs.example/issues/103",
			Number:      103,
			Title:       "DevOps Engineer at Other Co",
			Labels:      []string{"Pleno"},
			PublishedAt: time.Date(2026, time.November, 18, 12, 0, 0, 0, time.UTC),
		},
	}
	if len(got) != len(want) {
		t.Fatalf("raw jobs = %+v, want %d jobs and no pull request", got, len(want))
	}
	for i := range want {
		if !reflect.DeepEqual(got[i], want[i]) {
			t.Errorf("raw job %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestFetchCarriesIssueLabelsAndNumberAndSkipsPullRequests(t *testing.T) {
	body := `[
		{
			"number": 501,
			"html_url": "https://jobs.example/issues/501",
			"title": "Issue without labels",
			"created_at": "2026-12-01T10:00:00Z",
			"labels": [],
			"pull_request": null
		},
		{
			"number": 502,
			"html_url": "https://jobs.example/pull/502",
			"title": "Skipped pull request",
			"created_at": "2026-12-01T11:00:00Z",
			"labels": [{"name": "docs"}],
			"pull_request": {"url": "https://jobs.example/api/pulls/502"}
		},
		{
			"number": 503,
			"html_url": "https://jobs.example/issues/503",
			"title": "Issue with labels",
			"created_at": "2026-12-01T12:00:00Z",
			"labels": [{"name": "S\u00eanior"}, {"name": "Go"}, {"name": " "}]
		}
	]`
	host := startHost(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
		writeText(t, w, []byte(body))
	})

	got := newRig(t, host).fetch(t)

	if len(got) != 2 {
		t.Fatalf("jobs = %+v, want 2 issues and pull request skipped", got)
	}
	if got[0].Number != 501 || got[0].Labels != nil {
		t.Errorf("first job = %+v, want number 501 and nil labels", got[0])
	}
	if got[1].Number != 503 || !slices.Equal(got[1].Labels, []string{"S\u00eanior", "Go"}) {
		t.Errorf("second job = %+v, want number 503 and [S\u00eanior Go]", got[1])
	}
}

func TestFetchAsksForTheOpenIssuesOfTheRepository(t *testing.T) {
	host := startHost(t, answerFixture(t, "issues.json"))

	newRig(t, host).fetch(t)

	seen := host.requests()
	if len(seen) != 1 {
		t.Fatalf("requests = %+v, want 1", seen)
	}
	if seen[0].path != "/repos/example-org/jobs/issues" {
		t.Errorf("path = %q, want /repos/example-org/jobs/issues", seen[0].path)
	}
	wantQuery := "state=open&sort=created&direction=desc&per_page=50&page=1"
	if seen[0].query != wantQuery {
		t.Errorf("query = %q, want %q", seen[0].query, wantQuery)
	}
	if queryOf(t, seen[0].query).Has("since") {
		t.Errorf("first run query %q must not carry since", seen[0].query)
	}
}

func TestFetchUsesTheIdentifyingUserAgentAndTheRateLimit(t *testing.T) {
	host := startHost(t, answerFixture(t, "issues.json"))
	rig := newRig(t, host)

	for range 2 {
		rig.fetch(t)
	}

	seen := host.requests()
	if len(seen) != 2 {
		t.Fatalf("requests = %+v, want 2", seen)
	}
	for _, request := range seen {
		if request.userAgent != etiquette.UserAgent("1.2.3") {
			t.Errorf("User-Agent = %q, want %q", request.userAgent, etiquette.UserAgent("1.2.3"))
		}
	}
	if len(rig.sleeps) == 0 || rig.sleeps[len(rig.sleeps)-1] != 5*time.Second {
		t.Errorf("sleeps = %v, want the last wait to be 5s", rig.sleeps)
	}
}

func TestFetchReadsUpToTwoPagesOnTheFirstRunWithNoSinceAndStops(t *testing.T) {
	t.Run("stops after two full pages of 50 items", func(t *testing.T) {
		page1 := buildIssuesJSON(t, 1, 50, 0)
		page2 := buildIssuesJSON(t, 51, 50, 0)
		page3 := buildIssuesJSON(t, 101, 50, 0)
		host := startHost(t, func(w http.ResponseWriter, req *http.Request, _ int) {
			switch req.URL.Query().Get("page") {
			case "1":
				writeText(t, w, page1)
			case "2":
				writeText(t, w, page2)
			default:
				writeText(t, w, page3)
			}
		})

		got := newRig(t, host).fetch(t)

		seen := host.requests()
		if len(seen) != 2 {
			t.Fatalf("requests = %d, want 2 pages on first run", len(seen))
		}
		if len(got) != 100 || got[0].Number != 1 || got[99].Number != 100 {
			t.Fatalf("jobs = %d (first=%d, last=%d), want 100 from pages 1 and 2",
				len(got), got[0].Number, got[len(got)-1].Number)
		}
		for i, req := range seen {
			q := queryOf(t, req.query)
			if q.Get("page") != strconv.Itoa(i+1) {
				t.Errorf("request %d page = %q, want %d", i, q.Get("page"), i+1)
			}
			if q.Has("since") {
				t.Errorf("request %d query %q unexpectedly carried since on first run", i, req.query)
			}
		}
		if gap := seen[1].at.Sub(seen[0].at); gap < 5*time.Second {
			t.Errorf("gap between pages = %v, want at least 5s", gap)
		}
	})

	t.Run("reads second page when first page has 50 items including pull requests", func(t *testing.T) {
		page1 := buildIssuesJSON(t, 1, 50, 25)
		page2 := buildIssuesJSON(t, 51, 3, 0)
		host := startHost(t, func(w http.ResponseWriter, req *http.Request, _ int) {
			if req.URL.Query().Get("page") == "1" {
				writeText(t, w, page1)
				return
			}
			writeText(t, w, page2)
		})

		got := newRig(t, host).fetch(t)

		seen := host.requests()
		if len(seen) != 2 || len(got) != 51 {
			t.Fatalf("requests = %d, jobs = %d, want 2 requests and 51 jobs", len(seen), len(got))
		}
	})

	t.Run("stops at one page when first page has fewer than 50 items", func(t *testing.T) {
		page1 := buildIssuesJSON(t, 1, 49, 0)
		page2 := buildIssuesJSON(t, 50, 10, 0)
		host := startHost(t, func(w http.ResponseWriter, req *http.Request, _ int) {
			if req.URL.Query().Get("page") == "1" {
				writeText(t, w, page1)
				return
			}
			writeText(t, w, page2)
		})

		got := newRig(t, host).fetch(t)

		seen := host.requests()
		if len(seen) != 1 || len(got) != 49 {
			t.Fatalf("requests = %d, jobs = %d, want 1 request and 49 jobs", len(seen), len(got))
		}
	})
}

func TestFetchSendsSinceFromLastGoodRunAndReadsOnePageAfterFirstRun(t *testing.T) {
	page1 := buildIssuesJSON(t, 1, 50, 0)
	page2 := buildIssuesJSON(t, 51, 50, 0)
	host := startHost(t, func(w http.ResponseWriter, req *http.Request, _ int) {
		if req.URL.Query().Get("page") == "2" {
			writeText(t, w, page2)
			return
		}
		writeText(t, w, page1)
	})
	brt := time.FixedZone("BRT", -3*3600)
	start := time.Date(2026, time.December, 14, 9, 0, 0, 500_000_000, brt)
	r := newRigAt(t, host, start)

	r.fetch(t)
	r.clock.Advance(time.Hour)
	secondStart := r.clock.Now().UTC().Truncate(time.Second)
	gotSecond := r.fetch(t)
	r.clock.Advance(time.Hour)
	r.fetch(t)

	seen := host.requests()
	if len(seen) != 4 {
		t.Fatalf("requests = %d, want 4 (2 on first run, 1 on second, 1 on third)", len(seen))
	}
	if len(gotSecond) != 50 {
		t.Fatalf("second run jobs = %d, want 50 from one page only", len(gotSecond))
	}
	wantFirstSince := start.UTC().Truncate(time.Second).Format(time.RFC3339)
	if got := queryOf(t, seen[2].query).Get("since"); got != wantFirstSince {
		t.Errorf("second run since = %q, want %q", got, wantFirstSince)
	}
	if got := queryOf(t, seen[2].query).Get("page"); got != "1" {
		t.Errorf("second run page = %q, want 1", got)
	}
	if got := queryOf(t, seen[3].query).Get("since"); got != secondStart.Format(time.RFC3339) {
		t.Errorf("third run since = %q, want %q", got, secondStart.Format(time.RFC3339))
	}
}

func TestFetchDoesNotMoveSinceWhenARunFailsOrReturnsNotModified(t *testing.T) {
	t.Run("first run failure leaves next run as first run with no since and two pages", func(t *testing.T) {
		failPage2 := true
		page1 := buildIssuesJSON(t, 1, 50, 0)
		page2 := buildIssuesJSON(t, 51, 50, 0)
		host := startHost(t, func(w http.ResponseWriter, req *http.Request, _ int) {
			if req.URL.Query().Get("page") == "2" {
				if failPage2 {
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
				writeText(t, w, page2)
				return
			}
			writeText(t, w, page1)
		})
		r := newRig(t, host)

		if err := r.fetchError(t); !errors.Is(err, github.ErrUnexpected) {
			t.Fatalf("first run err = %v, want ErrUnexpected", err)
		}
		failPage2 = false
		r.clock.Advance(time.Hour)
		got := r.fetch(t)

		seen := host.requests()
		if len(seen) != 4 || len(got) != 100 {
			t.Fatalf("requests = %d, jobs = %d, want 4 requests and 100 jobs", len(seen), len(got))
		}
		for _, req := range seen[2:] {
			if queryOf(t, req.query).Has("since") {
				t.Errorf("retry query %q must not carry since after failed first run", req.query)
			}
		}
	})

	t.Run("subsequent failure keeps previous since", func(t *testing.T) {
		fail := false
		body := testkit.LoadFixture(t, "issues.json")
		host := startHost(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
			if fail {
				w.Header().Set("Retry-After", "60")
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			writeText(t, w, body)
		})
		r := newRig(t, host)

		r.fetch(t)
		wantSince := testStart.Format(time.RFC3339)

		fail = true
		r.clock.Advance(time.Hour)
		if err := r.fetchError(t); !errors.Is(err, github.ErrRateLimited) {
			t.Fatalf("second run err = %v, want ErrRateLimited", err)
		}

		fail = false
		r.clock.Advance(time.Hour)
		r.fetch(t)

		seen := host.requests()
		if len(seen) != 3 {
			t.Fatalf("requests = %d, want 3", len(seen))
		}
		if got := queryOf(t, seen[2].query).Get("since"); got != wantSince {
			t.Errorf("third run since = %q, want %q", got, wantSince)
		}
	})

	t.Run("304 after good run returns no jobs and does not move since", func(t *testing.T) {
		notModified := false
		body := testkit.LoadFixture(t, "issues.json")
		host := startHost(t, func(w http.ResponseWriter, req *http.Request, _ int) {
			if notModified {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			if req.URL.Query().Has("since") {
				w.Header().Set("ETag", `"v1"`)
			}
			writeText(t, w, body)
		})
		r := newRig(t, host)

		r.fetch(t)
		wantSince := testStart.Format(time.RFC3339)

		notModified = true
		r.clock.Advance(time.Hour)
		if got := r.fetch(t); len(got) != 0 {
			t.Fatalf("304 jobs = %+v, want none", got)
		}

		notModified = false
		r.clock.Advance(time.Hour)
		if got := r.fetch(t); len(got) != 2 {
			t.Fatalf("third run jobs = %d, want 2", len(got))
		}

		seen := host.requests()
		if len(seen) != 3 {
			t.Fatalf("requests = %d, want 3", len(seen))
		}
		if got := queryOf(t, seen[2].query).Get("since"); got != wantSince {
			t.Errorf("third run since = %q, want %q unchanged by 304", got, wantSince)
		}
	})

	t.Run("If-None-Match 304 on repeated URL keeps since unchanged", func(t *testing.T) {
		body := testkit.LoadFixture(t, "issues.json")
		page1 := buildIssuesJSON(t, 1, 50, 0)
		page2 := buildIssuesJSON(t, 51, 10, 0)
		host := startHost(t, func(w http.ResponseWriter, req *http.Request, call int) {
			if call == 1 {
				w.Header().Set("ETag", `"first-page"`)
				writeText(t, w, []byte("{bad"))
				return
			}
			if call == 2 && req.Header.Get("If-None-Match") == `"first-page"` {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			if req.URL.Query().Get("page") == "2" {
				writeText(t, w, page2)
				return
			}
			if call == 3 {
				writeText(t, w, page1)
				return
			}
			writeText(t, w, body)
		})
		r := newRig(t, host)

		if err := r.fetchError(t); !errors.Is(err, github.ErrUnexpected) {
			t.Fatalf("call 1 err = %v, want ErrUnexpected", err)
		}
		r.clock.Advance(time.Hour)
		if got := r.fetch(t); len(got) != 0 {
			t.Fatalf("call 2 jobs = %+v, want none on 304", got)
		}
		r.clock.Advance(time.Hour)
		got := r.fetch(t)

		seen := host.requests()
		if len(seen) != 4 || len(got) != 60 {
			t.Fatalf("requests = %d, jobs = %d, want 4 requests and 60 jobs", len(seen), len(got))
		}
		if seen[1].ifNoneMatch != `"first-page"` {
			t.Errorf("second request If-None-Match = %q, want %q", seen[1].ifNoneMatch, `"first-page"`)
		}
		if queryOf(t, seen[2].query).Has("since") {
			t.Errorf("third request query %q must have no since after 304 on first run", seen[2].query)
		}
	})

	t.Run("304 on page 2 of first run returns page 1 jobs and sets since", func(t *testing.T) {
		page1 := buildIssuesJSON(t, 1, 50, 0)
		host := startHost(t, func(w http.ResponseWriter, req *http.Request, _ int) {
			if req.URL.Query().Get("page") == "2" {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			writeText(t, w, page1)
		})
		r := newRig(t, host)

		got := r.fetch(t)
		if len(got) != 50 {
			t.Fatalf("first run jobs = %d, want 50 from page 1", len(got))
		}
		r.clock.Advance(time.Hour)
		r.fetch(t)

		seen := host.requests()
		if len(seen) != 3 {
			t.Fatalf("requests = %d, want 3", len(seen))
		}
		if gotSince := queryOf(t, seen[2].query).Get("since"); gotSince != testStart.Format(time.RFC3339) {
			t.Errorf("second run since = %q, want %q", gotSince, testStart.Format(time.RFC3339))
		}
	})
}

func TestFetchRejectsAResponseOverTwoMiBAndDoesNotMoveSince(t *testing.T) {
	oversized := bytes.Repeat([]byte(" "), (2<<20)+1)
	failLarge := true
	page1 := buildIssuesJSON(t, 1, 50, 0)
	page2 := buildIssuesJSON(t, 51, 10, 0)
	host := startHost(t, func(w http.ResponseWriter, req *http.Request, _ int) {
		if failLarge {
			writeText(t, w, oversized)
			return
		}
		if req.URL.Query().Get("page") == "2" {
			writeText(t, w, page2)
			return
		}
		writeText(t, w, page1)
	})
	r := newRig(t, host)

	err := r.fetchError(t)
	if !errors.Is(err, etiquette.ErrBodyTooLarge) {
		t.Fatalf("err = %v, want ErrBodyTooLarge", err)
	}
	failLarge = false
	r.clock.Advance(time.Hour)
	if got := r.fetch(t); len(got) != 60 {
		t.Fatalf("jobs after oversized failure = %d, want 60 from 2 pages", len(got))
	}
	for _, req := range host.requests()[1:] {
		if queryOf(t, req.query).Has("since") {
			t.Errorf("query %q must not carry since after body-limit failure", req.query)
		}
	}
}

func TestFetchReturnsNoJobWhenNothingChanged(t *testing.T) {
	host := startHost(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
		w.WriteHeader(http.StatusNotModified)
	})

	if got := newRig(t, host).fetch(t); len(got) != 0 {
		t.Errorf("raw jobs = %+v, want none for a 304", got)
	}
}

func TestFetchReturnsNoJobForAnEmptyList(t *testing.T) {
	host := startHost(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
		writeText(t, w, []byte("[]"))
	})

	if got := newRig(t, host).fetch(t); len(got) != 0 {
		t.Errorf("raw jobs = %+v, want none", got)
	}
}

func TestFetchFailsOnABadResponseAndReturnsNoJob(t *testing.T) {
	cases := map[string]func(http.ResponseWriter, *http.Request, int){
		"empty body": func(http.ResponseWriter, *http.Request, int) {},
		"not json": func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeText(t, w, []byte("<html>oops</html>"))
		},
		"null list": func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeText(t, w, []byte("null"))
		},
		"object instead of list": func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeText(t, w, []byte(`{"message":"Not Found"}`))
		},
		"truncated json": func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeText(t, w, []byte(`[{"number":1,"html_url":"https://jobs.example/issues/1"`))
		},
		"issue without a title": answerFixture(t, "issue-without-title.json"),
		"issue without a number": func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeText(t, w, []byte(`[{"html_url":"https://jobs.example/issues/1","title":"Role","created_at":"2026-11-07T10:30:00Z"}]`))
		},
		"server error": func(w http.ResponseWriter, _ *http.Request, _ int) {
			w.WriteHeader(http.StatusInternalServerError)
		},
		"not found": func(w http.ResponseWriter, _ *http.Request, _ int) {
			w.WriteHeader(http.StatusNotFound)
		},
	}
	for name, respond := range cases {
		t.Run(name, func(t *testing.T) {
			err := newRig(t, startHost(t, respond)).fetchError(t)

			if !errors.Is(err, github.ErrUnexpected) {
				t.Errorf("error = %v, want ErrUnexpected", err)
			}
		})
	}
}

func TestFetchSeparatesARateLimitFromARefusal(t *testing.T) {
	limited := func(w http.ResponseWriter, _ *http.Request, _ int) {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.WriteHeader(http.StatusForbidden)
	}
	retryAfter := func(w http.ResponseWriter, _ *http.Request, _ int) {
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(http.StatusTooManyRequests)
	}
	refused := func(w http.ResponseWriter, _ *http.Request, _ int) {
		w.WriteHeader(http.StatusForbidden)
	}

	for name, respond := range map[string]func(http.ResponseWriter, *http.Request, int){
		"remaining 0": limited,
		"retry-after": retryAfter,
	} {
		t.Run(name, func(t *testing.T) {
			err := newRig(t, startHost(t, respond)).fetchError(t)

			if !errors.Is(err, github.ErrRateLimited) {
				t.Errorf("error = %v, want ErrRateLimited", err)
			}
		})
	}
	t.Run("plain 403", func(t *testing.T) {
		err := newRig(t, startHost(t, refused)).fetchError(t)

		if errors.Is(err, github.ErrRateLimited) {
			t.Errorf("error = %v, want a refusal that is not a rate limit", err)
		}
	})
}

func TestSourceDecodesNoAuthorAssigneesCommentsOrReactions(t *testing.T) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "source.go", nil, 0)
	if err != nil {
		t.Fatalf("parse source.go: %v", err)
	}
	forbidden := map[string]bool{
		"user":               true,
		"author":             true,
		"author_association": true,
		"assignees":          true,
		"assignee":           true,
		"comments":           true,
		"comments_url":       true,
		"reactions":          true,
	}
	allowed := map[string]bool{
		"number":       true,
		"html_url":     true,
		"title":        true,
		"labels":       true,
		"body":         true,
		"created_at":   true,
		"pull_request": true,
		"name":         true,
	}
	seenTags := map[string]bool{}
	ast.Inspect(file, func(n ast.Node) bool {
		st, ok := n.(*ast.StructType)
		if !ok {
			return true
		}
		for _, field := range st.Fields.List {
			for _, ident := range field.Names {
				if forbidden[strings.ToLower(ident.Name)] {
					t.Errorf("source.go declares forbidden field %q", ident.Name)
				}
			}
			if field.Tag == nil {
				continue
			}
			rawTag, unquoteErr := strconv.Unquote(field.Tag.Value)
			if unquoteErr != nil {
				t.Fatalf("unquote tag %s: %v", field.Tag.Value, unquoteErr)
			}
			tag := reflect.StructTag(rawTag).Get("json")
			name := tag
			if comma := strings.IndexByte(tag, ','); comma >= 0 {
				name = tag[:comma]
			}
			if name == "" || name == "-" {
				continue
			}
			if forbidden[name] || !allowed[name] {
				t.Errorf("source.go decodes unexpected json field %q", name)
			}
			seenTags[name] = true
		}
		return true
	})
	for name := range allowed {
		if !seenTags[name] {
			t.Errorf("source.go does not decode expected json field %q", name)
		}
	}
}
