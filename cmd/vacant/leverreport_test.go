package main

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"vacant/internal/adapters/sources/etiquette"
)

const leverReportAliasesPath = "../../specs/003-job-model/contracts/aliases.yaml"

type stepClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *stepClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *stepClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type leverReportRequest struct {
	path      string
	userAgent string
	at        time.Time
}

type leverReportRig struct {
	deps     leverReportDeps
	clock    *stepClock
	mu       sync.Mutex
	requests []leverReportRequest
}

func leverPosting(id int, workplace, country, location string) string {
	countryJSON := "null"
	if country != "" {
		countryJSON = strconv.Quote(country)
	}
	return fmt.Sprintf(`{"id":"id-%d","text":"Secret Title %d","hostedUrl":"https://jobs.example/co/%d",`+
		`"applyUrl":"https://jobs.example/co/%d/apply","createdAt":1797589800000,`+
		`"descriptionPlain":"Secret description %d",`+
		`"categories":{"commitment":"Full-time","location":%s},`+
		`"workplaceType":%s,"country":%s}`,
		id, id, id, id, id, strconv.Quote(location), strconv.Quote(workplace), countryJSON)
}

func leverBoard(items ...string) string {
	return "[" + strings.Join(items, ",") + "]"
}

func newLeverReportRig(t *testing.T, companiesYAML string, board func(w http.ResponseWriter, r *http.Request)) *leverReportRig {
	t.Helper()
	rig := &leverReportRig{clock: &stepClock{now: time.Date(2026, time.December, 19, 9, 0, 0, 0, time.UTC)}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		rig.mu.Lock()
		rig.requests = append(rig.requests, leverReportRequest{
			path: r.URL.Path, userAgent: r.Header.Get("User-Agent"), at: rig.clock.Now(),
		})
		rig.mu.Unlock()
		board(w, r)
	}))
	t.Cleanup(server.Close)
	companiesPath := filepath.Join(t.TempDir(), "companies.yaml")
	if err := os.WriteFile(companiesPath, []byte(companiesYAML), 0o600); err != nil {
		t.Fatalf("write companies: %v", err)
	}
	sleep := func(_ context.Context, d time.Duration) error {
		rig.clock.advance(d)
		return nil
	}
	rig.deps = leverReportDeps{
		CompaniesPath: companiesPath,
		AliasesPath:   leverReportAliasesPath,
		Client:        etiquette.NewClient(etiquette.DefaultClientConfig(""), rig.clock, sleep),
		Clock:         rig.clock,
		GlobalBaseURL: server.URL,
		EUBaseURL:     server.URL,
	}
	return rig
}

func (r *leverReportRig) run(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := runLeverReport(context.Background(), args, r.deps, &stdout, &stderr)
	return stdout.String(), stderr.String(), code
}

func (r *leverReportRig) runClean(t *testing.T, args ...string) string {
	t.Helper()
	stdout, stderr, code := r.run(t, args...)
	if code != 0 || stderr != "" {
		t.Fatalf("code = %d, stderr = %q, stdout:\n%s", code, stderr, stdout)
	}
	return stdout
}

const twoCompanies = `companies:
  - product: lever
    site: alpha
    instance: global
  - product: lever
    site: beta
    instance: eu
`

func writeBoard(t *testing.T, w http.ResponseWriter, body string) {
	t.Helper()
	if written, err := w.Write([]byte(body)); err != nil || written != len(body) {
		t.Errorf("write body: %d of %d bytes: %v", written, len(body), err)
	}
}

func assertNoPostingText(t *testing.T, output string) {
	t.Helper()
	for _, forbidden := range []string{"Secret", "https://jobs.example", "jobs.example"} {
		if strings.Contains(output, forbidden) {
			t.Errorf("output holds %q, which is posting text:\n%s", forbidden, output)
		}
	}
}

func TestLeverReportPrintsOneLinePerCompanyAndOneTotalLine(t *testing.T) {
	rig := newLeverReportRig(t, twoCompanies, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v0/postings/alpha" {
			writeBoard(t, w, leverBoard(
				leverPosting(1, "remote", "BR", "Remote - Brazil"),
				leverPosting(2, "remote", "US", "Remote - United States"),
				leverPosting(3, "unspecified", "BR", "Sao Paulo"),
				leverPosting(5, "on-site", "ZZ", "Unknownland"),
			))
			return
		}
		writeBoard(t, w, leverBoard(leverPosting(4, "remote", "BR", "Remote - Brazil")))
	})

	stdout, stderr, code := rig.run(t)

	want := "site=alpha instance=global read=4 kept=2 dropped=2 country-unknown=1 remote-not-open-to-brazil=1\n" +
		"site=beta instance=eu read=1 kept=1 dropped=0\n" +
		"total companies=2 failed=0 read=5 kept=3 dropped=2 country-unknown=1 remote-not-open-to-brazil=1\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Fatalf("code = %d, stderr = %q, stdout:\n%s\nwant:\n%s", code, stderr, stdout, want)
	}
	assertNoPostingText(t, stdout)
}

func TestLeverReportShowsTheErrorOfACompanyWhoseBoardAnswers404AndRunsTheOthers(t *testing.T) {
	rig := newLeverReportRig(t, twoCompanies, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v0/postings/alpha" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		writeBoard(t, w, leverBoard(leverPosting(4, "remote", "BR", "Remote - Brazil")))
	})

	stdout := rig.runClean(t)

	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	if len(lines) != 3 {
		t.Fatalf("lines = %d, stdout:\n%s", len(lines), stdout)
	}
	if !strings.HasPrefix(lines[0], "site=alpha instance=global error=") ||
		!strings.Contains(lines[0], "lever board not found") {
		t.Errorf("first line = %q, want the error of alpha", lines[0])
	}
	if lines[1] != "site=beta instance=eu read=1 kept=1 dropped=0" {
		t.Errorf("second line = %q, want the result of beta", lines[1])
	}
	if lines[2] != "total companies=2 failed=1 read=1 kept=1 dropped=0" {
		t.Errorf("total line = %q", lines[2])
	}
}

func TestLeverReportWithLocationsShowsUpToFiveDistinctTextsForEachReasonWithTheirCount(t *testing.T) {
	var items []string
	id := 0
	add := func(workplace, country, location string, times int) {
		for range times {
			id++
			items = append(items, leverPosting(id, workplace, country, location))
		}
	}
	add("remote", "US", "Remote - United States", 3)
	add("remote", "CA", "Remote - Canada", 2)
	add("remote", "DE", "Remote - Germany", 1)
	add("remote", "FR", "Remote - France", 1)
	add("remote", "ES", "Remote - Spain", 1)
	add("remote", "IT", "Remote - Italy", 1)
	add("on-site", "ZZ", "Unknownland", 1)
	add("remote", "BR", "Remote - Brazil", 1)
	rig := newLeverReportRig(t, "companies:\n  - product: lever\n    site: alpha\n    instance: global\n",
		func(w http.ResponseWriter, _ *http.Request) { writeBoard(t, w, leverBoard(items...)) })

	stdout := rig.runClean(t, "-locations")

	want := "locations of country-unknown:\n" +
		"  1 \"Unknownland\"\n" +
		"locations of remote-not-open-to-brazil:\n" +
		"  3 \"Remote - United States\"\n" +
		"  2 \"Remote - Canada\"\n" +
		"  1 \"Remote - France\"\n" +
		"  1 \"Remote - Germany\"\n" +
		"  1 \"Remote - Italy\"\n"
	if !strings.HasSuffix(stdout, want) {
		t.Fatalf("stdout does not end with the location lines:\n%s\nwant suffix:\n%s", stdout, want)
	}
	if strings.Contains(stdout, "Spain") {
		t.Errorf("the sixth distinct text is printed:\n%s", stdout)
	}
	assertNoPostingText(t, stdout)
}

func TestLeverReportWithoutTheOptionPrintsNoLocationText(t *testing.T) {
	rig := newLeverReportRig(t, "companies:\n  - product: lever\n    site: alpha\n    instance: global\n",
		func(w http.ResponseWriter, _ *http.Request) {
			writeBoard(t, w, leverBoard(leverPosting(1, "remote", "US", "Remote - United States")))
		})

	stdout := rig.runClean(t)

	if strings.Contains(stdout, "United States") || strings.Contains(stdout, "locations of") {
		t.Fatalf("stdout holds a location text:\n%s", stdout)
	}
}

func TestLeverReportOmitsTheLocationsOfACompanyThatFailed(t *testing.T) {
	rig := newLeverReportRig(t, "companies:\n  - product: lever\n    site: alpha\n    instance: global\n",
		func(w http.ResponseWriter, _ *http.Request) {
			writeBoard(t, w, leverBoard(
				leverPosting(1, "remote", "US", "Remote - United States"),
				`{"id":"","text":"x"}`,
			))
		})

	stdout := rig.runClean(t, "-locations")

	if strings.Contains(stdout, "United States") || !strings.Contains(stdout, "error=") {
		t.Fatalf("stdout:\n%s", stdout)
	}
}

func TestLeverReportSaysWhenTheCapOfPagesWasReached(t *testing.T) {
	items := make([]string, 0, 50)
	for i := range 50 {
		items = append(items, leverPosting(i+1, "remote", "BR", "Remote - Brazil"))
	}
	page := leverBoard(items...)
	rig := newLeverReportRig(t, "companies:\n  - product: lever\n    site: alpha\n    instance: global\n",
		func(w http.ResponseWriter, _ *http.Request) { writeBoard(t, w, page) })

	stdout := rig.runClean(t)

	if !strings.Contains(stdout, "cap reached: maximum pages per company (40)") ||
		!strings.Contains(stdout, "total companies=1 failed=1") {
		t.Fatalf("stdout:\n%s", stdout)
	}
}

func TestLeverReportSendsTheUserAgentOfTheProjectAndWaitsFiveSecondsBetweenRequests(t *testing.T) {
	rig := newLeverReportRig(t, twoCompanies, func(w http.ResponseWriter, _ *http.Request) {
		writeBoard(t, w, leverBoard())
	})

	if stdout := rig.runClean(t); !strings.Contains(stdout, "total companies=2") {
		t.Fatalf("stdout:\n%s", stdout)
	}

	rig.mu.Lock()
	defer rig.mu.Unlock()
	if len(rig.requests) != 2 {
		t.Fatalf("requests = %+v, want 2", rig.requests)
	}
	for _, request := range rig.requests {
		if request.userAgent != etiquette.UserAgent("") {
			t.Errorf("User-Agent = %q, want %q", request.userAgent, etiquette.UserAgent(""))
		}
	}
	if gap := rig.requests[1].at.Sub(rig.requests[0].at); gap < 5*time.Second {
		t.Errorf("gap between requests = %s, want at least 5s", gap)
	}
}

const threeCompanies = twoCompanies + `  - product: lever
    site: gamma
    instance: global
`

func TestLeverReportWithSiteRestrictsTheReportToTheNamedCompanies(t *testing.T) {
	rig := newLeverReportRig(t, threeCompanies, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v0/postings/gamma" {
			writeBoard(t, w, leverBoard(leverPosting(1, "remote", "US", "Remote - United States")))
			return
		}
		writeBoard(t, w, leverBoard(leverPosting(2, "remote", "BR", "Remote - Brazil")))
	})

	stdout := rig.runClean(t, "-site", "gamma,alpha")

	want := "site=alpha instance=global read=1 kept=1 dropped=0\n" +
		"site=gamma instance=global read=1 kept=0 dropped=1 remote-not-open-to-brazil=1\n" +
		"total companies=2 failed=0 read=2 kept=1 dropped=1 remote-not-open-to-brazil=1\n"
	if stdout != want {
		t.Fatalf("stdout:\n%s\nwant:\n%s", stdout, want)
	}
	rig.mu.Lock()
	defer rig.mu.Unlock()
	for _, request := range rig.requests {
		if request.path == "/v0/postings/beta" {
			t.Errorf("request to beta, which was not named: %+v", rig.requests)
		}
	}
}

func TestLeverReportWithSiteCombinesWithLocationsAndCoversOnlyTheNamedCompanies(t *testing.T) {
	rig := newLeverReportRig(t, threeCompanies, func(w http.ResponseWriter, r *http.Request) {
		location := "Remote - Canada"
		if r.URL.Path == "/v0/postings/gamma" {
			location = "Remote - United States"
		}
		writeBoard(t, w, leverBoard(leverPosting(1, "remote", "US", location)))
	})

	stdout := rig.runClean(t, "-locations", "-site", "gamma")

	if !strings.Contains(stdout, "total companies=1 failed=0 read=1 kept=0 dropped=1") ||
		!strings.Contains(stdout, "  1 \"Remote - United States\"\n") || strings.Contains(stdout, "Canada") {
		t.Fatalf("stdout:\n%s", stdout)
	}
}

func TestLeverReportWithAnUnknownSiteExitsTwoPrintsTheUsageAndSendsNoRequest(t *testing.T) {
	rig := newLeverReportRig(t, threeCompanies, func(w http.ResponseWriter, _ *http.Request) {
		writeBoard(t, w, leverBoard())
	})

	stdout, stderr, code := rig.run(t, "-site", "alpha,nowhere")

	if code != 2 || stdout != "" || !strings.Contains(stderr, `"nowhere"`) ||
		!strings.Contains(stderr, "usage: vacant lever-report") {
		t.Fatalf("code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
	}
	if len(rig.requests) != 0 {
		t.Errorf("requests = %+v, want none", rig.requests)
	}
}

func TestLeverReportUsageSaysTheLocationsMustNotBePastedAndExitsZeroOnHelp(t *testing.T) {
	rig := newLeverReportRig(t, twoCompanies, func(http.ResponseWriter, *http.Request) {})

	stdout, stderr, code := rig.run(t, "-h")

	if code != 0 || stdout != "" || !strings.Contains(stderr, "-locations") ||
		!strings.Contains(stderr, "must not be pasted into an issue or a pull request") {
		t.Fatalf("code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
	}
	if len(rig.requests) != 0 {
		t.Errorf("requests = %+v, want none", rig.requests)
	}
}

func TestLeverReportRejectsAnUnknownOptionWithExitCodeTwo(t *testing.T) {
	rig := newLeverReportRig(t, twoCompanies, func(http.ResponseWriter, *http.Request) {})

	stdout, stderr, code := rig.run(t, "-unknown")

	if code != 2 || stdout != "" || !strings.Contains(stderr, "-unknown") {
		t.Fatalf("code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
	}
}

func TestLeverReportFailsWhenTheListOrTheAliasesCannotBeRead(t *testing.T) {
	rig := newLeverReportRig(t, twoCompanies, func(http.ResponseWriter, *http.Request) {})
	rig.deps.CompaniesPath = filepath.Join(t.TempDir(), "missing.yaml")
	if stdout, stderr, code := rig.run(t); code != 1 || stdout != "" || !strings.Contains(stderr, "lever companies") {
		t.Errorf("missing list: code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
	}

	rig = newLeverReportRig(t, twoCompanies, func(http.ResponseWriter, *http.Request) {})
	rig.deps.AliasesPath = filepath.Join(t.TempDir(), "missing.yaml")
	if stdout, stderr, code := rig.run(t); code != 1 || stdout != "" || !strings.Contains(stderr, "classifier aliases") {
		t.Errorf("missing aliases: code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
	}
}

func TestLeverReportStopsWhenTheContextIsCancelled(t *testing.T) {
	rig := newLeverReportRig(t, twoCompanies, func(http.ResponseWriter, *http.Request) {})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var stdout, stderr bytes.Buffer

	code := runLeverReport(ctx, nil, rig.deps, &stdout, &stderr)

	if code != 1 || !strings.Contains(stderr.String(), "canceled") {
		t.Fatalf("code = %d, stderr = %q", code, stderr.String())
	}
}

func TestLeverReportFailsWhenTheOutputCannotBeWritten(t *testing.T) {
	rig := newLeverReportRig(t, twoCompanies, func(w http.ResponseWriter, _ *http.Request) {
		writeBoard(t, w, leverBoard())
	})
	var stderr bytes.Buffer

	code := runLeverReport(context.Background(), nil, rig.deps, failingWriter{}, &stderr)

	if code != 1 || !strings.Contains(stderr.String(), "write the report") {
		t.Fatalf("code = %d, stderr = %q", code, stderr.String())
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, os.ErrClosed }

func TestTheLeverReportCommandReadsTheListOfTheWorkingFolder(t *testing.T) {
	var stdout bytes.Buffer

	code := runWithSignals([]string{leverReportCommand}, func(string) (string, bool) { return "", false }, &stdout)

	if code != 1 {
		t.Fatalf("code = %d, want 1 because the working folder of the test has no config/lever-companies.yaml", code)
	}
}

func TestMakeHelpListsTheLeverReportTargetAndDryRunShowsWhatItRuns(t *testing.T) {
	ctx := context.Background()
	help, err := exec.CommandContext(ctx, "make", "-s", "-C", "../..", "help").CombinedOutput()
	if err != nil || !strings.Contains(string(help), "lever-report") {
		t.Fatalf("make help = %q, %v; want the target lever-report", help, err)
	}

	dry, err := exec.CommandContext(ctx, "make", "-n", "-C", "../..", "lever-report", "ARGS=-locations").CombinedOutput()
	if err != nil || !strings.Contains(string(dry), "go run ./cmd/vacant lever-report -locations") {
		t.Fatalf("make -n lever-report = %q, %v", dry, err)
	}
}
