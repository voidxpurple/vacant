package discord_test

import (
	"encoding/json"
	"errors"
	"fmt"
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

type dmServer struct {
	t           *testing.T
	mu          sync.Mutex
	openCalls   []string
	sent        []dmMessageCall
	failOpen    *dmFailResponse
	failMessage *dmFailResponse
}

type dmMessageCall struct {
	channelID  string
	content    string
	components []dmComponent
	flags      disgodiscord.MessageFlags
	allowed    map[string]any
}

type dmComponent struct {
	Type       disgodiscord.ComponentType `json:"type"`
	Content    string                     `json:"content"`
	Components []dmComponent              `json:"components"`
}

func (c dmMessageCall) containerText(t *testing.T) string {
	t.Helper()
	if c.content != "" || len(c.components) != 1 || c.components[0].Type != disgodiscord.ComponentTypeContainer {
		t.Fatalf("message = %+v, want all its text in one container", c)
	}
	inner := c.components[0].Components
	if len(inner) != 1 || inner[0].Type != disgodiscord.ComponentTypeTextDisplay {
		t.Fatalf("container = %+v, want one text display", inner)
	}
	return inner[0].Content
}

type dmFailResponse struct {
	status     int
	code       int
	message    string
	retryAfter string
	bodyRetry  float64
	once       bool
}

func (s *dmServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/users/@me/channels":
		var body struct {
			RecipientID string `json:"recipient_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			s.t.Errorf("decode create DM body: %v", err)
		}
		s.openCalls = append(s.openCalls, body.RecipientID)
		if s.writeFail(w, &s.failOpen) {
			return
		}
		chID := "900" + body.RecipientID
		s.writeJSON(w, http.StatusOK, map[string]any{
			"id":   chID,
			"type": 1,
		})
	case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/channels/") && strings.HasSuffix(r.URL.Path, "/messages"):
		channelID := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/channels/"), "/messages")
		var body struct {
			Content         string                    `json:"content"`
			Components      []dmComponent             `json:"components"`
			Flags           disgodiscord.MessageFlags `json:"flags"`
			AllowedMentions map[string]any            `json:"allowed_mentions"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			s.t.Errorf("decode create message body: %v", err)
		}
		if s.writeFail(w, &s.failMessage) {
			return
		}
		s.sent = append(s.sent, dmMessageCall{
			channelID:  channelID,
			content:    body.Content,
			components: body.Components,
			flags:      body.Flags,
			allowed:    body.AllowedMentions,
		})
		s.writeJSON(w, http.StatusOK, map[string]any{
			"id":         "5001",
			"channel_id": channelID,
			"type":       0,
			"content":    body.Content,
			"timestamp":  "2026-12-22T12:00:00Z",
			"author":     map[string]any{"id": "2", "username": "vacant", "discriminator": "0"},
		})
	default:
		s.writeJSON(w, http.StatusNotFound, map[string]any{"message": "not found", "code": 0})
	}
}

func (s *dmServer) writeFail(w http.ResponseWriter, target **dmFailResponse) bool {
	fail := *target
	if fail == nil {
		return false
	}
	if fail.once {
		*target = nil
	}
	if fail.retryAfter != "" {
		w.Header().Set("Retry-After", fail.retryAfter)
	}
	payload := map[string]any{"message": fail.message, "code": fail.code}
	if fail.bodyRetry > 0 {
		payload["retry_after"] = fail.bodyRetry
	}
	s.writeJSON(w, fail.status, payload)
	return true
}

func (s *dmServer) writeJSON(w http.ResponseWriter, status int, value any) {
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		s.t.Errorf("encode dm response: %v", err)
	}
}

func (s *dmServer) opened() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.openCalls)
}

func (s *dmServer) messages() []dmMessageCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.sent)
}

func newDMClientHarness(t *testing.T, server *dmServer) *discord.DMClient {
	t.Helper()
	server.t = t
	srv := testkit.NewServer(t, server)
	client := clientFor(srv.URL)
	dm, err := discord.NewDMClient(client, client)
	if err != nil {
		t.Fatalf("NewDMClient: %v", err)
	}
	return dm
}

func TestDMClientOpensDMChannelOncePerMemberInSession(t *testing.T) {
	srv := &dmServer{}
	dm := newDMClientHarness(t, srv)

	if err := dm.SendDM(t.Context(), "12345", "First job"); err != nil {
		t.Fatalf("first SendDM: %v", err)
	}
	if err := dm.SendDM(t.Context(), "12345", "Second job"); err != nil {
		t.Fatalf("second SendDM: %v", err)
	}

	if opened := srv.opened(); !slices.Equal(opened, []string{"12345"}) {
		t.Fatalf("opened = %v, want [12345] once", opened)
	}
	sent := srv.messages()
	if len(sent) != 2 || sent[0].content != "First job" || sent[1].content != "Second job" {
		t.Fatalf("sent = %+v, want two DMs", sent)
	}
	if sent[0].flags != disgodiscord.MessageFlagSuppressEmbeds {
		t.Fatalf("flags = %v, want SuppressEmbeds", sent[0].flags)
	}
}

func TestDMClientSendsEachJobDMInItsOwnContainer(t *testing.T) {
	srv := &dmServer{}
	dm := newDMClientHarness(t, srv)
	texts := []string{"Forum job\n" + app.ForumPostLink("1", "777"), "Listed job\n[lever](https://jobs.example/1)"}

	for _, text := range texts {
		if err := dm.SendJobDM(t.Context(), "12345", text); err != nil {
			t.Fatalf("SendJobDM: %v", err)
		}
	}

	sent := srv.messages()
	if len(sent) != len(texts) {
		t.Fatalf("sent = %+v, want %d DMs", sent, len(texts))
	}
	for i, message := range sent {
		if got := message.containerText(t); got != texts[i] {
			t.Errorf("container text = %q, want %q", got, texts[i])
		}
		if want := disgodiscord.MessageFlagIsComponentsV2 | disgodiscord.MessageFlagSuppressEmbeds; message.flags != want {
			t.Errorf("flags = %v, want %v", message.flags, want)
		}
		if parse, ok := message.allowed["parse"].([]any); !ok || len(parse) != 0 {
			t.Errorf("allowed mentions = %v, want none", message.allowed)
		}
	}
}

func TestDMClientMapsABlockedJobDMToErrDMBlocked(t *testing.T) {
	dm := newDMClientHarness(t, &dmServer{
		failMessage: &dmFailResponse{status: http.StatusForbidden, code: 50007, message: "Cannot send messages to this user"},
	})

	if err := dm.SendJobDM(t.Context(), "12345", "Job alert"); !errors.Is(err, app.ErrDMBlocked) {
		t.Fatalf("SendJobDM = %v, want ErrDMBlocked", err)
	}
}

func TestDMClientMapsBlockedDMsToErrDMBlockedWithoutLeakingUserID(t *testing.T) {
	srv := &dmServer{
		failMessage: &dmFailResponse{
			status:  http.StatusForbidden,
			code:    50007,
			message: "Cannot send messages to this user",
		},
	}
	dm := newDMClientHarness(t, srv)

	err := dm.SendDM(t.Context(), "777888999", "Job alert")
	if !errors.Is(err, app.ErrDMBlocked) {
		t.Fatalf("SendDM = %v, want ErrDMBlocked", err)
	}
	if text := fmt.Sprint(err); strings.Contains(text, "777888999") {
		t.Fatalf("error leaked user id: %s", text)
	}
}

func TestDMClientMapsRateLimitAndRetryAfterHeaderAndBody(t *testing.T) {
	t.Run("header", func(t *testing.T) {
		srv := &dmServer{
			failMessage: &dmFailResponse{
				status:     http.StatusTooManyRequests,
				message:    "You are being rate limited.",
				retryAfter: "4",
			},
		}
		dm := newDMClientHarness(t, srv)

		err := dm.SendDM(t.Context(), "123", "Job alert")
		var rl *app.RateLimitError
		if !errors.As(err, &rl) || !errors.Is(err, app.ErrDMRateLimited) {
			t.Fatalf("SendDM = %v, want RateLimitError", err)
		}
		if rl.RetryAfter != 4*time.Second {
			t.Fatalf("RetryAfter = %s, want 4s", rl.RetryAfter)
		}
		if text := fmt.Sprint(err); strings.Contains(text, "123") {
			t.Fatalf("error leaked user id: %s", text)
		}
	})

	t.Run("body fallback", func(t *testing.T) {
		srv := &dmServer{
			failOpen: &dmFailResponse{
				status:    http.StatusTooManyRequests,
				message:   "You are being rate limited.",
				bodyRetry: 2.5,
			},
		}
		dm := newDMClientHarness(t, srv)

		err := dm.SendDM(t.Context(), "123", "Job alert")
		var rl *app.RateLimitError
		if !errors.As(err, &rl) {
			t.Fatalf("SendDM = %v, want RateLimitError", err)
		}
		if rl.RetryAfter != 2500*time.Millisecond {
			t.Fatalf("RetryAfter = %s, want 2.5s", rl.RetryAfter)
		}
	})

	t.Run("code 40003", func(t *testing.T) {
		srv := &dmServer{
			failOpen: &dmFailResponse{
				status:  http.StatusTooManyRequests,
				code:    40003,
				message: "You are opening direct messages too fast",
			},
		}
		dm := newDMClientHarness(t, srv)

		err := dm.SendDM(t.Context(), "123", "Job alert")
		if !errors.Is(err, app.ErrDMRateLimited) {
			t.Fatalf("SendDM = %v, want ErrDMRateLimited", err)
		}
	})
}

func TestDMClientEvictsUnknownChannelAndReopens(t *testing.T) {
	srv := &dmServer{}
	dm := newDMClientHarness(t, srv)

	if err := dm.SendDM(t.Context(), "12345", "First"); err != nil {
		t.Fatalf("first SendDM: %v", err)
	}
	srv.mu.Lock()
	srv.failMessage = &dmFailResponse{
		status:  http.StatusNotFound,
		code:    10003,
		message: "Unknown Channel",
		once:    true,
	}
	srv.mu.Unlock()

	if err := dm.SendDM(t.Context(), "12345", "Second"); err == nil {
		t.Fatal("expected error on Unknown Channel")
	}
	if err := dm.SendDM(t.Context(), "12345", "Retry"); err != nil {
		t.Fatalf("retry SendDM: %v", err)
	}
	if opened := srv.opened(); len(opened) != 2 {
		t.Fatalf("opened = %v, want channel reopened after 10003", opened)
	}
}
