package jobicy_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"vacant/internal/adapters/sources/etiquette"
	"vacant/internal/adapters/sources/jobicy"
	"vacant/internal/app"
	"vacant/internal/testkit"
)

var testStart = time.Date(2026, time.December, 19, 9, 0, 0, 0, time.UTC)

type seenRequest struct {
	path      string
	query     string
	userAgent string
	at        time.Time
}

type host struct {
	base    string
	clock   *testkit.FakeClock
	mu      sync.Mutex
	seen    []seenRequest
	respond func(w http.ResponseWriter, r *http.Request, call int)
}

func (h *host) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/robots.txt" {
		http.NotFound(w, r)
		return
	}
	h.mu.Lock()
	h.seen = append(h.seen, seenRequest{
		path:      r.URL.Path,
		query:     r.URL.RawQuery,
		userAgent: r.Header.Get("User-Agent"),
		at:        h.clock.Now(),
	})
	call := len(h.seen)
	h.mu.Unlock()
	h.respond(w, r, call)
}

func (h *host) requests() []seenRequest {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]seenRequest(nil), h.seen...)
}

func (h *host) feedRequests() []seenRequest {
	var feed []seenRequest
	for _, request := range h.requests() {
		if request.path == "/api/jobs" {
			feed = append(feed, request)
		}
	}
	return feed
}

func writeText(t *testing.T, w http.ResponseWriter, body []byte) {
	t.Helper()
	if written, err := w.Write(body); err != nil || written != len(body) {
		t.Errorf("write body: %d of %d bytes: %v", written, len(body), err)
	}
}

func statusAnswer(statuses map[string]string) string {
	var items []string
	for id, status := range statuses {
		items = append(items, fmt.Sprintf(`{"id": %s, "status": %q}`, id, status))
	}
	return `{"success": true, "jobs": [` + strings.Join(items, ",") + `]}`
}

func serveFixtureWithStatuses(t *testing.T, statuses map[string]string) func(http.ResponseWriter, *http.Request, int) {
	feed := testkit.LoadFixture(t, "jobs.json")
	return func(w http.ResponseWriter, r *http.Request, _ int) {
		if r.URL.Path == "/api/jobs/status" {
			writeText(t, w, []byte(statusAnswer(statuses)))
			return
		}
		writeText(t, w, feed)
	}
}

type rig struct {
	source *jobicy.Source
	host   *host
	clock  *testkit.FakeClock
	sleeps []time.Duration
}

func newRig(t *testing.T, respond func(http.ResponseWriter, *http.Request, int)) *rig {
	t.Helper()
	r := &rig{clock: testkit.NewFakeClock(testStart)}
	r.host = &host{clock: r.clock, respond: respond}
	r.host.base = testkit.NewServer(t, r.host).URL
	sleep := func(_ context.Context, d time.Duration) error {
		r.sleeps = append(r.sleeps, d)
		r.clock.Advance(d)
		return nil
	}
	client := etiquette.NewClient(etiquette.DefaultClientConfig("1.2.3"), r.clock, sleep)
	source, err := jobicy.NewSource(client, jobicy.Config{BaseURL: r.host.base, Clock: r.clock})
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
	return fmt.Errorf("fetch: %w", err)
}

func TestSourceNameIsJobicy(t *testing.T) {
	r := newRig(t, serveFixtureWithStatuses(t, nil))

	if got := r.source.Name(); got != "jobicy" {
		t.Fatalf("name = %q, want jobicy", got)
	}
}

func TestNewSourceRejectsAnIncompleteConfig(t *testing.T) {
	client := etiquette.NewClient(etiquette.DefaultClientConfig(""), testkit.NewFakeClock(testStart), nil)
	clock := testkit.NewFakeClock(testStart)

	for name, cfg := range map[string]jobicy.Config{
		"no base URL": {Clock: clock},
		"no clock":    {BaseURL: "https://jobs.example"},
	} {
		source, err := jobicy.NewSource(client, cfg)
		if !errors.Is(err, jobicy.ErrInvalidConfig) || source != nil {
			t.Errorf("%s: source = %v, err = %v, want no source and ErrInvalidConfig", name, source, err)
		}
	}
}

func TestFetchReturnsTheThreeJobsOfTheFixtureWithTheFieldsOfTheADR(t *testing.T) {
	r := newRig(t, serveFixtureWithStatuses(t, nil))

	jobs := r.fetch(t)

	if len(jobs) != 3 {
		t.Fatalf("jobs = %d, want 3", len(jobs))
	}
	first := jobs[0]
	want := app.RawJob{
		SourceName:     "jobicy",
		SourceURL:      "https://jobs.example/jobs/900001-backend-engineer",
		Title:          "Backend Engineer",
		Company:        "Example Company One",
		Body:           first.Body,
		PublishedAt:    time.Date(2026, time.December, 18, 10, 30, 0, 0, time.UTC),
		Location:       "Anywhere",
		WorkModel:      "remote",
		Level:          "Senior",
		Type:           "Full-Time",
		Category:       "Software Engineering",
		ApplyLink:      "https://jobs.example/jobs/900001-backend-engineer",
		SalaryMin:      "60000",
		SalaryMax:      "90000",
		SalaryCurrency: "USD",
		SalaryPeriod:   "year",
	}
	if !reflect.DeepEqual(first, want) {
		t.Fatalf("first job = %+v, want %+v", first, want)
	}
}

func TestFetchKeepsALongExcerptWhole(t *testing.T) {
	r := newRig(t, serveFixtureWithStatuses(t, nil))

	jobs := r.fetch(t)

	const start = "alpha bravo charlie delta echo foxtrot golf hotel india juliet kilo lima mike november oscar papa quebec"
	const alphabet = start + " romeo sierra tango uniform victor whiskey xray yankee zulu "
	if want := strings.Repeat(alphabet, 3) + start; jobs[0].Body != want {
		t.Errorf("long excerpt = %q, want %q", jobs[0].Body, want)
	}
	if jobs[1].Body != "Short summary." {
		t.Errorf("short excerpt = %q, want it unchanged", jobs[1].Body)
	}
}

func TestFetchJoinsTheListsOfTypeAndCategory(t *testing.T) {
	r := newRig(t, serveFixtureWithStatuses(t, nil))

	second := r.fetch(t)[1]

	if second.Type != "Contract, Part-Time" || second.Category != "DevOps & Infrastructure, Software Engineering" {
		t.Fatalf("type = %q, category = %q, want the values joined", second.Type, second.Category)
	}
}

func TestFetchMapsKnownSalaryPeriodsAndClearsUnknown(t *testing.T) {
	r := newRig(t, serveFixtureWithStatuses(t, nil))

	jobs := r.fetch(t)

	second := jobs[1]
	if second.SalaryMin != "25" || second.SalaryMax != "40" || second.SalaryCurrency != "" || second.SalaryPeriod != "" {
		t.Errorf("second salary = %q-%q %q %q, want 25-40, no currency, empty period",
			second.SalaryMin, second.SalaryMax, second.SalaryCurrency, second.SalaryPeriod)
	}
	third := jobs[2]
	if third.SalaryMin != "" || third.SalaryMax != "" || third.SalaryCurrency != "" || third.SalaryPeriod != "" {
		t.Errorf("third salary = %+v, want every salary field empty", third)
	}

	cases := map[string]string{
		"yearly":  "year",
		"monthly": "month",
		"hourly":  "hour",
		"weekly":  "",
	}
	for apiPeriod, want := range cases {
		t.Run(apiPeriod, func(t *testing.T) {
			feed := fmt.Sprintf(`{"jobs":[{"id":1,"url":"https://jobs.example/1","jobTitle":"Go Dev","pubDate":"2026-12-18T10:00:00+00:00","salaryMin":10,"salaryMax":20,"salaryCurrency":"USD","salaryPeriod":%q}]}`, apiPeriod)
			r := newRig(t, func(w http.ResponseWriter, req *http.Request, _ int) {
				if req.URL.Path == "/api/jobs/status" {
					writeText(t, w, []byte(`{"jobs":[]}`))
					return
				}
				writeText(t, w, []byte(feed))
			})
			got := r.fetch(t)[0]
			if got.WorkModel != "remote" || got.SalaryPeriod != want {
				t.Fatalf("job = %+v, want WorkModel=remote and SalaryPeriod=%q", got, want)
			}
		})
	}
}

func TestFetchCarriesJobGeoUnchanged(t *testing.T) {
	r := newRig(t, serveFixtureWithStatuses(t, nil))

	jobs := r.fetch(t)

	got := []string{jobs[0].Location, jobs[1].Location, jobs[2].Location}
	want := []string{"Anywhere", "LATAM", "Brazil, Mexico, Argentina"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("locations = %v, want %v", got, want)
	}
}

func TestEveryURLIsTheJobicyPageAndTheApplyLink(t *testing.T) {
	r := newRig(t, serveFixtureWithStatuses(t, nil))

	for _, job := range r.fetch(t) {
		if job.SourceURL == "" || job.ApplyLink != job.SourceURL || job.SourceName != "jobicy" {
			t.Errorf("job %q: source URL %q, apply link %q, source %q", job.Title, job.SourceURL, job.ApplyLink, job.SourceName)
		}
	}
}

func TestFetchAsksForTheLatamFeedWithTheIdentifyingUserAgent(t *testing.T) {
	r := newRig(t, serveFixtureWithStatuses(t, nil))

	r.fetch(t)

	feed := r.host.feedRequests()
	if len(feed) != 1 || feed[0].query != "count=100&geo=latam" {
		t.Fatalf("feed requests = %+v, want one with count=100&geo=latam", feed)
	}
	if !strings.HasPrefix(feed[0].userAgent, "Vacant/1.2.3") {
		t.Errorf("user agent = %q, want the identifying one", feed[0].userAgent)
	}
}

func pagedFeed(t *testing.T, pages int) func(http.ResponseWriter, *http.Request, int) {
	return func(w http.ResponseWriter, r *http.Request, _ int) {
		if r.URL.Path == "/api/jobs/status" {
			writeText(t, w, []byte(statusAnswer(nil)))
			return
		}
		cursor := r.URL.Query().Get("cursor")
		page := 0
		if cursor != "" {
			number, err := strconv.Atoi(strings.TrimPrefix(cursor, "page-"))
			if err != nil {
				t.Errorf("cursor = %q, want page-N", cursor)
			}
			page = number
		}
		next := "null"
		if page+1 < pages {
			next = fmt.Sprintf("%q", fmt.Sprintf("page-%d", page+1))
		}
		body := fmt.Sprintf(`{"nextCursor": %s, "jobs": [{"id": %d, "url": "https://jobs.example/jobs/%d",`+
			`"jobTitle": "Job %d", "companyName": "Company", "jobGeo": "LATAM", "jobExcerpt": "x",`+
			`"pubDate": "2026-12-18T10:00:00+00:00"}]}`, next, 700+page, 700+page, page)
		writeText(t, w, []byte(body))
	}
}

func TestFetchFollowsTheCursorUntilItIsNull(t *testing.T) {
	r := newRig(t, pagedFeed(t, 2))

	jobs := r.fetch(t)

	feed := r.host.feedRequests()
	if len(jobs) != 2 || len(feed) != 2 {
		t.Fatalf("jobs = %d, feed requests = %d, want 2 and 2", len(jobs), len(feed))
	}
	if feed[1].query != "count=100&geo=latam&cursor=page-1" {
		t.Errorf("second query = %q, want the cursor appended", feed[1].query)
	}
}

func TestFetchStopsAtThreeFeedRequestsAndNeverGoesFasterThanOnePerFiveSeconds(t *testing.T) {
	r := newRig(t, pagedFeed(t, 10))

	jobs := r.fetch(t)

	feed := r.host.feedRequests()
	if len(jobs) != 3 || len(feed) != 3 {
		t.Fatalf("jobs = %d, feed requests = %d, want 3 and 3", len(jobs), len(feed))
	}
	all := r.host.requests()
	for i := 1; i < len(all); i++ {
		if gap := all[i].at.Sub(all[i-1].at); gap < 5*time.Second {
			t.Errorf("requests %d and %d are %s apart, want at least 5s", i-1, i, gap)
		}
	}
}

func TestFetchBlocksEveryRequestUntilTheTimeOfRetryAfter(t *testing.T) {
	limited := true
	r := newRig(t, func(w http.ResponseWriter, req *http.Request, call int) {
		if limited {
			w.Header().Set("Retry-After", "120")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		serveFixtureWithStatuses(t, nil)(w, req, call)
	})

	err := r.fetchError(t)
	if !errors.Is(err, jobicy.ErrRateLimited) {
		t.Fatalf("err = %v, want ErrRateLimited", err)
	}
	r.clock.Advance(119 * time.Second)
	if err := r.fetchError(t); !errors.Is(err, jobicy.ErrRateLimited) {
		t.Fatalf("err before the time stated = %v, want ErrRateLimited", err)
	}
	if got := len(r.host.requests()); got != 1 {
		t.Fatalf("requests = %d before the time stated, want only the first", got)
	}
	r.clock.Advance(2 * time.Second)
	limited = false
	if jobs := r.fetch(t); len(jobs) != 3 {
		t.Errorf("jobs after the wait = %d, want 3", len(jobs))
	}
}

func TestFetchReadsRetryAfterGivenAsAnHTTPDate(t *testing.T) {
	r := newRig(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
		w.Header().Set("Retry-After", testStart.Add(time.Minute).Format(http.TimeFormat))
		w.WriteHeader(http.StatusTooManyRequests)
	})

	first := r.fetchError(t)
	r.clock.Advance(30 * time.Second)
	second := r.fetchError(t)

	if !errors.Is(first, jobicy.ErrRateLimited) || !errors.Is(second, jobicy.ErrRateLimited) {
		t.Fatalf("errors = %v and %v, want ErrRateLimited twice", first, second)
	}
	if got := len(r.host.requests()); got != 1 {
		t.Fatalf("requests = %d, want 1: the date was not obeyed", got)
	}
}

func (h *host) statusRequests() []seenRequest {
	var status []seenRequest
	for _, request := range h.requests() {
		if request.path == "/api/jobs/status" {
			status = append(status, request)
		}
	}
	return status
}

func (r *rig) closedURLs(t *testing.T, urls ...string) []string {
	t.Helper()
	closed, err := r.source.ClosedURLs(context.Background(), urls)
	if err != nil {
		t.Fatalf("closed URLs: %v", err)
	}
	return closed
}

func TestClosedURLsReturnsOnlyTheStoredJobsWithAnExplicitClosedStatus(t *testing.T) {
	r := newRig(t, serveFixtureWithStatuses(t, map[string]string{"11": "active", "12": "closed", "13": "unknown"}))

	closed := r.closedURLs(t,
		"https://jobs.example/jobs/11-a", "https://jobs.example/jobs/12-34-b", "https://jobs.example/jobs/13")

	if !slices.Equal(closed, []string{"https://jobs.example/jobs/12-34-b"}) {
		t.Fatalf("closed = %v, want only the job 12", closed)
	}
	requests := r.host.requests()
	if len(requests) != 1 || requests[0].path != "/api/jobs/status" || requests[0].query != "ids=11,12,13" {
		t.Fatalf("requests = %+v, want one status request with the three ids", requests)
	}
}

func TestClosedURLsAsksAboutAtMostAHundredJobsInOneRequest(t *testing.T) {
	r := newRig(t, serveFixtureWithStatuses(t, map[string]string{"1": "closed", "101": "closed"}))
	urls := make([]string, 101)
	for i := range urls {
		urls[i] = fmt.Sprintf("https://jobs.example/jobs/%d-job", i+1)
	}

	closed := r.closedURLs(t, urls...)

	if !slices.Equal(closed, []string{urls[0], urls[100]}) {
		t.Fatalf("closed = %v, want the first and the last job", closed)
	}
	status := r.host.statusRequests()
	if len(status) != 2 || strings.Count(status[0].query, ",") != 99 || status[1].query != "ids=101" {
		t.Fatalf("status requests = %+v, want 100 ids and then 1", status)
	}
}

func TestClosedURLsAsksNothingAboutAURLWithoutAnID(t *testing.T) {
	r := newRig(t, serveFixtureWithStatuses(t, nil))

	closed := r.closedURLs(t, "https://jobs.example/jobs/no-id", "https://jobs.example/jobs/0-zero", "https://jobs.example/%zz")

	if len(closed) != 0 || len(r.host.requests()) != 0 {
		t.Fatalf("closed = %v, requests = %+v; want none", closed, r.host.requests())
	}
}

func TestClosedURLsHearsTheSameAnswerAgainWhenTheHostSupportsConditionalRequests(t *testing.T) {
	r := newRig(t, func(w http.ResponseWriter, req *http.Request, _ int) {
		if req.Header.Get("If-Modified-Since") != "" {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Last-Modified", testStart.Format(http.TimeFormat))
		writeText(t, w, []byte(statusAnswer(map[string]string{"11": "closed"})))
	})

	first := r.closedURLs(t, "https://jobs.example/jobs/11-a")
	second := r.closedURLs(t, "https://jobs.example/jobs/11-a")

	if len(first) != 1 || len(second) != 1 {
		t.Fatalf("closed = %v and then %v, want the job both times", first, second)
	}
}

func TestClosedURLsFailsWhenTheStatusRequestIsLimited(t *testing.T) {
	r := newRig(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
		w.WriteHeader(http.StatusTooManyRequests)
	})

	closed, err := r.source.ClosedURLs(context.Background(), []string{"https://jobs.example/jobs/11-a"})

	if !errors.Is(err, jobicy.ErrRateLimited) || closed != nil {
		t.Fatalf("closed = %v, err = %v; want none and ErrRateLimited", closed, err)
	}
}

func TestFetchMarksOnlyAnExplicitClosedStatus(t *testing.T) {
	r := newRig(t, serveFixtureWithStatuses(t, map[string]string{
		"900001": "active", "900002": "closed", "900003": "unknown",
	}))

	jobs := r.fetch(t)

	got := []bool{jobs[0].Closed, jobs[1].Closed, jobs[2].Closed}
	if got[0] || !got[1] || got[2] {
		t.Fatalf("closed = %v, want only the second job", got)
	}
	status := r.host.statusRequests()
	if len(status) != 1 || status[0].query != "ids=900001%2C900002%2C900003" && status[0].query != "ids=900001,900002,900003" {
		t.Fatalf("status requests = %+v, want one with the three ids", status)
	}
}

func TestFetchLeavesEveryJobOpenWhenTheStatusAnswerOmitsIt(t *testing.T) {
	r := newRig(t, serveFixtureWithStatuses(t, map[string]string{}))

	for _, job := range r.fetch(t) {
		if job.Closed {
			t.Errorf("job %q is closed without a status answer", job.Title)
		}
	}
}

func TestFetchFailsWhenTheStatusAnswerIsMalformed(t *testing.T) {
	feed := testkit.LoadFixture(t, "jobs.json")
	r := newRig(t, func(w http.ResponseWriter, req *http.Request, _ int) {
		if req.URL.Path == "/api/jobs/status" {
			writeText(t, w, []byte(`{"jobs": "none"}`))
			return
		}
		writeText(t, w, feed)
	})

	err := r.fetchError(t)

	if !errors.Is(err, jobicy.ErrUnexpected) {
		t.Fatalf("err = %v, want ErrUnexpected", err)
	}
}

func TestTheSourceDeclaresThatItsJobsAreGoneByStatusAndTheActionIsClose(t *testing.T) {
	r := newRig(t, serveFixtureWithStatuses(t, nil))

	declaration := r.source.Gone()

	if declaration.Mode != app.GoneByStatus || declaration.Action != app.GoneActionClose {
		t.Fatalf("declaration = %+v, want by status and close", declaration)
	}
}

func TestFetchFailsOnABadAnswerAndReturnsNoJob(t *testing.T) {
	cases := map[string]string{
		"empty body":          ``,
		"not json":            `<html>maintenance</html>`,
		"no jobs list":        `{"nextCursor": null}`,
		"jobs not a list":     `{"jobs": {}}`,
		"job without a URL":   `{"jobs": [{"id": 1, "jobTitle": "A", "pubDate": "2026-12-18T10:00:00+00:00"}]}`,
		"job without a title": `{"jobs": [{"id": 1, "url": "https://jobs.example/jobs/1-a", "pubDate": "2026-12-18T10:00:00+00:00"}]}`,
		"job without an id":   `{"jobs": [{"url": "https://jobs.example/jobs/1-a", "jobTitle": "A", "pubDate": "2026-12-18T10:00:00+00:00"}]}`,
		"bad date":            `{"jobs": [{"id": 1, "url": "https://jobs.example/jobs/1-a", "jobTitle": "A", "pubDate": "yesterday"}]}`,
		"one bad job of two": `{"jobs": [{"id": 1, "url": "https://jobs.example/jobs/1-a", "jobTitle": "A", "pubDate": "2026-12-18T10:00:00+00:00"},` +
			`{"id": 2, "url": "", "jobTitle": "B", "pubDate": "2026-12-18T10:00:00+00:00"}]}`,
		"URL without the id": `{"jobs": [{"id": 1, "url": "https://jobs.example/jobs/a", "jobTitle": "A", "pubDate": "2026-12-18T10:00:00+00:00"}]}`,
		"URL of another id":  `{"jobs": [{"id": 1, "url": "https://jobs.example/jobs/2-a", "jobTitle": "A", "pubDate": "2026-12-18T10:00:00+00:00"}]}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, func(w http.ResponseWriter, _ *http.Request, _ int) { writeText(t, w, []byte(body)) })

			err := r.fetchError(t)

			if !errors.Is(err, jobicy.ErrUnexpected) {
				t.Errorf("err = %v, want ErrUnexpected", err)
			}
		})
	}
}

func TestFetchSeparatesAServerErrorFromARateLimit(t *testing.T) {
	r := newRig(t, func(w http.ResponseWriter, _ *http.Request, _ int) { w.WriteHeader(http.StatusInternalServerError) })

	err := r.fetchError(t)

	if !errors.Is(err, jobicy.ErrUnexpected) || errors.Is(err, jobicy.ErrRateLimited) {
		t.Fatalf("err = %v, want ErrUnexpected only", err)
	}
}

func TestFetchReturnsNoJobWhenNothingChanged(t *testing.T) {
	r := newRig(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
		w.WriteHeader(http.StatusNotModified)
	})

	jobs, err := r.source.Fetch(context.Background())

	if err != nil || jobs != nil {
		t.Fatalf("jobs = %+v, err = %v, want neither", jobs, err)
	}
}

func TestFetchReturnsNoJobForAnEmptyFeed(t *testing.T) {
	r := newRig(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
		writeText(t, w, []byte(`{"jobs": [], "nextCursor": null}`))
	})

	jobs := r.fetch(t)

	if len(jobs) != 0 {
		t.Fatalf("jobs = %+v, want none", jobs)
	}
	if got := len(r.host.requests()); got != 1 {
		t.Errorf("requests = %d, want no status request for no job", got)
	}
}
