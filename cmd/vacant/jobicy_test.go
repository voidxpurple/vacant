package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"vacant/internal/adapters/scheduler"
	"vacant/internal/adapters/sources/etiquette"
	"vacant/internal/domain"
)

func storedJobicyJob(t *testing.T) domain.Job {
	t.Helper()
	candidate := sampleGoneCandidate(t, "jobicy").JobCandidate
	candidate.SourceURL = "https://jobs.example/jobs/910009-senior-go-engineer"
	job, err := domain.NewJob(candidate)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	return job
}

func jobicyEntryAt(t *testing.T, baseURL string, clock *fixedClock) sourceEntry {
	t.Helper()
	for _, entry := range approvedSources() {
		if entry.Name == "jobicy" {
			entry.Open = func(client *etiquette.Client) (sourceKit, error) {
				return openJobicyFrom(client, baseURL, classifierAliasesPath, languagePolicyPath, clock)
			}
			return entry
		}
	}
	t.Fatal("no jobicy entry")
	return sourceEntry{}
}

func writeBody(t *testing.T, w io.Writer, body string) {
	t.Helper()
	if written, err := io.WriteString(w, body); err != nil || written != len(body) {
		t.Errorf("write body: %d of %d bytes: %v", written, len(body), err)
	}
}

func jobicyHost(t *testing.T, serveFeed http.HandlerFunc, status string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/jobs":
			serveFeed(w, r)
		case "/api/jobs/status":
			body := `{"jobs":[{"id":910009,"status":"` + status + `"}]}`
			if r.URL.Query().Get("ids") != "910009" {
				t.Errorf("status query = %q, want the stored id", r.URL.RawQuery)
			}
			writeBody(t, w, body)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func TestTheJobicyEntryClosesThePostOfAStoredJobThatLeftTheFeedOnlyWhenTheSourceSaysClosed(t *testing.T) {
	emptyFeed := func(w http.ResponseWriter, _ *http.Request) { writeBody(t, w, `{"jobs":[],"nextCursor":null}`) }
	unchangedFeed := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotModified) }
	cases := map[string]struct {
		feed   http.HandlerFunc
		status string
		calls  int
	}{
		"closed and out of the feed":   {feed: emptyFeed, status: "closed", calls: 3},
		"closed and the feed is a 304": {feed: unchangedFeed, status: "closed", calls: 3},
		"active and out of the feed":   {feed: emptyFeed, status: "active", calls: 0},
		"unknown and out of the feed":  {feed: emptyFeed, status: "unknown", calls: 0},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			clock := &fixedClock{now: time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)}
			dbPath := seedDatabase(t, clock, seededJob{job: storedJobicyJob(t), threadID: "5555"})
			session := &fakeDiscordSession{t: t}
			discordHost := httptest.NewServer(session)
			defer discordHost.Close()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			intervals := 0
			sleep := func(_ context.Context, d time.Duration) error {
				clock.advance(d)
				if d >= time.Hour {
					intervals++
				}
				if intervals > 1 {
					cancel()
				}
				return nil
			}
			rt := collectionRuntime{
				Entries: []sourceEntry{jobicyEntryAt(t, jobicyHost(t, c.feed, c.status).URL, clock)},
				Clock:   clock,
				Sleep:   scheduler.Sleep(sleep),
				Random:  func() float64 { return 0 },
				Starter: startCollection,
			}

			var out bytes.Buffer
			code := runWith(ctx, nil, lookupFrom(validEnv(t, map[string]string{"DATABASE_PATH": dbPath})),
				&out, serveWithSession(discordHost.URL, nil), rt)

			if code != 0 || !strings.Contains(out.String(), "source collected") ||
				strings.Contains(out.String(), "source failed") {
				t.Fatalf("code = %d, output:\n%s\nwant one collection with no failure", code, out.String())
			}
			calls := session.calls()
			if len(calls) != c.calls {
				t.Fatalf("discord calls = %+v, want %d", calls, c.calls)
			}
			if c.calls > 0 && (calls[2].body["archived"] != true || calls[2].body["locked"] != true) {
				t.Fatalf("last call = %+v, want the post archived and locked", calls[2])
			}
		})
	}
}
