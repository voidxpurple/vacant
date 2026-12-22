package weworkremotely_test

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
	"vacant/internal/adapters/sources/weworkremotely"
	"vacant/internal/app"
	"vacant/internal/testkit"
)

var testStart = time.Date(2026, time.December, 19, 9, 0, 0, 0, time.UTC)

const feedETag = `W/"fixture-etag"`

type seenRequest struct {
	path        string
	ifNoneMatch string
	userAgent   string
}

type host struct {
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
		path:        r.URL.Path,
		ifNoneMatch: r.Header.Get("If-None-Match"),
		userAgent:   r.Header.Get("User-Agent"),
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

func serveFixtureWithETag(t *testing.T) func(http.ResponseWriter, *http.Request, int) {
	feed := testkit.LoadFixture(t, "feed.xml")
	return func(w http.ResponseWriter, r *http.Request, _ int) {
		if r.Header.Get("If-None-Match") == feedETag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", feedETag)
		w.Header().Set("Content-Type", "application/rss+xml")
		writeText(t, w, feed)
	}
}

type rig struct {
	source *weworkremotely.Source
	host   *host
}

func newRig(t *testing.T, respond func(http.ResponseWriter, *http.Request, int)) *rig {
	t.Helper()
	clock := testkit.NewFakeClock(testStart)
	r := &rig{host: &host{respond: respond}}
	base := testkit.NewServer(t, r.host).URL
	sleep := func(_ context.Context, d time.Duration) error {
		clock.Advance(d)
		return nil
	}
	client := etiquette.NewClient(etiquette.DefaultClientConfig("1.2.3"), clock, sleep)
	source, err := weworkremotely.NewSource(client, weworkremotely.Config{BaseURL: base})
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

func feedOf(items string) string {
	return `<?xml version="1.0" encoding="UTF-8"?><rss version="2.0"><channel><title>t</title>` + items + `</channel></rss>`
}

const (
	siteHost  = "weworkremotely.com"
	postBase  = "https://" + siteHost + "/remote-jobs/"
	titleTag  = `<title>Example Company: A</title>`
	dateTag   = `<pubDate>Fri, 18 Dec 2026 10:30:00 +0000</pubDate>`
	guidTag   = `<guid>` + postBase + `a</guid>`
	linkTag   = `<link>` + postBase + `a?utm_source=rss</link>`
	validItem = `<item>` + titleTag + `<region>Anywhere in the World</region><country></country>` +
		`<state></state><skills></skills><category>c</category><type>Full-Time</type>` +
		dateTag + guidTag + linkTag + `</item>`
)

func withoutPart(part string) string {
	return strings.Replace(validItem, part, "", 1)
}

func TestSourceNameIsWeWorkRemotely(t *testing.T) {
	r := newRig(t, serveFixtureWithETag(t))

	if got := r.source.Name(); got != "weworkremotely" {
		t.Fatalf("name = %q, want weworkremotely", got)
	}
}

func TestNewSourceRejectsAConfigWithoutABaseURL(t *testing.T) {
	client := etiquette.NewClient(etiquette.DefaultClientConfig(""), testkit.NewFakeClock(testStart), nil)

	source, err := weworkremotely.NewSource(client, weworkremotely.Config{})

	if !errors.Is(err, weworkremotely.ErrInvalidConfig) || source != nil {
		t.Fatalf("source = %v, err = %v, want no source and ErrInvalidConfig", source, err)
	}
}

func TestFetchReturnsTheThreeJobsOfTheFixtureWithTheFieldsOfTheADRAndNoSalary(t *testing.T) {
	r := newRig(t, serveFixtureWithETag(t))

	jobs := r.fetch(t)

	want := []app.RawJob{
		{
			SourceName:  "weworkremotely",
			SourceURL:   postBase + "example-company-one-backend-engineer",
			Title:       "Backend Engineer",
			Company:     "Example Company One",
			Body:        "We are looking for an engineer to join our backend team & build services.\n\nDesign APIs\nMaintain services\n\nGo, PostgreSQL, Docker",
			PublishedAt: time.Date(2026, time.December, 18, 10, 30, 0, 0, time.UTC),
			Location:    "Anywhere in the World",
			WorkModel:   "remote",
			Type:        "Full-Time",
			Category:    "Back-End Programming",
			ApplyLink:   postBase + "example-company-one-backend-engineer?utm_source=rss",
		},
		{
			SourceName:  "weworkremotely",
			SourceURL:   postBase + "example-company-two-part-time-support-agent",
			Title:       "Part Time: Support Agent",
			Company:     "Example Company Two",
			Body:        "Join our support team & help customers every day.",
			PublishedAt: time.Date(2026, time.December, 17, 16, 6, 1, 0, time.UTC),
			Location:    "USA Only, Canada, Ontario",
			WorkModel:   "remote",
			Type:        "Contract",
			Category:    "Customer Support",
			ApplyLink:   postBase + "example-company-two-part-time-support-agent?utm_source=rss",
		},
		{
			SourceName:  "weworkremotely",
			SourceURL:   postBase + "example-company-three-data-analyst",
			Title:       "Data Analyst",
			Company:     "Example Company Three",
			Body:        "Explore data & build clear reports.\n\nSQL, Python",
			PublishedAt: time.Date(2026, time.December, 16, 9, 40, 0, 0, time.UTC),
			Location:    "Europe Only, Poland",
			WorkModel:   "remote",
			Type:        "Full-Time",
			Category:    "All Other Remote",
			ApplyLink:   postBase + "example-company-three-data-analyst?utm_source=rss",
		},
	}
	if len(jobs) != len(want) {
		t.Fatalf("jobs = %d, want %d", len(jobs), len(want))
	}
	for i := range want {
		if !reflect.DeepEqual(jobs[i], want[i]) {
			t.Errorf("job %d = %+v, want %+v", i, jobs[i], want[i])
		}
		if jobs[i].WorkModel != "remote" {
			t.Errorf("job %d work model = %q, want remote", i, jobs[i].WorkModel)
		}
	}
}

func TestEveryJobNamesWeWorkRemotelyAndLinksBackToIt(t *testing.T) {
	r := newRig(t, serveFixtureWithETag(t))

	for _, job := range r.fetch(t) {
		if job.SourceName != "weworkremotely" ||
			!strings.HasPrefix(job.SourceURL, postBase) ||
			!strings.HasPrefix(job.ApplyLink, postBase) {
			t.Errorf("job = %q %q %q, want the source name and links to We Work Remotely",
				job.SourceName, job.SourceURL, job.ApplyLink)
		}
	}
}

func TestFetchAsksForTheFeedOnceWithTheIdentifyingUserAgent(t *testing.T) {
	r := newRig(t, serveFixtureWithETag(t))

	r.fetch(t)

	seen := r.host.requests()
	if len(seen) != 1 || seen[0].path != "/remote-jobs.rss" {
		t.Fatalf("requests = %+v, want one for /remote-jobs.rss", seen)
	}
	if !strings.HasPrefix(seen[0].userAgent, "Vacant/1.2.3") {
		t.Errorf("user agent = %q, want the identifying one", seen[0].userAgent)
	}
}

func TestASecondFetchSendsTheETagAndAnswer304GivesNoJobAndNoError(t *testing.T) {
	r := newRig(t, serveFixtureWithETag(t))
	if first := r.fetch(t); len(first) != 3 {
		t.Fatalf("first fetch = %d jobs, want 3", len(first))
	}

	second := r.fetch(t)

	if second != nil {
		t.Errorf("second fetch = %+v, want no jobs", second)
	}
	seen := r.host.requests()
	if len(seen) != 2 || seen[1].ifNoneMatch != feedETag {
		t.Fatalf("requests = %+v, want a second one with If-None-Match %s", seen, feedETag)
	}
}

func TestTheSourceDeclaresNoWayToTellAJobIsGone(t *testing.T) {
	r := newRig(t, serveFixtureWithETag(t))

	declarer, ok := any(r.source).(app.GoneDeclarer)

	if ok && declarer.Gone() != (app.GoneDeclaration{Mode: app.GoneNever}) {
		t.Fatalf("declaration = %+v, want gone never", declarer.Gone())
	}
}

func TestFetchFailsOnABadFeedAndReturnsNoJob(t *testing.T) {
	cases := map[string]string{
		"empty body":            ``,
		"not xml":               `<html>maintenance`,
		"not a feed":            `<html><body>maintenance</body></html>`,
		"truncated feed":        feedOf(validItem[:60]),
		"no item":               feedOf(``),
		"no guid":               feedOf(withoutPart(guidTag)),
		"no link":               feedOf(withoutPart(linkTag)),
		"no title":              feedOf(withoutPart(titleTag)),
		"title without company": feedOf(strings.Replace(validItem, "Example Company: A", "A", 1)),
		"title without a role":  feedOf(strings.Replace(validItem, "Example Company: A", "Example Company: ", 1)),
		"no date":               feedOf(withoutPart(dateTag)),
		"date as text":          feedOf(strings.Replace(validItem, "Fri, 18 Dec 2026 10:30:00 +0000", "yesterday", 1)),
		"one bad item of two":   feedOf(validItem + withoutPart(guidTag)),
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, func(w http.ResponseWriter, _ *http.Request, _ int) { writeText(t, w, []byte(body)) })

			err := r.fetchError(t)

			if !errors.Is(err, weworkremotely.ErrUnexpected) {
				t.Errorf("err = %v, want ErrUnexpected", err)
			}
		})
	}
}

func TestFetchFailsOnAnAnswerThatIsNeither200Nor304(t *testing.T) {
	for _, status := range []int{http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusForbidden} {
		r := newRig(t, func(w http.ResponseWriter, _ *http.Request, _ int) { w.WriteHeader(status) })

		err := r.fetchError(t)

		if !errors.Is(err, weworkremotely.ErrUnexpected) {
			t.Errorf("status %d: err = %v, want ErrUnexpected", status, err)
		}
	}
}

func TestFetchConvertsDescriptionHTMLToPlainTextAndAppendsSkills(t *testing.T) {
	cases := map[string]struct {
		skills      string
		description string
		want        string
	}{
		"html entities, blocks, image and metadata lines": {
			skills: "Rust, SQL",
			description: `&lt;img src="https://jobs.example/banner.png" alt="Banner" /&gt;` +
				`&lt;p&gt;&lt;strong&gt;Headquarters:&lt;/strong&gt;&amp;nbsp;Remote&lt;br /&gt;` +
				`&lt;strong&gt;URL:&lt;/strong&gt; &lt;a href="https://jobs.example/post"&gt;https://jobs.example/post&lt;/a&gt;&lt;/p&gt;` +
				`&lt;h2&gt;About&amp;nbsp;the role&lt;/h2&gt;` +
				`&lt;p&gt;We&#39;re building tools &amp;amp; systems where x &amp;lt; y.&lt;/p&gt;` +
				`&lt;ul&gt;&lt;li&gt;Write clean code&lt;/li&gt;&lt;li&gt;Review pull requests&lt;/li&gt;&lt;/ul&gt;`,
			want: "About the role\n\nWe're building tools & systems where x < y.\n\nWrite clean code\nReview pull requests\n\nRust, SQL",
		},
		"empty skills": {
			skills:      "",
			description: `&lt;p&gt;Headquarters: Remote&lt;/p&gt;&lt;p&gt;URL: https://jobs.example/x&lt;/p&gt;&lt;p&gt;Only description.&lt;/p&gt;`,
			want:        "Only description.",
		},
		"empty description": {
			skills:      "Go, SQL",
			description: "",
			want:        "Go, SQL",
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			item := `<item>` + titleTag + `<region>Anywhere in the World</region><country></country>` +
				`<state></state><skills>` + c.skills + `</skills><category>c</category><type>Contractor</type>` +
				`<description>` + c.description + `</description>` + dateTag + guidTag + linkTag + `</item>`
			r := newRig(t, func(w http.ResponseWriter, _ *http.Request, _ int) { writeText(t, w, []byte(feedOf(item))) })

			jobs := r.fetch(t)

			if len(jobs) != 1 || jobs[0].Body != c.want {
				t.Fatalf("body = %q, want %q", jobs[0].Body, c.want)
			}
		})
	}
}
