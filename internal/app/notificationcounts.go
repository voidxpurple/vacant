package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"
)

const countDayLength = 24 * time.Hour

type DMOutcome string

const (
	DMDelivered DMOutcome = "delivered"
	DMRefused   DMOutcome = "refused"
)

type NotificationCounts struct {
	Day       string
	Members   int
	Queued    int
	Delivered int
	Refused   int
}

type NotificationCountStore interface {
	OpenCountDays(ctx context.Context, before string) ([]string, error)
	CloseCountDay(ctx context.Context, day string, members int) (NotificationCounts, bool, error)
}

type MemberFilterLister interface {
	ListFilters(ctx context.Context) ([]MemberFilter, error)
}

type DayWait func(ctx context.Context, d time.Duration) error

func CountDay(at time.Time) string {
	return at.UTC().Format(time.DateOnly)
}

type SummarizeNotifications struct {
	counts    NotificationCountStore
	filters   MemberFilterLister
	setup     SetupReader
	bundles   map[string]Messages
	resultLog ResultLogWriter
	clock     Clock
	wait      DayWait
	logger    *slog.Logger
}

func NewSummarizeNotifications(
	counts NotificationCountStore,
	filters MemberFilterLister,
	setup SetupReader,
	bundles map[string]Messages,
	resultLog ResultLogWriter,
	clock Clock,
	wait DayWait,
	logger *slog.Logger,
) (*SummarizeNotifications, error) {
	switch {
	case counts == nil:
		return nil, errors.New("summarize notifications needs a notification count store")
	case filters == nil:
		return nil, errors.New("summarize notifications needs a member filter lister")
	case setup == nil:
		return nil, errors.New("summarize notifications needs a setup reader")
	case resultLog == nil:
		return nil, errors.New("summarize notifications needs a result log writer")
	case clock == nil:
		return nil, errors.New("summarize notifications needs a clock")
	case wait == nil:
		return nil, errors.New("summarize notifications needs a wait function")
	case logger == nil:
		return nil, errors.New("summarize notifications needs a logger")
	}
	return &SummarizeNotifications{
		counts:    counts,
		filters:   filters,
		setup:     setup,
		bundles:   bundles,
		resultLog: resultLog,
		clock:     clock,
		wait:      wait,
		logger:    logger,
	}, nil
}

func (s *SummarizeNotifications) Run(ctx context.Context) error {
	running := startOfDay(s.clock.Now())
	s.closeDays(ctx, s.openDays(ctx, running))
	for {
		if err := s.wait(ctx, running.Add(countDayLength).Sub(s.clock.Now())); err != nil {
			return fmt.Errorf("wait for the end of the day: %w", err)
		}
		today := startOfDay(s.clock.Now())
		if !today.After(running) {
			continue
		}
		ended := append(s.openDays(ctx, today), CountDay(running))
		slices.Sort(ended)
		s.closeDays(ctx, slices.Compact(ended))
		running = today
	}
}

func startOfDay(at time.Time) time.Time {
	return at.UTC().Truncate(countDayLength)
}

func (s *SummarizeNotifications) openDays(ctx context.Context, before time.Time) []string {
	days, err := s.counts.OpenCountDays(ctx, CountDay(before))
	if err != nil {
		s.logger.WarnContext(ctx, "cannot list the days to summarize", "error", err)
		return nil
	}
	return days
}

func (s *SummarizeNotifications) closeDays(ctx context.Context, days []string) {
	if len(days) == 0 {
		return
	}
	filters, err := s.filters.ListFilters(ctx)
	if err != nil {
		s.logger.WarnContext(ctx, "cannot count the members with filters", "error", err)
		return
	}
	members := 0
	for _, filter := range filters {
		if !filter.IsEmpty() {
			members++
		}
	}
	for _, day := range days {
		counts, closed, err := s.counts.CloseCountDay(ctx, day, members)
		if err != nil {
			s.logger.WarnContext(ctx, "cannot close the notification counts", "day", day, "error", err)
			continue
		}
		if closed {
			s.send(ctx, counts)
		}
	}
}

func (s *SummarizeNotifications) send(ctx context.Context, counts NotificationCounts) {
	renderer, ok, err := recordedLogRenderer(ctx, s.setup, s.bundles)
	if err != nil {
		s.logger.WarnContext(ctx, "cannot render the notification summary", "day", counts.Day, "error", err)
	}
	if !ok {
		return
	}
	if err := s.resultLog.WriteBatch(ctx, renderer.RenderNotificationSummary(counts)); err != nil {
		s.logger.WarnContext(ctx, "notification summary not sent", "day", counts.Day, "error", err)
	}
}
