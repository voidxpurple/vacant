package etiquette_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"vacant/internal/adapters/sources/etiquette"
	"vacant/internal/testkit"
)

type recordedRequest struct {
	agent           string
	acceptEncoding  string
	ifNoneMatch     string
	ifModifiedSince string
}

type respondFunc func(w http.ResponseWriter, r *http.Request, call int)

type pageHost struct {
	base       string
	jobsURL    string
	robots     string
	mu         sync.Mutex
	robotsHits int
	requests   []recordedRequest
	respond    respondFunc
}

func (h *pageHost) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	if r.URL.Path == "/robots.txt" {
		h.robotsHits++
		robots := h.robots
		h.mu.Unlock()
		answerRobots(w, robots)
		return
	}
	h.requests = append(h.requests, recordedRequest{
		agent:           r.Header.Get("User-Agent"),
		acceptEncoding:  r.Header.Get("Accept-Encoding"),
		ifNoneMatch:     r.Header.Get("If-None-Match"),
		ifModifiedSince: r.Header.Get("If-Modified-Since"),
	})
	call := len(h.requests)
	respond := h.respond
	h.mu.Unlock()
	respond(w, r, call)
}

func answerRobots(w http.ResponseWriter, robots string) {
	if robots == "" {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusOK)
	if written, err := io.WriteString(w, robots); err != nil || written != len(robots) {
		http.Error(w, "write robots.txt", http.StatusInternalServerError)
	}
}

func (h *pageHost) recorded() []recordedRequest {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]recordedRequest(nil), h.requests...)
}

func (h *pageHost) robotsRequests() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.robotsHits
}

func startPageHost(t *testing.T, respond respondFunc) *pageHost {
	t.Helper()
	return startPageHostWithRobots(t, "", respond)
}

func startPageHostWithRobots(t *testing.T, robots string, respond respondFunc) *pageHost {
	t.Helper()
	host := &pageHost{robots: robots, respond: respond}
	host.base = testkit.NewServer(t, host).URL
	host.jobsURL = host.base + "/jobs"
	return host
}

func writeBody(t *testing.T, w io.Writer, body []byte) {
	t.Helper()
	if written, err := w.Write(body); err != nil || written != len(body) {
		t.Errorf("write body: %d of %d bytes: %v", written, len(body), err)
	}
}

func answerOK(t *testing.T, body string) respondFunc {
	return func(w http.ResponseWriter, _ *http.Request, _ int) {
		w.WriteHeader(http.StatusOK)
		writeBody(t, w, []byte(body))
	}
}

type clientRig struct {
	client *etiquette.Client
	clock  *testkit.FakeClock
	sleeps []time.Duration
}

func (r *clientRig) sleep(ctx context.Context, d time.Duration) error {
	if deadline, bounded := ctx.Deadline(); bounded {
		return fmt.Errorf("wait of %v under the deadline %v: %w", d, deadline, context.DeadlineExceeded)
	}
	r.sleeps = append(r.sleeps, d)
	r.clock.Advance(d)
	return nil
}

func newClientRig(change func(cfg *etiquette.ClientConfig)) *clientRig {
	cfg := etiquette.DefaultClientConfig("1.2.3")
	change(&cfg)
	rig := &clientRig{clock: testkit.NewFakeClock(testStart)}
	rig.client = etiquette.NewClient(cfg, rig.clock, rig.sleep)
	return rig
}

func keepDefaults(*etiquette.ClientConfig) {}

func newTestClient() *etiquette.Client {
	return newClientRig(keepDefaults).client
}

func clientWith(change func(cfg *etiquette.ClientConfig)) *etiquette.Client {
	return newClientRig(change).client
}

func mustGet(t *testing.T, client *etiquette.Client, target string) etiquette.Response {
	t.Helper()
	resp, err := client.Get(context.Background(), target)
	if err != nil {
		t.Fatalf("Get %s: %v", target, err)
	}
	return resp
}

func assertNoResponse(t *testing.T, resp etiquette.Response) {
	t.Helper()
	if resp.StatusCode != 0 || resp.Body != nil || resp.Header != nil {
		t.Errorf("response = %+v, want none with the error", resp)
	}
}

func TestClientSendsTheUserAgentOfADR007(t *testing.T) {
	host := startPageHost(t, answerOK(t, ""))

	mustGet(t, newTestClient(), host.jobsURL)

	got := host.recorded()
	if len(got) != 1 {
		t.Fatalf("requests = %d, want 1", len(got))
	}
	want := "Vacant/1.2.3 (+" + etiquette.ProjectURL + ")"
	if got[0].agent != want {
		t.Errorf("User-Agent = %q, want %q", got[0].agent, want)
	}
}

func TestClientSendsDevUserAgentWithoutVersion(t *testing.T) {
	host := startPageHost(t, answerOK(t, ""))

	mustGet(t, clientWith(func(cfg *etiquette.ClientConfig) { cfg.Version = "" }), host.jobsURL)

	want := "Vacant/dev (+" + etiquette.ProjectURL + ")"
	if got := host.recorded()[0].agent; got != want {
		t.Errorf("User-Agent = %q, want %q", got, want)
	}
}

func TestDefaultClientConfigFollowsADR007(t *testing.T) {
	cfg := etiquette.DefaultClientConfig("1.2.3")

	if cfg.Timeout != 15*time.Second {
		t.Errorf("Timeout = %v, want 15s", cfg.Timeout)
	}
	if cfg.MaxBodyBytes != 2<<20 {
		t.Errorf("MaxBodyBytes = %d, want %d", cfg.MaxBodyBytes, 2<<20)
	}
	if cfg.MaxRedirects != 5 {
		t.Errorf("MaxRedirects = %d, want 5", cfg.MaxRedirects)
	}
	if cfg.RequestInterval != 5*time.Second {
		t.Errorf("RequestInterval = %v, want 5s", cfg.RequestInterval)
	}
	if cfg.Version != "1.2.3" {
		t.Errorf("Version = %q, want 1.2.3", cfg.Version)
	}
}

func TestClientTimesOutASlowServer(t *testing.T) {
	host := startPageHost(t, func(_ http.ResponseWriter, r *http.Request, _ int) {
		<-r.Context().Done()
	})
	client := clientWith(func(cfg *etiquette.ClientConfig) { cfg.Timeout = 200 * time.Millisecond })

	resp, err := client.Get(context.Background(), host.jobsURL)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Get error = %v, want context.DeadlineExceeded", err)
	}
	assertNoResponse(t, resp)
	if got := len(host.recorded()); got != 1 {
		t.Errorf("page requests = %d, want 1", got)
	}
}

func TestClientDoesNotCountTheWaitsInTheTimeout(t *testing.T) {
	const timeout = 2 * time.Second
	host := startPageHost(t, func(w http.ResponseWriter, r *http.Request, _ int) {
		next := map[string]string{"/jobs": "/one", "/one": "/two", "/two": "/three"}
		if to, ok := next[r.URL.Path]; ok {
			http.Redirect(w, r, to, http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusOK)
		writeBody(t, w, []byte("final page"))
	})
	rig := newClientRig(func(cfg *etiquette.ClientConfig) { cfg.Timeout = timeout })

	resp := mustGet(t, rig.client, host.jobsURL)

	if string(resp.Body) != "final page" {
		t.Errorf("Body = %q, want the final page", resp.Body)
	}
	if got := len(host.recorded()); got != 4 {
		t.Errorf("page requests = %d, want the first plus 3 redirects", got)
	}
	var waited time.Duration
	for _, d := range rig.sleeps {
		waited += d
	}
	if waited <= timeout {
		t.Errorf("waited %v in total, want more than the %v timeout", waited, timeout)
	}
}

func TestClientHonorsTheCallerContext(t *testing.T) {
	host := startPageHost(t, answerOK(t, ""))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	resp, err := newTestClient().Get(ctx, host.jobsURL)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Get error = %v, want context.Canceled", err)
	}
	assertNoResponse(t, resp)
	if got := len(host.recorded()); got != 0 {
		t.Errorf("requests = %d, want 0", got)
	}
}

func TestClientReturnsTheBodyAndStatus(t *testing.T) {
	host := startPageHost(t, answerOK(t, `{"jobs":[]}`))

	resp := mustGet(t, newTestClient(), host.jobsURL)

	if resp.StatusCode != http.StatusOK {
		t.Errorf("StatusCode = %d, want 200", resp.StatusCode)
	}
	if string(resp.Body) != `{"jobs":[]}` {
		t.Errorf("Body = %q, want the page", resp.Body)
	}
	if resp.NotModified {
		t.Error("NotModified = true on a first 200")
	}
}

func TestClientMakesNoRequestToADisallowedPath(t *testing.T) {
	host := startPageHostWithRobots(t, "User-agent: *\nDisallow: /jobs\n", answerOK(t, "page"))

	resp, err := newTestClient().Get(context.Background(), host.jobsURL)

	if !errors.Is(err, etiquette.ErrBlockedByRobots) {
		t.Fatalf("Get error = %v, want ErrBlockedByRobots", err)
	}
	assertNoResponse(t, resp)
	if got := len(host.recorded()); got != 0 {
		t.Errorf("page requests = %d, want 0", got)
	}
	if got := host.robotsRequests(); got != 1 {
		t.Errorf("robots.txt requests = %d, want 1", got)
	}
}

func TestClientWaitsBeforeTheSecondRequestToAHost(t *testing.T) {
	host := startPageHost(t, answerOK(t, "page"))
	rig := newClientRig(keepDefaults)

	mustGet(t, rig.client, host.jobsURL)
	waitsAfterFirst := len(rig.sleeps)
	mustGet(t, rig.client, host.jobsURL)

	if got := len(host.recorded()); got != 2 {
		t.Fatalf("page requests = %d, want 2", got)
	}
	if len(rig.sleeps) != waitsAfterFirst+1 {
		t.Fatalf("sleeps = %v, want one more wait for the second request", rig.sleeps)
	}
	if got := rig.sleeps[len(rig.sleeps)-1]; got != 5*time.Second {
		t.Errorf("second request waited %v, want 5s", got)
	}
}

func TestClientChecksARedirectToAnotherHost(t *testing.T) {
	target := startPageHost(t, answerOK(t, "moved page"))
	origin := startPageHost(t, func(w http.ResponseWriter, r *http.Request, _ int) {
		http.Redirect(w, r, target.jobsURL, http.StatusFound)
	})
	rig := newClientRig(keepDefaults)

	resp := mustGet(t, rig.client, origin.jobsURL)

	if string(resp.Body) != "moved page" {
		t.Errorf("Body = %q, want the moved page", resp.Body)
	}
	if got := target.robotsRequests(); got != 1 {
		t.Errorf("robots.txt requests on the new host = %d, want 1", got)
	}
	want := []time.Duration{5 * time.Second, 5 * time.Second}
	if len(rig.sleeps) != len(want) || rig.sleeps[0] != want[0] || rig.sleeps[1] != want[1] {
		t.Errorf("sleeps = %v, want %v: one wait per host before its page", rig.sleeps, want)
	}
}

func TestClientRefusesARedirectToADisallowedPath(t *testing.T) {
	target := startPageHostWithRobots(t, "User-agent: Vacant\nDisallow: /jobs\n", answerOK(t, "moved page"))
	origin := startPageHost(t, func(w http.ResponseWriter, r *http.Request, _ int) {
		http.Redirect(w, r, target.jobsURL, http.StatusFound)
	})

	resp, err := newTestClient().Get(context.Background(), origin.jobsURL)

	if !errors.Is(err, etiquette.ErrBlockedByRobots) {
		t.Fatalf("Get error = %v, want ErrBlockedByRobots", err)
	}
	assertNoResponse(t, resp)
	if got := len(target.recorded()); got != 0 {
		t.Errorf("page requests on the new host = %d, want 0", got)
	}
}

func TestClientStopsReadingAtTheBodyLimit(t *testing.T) {
	const limit = 64
	host := startPageHost(t, answerOK(t, strings.Repeat("x", 4*limit)))
	client := clientWith(func(cfg *etiquette.ClientConfig) { cfg.MaxBodyBytes = limit })

	resp, err := client.Get(context.Background(), host.jobsURL)

	if !errors.Is(err, etiquette.ErrBodyTooLarge) {
		t.Fatalf("Get error = %v, want ErrBodyTooLarge", err)
	}
	assertNoResponse(t, resp)
}

func TestClientAcceptsABodyAtTheLimit(t *testing.T) {
	const limit = 64
	host := startPageHost(t, answerOK(t, strings.Repeat("x", limit)))
	client := clientWith(func(cfg *etiquette.ClientConfig) { cfg.MaxBodyBytes = limit })

	resp := mustGet(t, client, host.jobsURL)

	if len(resp.Body) != limit {
		t.Errorf("Body = %d bytes, want %d", len(resp.Body), limit)
	}
}

func TestClientAppliesTheBodyLimitToTheDecodedBody(t *testing.T) {
	const limit = 64
	compressed := gzipped(t, strings.Repeat("x", 4*limit))
	if len(compressed) > limit {
		t.Fatalf("compressed body = %d bytes, want at most %d", len(compressed), limit)
	}
	host := startPageHost(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
		w.Header().Set("Content-Encoding", "gzip")
		w.WriteHeader(http.StatusOK)
		writeBody(t, w, compressed)
	})
	client := clientWith(func(cfg *etiquette.ClientConfig) { cfg.MaxBodyBytes = limit })

	resp, err := client.Get(context.Background(), host.jobsURL)

	if !errors.Is(err, etiquette.ErrBodyTooLarge) {
		t.Fatalf("Get error = %v, want ErrBodyTooLarge", err)
	}
	assertNoResponse(t, resp)
	if got := host.recorded()[0].acceptEncoding; got != "gzip" {
		t.Errorf("Accept-Encoding = %q, want gzip", got)
	}
}

func gzipped(t *testing.T, text string) []byte {
	t.Helper()
	var buf bytes.Buffer
	writer := gzip.NewWriter(&buf)
	writeBody(t, writer, []byte(text))
	if err := writer.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}
	return buf.Bytes()
}

func TestClientReturnsNoBodyOn304(t *testing.T) {
	const lastModified = "Tue, 15 Dec 2026 10:00:00 GMT"
	host := startPageHost(t, func(w http.ResponseWriter, _ *http.Request, call int) {
		if call == 1 {
			w.Header().Set("ETag", `"v1"`)
			w.Header().Set("Last-Modified", lastModified)
			w.WriteHeader(http.StatusOK)
			writeBody(t, w, []byte("first page"))
			return
		}
		w.WriteHeader(http.StatusNotModified)
	})
	client := newTestClient()

	first := mustGet(t, client, host.jobsURL)
	second := mustGet(t, client, host.jobsURL)

	if first.NotModified || string(first.Body) != "first page" {
		t.Errorf("first response = %+v, want the first page", first)
	}
	if !second.NotModified {
		t.Error("NotModified = false after a 304")
	}
	if second.StatusCode != http.StatusNotModified {
		t.Errorf("StatusCode = %d, want 304", second.StatusCode)
	}
	if second.Body != nil {
		t.Errorf("Body = %q, want none on a 304", second.Body)
	}
	requests := host.recorded()
	if requests[0].ifNoneMatch != "" || requests[0].ifModifiedSince != "" {
		t.Errorf("first request sent validators: %+v", requests[0])
	}
	if requests[1].ifNoneMatch != `"v1"` {
		t.Errorf("If-None-Match = %q, want %q", requests[1].ifNoneMatch, `"v1"`)
	}
	if requests[1].ifModifiedSince != lastModified {
		t.Errorf("If-Modified-Since = %q, want %q", requests[1].ifModifiedSince, lastModified)
	}
}

func TestClientReplacesTheValidatorsOnANewPage(t *testing.T) {
	host := startPageHost(t, func(w http.ResponseWriter, _ *http.Request, call int) {
		if call > 2 {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		pages := []string{"first page", "second page"}
		etags := []string{`"v1"`, `"v2"`}
		w.Header().Set("ETag", etags[call-1])
		w.WriteHeader(http.StatusOK)
		writeBody(t, w, []byte(pages[call-1]))
	})
	client := newTestClient()

	first := mustGet(t, client, host.jobsURL)
	second := mustGet(t, client, host.jobsURL)
	third := mustGet(t, client, host.jobsURL)

	if string(first.Body) != "first page" || string(second.Body) != "second page" {
		t.Errorf("bodies = %q, %q, want the first then the second page", first.Body, second.Body)
	}
	if !third.NotModified || third.Body != nil {
		t.Errorf("third response = %+v, want NotModified with no body", third)
	}
	if got := host.recorded()[2].ifNoneMatch; got != `"v2"` {
		t.Errorf("If-None-Match = %q, want %q", got, `"v2"`)
	}
}

func TestClientSendsNoValidatorsWithoutThem(t *testing.T) {
	host := startPageHost(t, answerOK(t, "page"))
	client := newTestClient()

	first := mustGet(t, client, host.jobsURL)
	second := mustGet(t, client, host.jobsURL)

	if string(first.Body) != "page" || string(second.Body) != "page" {
		t.Errorf("bodies = %q, %q, want the page twice", first.Body, second.Body)
	}
	if got := host.recorded()[1]; got.ifNoneMatch != "" || got.ifModifiedSince != "" {
		t.Errorf("second request sent validators: %+v", got)
	}
}

func TestClientDoesNotKeepValidatorsOfAnErrorAnswer(t *testing.T) {
	host := startPageHost(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
		w.Header().Set("ETag", `"error"`)
		w.WriteHeader(http.StatusInternalServerError)
		writeBody(t, w, []byte("failure"))
	})
	client := newTestClient()

	first := mustGet(t, client, host.jobsURL)
	second := mustGet(t, client, host.jobsURL)

	if first.StatusCode != http.StatusInternalServerError || second.StatusCode != http.StatusInternalServerError {
		t.Errorf("StatusCode = %d, %d, want 500 twice", first.StatusCode, second.StatusCode)
	}
	if got := host.recorded()[1].ifNoneMatch; got != "" {
		t.Errorf("If-None-Match = %q after an error answer, want none", got)
	}
}

func TestClientReturnsAnEmpty304WithoutValidators(t *testing.T) {
	host := startPageHost(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
		w.WriteHeader(http.StatusNotModified)
	})

	resp := mustGet(t, newTestClient(), host.jobsURL)

	if !resp.NotModified || resp.Body != nil {
		t.Errorf("response = %+v, want NotModified with no body", resp)
	}
	if got := len(host.recorded()); got != 1 {
		t.Errorf("requests = %d, want 1", got)
	}
}

func TestClientStopsAfterTheRedirectCap(t *testing.T) {
	host := startPageHost(t, func(w http.ResponseWriter, r *http.Request, _ int) {
		http.Redirect(w, r, "/next", http.StatusFound)
	})

	resp, err := newTestClient().Get(context.Background(), host.jobsURL)

	if !errors.Is(err, etiquette.ErrTooManyRedirects) {
		t.Fatalf("Get error = %v, want ErrTooManyRedirects", err)
	}
	assertNoResponse(t, resp)
	if got := len(host.recorded()); got != 6 {
		t.Errorf("requests = %d, want the first plus 5 redirects", got)
	}
}

func TestClientRejectsAnInvalidURL(t *testing.T) {
	resp, err := newTestClient().Get(context.Background(), "://no-scheme")

	if err == nil {
		t.Fatal("Get error = nil, want an error for an invalid URL")
	}
	assertNoResponse(t, resp)
}

func TestClientRejectsAURLWithoutHost(t *testing.T) {
	resp, err := newTestClient().Get(context.Background(), "/jobs")

	if err == nil {
		t.Fatal("Get error = nil, want an error for a URL without host")
	}
	assertNoResponse(t, resp)
}

func TestClientSendsNoValidatorsWhenAskedWithoutThem(t *testing.T) {
	const lastModified = "Tue, 15 Dec 2026 10:00:00 GMT"
	host := startPageHost(t, func(w http.ResponseWriter, r *http.Request, call int) {
		if call == 1 {
			w.Header().Set("ETag", `"v1"`)
			w.Header().Set("Last-Modified", lastModified)
			w.WriteHeader(http.StatusOK)
			writeBody(t, w, []byte("first page"))
			return
		}
		if r.Header.Get("If-None-Match") != "" || r.Header.Get("If-Modified-Since") != "" {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"v2"`)
		w.WriteHeader(http.StatusOK)
		writeBody(t, w, []byte("fresh page"))
	})
	client := newTestClient()

	mustGet(t, client, host.jobsURL)
	cached, err := client.Get(context.Background(), host.jobsURL)
	if err != nil || !cached.NotModified {
		t.Fatalf("conditional Get = %+v, %v; want 304", cached, err)
	}
	fresh, err := client.GetWithoutValidators(context.Background(), host.jobsURL)
	if err != nil {
		t.Fatalf("GetWithoutValidators: %v", err)
	}
	if fresh.NotModified || fresh.StatusCode != http.StatusOK || string(fresh.Body) != "fresh page" {
		t.Fatalf("fresh = %+v, want 200 with fresh page", fresh)
	}
	requests := host.recorded()
	if got := requests[2]; got.ifNoneMatch != "" || got.ifModifiedSince != "" {
		t.Errorf("GetWithoutValidators sent validators: %+v", got)
	}
	again := mustGet(t, client, host.jobsURL)
	if !again.NotModified || host.recorded()[3].ifNoneMatch != `"v2"` {
		t.Fatalf("subsequent Get = %+v, req = %+v; want updated validator v2", again, host.recorded()[3])
	}
}
