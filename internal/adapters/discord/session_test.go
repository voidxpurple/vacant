package discord_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/disgoorg/disgo/gateway"

	"vacant/internal/adapters/config"
	"vacant/internal/adapters/discord"
)

const canary = "s3cr3t-discord-token"

var errBoom = errors.New("boom")

type fakeGateway struct {
	gateway.Gateway
	status    gateway.Status
	openErr   error
	opened    int
	closed    int
	closeCtx  context.Context
	openedCtx context.Context
}

func (g *fakeGateway) Open(ctx context.Context) error {
	g.opened++
	g.openedCtx = ctx
	if g.openErr != nil {
		g.status = gateway.StatusDisconnected
		return g.openErr
	}
	g.status = gateway.StatusReady
	return nil
}

func (g *fakeGateway) Close(ctx context.Context) {
	g.closed++
	g.closeCtx = ctx
	g.status = gateway.StatusDisconnected
}

func (g *fakeGateway) Status() gateway.Status { return g.status }

type harness struct {
	session *discord.Session
	fake    *fakeGateway
	logs    *bytes.Buffer
	token   string
	handler gateway.EventHandlerFunc
	options int
}

func newHarness(t *testing.T, fake *fakeGateway) *harness {
	t.Helper()
	h := &harness{fake: fake, logs: &bytes.Buffer{}}
	create := func(token string, handler gateway.EventHandlerFunc, _ gateway.CloseHandlerFunc, opts ...gateway.ConfigOpt) gateway.Gateway {
		h.token = token
		h.handler = handler
		h.options = len(opts)
		return fake
	}
	logger := slog.New(slog.NewTextHandler(h.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	h.session = discord.NewSession(config.NewSecret(canary), logger, create)
	return h
}

func TestSessionConnectsAndTheProbeReportsUp(t *testing.T) {
	h := newHarness(t, &fakeGateway{})
	if err := h.session.Connect(t.Context()); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	if h.fake.opened != 1 {
		t.Fatalf("Open called %d times, want 1", h.fake.opened)
	}
	if err := h.session.Check(t.Context()); err != nil {
		t.Fatalf("probe reports down after Connect: %v", err)
	}
	if h.session.Name() != "discord" {
		t.Fatalf("Name = %q, want discord", h.session.Name())
	}
}

func TestSessionGivesTheGatewayTheTokenAndAnEventHandler(t *testing.T) {
	h := newHarness(t, &fakeGateway{})
	if h.token != canary {
		t.Fatal("the gateway did not receive the configured credential")
	}
	if h.handler == nil {
		t.Fatal("the gateway got no event handler")
	}
	if h.options == 0 {
		t.Fatal("the gateway got no options")
	}
}

func TestSessionPassesTheContextToOpen(t *testing.T) {
	h := newHarness(t, &fakeGateway{})
	type key struct{}
	ctx := context.WithValue(t.Context(), key{}, "caller")
	if err := h.session.Connect(ctx); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	if h.fake.openedCtx.Value(key{}) != "caller" {
		t.Fatal("Open did not receive a context of the Connect caller")
	}
}

func TestProbeIsDownUntilTheGatewayIsReady(t *testing.T) {
	notReady := []gateway.Status{
		gateway.StatusUnconnected,
		gateway.StatusConnecting,
		gateway.StatusWaitingForHello,
		gateway.StatusIdentifying,
		gateway.StatusResuming,
		gateway.StatusWaitingForReady,
		gateway.StatusDisconnected,
	}
	for _, status := range notReady {
		t.Run(status.String(), func(t *testing.T) {
			h := newHarness(t, &fakeGateway{status: status})
			err := h.session.Check(t.Context())
			if !errors.Is(err, discord.ErrNotReady) {
				t.Fatalf("Check error = %v, want ErrNotReady", err)
			}
			if !strings.Contains(fmt.Sprint(err), status.String()) {
				t.Fatalf("error %q does not name the status %s", err, status)
			}
		})
	}
}

func TestProbeFollowsADroppedConnectionAndTheReconnect(t *testing.T) {
	h := newHarness(t, &fakeGateway{})
	if err := h.session.Connect(t.Context()); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	steps := []struct {
		status gateway.Status
		up     bool
	}{
		{gateway.StatusReady, true},
		{gateway.StatusDisconnected, false},
		{gateway.StatusConnecting, false},
		{gateway.StatusResuming, false},
		{gateway.StatusReady, true},
	}
	for _, step := range steps {
		h.fake.status = step.status
		err := h.session.Check(t.Context())
		if step.up && err != nil {
			t.Fatalf("status %s: probe reports down: %v", step.status, err)
		}
		if !step.up && !errors.Is(err, discord.ErrNotReady) {
			t.Fatalf("status %s: probe error = %v, want ErrNotReady", step.status, err)
		}
	}
}

func TestConnectFailureKeepsTheCauseAndHidesTheToken(t *testing.T) {
	leak := fmt.Errorf("dial wss://gateway.example/?token=%s: %w", canary, errBoom)
	h := newHarness(t, &fakeGateway{openErr: leak})
	err := h.session.Connect(t.Context())
	if !errors.Is(err, errBoom) {
		t.Fatalf("Connect error = %v, want it to wrap errBoom", err)
	}
	message := fmt.Sprint(err)
	if strings.Contains(message, canary) {
		t.Fatalf("the error shows the token: %s", message)
	}
	if !strings.Contains(message, "[REDACTED]") {
		t.Fatalf("the error does not say it was redacted: %s", message)
	}
	if logs := h.logs.String(); strings.Contains(logs, canary) {
		t.Fatalf("the logs show the token:\n%s", logs)
	}
	if probe := h.session.Check(t.Context()); !errors.Is(probe, discord.ErrNotReady) {
		t.Fatalf("probe after a failed connect = %v, want ErrNotReady", probe)
	}
}

func TestConnectReportsACancelledContext(t *testing.T) {
	h := newHarness(t, &fakeGateway{openErr: context.Canceled})
	if err := h.session.Connect(t.Context()); !errors.Is(err, context.Canceled) {
		t.Fatalf("Connect error = %v, want context.Canceled", err)
	}
}

func TestCloseShutsTheGatewayDownAndTheProbeReportsDown(t *testing.T) {
	h := newHarness(t, &fakeGateway{})
	if err := h.session.Connect(t.Context()); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	h.session.Close(ctx)
	if h.fake.closed != 1 {
		t.Fatalf("gateway Close called %d times, want 1", h.fake.closed)
	}
	if h.fake.closeCtx != ctx {
		t.Fatal("Close did not pass its context, so a deadline cannot kill the connection")
	}
	if err := h.session.Check(t.Context()); !errors.Is(err, discord.ErrNotReady) {
		t.Fatalf("probe after Close = %v, want ErrNotReady", err)
	}
}

func TestCloseTwiceClosesTheGatewayOnce(t *testing.T) {
	h := newHarness(t, &fakeGateway{})
	h.session.Close(t.Context())
	h.session.Close(t.Context())
	if h.fake.closed != 1 {
		t.Fatalf("gateway Close called %d times, want 1", h.fake.closed)
	}
}

func TestSessionLogsReadyAndResumedWithoutSecrets(t *testing.T) {
	h := newHarness(t, &fakeGateway{})
	h.handler(h.fake, gateway.EventTypeReady, 1, gateway.EventReady{SessionID: "session-1", ResumeGatewayURL: "wss://resume.example"})
	h.handler(h.fake, gateway.EventTypeResumed, 2, gateway.EventResumed{})
	h.handler(h.fake, gateway.EventTypeGuildCreate, 3, nil)
	logs := h.logs.String()
	for _, want := range []string{"discord session ready", "discord session resumed"} {
		if !strings.Contains(logs, want) {
			t.Fatalf("logs lack %q:\n%s", want, logs)
		}
	}
	if strings.Contains(logs, "session-1") || strings.Contains(logs, "resume.example") {
		t.Fatalf("logs show session data:\n%s", logs)
	}
	if strings.Count(logs, "\n") != 2 {
		t.Fatalf("an unrelated event was logged:\n%s", logs)
	}
}

func TestSessionPassesEveryEventToItsEventHandler(t *testing.T) {
	type seen struct {
		eventType gateway.EventType
		data      gateway.EventData
	}
	var got []seen
	fake := &fakeGateway{}
	var handler gateway.EventHandlerFunc
	create := func(_ string, h gateway.EventHandlerFunc, _ gateway.CloseHandlerFunc, _ ...gateway.ConfigOpt) gateway.Gateway {
		handler = h
		return fake
	}
	discord.NewSession(config.NewSecret(canary), slog.New(slog.DiscardHandler), create,
		discord.WithEventHandler(func(eventType gateway.EventType, data gateway.EventData) {
			got = append(got, seen{eventType, data})
		}))

	handler(fake, gateway.EventTypeReady, 1, gateway.EventReady{})
	handler(fake, gateway.EventTypeInteractionCreate, 2, gateway.EventInteractionCreate{})

	if len(got) != 2 || got[0].eventType != gateway.EventTypeReady || got[1].eventType != gateway.EventTypeInteractionCreate {
		t.Fatalf("handler saw %v, want ready and the interaction", got)
	}
}

func TestSessionNeverPrintsTheToken(t *testing.T) {
	h := newHarness(t, &fakeGateway{})
	for _, format := range []string{"%v", "%+v", "%#v", "%s"} {
		if got := fmt.Sprintf(format, h.session); strings.Contains(got, canary) {
			t.Fatalf("%s of the session shows the token", format)
		}
	}
}

func TestSessionWithTheRealGatewayStartsDownAndNeedsNoNetwork(t *testing.T) {
	session := discord.NewSession(config.NewSecret(canary), slog.New(slog.DiscardHandler), gateway.New)
	if err := session.Check(t.Context()); !errors.Is(err, discord.ErrNotReady) {
		t.Fatalf("a session that never connected reports %v, want ErrNotReady", err)
	}
	session.Close(t.Context())
}
