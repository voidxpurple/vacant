package app_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

type sentDM struct {
	userID  string
	message string
}

type fakeDMSender struct {
	mu      sync.Mutex
	sent    []sentDM
	errFor  map[string]error
	errOnce map[string]error
	onSend  func(ctx context.Context, userID, message string) error
}

func newFakeDMSender() *fakeDMSender {
	return &fakeDMSender{
		errFor:  map[string]error{},
		errOnce: map[string]error{},
	}
}

func (s *fakeDMSender) SendJobDM(ctx context.Context, userID, message string) error {
	if s.onSend != nil {
		if err := s.onSend(ctx, userID, message); err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.errOnce[userID]; err != nil {
		delete(s.errOnce, userID)
		return err
	}
	if err := s.errFor[userID]; err != nil {
		return err
	}
	s.sent = append(s.sent, sentDM{userID: userID, message: message})
	return nil
}

func (s *fakeDMSender) messages() []sentDM {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.sent)
}

type fakePendingDMStore struct {
	mu        sync.Mutex
	entries   []app.PendingDM
	listErr   error
	removeErr error
	settled   []settledDM
}

type settledDM struct {
	userID  string
	outcome app.DMOutcome
}

func (q *fakePendingDMStore) SettlePendingDM(
	ctx context.Context, userID string, fingerprint domain.Fingerprint, outcome app.DMOutcome,
) error {
	if err := q.RemovePendingDM(ctx, userID, fingerprint); err != nil {
		return err
	}
	q.settled = append(q.settled, settledDM{userID: userID, outcome: outcome})
	return nil
}

func (q *fakePendingDMStore) PendingDMs(context.Context) ([]app.PendingDM, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.listErr != nil {
		return nil, q.listErr
	}
	return slices.Clone(q.entries), nil
}

func (q *fakePendingDMStore) RemovePendingDM(_ context.Context, userID string, fingerprint domain.Fingerprint) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.removeErr != nil {
		return q.removeErr
	}
	q.entries = slices.DeleteFunc(q.entries, func(item app.PendingDM) bool {
		return item.UserID == userID && item.Fingerprint == fingerprint
	})
	return nil
}

func (q *fakePendingDMStore) len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.entries)
}

type dmWaitRecorder struct {
	mu        sync.Mutex
	durations []time.Duration
	err       error
}

func (w *dmWaitRecorder) wait(_ context.Context, d time.Duration) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.durations = append(w.durations, d)
	return w.err
}

func (w *dmWaitRecorder) calls() []time.Duration {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.durations)
}

type dmHarness struct {
	queue   *fakePendingDMStore
	setup   *testkit.FakeSetupRecords
	sender  *fakeDMSender
	clock   *testkit.FakeClock
	waits   *dmWaitRecorder
	logs    *bytes.Buffer
	useCase *app.DeliverDMs
}

func dmBundles() map[string]app.Messages {
	english := englishMessages()
	english[app.MessageDMJobAlert] = "New job matching your filters: **{title}**\n{filters}{link}"
	english[app.NotifyLocationKey(app.NotifyLocationBrazil)] = "Brazil"
	english[app.NotifyLocationKey(app.NotifyLocationInternational)] = "International"
	portuguese := maps.Clone(english)
	portuguese[app.MessageDMJobAlert] = "Nova vaga para os seus filtros: **{title}**\n{filters}{link}"
	portuguese[app.MessageLevel] = "Senioridade"
	portuguese[app.MessagePostUnknown] = "Sem dado"
	portuguese[app.RoleKey(app.RoleKindLevel, string(domain.LevelSenior))] = "PT-senior"
	return map[string]app.Messages{app.LocaleEnglish: english, app.LocalePortuguese: portuguese}
}

func newDMHarness(t *testing.T, opts ...app.DeliverDMsOption) dmHarness {
	t.Helper()
	queue := &fakePendingDMStore{}
	setup := testkit.NewFakeSetupRecords()
	record, err := app.NewSetupRecord("900", "1000", app.LocaleEnglish)
	if err != nil {
		t.Fatalf("NewSetupRecord: %v", err)
	}
	if err := setup.WriteSetup(t.Context(), record); err != nil {
		t.Fatalf("WriteSetup: %v", err)
	}
	sender := newFakeDMSender()
	clock := testkit.NewFakeClock(time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC))
	waits := &dmWaitRecorder{}
	logs := &bytes.Buffer{}
	logger := slog.New(slog.NewTextHandler(logs, nil))
	useCase, err := app.NewDeliverDMs(queue, setup, dmBundles(), sender, clock, waits.wait, logger, opts...)
	if err != nil {
		t.Fatalf("NewDeliverDMs: %v", err)
	}
	return dmHarness{
		queue:   queue,
		setup:   setup,
		sender:  sender,
		clock:   clock,
		waits:   waits,
		logs:    logs,
		useCase: useCase,
	}
}

func TestDeliverDMsSendsTitleAndPostLinkAndRemovesDeliveredEntries(t *testing.T) {
	h := newDMHarness(t)
	now := h.clock.Now()
	h.queue.entries = []app.PendingDM{
		{UserID: "user-1", Fingerprint: "fp-1", Title: "Senior Go Engineer", ThreadID: "4242", CreatedAt: now},
		{UserID: "user-2", Fingerprint: "fp-1", Title: "Senior Go Engineer", ThreadID: "4242", CreatedAt: now},
	}

	if err := h.useCase.DeliverPending(t.Context()); err != nil {
		t.Fatalf("DeliverPending: %v", err)
	}

	sent := h.sender.messages()
	if len(sent) != 2 {
		t.Fatalf("sent = %+v, want 2 DMs", sent)
	}
	wantLink := "https://" + "discord.com/channels/900/4242"
	if got := app.ForumPostLink("900", "4242"); got != wantLink {
		t.Fatalf("ForumPostLink = %q, want %q", got, wantLink)
	}
	for _, msg := range sent {
		if !strings.Contains(msg.message, "Senior Go Engineer") || !strings.Contains(msg.message, wantLink) {
			t.Fatalf("DM to %s = %q, want title and %s", msg.userID, msg.message, wantLink)
		}
	}
	if h.queue.len() != 0 {
		t.Fatalf("queue still has %d entries, want 0", h.queue.len())
	}
}

func TestDeliverDMsRemovesBlockedMemberWithoutUserIDInLogsAndContinuesOthers(t *testing.T) {
	h := newDMHarness(t)
	now := h.clock.Now()
	blockedUser := "999888777"
	h.queue.entries = []app.PendingDM{
		{UserID: blockedUser, Fingerprint: "fp-1", Title: "Backend Go", ThreadID: "4242", CreatedAt: now},
		{UserID: "user-2", Fingerprint: "fp-1", Title: "Backend Go", ThreadID: "4242", CreatedAt: now},
	}
	h.sender.errFor[blockedUser] = app.ErrDMBlocked

	if err := h.useCase.DeliverPending(t.Context()); err != nil {
		t.Fatalf("DeliverPending: %v", err)
	}

	sent := h.sender.messages()
	if len(sent) != 1 || sent[0].userID != "user-2" {
		t.Fatalf("sent = %+v, want only user-2", sent)
	}
	if h.queue.len() != 0 {
		t.Fatalf("queue still has %d entries, want blocked entry removed", h.queue.len())
	}
	logOutput := h.logs.String()
	if !strings.Contains(logOutput, "level=WARN") {
		t.Fatalf("logs = %q, want a WARN log for blocked DM", logOutput)
	}
	if strings.Contains(logOutput, blockedUser) {
		t.Fatalf("logs leaked user id %q: %s", blockedUser, logOutput)
	}
}

func TestDeliverDMsSettlesOnlyDeliveredAndBlockedEntries(t *testing.T) {
	h := newDMHarness(t)
	now := h.clock.Now()
	h.queue.entries = []app.PendingDM{
		{UserID: "expired", Fingerprint: "fp-1", Title: "Go", ThreadID: "1", CreatedAt: now.Add(-app.PendingDMRetention)},
		{UserID: "open", Fingerprint: "fp-1", Title: "Go", ThreadID: "1", CreatedAt: now},
		{UserID: "blocked", Fingerprint: "fp-1", Title: "Go", ThreadID: "1", CreatedAt: now},
		{UserID: "failing", Fingerprint: "fp-1", Title: "Go", ThreadID: "1", CreatedAt: now},
		{UserID: "limited", Fingerprint: "fp-1", Title: "Go", ThreadID: "1", CreatedAt: now},
	}
	h.sender.errFor["blocked"] = app.ErrDMBlocked
	h.sender.errFor["failing"] = errors.New("discord 500")
	h.sender.errFor["limited"] = &app.RateLimitError{RetryAfter: time.Second}

	if err := h.useCase.DeliverPending(t.Context()); !errors.Is(err, app.ErrDMRateLimited) {
		t.Fatalf("DeliverPending = %v, want ErrDMRateLimited", err)
	}

	want := []settledDM{{"open", app.DMDelivered}, {"blocked", app.DMRefused}}
	if !slices.Equal(h.queue.settled, want) {
		t.Fatalf("settled = %v, want %v", h.queue.settled, want)
	}
	if h.queue.len() != 2 {
		t.Fatalf("queue = %d entries, want the failing and the limited one kept", h.queue.len())
	}
}

func TestDeliverDMsReportsAnEntryThatCannotBeSettled(t *testing.T) {
	h := newDMHarness(t)
	h.queue.entries = []app.PendingDM{
		{UserID: "open", Fingerprint: "fp-1", Title: "Go", ThreadID: "1", CreatedAt: h.clock.Now()},
		{UserID: "blocked", Fingerprint: "fp-1", Title: "Go", ThreadID: "1", CreatedAt: h.clock.Now()},
	}
	h.sender.errFor["blocked"] = app.ErrDMBlocked
	h.queue.removeErr = errBoom

	if err := h.useCase.DeliverPending(t.Context()); !errors.Is(err, errBoom) {
		t.Fatalf("DeliverPending = %v, want the store error", err)
	}
	if len(h.queue.settled) != 0 || h.queue.len() != 2 {
		t.Fatalf("settled = %v, queue = %d; want nothing settled", h.queue.settled, h.queue.len())
	}
}

func TestDeliverDMsWaitsAndKeepsQueuedOnRateLimit(t *testing.T) {
	h := newDMHarness(t)
	now := h.clock.Now()
	h.queue.entries = []app.PendingDM{
		{UserID: "user-1", Fingerprint: "fp-1", Title: "Backend Go", ThreadID: "4242", CreatedAt: now},
		{UserID: "user-2", Fingerprint: "fp-1", Title: "Backend Go", ThreadID: "4242", CreatedAt: now},
	}
	h.sender.errOnce["user-1"] = &app.RateLimitError{
		RetryAfter: 5 * time.Second,
		Err:        errors.New("429 too many requests"),
	}

	err := h.useCase.DeliverPending(t.Context())
	if !errors.Is(err, app.ErrDMRateLimited) {
		t.Fatalf("DeliverPending = %v, want ErrDMRateLimited", err)
	}
	if got := h.waits.calls(); !slices.Equal(got, []time.Duration{5 * time.Second}) {
		t.Fatalf("waits = %v, want [5s]", got)
	}
	if h.queue.len() != 2 {
		t.Fatalf("queue len = %d, want 2 entries kept queued", h.queue.len())
	}
	if strings.Contains(h.logs.String(), "user-1") {
		t.Fatalf("logs leaked user id: %s", h.logs.String())
	}

	if err := h.useCase.DeliverPending(t.Context()); err != nil {
		t.Fatalf("second DeliverPending: %v", err)
	}
	if len(h.sender.messages()) != 2 || h.queue.len() != 0 {
		t.Fatalf("after retry: sent = %d, queue = %d; want 2 sent and 0 queued",
			len(h.sender.messages()), h.queue.len())
	}
}

func TestDeliverDMsKeepsQueuedOnTransientErrorAndRetriesLater(t *testing.T) {
	h := newDMHarness(t)
	now := h.clock.Now()
	h.queue.entries = []app.PendingDM{
		{UserID: "user-1", Fingerprint: "fp-1", Title: "Backend Go", ThreadID: "4242", CreatedAt: now},
	}
	h.sender.errOnce["user-1"] = fmt.Errorf("discord 500: %w", errors.New("upstream"))

	err := h.useCase.DeliverPending(t.Context())
	if err == nil {
		t.Fatal("expected error on transient failure")
	}
	if h.queue.len() != 1 || len(h.sender.messages()) != 0 {
		t.Fatalf("queue = %d, sent = %d; want entry kept queued and not sent", h.queue.len(), len(h.sender.messages()))
	}
	if strings.Contains(h.logs.String(), "user-1") {
		t.Fatalf("logs leaked user id: %s", h.logs.String())
	}

	if err := h.useCase.DeliverPending(t.Context()); err != nil {
		t.Fatalf("retry DeliverPending: %v", err)
	}
	if h.queue.len() != 0 || len(h.sender.messages()) != 1 {
		t.Fatalf("queue = %d, sent = %d; want 0 queued and 1 sent", h.queue.len(), len(h.sender.messages()))
	}
}

func TestDeliverDMsNeverSendsDeliveryUnsentForTwentyFourHours(t *testing.T) {
	h := newDMHarness(t)
	expiredAt := h.clock.Now().Add(-app.PendingDMRetention)
	freshAt := h.clock.Now().Add(-23 * time.Hour)
	h.queue.entries = []app.PendingDM{
		{UserID: "user-expired", Fingerprint: "fp-old", Title: "Old Job", ThreadID: "111", CreatedAt: expiredAt},
		{UserID: "user-fresh", Fingerprint: "fp-new", Title: "New Job", ThreadID: "222", CreatedAt: freshAt},
	}

	if err := h.useCase.DeliverPending(t.Context()); err != nil {
		t.Fatalf("DeliverPending: %v", err)
	}

	sent := h.sender.messages()
	if len(sent) != 1 || sent[0].userID != "user-fresh" {
		t.Fatalf("sent = %+v, want only user-fresh", sent)
	}
	if h.queue.len() != 0 {
		t.Fatalf("queue = %d, want expired and sent entries removed", h.queue.len())
	}
}

func TestDeliverDMsUsesConfiguredLocaleAndDoesNothingBeforeSetup(t *testing.T) {
	queue := &fakePendingDMStore{
		entries: []app.PendingDM{
			{UserID: "user-1", Fingerprint: "fp-1", Title: "Dev Go", ThreadID: "4242"},
		},
	}
	setup := testkit.NewFakeSetupRecords()
	sender := newFakeDMSender()
	clock := testkit.NewFakeClock(time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC))
	waits := &dmWaitRecorder{}
	useCase, err := app.NewDeliverDMs(queue, setup, dmBundles(), sender, clock, waits.wait, nil)
	if err != nil {
		t.Fatalf("NewDeliverDMs: %v", err)
	}

	if err := useCase.DeliverPending(t.Context()); err != nil {
		t.Fatalf("DeliverPending before setup: %v", err)
	}
	if len(sender.messages()) != 0 {
		t.Fatalf("sent %+v before setup, want none", sender.messages())
	}

	record, err := app.NewSetupRecord("900", "1000", app.LocalePortuguese)
	if err != nil {
		t.Fatalf("NewSetupRecord: %v", err)
	}
	if err := setup.WriteSetup(t.Context(), record); err != nil {
		t.Fatalf("WriteSetup: %v", err)
	}

	if err := useCase.DeliverPending(t.Context()); err != nil {
		t.Fatalf("DeliverPending in pt-BR: %v", err)
	}
	sent := sender.messages()
	if len(sent) != 1 || !strings.Contains(sent[0].message, "Nova vaga") {
		t.Fatalf("sent = %+v, want Portuguese DM alert", sent)
	}
}

func TestDeliverDMsPacesBetweenConsecutiveSends(t *testing.T) {
	h := newDMHarness(t, app.WithDMPace(25*time.Millisecond))
	now := h.clock.Now()
	h.queue.entries = []app.PendingDM{
		{UserID: "user-1", Fingerprint: "fp-1", Title: "Job 1", ThreadID: "4242", CreatedAt: now},
		{UserID: "user-2", Fingerprint: "fp-1", Title: "Job 1", ThreadID: "4242", CreatedAt: now},
	}

	if err := h.useCase.DeliverPending(t.Context()); err != nil {
		t.Fatalf("DeliverPending: %v", err)
	}
	if got := h.waits.calls(); !slices.Equal(got, []time.Duration{25 * time.Millisecond}) {
		t.Fatalf("waits = %v, want [25ms]", got)
	}
}

func TestDeliverDMsReportsOnceAPassThatSentAtLeastOne(t *testing.T) {
	passes := 0
	h := newDMHarness(t, app.WithOnDelivered(func() { passes++ }))
	now := h.clock.Now()
	h.queue.entries = []app.PendingDM{
		{UserID: "blocked", Fingerprint: "fp-1", Title: "Go", ThreadID: "1", CreatedAt: now},
	}
	h.sender.errFor["blocked"] = app.ErrDMBlocked

	if err := h.useCase.DeliverPending(t.Context()); err != nil || passes != 0 {
		t.Fatalf("nothing sent: err = %v, reports = %d; want none", err, passes)
	}
	h.queue.entries = []app.PendingDM{
		{UserID: "user-1", Fingerprint: "fp-1", Title: "Go", ThreadID: "1", CreatedAt: now},
		{UserID: "user-2", Fingerprint: "fp-1", Title: "Go", ThreadID: "1", CreatedAt: now},
	}

	if err := h.useCase.DeliverPending(t.Context()); err != nil || passes != 1 {
		t.Fatalf("two sent: err = %v, reports = %d; want one", err, passes)
	}
}

func TestDeliverDMsSendsFewerMissingFieldsFirstThenQueueOrder(t *testing.T) {
	h := newDMHarness(t)
	now := h.clock.Now()
	h.queue.entries = []app.PendingDM{
		{UserID: "user-1", Fingerprint: "fp-4", Title: "Four Missing", ThreadID: "4", CreatedAt: now, MissingFields: 4},
		{UserID: "user-1", Fingerprint: "fp-1a", Title: "One Missing First", ThreadID: "1a", CreatedAt: now, MissingFields: 1},
		{UserID: "user-1", Fingerprint: "fp-0", Title: "Complete", ThreadID: "0", CreatedAt: now, MissingFields: 0},
		{UserID: "user-1", Fingerprint: "fp-1b", Title: "One Missing Second", ThreadID: "1b", CreatedAt: now, MissingFields: 1},
	}

	if err := h.useCase.DeliverPending(t.Context()); err != nil {
		t.Fatalf("DeliverPending: %v", err)
	}

	sent := h.sender.messages()
	if len(sent) != 4 {
		t.Fatalf("sent = %d, want 4", len(sent))
	}
	wantTitles := []string{"Complete", "One Missing First", "One Missing Second", "Four Missing"}
	for i, want := range wantTitles {
		if !strings.Contains(sent[i].message, want) {
			t.Fatalf("sent[%d] = %q, want %q", i, sent[i].message, want)
		}
	}
}
