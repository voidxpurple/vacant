package scheduler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"vacant/internal/app"
)

const (
	DefaultInterval = time.Hour
	MinInterval     = time.Hour
	BackoffBase     = time.Minute
	BackoffCap      = time.Hour
	jitterShare     = 0.1
)

type Sleep func(ctx context.Context, d time.Duration) error

type Random func() float64

type Source struct {
	Name     string
	Interval time.Duration
	Run      func(ctx context.Context) (app.CollectReport, error)
}

type Observer func(name string, report app.CollectReport, err error)

type entry struct {
	source   Source
	interval time.Duration
	due      time.Time
	failures int
}

type Scheduler struct {
	clock    app.Clock
	sleep    Sleep
	random   Random
	runs     app.LastRunStore
	log      *slog.Logger
	cap      time.Duration
	observer Observer
	entries  []*entry
}

func New(
	clock app.Clock,
	sleep Sleep,
	random Random,
	runs app.LastRunStore,
	log *slog.Logger,
	sources []Source,
) (*Scheduler, error) {
	entries := make([]*entry, 0, len(sources))
	names := map[string]bool{}
	largest := time.Duration(0)
	for _, source := range sources {
		if source.Name == "" {
			return nil, errors.New("new scheduler: a source has no name")
		}
		if source.Run == nil {
			return nil, fmt.Errorf("new scheduler: source %q has no run function", source.Name)
		}
		if names[source.Name] {
			return nil, fmt.Errorf("new scheduler: source %q is listed twice", source.Name)
		}
		names[source.Name] = true
		interval := source.Interval
		if interval == 0 {
			interval = DefaultInterval
		}
		if interval < MinInterval {
			return nil, fmt.Errorf("new scheduler: source %q has an interval of %s, below %s",
				source.Name, interval, MinInterval)
		}
		largest = max(largest, interval)
		entries = append(entries, &entry{source: source, interval: interval})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].source.Name < entries[j].source.Name })
	return &Scheduler{
		clock:   clock,
		sleep:   sleep,
		random:  random,
		runs:    runs,
		log:     log,
		cap:     min(BackoffCap, largest),
		entries: entries,
	}, nil
}

func (s *Scheduler) Observe(observer Observer) {
	s.observer = observer
}

func (s *Scheduler) Run(ctx context.Context) error {
	start := s.clock.Now()
	for _, e := range s.entries {
		if stopped(ctx) {
			return nil
		}
		e.due = s.firstDue(ctx, e, start)
	}
	for {
		if stopped(ctx) || len(s.entries) == 0 {
			return nil
		}
		next := s.earliest()
		if wait := next.due.Sub(s.clock.Now()); wait > 0 {
			err := s.sleep(ctx, wait)
			if err != nil && !stopped(ctx) {
				return fmt.Errorf("scheduler wait for %s: %w", next.source.Name, err)
			}
		}
		if stopped(ctx) {
			return nil
		}
		s.recordRun(ctx, next.source.Name)
		report, err := next.source.Run(ctx)
		if !stopped(ctx) {
			s.recordRun(ctx, next.source.Name)
		}
		if s.observer != nil {
			s.observer(next.source.Name, report, err)
		}
		if stopped(ctx) {
			return nil
		}
		s.reschedule(next, outcomeOf(report))
	}
}

func (s *Scheduler) firstDue(ctx context.Context, e *entry, start time.Time) time.Time {
	last, found, err := s.runs.ReadLastRun(ctx, e.source.Name)
	if err != nil {
		s.log.ErrorContext(ctx, "cannot read the last run", "source", e.source.Name)
		return time.Time{}
	}
	if !found {
		return time.Time{}
	}
	if last.After(start) {
		last = start
	}
	return last.Add(e.interval)
}

func (s *Scheduler) recordRun(ctx context.Context, name string) {
	// why: the store drops fractions of a second, which would shorten the next interval
	at := s.clock.Now().Add(time.Second - time.Nanosecond).Truncate(time.Second)
	if err := s.runs.RecordLastRun(ctx, name, at); err != nil {
		s.log.ErrorContext(ctx, "cannot record the last run", "source", name)
	}
}

func stopped(ctx context.Context) bool {
	select {
	case <-ctx.Done():
		return true
	default:
		return false
	}
}

func (s *Scheduler) earliest() *entry {
	best := s.entries[0]
	for _, e := range s.entries[1:] {
		if e.due.Before(best.due) {
			best = e
		}
	}
	return best
}

func (s *Scheduler) reschedule(e *entry, result outcome) {
	switch result {
	case sourceFailed:
		e.failures++
	case succeeded:
		e.failures = 0
	}
	if e.failures == 0 {
		e.due = s.clock.Now().Add(s.delay(e.interval, false))
		return
	}
	backoff := min(BackoffBase<<min(e.failures-1, 30), s.cap)
	e.due = s.clock.Now().Add(s.delay(backoff, true))
}

func (s *Scheduler) delay(base time.Duration, both bool) time.Duration {
	spread := float64(base) * jitterShare
	draw := s.random()
	if both {
		return base + time.Duration(spread*(2*draw-1))
	}
	return base + time.Duration(spread*draw)
}

type outcome int

const (
	succeeded outcome = iota
	sourceFailed
	publishFailedOnly
)

func outcomeOf(report app.CollectReport) outcome {
	publishFailed := false
	for _, source := range report.Sources {
		if source.Err != nil {
			return sourceFailed
		}
		if source.PublishErr != nil || source.PublishFailed > 0 {
			publishFailed = true
		}
	}
	if publishFailed {
		return publishFailedOnly
	}
	return succeeded
}

func SleepContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return fmt.Errorf("sleep: %w", ctx.Err())
	case <-timer.C:
		return nil
	}
}
