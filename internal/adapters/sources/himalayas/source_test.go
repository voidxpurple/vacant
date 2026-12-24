package himalayas_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"vacant/internal/adapters/sources/etiquette"
	"vacant/internal/adapters/sources/himalayas"
	"vacant/internal/app"
	"vacant/internal/testkit"
)

var testStart = time.Date(2026, time.December, 19, 9, 0, 0, 0, time.UTC)

type seenRequest struct {
	path          string
	query         string
	userAgent     string
	modifiedSince string
	at            time.Time
}

type host struct {
	t       *testing.T
	robots  []byte
	base    string
	clock   *testkit.FakeClock
	mu      sync.Mutex
	seen    []seenRequest
	respond func(w http.ResponseWriter, r *http.Request, call int)
}

func (h *host) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/robots.txt" {
		writeText(h.t, w, h.robots)
		return
	}
	h.mu.Lock()
	h.seen = append(h.seen, seenRequest{
		path:          r.URL.Path,
		query:         r.URL.RawQuery,
		userAgent:     r.Header.Get("User-Agent"),
		modifiedSince: r.Header.Get("If-Modified-Since"),
		at:            h.clock.Now(),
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

func writeText(t *testing.T, w http.ResponseWriter, body []byte) {
	t.Helper()
	if written, err := w.Write(body); err != nil || written != len(body) {
		t.Errorf("write body: %d of %d bytes: %v", written, len(body), err)
	}
}

func serve(t *testing.T, body []byte) func(http.ResponseWriter, *http.Request, int) {
	return func(w http.ResponseWriter, _ *http.Request, _ int) { writeText(t, w, body) }
}

func serveFixture(t *testing.T) func(http.ResponseWriter, *http.Request, int) {
	return serve(t, testkit.LoadFixture(t, "jobs.json"))
}

const emptyPage = `{"updatedAt": 1, "offset": 0, "limit": 20, "totalCount": 0, "jobs": []}`

type rig struct {
	source *himalayas.Source
	host   *host
	clock  *testkit.FakeClock
}

func newRig(t *testing.T, respond func(http.ResponseWriter, *http.Request, int)) *rig {
	t.Helper()
	r := &rig{clock: testkit.NewFakeClock(testStart)}
	r.host = &host{t: t, robots: testkit.LoadFixture(t, "robots.txt"), clock: r.clock, respond: respond}
	r.host.base = testkit.NewServer(t, r.host).URL
	sleep := func(_ context.Context, d time.Duration) error {
		r.clock.Advance(d)
		return nil
	}
	client := etiquette.NewClient(etiquette.DefaultClientConfig("1.2.3"), r.clock, sleep)
	source, err := himalayas.NewSource(client, himalayas.Config{BaseURL: r.host.base, Clock: r.clock})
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

func oneJob(fields string) string {
	return `{"jobs": [{"title": "A", "excerpt": "x", "companyName": "C", "employmentType": "Full Time",` +
		`"seniority": [], "locationRestrictions": [], "pubDate": 1797589800, "expiryDate": 1800230400,` +
		`"applicationLink": "https://jobs.example/apply/a", "guid": "https://jobs.example/jobs/a"` + fields + `}]}`
}

func TestSourceNameIsHimalayas(t *testing.T) {
	r := newRig(t, serveFixture(t))

	if got := r.source.Name(); got != "himalayas" {
		t.Fatalf("name = %q, want himalayas", got)
	}
}

func TestNewSourceRejectsAnIncompleteConfig(t *testing.T) {
	client := etiquette.NewClient(etiquette.DefaultClientConfig(""), testkit.NewFakeClock(testStart), nil)
	clock := testkit.NewFakeClock(testStart)

	for name, cfg := range map[string]himalayas.Config{
		"no base URL": {Clock: clock},
		"no clock":    {BaseURL: "https://jobs.example"},
	} {
		source, err := himalayas.NewSource(client, cfg)
		if !errors.Is(err, himalayas.ErrInvalidConfig) || source != nil {
			t.Errorf("%s: source = %v, err = %v, want no source and ErrInvalidConfig", name, source, err)
		}
	}
}

func TestFetchReturnsTheThreeJobsOfTheFixtureWithTheFieldsOfTheADR(t *testing.T) {
	r := newRig(t, serveFixture(t))

	jobs := r.fetch(t)

	if len(jobs) != 3 {
		t.Fatalf("jobs = %d, want 3", len(jobs))
	}
	want := app.RawJob{
		SourceName:     "himalayas",
		SourceURL:      "https://jobs.example/companies/example-company-one/jobs/backend-engineer",
		Title:          "Backend Engineer",
		Company:        "Example Company One",
		Body:           jobs[0].Body,
		PublishedAt:    time.Date(2026, time.December, 18, 10, 30, 0, 0, time.UTC),
		Location:       "Brazil, Argentina",
		WorkModel:      "remote",
		Level:          "Senior, Manager",
		Type:           "Full Time",
		ApplyLink:      "https://jobs.example/apply/backend-engineer?utm_source=api",
		SalaryMin:      "60000",
		SalaryMax:      "90000",
		SalaryCurrency: "USD",
		SalaryPeriod:   "year",
		ExpiresAt:      time.Date(2027, time.January, 18, 0, 0, 0, 0, time.UTC),
	}
	if !reflect.DeepEqual(jobs[0], want) {
		t.Fatalf("first job = %+v, want %+v", jobs[0], want)
	}
	for i, job := range jobs {
		if job.WorkModel != "remote" {
			t.Errorf("job %d work model = %q, want remote", i, job.WorkModel)
		}
	}
}

func TestFetchKeepsALongExcerptWhole(t *testing.T) {
	r := newRig(t, serveFixture(t))

	jobs := r.fetch(t)

	const start = "alpha bravo charlie delta echo foxtrot golf hotel india juliet kilo lima mike november oscar papa quebec"
	const alphabet = start + " romeo sierra tango uniform victor whiskey xray yankee zulu "
	if want := strings.Repeat(alphabet, 3) + start; jobs[0].Body != want {
		t.Errorf("long excerpt = %q, want %q", jobs[0].Body, want)
	}
	if jobs[1].Body != "short excerpt" {
		t.Errorf("short excerpt = %q, want it unchanged", jobs[1].Body)
	}
}

func TestFetchCarriesNoSalaryWhenTheAnswerHasNoFigure(t *testing.T) {
	r := newRig(t, serveFixture(t))

	third := r.fetch(t)[2]

	if third.SalaryMin != "" || third.SalaryMax != "" || third.SalaryCurrency != "" || third.SalaryPeriod != "" {
		t.Fatalf("salary = %+v, want none: the currency of a job without a figure is not a salary", third)
	}
}

func TestFetchMapsHourlyMonthlyAndAnnualAndPassesOtherPeriodsAsTheyAre(t *testing.T) {
	cases := map[string]string{
		"hourly":      "hour",
		"monthly":     "month",
		"annual":      "year",
		"weekly":      "weekly",
		"fortnightly": "fortnightly",
	}
	for period, want := range cases {
		t.Run(period, func(t *testing.T) {
			body := oneJob(`, "minSalary": 10, "maxSalary": 20, "currency": "USD", "salaryPeriod": "` + period + `"`)
			r := newRig(t, serve(t, []byte(body)))

			job := r.fetch(t)[0]

			if job.SalaryPeriod != want || job.SalaryMin != "10" || job.SalaryMax != "20" || job.SalaryCurrency != "USD" {
				t.Fatalf("salary = %+v, want period %s with the figures unchanged", job, want)
			}
		})
	}
}

func TestEveryJobNamesHimalayasAsTheSourceAndKeepsTheApplicationLinkUnchanged(t *testing.T) {
	r := newRig(t, serveFixture(t))

	for _, job := range r.fetch(t) {
		if job.SourceName != "himalayas" || !strings.HasPrefix(job.SourceURL, "https://jobs.example/companies/") {
			t.Errorf("source = %q %q, want himalayas and the job page", job.SourceName, job.SourceURL)
		}
		if !strings.HasSuffix(job.ApplyLink, "?utm_source=api") || !strings.HasPrefix(job.ApplyLink, "https://jobs.example/apply/") {
			t.Errorf("apply link = %q, want the applicationLink unchanged", job.ApplyLink)
		}
	}
}

func TestFetchReadsTheBrowseFeedWithTheIdentifyingUserAgent(t *testing.T) {
	r := newRig(t, serveFixture(t))

	r.fetch(t)

	seen := r.host.requests()
	if len(seen) != 1 || seen[0].path != "/jobs/api" || seen[0].query != "" {
		t.Fatalf("requests = %+v, want only the browse feed with no parameter", seen)
	}
	if !strings.HasPrefix(seen[0].userAgent, "Vacant/1.2.3") {
		t.Errorf("user agent = %q, want the identifying one", seen[0].userAgent)
	}
}

func cursorTo(page int) string {
	return fmt.Sprintf("p/%d&page=", page)
}

func cursorFeed(t *testing.T, pages int) func(http.ResponseWriter, *http.Request, int) {
	pageOf := map[string]int{"": 1}
	for page := 2; page <= pages; page++ {
		pageOf[cursorTo(page)] = page
	}
	return func(w http.ResponseWriter, r *http.Request, _ int) {
		cursor := r.URL.Query().Get("cursor")
		page, known := pageOf[cursor]
		if !known {
			t.Errorf("cursor = %q, want one that the feed gave", cursor)
		}
		next := ""
		if page < pages {
			next = `"nextCursor": "` + cursorTo(page+1) + `", `
		}
		w.Header().Set("Last-Modified", testStart.Format(http.TimeFormat))
		body := fmt.Sprintf(`{%s"jobs": [{"title": "Job %d", "excerpt": "x", "companyName": "C", "employmentType": "Full Time",`+
			`"seniority": [], "locationRestrictions": [], "pubDate": 1797589800, "expiryDate": 1800230400,`+
			`"applicationLink": "https://jobs.example/apply/%d", "guid": "https://jobs.example/jobs/%d"}]}`, next, page, page, page)
		writeText(t, w, []byte(body))
	}
}

func TestFetchFollowsTheCursorUntilAPageThatGivesNone(t *testing.T) {
	r := newRig(t, cursorFeed(t, 3))

	jobs := r.fetch(t)

	if seen := r.host.requests(); len(jobs) != 3 || len(seen) != 3 {
		t.Fatalf("jobs = %d, requests = %d, want 3 and 3", len(jobs), len(seen))
	}
}

func TestFetchFollowsTheCursorOfAPageWithNoJobOpenToBrazil(t *testing.T) {
	walk := cursorFeed(t, 2)
	r := newRig(t, func(w http.ResponseWriter, req *http.Request, call int) {
		if call == 1 {
			writeText(t, w, []byte(`{"nextCursor": "`+cursorTo(2)+`", "jobs": [`+jobIn(`"Peru"`)+`]}`))
			return
		}
		walk(w, req, call)
	})

	if jobs := r.fetch(t); len(jobs) != 1 {
		t.Fatalf("jobs = %d, want the one of the second page", len(jobs))
	}
}

func jobIn(restrictions string) string {
	return `{"title": "A", "guid": "https://jobs.example/a", "applicationLink": "https://jobs.example/apply/a",` +
		`"pubDate": 1797589800, "locationRestrictions": [` + restrictions + `]}`
}

func TestFetchKeepsOnlyTheJobsOpenToBrazil(t *testing.T) {
	cases := map[string]struct {
		restrictions string
		want         int
	}{
		"no restriction":                 {restrictions: ``, want: 1},
		"Brazil":                         {restrictions: `"Brazil"`, want: 1},
		"Brazil among others":            {restrictions: `"Antigua and Barbuda", "Brazil", "Peru"`, want: 1},
		"worldwide":                      {restrictions: `"Worldwide"`, want: 1},
		"another country":                {restrictions: `"United States"`, want: 0},
		"many other countries":           {restrictions: `"Argentina", "Peru"`, want: 0},
		"a country the bot cannot place": {restrictions: `"Antigua and Barbuda"`, want: 0},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, serve(t, []byte(`{"jobs": [`+jobIn(c.restrictions)+`]}`)))

			if jobs := r.fetch(t); len(jobs) != c.want {
				t.Fatalf("jobs = %+v, want %d", jobs, c.want)
			}
		})
	}
}

func TestFetchAsksOnlyForWhatChangedAfterACompleteWalk(t *testing.T) {
	walk := cursorFeed(t, 2)
	r := newRig(t, func(w http.ResponseWriter, req *http.Request, call int) {
		if req.Header.Get("If-Modified-Since") != "" {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		walk(w, req, call)
	})
	r.fetch(t)

	jobs := r.fetch(t)

	if seen := r.host.requests(); len(jobs) != 0 || len(seen) != 3 {
		t.Fatalf("jobs = %d, requests = %d, want none and one request more for the unchanged feed", len(jobs), len(seen))
	}
}

func TestFetchReadsTheWholeFeedAgainAfterAWalkThatFailed(t *testing.T) {
	walk := cursorFeed(t, 2)
	r := newRig(t, func(w http.ResponseWriter, req *http.Request, call int) {
		if call == 2 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		walk(w, req, call)
	})
	if err := r.fetchError(t); !errors.Is(err, himalayas.ErrUnexpected) {
		t.Fatalf("err = %v, want ErrUnexpected", err)
	}

	jobs := r.fetch(t)

	if len(jobs) != 2 {
		t.Errorf("jobs = %d, want the 2 of the feed", len(jobs))
	}
	for i, request := range r.host.requests() {
		if request.modifiedSince != "" {
			t.Errorf("request %d asks for changes since %s, want the full page", i, request.modifiedSince)
		}
	}
}

func TestFetchStopsAtThirtyRequestsAndNeverGoesFasterThanOnePerFiveSeconds(t *testing.T) {
	r := newRig(t, cursorFeed(t, 40))

	jobs := r.fetch(t)

	seen := r.host.requests()
	if len(jobs) != 30 || len(seen) != 30 {
		t.Fatalf("jobs = %d, requests = %d, want 30 and 30", len(jobs), len(seen))
	}
	for i := 1; i < len(seen); i++ {
		if gap := seen[i].at.Sub(seen[i-1].at); gap < 5*time.Second {
			t.Errorf("requests %d and %d are %s apart, want at least 5s", i-1, i, gap)
		}
	}
}

func TestFetchKeepsOneJobWhenAGuidComesTwice(t *testing.T) {
	r := newRig(t, serve(t, []byte(`{"jobs": [`+jobIn(``)+`, `+jobIn(``)+`]}`)))

	jobs := r.fetch(t)

	if len(jobs) != 1 {
		t.Fatalf("jobs = %d, want the repeated guid kept once", len(jobs))
	}
}

func TestFetchBlocksEveryRequestUntilTheTimeOfRetryAfter(t *testing.T) {
	limited := true
	fixture := serveFixture(t)
	r := newRig(t, func(w http.ResponseWriter, req *http.Request, call int) {
		if limited {
			w.Header().Set("Retry-After", "120")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		fixture(w, req, call)
	})

	err := r.fetchError(t)
	if !errors.Is(err, himalayas.ErrRateLimited) {
		t.Fatalf("err = %v, want ErrRateLimited", err)
	}
	r.clock.Advance(119 * time.Second)
	if err := r.fetchError(t); !errors.Is(err, himalayas.ErrRateLimited) {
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

	if !errors.Is(first, himalayas.ErrRateLimited) || !errors.Is(second, himalayas.ErrRateLimited) {
		t.Fatalf("errors = %v and %v, want ErrRateLimited twice", first, second)
	}
	if got := len(r.host.requests()); got != 1 {
		t.Fatalf("requests = %d, want 1: the date was not obeyed", got)
	}
}

func TestFetchMarksAsClosedOnlyTheJobWhoseExpiryDateHasPassed(t *testing.T) {
	r := newRig(t, serveFixture(t))

	jobs := r.fetch(t)

	if jobs[0].Closed || jobs[1].Closed || !jobs[2].Closed {
		t.Fatalf("closed = %v %v %v, want false false true", jobs[0].Closed, jobs[1].Closed, jobs[2].Closed)
	}
}

func TestTheSourceDeclaresThatItsApplyLinkIsKept(t *testing.T) {
	r := newRig(t, serveFixture(t))

	var declarer app.ApplyLinkDeclarer = r.source

	if !declarer.KeepsApplyLink() {
		t.Fatal("the source does not keep its apply link")
	}
}

func TestAJobWithoutAnExpiryDateCarriesNone(t *testing.T) {
	body := `{"jobs": [{"title": "A", "guid": "https://jobs.example/a",` +
		`"applicationLink": "https://jobs.example/apply/a", "pubDate": 1797589800}]}`
	r := newRig(t, serve(t, []byte(body)))

	job := r.fetch(t)[0]

	if !job.ExpiresAt.IsZero() || job.Closed {
		t.Fatalf("expiry = %v, closed = %v, want none and open", job.ExpiresAt, job.Closed)
	}
}

func TestTheSourceDeclaresThatItsJobsAreGoneByStatusAndTheActionIsDelete(t *testing.T) {
	r := newRig(t, serveFixture(t))

	got := r.source.Gone()

	if got != (app.GoneDeclaration{Mode: app.GoneByStatus, Action: app.GoneActionDelete}) {
		t.Fatalf("declaration = %+v, want gone by status and delete", got)
	}
}

func TestFetchFailsOnABadAnswerAndReturnsNoJob(t *testing.T) {
	cases := map[string]string{
		"empty body":          ``,
		"not json":            `<html>maintenance</html>`,
		"no jobs list":        `{"updatedAt": 1}`,
		"jobs not a list":     `{"jobs": {}}`,
		"job without a guid":  `{"jobs": [{"title": "A", "applicationLink": "https://jobs.example/a", "pubDate": 1797589800}]}`,
		"job without a link":  `{"jobs": [{"title": "A", "guid": "https://jobs.example/a", "pubDate": 1797589800}]}`,
		"job without a title": `{"jobs": [{"guid": "https://jobs.example/a", "applicationLink": "https://jobs.example/a", "pubDate": 1797589800}]}`,
		"job without a date":  `{"jobs": [{"title": "A", "guid": "https://jobs.example/a", "applicationLink": "https://jobs.example/a"}]}`,
		"date as text":        `{"jobs": [{"title": "A", "guid": "https://jobs.example/a", "applicationLink": "https://jobs.example/a", "pubDate": "yesterday"}]}`,
		"one bad job of two": `{"jobs": [{"title": "A", "guid": "https://jobs.example/a", "applicationLink": "https://jobs.example/a", "pubDate": 1797589800, "expiryDate": 1800230400},` +
			`{"title": "B", "guid": "", "applicationLink": "https://jobs.example/b", "pubDate": 1797589800, "expiryDate": 1800230400}]}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, func(w http.ResponseWriter, _ *http.Request, _ int) { writeText(t, w, []byte(body)) })

			err := r.fetchError(t)

			if !errors.Is(err, himalayas.ErrUnexpected) {
				t.Errorf("err = %v, want ErrUnexpected", err)
			}
		})
	}
}

func TestFetchReturnsNoJobAndAnErrorWhenALaterPageIsBad(t *testing.T) {
	walk := cursorFeed(t, 3)
	r := newRig(t, func(w http.ResponseWriter, req *http.Request, call int) {
		if call == 1 {
			walk(w, req, call)
			return
		}
		writeText(t, w, []byte(`<html>maintenance</html>`))
	})

	err := r.fetchError(t)

	if !errors.Is(err, himalayas.ErrUnexpected) {
		t.Fatalf("err = %v, want ErrUnexpected", err)
	}
}

func TestFetchSeparatesAServerErrorFromARateLimit(t *testing.T) {
	r := newRig(t, func(w http.ResponseWriter, _ *http.Request, _ int) { w.WriteHeader(http.StatusInternalServerError) })

	err := r.fetchError(t)

	if !errors.Is(err, himalayas.ErrUnexpected) || errors.Is(err, himalayas.ErrRateLimited) {
		t.Fatalf("err = %v, want ErrUnexpected only", err)
	}
}

func TestFetchReturnsNoJobAndNoErrorForAnEmptyFeed(t *testing.T) {
	r := newRig(t, serve(t, []byte(emptyPage)))

	jobs, err := r.source.Fetch(context.Background())

	if err != nil || len(jobs) != 0 {
		t.Fatalf("jobs = %+v, err = %v, want none and no error for an empty feed", jobs, err)
	}
}
