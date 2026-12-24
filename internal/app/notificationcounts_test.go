package app_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

var errDayOver = errors.New("no more days")

type fakeCountStore struct {
	open     map[string]app.NotificationCounts
	closed   map[string]app.NotificationCounts
	openErr  error
	closeErr error
}

func (s *fakeCountStore) OpenCountDays(_ context.Context, before string) ([]string, error) {
	if s.openErr != nil {
		return nil, s.openErr
	}
	return slices.DeleteFunc(slices.Sorted(maps.Keys(s.open)), func(day string) bool { return day >= before }), nil
}

func (s *fakeCountStore) CloseCountDay(
	_ context.Context, day string, members int,
) (app.NotificationCounts, bool, error) {
	if s.closeErr != nil {
		return app.NotificationCounts{}, false, s.closeErr
	}
	if _, done := s.closed[day]; done {
		return app.NotificationCounts{}, false, nil
	}
	counts := s.open[day]
	counts.Day, counts.Members = day, members
	delete(s.open, day)
	s.closed[day] = counts
	return counts, true, nil
}

type summaryHarness struct {
	counts    *fakeCountStore
	filters   *testkit.FakeMemberFilterStore
	setup     *testkit.FakeSetupRecords
	resultLog *fakeResultLog
	clock     *testkit.FakeClock
	logs      *bytes.Buffer
	waits     []time.Duration
	steps     []time.Duration
	useCase   *app.SummarizeNotifications
}

func newSummaryHarness(t *testing.T, locale, logForumID string) *summaryHarness {
	t.Helper()
	h := &summaryHarness{
		counts: &fakeCountStore{
			open:   map[string]app.NotificationCounts{},
			closed: map[string]app.NotificationCounts{},
		},
		filters:   testkit.NewFakeMemberFilterStore(),
		setup:     testkit.NewFakeSetupRecords(),
		resultLog: &fakeResultLog{},
		clock:     testkit.NewFakeClock(time.Date(2026, 12, 24, 22, 0, 0, 0, time.UTC)),
		logs:      &bytes.Buffer{},
	}
	record, err := app.NewSetupRecord("1", "100", locale)
	if err != nil {
		t.Fatalf("NewSetupRecord: %v", err)
	}
	record.LogForumID = logForumID
	if err := h.setup.WriteSetup(t.Context(), record); err != nil {
		t.Fatalf("WriteSetup: %v", err)
	}
	h.useCase, err = app.NewSummarizeNotifications(
		h.counts, h.filters, h.setup,
		map[string]app.Messages{
			app.LocaleEnglish:    logEnglishMessages(),
			app.LocalePortuguese: logPortugueseMessages(),
		},
		h.resultLog, h.clock, h.wait, slog.New(slog.NewTextHandler(h.logs, nil)),
	)
	if err != nil {
		t.Fatalf("NewSummarizeNotifications: %v", err)
	}
	return h
}

func (h *summaryHarness) wait(_ context.Context, d time.Duration) error {
	h.waits = append(h.waits, d)
	if len(h.steps) == 0 {
		return errDayOver
	}
	h.clock.Advance(h.steps[0])
	h.steps = h.steps[1:]
	return nil
}

func (h *summaryHarness) run(t *testing.T, steps ...time.Duration) {
	t.Helper()
	h.steps = steps
	if err := h.useCase.Run(t.Context()); !errors.Is(err, errDayOver) {
		t.Fatalf("Run = %v, want it to end only with the wait", err)
	}
}

func (h *summaryHarness) subscribe(t *testing.T, userIDs ...string) {
	t.Helper()
	for _, userID := range userIDs {
		if err := h.filters.ReplaceAreas(t.Context(), userID, []domain.Area{domain.AreaBackend}); err != nil {
			t.Fatalf("ReplaceAreas: %v", err)
		}
	}
}

func (h *summaryHarness) summaries() []string {
	var out []string
	for _, batch := range h.resultLog.batches {
		out = append(out, batch.Entries...)
	}
	return out
}

func TestTheEndOfADaySendsOneSummaryOfItsFourCounts(t *testing.T) {
	h := newSummaryHarness(t, app.LocaleEnglish, "9900")
	h.subscribe(t, "777000111", "777000222")
	if err := h.filters.SetIncludeNoStack(t.Context(), "777000333", false); err != nil {
		t.Fatalf("SetIncludeNoStack: %v", err)
	}
	h.counts.open["2026-12-24"] = app.NotificationCounts{Queued: 3, Delivered: 2, Refused: 1}

	h.run(t, 2*time.Hour)

	if len(h.resultLog.batches) != 1 {
		t.Fatalf("batches = %+v, want one summary", h.resultLog.batches)
	}
	batch := h.resultLog.batches[0]
	if batch.Source != app.NotificationSummarySource || batch.Title != "Daily summary" || batch.Intro != "Daily summary" {
		t.Fatalf("batch = %+v, want the summary post titled by its bundle key", batch)
	}
	want := "Day: 2026-12-24\nMembers: 2\nQueued: 3\nDelivered: 2\nRefused: 1"
	if !slices.Equal(batch.Entries, []string{want}) {
		t.Fatalf("entries = %q, want %q", batch.Entries, want)
	}
	if strings.Contains(h.logs.String()+batch.Entries[0], "777000") {
		t.Fatalf("a user id leaked: %q %q", batch.Entries[0], h.logs.String())
	}
	if !slices.Equal(h.waits, []time.Duration{2 * time.Hour, 24 * time.Hour}) {
		t.Fatalf("waits = %v, want the time left of each UTC day", h.waits)
	}
}

func TestADayWithoutNotificationsAlsoGetsItsSummary(t *testing.T) {
	h := newSummaryHarness(t, app.LocalePortuguese, "9900")

	h.run(t, 2*time.Hour)

	want := "Dia: 2026-12-24\nMembros: 0\nNa fila: 0\nEntregues: 0\nRecusadas: 0"
	if got := h.summaries(); !slices.Equal(got, []string{want}) {
		t.Fatalf("summaries = %q, want %q", got, want)
	}
}

func TestDaysEndedWhileStoppedGetTheirSummaryAtTheNextStartOnce(t *testing.T) {
	h := newSummaryHarness(t, app.LocaleEnglish, "9900")
	h.counts.open["2026-12-21"] = app.NotificationCounts{Queued: 1}
	h.counts.open["2026-12-22"] = app.NotificationCounts{Queued: 2}
	h.counts.open["2026-12-24"] = app.NotificationCounts{Queued: 4}

	h.run(t)
	h.run(t)

	got := h.summaries()
	if len(got) != 2 || !strings.HasPrefix(got[0], "Day: 2026-12-21\n") || !strings.HasPrefix(got[1], "Day: 2026-12-22\n") {
		t.Fatalf("summaries = %q, want one for each ended day with counts", got)
	}
	if _, open := h.counts.open["2026-12-24"]; !open {
		t.Fatal("the running day was closed")
	}
}

func TestAWaitThatEndsEarlyDoesNotCloseTheRunningDay(t *testing.T) {
	h := newSummaryHarness(t, app.LocaleEnglish, "9900")

	h.run(t, time.Hour, 30*time.Minute)

	if len(h.counts.closed) != 0 {
		t.Fatalf("closed = %v, want the running day open", h.counts.closed)
	}
	if !slices.Equal(h.waits, []time.Duration{2 * time.Hour, time.Hour, 30 * time.Minute}) {
		t.Fatalf("waits = %v, want the time left each time", h.waits)
	}
}

func TestCountsAreClosedWithNoLogForumAndNothingIsSent(t *testing.T) {
	h := newSummaryHarness(t, app.LocaleEnglish, "")
	h.subscribe(t, "member-1")
	h.counts.open["2026-12-24"] = app.NotificationCounts{Queued: 1}

	h.run(t, 2*time.Hour)

	want := app.NotificationCounts{Day: "2026-12-24", Members: 1, Queued: 1}
	if got := h.counts.closed["2026-12-24"]; got != want {
		t.Fatalf("closed = %+v, want %+v", got, want)
	}
	if len(h.resultLog.batches) != 0 || h.logs.Len() != 0 {
		t.Fatalf("batches = %+v, logs = %q; want nothing", h.resultLog.batches, h.logs.String())
	}
}

func TestASummaryThatCannotBeSentIsNotSentAgain(t *testing.T) {
	h := newSummaryHarness(t, app.LocaleEnglish, "9900")
	h.counts.open["2026-12-23"] = app.NotificationCounts{Queued: 1}
	h.resultLog.err = errBoom
	h.run(t)
	h.resultLog.err = nil
	h.run(t)

	if got := h.summaries(); len(got) != 0 {
		t.Fatalf("summaries = %q, want none after the failed one", got)
	}
	if h.counts.closed["2026-12-23"].Queued != 1 || !strings.Contains(h.logs.String(), "level=WARN") {
		t.Fatalf("closed = %v, logs = %q; want the counts kept and a warning", h.counts.closed, h.logs.String())
	}
}

func TestSummarizeNotificationsWarnsAndGoesOnWhenAStoreFails(t *testing.T) {
	for name, breakStore := range map[string]func(*summaryHarness){
		"open days": func(h *summaryHarness) { h.counts.openErr = errBoom },
		"close day": func(h *summaryHarness) { h.counts.closeErr = errBoom },
		"filters":   func(h *summaryHarness) { h.filters.FailWith(errBoom) },
		"setup":     func(h *summaryHarness) { h.setup.FailWith(errBoom) },
	} {
		t.Run(name, func(t *testing.T) {
			h := newSummaryHarness(t, app.LocaleEnglish, "9900")
			h.counts.open["2026-12-23"] = app.NotificationCounts{Queued: 1}
			breakStore(h)

			h.run(t, 2*time.Hour)

			if len(h.waits) != 2 || !strings.Contains(h.logs.String(), "boom") {
				t.Fatalf("waits = %v, logs = %q; want a warning and the next day waited", h.waits, h.logs.String())
			}
		})
	}
}

func TestSummarizeNotificationsWarnsAboutABrokenBundle(t *testing.T) {
	setup := testkit.NewFakeSetupRecords()
	record, err := app.NewSetupRecord("1", "100", app.LocaleEnglish)
	if err != nil {
		t.Fatalf("NewSetupRecord: %v", err)
	}
	record.LogForumID = "9900"
	if err := setup.WriteSetup(t.Context(), record); err != nil {
		t.Fatalf("WriteSetup: %v", err)
	}
	for name, bundles := range map[string]map[string]app.Messages{
		"no bundle of the locale": {app.LocalePortuguese: logPortugueseMessages()},
		"no texts":                {app.LocaleEnglish: {}},
	} {
		t.Run(name, func(t *testing.T) {
			var logs bytes.Buffer
			resultLog := &fakeResultLog{}
			counts := &fakeCountStore{
				open:   map[string]app.NotificationCounts{"2026-12-23": {Queued: 1}},
				closed: map[string]app.NotificationCounts{},
			}
			useCase, err := app.NewSummarizeNotifications(
				counts, testkit.NewFakeMemberFilterStore(), setup, bundles, resultLog,
				testkit.NewFakeClock(time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)),
				func(context.Context, time.Duration) error { return errDayOver },
				slog.New(slog.NewTextHandler(&logs, nil)),
			)
			if err != nil {
				t.Fatalf("NewSummarizeNotifications: %v", err)
			}
			if err := useCase.Run(t.Context()); !errors.Is(err, errDayOver) {
				t.Fatalf("Run = %v", err)
			}
			if len(resultLog.batches) != 0 || !strings.Contains(logs.String(), "level=WARN") {
				t.Fatalf("batches = %v, logs = %q; want only a warning", resultLog.batches, logs.String())
			}
		})
	}
}

func TestNewSummarizeNotificationsNeedsEveryPort(t *testing.T) {
	counts := &fakeCountStore{}
	filters := testkit.NewFakeMemberFilterStore()
	setup := testkit.NewFakeSetupRecords()
	bundles := map[string]app.Messages{app.LocaleEnglish: logEnglishMessages()}
	resultLog := &fakeResultLog{}
	clock := testkit.NewFakeClock(time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC))
	wait := func(context.Context, time.Duration) error { return nil }
	logger := slog.New(slog.DiscardHandler)
	for name, build := range map[string]func() (*app.SummarizeNotifications, error){
		"counts": func() (*app.SummarizeNotifications, error) {
			return app.NewSummarizeNotifications(nil, filters, setup, bundles, resultLog, clock, wait, logger)
		},
		"filters": func() (*app.SummarizeNotifications, error) {
			return app.NewSummarizeNotifications(counts, nil, setup, bundles, resultLog, clock, wait, logger)
		},
		"setup": func() (*app.SummarizeNotifications, error) {
			return app.NewSummarizeNotifications(counts, filters, nil, bundles, resultLog, clock, wait, logger)
		},
		"result log": func() (*app.SummarizeNotifications, error) {
			return app.NewSummarizeNotifications(counts, filters, setup, bundles, nil, clock, wait, logger)
		},
		"clock": func() (*app.SummarizeNotifications, error) {
			return app.NewSummarizeNotifications(counts, filters, setup, bundles, resultLog, nil, wait, logger)
		},
		"wait": func() (*app.SummarizeNotifications, error) {
			return app.NewSummarizeNotifications(counts, filters, setup, bundles, resultLog, clock, nil, logger)
		},
		"logger": func() (*app.SummarizeNotifications, error) {
			return app.NewSummarizeNotifications(counts, filters, setup, bundles, resultLog, clock, wait, nil)
		},
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := build(); err == nil || got != nil {
				t.Fatalf("NewSummarizeNotifications without %s = %v, %v; want an error", name, got, err)
			}
		})
	}
}
