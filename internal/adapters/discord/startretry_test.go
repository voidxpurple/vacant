package discord_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/disgoorg/disgo/gateway"
	"github.com/gorilla/websocket"

	"vacant/internal/adapters/discord"
	"vacant/internal/app"
	"vacant/internal/testkit"
)

type startFailure struct {
	status     int
	retryAfter int
	closeCode  int
}

type syncBuffer struct {
	mu  sync.Mutex
	buf strings.Builder
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n, err := b.buf.Write(p)
	if err != nil {
		return n, fmt.Errorf("write log buffer: %w", err)
	}
	return n, nil
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type startServer struct {
	rest       *discordRecorder
	gatewayURL string
	dropFirst  <-chan struct{}

	connections  atomic.Int32
	clientFrames atomic.Int64
	wg           sync.WaitGroup
	mu           sync.Mutex
	failures     map[string][]startFailure
	conns        map[*websocket.Conn]struct{}
	closeErrs    []error
}

const (
	applicationStep = "read the application"
	gatewayStep     = "open the gateway"
	commandStep     = "register the commands"
)

func (s *startServer) next(step string) (startFailure, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	queue := s.failures[step]
	if len(queue) == 0 {
		return startFailure{}, false
	}
	s.failures[step] = queue[1:]
	return queue[0], true
}

func (s *startServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	step := commandStep
	switch {
	case websocket.IsWebSocketUpgrade(r):
		step = gatewayStep
	case strings.HasSuffix(r.URL.Path, "/applications/@me"):
		step = applicationStep
	case r.Method != http.MethodPut:
		s.rest.ServeHTTP(w, r)
		return
	}
	failure, failing := s.next(step)
	if failing && failure.status != 0 {
		if failure.retryAfter > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(failure.retryAfter))
		}
		w.WriteHeader(failure.status)
		return
	}
	if step == gatewayStep {
		s.serveGateway(w, r, failure.closeCode)
		return
	}
	s.rest.ServeHTTP(w, r)
}

func (s *startServer) trackConnection(conn *websocket.Conn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conns == nil {
		s.conns = map[*websocket.Conn]struct{}{}
	}
	s.conns[conn] = struct{}{}
}

func (s *startServer) removeConnection(conn *websocket.Conn) {
	s.mu.Lock()
	_, tracked := s.conns[conn]
	delete(s.conns, conn)
	s.mu.Unlock()
	if !tracked {
		return
	}
	if err := conn.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		s.mu.Lock()
		s.closeErrs = append(s.closeErrs, err)
		s.mu.Unlock()
	}
}

func (s *startServer) closeConnections() {
	s.mu.Lock()
	conns := make([]*websocket.Conn, 0, len(s.conns))
	for conn := range s.conns {
		conns = append(conns, conn)
		delete(s.conns, conn)
	}
	s.mu.Unlock()
	for _, conn := range conns {
		if err := conn.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			s.mu.Lock()
			s.closeErrs = append(s.closeErrs, err)
			s.mu.Unlock()
		}
	}
}

func (s *startServer) serveGateway(w http.ResponseWriter, r *http.Request, closeCode int) {
	s.wg.Add(1)
	defer s.wg.Done()
	conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
	if err != nil {
		return
	}
	s.trackConnection(conn)
	defer s.removeConnection(conn)
	attempt := s.connections.Add(1)
	hello := `{"op":10,"d":{"heartbeat_interval":45000}}`
	if err := conn.WriteMessage(websocket.TextMessage, []byte(hello)); err != nil {
		return
	}
	switch {
	case closeCode != 0:
		message := websocket.FormatCloseMessage(closeCode, "refused")
		if err := conn.WriteMessage(websocket.CloseMessage, message); err != nil {
			return
		}
	case attempt > 1 && s.dropFirst != nil:
		resumed := `{"op":0,"s":2,"t":"RESUMED","d":{}}`
		if err := conn.WriteMessage(websocket.TextMessage, []byte(resumed)); err != nil {
			return
		}
	default:
		ready := fmt.Sprintf(`{"op":0,"s":1,"t":"READY","d":{"v":10,"session_id":"s","resume_gateway_url":%q,"user":{"id":"500"}}}`, s.gatewayURL)
		if err := conn.WriteMessage(websocket.TextMessage, []byte(ready)); err != nil {
			return
		}
	}
	if attempt == 1 && s.dropFirst != nil {
		done := make(chan struct{})
		dropDone := make(chan struct{})
		defer func() {
			close(done)
			<-dropDone
		}()
		go func() {
			defer close(dropDone)
			select {
			case <-s.dropFirst:
				message := websocket.FormatCloseMessage(4000, "lost")
				if err := conn.WriteControl(websocket.CloseMessage, message, time.Now().Add(time.Second)); err != nil {
					return
				}
			case <-done:
			}
		}()
	}
	for {
		kind, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		if kind >= 0 && len(data) > 0 {
			s.clientFrames.Add(1)
		}
	}
}

type startRun struct {
	server *startServer
	url    string
	logs   *syncBuffer
	waits  []time.Duration
	probe  app.Probe
	onWait func(ctx context.Context)

	gatewayURL string
}

func newStartRun(t *testing.T, failures map[string][]startFailure) *startRun {
	t.Helper()
	server := &startServer{rest: &discordRecorder{t: t}, failures: failures}
	srv := testkit.NewServer(t, server)
	t.Cleanup(func() {
		server.closeConnections()
		server.wg.Wait()
	})
	gatewayURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	server.gatewayURL = gatewayURL
	return &startRun{
		server:     server,
		url:        srv.URL,
		gatewayURL: gatewayURL,
		logs:       &syncBuffer{},
	}
}

func (r *startRun) serve(ctx context.Context, t *testing.T) error {
	t.Helper()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	log := slog.New(slog.NewTextHandler(r.logs, nil))
	err := discord.Serve(ctx, botConfig(), setupStore(t, ""), bundles(t), testkit.TagEmoji(t), log,
		discord.WithRESTURL(r.url),
		discord.WithGateway(func(token string, handler gateway.EventHandlerFunc, closeHandler gateway.CloseHandlerFunc, opts ...gateway.ConfigOpt) gateway.Gateway {
			return gateway.New(token, handler, closeHandler, append(opts,
				gateway.WithURL(r.gatewayURL), gateway.WithCompression(gateway.CompressionNone))...)
		}),
		discord.WithProbe(func(probe app.Probe) { r.probe = probe }),
		discord.WithStartWait(func(ctx context.Context, d time.Duration) error {
			r.waits = append(r.waits, d)
			if r.onWait != nil {
				r.onWait(ctx)
			}
			return ctx.Err()
		}),
		discord.WithStarted(func(context.Context, app.Publisher, app.GonePoster) { cancel() }))
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}
	return nil
}

func TestTheStartWaitsAndTriesAgainWhenDiscordRefusesAStep(t *testing.T) {
	steps := []string{applicationStep, gatewayStep, commandStep}
	for _, step := range steps {
		for _, status := range []int{http.StatusTooManyRequests, http.StatusBadGateway} {
			t.Run(step+" "+strconv.Itoa(status), func(t *testing.T) {
				run := newStartRun(t, map[string][]startFailure{step: {{status: status}}})

				if err := run.serve(t.Context(), t); err != nil {
					t.Fatalf("Serve: %v", err)
				}

				if !slices.Equal(run.waits, []time.Duration{time.Minute}) {
					t.Fatalf("waits = %v, want one of 1 minute", run.waits)
				}
				if !strings.Contains(run.logs.String(), "discord commands registered") {
					t.Fatalf("the bot did not finish the start:\n%s", run.logs)
				}
			})
		}
	}
}

func TestTheStartWaitsAtLeastAsLongAsRetryAfterAsks(t *testing.T) {
	for _, step := range []string{applicationStep, gatewayStep, commandStep} {
		t.Run(step, func(t *testing.T) {
			run := newStartRun(t, map[string][]startFailure{
				step: {{status: http.StatusTooManyRequests, retryAfter: 1200}},
			})

			if err := run.serve(t.Context(), t); err != nil {
				t.Fatalf("Serve: %v", err)
			}

			if !slices.Equal(run.waits, []time.Duration{20 * time.Minute}) {
				t.Fatalf("waits = %v, want one of 20 minutes", run.waits)
			}
		})
	}
}

func TestTheWaitsDoubleFromOneMinuteUpToFifteen(t *testing.T) {
	refused := startFailure{status: http.StatusTooManyRequests, retryAfter: 1}
	run := newStartRun(t, map[string][]startFailure{
		applicationStep: {refused, refused, refused, refused, refused, refused},
	})

	if err := run.serve(t.Context(), t); err != nil {
		t.Fatalf("Serve: %v", err)
	}

	want := []time.Duration{
		time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 15 * time.Minute, 15 * time.Minute,
	}
	if !slices.Equal(run.waits, want) {
		t.Fatalf("waits = %v, want %v", run.waits, want)
	}
}

func TestARefusalThatCannotPassStopsTheStartAtOnce(t *testing.T) {
	cases := map[string]map[string][]startFailure{
		"invalid token":      {applicationStep: {{status: http.StatusUnauthorized}}},
		"forbidden commands": {commandStep: {{status: http.StatusForbidden}}},
		"gateway handshake":  {gatewayStep: {{status: http.StatusUnauthorized}}},
		"gateway close 4004": {gatewayStep: {{closeCode: 4004}}},
	}
	for name, failures := range cases {
		t.Run(name, func(t *testing.T) {
			run := newStartRun(t, failures)

			err := run.serve(t.Context(), t)

			if err == nil || len(run.waits) != 0 {
				t.Fatalf("Serve = %v, waits = %v; want a failure and no wait", err, run.waits)
			}
			if strings.Contains(fmt.Sprint(err), canary) {
				t.Fatalf("the error leaks the token: %v", err)
			}
		})
	}
}

func TestAGatewayClosedBeforeItIsReadyIsTriedAgain(t *testing.T) {
	run := newStartRun(t, map[string][]startFailure{gatewayStep: {{closeCode: 4000}}})

	if err := run.serve(t.Context(), t); err != nil {
		t.Fatalf("Serve: %v", err)
	}

	if !slices.Equal(run.waits, []time.Duration{time.Minute}) {
		t.Fatalf("waits = %v, want one of 1 minute", run.waits)
	}
}

func TestANetworkErrorOfAnyStepIsTriedAgain(t *testing.T) {
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	untrusted := httptest.NewTLSServer(http.NotFoundHandler())
	t.Cleanup(untrusted.Close)
	cases := map[string]func(*startRun){
		"application":    func(r *startRun) { r.url = closed.URL },
		"gateway":        func(r *startRun) { r.gatewayURL = "ws" + strings.TrimPrefix(closed.URL, "http") },
		"gateway TLS":    func(r *startRun) { r.gatewayURL = "wss" + strings.TrimPrefix(untrusted.URL, "https") },
		"gateway status": func(r *startRun) { r.gatewayURL = "ws" + strings.TrimPrefix(untrusted.URL, "https") },
	}
	for name, sabotage := range cases {
		t.Run(name, func(t *testing.T) {
			run := newStartRun(t, nil)
			sabotage(run)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			run.onWait = func(context.Context) { cancel() }

			err := run.serve(ctx, t)

			if name == "gateway status" {
				if err == nil || len(run.waits) != 0 {
					t.Fatalf("Serve = %v, waits = %v; want the 400 to be fatal", err, run.waits)
				}
				return
			}
			if err != nil || len(run.waits) != 1 {
				t.Fatalf("Serve = %v, waits = %v; want one wait and a clean stop", err, run.waits)
			}
		})
	}
}

func TestAShutdownDuringAWaitStopsTheBotWithoutWaiting(t *testing.T) {
	for _, step := range []string{applicationStep, gatewayStep, commandStep} {
		t.Run(step, func(t *testing.T) {
			run := newStartRun(t, map[string][]startFailure{step: {{status: http.StatusTooManyRequests}}})
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var waited error
			run.onWait = func(waitCtx context.Context) {
				cancel()
				waited = discord.Sleep(waitCtx, time.Hour)
			}

			if err := run.serve(ctx, t); err != nil {
				t.Fatalf("Serve = %v, want a clean stop", err)
			}

			if !errors.Is(waited, context.Canceled) || len(run.waits) != 1 {
				t.Fatalf("wait = %v after %v, want one interrupted wait", waited, run.waits)
			}
		})
	}
}

func TestEachWaitLogsTheStepAndTheDelayWithoutTheToken(t *testing.T) {
	for _, step := range []string{applicationStep, gatewayStep, commandStep} {
		t.Run(step, func(t *testing.T) {
			run := newStartRun(t, map[string][]startFailure{step: {{status: http.StatusTooManyRequests}}})

			if err := run.serve(t.Context(), t); err != nil {
				t.Fatalf("Serve: %v", err)
			}

			var lines []string
			for line := range strings.Lines(run.logs.String()) {
				if strings.Contains(line, "waiting to try again") {
					lines = append(lines, line)
				}
			}
			if len(lines) != 1 || !strings.Contains(lines[0], `step="`+step+`"`) || !strings.Contains(lines[0], "wait=1m0s") {
				t.Fatalf("wait lines = %q, want one naming the step and the delay", lines)
			}
			if strings.Contains(run.logs.String(), canary) {
				t.Fatalf("the log leaks the token:\n%s", run.logs)
			}
		})
	}
}

func TestTheProbeReportsDiscordDownDuringAWaitAndUpAfterIt(t *testing.T) {
	run := newStartRun(t, map[string][]startFailure{commandStep: {{status: http.StatusTooManyRequests}}})
	var during, after error
	run.onWait = func(ctx context.Context) {
		during = errors.New("no probe")
		if run.probe != nil {
			during = run.probe.Check(ctx)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	log := slog.New(slog.DiscardHandler)

	bot, err := discord.NewBot(ctx, botConfig(), setupStore(t, ""), bundles(t), testkit.TagEmoji(t), log,
		discord.WithRESTURL(run.url),
		discord.WithGateway(func(string, gateway.EventHandlerFunc, gateway.CloseHandlerFunc, ...gateway.ConfigOpt) gateway.Gateway {
			return &orderedGateway{order: &orderLog{}}
		}),
		discord.WithStartWait(func(ctx context.Context, _ time.Duration) error {
			run.onWait(ctx)
			return nil
		}))
	if err != nil {
		t.Fatalf("NewBot: %v", err)
	}
	run.probe = bot.Probe()
	defer bot.Close(ctx)
	if err := bot.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	after = bot.Probe().Check(ctx)

	if !errors.Is(during, discord.ErrNotReady) || after != nil {
		t.Fatalf("probe during the wait = %v, after = %v; want down, then up", during, after)
	}
}

func TestTheBotReconnectsWhenTheGatewayConnectionIsLostAfterStart(t *testing.T) {
	run := newStartRun(t, nil)
	dropFirst := make(chan struct{})
	resumed := make(chan struct{})
	var resumedOnce sync.Once
	run.server.dropFirst = dropFirst
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	log := slog.New(slog.NewTextHandler(run.logs, nil))
	var startProbeErr, reconnectedProbeErr error
	err := discord.Serve(ctx, botConfig(), setupStore(t, ""), bundles(t), testkit.TagEmoji(t), log,
		discord.WithRESTURL(run.url),
		discord.WithGateway(func(token string, handler gateway.EventHandlerFunc, closeHandler gateway.CloseHandlerFunc, opts ...gateway.ConfigOpt) gateway.Gateway {
			wrapped := func(gw gateway.Gateway, eventType gateway.EventType, seq int, data gateway.EventData) {
				handler(gw, eventType, seq, data)
				if eventType == gateway.EventTypeResumed {
					resumedOnce.Do(func() { close(resumed) })
				}
			}
			return gateway.New(token, wrapped, closeHandler, append(opts,
				gateway.WithURL(run.gatewayURL), gateway.WithCompression(gateway.CompressionNone))...)
		}),
		discord.WithProbe(func(probe app.Probe) { run.probe = probe }),
		discord.WithStartWait(func(_ context.Context, d time.Duration) error {
			run.waits = append(run.waits, d)
			return nil
		}),
		discord.WithStarted(func(startedCtx context.Context, _ app.Publisher, _ app.GonePoster) {
			startProbeErr = run.probe.Check(startedCtx)
			close(dropFirst)
			select {
			case <-resumed:
				reconnectedProbeErr = run.probe.Check(startedCtx)
			case <-startedCtx.Done():
				reconnectedProbeErr = startedCtx.Err()
			}
			cancel()
		}))
	if err != nil {
		t.Fatalf("Serve: %v", err)
	}
	if startProbeErr != nil {
		t.Fatalf("probe at start = %v, want up", startProbeErr)
	}
	if reconnectedProbeErr != nil {
		t.Fatalf("probe after reconnect = %v, want up", reconnectedProbeErr)
	}
	if len(run.waits) != 0 {
		t.Fatalf("waits = %v, want none after start", run.waits)
	}
	if got := run.server.connections.Load(); got != 2 {
		t.Fatalf("gateway connections = %d, want 2", got)
	}
	if !strings.Contains(run.logs.String(), "discord session resumed") {
		t.Fatalf("logs lack reconnect:\n%s", run.logs)
	}
}
