package discord

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"vacant/internal/app"
)

var _ app.DMNotifier = (*DMWorker)(nil)

type DMWorker struct {
	deliver       *app.DeliverDMs
	retryInterval time.Duration
	wait          Wait
	log           *slog.Logger
	notify        chan struct{}
}

func NewDMWorker(
	deliver *app.DeliverDMs,
	retryInterval time.Duration,
	wait Wait,
	log *slog.Logger,
) (*DMWorker, error) {
	switch {
	case deliver == nil:
		return nil, errors.New("DM worker needs a deliver use case")
	case retryInterval <= 0:
		return nil, errors.New("DM worker needs a positive retry interval")
	case wait == nil:
		return nil, errors.New("DM worker needs a wait function")
	}
	return &DMWorker{
		deliver:       deliver,
		retryInterval: retryInterval,
		wait:          wait,
		log:           log,
		notify:        make(chan struct{}, 1),
	}, nil
}

func (w *DMWorker) NotifyPendingDMs() {
	select {
	case w.notify <- struct{}{}:
	default:
	}
}

func (w *DMWorker) Run(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}
		err := w.deliver.DeliverPending(ctx)
		if err != nil && ctx.Err() == nil && w.log != nil {
			w.log.WarnContext(ctx, "pending DM pass did not finish", "error", err)
		}
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			w.waitRetry(ctx)
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-w.notify:
		}
	}
}

func (w *DMWorker) waitRetry(ctx context.Context) {
	waitCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := w.wait(waitCtx, w.retryInterval); err != nil && waitCtx.Err() == nil && w.log != nil {
			w.log.WarnContext(ctx, "DM retry wait failed", "error", err)
		}
	}()
	select {
	case <-ctx.Done():
		cancel()
		<-done
	case <-w.notify:
		cancel()
		<-done
	case <-done:
		cancel()
	}
}
