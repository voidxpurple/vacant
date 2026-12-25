package scheduler_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"vacant/internal/adapters/scheduler"
	"vacant/internal/app"
	"vacant/internal/testkit"
)

var start = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

func lowest() float64  { return 0 }
func highest() float64 { return 1 }

type run struct {
	name string
	at   time.Time
}

type harness struct {
	clock    *testkit.FakeClock
	lastRuns *testkit.FakeLastRuns
	logs     bytes.Buffer
	runs     []run
	cancel   context.CancelFunc
	ctx      context.Context
	limit    int
}

func newHarness(limit int) *harness {
	h := &harness{
		clock:    testkit.NewFakeClock(start),
		lastRuns: testkit.NewFakeLastRuns(),
	}
	h.restart(limit)
	return h
}

func (h *harness) restart(limit int) {
	h.ctx, h.cancel = context.WithCancel(context.Background())
	h.limit = limit
}

func (h *harness) log() *slog.Logger {
	return slog.New(slog.NewJSONHandler(&h.logs, nil))
}

func (h *harness) seedAtStart(t *testing.T, names ...string) {
	t.Helper()
	for _, name := range names {
		h.seed(t, name, start)
	}
}

func (h *harness) sleep(ctx context.Context, d time.Duration) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("sleep: %w", err)
	}
	h.clock.Advance(d)
	return nil
}

func (h *harness) record(name string) {
	h.runs = append(h.runs, run{name: name, at: h.clock.Now()})
	if len(h.runs) >= h.limit {
		h.cancel()
	}
}

func (h *harness) source(name string, interval time.Duration, results ...app.CollectReport) scheduler.Source {
	calls := 0
	return scheduler.Source{
		Name:     name,
		Interval: interval,
		Run: func(_ context.Context) (app.CollectReport, error) {
			h.record(name)
			var report app.CollectReport
			if len(results) > 0 {
				report = results[min(calls, len(results)-1)]
			}
			calls++
			return report, nil
		},
	}
}

func (h *harness) build(t *testing.T, random func() float64, sources ...scheduler.Source) *scheduler.Scheduler {
	t.Helper()
	s, err := scheduler.New(h.clock, h.sleep, random, h.lastRuns, h.log(), sources)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return s
}

func failed() app.CollectReport {
	return app.CollectReport{Sources: []app.SourceReport{{Err: errors.New("fetch")}}}
}

func succeeded() app.CollectReport {
	return app.CollectReport{Sources: []app.SourceReport{{Fetched: 1}}}
}

func publishFailed() app.CollectReport {
	return app.CollectReport{Sources: []app.SourceReport{{PublishFailed: 1, PublishErr: errors.New("post")}}}
}

func offsets(h *harness, name string) []time.Duration {
	var out []time.Duration
	for _, r := range h.runs {
		if r.name == name {
			out = append(out, r.at.Sub(start))
		}
	}
	return out
}

func equal(a, b []time.Duration) bool {
	return slices.Equal(a, b)
}

func TestSourcesRunAtTheirOwnTimes(t *testing.T) {
	h := newHarness(5)
	s := h.build(t, lowest,
		h.source("slow", 2*time.Hour),
		h.source("fast", time.Hour),
	)
	if err := s.Run(h.ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got, want := offsets(h, "fast"), []time.Duration{0, time.Hour, 2 * time.Hour}; !equal(got, want) {
		t.Errorf("fast ran at %v, want %v", got, want)
	}
	if got, want := offsets(h, "slow"), []time.Duration{0, 2 * time.Hour}; !equal(got, want) {
		t.Errorf("slow ran at %v, want %v", got, want)
	}
}

func TestDeclaredNoIntervalRunsEveryHour(t *testing.T) {
	h := newHarness(2)
	s := h.build(t, lowest, h.source("a", 0))
	if err := s.Run(h.ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got, want := offsets(h, "a"), []time.Duration{0, time.Hour}; !equal(got, want) {
		t.Errorf("ran at %v, want %v", got, want)
	}
}

func TestIntervalBelowOneHourIsAnErrorAndRunsNothing(t *testing.T) {
	h := newHarness(1)
	if !rejects(h, h.source("a", 59*time.Minute)) {
		t.Fatal("New accepted an interval of 59 minutes")
	}
	if len(h.runs) != 0 {
		t.Errorf("ran %d times, want none", len(h.runs))
	}
}

func rejects(h *harness, sources ...scheduler.Source) bool {
	s, err := scheduler.New(h.clock, h.sleep, lowest, h.lastRuns, h.log(), sources)
	return err != nil && s == nil
}

func TestSourceWithoutNameOrRunIsAnError(t *testing.T) {
	h := newHarness(1)
	if !rejects(h, scheduler.Source{Run: h.source("a", 0).Run}) {
		t.Error("New accepted a source without a name")
	}
	if !rejects(h, scheduler.Source{Name: "a"}) {
		t.Error("New accepted a source without a run function")
	}
}

func TestDuplicateSourceNameIsAnError(t *testing.T) {
	h := newHarness(1)
	if !rejects(h, h.source("a", 0), h.source("a", 0)) {
		t.Fatal("New accepted two sources with the same name")
	}
}

func TestJitterAfterSuccessIsBetweenZeroAndTenPercent(t *testing.T) {
	tests := []struct {
		name   string
		random func() float64
		want   time.Duration
	}{
		{"lowest", lowest, time.Hour},
		{"highest", highest, time.Hour + 6*time.Minute},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(2)
			s := h.build(t, tt.random, h.source("a", time.Hour))
			if err := s.Run(h.ctx); err != nil {
				t.Fatalf("Run: %v", err)
			}
			if got := h.runs[1].at.Sub(h.runs[0].at); got != tt.want {
				t.Errorf("delay after a success %v, want %v", got, tt.want)
			}
		})
	}
}

func TestJitterAfterFailureIsTenPercentEitherWay(t *testing.T) {
	tests := []struct {
		name   string
		random func() float64
		want   time.Duration
	}{
		{"lowest", lowest, 54 * time.Second},
		{"highest", highest, 66 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(2)
			s := h.build(t, tt.random, h.source("a", time.Hour, failed()))
			if err := s.Run(h.ctx); err != nil {
				t.Fatalf("Run: %v", err)
			}
			if got := h.runs[1].at.Sub(h.runs[0].at); got != tt.want {
				t.Errorf("delay after first failure %v, want %v", got, tt.want)
			}
		})
	}
}

func middle() float64 { return 0.5 }

func TestBackoffDoublesAndStopsAtTheCap(t *testing.T) {
	h := newHarness(10)
	s := h.build(t, middle, h.source("a", time.Hour, failed()))
	if err := s.Run(h.ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	want := []time.Duration{
		time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute,
		16 * time.Minute, 32 * time.Minute, time.Hour, time.Hour, time.Hour,
	}
	for i, w := range want {
		got := h.runs[i+1].at.Sub(h.runs[i].at)
		if got != w {
			t.Errorf("delay %d is %v, want %v", i+1, got, w)
		}
	}
}

func TestBackoffCapNeverExceedsTheLargestInterval(t *testing.T) {
	h := newHarness(20)
	s := h.build(t, highest, h.source("a", time.Hour, failed()))
	if err := s.Run(h.ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	for i := 1; i < len(h.runs); i++ {
		if got := h.runs[i].at.Sub(h.runs[i-1].at); got > time.Hour+6*time.Minute {
			t.Errorf("delay %d is %v, above the cap with jitter", i, got)
		}
	}
}

func TestSuccessResetsBackoff(t *testing.T) {
	h := newHarness(5)
	s := h.build(t, middle, h.source("a", time.Hour, failed(), failed(), succeeded(), failed(), failed()))
	if err := s.Run(h.ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	want := []time.Duration{time.Minute, 2 * time.Minute, time.Hour + 3*time.Minute, time.Minute}
	for i, w := range want {
		got := h.runs[i+1].at.Sub(h.runs[i].at)
		if got != w {
			t.Errorf("delay %d is %v, want %v", i+1, got, w)
		}
	}
}

func TestPublishFailureNeverCountsAndNeverResets(t *testing.T) {
	h := newHarness(4)
	s := h.build(t, middle, h.source("a", time.Hour, failed(), publishFailed(), failed()))
	if err := s.Run(h.ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	want := []time.Duration{time.Minute, time.Minute, 2 * time.Minute}
	for i, w := range want {
		got := h.runs[i+1].at.Sub(h.runs[i].at)
		if got != w {
			t.Errorf("delay %d is %v, want %v", i+1, got, w)
		}
	}
}

func TestPublishFailureAloneKeepsTheInterval(t *testing.T) {
	h := newHarness(3)
	s := h.build(t, lowest, h.source("a", time.Hour, publishFailed()))
	if err := s.Run(h.ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got, want := offsets(h, "a"), []time.Duration{0, time.Hour, 2 * time.Hour}; !equal(got, want) {
		t.Errorf("ran at %v, want %v", got, want)
	}
}

func TestEarliestDueRunsFirstAfterALongRun(t *testing.T) {
	h := newHarness(3)
	long := scheduler.Source{
		Name:     "a",
		Interval: 2 * time.Hour,
		Run: func(_ context.Context) (app.CollectReport, error) {
			h.record("a")
			h.clock.Advance(3 * time.Hour)
			return succeeded(), nil
		},
	}
	h.seedAtStart(t, "a", "b")
	s := h.build(t, lowest, h.source("b", time.Hour), long)
	if err := s.Run(h.ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if h.runs[0].name != "b" || h.runs[1].name != "a" {
		t.Fatalf("order %v, want b then a", h.runs)
	}
}

func TestLongRunDelaysTheOthersAndDelayCountsFromItsEnd(t *testing.T) {
	h := newHarness(4)
	slow := scheduler.Source{
		Name:     "a",
		Interval: time.Hour,
		Run: func(_ context.Context) (app.CollectReport, error) {
			h.record("a")
			h.clock.Advance(30 * time.Minute)
			return succeeded(), nil
		},
	}
	s := h.build(t, lowest, slow)
	if err := s.Run(h.ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got, want := offsets(h, "a")[:2], []time.Duration{0, time.Hour + 30*time.Minute}; !equal(got, want) {
		t.Errorf("ran at %v, want %v", got, want)
	}
}

func TestDueTimeTieGoesToTheFirstByName(t *testing.T) {
	h := newHarness(2)
	s := h.build(t, lowest, h.source("b", time.Hour), h.source("a", time.Hour))
	if err := s.Run(h.ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if h.runs[0].name != "a" || h.runs[1].name != "b" {
		t.Errorf("order %v, want a then b", h.runs)
	}
}

func TestSourcesDueDuringARunKeepTheEarliestFirst(t *testing.T) {
	h := newHarness(3)
	blocker := scheduler.Source{
		Name:     "c",
		Interval: time.Hour,
		Run: func(_ context.Context) (app.CollectReport, error) {
			h.record("c")
			h.clock.Advance(4 * time.Hour)
			return succeeded(), nil
		},
	}
	h.seedAtStart(t, "a", "b", "c")
	s := h.build(t, lowest,
		h.source("a", 2*time.Hour),
		h.source("b", 90*time.Minute),
		blocker,
	)
	if err := s.Run(h.ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	var names []string
	for _, r := range h.runs {
		names = append(names, r.name)
	}
	if got, want := names, []string{"c", "b", "a"}; len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Errorf("order %v, want %v", got, want)
	}
}

func TestCancelledContextStartsNothing(t *testing.T) {
	h := newHarness(1)
	h.cancel()
	s := h.build(t, lowest, h.source("a", time.Hour))
	if err := s.Run(h.ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(h.runs) != 0 {
		t.Errorf("ran %d times, want none", len(h.runs))
	}
}

func TestCancelDuringARunFinishesItAndStartsNoMore(t *testing.T) {
	h := newHarness(1)
	s := h.build(t, lowest, h.source("a", time.Hour), h.source("b", time.Hour))
	if err := s.Run(h.ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(h.runs) != 1 {
		t.Errorf("ran %d times, want 1", len(h.runs))
	}
}

func TestCancelledRunDoesNotCountAsAFailure(t *testing.T) {
	h := newHarness(100)
	calls := 0
	src := scheduler.Source{
		Name:     "a",
		Interval: time.Hour,
		Run: func(_ context.Context) (app.CollectReport, error) {
			calls++
			h.cancel()
			return failed(), context.Canceled
		},
	}
	s := h.build(t, lowest, src)
	if err := s.Run(h.ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if calls != 1 {
		t.Errorf("ran %d times, want 1", calls)
	}
}

func TestSleepErrorWithLiveContextIsReturned(t *testing.T) {
	h := newHarness(2)
	boom := errors.New("sleep broke")
	s, err := scheduler.New(h.clock, func(context.Context, time.Duration) error { return boom }, lowest,
		h.lastRuns, h.log(), []scheduler.Source{h.source("a", time.Hour)})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := s.Run(h.ctx); !errors.Is(err, boom) {
		t.Errorf("Run error %v, want %v", err, boom)
	}
}

func TestRunErrorIsObservedAndDoesNotCountAsFailure(t *testing.T) {
	h := newHarness(3)
	boom := errors.New("publish ordering")
	var seen []error
	src := scheduler.Source{
		Name:     "a",
		Interval: time.Hour,
		Run: func(_ context.Context) (app.CollectReport, error) {
			h.record("a")
			return app.CollectReport{}, boom
		},
	}
	s := h.build(t, lowest, src)
	s.Observe(func(_ string, _ app.CollectReport, err error) { seen = append(seen, err) })
	if err := s.Run(h.ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(seen) != 3 || !errors.Is(seen[0], boom) {
		t.Errorf("observed %v, want three %v", seen, boom)
	}
	if got, want := offsets(h, "a"), []time.Duration{0, time.Hour, 2 * time.Hour}; !equal(got, want) {
		t.Errorf("ran at %v, want %v", got, want)
	}
}

func TestNoSourcesReturnsAtOnce(t *testing.T) {
	h := newHarness(1)
	s := h.build(t, lowest)
	if err := s.Run(h.ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
}

func TestSleepContextWaitsForTheDuration(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		begin := time.Now()
		if err := scheduler.SleepContext(context.Background(), time.Hour); err != nil {
			t.Fatalf("SleepContext: %v", err)
		}
		if got := time.Since(begin); got != time.Hour {
			t.Errorf("waited %v, want 1h", got)
		}
	})
}

func TestSleepContextEndsAtOnceWhenCancelled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		begin := time.Now()
		go func() {
			if err := scheduler.SleepContext(context.Background(), time.Minute); err != nil {
				t.Error(err)
			}
			cancel()
		}()
		err := scheduler.SleepContext(ctx, time.Hour)
		if !errors.Is(err, context.Canceled) {
			t.Errorf("error %v, want context.Canceled", err)
		}
		if got := time.Since(begin); got != time.Minute {
			t.Errorf("returned after %v, want 1m", got)
		}
	})
}

func TestSleepContextWithNoDurationReturnsAtOnce(t *testing.T) {
	if err := scheduler.SleepContext(context.Background(), 0); err != nil {
		t.Errorf("SleepContext: %v", err)
	}
}
