package discord_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"

	"vacant/internal/adapters/discord"
	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

type workerQueue struct {
	mu      sync.Mutex
	entries []app.PendingDM
}

func (q *workerQueue) PendingDMs(context.Context) ([]app.PendingDM, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return slices.Clone(q.entries), nil
}

func (q *workerQueue) RemovePendingDM(_ context.Context, userID string, fingerprint domain.Fingerprint) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.entries = slices.DeleteFunc(q.entries, func(item app.PendingDM) bool {
		return item.UserID == userID && item.Fingerprint == fingerprint
	})
	return nil
}

func (q *workerQueue) SettlePendingDM(
	ctx context.Context, userID string, fingerprint domain.Fingerprint, _ app.DMOutcome,
) error {
	return q.RemovePendingDM(ctx, userID, fingerprint)
}

type workerSender struct {
	mu        sync.Mutex
	sent      []string
	failOnce  error
	delivered chan string
}

func (s *workerSender) SendDM(_ context.Context, userID, message string) error {
	s.mu.Lock()
	if s.failOnce != nil {
		err := s.failOnce
		s.failOnce = nil
		s.mu.Unlock()
		return err
	}
	s.sent = append(s.sent, userID+":"+message)
	ch := s.delivered
	s.mu.Unlock()
	if ch != nil {
		ch <- userID
	}
	return nil
}

func (s *workerSender) messages() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.sent)
}

func newWorkerHarness(t *testing.T, queue *workerQueue, sender *workerSender, wait discord.Wait) *discord.DMWorker {
	t.Helper()
	setup := setupStore(t, app.LocaleEnglish)
	clock := testkit.NewFakeClock(time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC))
	b := map[string]app.Messages{
		app.LocaleEnglish: {
			app.MessageDMJobAlert: "New job: {title}\n{link}",
		},
	}
	deliver, err := app.NewDeliverDMs(queue, setup, b, sender, clock, app.DMWait(wait), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("NewDeliverDMs: %v", err)
	}
	worker, err := discord.NewDMWorker(deliver, 5*time.Second, wait, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("NewDMWorker: %v", err)
	}
	return worker
}

func TestDMWorkerSendsPendingOnStartAndWakesOnNotify(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	queue := &workerQueue{
		entries: []app.PendingDM{
			{UserID: "u1", Fingerprint: "fp1", Title: "Restart Job", ThreadID: "101", CreatedAt: now},
		},
	}
	delivered := make(chan string, 4)
	sender := &workerSender{delivered: delivered}
	worker := newWorkerHarness(t, queue, sender, func(context.Context, time.Duration) error { return nil })

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		worker.Run(ctx)
	}()

	select {
	case got := <-delivered:
		if got != "u1" {
			t.Fatalf("first delivered user = %q, want u1", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for pending DM on startup")
	}

	queue.mu.Lock()
	queue.entries = append(queue.entries, app.PendingDM{
		UserID: "u2", Fingerprint: "fp2", Title: "New Job", ThreadID: "102", CreatedAt: now,
	})
	queue.mu.Unlock()
	worker.NotifyPendingDMs()

	select {
	case got := <-delivered:
		if got != "u2" {
			t.Fatalf("second delivered user = %q, want u2", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for woken DM")
	}

	cancel()
	<-done
	if len(sender.messages()) != 2 {
		t.Fatalf("sent = %v, want 2 messages", sender.messages())
	}
}

func TestDMWorkerRetriesAfterTransientErrorUsingWait(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	queue := &workerQueue{
		entries: []app.PendingDM{
			{UserID: "u1", Fingerprint: "fp1", Title: "Retry Job", ThreadID: "101", CreatedAt: now},
		},
	}
	delivered := make(chan string, 2)
	sender := &workerSender{
		failOnce:  errors.New("transient 500"),
		delivered: delivered,
	}
	waitStarted := make(chan time.Duration, 2)
	worker := newWorkerHarness(t, queue, sender, func(_ context.Context, d time.Duration) error {
		waitStarted <- d
		return nil
	})

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		worker.Run(ctx)
	}()

	select {
	case d := <-waitStarted:
		if d != 5*time.Second {
			t.Fatalf("retry wait = %s, want 5s", d)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for retry backoff")
	}
	select {
	case got := <-delivered:
		if got != "u1" {
			t.Fatalf("delivered = %q, want u1", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for retry delivery")
	}

	cancel()
	<-done
}
