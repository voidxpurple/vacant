package discord_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"vacant/internal/adapters/discord"
	"vacant/internal/app"
	"vacant/internal/testkit"
)

type notifyWriter struct {
	mu      sync.Mutex
	buf     strings.Builder
	written chan struct{}
}

func (w *notifyWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	n, err := w.buf.Write(p)
	w.mu.Unlock()
	select {
	case w.written <- struct{}{}:
	default:
	}
	if err != nil {
		return n, fmt.Errorf("write log buffer: %w", err)
	}
	return n, nil
}

func (w *notifyWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}

func notifyLogServer(inner *logServer, delivered chan<- string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		before := len(inner.messages())
		inner.ServeHTTP(w, r)
		msgs := inner.messages()
		if len(msgs) > before {
			delivered <- msgs[len(msgs)-1].content
		}
	})
}

func TestNewLogWorkerValidatesArguments(t *testing.T) {
	if w, err := discord.NewLogWorker(nil, nil); err == nil || w != nil {
		t.Fatalf("NewLogWorker(nil) = %v, %v; want error", w, err)
	}
}

func TestLogWorkerSendsBatchesAsynchronouslyInOrderWithoutBlockingOn429(t *testing.T) {
	srv := &logServer{
		t: t,
		fails: []*dmFailResponse{{
			status:     http.StatusTooManyRequests,
			message:    "You are being rate limited.",
			retryAfter: "2",
		}},
	}
	delivered := make(chan string, 4)
	httpSrv := testkit.NewServer(t, notifyLogServer(srv, delivered))
	client := clientFor(httpSrv.URL)
	store := testkit.NewFakeSetupRecords()
	record, err := app.NewSetupRecord("1", "1000", app.LocaleEnglish)
	if err != nil {
		t.Fatalf("NewSetupRecord: %v", err)
	}
	record.LogChannelID = "9900"
	if err := store.WriteSetup(t.Context(), record); err != nil {
		t.Fatalf("WriteSetup: %v", err)
	}

	waitStarted := make(chan struct{})
	releaseWait := make(chan struct{})
	var waitsMu sync.Mutex
	var waits []time.Duration
	wait := func(ctx context.Context, d time.Duration) error {
		waitsMu.Lock()
		waits = append(waits, d)
		waitsMu.Unlock()
		close(waitStarted)
		select {
		case <-releaseWait:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	writer, err := discord.NewLogWriter(store, client, wait, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("NewLogWriter: %v", err)
	}
	worker, err := discord.NewLogWorker(writer, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("NewLogWorker: %v", err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		worker.Run(ctx)
	}()

	if err := worker.WriteBatch(ctx, []string{"run1-msg1", "run1-msg2"}); err != nil {
		t.Fatalf("WriteBatch run1: %v", err)
	}
	select {
	case <-waitStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for 429 retry wait to start")
	}

	if err := worker.WriteBatch(ctx, []string{"run2-msg1"}); err != nil {
		t.Fatalf("WriteBatch run2 while 429 is waiting: %v", err)
	}
	if err := worker.WriteBatch(ctx, nil); err != nil {
		t.Fatalf("WriteBatch empty: %v", err)
	}
	if got := srv.messages(); len(got) != 0 {
		t.Fatalf("sent while 429 is waiting = %+v, want none", got)
	}

	close(releaseWait)

	var contents []string
	for range 3 {
		select {
		case msg := <-delivered:
			contents = append(contents, msg)
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for message delivery, got %v", contents)
		}
	}
	cancel()
	<-done

	want := []string{"run1-msg1", "run1-msg2", "run2-msg1"}
	if !slices.Equal(contents, want) {
		t.Fatalf("sent = %v, want %v", contents, want)
	}
	waitsMu.Lock()
	gotWaits := slices.Clone(waits)
	waitsMu.Unlock()
	if !slices.Equal(gotWaits, []time.Duration{2 * time.Second}) {
		t.Fatalf("waits = %v, want [2s]", gotWaits)
	}
}

func TestLogWorkerDropsQueuedMessagesOnCancelWithoutResendingAfterRestart(t *testing.T) {
	srv := &logServer{
		fails: []*dmFailResponse{{
			status:     http.StatusTooManyRequests,
			message:    "You are being rate limited.",
			retryAfter: "5",
		}},
	}
	srv.t = t
	httpSrv := testkit.NewServer(t, srv)
	client := clientFor(httpSrv.URL)
	store := testkit.NewFakeSetupRecords()
	record, err := app.NewSetupRecord("1", "1000", app.LocaleEnglish)
	if err != nil {
		t.Fatalf("NewSetupRecord: %v", err)
	}
	record.LogChannelID = "9900"
	if err := store.WriteSetup(t.Context(), record); err != nil {
		t.Fatalf("WriteSetup: %v", err)
	}

	waitStarted := make(chan struct{})
	wait := func(ctx context.Context, _ time.Duration) error {
		close(waitStarted)
		<-ctx.Done()
		return ctx.Err()
	}

	writer, err := discord.NewLogWriter(store, client, wait, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("NewLogWriter: %v", err)
	}
	worker, err := discord.NewLogWorker(writer, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("NewLogWorker: %v", err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		worker.Run(ctx)
	}()

	if err := worker.WriteBatch(ctx, []string{"waiting-1"}); err != nil {
		t.Fatalf("WriteBatch 1: %v", err)
	}
	select {
	case <-waitStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for 429 wait")
	}
	if err := worker.WriteBatch(ctx, []string{"waiting-2"}); err != nil {
		t.Fatalf("WriteBatch 2: %v", err)
	}

	cancel()
	<-done

	restartedWriter, err := discord.NewLogWriter(store, client, func(context.Context, time.Duration) error { return nil }, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("NewLogWriter restarted: %v", err)
	}
	restartedWorker, err := discord.NewLogWorker(restartedWriter, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("NewLogWorker restarted: %v", err)
	}
	rCtx, rCancel := context.WithCancel(t.Context())
	rDone := make(chan struct{})
	go func() {
		defer close(rDone)
		restartedWorker.Run(rCtx)
	}()
	rCancel()
	<-rDone

	if got := srv.messages(); len(got) != 0 {
		t.Fatalf("sent after restart = %+v, want none", got)
	}
}

func TestLogWorkerLogsWarnWhenBatchCannotReadSetupAndContinues(t *testing.T) {
	srv := &logServer{t: t}
	httpSrv := testkit.NewServer(t, srv)
	client := clientFor(httpSrv.URL)
	store := testkit.NewFakeSetupRecords()
	store.FailWith(errors.New("db unavailable"))

	logs := &notifyWriter{written: make(chan struct{}, 4)}
	logger := slog.New(slog.NewTextHandler(logs, nil))
	writer, err := discord.NewLogWriter(store, client, func(context.Context, time.Duration) error { return nil }, logger)
	if err != nil {
		t.Fatalf("NewLogWriter: %v", err)
	}
	worker, err := discord.NewLogWorker(writer, logger)
	if err != nil {
		t.Fatalf("NewLogWorker: %v", err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		worker.Run(ctx)
	}()

	if err := worker.WriteBatch(ctx, []string{"sensitive-entry"}); err != nil {
		t.Fatalf("WriteBatch: %v", err)
	}
	select {
	case <-logs.written:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for warn log")
	}
	cancel()
	<-done

	if !strings.Contains(logs.String(), "WARN") || strings.Contains(logs.String(), "sensitive-entry") {
		t.Fatalf("logs = %q, want WARN without entry text", logs.String())
	}
}
