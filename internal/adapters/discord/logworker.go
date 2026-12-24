package discord

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"

	"vacant/internal/app"
)

var _ app.ResultLogWriter = (*LogWorker)(nil)

type LogWorker struct {
	writer *LogWriter
	log    *slog.Logger
	notify chan struct{}

	mu    sync.Mutex
	queue []app.ResultBatch
}

func NewLogWorker(writer *LogWriter, log *slog.Logger) (*LogWorker, error) {
	if writer == nil {
		return nil, errors.New("log worker needs a log writer")
	}
	return &LogWorker{
		writer: writer,
		log:    log,
		notify: make(chan struct{}, 1),
	}, nil
}

func (w *LogWorker) WriteBatch(ctx context.Context, batch app.ResultBatch) error {
	if len(batch.Entries) == 0 {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("write log batch: %w", err)
	}
	batch.Entries = slices.Clone(batch.Entries)
	w.mu.Lock()
	w.queue = append(w.queue, batch)
	w.mu.Unlock()
	select {
	case w.notify <- struct{}{}:
	default:
	}
	return nil
}

func (w *LogWorker) Run(ctx context.Context) {
	for {
		batch, ok := w.nextBatch()
		if !ok {
			select {
			case <-ctx.Done():
				return
			case <-w.notify:
				continue
			}
		}
		if ctx.Err() != nil {
			return
		}
		if err := w.writer.WriteBatch(ctx, batch); err != nil && ctx.Err() == nil && w.log != nil {
			w.log.WarnContext(ctx, "log batch failed", "error", err)
		}
	}
}

func (w *LogWorker) nextBatch() (app.ResultBatch, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.queue) == 0 {
		return app.ResultBatch{}, false
	}
	batch := w.queue[0]
	w.queue[0] = app.ResultBatch{}
	w.queue = w.queue[1:]
	if len(w.queue) == 0 {
		w.queue = nil
	}
	return batch, true
}
