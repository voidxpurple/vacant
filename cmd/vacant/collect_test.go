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
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"vacant/internal/adapters/scheduler"
	"vacant/internal/adapters/sources/etiquette"
	"vacant/internal/adapters/sources/github"
	"vacant/internal/adapters/sources/lever"
	"vacant/internal/adapters/storage"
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

type noRepository struct{}

func (noRepository) IsDuplicate(context.Context, domain.Fingerprint) (bool, error) {
	return false, nil
}
func (noRepository) RecordListed(context.Context, domain.Fingerprint) (int, error) {
	return 0, nil
}
func (noRepository) SaveJob(context.Context, domain.Job) error { return nil }
func (noRepository) SavePending(context.Context, domain.Job, []domain.Framework) error {
	return nil
}
func (noRepository) PendingJobs(context.Context, string) ([]app.PendingJob, error) {
	return nil, nil
}
func (noRepository) SaveRejection(context.Context, app.RawJob, domain.RejectionReason) (bool, error) {
	return false, nil
}
func (noRepository) RecordThread(context.Context, domain.Fingerprint, string) (int, error) {
	return 0, nil
}

type noPublisher struct{}

func (noPublisher) Publish(context.Context, app.Post) (string, error) { return "", nil }

type memoryRuns map[string]time.Time

func (m memoryRuns) ReadLastRun(_ context.Context, source string) (time.Time, bool, error) {
	at, found := m[source]
	return at, found, nil
}

func (m memoryRuns) RecordLastRun(_ context.Context, source string, at time.Time) error {
	m[source] = at
	return nil
}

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
		Publisher:  noPublisher{},
		Entries:    entries,
		Clock:      clock,
		Sleep:      scheduler.Sleep(sleep),
		Random:     func() float64 { return 0 },
		LastRuns:   memoryRuns{},
		Log:        log,
	})
	return out.String(), err
}

func TestCollectionTakesTheFirstRunFromTheLastRecordedRun(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	clock := &fixedClock{now: now}
	lastRuns := memoryRuns{"on": now.Add(-10 * time.Minute)}
	var waits []time.Duration
	sleep := func(_ context.Context, d time.Duration) error {
		waits = append(waits, d)
		cancel()
		return nil
	}
	source := emptySource("on")

	err := startCollection(ctx, collectionDeps{
		Setup:      recorded,
		Bundles:    messagesFor(t),
		Repository: noRepository{},
		Publisher:  noPublisher{},
		Entries:    []sourceEntry{entryOf(source, true)},
		Clock:      clock,
		Sleep:      scheduler.Sleep(sleep),
		Random:     func() float64 { return 0 },
		LastRuns:   lastRuns,
		Log:        slog.New(slog.DiscardHandler),
	})

	if err != nil || source.fetched() != 0 || !slices.Equal(waits, []time.Duration{50 * time.Minute}) {
		t.Fatalf("err = %v, fetches = %d, waits = %v; want one wait of 50m and no fetch", err, source.fetched(), waits)
	}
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
	t.Chdir("../..")
	var entry sourceEntry
	for _, candidate := range approvedSources() {
		if candidate.Name == "himalayas" {
			entry = candidate
		}
	}
	if entry.Open == nil || !entry.Enabled {
		t.Fatalf("entry = %+v, want one with a function that opens it and enabled", entry)
	}

	kit, err := entry.Open(testSourceClient())

	if err != nil || kit.Source == nil || kit.Source.Name() != "himalayas" {
		t.Fatalf("kit = %+v, err = %v, want the source named himalayas", kit, err)
	}
	if kit.Extract == nil || reflect.ValueOf(kit.Policy).IsZero() {
		t.Fatalf("kit = %+v, want extractor and language policy", kit)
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
	t.Chdir("../..")
	var entry sourceEntry
	for _, candidate := range approvedSources() {
		if candidate.Name == "weworkremotely" {
			entry = candidate
		}
	}
	if entry.Open == nil || !entry.Enabled {
		t.Fatalf("entry = %+v, want one with a function that opens it and enabled", entry)
	}

	kit, err := entry.Open(testSourceClient())

	if err != nil || kit.Source == nil || kit.Source.Name() != "weworkremotely" {
		t.Fatalf("kit = %+v, err = %v, want the source named weworkremotely", kit, err)
	}
	if kit.Extract == nil || reflect.ValueOf(kit.Policy).IsZero() {
		t.Fatalf("kit = %+v, want extractor and language policy", kit)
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

var (
	errEntryDisabledWithExtractor = errors.New("entry has an opener and an extractor while disabled")
	errEntryEnabledWithoutOpener  = errors.New("entry is enabled without an opener")
	errEntryEnabledWithoutExtract = errors.New("entry is enabled without an extractor")
)

func checkApprovedSourceStates(entries []sourceEntry, client *etiquette.Client) error {
	for _, entry := range entries {
		if entry.Open == nil {
			if entry.Enabled {
				return fmt.Errorf("%s: %w", entry.Name, errEntryEnabledWithoutOpener)
			}
			continue
		}
		kit, err := entry.Open(client)
		if err != nil {
			return fmt.Errorf("open %s: %w", entry.Name, err)
		}
		hasExtractor := kit.Source != nil && kit.Extract != nil
		if hasExtractor && !entry.Enabled {
			return fmt.Errorf("%s: %w", entry.Name, errEntryDisabledWithExtractor)
		}
		if !hasExtractor && entry.Enabled {
			return fmt.Errorf("%s: %w", entry.Name, errEntryEnabledWithoutExtract)
		}
	}
	return nil
}

func TestApprovedSourcesHoldTheSourcesInOrderAndEnableEveryEntryWithAnExtractor(t *testing.T) {
	t.Chdir("../..")
	got := approvedSources()

	names := make([]string, 0, len(got))
	var enabled []string
	for _, entry := range got {
		names = append(names, entry.Name)
		if entry.Enabled {
			enabled = append(enabled, entry.Name)
		}
	}
	want := "github:backend-br/vagas,github:DevOps-Brasil/Vagas,github:frontendbr/vagas,jobicy,himalayas,weworkremotely,lever"
	if strings.Join(names, ",") != want {
		t.Fatalf("names = %v, want %s", names, want)
	}
	if err := checkApprovedSourceStates(got, testSourceClient()); err != nil {
		t.Fatalf("checkApprovedSourceStates: %v", err)
	}
	if strings.Join(enabled, ",") != want {
		t.Fatalf("enabled = %v, want %s", enabled, want)
	}
}

func TestSourceOptionsNameEveryApprovedSourceForTheMembers(t *testing.T) {
	want := []app.SourceOption{
		{Name: "github:backend-br/vagas", Label: "Back-End Brasil (GitHub)"},
		{Name: "github:DevOps-Brasil/Vagas", Label: "DevOps Brasil (GitHub)"},
		{Name: "github:frontendbr/vagas", Label: "Front-end Brasil (GitHub)"},
		{Name: "jobicy", Label: "Jobicy"},
		{Name: "himalayas", Label: "Himalayas"},
		{Name: "weworkremotely", Label: "We Work Remotely"},
		{Name: "lever", Label: "Lever"},
	}

	got := sourceOptions(approvedSources())

	if !slices.Equal(got, want) {
		t.Fatalf("sourceOptions = %+v, want %+v", got, want)
	}
	store := storage.NewMemberFilterRepository(nil, &fixedClock{})
	notify, err := app.NewNotify(store, noDMSender{}, messagesFor(t), domain.LanguagePolicy{}, got, nil)
	if err != nil || !slices.Equal(notify.Sources(), want) {
		t.Fatalf("NewNotify = (%v, %v), want it to take every approved source", notify, err)
	}
}

func TestCheckApprovedSourceStatesFailsOnDisabledExtractorOrEnabledWithoutOpenerOrExtractor(t *testing.T) {
	client := testSourceClient()
	cases := map[string]struct {
		entry   sourceEntry
		wantErr error
	}{
		"disabled with opener and extractor": {
			entry:   entryOf(emptySource("with-extractor"), false),
			wantErr: errEntryDisabledWithExtractor,
		},
		"enabled without opener": {
			entry:   sourceEntry{Name: "no-opener", Enabled: true},
			wantErr: errEntryEnabledWithoutOpener,
		},
		"enabled without extractor": {
			entry: sourceEntry{
				Name:    "no-extractor",
				Enabled: true,
				Open:    func(*etiquette.Client) (sourceKit, error) { return sourceKit{Source: emptySource("no-extractor")}, nil },
			},
			wantErr: errEntryEnabledWithoutExtract,
		},
		"open error": {
			entry: sourceEntry{
				Name:    "broken",
				Enabled: false,
				Open:    func(*etiquette.Client) (sourceKit, error) { return sourceKit{}, errNoClient },
			},
			wantErr: errNoClient,
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			err := checkApprovedSourceStates([]sourceEntry{c.entry}, client)
			if !errors.Is(err, c.wantErr) {
				t.Fatalf("checkApprovedSourceStates = %v, want %v", err, c.wantErr)
			}
		})
	}
}

func TestApprovedSourcesOpenEveryEnabledEntryWithoutError(t *testing.T) {
	t.Chdir("../..")
	client := testSourceClient()
	opened := 0
	for _, entry := range approvedSources() {
		if !entry.Enabled {
			continue
		}
		if entry.Open == nil {
			t.Fatalf("%s is enabled with no opener", entry.Name)
		}
		kit, err := entry.Open(client)
		if err != nil {
			t.Fatalf("open %s: %v", entry.Name, err)
		}
		if kit.Source == nil || kit.Source.Name() != entry.Name {
			t.Fatalf("%s opened source = %v, want name %s", entry.Name, kit.Source, entry.Name)
		}
		if kit.Extract == nil {
			t.Fatalf("%s opened without an extractor", entry.Name)
		}
		if reflect.ValueOf(kit.Policy).IsZero() {
			t.Fatalf("%s opened with a zero language policy", entry.Name)
		}
		opened++
	}
	if opened == 0 {
		t.Fatal("approvedSources has no enabled entry")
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
	if entry.Open == nil || !entry.Enabled {
		t.Fatalf("entry = %+v, want one with a function that opens it and enabled", entry)
	}

	kit, err := entry.Open(testSourceClient())

	if err != nil || kit.Source == nil || kit.Source.Name() != "lever" {
		t.Fatalf("kit = %+v, err = %v, want the source named lever", kit, err)
	}
	if kit.Extract == nil || reflect.ValueOf(kit.Policy).IsZero() {
		t.Fatalf("kit = %+v, want extractor and language policy", kit)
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
	kit, err := openLeverFrom(
		testSourceClient(), "", "", companiesPath,
		"../../specs/003-job-model/contracts/aliases.yaml",
		"../../specs/003-job-model/contracts/language-policy.yaml",
		systemClock{},
	)
	var cfgErr *lever.CompanyConfigError
	if !errors.As(err, &cfgErr) || !strings.Contains(cfgErr.Entry, "broken-co") || !reflect.ValueOf(kit).IsZero() {
		t.Fatalf("openLeverFrom = %+v, %v; want CompanyConfigError naming broken-co", kit, err)
	}
}

func TestTheJobicyEntryOpensTheSourceNamedJobicyThatDeclaresItsJobsGoneByStatus(t *testing.T) {
	t.Chdir("../..")
	var entry sourceEntry
	for _, candidate := range approvedSources() {
		if candidate.Name == "jobicy" {
			entry = candidate
		}
	}
	if entry.Open == nil || !entry.Enabled {
		t.Fatalf("entry = %+v, want one with a function that opens it and enabled", entry)
	}

	kit, err := entry.Open(testSourceClient())

	if err != nil || kit.Source == nil || kit.Source.Name() != "jobicy" {
		t.Fatalf("kit = %+v, err = %v, want the source named jobicy", kit, err)
	}
	if kit.Extract == nil || reflect.ValueOf(kit.Policy).IsZero() {
		t.Fatalf("kit = %+v, want extractor and language policy", kit)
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
		Publisher:  noPublisher{},
		Entries:    makeEntries(srv.URL, clock),
		Clock:      clock,
		Sleep:      scheduler.Sleep(sleep),
		Random:     func() float64 { return 0 },
		LastRuns:   memoryRuns{},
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

func TestTheBackendBREntryIsEnabledAndOpensItsSourceAndExtractor(t *testing.T) {
	t.Chdir("../..")
	var entry sourceEntry
	for _, candidate := range approvedSources() {
		if candidate.Name == "github:backend-br/vagas" {
			entry = candidate
		}
	}
	if entry.Open == nil || !entry.Enabled {
		t.Fatalf("entry = %+v, want Open set and Enabled true", entry)
	}

	kit, err := entry.Open(testSourceClient())

	if err != nil || kit.Source == nil || kit.Source.Name() != "github:backend-br/vagas" || kit.Extract == nil {
		t.Fatalf("kit = %+v, err = %v, want source github:backend-br/vagas with an extractor", kit, err)
	}
	if reflect.ValueOf(kit.Policy).IsZero() {
		t.Fatal("kit.Policy is zero, want the loaded language policy")
	}

	wrapped := sourceEntry{
		Name:    entry.Name,
		Enabled: true,
		Open: func(*etiquette.Client) (sourceKit, error) {
			return sourceKit{Source: emptySource(entry.Name), Extract: kit.Extract, Policy: kit.Policy}, nil
		},
	}
	log, err := runCollection(t, recorded, []sourceEntry{wrapped}, 1)
	if err != nil || errors.Is(err, errNoExtractor) || !strings.Contains(log, `"source":"github:backend-br/vagas"`) {
		t.Fatalf("runCollection err = %v, log:\n%s; want collection without errNoExtractor", err, log)
	}
}

type recordingRepository struct {
	mu         sync.Mutex
	jobs       map[domain.Fingerprint]domain.Job
	threads    map[domain.Fingerprint]string
	rejections []domain.RejectionReason
}

func newRecordingRepository() *recordingRepository {
	return &recordingRepository{
		jobs:    map[domain.Fingerprint]domain.Job{},
		threads: map[domain.Fingerprint]string{},
	}
}

func (r *recordingRepository) IsDuplicate(_ context.Context, fp domain.Fingerprint) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.threads[fp]
	return ok, nil
}

func (r *recordingRepository) RecordListed(context.Context, domain.Fingerprint) (int, error) {
	return 0, nil
}

func (r *recordingRepository) SaveJob(ctx context.Context, job domain.Job) error {
	return r.SavePending(ctx, job, nil)
}

func (r *recordingRepository) SavePending(_ context.Context, job domain.Job, _ []domain.Framework) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.jobs[job.Fingerprint()] = job
	return nil
}

func (r *recordingRepository) PendingJobs(context.Context, string) ([]app.PendingJob, error) {
	return nil, nil
}

func (r *recordingRepository) SaveRejection(_ context.Context, _ app.RawJob, reason domain.RejectionReason) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rejections = append(r.rejections, reason)
	return true, nil
}

func (r *recordingRepository) RecordThread(_ context.Context, fp domain.Fingerprint, threadID string) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.threads[fp] = threadID
	return 0, nil
}

func (r *recordingRepository) stats() (int, int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.threads), len(r.rejections)
}

type recordingPublisher struct {
	mu    sync.Mutex
	posts []app.Post
}

func (p *recordingPublisher) Publish(_ context.Context, post app.Post) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.posts = append(p.posts, post)
	return fmt.Sprintf("thread-%d", len(p.posts)), nil
}

func (p *recordingPublisher) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.posts)
}

func TestOpenBackendBRFromRunsCollectionAgainstLocalServer(t *testing.T) {
	t.Chdir("../..")
	fixture, err := os.ReadFile("internal/adapters/sources/github/testdata/backendbr-issues.json")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var mu sync.Mutex
	issuesServed := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if written, writeErr := w.Write(fixture); writeErr != nil || written != len(fixture) {
			t.Errorf("write fixture: %d of %d bytes: %v", written, len(fixture), writeErr)
		}
		mu.Lock()
		issuesServed = true
		mu.Unlock()
	}))
	defer srv.Close()

	repo := newRecordingRepository()
	pub := &recordingPublisher{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	clock := &fixedClock{now: time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)}
	sleeps := 0
	sleep := func(_ context.Context, d time.Duration) error {
		clock.advance(d)
		sleeps++
		mu.Lock()
		done := issuesServed
		mu.Unlock()
		if done || sleeps > 10 {
			cancel()
		}
		return nil
	}
	entry := sourceEntry{
		Name:    "github:backend-br/vagas",
		Enabled: true,
		Open: func(client *etiquette.Client) (sourceKit, error) {
			return openBackendBRFrom(client, srv.URL, classifierAliasesPath, languagePolicyPath, clock)
		},
	}
	var out bytes.Buffer
	err = startCollection(ctx, collectionDeps{
		Setup:      recorded,
		Bundles:    messagesFor(t),
		Repository: repo,
		Publisher:  pub,
		Entries:    []sourceEntry{entry},
		Clock:      clock,
		Sleep:      scheduler.Sleep(sleep),
		Random:     func() float64 { return 0 },
		LastRuns:   memoryRuns{},
		Log:        slog.New(slog.NewJSONHandler(&out, nil)),
	})

	if err != nil || errors.Is(err, errNoExtractor) {
		t.Fatalf("startCollection err = %v, log:\n%s", err, out.String())
	}
	published, rejected := repo.stats()
	if pub.count() != 2 || published != 2 || rejected != 1 {
		t.Fatalf("posts = %d, published = %d, rejected = %d; want 2 published and 1 rejected (English form)",
			pub.count(), published, rejected)
	}
}

func TestOpenBackendBRFromRejectsMissingContractsAndInvalidConfig(t *testing.T) {
	t.Chdir("../..")
	badFile := filepath.Join(t.TempDir(), "broken.yaml")
	if err := os.WriteFile(badFile, []byte("not: [valid"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, call := range map[string]func() (sourceKit, error){
		"missing aliases": func() (sourceKit, error) {
			return openBackendBRFrom(testSourceClient(), githubBaseURL, "no/such/aliases.yaml", languagePolicyPath, systemClock{})
		},
		"broken aliases": func() (sourceKit, error) {
			return openBackendBRFrom(testSourceClient(), githubBaseURL, badFile, languagePolicyPath, systemClock{})
		},
		"missing policy": func() (sourceKit, error) {
			return openBackendBRFrom(testSourceClient(), githubBaseURL, classifierAliasesPath, "no/such/policy.yaml", systemClock{})
		},
		"empty baseURL": func() (sourceKit, error) {
			return openBackendBRFrom(testSourceClient(), "", classifierAliasesPath, languagePolicyPath, systemClock{})
		},
	} {
		t.Run(name, func(t *testing.T) {
			kit, err := call()
			if err == nil || !reflect.ValueOf(kit).IsZero() {
				t.Fatalf("%s = (%+v, %v), want zero kit and error", name, kit, err)
			}
		})
	}
}

func TestTheDevOpsBrasilEntryIsEnabledAndOpensItsSourceAndExtractor(t *testing.T) {
	t.Chdir("../..")
	var entry sourceEntry
	for _, candidate := range approvedSources() {
		if candidate.Name == "github:DevOps-Brasil/Vagas" {
			entry = candidate
		}
	}
	if entry.Open == nil || !entry.Enabled {
		t.Fatalf("entry = %+v, want Open set and Enabled true", entry)
	}

	kit, err := entry.Open(testSourceClient())

	if err != nil || kit.Source == nil || kit.Source.Name() != "github:DevOps-Brasil/Vagas" || kit.Extract == nil {
		t.Fatalf("kit = %+v, err = %v, want source github:DevOps-Brasil/Vagas with an extractor", kit, err)
	}
	if reflect.ValueOf(kit.Policy).IsZero() {
		t.Fatal("kit.Policy is zero, want the loaded language policy")
	}

	wrapped := sourceEntry{
		Name:    entry.Name,
		Enabled: true,
		Open: func(*etiquette.Client) (sourceKit, error) {
			return sourceKit{Source: emptySource(entry.Name), Extract: kit.Extract, Policy: kit.Policy}, nil
		},
	}
	log, err := runCollection(t, recorded, []sourceEntry{wrapped}, 1)
	if err != nil || errors.Is(err, errNoExtractor) || !strings.Contains(log, `"source":"github:DevOps-Brasil/Vagas"`) {
		t.Fatalf("runCollection err = %v, log:\n%s; want collection without errNoExtractor", err, log)
	}
}

func TestOpenDevOpsBrasilFromRunsCollectionAgainstLocalServer(t *testing.T) {
	t.Chdir("../..")
	fixture, err := os.ReadFile("internal/adapters/sources/github/testdata/devopsbrasil-issues.json")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var mu sync.Mutex
	issuesServed := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if written, writeErr := w.Write(fixture); writeErr != nil || written != len(fixture) {
			t.Errorf("write fixture: %d of %d bytes: %v", written, len(fixture), writeErr)
		}
		mu.Lock()
		issuesServed = true
		mu.Unlock()
	}))
	defer srv.Close()

	repo := newRecordingRepository()
	pub := &recordingPublisher{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	clock := &fixedClock{now: time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)}
	sleeps := 0
	sleep := func(_ context.Context, d time.Duration) error {
		clock.advance(d)
		sleeps++
		mu.Lock()
		done := issuesServed
		mu.Unlock()
		if done || sleeps > 10 {
			cancel()
		}
		return nil
	}
	entry := sourceEntry{
		Name:    "github:DevOps-Brasil/Vagas",
		Enabled: true,
		Open: func(client *etiquette.Client) (sourceKit, error) {
			return openDevOpsBrasilFrom(client, srv.URL, classifierAliasesPath, languagePolicyPath, clock)
		},
	}
	var out bytes.Buffer
	err = startCollection(ctx, collectionDeps{
		Setup:      recorded,
		Bundles:    messagesFor(t),
		Repository: repo,
		Publisher:  pub,
		Entries:    []sourceEntry{entry},
		Clock:      clock,
		Sleep:      scheduler.Sleep(sleep),
		Random:     func() float64 { return 0 },
		LastRuns:   memoryRuns{},
		Log:        slog.New(slog.NewJSONHandler(&out, nil)),
	})

	if err != nil || errors.Is(err, errNoExtractor) {
		t.Fatalf("startCollection err = %v, log:\n%s", err, out.String())
	}
	published, rejected := repo.stats()
	if pub.count() != 3 || published != 3 || rejected != 0 {
		t.Fatalf("posts = %d, published = %d, rejected = %d; want 3 published and 0 rejected",
			pub.count(), published, rejected)
	}
}

func TestOpenDevOpsBrasilFromRejectsMissingContractsAndInvalidConfig(t *testing.T) {
	t.Chdir("../..")
	badFile := filepath.Join(t.TempDir(), "broken.yaml")
	if err := os.WriteFile(badFile, []byte("not: [valid"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, call := range map[string]func() (sourceKit, error){
		"missing aliases": func() (sourceKit, error) {
			return openDevOpsBrasilFrom(testSourceClient(), githubBaseURL, "no/such/aliases.yaml", languagePolicyPath, systemClock{})
		},
		"broken aliases": func() (sourceKit, error) {
			return openDevOpsBrasilFrom(testSourceClient(), githubBaseURL, badFile, languagePolicyPath, systemClock{})
		},
		"missing policy": func() (sourceKit, error) {
			return openDevOpsBrasilFrom(testSourceClient(), githubBaseURL, classifierAliasesPath, "no/such/policy.yaml", systemClock{})
		},
		"empty baseURL": func() (sourceKit, error) {
			return openDevOpsBrasilFrom(testSourceClient(), "", classifierAliasesPath, languagePolicyPath, systemClock{})
		},
	} {
		t.Run(name, func(t *testing.T) {
			kit, err := call()
			if err == nil || !reflect.ValueOf(kit).IsZero() {
				t.Fatalf("%s = (%+v, %v), want zero kit and error", name, kit, err)
			}
		})
	}
}

func TestOpenFrontendBRFromPublishesTheReadablePostsAndRejectsTheStaleOne(t *testing.T) {
	t.Chdir("../..")
	fixture, err := os.ReadFile("internal/adapters/sources/github/testdata/frontendbr-issues.json")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var issuesServed atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/frontendbr/vagas/issues" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if written, writeErr := w.Write(fixture); writeErr != nil || written != len(fixture) {
			t.Errorf("write fixture: %d of %d bytes: %v", written, len(fixture), writeErr)
		}
		issuesServed.Store(true)
	}))
	defer srv.Close()

	repo := newRecordingRepository()
	pub := &recordingPublisher{}
	clock := &fixedClock{now: time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)}
	sleeps := 0
	var out bytes.Buffer
	err = startCollection(ctx, collectionDeps{
		Setup:      recorded,
		Bundles:    messagesFor(t),
		Repository: repo,
		Publisher:  pub,
		Entries: []sourceEntry{{
			Name:    "github:frontendbr/vagas",
			Enabled: true,
			Open: func(client *etiquette.Client) (sourceKit, error) {
				return openFrontendBRFrom(client, srv.URL, classifierAliasesPath, languagePolicyPath, clock)
			},
		}},
		Clock: clock,
		Sleep: func(_ context.Context, d time.Duration) error {
			clock.advance(d)
			sleeps++
			if issuesServed.Load() || sleeps > 10 {
				cancel()
			}
			return nil
		},
		Random:   func() float64 { return 0 },
		LastRuns: memoryRuns{},
		Log:      slog.New(slog.NewJSONHandler(&out, nil)),
	})

	if err != nil {
		t.Fatalf("startCollection err = %v, log:\n%s", err, out.String())
	}
	published, rejected := repo.stats()
	if pub.count() != 3 || published != 3 || rejected != 2 {
		t.Fatalf("posts = %d, published = %d, rejected = %d; want 3 published and 2 rejected; log:\n%s",
			pub.count(), published, rejected, out.String())
	}
	want := []domain.RejectionReason{domain.ReasonTitleMissing, domain.ReasonStale}
	if !slices.Equal(repo.rejections, want) {
		t.Fatalf("rejections = %v, want %v", repo.rejections, want)
	}
}

func TestOpenFrontendBRFromRejectsMissingContractsAndInvalidConfig(t *testing.T) {
	t.Chdir("../..")
	for name, c := range map[string]struct{ baseURL, aliases, policy string }{
		"missing aliases": {githubBaseURL, "no/such/aliases.yaml", languagePolicyPath},
		"missing policy":  {githubBaseURL, classifierAliasesPath, "no/such/policy.yaml"},
		"empty baseURL":   {"", classifierAliasesPath, languagePolicyPath},
	} {
		t.Run(name, func(t *testing.T) {
			kit, err := openFrontendBRFrom(testSourceClient(), c.baseURL, c.aliases, c.policy, systemClock{})
			if err == nil || !reflect.ValueOf(kit).IsZero() {
				t.Fatalf("%s = (%+v, %v), want zero kit and error", name, kit, err)
			}
		})
	}
}

func TestOpenJobicyFromExtractsAndPublishesWithSourceCredit(t *testing.T) {
	t.Chdir("../..")
	feed := `{
		"jobs": [
			{
				"id": 910001,
				"url": "https://jobs.example/jobs/910001-senior-backend",
				"jobTitle": "Backend Engineer (Go)",
				"companyName": "Example Corp",
				"jobIndustry": ["Software Engineering"],
				"jobType": ["Contractor"],
				"jobGeo": "LATAM",
				"jobLevel": "Senior",
				"jobExcerpt": "We are looking for a Go engineer to join our backend team and build services.",
				"pubDate": "2026-12-18T10:30:00+00:00",
				"salaryMin": 60000,
				"salaryMax": 90000,
				"salaryCurrency": "USD",
				"salaryPeriod": "yearly"
			},
			{
				"id": 910002,
				"url": "https://jobs.example/jobs/910002-platform-weekly",
				"jobTitle": "Platform Engineer (Go)",
				"companyName": "Example Two",
				"jobIndustry": ["DevOps & Infrastructure"],
				"jobType": ["B2B"],
				"jobGeo": "Anywhere",
				"jobLevel": "Mid",
				"jobExcerpt": "We are looking for a Go engineer to join our platform team and build tools.",
				"pubDate": "2026-12-18T09:00:00+00:00",
				"salaryMin": 1000,
				"salaryMax": 1500,
				"salaryCurrency": "USD",
				"salaryPeriod": "weekly"
			},
			{
				"id": 910003,
				"url": "https://jobs.example/jobs/910003-no-salary",
				"jobTitle": "Junior Security Engineer",
				"companyName": "Example Three",
				"jobIndustry": ["Software Engineering"],
				"jobType": ["PJ"],
				"jobGeo": "LATAM",
				"jobLevel": "Junior",
				"jobExcerpt": "We are looking for an engineer to join our team and work with security.",
				"pubDate": "2026-12-18T08:00:00+00:00"
			}
		]
	}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := feed
		if r.URL.Path == "/api/jobs/status" {
			body = `{"jobs":[]}`
		}
		if written, err := w.Write([]byte(body)); err != nil || written != len(body) {
			t.Errorf("write body: %d of %d bytes: %v", written, len(body), err)
		}
	}))
	defer server.Close()

	clock := &fixedClock{now: time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)}
	sleep := func(_ context.Context, d time.Duration) error {
		clock.advance(d)
		return nil
	}
	client := etiquette.NewClient(etiquette.DefaultClientConfig("1.2.3"), clock, etiquette.Sleep(sleep))
	kit, err := openJobicyFrom(client, server.URL, classifierAliasesPath, languagePolicyPath, clock)
	if err != nil {
		t.Fatalf("openJobicyFrom: %v", err)
	}
	raws, err := kit.Source.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(raws) != 3 {
		t.Fatalf("fetched = %d, want 3", len(raws))
	}

	first, err := kit.Extract(raws[0])
	if err != nil {
		t.Fatalf("Extract first: %v", err)
	}
	if first.Title != "Backend Engineer (Go)" || first.Company != "Example Corp" ||
		first.Level != domain.LevelSenior || first.ContractType != domain.ContractContractor ||
		first.Area != domain.AreaBackend || first.WorkModel != domain.WorkModelRemote ||
		first.ApplyLink != "https://jobs.example/jobs/910001-senior-backend" ||
		first.Salary.Period() != domain.PeriodYear || first.Salary.Min().Currency().Code() != "USD" {
		t.Fatalf("first candidate = %+v", first)
	}
	if scope, ok := first.Location.Scope(); !ok || scope.Kind() != domain.ScopeRegion || scope.Region() != domain.RegionLatam {
		t.Fatalf("first location = %+v, want LATAM region scope", first.Location)
	}
	if len(first.StackLanguages) != 1 || first.StackLanguages[0] != domain.LanguageGo {
		t.Fatalf("first stack = %v, want [Go]", first.StackLanguages)
	}

	second, err := kit.Extract(raws[1])
	if err != nil {
		t.Fatalf("Extract second: %v", err)
	}
	if second.Salary.Kind() != domain.SalaryNone {
		t.Fatalf("second salary = %+v, want none for unknown period", second.Salary)
	}
	if scope, ok := second.Location.Scope(); !ok || scope.Kind() != domain.ScopeWorldwide {
		t.Fatalf("second location = %+v, want worldwide scope", second.Location)
	}

	third, err := kit.Extract(raws[2])
	if err != nil {
		t.Fatalf("Extract third: %v", err)
	}
	if third.Salary.Kind() != domain.SalaryNone {
		t.Fatalf("third salary = %+v, want none when absent", third.Salary)
	}
	if job, err := domain.NewJob(third.JobCandidate); err != nil || job.Title() != third.Title {
		t.Fatalf("third NewJob: job=%+v err=%v", job, err)
	}
}

func TestOpenHimalayasFromExtractsCandidatesAndKeepsApplicationLinkUnchanged(t *testing.T) {
	t.Chdir("../..")
	feed := `{
		"jobs": [
			{
				"title": "Junior Backend Engineer (Go)",
				"excerpt": "We are looking for a Go engineer to join our backend team and build services. Contract: CLT.",
				"companyName": "Example One",
				"employmentType": "Contractor",
				"seniority": ["Senior", "Manager"],
				"minSalary": 60000,
				"maxSalary": 90000,
				"currency": "USD",
				"salaryPeriod": "annual",
				"locationRestrictions": ["Brazil", "Argentina"],
				"pubDate": 1797589800,
				"expiryDate": 1800230400,
				"applicationLink": "https://jobs.example/apply/backend-engineer?utm_source=api",
				"guid": "https://jobs.example/companies/example-one/jobs/backend-engineer"
			},
			{
				"title": "Mid Security Engineer",
				"excerpt": "We are looking for an engineer to join our security team and protect systems. Contract: CLT.",
				"companyName": "Example Two",
				"employmentType": "Full Time",
				"seniority": ["Manager"],
				"minSalary": null,
				"maxSalary": null,
				"currency": "EUR",
				"salaryPeriod": "annual",
				"locationRestrictions": ["Brazil"],
				"pubDate": 1797494400,
				"expiryDate": 1800230400,
				"applicationLink": "https://jobs.example/apply/security-engineer",
				"guid": "https://jobs.example/companies/example-two/jobs/security-engineer"
			},
			{
				"title": "Senior Platform Engineer (Go)",
				"excerpt": "We are looking for an engineer to join our platform team and run clusters. Contract: Contractor.",
				"companyName": "Example Three",
				"employmentType": "Internship",
				"seniority": ["Mid-level"],
				"locationRestrictions": ["Worldwide"],
				"pubDate": 1797408000,
				"expiryDate": 1800230400,
				"applicationLink": "https://jobs.example/apply/platform-engineer",
				"guid": "https://jobs.example/companies/example-three/jobs/platform-engineer"
			}
		]
	}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeBody(t, w, feed)
	}))
	defer server.Close()

	clock := &fixedClock{now: time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)}
	sleep := func(_ context.Context, d time.Duration) error {
		clock.advance(d)
		return nil
	}
	client := etiquette.NewClient(etiquette.DefaultClientConfig("1.2.3"), clock, etiquette.Sleep(sleep))
	kit, err := openHimalayasFrom(client, server.URL, classifierAliasesPath, languagePolicyPath, clock)
	if err != nil {
		t.Fatalf("openHimalayasFrom: %v", err)
	}
	raws, err := kit.Source.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(raws) != 3 {
		t.Fatalf("fetched = %d, want 3", len(raws))
	}

	first, err := kit.Extract(raws[0])
	if err != nil {
		t.Fatalf("Extract first: %v", err)
	}
	if first.Title != "Junior Backend Engineer (Go)" || first.Company != "Example One" ||
		first.Level != domain.LevelSenior || first.ContractType != domain.ContractContractor ||
		first.Area != domain.AreaBackend || first.WorkModel != domain.WorkModelRemote ||
		first.ApplyLink != "https://jobs.example/apply/backend-engineer?utm_source=api" ||
		first.Summary != raws[0].Body ||
		first.Salary.Kind() != domain.SalaryRange || first.Salary.Period() != domain.PeriodYear ||
		first.Salary.Min().Currency().Code() != "USD" ||
		first.Salary.Min().Amount() != 6000000 || first.Salary.Max().Amount() != 9000000 {
		t.Fatalf("first candidate = %+v", first)
	}
	scope, ok := first.Location.Scope()
	if !ok || scope.Kind() != domain.ScopeCountries || len(scope.Countries()) != 2 ||
		scope.Countries()[0].Code() != "BR" || scope.Countries()[1].Code() != "AR" {
		t.Fatalf("first location = %+v, want countries [BR AR]", first.Location)
	}
	if len(first.StackLanguages) != 1 || first.StackLanguages[0] != domain.LanguageGo {
		t.Fatalf("first stack = %v, want [Go]", first.StackLanguages)
	}

	second, err := kit.Extract(raws[1])
	if err != nil {
		t.Fatalf("Extract second: %v", err)
	}
	if second.Level != domain.LevelMid || second.ContractType != domain.ContractEmployee ||
		second.Salary.Kind() != domain.SalaryNone {
		t.Fatalf("second candidate = %+v, want mid employee and salary none", second)
	}
	if job, err := domain.NewJob(second.JobCandidate); err != nil || job.Title() != second.Title {
		t.Fatalf("second NewJob: job=%+v err=%v", job, err)
	}

	third, err := kit.Extract(raws[2])
	if err != nil {
		t.Fatalf("Extract third: %v", err)
	}
	if third.Level != domain.LevelMid || third.ContractType != domain.ContractInternship {
		t.Fatalf("third candidate = %+v, want structured mid and internship winning over text", third)
	}
	if scope, ok := third.Location.Scope(); !ok || scope.Kind() != domain.ScopeWorldwide {
		t.Fatalf("third location = %+v, want worldwide", third.Location)
	}
}

func TestOpenHimalayasFromRejectsMissingContractsAndInvalidConfig(t *testing.T) {
	t.Chdir("../..")
	for name, call := range map[string]func() (sourceKit, error){
		"missing aliases": func() (sourceKit, error) {
			return openHimalayasFrom(testSourceClient(), himalayasBaseURL, "no/such/aliases.yaml", languagePolicyPath, systemClock{})
		},
		"missing policy": func() (sourceKit, error) {
			return openHimalayasFrom(testSourceClient(), himalayasBaseURL, classifierAliasesPath, "no/such/policy.yaml", systemClock{})
		},
		"empty baseURL": func() (sourceKit, error) {
			return openHimalayasFrom(testSourceClient(), "", classifierAliasesPath, languagePolicyPath, systemClock{})
		},
	} {
		t.Run(name, func(t *testing.T) {
			kit, err := call()
			if err == nil || !reflect.ValueOf(kit).IsZero() {
				t.Fatalf("%s = (%+v, %v), want zero kit and error", name, kit, err)
			}
		})
	}
}

func TestOpenWeWorkRemotelyFromExtractsCandidatesAndUsesChainAndPolicy(t *testing.T) {
	t.Chdir("../..")
	feed := `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0">
  <channel>
    <title>Fixture feed</title>
    <item>
      <title>Example One: Senior Backend Engineer</title>
      <region>Anywhere in the World</region>
      <country></country>
      <state></state>
      <skills>Go, PostgreSQL, Docker</skills>
      <category>Back-End Programming</category>
      <type>Contractor</type>
      <description>&lt;img src="https://jobs.example/logo-one.png" alt="Logo" /&gt;&lt;p&gt;&lt;strong&gt;Headquarters:&lt;/strong&gt; Remote&lt;/p&gt;&lt;p&gt;&lt;strong&gt;URL:&lt;/strong&gt; &lt;a href="https://jobs.example/one"&gt;https://jobs.example/one&lt;/a&gt;&lt;/p&gt;&lt;p&gt;We are looking for an engineer to join our team &amp;amp; share experience. Compensation: USD 80 per hour.&lt;/p&gt;&lt;ul&gt;&lt;li&gt;Build APIs&lt;/li&gt;&lt;li&gt;Write tests&lt;/li&gt;&lt;/ul&gt;</description>
      <pubDate>Fri, 18 Dec 2026 10:30:00 +0000</pubDate>
      <guid>https://jobs.example/remote-jobs/example-one-senior-backend-engineer</guid>
      <link>https://jobs.example/remote-jobs/example-one-senior-backend-engineer?utm_source=rss</link>
    </item>
    <item>
      <title>Example Two: Mid Frontend Developer</title>
      <region>LATAM</region>
      <country></country>
      <state></state>
      <skills>Go, SQL</skills>
      <category>Back-End Programming</category>
      <type>Full-Time</type>
      <description>&lt;img src="https://jobs.example/logo-two.png" alt="Logo" /&gt;&lt;p&gt;&lt;strong&gt;Headquarters:&lt;/strong&gt; Remote&lt;/p&gt;&lt;p&gt;&lt;strong&gt;URL:&lt;/strong&gt; &lt;a href="https://jobs.example/two"&gt;https://jobs.example/two&lt;/a&gt;&lt;/p&gt;&lt;p&gt;We are looking for an engineer to join our company and team with experience. Contract: CLT.&lt;/p&gt;</description>
      <pubDate>Thu, 17 Dec 2026 10:30:00 +0000</pubDate>
      <guid>https://jobs.example/remote-jobs/example-two-mid-backend-developer</guid>
      <link>https://jobs.example/remote-jobs/example-two-mid-backend-developer?utm_source=rss</link>
    </item>
    <item>
      <title>Example Three: Senior DevOps Engineer</title>
      <region>Anywhere in the World</region>
      <country></country>
      <state></state>
      <skills></skills>
      <category>Software Engineering</category>
      <type>Contractor</type>
      <description>&lt;img src="https://jobs.example/logo-three.png" alt="Logo" /&gt;&lt;p&gt;&lt;strong&gt;Headquarters:&lt;/strong&gt; Remote&lt;/p&gt;&lt;p&gt;&lt;strong&gt;URL:&lt;/strong&gt; &lt;a href="https://jobs.example/three"&gt;https://jobs.example/three&lt;/a&gt;&lt;/p&gt;&lt;p&gt;We are looking for an engineer to join our company and team with experience. Contract: CLT.&lt;/p&gt;</description>
      <pubDate>Wed, 16 Dec 2026 10:30:00 +0000</pubDate>
      <guid>https://jobs.example/remote-jobs/example-three-devops-engineer</guid>
      <link>https://jobs.example/remote-jobs/example-three-devops-engineer?utm_source=rss</link>
    </item>
    <item>
      <title>Example Four: Senior Engineer</title>
      <region>Anywhere in the World</region>
      <country></country>
      <state></state>
      <skills></skills>
      <category>Software Engineering</category>
      <type>Full-Time</type>
      <description>&lt;img src="https://jobs.example/logo-four.png" alt="Logo" /&gt;&lt;p&gt;&lt;strong&gt;Headquarters:&lt;/strong&gt; Remote&lt;/p&gt;&lt;p&gt;&lt;strong&gt;URL:&lt;/strong&gt; &lt;a href="https://jobs.example/four"&gt;https://jobs.example/four&lt;/a&gt;&lt;/p&gt;&lt;p&gt;We are looking for an engineer to join our company and team with experience. Contract: PJ.&lt;/p&gt;</description>
      <pubDate>Tue, 15 Dec 2026 10:30:00 +0000</pubDate>
      <guid>https://jobs.example/remote-jobs/example-four-engineer</guid>
      <link>https://jobs.example/remote-jobs/example-four-engineer?utm_source=rss</link>
    </item>
    <item>
      <title>Example Five: Mid Security Engineer</title>
      <region>Anywhere in the World</region>
      <country></country>
      <state></state>
      <skills>Rust, SQL</skills>
      <category>All Other Remote</category>
      <type>Contractor</type>
      <description>&lt;img src="https://jobs.example/logo-five.png" alt="Logo" /&gt;&lt;p&gt;&lt;strong&gt;Headquarters:&lt;/strong&gt; Remote&lt;/p&gt;&lt;p&gt;&lt;strong&gt;URL:&lt;/strong&gt; &lt;a href="https://jobs.example/five"&gt;https://jobs.example/five&lt;/a&gt;&lt;/p&gt;&lt;p&gt;We are looking for an engineer to join our company and team with experience.&lt;/p&gt;</description>
      <pubDate>Mon, 14 Dec 2026 10:30:00 +0000</pubDate>
      <guid>https://jobs.example/remote-jobs/example-five-security-engineer</guid>
      <link>https://jobs.example/remote-jobs/example-five-security-engineer?utm_source=rss</link>
    </item>
  </channel>
</rss>`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		if written, err := w.Write([]byte(feed)); err != nil || written != len(feed) {
			t.Errorf("write body: %d of %d bytes: %v", written, len(feed), err)
		}
	}))
	defer server.Close()

	clock := &fixedClock{now: time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)}
	sleep := func(_ context.Context, d time.Duration) error {
		clock.advance(d)
		return nil
	}
	client := etiquette.NewClient(etiquette.DefaultClientConfig("1.2.3"), clock, etiquette.Sleep(sleep))
	kit, err := openWeWorkRemotelyFrom(client, server.URL, classifierAliasesPath, languagePolicyPath)
	if err != nil {
		t.Fatalf("openWeWorkRemotelyFrom: %v", err)
	}
	raws, err := kit.Source.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(raws) != 5 {
		t.Fatalf("fetched = %d, want 5", len(raws))
	}

	first, err := kit.Extract(raws[0])
	if err != nil {
		t.Fatalf("Extract first: %v", err)
	}
	wantSummary := "We are looking for an engineer to join our team & share experience. Compensation: USD 80 per hour.\n\nBuild APIs\nWrite tests\n\nGo, PostgreSQL, Docker"
	if first.Title != "Senior Backend Engineer" || first.Company != "Example One" ||
		first.Level != domain.LevelSenior || first.ContractType != domain.ContractContractor ||
		first.Area != domain.AreaBackend || first.WorkModel != domain.WorkModelRemote ||
		first.Language.Primary() != "en" ||
		first.ApplyLink != "https://jobs.example/remote-jobs/example-one-senior-backend-engineer?utm_source=rss" ||
		first.Summary != wantSummary ||
		strings.Contains(first.Summary, "<") || strings.Contains(first.Summary, "Headquarters:") || strings.Contains(first.Summary, "URL:") ||
		first.Salary.Kind() != domain.SalaryFixed || first.Salary.Period() != domain.PeriodHour ||
		first.Salary.Min().Currency().Code() != "USD" || first.Salary.Min().Amount() != 8000 {
		t.Fatalf("first candidate = %+v", first)
	}
	if scope, ok := first.Location.Scope(); !ok || scope.Kind() != domain.ScopeWorldwide {
		t.Fatalf("first location = %+v, want worldwide", first.Location)
	}
	if len(first.StackLanguages) != 1 || first.StackLanguages[0] != domain.LanguageGo {
		t.Fatalf("first stack = %v, want [Go]", first.StackLanguages)
	}
	if job, err := domain.NewJob(first.JobCandidate); err != nil || job.SourceURL() != "https://jobs.example/remote-jobs/example-one-senior-backend-engineer" || job.ApplyLink() != "https://jobs.example/remote-jobs/example-one-senior-backend-engineer" {
		t.Fatalf("first NewJob: job=%+v err=%v", job, err)
	}

	second, err := kit.Extract(raws[1])
	if err != nil {
		t.Fatalf("Extract second: %v", err)
	}
	if second.Area != domain.AreaBackend || second.ContractType != domain.ContractEmployee ||
		second.Language.Primary() != "en" || second.Salary.Kind() != domain.SalaryNone {
		t.Fatalf("second candidate = %+v, want backend (category wins), employee (from text), en, salary none", second)
	}
	if scope, ok := second.Location.Scope(); !ok || scope.Kind() != domain.ScopeRegion || scope.Region() != domain.RegionLatam {
		t.Fatalf("second location = %+v, want latam", second.Location)
	}
	if job, err := domain.NewJob(second.JobCandidate); err != nil || job.Title() != second.Title {
		t.Fatalf("second NewJob: job=%+v err=%v", job, err)
	}

	third, err := kit.Extract(raws[2])
	if err != nil {
		t.Fatalf("Extract third: %v", err)
	}
	if third.ContractType != domain.ContractContractor || third.Area != domain.AreaDevops || third.Language.Primary() != "en" {
		t.Fatalf("third candidate = %+v, want contractor (structured wins), devops (title beats fallback), en", third)
	}
	if job, err := domain.NewJob(third.JobCandidate); err != nil || job.Title() != third.Title {
		t.Fatalf("third NewJob: job=%+v err=%v", job, err)
	}

	fourth, err := kit.Extract(raws[3])
	if err != nil {
		t.Fatalf("Extract fourth: %v", err)
	}
	if fourth.Area != domain.AreaSoftwareEngineer || fourth.ContractType != domain.ContractContractor || fourth.Language.Primary() != "en" {
		t.Fatalf("fourth candidate = %+v, want software-engineer (fallback used), contractor, en", fourth)
	}
	if job, err := domain.NewJob(fourth.JobCandidate); err != nil || job.Title() != fourth.Title {
		t.Fatalf("fourth NewJob: job=%+v err=%v", job, err)
	}

	fifth, err := kit.Extract(raws[4])
	if err != nil {
		t.Fatalf("Extract fifth: %v", err)
	}
	if fifth.Area != domain.AreaSecurity || fifth.ContractType != domain.ContractContractor || fifth.Language.Primary() != "en" {
		t.Fatalf("fifth candidate = %+v, want security (from text when category unmapped), contractor, en", fifth)
	}
	if job, err := domain.NewJob(fifth.JobCandidate); err != nil || job.Title() != fifth.Title {
		t.Fatalf("fifth NewJob: job=%+v err=%v", job, err)
	}
}

func TestOpenWeWorkRemotelyFromRejectsMissingContractsAndInvalidConfig(t *testing.T) {
	t.Chdir("../..")
	for name, call := range map[string]func() (sourceKit, error){
		"missing aliases": func() (sourceKit, error) {
			return openWeWorkRemotelyFrom(testSourceClient(), weWorkRemotelyBaseURL, "no/such/aliases.yaml", languagePolicyPath)
		},
		"missing policy": func() (sourceKit, error) {
			return openWeWorkRemotelyFrom(testSourceClient(), weWorkRemotelyBaseURL, classifierAliasesPath, "no/such/policy.yaml")
		},
		"empty baseURL": func() (sourceKit, error) {
			return openWeWorkRemotelyFrom(testSourceClient(), "", classifierAliasesPath, languagePolicyPath)
		},
	} {
		t.Run(name, func(t *testing.T) {
			kit, err := call()
			if err == nil || !reflect.ValueOf(kit).IsZero() {
				t.Fatalf("%s = (%+v, %v), want zero kit and error", name, kit, err)
			}
		})
	}
}

func TestOpenLeverFromExtractsCandidatesAndUsesChainAndPolicy(t *testing.T) {
	t.Chdir("../..")
	companiesPath := filepath.Join(t.TempDir(), "lever-companies.yaml")
	if err := os.WriteFile(companiesPath, []byte("companies:\n  - product: lever\n    site: example-co\n    instance: global\n    name: Example Co\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	postings := `[
		{
			"id": "lever-1",
			"text": "Frontend Engineer (Go)",
			"hostedUrl": "https://jobs.example/example-co/lever-1",
			"applyUrl": "https://jobs.example/example-co/lever-1/apply",
			"createdAt": 1797589800000,
			"categories": {
				"commitment": "Contractor",
				"department": "Engineering",
				"location": "Remote - Brazil",
				"team": "Security",
				"allLocations": ["Remote - Brazil"]
			},
			"workplaceType": "remote",
			"country": "BR",
			"descriptionPlain": "We are looking for a senior engineer to join our team and work with Go. Contract: CLT. Compensation: USD 80 per hour."
		},
		{
			"id": "lever-2",
			"text": "Mid Backend Engineer (Go)",
			"hostedUrl": "https://jobs.example/example-co/lever-2",
			"applyUrl": "https://jobs.example/example-co/lever-2/apply",
			"createdAt": 1797503400000,
			"categories": {
				"commitment": "Full-time",
				"department": "Engineering",
				"location": "Lisbon",
				"team": "Platform",
				"allLocations": ["Lisbon"]
			},
			"workplaceType": "hybrid",
			"country": "PT",
			"descriptionPlain": "We are looking for you to join our company and team with experience. Contract: CLT.",
			"salaryRange": {
				"min": 4000,
				"max": 5000,
				"currency": "EUR",
				"interval": "per-month-salary"
			}
		},
		{
			"id": "lever-3",
			"text": "Senior DevOps Engineer (Go)",
			"hostedUrl": "https://jobs.example/example-co/lever-3",
			"applyUrl": "https://jobs.example/example-co/lever-3/apply",
			"createdAt": 1797417000000,
			"categories": {
				"commitment": "Full-time",
				"department": "Software Engineering",
				"location": "Remote - Brazil",
				"team": "Platform",
				"allLocations": ["Remote - Brazil"]
			},
			"workplaceType": "remote",
			"country": "BR",
			"descriptionPlain": "We are looking for you to join our company and team with experience. Contract: PJ."
		},
		{
			"id": "lever-4",
			"text": "Senior Engineer (Go)",
			"hostedUrl": "https://jobs.example/example-co/lever-4",
			"applyUrl": "https://jobs.example/example-co/lever-4/apply",
			"createdAt": 1797330600000,
			"categories": {
				"commitment": "Full-time",
				"department": "Software Engineering",
				"location": "Remote - Brazil",
				"team": "Platform",
				"allLocations": ["Remote - Brazil"]
			},
			"workplaceType": "remote",
			"country": "BR",
			"descriptionPlain": "We are looking for you to join our company and team with experience. Contract: PJ."
		},
		{
			"id": "lever-5",
			"text": "Backend Engineer (Python)",
			"hostedUrl": "https://jobs.example/example-co/lever-5",
			"applyUrl": "https://jobs.example/example-co/lever-5/apply",
			"createdAt": 1797244200000,
			"categories": {
				"commitment": "Full-time",
				"department": "Engineering",
				"location": "Remote - Brazil",
				"team": "Platform",
				"allLocations": ["Remote - Brazil"]
			},
			"workplaceType": "remote",
			"country": "BR",
			"descriptionPlain": "We are looking for you to join our company and team with experience. Contract: CLT."
		}
	]`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path != "/v0/postings/example-co" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if written, err := w.Write([]byte(postings)); err != nil || written != len(postings) {
			t.Errorf("write body: %d of %d bytes: %v", written, len(postings), err)
		}
	}))
	defer server.Close()

	clock := &fixedClock{now: time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)}
	sleep := func(_ context.Context, d time.Duration) error {
		clock.advance(d)
		return nil
	}
	client := etiquette.NewClient(etiquette.DefaultClientConfig("1.2.3"), clock, etiquette.Sleep(sleep))
	kit, err := openLeverFrom(client, server.URL, server.URL, companiesPath, classifierAliasesPath, languagePolicyPath, clock)
	if err != nil {
		t.Fatalf("openLeverFrom: %v", err)
	}
	raws, err := kit.Source.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(raws) != 5 {
		t.Fatalf("fetched = %d, want 5", len(raws))
	}

	first, err := kit.Extract(raws[0])
	if err != nil {
		t.Fatalf("Extract first: %v", err)
	}
	if first.Title != "Frontend Engineer (Go)" || first.Company != "Example Co" ||
		first.ContractType != domain.ContractContractor || first.Area != domain.AreaSecurity ||
		first.Level != domain.LevelSenior || first.WorkModel != domain.WorkModelRemote ||
		first.ApplyLink != "https://jobs.example/example-co/lever-1/apply" ||
		first.Summary != raws[0].Body ||
		first.Salary.Kind() != domain.SalaryFixed || first.Salary.Period() != domain.PeriodHour ||
		first.Salary.Min().Currency().Code() != "USD" || first.Salary.Min().Amount() != 8000 {
		t.Fatalf("first candidate = %+v", first)
	}
	if scope, ok := first.Location.Scope(); !ok || scope.Kind() != domain.ScopeCountries ||
		len(scope.Countries()) != 1 || scope.Countries()[0].Code() != "BR" {
		t.Fatalf("first location = %+v, want scope [BR]", first.Location)
	}
	if job, err := domain.NewJob(first.JobCandidate); err != nil || kit.Policy.Evaluate(job.Title(), job.Area(), job.StackLanguages(), first.Frameworks).Rejected() {
		t.Fatalf("first job = %+v, err = %v", job, err)
	}

	second, err := kit.Extract(raws[1])
	if err != nil {
		t.Fatalf("Extract second: %v", err)
	}
	if second.ContractType != domain.ContractEmployee || second.Area != domain.AreaBackend ||
		second.Level != domain.LevelMid || second.WorkModel != domain.WorkModelHybrid ||
		second.Salary.Kind() != domain.SalaryRange || second.Salary.Period() != domain.PeriodMonth ||
		second.Salary.Min().Currency().Code() != "EUR" ||
		second.Salary.Min().Amount() != 400000 || second.Salary.Max().Amount() != 500000 {
		t.Fatalf("second candidate = %+v", second)
	}
	if country, ok := second.Location.Country(); !ok || country.Code() != "PT" {
		t.Fatalf("second location = %+v, want country PT", second.Location)
	}
	if job, err := domain.NewJob(second.JobCandidate); err != nil || job.Title() != second.Title {
		t.Fatalf("second NewJob: job=%+v err=%v", job, err)
	}

	third, err := kit.Extract(raws[2])
	if err != nil {
		t.Fatalf("Extract third: %v", err)
	}
	if third.Area != domain.AreaDevops || third.ContractType != domain.ContractContractor {
		t.Fatalf("third candidate = %+v, want devops (title beats fallback) and contractor", third)
	}
	if job, err := domain.NewJob(third.JobCandidate); err != nil || job.Title() != third.Title {
		t.Fatalf("third NewJob: job=%+v err=%v", job, err)
	}

	fourth, err := kit.Extract(raws[3])
	if err != nil {
		t.Fatalf("Extract fourth: %v", err)
	}
	if fourth.Area != domain.AreaSoftwareEngineer || fourth.ContractType != domain.ContractContractor {
		t.Fatalf("fourth candidate = %+v, want software-engineer (fallback used) and contractor", fourth)
	}
	if job, err := domain.NewJob(fourth.JobCandidate); err != nil || job.Title() != fourth.Title {
		t.Fatalf("fourth NewJob: job=%+v err=%v", job, err)
	}

	fifth, err := kit.Extract(raws[4])
	if err != nil {
		t.Fatalf("Extract fifth: %v", err)
	}
	if fifth.Level != "" || fifth.Salary.Kind() != domain.SalaryNone || fifth.Area != domain.AreaBackend {
		t.Fatalf("fifth candidate = %+v, want no level, no salary, and backend area", fifth)
	}
	if eval := kit.Policy.Evaluate(fifth.Title, fifth.Area, fifth.StackLanguages, fifth.Frameworks); !eval.Rejected() || eval.Reason != domain.ReasonLanguageBanned {
		t.Fatalf("fifth policy evaluation = %+v, want rejected with language-banned", eval)
	}
}

func TestOpenLeverFromExtractsListsAndDescriptionBodyAndRejectsPHPInLists(t *testing.T) {
	t.Chdir("../..")
	companiesPath := filepath.Join(t.TempDir(), "lever-companies.yaml")
	if err := os.WriteFile(companiesPath, []byte("companies:\n  - product: lever\n    site: list-co\n    instance: global\n    name: List Co\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	postings := `[
		{
			"id": "lever-php-list",
			"text": "Senior Backend Engineer",
			"hostedUrl": "https://jobs.example/list-co/lever-php-list",
			"applyUrl": "https://jobs.example/list-co/lever-php-list/apply",
			"createdAt": 1797589800000,
			"categories": {
				"commitment": "Contractor",
				"department": "Engineering",
				"location": "Remote - Brazil",
				"team": "Platform",
				"allLocations": ["Remote - Brazil"]
			},
			"workplaceType": "remote",
			"country": "BR",
			"descriptionPlain": "We are looking for you to join our company and team with experience.",
			"lists": [
				{
					"text": "Requirements",
					"content": "<ul><li>Experience building APIs with PHP</li></ul>"
				}
			]
		},
		{
			"id": "lever-html-and-salary",
			"text": "Backend Engineer",
			"hostedUrl": "https://jobs.example/list-co/lever-html-and-salary",
			"applyUrl": "https://jobs.example/list-co/lever-html-and-salary/apply",
			"createdAt": 1797503400000,
			"categories": {
				"commitment": "Contractor",
				"department": "Engineering",
				"location": "Remote - Brazil",
				"team": "Platform",
				"allLocations": ["Remote - Brazil"]
			},
			"workplaceType": "remote",
			"country": "BR",
			"descriptionPlain": "We are looking for you to join our company and team with experience.",
			"descriptionBody": "<p>Join our senior team building Go services.</p>",
			"lists": [
				{
					"text": "Nice to have",
					"content": "<ul><li>SQL queries</li></ul>"
				}
			],
			"salaryDescriptionPlain": "Compensation: USD 80 per hour.",
			"additionalPlain": "Remote position open to Brazil."
		}
	]`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path != "/v0/postings/list-co" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if written, err := w.Write([]byte(postings)); err != nil || written != len(postings) {
			t.Errorf("write body: %d of %d bytes: %v", written, len(postings), err)
		}
	}))
	defer server.Close()

	clock := &fixedClock{now: time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)}
	sleep := func(_ context.Context, d time.Duration) error {
		clock.advance(d)
		return nil
	}
	client := etiquette.NewClient(etiquette.DefaultClientConfig("1.2.3"), clock, etiquette.Sleep(sleep))
	kit, err := openLeverFrom(client, server.URL, server.URL, companiesPath, classifierAliasesPath, languagePolicyPath, clock)
	if err != nil {
		t.Fatalf("openLeverFrom: %v", err)
	}
	raws, err := kit.Source.Fetch(context.Background())
	if err != nil || len(raws) != 2 {
		t.Fatalf("Fetch = %d jobs, err = %v; want 2", len(raws), err)
	}

	phpCandidate, err := kit.Extract(raws[0])
	if err != nil {
		t.Fatalf("Extract php listing: %v", err)
	}
	if phpCandidate.Area != domain.AreaBackend || len(phpCandidate.StackLanguages) != 1 || phpCandidate.StackLanguages[0] != domain.LanguagePHP {
		t.Fatalf("php candidate = %+v, want backend area and [PHP] from lists", phpCandidate)
	}
	if eval := kit.Policy.Evaluate(phpCandidate.Title, phpCandidate.Area, phpCandidate.StackLanguages, phpCandidate.Frameworks); !eval.Rejected() || eval.Reason != domain.ReasonLanguageBanned {
		t.Fatalf("php policy evaluation = %+v, want rejected with language-banned", eval)
	}

	goCandidate, err := kit.Extract(raws[1])
	if err != nil {
		t.Fatalf("Extract go listing: %v", err)
	}
	if goCandidate.Level != domain.LevelSenior ||
		goCandidate.Salary.Kind() != domain.SalaryFixed ||
		goCandidate.Salary.Period() != domain.PeriodHour ||
		goCandidate.Salary.Min().Amount() != 8000 ||
		len(goCandidate.StackLanguages) != 2 {
		t.Fatalf("go candidate = %+v, want senior from descriptionBody, USD 80/hour from salaryDescriptionPlain, and Go+SQL stack", goCandidate)
	}
	if job, err := domain.NewJob(goCandidate.JobCandidate); err != nil {
		t.Fatalf("NewJob: %v", err)
	} else if eval := kit.Policy.Evaluate(job.Title(), job.Area(), job.StackLanguages(), goCandidate.Frameworks); eval.Rejected() {
		t.Fatalf("go policy evaluation = %+v, want allowed", eval)
	}
}

func TestOpenLeverFromRejectsMissingContractsAndInvalidConfig(t *testing.T) {
	t.Chdir("../..")
	badFile := filepath.Join(t.TempDir(), "broken.yaml")
	if err := os.WriteFile(badFile, []byte("not: [valid"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, call := range map[string]func() (sourceKit, error){
		"missing companies": func() (sourceKit, error) {
			return openLeverFrom(testSourceClient(), "", "", "no/such/companies.yaml", classifierAliasesPath, languagePolicyPath, systemClock{})
		},
		"missing aliases": func() (sourceKit, error) {
			return openLeverFrom(testSourceClient(), "", "", leverCompaniesPath, "no/such/aliases.yaml", languagePolicyPath, systemClock{})
		},
		"broken aliases": func() (sourceKit, error) {
			return openLeverFrom(testSourceClient(), "", "", leverCompaniesPath, badFile, languagePolicyPath, systemClock{})
		},
		"missing policy": func() (sourceKit, error) {
			return openLeverFrom(testSourceClient(), "", "", leverCompaniesPath, classifierAliasesPath, "no/such/policy.yaml", systemClock{})
		},
		"nil clock": func() (sourceKit, error) {
			return openLeverFrom(testSourceClient(), "", "", leverCompaniesPath, classifierAliasesPath, languagePolicyPath, nil)
		},
	} {
		t.Run(name, func(t *testing.T) {
			kit, err := call()
			if err == nil || !reflect.ValueOf(kit).IsZero() {
				t.Fatalf("%s = (%+v, %v), want zero kit and error", name, kit, err)
			}
		})
	}
}
