package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"vacant/internal/adapters/scheduler"
	"vacant/internal/adapters/sources/etiquette"
	"vacant/internal/adapters/sources/github"
	"vacant/internal/adapters/sources/lever"
	"vacant/internal/app"
	"vacant/internal/domain"
)

type fakeSource struct {
	name  string
	fetch func() ([]app.RawJob, error)
	mu    sync.Mutex
	calls int
}

func (s *fakeSource) Name() string { return s.name }

func (s *fakeSource) Fetch(context.Context) ([]app.RawJob, error) {
	s.mu.Lock()
	s.calls++
	s.mu.Unlock()
	return s.fetch()
}

func (s *fakeSource) fetched() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

var (
	errBoom     = errors.New("boom")
	errDisk     = errors.New("disk")
	errNoClient = errors.New("no client")
)

func emptySource(name string) *fakeSource {
	return &fakeSource{name: name, fetch: func() ([]app.RawJob, error) { return nil, nil }}
}

func failingSource(name string) *fakeSource {
	return &fakeSource{name: name, fetch: func() ([]app.RawJob, error) { return nil, errBoom }}
}

func entryOf(source *fakeSource, enabled bool) sourceEntry {
	return sourceEntry{
		Name:    source.name,
		Enabled: enabled,
		Open: func(*etiquette.Client) (sourceKit, error) {
			return sourceKit{
				Source:  source,
				Extract: func(app.RawJob) (app.Candidate, error) { return app.Candidate{}, nil },
				Policy:  domain.LanguagePolicy{},
			}, nil
		},
	}
}

type fixedClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fixedClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fixedClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type fakeSetup struct {
	record app.SetupRecord
	found  bool
	err    error
}

func (f fakeSetup) ReadSetup(context.Context) (app.SetupRecord, bool, error) {
	return f.record, f.found, f.err
}

type noRoles struct{}

func (noRoles) ListRoles(context.Context) ([]app.RoleRecord, error) { return nil, nil }

type noRepository struct{}

func (noRepository) IsPublished(context.Context, domain.Fingerprint) (bool, error) {
	return false, nil
}
func (noRepository) SaveJob(context.Context, domain.Job) error { return nil }
func (noRepository) SaveRejection(context.Context, app.RawJob, domain.RejectionReason) error {
	return nil
}
func (noRepository) RecordThread(context.Context, domain.Fingerprint, string) error { return nil }

type noPublisher struct{}

func (noPublisher) Publish(context.Context, app.Post) (string, error) { return "", nil }

func messagesFor(t *testing.T) map[string]app.Messages {
	t.Helper()
	bundles, emoji, err := loadTexts()
	if err != nil || reflect.DeepEqual(emoji, app.TagEmoji{}) {
		t.Fatalf("loadTexts: emoji table %v, error %v", emoji, err)
	}
	return bundles
}

func runCollection(
	t *testing.T, setup fakeSetup, entries []sourceEntry, cycles int,
) (string, error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	clock := &fixedClock{now: time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)}
	slept := 0
	sleep := func(_ context.Context, d time.Duration) error {
		clock.advance(d)
		slept++
		if slept > cycles {
			cancel()
		}
		return nil
	}
	var out bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&out, nil))
	err := startCollection(ctx, collectionDeps{
		Setup:      setup,
		Bundles:    messagesFor(t),
		Repository: noRepository{},
		Roles:      noRoles{},
		Publisher:  noPublisher{},
		Entries:    entries,
		Clock:      clock,
		Sleep:      scheduler.Sleep(sleep),
		Random:     func() float64 { return 0 },
		Log:        log,
	})
	return out.String(), err
}

var recorded = fakeSetup{
	record: app.SetupRecord{GuildID: "1", ForumID: "2", Locale: app.LocaleEnglish},
	found:  true,
}

func TestCollectionRunsOnlyTheEnabledSource(t *testing.T) {
	on, off := emptySource("on"), emptySource("off")

	log, err := runCollection(t, recorded, []sourceEntry{entryOf(on, true), entryOf(off, false)}, 1)

	if err != nil || strings.Contains(log, `"source":"off"`) {
		t.Fatalf("err = %v, log:\n%s; want a clean run of the enabled source only", err, log)
	}
	if on.fetched() == 0 || off.fetched() != 0 {
		t.Fatalf("fetches: enabled %d, disabled %d; want only the enabled one", on.fetched(), off.fetched())
	}
}

func TestCollectionKeepsRunningTheOtherSourcesWhenOneFails(t *testing.T) {
	bad, good := failingSource("bad"), emptySource("good")

	log, err := runCollection(t, recorded, []sourceEntry{entryOf(bad, true), entryOf(good, true)}, 2)

	if err != nil {
		t.Fatalf("startCollection: %v", err)
	}
	if bad.fetched() == 0 || good.fetched() == 0 {
		t.Fatalf("fetches: bad %d, good %d; want both to run", bad.fetched(), good.fetched())
	}
	if !strings.Contains(log, "bad") || !strings.Contains(log, `"level":"ERROR"`) {
		t.Errorf("the failure of bad is not logged:\n%s", log)
	}
}

func TestCollectionWithoutASetupRecordRunsNothingAndSaysSetupIsNeeded(t *testing.T) {
	source := emptySource("on")

	log, err := runCollection(t, fakeSetup{}, []sourceEntry{entryOf(source, true)}, 2)

	if err != nil {
		t.Fatalf("startCollection: %v", err)
	}
	if source.fetched() != 0 {
		t.Fatalf("the source ran %d times without a record", source.fetched())
	}
	if n := strings.Count(log, "/vacant setup"); n != 1 {
		t.Errorf("log names /vacant setup %d times, want 1:\n%s", n, log)
	}
}

func TestCollectionWithARecordRunsTheSource(t *testing.T) {
	source := emptySource("on")

	log, err := runCollection(t, recorded, []sourceEntry{entryOf(source, true)}, 1)

	if err != nil || source.fetched() == 0 || strings.Contains(log, "/vacant setup") {
		t.Fatalf("err = %v, fetches = %d, log:\n%s; want the source to run", err, source.fetched(), log)
	}
}

func TestCollectionStopsWithAnErrorWhenTheRecordCannotBeRead(t *testing.T) {
	source := emptySource("on")

	log, err := runCollection(t, fakeSetup{err: errDisk}, []sourceEntry{entryOf(source, true)}, 1)

	if !errors.Is(err, errDisk) || source.fetched() != 0 || strings.Contains(log, "source collected") {
		t.Fatalf("err = %v, fetches = %d, log:\n%s; want the read error and no run", err, source.fetched(), log)
	}
}

func testSourceClient() *etiquette.Client {
	return newSourceClient(systemClock{}, scheduler.SleepContext)
}

func TestTheHimalayasEntryOpensTheSourceNamedHimalayasThatDeclaresItsJobsGoneByStatusToDelete(t *testing.T) {
	var entry sourceEntry
	for _, candidate := range approvedSources() {
		if candidate.Name == "himalayas" {
			entry = candidate
		}
	}
	if entry.Open == nil || entry.Enabled {
		t.Fatalf("entry = %+v, want one with a function that opens it and its flag off", entry)
	}

	kit, err := entry.Open(testSourceClient())

	if err != nil || kit.Source == nil || kit.Source.Name() != "himalayas" {
		t.Fatalf("kit = %+v, err = %v, want the source named himalayas", kit, err)
	}
	declarer, ok := kit.Source.(app.GoneDeclarer)
	if !ok || declarer.Gone() != (app.GoneDeclaration{Mode: app.GoneByStatus, Action: app.GoneActionDelete}) {
		t.Fatalf("source = %T, want a declaration of gone by status and delete", kit.Source)
	}
}

func TestACollectionRunsTheHimalayasEntryOnlyWhenItsFlagIsOn(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		source := emptySource("himalayas")
		entry := entryOf(source, enabled)

		log, err := runCollection(t, recorded, []sourceEntry{entry}, 1)

		ran := strings.Contains(log, "source collected")
		if err != nil || ran != enabled {
			t.Errorf("enabled = %v: ran = %v, err = %v, log:\n%s", enabled, ran, err, log)
		}
	}
}

func TestTheWeWorkRemotelyEntryOpensTheSourceNamedWeWorkRemotelyThatDeclaresNoWayToTellAJobIsGone(t *testing.T) {
	var entry sourceEntry
	for _, candidate := range approvedSources() {
		if candidate.Name == "weworkremotely" {
			entry = candidate
		}
	}
	if entry.Open == nil || entry.Enabled {
		t.Fatalf("entry = %+v, want one with a function that opens it and its flag off", entry)
	}

	kit, err := entry.Open(testSourceClient())

	if err != nil || kit.Source == nil || kit.Source.Name() != "weworkremotely" {
		t.Fatalf("kit = %+v, err = %v, want the source named weworkremotely", kit, err)
	}
	declarer, ok := kit.Source.(app.GoneDeclarer)
	if !ok || declarer.Gone() != (app.GoneDeclaration{Mode: app.GoneNever, Action: app.GoneActionNone}) {
		t.Fatalf("source = %T, want a declaration of gone never", kit.Source)
	}
}

func TestACollectionRunsTheWeWorkRemotelyEntryOnlyWhenItsFlagIsOn(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		source := emptySource("weworkremotely")
		entry := entryOf(source, enabled)

		log, err := runCollection(t, recorded, []sourceEntry{entry}, 1)

		ran := strings.Contains(log, "source collected")
		if err != nil || ran != enabled {
			t.Errorf("enabled = %v: ran = %v, err = %v, log:\n%s", enabled, ran, err, log)
		}
	}
}

func TestApprovedSourcesHoldTheTwoRepositoriesJobicyHimalayasWeWorkRemotelyAndLeverInOrderAllOff(t *testing.T) {
	got := approvedSources()

	names := make([]string, 0, len(got))
	for _, entry := range got {
		names = append(names, entry.Name)
		if entry.Enabled {
			t.Errorf("%s is enabled without an extractor for its form", entry.Name)
		}
	}
	want := "github:backend-br/vagas,github:DevOps-Brasil/Vagas,jobicy,himalayas,weworkremotely,lever"
	if strings.Join(names, ",") != want {
		t.Fatalf("names = %v, want %s", names, want)
	}
}

func TestTheLeverEntryOpensTheSourceNamedLeverThatDeclaresItsJobsGoneByAbsenceToClose(t *testing.T) {
	t.Chdir("../..")
	var entry sourceEntry
	for _, candidate := range approvedSources() {
		if candidate.Name == "lever" {
			entry = candidate
		}
	}
	if entry.Open == nil || entry.Enabled {
		t.Fatalf("entry = %+v, want one with a function that opens it and its flag off", entry)
	}

	kit, err := entry.Open(testSourceClient())

	if err != nil || kit.Source == nil || kit.Source.Name() != "lever" {
		t.Fatalf("kit = %+v, err = %v, want the source named lever", kit, err)
	}
	declarer, ok := kit.Source.(app.GoneDeclarer)
	if !ok || declarer.Gone() != (app.GoneDeclaration{Mode: app.GoneByAbsence, Action: app.GoneActionClose}) {
		t.Fatalf("source = %T, want a declaration of gone by absence and close", kit.Source)
	}
}

func TestACollectionRunsTheLeverEntryOnlyWhenItsFlagIsOn(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		source := emptySource("lever")
		entry := entryOf(source, enabled)

		log, err := runCollection(t, recorded, []sourceEntry{entry}, 1)

		ran := strings.Contains(log, "source collected")
		if err != nil || ran != enabled {
			t.Errorf("enabled = %v: ran = %v, err = %v, log:\n%s", enabled, ran, err, log)
		}
	}
}

func TestOpenLeverFromFailsWithAnErrorNamingTheMalformedEntry(t *testing.T) {
	companiesPath := filepath.Join(t.TempDir(), "lever-companies.yaml")
	if err := os.WriteFile(companiesPath,
		[]byte("companies:\n  - product: lever\n    site: broken-co\n    instance: mars\n"),
		0o600); err != nil {
		t.Fatal(err)
	}
	kit, err := openLeverFrom(testSourceClient(), companiesPath, "../../specs/003-job-model/contracts/aliases.yaml")
	var cfgErr *lever.CompanyConfigError
	if !errors.As(err, &cfgErr) || !strings.Contains(cfgErr.Entry, "broken-co") || !reflect.ValueOf(kit).IsZero() {
		t.Fatalf("openLeverFrom = %+v, %v; want CompanyConfigError naming broken-co", kit, err)
	}
}

func TestTheJobicyEntryOpensTheSourceNamedJobicyThatDeclaresItsJobsGoneByStatus(t *testing.T) {
	var entry sourceEntry
	for _, candidate := range approvedSources() {
		if candidate.Name == "jobicy" {
			entry = candidate
		}
	}
	if entry.Open == nil {
		t.Fatal("the jobicy entry has no function that opens it")
	}

	kit, err := entry.Open(testSourceClient())

	if err != nil || kit.Source == nil || kit.Source.Name() != "jobicy" {
		t.Fatalf("kit = %+v, err = %v, want the source named jobicy", kit, err)
	}
	declarer, ok := kit.Source.(app.GoneDeclarer)
	if !ok || declarer.Gone() != (app.GoneDeclaration{Mode: app.GoneByStatus, Action: app.GoneActionClose}) {
		t.Fatalf("source = %T, want a declaration of gone by status and close", kit.Source)
	}
}

func TestCollectionStopsWhenAnEnabledSourceComesWithoutAnExtractor(t *testing.T) {
	entry := sourceEntry{
		Name:    "jobicy",
		Enabled: true,
		Open:    func(*etiquette.Client) (sourceKit, error) { return sourceKit{Source: emptySource("jobicy")}, nil },
	}

	log, err := runCollection(t, recorded, []sourceEntry{entry}, 1)

	if !errors.Is(err, errNoExtractor) || strings.Contains(log, "source collected") {
		t.Fatalf("err = %v, log:\n%s; want errNoExtractor and no run", err, log)
	}
}

func TestCollectionWithNoEnabledSourceSaysSoAndReturns(t *testing.T) {
	log, err := runCollection(t, recorded, []sourceEntry{entryOf(emptySource("off"), false)}, 1)

	if err != nil || !strings.Contains(log, "no source is enabled") {
		t.Fatalf("err = %v, log:\n%s; want the no-source line", err, log)
	}
}

func TestCollectionStopsWhenAnEnabledSourceCannotBeOpened(t *testing.T) {
	broken := sourceEntry{
		Name:    "broken",
		Enabled: true,
		Open:    func(*etiquette.Client) (sourceKit, error) { return sourceKit{}, errNoClient },
	}

	log, err := runCollection(t, recorded, []sourceEntry{broken}, 1)

	if !errors.Is(err, errNoClient) || strings.Contains(log, "source collected") {
		t.Fatalf("err = %v, log:\n%s; want the open error and no run", err, log)
	}
}

func TestCollectionStopsWhenTheRecordedLocaleHasNoBundle(t *testing.T) {
	odd := fakeSetup{record: app.SetupRecord{GuildID: "1", ForumID: "2", Locale: "xx"}, found: true}

	source := emptySource("on")

	log, err := runCollection(t, odd, []sourceEntry{entryOf(source, true)}, 1)

	if err == nil || source.fetched() != 0 || strings.Contains(log, "source collected") {
		t.Fatalf("err = %v, fetches = %d; want a missing bundle error and no run", err, source.fetched())
	}
}

func TestSystemClockTellsTheTimeNow(t *testing.T) {
	if (systemClock{}).Now().IsZero() {
		t.Fatal("the system clock returned the zero time")
	}
}

type recordedHostHit struct {
	path      string
	userAgent string
	at        time.Time
}

func startRecordedHost(t *testing.T, clock *fixedClock) (*httptest.Server, *[]recordedHostHit, *sync.Mutex) {
	t.Helper()
	var mu sync.Mutex
	var hits []recordedHostHit
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits = append(hits, recordedHostHit{
			path:      r.URL.Path,
			userAgent: r.Header.Get("User-Agent"),
			at:        clock.Now(),
		})
		mu.Unlock()
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		body := []byte("[]")
		if n, err := w.Write(body); err != nil || n != len(body) {
			t.Errorf("write response: %d of %d bytes: %v", n, len(body), err)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &hits, &mu
}

func githubEntry(baseURL, repo string, clock app.Clock) sourceEntry {
	return sourceEntry{
		Name:    "github:org/" + repo,
		Enabled: true,
		Open: func(client *etiquette.Client) (sourceKit, error) {
			source, err := github.NewSource(client, github.Config{
				BaseURL: baseURL,
				Owner:   "org",
				Repo:    repo,
				Clock:   clock,
			})
			if err != nil {
				return sourceKit{}, fmt.Errorf("open github source: %w", err)
			}
			return sourceKit{
				Source:  source,
				Extract: func(app.RawJob) (app.Candidate, error) { return app.Candidate{}, nil },
			}, nil
		},
	}
}

func TestCollectionBuildsOneClientAndPassesItToEveryEnabledOpener(t *testing.T) {
	var opened []*etiquette.Client
	entry := func(name string, enabled bool) sourceEntry {
		return sourceEntry{
			Name:    name,
			Enabled: enabled,
			Open: func(client *etiquette.Client) (sourceKit, error) {
				opened = append(opened, client)
				return sourceKit{
					Source:  emptySource(name),
					Extract: func(app.RawJob) (app.Candidate, error) { return app.Candidate{}, nil },
				}, nil
			},
		}
	}

	log, err := runCollection(t, recorded, []sourceEntry{
		entry("first", true),
		entry("skipped", false),
		entry("second", true),
	}, 1)

	if err != nil || strings.Contains(log, `"source":"skipped"`) {
		t.Fatalf("err = %v, log:\n%s; want a clean run of the enabled sources", err, log)
	}
	if len(opened) != 2 || opened[0] == nil || opened[0] != opened[1] {
		t.Fatalf("opened clients = %v, want two identical non-nil clients", opened)
	}
}

func runHostCollection(
	t *testing.T, makeEntries func(baseURL string, clock app.Clock) []sourceEntry, minHits int,
) []recordedHostHit {
	t.Helper()
	clock := &fixedClock{now: time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)}
	srv, hits, mu := startRecordedHost(t, clock)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sleeps := 0
	sleep := func(_ context.Context, d time.Duration) error {
		clock.advance(d)
		sleeps++
		mu.Lock()
		done := len(*hits) >= minHits || sleeps > 10
		mu.Unlock()
		if done {
			cancel()
		}
		return nil
	}
	var out bytes.Buffer
	err := startCollection(ctx, collectionDeps{
		Setup:      recorded,
		Bundles:    messagesFor(t),
		Repository: noRepository{},
		Roles:      noRoles{},
		Publisher:  noPublisher{},
		Entries:    makeEntries(srv.URL, clock),
		Clock:      clock,
		Sleep:      scheduler.Sleep(sleep),
		Random:     func() float64 { return 0 },
		Log:        slog.New(slog.NewJSONHandler(&out, nil)),
	})
	if err != nil {
		t.Fatalf("startCollection: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	return append([]recordedHostHit(nil), *hits...)
}

func TestCollectionSpacesRequestsFiveSecondsApartAcrossTwoSourcesOnOneHost(t *testing.T) {
	got := runHostCollection(t, func(baseURL string, clock app.Clock) []sourceEntry {
		return []sourceEntry{
			githubEntry(baseURL, "first", clock),
			githubEntry(baseURL, "second", clock),
		}
	}, 3)

	if len(got) != 3 {
		t.Fatalf("requests = %+v, want 3 requests (/robots.txt and two sources)", got)
	}
	for i := 1; i < len(got); i++ {
		if gap := got[i].at.Sub(got[i-1].at); gap < 5*time.Second {
			t.Errorf("request %d (%s) went %v after %d (%s), want at least 5s",
				i, got[i].path, gap, i-1, got[i-1].path)
		}
	}
}

func TestCollectionSetsUserAgentFromBuildVersion(t *testing.T) {
	t.Run("default dev", func(t *testing.T) {
		got := runHostCollection(t, func(baseURL string, clock app.Clock) []sourceEntry {
			return []sourceEntry{githubEntry(baseURL, "repo", clock)}
		}, 2)

		if len(got) != 2 {
			t.Fatalf("requests = %+v, want 2 requests", got)
		}
		want := etiquette.UserAgent("dev")
		for _, hit := range got {
			if hit.userAgent != want || !strings.HasPrefix(hit.userAgent, "Vacant/dev ") {
				t.Errorf("User-Agent on %s = %q, want %q", hit.path, hit.userAgent, want)
			}
		}
	})

	t.Run("set to 1.2.3", func(t *testing.T) {
		previous := version
		version = "1.2.3"
		t.Cleanup(func() { version = previous })

		got := runHostCollection(t, func(baseURL string, clock app.Clock) []sourceEntry {
			return []sourceEntry{githubEntry(baseURL, "repo", clock)}
		}, 2)

		if len(got) != 2 {
			t.Fatalf("requests = %+v, want 2 requests", got)
		}
		want := etiquette.UserAgent("1.2.3")
		for _, hit := range got {
			if hit.userAgent != want || !strings.HasPrefix(hit.userAgent, "Vacant/1.2.3 ") {
				t.Errorf("User-Agent on %s = %q, want %q", hit.path, hit.userAgent, want)
			}
		}
	})
}
