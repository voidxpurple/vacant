package discord_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	disgodiscord "github.com/disgoorg/disgo/discord"

	"vacant/internal/adapters/discord"
	"vacant/internal/app"
	"vacant/internal/testkit"
)

type logMessageCall struct {
	channelID string
	content   string
	flags     disgodiscord.MessageFlags
	allowed   map[string]any
}

type logServer struct {
	t     *testing.T
	mu    sync.Mutex
	sent  []logMessageCall
	fails []*dmFailResponse
}

func (s *logServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodPost || !strings.HasPrefix(r.URL.Path, "/channels/") || !strings.HasSuffix(r.URL.Path, "/messages") {
		w.WriteHeader(http.StatusNotFound)
		if err := json.NewEncoder(w).Encode(map[string]any{"message": "not found", "code": 0}); err != nil {
			s.t.Errorf("encode 404: %v", err)
		}
		return
	}
	channelID := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/channels/"), "/messages")
	var body struct {
		Content         string                    `json:"content"`
		Flags           disgodiscord.MessageFlags `json:"flags"`
		AllowedMentions map[string]any            `json:"allowed_mentions"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		s.t.Errorf("decode create message body: %v", err)
	}
	if len(s.fails) > 0 {
		fail := s.fails[0]
		s.fails = s.fails[1:]
		if fail.retryAfter != "" {
			w.Header().Set("Retry-After", fail.retryAfter)
		}
		payload := map[string]any{"message": fail.message, "code": fail.code}
		if fail.bodyRetry > 0 {
			payload["retry_after"] = fail.bodyRetry
		}
		w.WriteHeader(fail.status)
		if err := json.NewEncoder(w).Encode(payload); err != nil {
			s.t.Errorf("encode fail: %v", err)
		}
		return
	}
	s.sent = append(s.sent, logMessageCall{
		channelID: channelID,
		content:   body.Content,
		flags:     body.Flags,
		allowed:   body.AllowedMentions,
	})
	w.WriteHeader(http.StatusOK)
	if err := json.NewEncoder(w).Encode(map[string]any{
		"id":         "5001",
		"channel_id": channelID,
		"type":       0,
		"content":    body.Content,
		"timestamp":  "2026-12-22T12:00:00Z",
		"author":     map[string]any{"id": "2", "username": "vacant", "discriminator": "0"},
	}); err != nil {
		s.t.Errorf("encode message: %v", err)
	}
}

func (s *logServer) messages() []logMessageCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.sent)
}

type logWriterHarness struct {
	writer *discord.LogWriter
	waits  *[]time.Duration
	logs   *strings.Builder
}

func newLogWriterHarness(t *testing.T, server *logServer, logChannelID string) logWriterHarness {
	t.Helper()
	server.t = t
	srv := testkit.NewServer(t, server)
	client := clientFor(srv.URL)
	store := testkit.NewFakeSetupRecords()
	if logChannelID != "" {
		record, err := app.NewSetupRecord("1", "1000", app.LocaleEnglish)
		if err != nil {
			t.Fatalf("NewSetupRecord: %v", err)
		}
		record.LogChannelID = logChannelID
		if err := store.WriteSetup(t.Context(), record); err != nil {
			t.Fatalf("WriteSetup: %v", err)
		}
	}
	var waits []time.Duration
	wait := func(_ context.Context, d time.Duration) error {
		waits = append(waits, d)
		return nil
	}
	var logs strings.Builder
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	writer, err := discord.NewLogWriter(store, client, wait, logger)
	if err != nil {
		t.Fatalf("NewLogWriter: %v", err)
	}
	return logWriterHarness{writer: writer, waits: &waits, logs: &logs}
}

func TestLogWriterSendsSilentEntriesWithNoMentionsNoEmbedsAndNoNotifications(t *testing.T) {
	srv := &logServer{}
	h := newLogWriterHarness(t, srv, "9900")

	if err := h.writer.Write(t.Context(), "Job link: https://jobs.example/1\nCompany: @everyone **Acme**"); err != nil {
		t.Fatalf("Write: %v", err)
	}

	sent := srv.messages()
	if len(sent) != 1 {
		t.Fatalf("sent %d messages, want 1", len(sent))
	}
	msg := sent[0]
	if msg.channelID != "9900" {
		t.Fatalf("channelID = %q, want 9900", msg.channelID)
	}
	wantFlags := disgodiscord.MessageFlagSuppressEmbeds | disgodiscord.MessageFlagSuppressNotifications
	if msg.flags != wantFlags {
		t.Fatalf("flags = %d, want %d (SUPPRESS_EMBEDS | SUPPRESS_NOTIFICATIONS)", msg.flags, wantFlags)
	}
	for _, key := range []string{"parse", "roles", "users"} {
		if list, ok := msg.allowed[key].([]any); !ok || len(list) != 0 {
			t.Fatalf("allowed_mentions.%s = %v, want empty list", key, msg.allowed[key])
		}
	}
}

func TestLogWriterDoesNothingWhenNoLogChannelIsRecorded(t *testing.T) {
	srv := &logServer{}
	h := newLogWriterHarness(t, srv, "")

	if err := h.writer.Write(t.Context(), "Job link: https://jobs.example/1"); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := h.writer.WriteBatch(t.Context(), []string{"entry-1", "entry-2"}); err != nil {
		t.Fatalf("WriteBatch: %v", err)
	}
	if got := srv.messages(); len(got) != 0 {
		t.Fatalf("sent = %+v, want none when no log channel is recorded", got)
	}
}

func TestLogWriterRetriesOn429AfterRetryAfter(t *testing.T) {
	srv := &logServer{
		fails: []*dmFailResponse{{
			status:     http.StatusTooManyRequests,
			message:    "You are being rate limited.",
			retryAfter: "2",
		}},
	}
	h := newLogWriterHarness(t, srv, "9900")

	if err := h.writer.Write(t.Context(), "entry-1"); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if !slices.Equal(*h.waits, []time.Duration{2 * time.Second}) {
		t.Fatalf("waits = %v, want [2s]", *h.waits)
	}
	if got := srv.messages(); len(got) != 1 || got[0].content != "entry-1" {
		t.Fatalf("sent = %+v, want [entry-1]", got)
	}
}

func TestLogWriterDropsRemainingEntriesOn403Or404AndLogsWarnWithoutEntryText(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusNotFound} {
		srv := &logServer{
			fails: []*dmFailResponse{{
				status:  status,
				code:    50001,
				message: "Missing Access",
			}},
		}
		h := newLogWriterHarness(t, srv, "9900")

		if err := h.writer.WriteBatch(t.Context(), []string{"secret-entry-1", "secret-entry-2"}); err != nil {
			t.Fatalf("WriteBatch: %v", err)
		}
		if got := srv.messages(); len(got) != 0 {
			t.Fatalf("status %d: sent = %+v, want rest of batch dropped", status, got)
		}
		logText := h.logs.String()
		if !strings.Contains(logText, "WARN") || !strings.Contains(logText, "50001") {
			t.Fatalf("logs = %q, want WARN with error code 50001", logText)
		}
		if strings.Contains(logText, "secret-entry") {
			t.Fatalf("logs leaked entry text: %q", logText)
		}
	}
}

func TestLogWriterDropsOnlyTheFailedMessageOnOtherErrors(t *testing.T) {
	srv := &logServer{
		fails: []*dmFailResponse{{
			status:  http.StatusInternalServerError,
			code:    0,
			message: "Internal Server Error",
		}},
	}
	h := newLogWriterHarness(t, srv, "9900")

	if err := h.writer.WriteBatch(t.Context(), []string{"entry-1", "entry-2"}); err != nil {
		t.Fatalf("WriteBatch: %v", err)
	}
	got := srv.messages()
	if len(got) != 1 || got[0].content != "entry-2" {
		t.Fatalf("sent = %+v, want [entry-2]", got)
	}
	if !strings.Contains(h.logs.String(), "WARN") {
		t.Fatalf("logs = %q, want WARN", h.logs.String())
	}
}

func TestNewLogWriterValidatesArguments(t *testing.T) {
	if w, err := discord.NewLogWriter(nil, nil, nil, nil); err == nil || w != nil {
		t.Fatalf("NewLogWriter = %v, %v; want error", w, err)
	}
}
