package main

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vacant/internal/adapters/config"
	"vacant/internal/adapters/discord"
	"vacant/internal/adapters/storage"
	"vacant/internal/app"
	"vacant/internal/domain"
)

type triggerRig struct {
	*backupRig
	asked     chan time.Duration
	fire      chan struct{}
	uploads   chan time.Time
	uploadErr error
	done      chan error
	signal    context.CancelFunc
}

func newTriggerRig(t *testing.T) *triggerRig {
	t.Helper()
	rig := &triggerRig{
		backupRig: newBackupRig(t, 0),
		asked:     make(chan time.Duration),
		fire:      make(chan struct{}),
		uploads:   make(chan time.Time, 16),
		done:      make(chan error, 1),
	}
	rig.signal = rig.cancel
	rig.deps.Signal = rig.ctx.Done()
	rig.deps.Requests = newSnapshotRequests()
	rig.deps.Sleep = func(ctx context.Context, d time.Duration) error {
		select {
		case rig.asked <- d:
		case <-ctx.Done():
			return ctx.Err()
		}
		select {
		case <-rig.fire:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	rig.deps.Upload = func(context.Context, string) error {
		rig.uploads <- rig.clock.Now()
		return rig.uploadErr
	}
	return rig
}

func (r *triggerRig) start(t *testing.T) {
	t.Helper()
	go func() { r.done <- runBackups(r.ctx, r.deps) }()
	t.Cleanup(func() {
		r.cancel()
		if err := receive(t, r.done); !errors.Is(err, context.Canceled) {
			t.Errorf("runBackups: %v", err)
		}
	})
}

func (r *triggerRig) stop(t *testing.T) {
	t.Helper()
	r.signal()
	err := receive(t, r.done)
	r.done <- err
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("runBackups: %v", err)
	}
}

func receive[T any](t *testing.T, from <-chan T) T {
	t.Helper()
	select {
	case value := <-from:
		return value
	case <-time.After(5 * time.Second):
		t.Fatal("timed out")
		var zero T
		return zero
	}
}

func (r *triggerRig) wantAsked(t *testing.T, want time.Duration) {
	t.Helper()
	if got := receive(t, r.asked); got != want {
		t.Fatalf("sleep = %s, want %s", got, want)
	}
}

func (r *triggerRig) wantUploadAt(t *testing.T, want time.Time) {
	t.Helper()
	if got := receive(t, r.uploads); !got.Equal(want) {
		t.Fatalf("upload at %s, want %s", got, want)
	}
}

func (r *triggerRig) wantNoMoreUploads(t *testing.T) {
	t.Helper()
	if n := len(r.uploads); n != 0 {
		t.Fatalf("%d uploads too many", n)
	}
}

func TestBackupsGiveOneSnapshotForFiveEventsAtTheEndOfTheGap(t *testing.T) {
	rig := newTriggerRig(t)
	start := rig.clock.Now()
	rig.start(t)
	rig.wantUploadAt(t, start)
	rig.wantAsked(t, 24*time.Hour)

	for event := 1; event <= 5; event++ {
		rig.clock.advance(30 * time.Second)
		rig.deps.Requests.request()
		rig.wantAsked(t, 5*time.Minute-time.Duration(event)*30*time.Second)
	}
	rig.wantNoMoreUploads(t)
	rig.clock.advance(150 * time.Second)
	rig.fire <- struct{}{}

	rig.wantUploadAt(t, start.Add(5*time.Minute))
	rig.wantAsked(t, 24*time.Hour-5*time.Minute)
	rig.wantNoMoreUploads(t)
}

func TestBackupsTakeASnapshotAtOnceForAnEventAfterTheGap(t *testing.T) {
	rig := newTriggerRig(t)
	rig.start(t)
	receive(t, rig.uploads)
	rig.wantAsked(t, 24*time.Hour)

	rig.clock.advance(6 * time.Minute)
	rig.deps.Requests.request()

	rig.wantUploadAt(t, rig.clock.Now())
	rig.wantAsked(t, 24*time.Hour-6*time.Minute)
}

func TestBackupsCountTheGapFromAFailedUpload(t *testing.T) {
	rig := newTriggerRig(t)
	rig.uploadErr = errBoom
	rig.start(t)
	receive(t, rig.uploads)
	rig.wantAsked(t, 24*time.Hour)

	rig.clock.advance(time.Minute)
	rig.deps.Requests.request()

	rig.wantAsked(t, 4*time.Minute)
	rig.wantNoMoreUploads(t)
}

func TestBackupsHoldTheDailySnapshotInsideTheGap(t *testing.T) {
	rig := newTriggerRig(t)
	start := rig.clock.Now()
	rig.start(t)
	receive(t, rig.uploads)
	rig.wantAsked(t, 24*time.Hour)
	rig.clock.advance(24*time.Hour - time.Minute)
	rig.deps.Requests.request()
	receive(t, rig.uploads)
	rig.wantAsked(t, time.Minute)

	rig.clock.advance(time.Minute)
	rig.fire <- struct{}{}

	rig.wantAsked(t, 4*time.Minute)
	rig.wantNoMoreUploads(t)
	rig.clock.advance(4 * time.Minute)
	rig.fire <- struct{}{}
	rig.wantUploadAt(t, start.Add(24*time.Hour+4*time.Minute))
	rig.wantAsked(t, 24*time.Hour-4*time.Minute)
}

func TestBackupsDoNotOpenTheGapForAnEmptyDatabase(t *testing.T) {
	rig := newTriggerRig(t)
	deleteSetupRecords(t, rig.deps.DB)
	rig.start(t)
	rig.wantAsked(t, 24*time.Hour)
	rig.wantNoMoreUploads(t)

	writeSetupRecord(t, rig.deps.DB, "guild")
	rig.deps.Requests.request()

	rig.wantUploadAt(t, rig.clock.Now())
}

func TestBackupsTakeASnapshotAtOnceOnTheSignalToStop(t *testing.T) {
	for name, wait := range map[string]time.Duration{"inside the gap": time.Minute, "in the same instant": 0} {
		t.Run(name, func(t *testing.T) {
			rig := newTriggerRig(t)
			rig.start(t)
			receive(t, rig.uploads)
			rig.wantAsked(t, 24*time.Hour)
			rig.clock.advance(wait)

			rig.stop(t)

			rig.wantUploadAt(t, rig.clock.Now())
			rig.wantNoMoreUploads(t)
			if strings.Contains(rig.logs.String(), "level=ERROR") {
				t.Fatalf("logs = %s, want no error", rig.logs)
			}
		})
	}
}

func TestBackupsTakeNoSnapshotOnStopWithoutASignalOrData(t *testing.T) {
	for name, prepare := range map[string]func(*testing.T, *triggerRig){
		"no signal": func(_ *testing.T, rig *triggerRig) { rig.deps.Signal = nil },
		"empty database": func(t *testing.T, rig *triggerRig) {
			t.Helper()
			deleteSetupRecords(t, rig.deps.DB)
		},
	} {
		t.Run(name, func(t *testing.T) {
			rig := newTriggerRig(t)
			prepare(t, rig)
			rig.start(t)
			rig.wantAsked(t, 24*time.Hour)
			for len(rig.uploads) > 0 {
				<-rig.uploads
			}

			rig.stop(t)

			rig.wantNoMoreUploads(t)
		})
	}
}

func TestBackupsAbandonAStopSnapshotAfterEightSeconds(t *testing.T) {
	rig := newTriggerRig(t)
	stopping := make(chan struct{})
	release := make(chan struct{})
	returned := make(chan struct{})
	uploads := 0
	rig.deps.Upload = func(context.Context, string) error {
		uploads++
		if uploads == 1 {
			rig.uploads <- rig.clock.Now()
			return nil
		}
		defer close(returned)
		close(stopping)
		<-release
		return errBoom
	}
	rig.start(t)
	receive(t, rig.uploads)
	rig.wantAsked(t, 24*time.Hour)
	rig.clock.advance(time.Minute)

	rig.signal()
	receive(t, stopping)
	rig.wantAsked(t, 8*time.Second)
	rig.fire <- struct{}{}
	rig.stop(t)

	if got := strings.Count(rig.logs.String(), "level=ERROR"); got != 1 {
		t.Fatalf("error logs = %d, want 1: %s", got, rig.logs)
	}
	close(release)
	receive(t, returned)
}

func deleteSetupRecords(t *testing.T, db *sql.DB) {
	t.Helper()
	result, err := db.ExecContext(context.Background(), "DELETE FROM setup")
	if err != nil || result == nil {
		t.Fatalf("delete: %v, %v", result, err)
	}
}

type requestCounter struct{ count int }

func (c *requestCounter) request() { c.count++ }

func TestSavingASetupRecordRequestsASnapshot(t *testing.T) {
	rig := newBackupRig(t, 0)
	counter := &requestCounter{}
	records := triggeringRecords{SetupRecords: storage.NewSetupRecords(rig.deps.DB), request: counter.request}
	record := app.SetupRecord{GuildID: "g", ForumID: "f", Locale: app.LocaleEnglish}

	if err := records.WriteSetup(t.Context(), record); err != nil || counter.count != 1 {
		t.Fatalf("WriteSetup = %v, requests = %d; want 1", err, counter.count)
	}
	if err := rig.deps.DB.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if err := records.WriteSetup(t.Context(), record); err == nil || counter.count != 1 {
		t.Fatalf("WriteSetup = %v, requests = %d; want an error and no request", err, counter.count)
	}
}

func TestSavingOrRemovingAMemberFilterRequestsASnapshot(t *testing.T) {
	rig := newBackupRig(t, 0)
	counter := &requestCounter{}
	filters := triggeringFilters{
		MemberFilterRepository: storage.NewMemberFilterRepository(rig.deps.DB, rig.clock),
		request:                counter.request,
	}
	var store app.MemberFilterStore = filters
	ctx := t.Context()
	writes := []func() error{
		func() error { return store.ReplaceStacks(ctx, "1", []domain.ProgrammingLanguage{domain.LanguageGo}) },
		func() error { return store.ReplaceAreas(ctx, "1", []domain.Area{domain.AreaBackend}) },
		func() error { return store.ReplaceLevels(ctx, "1", []domain.Level{domain.LevelSenior}) },
		func() error { return store.ReplaceWorkModels(ctx, "1", nil) },
		func() error { return store.ReplaceContractTypes(ctx, "1", nil) },
		func() error { return store.ReplaceLocations(ctx, "1", []app.NotifyLocation{app.NotifyLocationBrazil}) },
		func() error { return store.ReplaceMutedSources(ctx, "1", []string{"jobicy"}) },
		func() error { return store.SetIncludeNoStack(ctx, "1", false) },
		func() error { return store.SetIncludeMissingData(ctx, "1", false) },
		func() error { return store.DeleteFilter(ctx, "1") },
	}
	for i, write := range writes {
		if err := write(); err != nil || counter.count != i+1 {
			t.Fatalf("write %d = %v, requests = %d; want %d", i, err, counter.count, i+1)
		}
	}
	if err := rig.deps.DB.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	for i, write := range writes {
		if err := write(); err == nil || counter.count != len(writes) {
			t.Fatalf("write %d = %v, requests = %d; want an error and no request", i, err, counter.count)
		}
	}
}

type countedJobs struct {
	count int
	err   error
}

func (c *countedJobs) CountJobs(context.Context) (int, error) { return c.count, c.err }

func TestACollectionRunRequestsASnapshotOnlyWhenItStoredOrPublished(t *testing.T) {
	jobs := &countedJobs{count: 3}
	counter := &requestCounter{}
	observe := collectionTrigger(t.Context(), jobs, slog.New(slog.DiscardHandler), counter.request)
	run := func(source app.SourceReport) int {
		before := counter.count
		observe(t.Context(), app.CollectReport{Sources: []app.SourceReport{source}})
		return counter.count - before
	}

	if got := run(app.SourceReport{Fetched: 4, Duplicates: 3, Rejected: 1, PublishFailed: 1}); got != 0 {
		t.Fatalf("nothing stored: requests = %d", got)
	}
	if got := run(app.SourceReport{Published: 1}); got != 1 {
		t.Fatalf("published: requests = %d", got)
	}
	if got := run(app.SourceReport{Listed: 1}); got != 1 {
		t.Fatalf("listed: requests = %d", got)
	}
	jobs.count = 4
	if got := run(app.SourceReport{PublishFailed: 1}); got != 1 {
		t.Fatalf("stored and not published: requests = %d", got)
	}
	if got := run(app.SourceReport{PublishFailed: 1}); got != 0 {
		t.Fatalf("nothing new since the last run: requests = %d", got)
	}
}

func TestACollectionRunRequestsASnapshotWhenTheJobsCannotBeCounted(t *testing.T) {
	jobs := &countedJobs{err: errBoom}
	counter := &requestCounter{}
	var logs bytes.Buffer
	observe := collectionTrigger(t.Context(), jobs, slog.New(slog.NewTextHandler(&logs, nil)), counter.request)

	observe(t.Context(), app.CollectReport{})

	if counter.count != 1 || !strings.Contains(logs.String(), "cannot count the jobs") {
		t.Fatalf("requests = %d, logs = %s", counter.count, logs.String())
	}
}

func TestRunAsksForASnapshotAfterACollectionRunThatPublished(t *testing.T) {
	clock := &fixedClock{now: time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)}
	session := &fakeDiscordSession{t: t}
	srv := httptest.NewServer(session)
	defer srv.Close()
	held := make(chan struct{})
	rt := defaultCollectionRuntime()
	rt.Clock = clock
	rt.HTTPServe = nil
	rt.BackupClock = clock
	rt.BackupSleep = func(ctx context.Context, d time.Duration) error {
		if d == 5*time.Minute {
			close(held)
		}
		<-ctx.Done()
		return ctx.Err()
	}
	rt.Starter = func(ctx context.Context, deps collectionDeps) error {
		deps.OnRun(ctx, app.CollectReport{Sources: []app.SourceReport{{Published: 1}}})
		select {
		case <-held:
			return nil
		case <-time.After(5 * time.Second):
			return errBoom
		}
	}
	env := validEnv(t, map[string]string{"DATABASE_PATH": seedDatabase(t, clock)})
	var out bytes.Buffer

	code := runWith(t.Context(), nil, lookupFrom(env), &out, serveWithSession(srv.URL, nil), rt)

	if code != 0 || strings.Contains(out.String(), "collection stopped") {
		t.Fatalf("code = %d, output %q; want a held snapshot", code, out.String())
	}
}

func TestRunUploadsASnapshotAfterASetupRecordIsSavedInAnEmptyDatabase(t *testing.T) {
	uploaded := make(chan string, 4)
	srv := localB2Server(t, uploaded)
	rt := defaultCollectionRuntime()
	rt.B2AuthURL = srv.URL + "/b2api/v4/b2_authorize_account"
	rt.B2Transport = srv.Client().Transport
	serve := func(
		ctx context.Context,
		_ config.Config,
		store app.RecordStore,
		_ map[string]app.Messages,
		_ app.TagEmoji,
		_ *slog.Logger,
		_ ...discord.BotOption,
	) error {
		record := app.SetupRecord{GuildID: "g", ForumID: "f", Locale: app.LocaleEnglish}
		if err := store.WriteSetup(ctx, record); err != nil {
			return errors.Join(errBoom, err)
		}
		select {
		case name := <-uploaded:
			uploaded <- name
		case <-time.After(5 * time.Second):
		}
		return nil
	}
	var out bytes.Buffer
	env := b2Env(t)

	code := runWith(context.Background(), nil, lookupFrom(env), &out, serve, rt)

	if code != 0 || len(uploaded) != 1 {
		t.Fatalf("code = %d, uploads = %d, output %q; want one upload", code, len(uploaded), out.String())
	}
	if got := backupNames(t, backupDir(filepath.Clean(env["DATABASE_PATH"]))); len(got) != 1 {
		t.Fatalf("snapshots = %v, want one", got)
	}
}
