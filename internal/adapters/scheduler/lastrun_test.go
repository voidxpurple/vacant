package scheduler_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"vacant/internal/adapters/scheduler"
	"vacant/internal/app"
)

func (h *harness) seed(t *testing.T, name string, at time.Time) {
	t.Helper()
	if err := h.lastRuns.RecordLastRun(context.Background(), name, at); err != nil {
		t.Fatalf("RecordLastRun: %v", err)
	}
}

func (h *harness) recordedOfA(t *testing.T) time.Time {
	t.Helper()
	at, found, err := h.lastRuns.ReadLastRun(context.Background(), "a")
	if err != nil || !found {
		t.Fatalf("ReadLastRun(a) = found %v, err %v", found, err)
	}
	return at
}

func (h *harness) names() []string {
	names := make([]string, 0, len(h.runs))
	for _, r := range h.runs {
		names = append(names, r.name)
	}
	return names
}

func (h *harness) runToEnd(t *testing.T, random func() float64, sources ...scheduler.Source) {
	t.Helper()
	if err := h.build(t, random, sources...).Run(h.ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
}

func TestFirstRunComesFromTheLastRecordedRun(t *testing.T) {
	tests := []struct {
		name     string
		recorded time.Duration
		want     time.Duration
	}{
		{"10 minutes old", -10 * time.Minute, 50 * time.Minute},
		{"exactly one interval old", -time.Hour, 0},
		{"2 hours old", -2 * time.Hour, 0},
		{"in the future", 2 * time.Hour, time.Hour},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(1)
			h.seed(t, "a", start.Add(tt.recorded))
			h.runToEnd(t, highest, h.source("a", time.Hour))
			if got := h.runs[0].at.Sub(start); got != tt.want {
				t.Errorf("first run after %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSourceWithNoRecordRunsAtOnce(t *testing.T) {
	h := newHarness(1)
	h.runToEnd(t, highest, h.source("a", time.Hour))
	if got := h.runs[0].at; got != start {
		t.Errorf("first run at %v, want %v", got, start)
	}
}

func TestOverdueSourceRunsOnceThenWaitsItsInterval(t *testing.T) {
	h := newHarness(2)
	h.seed(t, "a", start.Add(-3*time.Hour))
	h.runToEnd(t, lowest, h.source("a", time.Hour))
	if got, want := offsets(h, "a"), []time.Duration{0, time.Hour}; !equal(got, want) {
		t.Errorf("ran at %v, want %v", got, want)
	}
}

func TestNoRecordRunsFirstThenTheMostOverdue(t *testing.T) {
	h := newHarness(4)
	h.seed(t, "a", start.Add(-90*time.Minute))
	h.seed(t, "b", start.Add(-5*time.Hour))
	h.seed(t, "c", start.Add(-3*time.Hour))
	h.runToEnd(t, lowest,
		h.source("a", time.Hour), h.source("b", time.Hour), h.source("c", time.Hour), h.source("d", time.Hour))
	if got, want := h.names(), []string{"d", "b", "c", "a"}; !slices.Equal(got, want) {
		t.Errorf("order %v, want %v", got, want)
	}
}

func TestStartIsRecordedBeforeTheRunAndAgainWhenItEnds(t *testing.T) {
	for name, report := range map[string]app.CollectReport{"success": succeeded(), "failure": failed()} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(1)
			var during time.Time
			h.clock.Advance(time.Minute)
			s := h.build(t, middle, scheduler.Source{
				Name: "a",
				Run: func(context.Context) (app.CollectReport, error) {
					during = h.recordedOfA(t)
					h.clock.Advance(5 * time.Minute)
					return report, nil
				},
			})
			s.Observe(func(string, app.CollectReport, error) { h.cancel() })
			if err := s.Run(h.ctx); err != nil {
				t.Fatalf("Run: %v", err)
			}
			if want := start.Add(time.Minute); during != want {
				t.Errorf("record during the run %v, want %v", during, want)
			}
			if got, want := h.recordedOfA(t), start.Add(6*time.Minute); got != want {
				t.Errorf("record after the run %v, want %v", got, want)
			}
		})
	}
}

func TestRunCutShortKeepsTheMomentItStarted(t *testing.T) {
	h := newHarness(1)
	h.runToEnd(t, lowest, scheduler.Source{
		Name: "a",
		Run: func(context.Context) (app.CollectReport, error) {
			h.clock.Advance(5 * time.Minute)
			h.cancel()
			return failed(), context.Canceled
		},
	})
	if got := h.recordedOfA(t); got != start {
		t.Fatalf("record %v, want %v", got, start)
	}

	h.restart(1)
	h.clock.Advance(10 * time.Minute)
	h.runToEnd(t, lowest, h.source("a", time.Hour))

	if got, want := offsets(h, "a"), []time.Duration{time.Hour}; !equal(got, want) {
		t.Errorf("ran at %v, want %v", got, want)
	}
}

func TestRecordedMomentIsNeverEarlierThanTheClock(t *testing.T) {
	h := newHarness(1)
	h.clock.Advance(500 * time.Millisecond)
	h.runToEnd(t, lowest, h.source("a", time.Hour))
	if got, want := h.recordedOfA(t), start.Add(time.Second); got != want {
		t.Errorf("record %v, want %v", got, want)
	}
}

func TestRestartLoopNeverCallsASourceSoonerThanItsInterval(t *testing.T) {
	h := newHarness(100)
	for range 150 {
		h.restart(100)
		sleep := func(context.Context, time.Duration) error {
			h.cancel()
			return nil
		}
		s, err := scheduler.New(h.clock, sleep, lowest, h.lastRuns, h.log(),
			[]scheduler.Source{h.source("a", time.Hour)})
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		if err := s.Run(h.ctx); err != nil {
			t.Fatalf("Run: %v", err)
		}
		h.clock.Advance(time.Minute)
	}
	if got, want := offsets(h, "a"), []time.Duration{0, time.Hour, 2 * time.Hour}; !equal(got, want) {
		t.Errorf("ran at %v, want %v", got, want)
	}
}

type brokenRuns struct {
	read  error
	write error
}

func (b brokenRuns) ReadLastRun(context.Context, string) (time.Time, bool, error) {
	if b.read != nil {
		return start, true, b.read
	}
	return time.Time{}, false, nil
}

func (b brokenRuns) RecordLastRun(context.Context, string, time.Time) error { return b.write }

func TestLastRunFailureIsLoggedAndTheSchedulerGoesOn(t *testing.T) {
	broken := errors.New("secret detail")
	tests := []struct {
		name    string
		runs    brokenRuns
		message string
		lines   int
	}{
		{"read", brokenRuns{read: broken}, "cannot read the last run", 1},
		{"record", brokenRuns{write: broken}, "cannot record the last run", 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(2)
			s, err := scheduler.New(h.clock, h.sleep, lowest, tt.runs, h.log(),
				[]scheduler.Source{h.source("a", time.Hour)})
			if err != nil {
				t.Fatalf("New: %v", err)
			}
			if err := s.Run(h.ctx); err != nil {
				t.Fatalf("Run: %v", err)
			}
			if got, want := offsets(h, "a"), []time.Duration{0, time.Hour}; !equal(got, want) {
				t.Errorf("ran at %v, want %v", got, want)
			}
			logged := h.logs.String()
			if got := strings.Count(logged, `"level":"ERROR","msg":"`+tt.message+`","source":"a"}`); got != tt.lines {
				t.Errorf("%d error lines, want %d:\n%s", got, tt.lines, logged)
			}
			if strings.Contains(logged, "secret detail") {
				t.Errorf("log carries the error text:\n%s", logged)
			}
		})
	}
}
