package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"vacant/internal/adapters/scheduler"
	"vacant/internal/adapters/storage"
	"vacant/internal/app"
)

type summaryDeps struct {
	Filters   *storage.MemberFilterRepository
	Setup     app.SetupReader
	Bundles   map[string]app.Messages
	ResultLog app.ResultLogWriter
	Clock     app.Clock
	Wait      app.DayWait
	Log       *slog.Logger
}

func startNotificationSummaries(ctx context.Context, deps summaryDeps) (stop func()) {
	return scheduler.Background(ctx, func(ctx context.Context) error {
		wait := deps.Wait
		if wait == nil {
			wait = scheduler.SleepContext
		}
		summaries, err := app.NewSummarizeNotifications(
			deps.Filters, deps.Filters, deps.Setup, deps.Bundles, deps.ResultLog, deps.Clock, wait, deps.Log)
		if err != nil {
			return fmt.Errorf("notification summaries: %w", err)
		}
		if err := summaries.Run(ctx); err != nil {
			return fmt.Errorf("notification summaries: %w", err)
		}
		return nil
	}, func(err error) {
		if errors.Is(err, context.Canceled) {
			return
		}
		deps.Log.ErrorContext(ctx, "notification summaries stopped", "error", err)
	})
}
