package discord_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/disgo/rest"

	"vacant/internal/adapters/config"
	"vacant/internal/adapters/discord"
	"vacant/internal/app"
	"vacant/internal/domain"
	"vacant/internal/testkit"
)

type orderLog struct {
	mu     sync.Mutex
	events []string
}

func (o *orderLog) add(event string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.events = append(o.events, event)
}

func (o *orderLog) all() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]string(nil), o.events...)
}

type orderedGateway struct {
	gateway.Gateway
	order   *orderLog
	openErr error
	closed  atomic.Int32
}

func (g *orderedGateway) Open(context.Context) error {
	g.order.add("open")
	return g.openErr
}

func (g *orderedGateway) Close(context.Context) { g.closed.Add(1) }

func (g *orderedGateway) Status() gateway.Status { return gateway.StatusReady }

type botHarness struct {
	bot      *discord.Bot
	recorder *discordRecorder
	order    *orderLog
	gateway  *orderedGateway
	handler  gateway.EventHandlerFunc
	logs     *syncBuffer
	repo     *testkit.FakeRepository
	filters  *testkit.FakeMemberFilterStore
	clock    *testkit.FakeClock

	serverURL string
	started   chan struct{}
}

type orderedRecorder struct {
	*discordRecorder
	order *orderLog
}

func (o orderedRecorder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPut {
		o.order.add("register")
	}
	o.discordRecorder.ServeHTTP(w, r)
}

type startedHandler struct {
	slog.Handler
	started chan struct{}
	once    *sync.Once
}

func (s startedHandler) Handle(ctx context.Context, record slog.Record) error {
	if record.Message == "discord commands registered" {
		s.once.Do(func() { close(s.started) })
	}
	if err := s.Handler.Handle(ctx, record); err != nil {
		return fmt.Errorf("handle the record: %w", err)
	}
	return nil
}

func botConfig() config.Config {
	return config.Config{DiscordToken: config.NewSecret(canary)}
}

func offlineBot(t *testing.T, store app.RecordStore, recorder *discordRecorder) (*discord.Bot, error) {
	t.Helper()
	srv := testkit.NewServer(t, recorder)
	bot, err := discord.NewBot(t.Context(), botConfig(), store, bundles(t), testkit.TagEmoji(t), slog.New(slog.DiscardHandler),
		discord.WithRESTURL(srv.URL))
	if err != nil {
		return nil, fmt.Errorf("NewBot: %w", err)
	}
	return bot, nil
}

func setupStore(t *testing.T, recordedLocale string) *testkit.FakeSetupRecords {
	t.Helper()
	store := testkit.NewFakeSetupRecords()
	if recordedLocale == "" {
		return store
	}
	record, err := app.NewSetupRecord("1", "1000", recordedLocale)
	if err != nil {
		t.Fatalf("NewSetupRecord: %v", err)
	}
	if err := store.WriteSetup(t.Context(), record); err != nil {
		t.Fatalf("WriteSetup: %v", err)
	}
	return store
}

func newBotHarness(t *testing.T, openErr error) *botHarness {
	t.Helper()
	return newBotHarnessWith(t, openErr, setupStore(t, ""))
}

func newBotHarnessWith(t *testing.T, openErr error, store app.RecordStore) *botHarness {
	t.Helper()
	order := &orderLog{}
	repo := testkit.NewFakeRepository()
	filters := testkit.NewFakeMemberFilterStore()
	clock := testkit.NewFakeClock(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC))
	h := &botHarness{
		recorder: &discordRecorder{t: t},
		order:    order,
		gateway:  &orderedGateway{order: order, openErr: openErr},
		logs:     &syncBuffer{},
		repo:     repo,
		filters:  filters,
		clock:    clock,

		started: make(chan struct{}),
	}
	srv := testkit.NewServer(t, orderedRecorder{discordRecorder: h.recorder, order: order})
	h.serverURL = srv.URL
	create := func(_ string, handler gateway.EventHandlerFunc, _ gateway.CloseHandlerFunc, _ ...gateway.ConfigOpt) gateway.Gateway {
		h.handler = handler
		return h.gateway
	}
	bot, err := discord.NewBot(t.Context(), botConfig(), store, bundles(t), testkit.TagEmoji(t), slog.New(slog.NewTextHandler(h.logs, nil)),
		discord.WithRESTURL(srv.URL), discord.WithGateway(create), discord.WithSearchRepository(repo),
		discord.WithMemberFilterStore(filters), discord.WithLanguagePolicy(testNotifyPolicy(t)), discord.WithClock(clock),
		discord.WithSources(testNotifySources()))
	if err != nil {
		t.Fatalf("NewBot: %v", err)
	}
	h.bot = bot
	return h
}

func interactionEvent(t *testing.T, subcommand string) gateway.EventInteractionCreate {
	t.Helper()
	return interactionEventIn(t, subcommand, "pt-BR")
}

func interactionEventIn(t *testing.T, subcommand, clientLocale string) gateway.EventInteractionCreate {
	t.Helper()
	payload := strings.Replace(interactionPayload, `"name": "setup"`, `"name": "`+subcommand+`"`, 1)
	payload = strings.Replace(payload, `"locale": "pt-BR"`, `"locale": "`+clientLocale+`"`, 1)
	var event gateway.EventInteractionCreate
	if err := json.Unmarshal([]byte(payload), &event); err != nil {
		t.Fatalf("decode the event: %v", err)
	}
	return event
}

func TestStartRegistersTheCommandsAfterTheSessionConnects(t *testing.T) {
	h := newBotHarness(t, nil)

	if err := h.bot.Start(t.Context()); err != nil {
		t.Fatalf("Start: %v", err)
	}

	if got := h.order.all(); len(got) != 2 || got[0] != "open" || got[1] != "register" {
		t.Fatalf("order = %v, want the session open and then the registration", got)
	}
	registered := h.recorder.registered()
	if len(registered) != 3 {
		t.Fatalf("registered = %v, want vacant, notify and jobs commands", registered)
	}
	var root, notify, jobs map[string]any
	for _, command := range registered {
		switch command["name"] {
		case discord.CommandRoot:
			root = command
		case "notify":
			notify = command
		case discord.SearchRoot:
			jobs = command
		}
	}
	if root == nil || notify == nil || jobs == nil {
		t.Fatalf("registered = %v, want vacant, notify and jobs", registered)
	}
	options, _ := root["options"].([]any)
	if len(options) != 2 {
		t.Fatalf("subcommands = %v, want setup and preview", root["options"])
	}
	if options[0].(map[string]any)["name"] != "setup" || options[1].(map[string]any)["name"] != "preview" {
		t.Fatalf("subcommands = %v, want setup and preview", options)
	}
	notifyOptions, _ := notify["options"].([]any)
	if len(notifyOptions) != 3 {
		t.Fatalf("notify options = %v, want set, show and clear", notify["options"])
	}
	jobsOptions, _ := jobs["options"].([]any)
	if len(jobsOptions) != 1 || jobsOptions[0].(map[string]any)["name"] != "search" {
		t.Fatalf("jobs options = %v, want search subcommand", jobs["options"])
	}
}

func TestAStartWithARecordRegistersTheGuildCommandsInItsLocaleAndEmptiesTheGlobalList(t *testing.T) {
	h := newBotHarnessWith(t, nil, setupStore(t, app.LocalePortuguese))

	if err := h.bot.Start(t.Context()); err != nil {
		t.Fatalf("Start: %v", err)
	}

	guild := h.recorder.guildRegistered()
	if len(guild) != 3 {
		t.Fatalf("guild commands = %v, want vacant, notificar and vagas", guild)
	}
	var root, notify, vagas map[string]any
	for _, command := range guild {
		switch command["name"] {
		case "vacant":
			root = command
		case "notificar":
			notify = command
		case "vagas":
			vagas = command
		}
	}
	if root == nil || notify == nil || vagas == nil {
		t.Fatalf("guild commands = %v, want vacant, notificar and vagas", guild)
	}
	vagasSubs, _ := vagas["options"].([]any)
	if len(vagasSubs) != 1 || vagasSubs[0].(map[string]any)["name"] != "buscar" {
		t.Fatalf("vagas options = %v, want buscar", vagas["options"])
	}
	var names []string
	for _, option := range root["options"].([]any) {
		names = append(names, fmt.Sprint(option.(map[string]any)["name"]))
	}
	if fmt.Sprint(names) != "[configurar previa]" {
		t.Fatalf("subcommands = %v, want the pt-BR names", names)
	}
	if global := h.recorder.registered(); len(global) != 0 {
		t.Fatalf("global commands sent = %v, want an empty list", global)
	}
	event := interactionEventIn(t, "previa", "en-US")
	h.handler(h.gateway, gateway.EventTypeInteractionCreate, 5, event)
	h.bot.Close(t.Context())
	if text := h.recorder.replyText(t); !strings.Contains(text, "vaga de exemplo") {
		t.Fatalf("reply = %q, want the pt-BR preview although the interaction says en-US", text)
	}
}

func TestTheApplicationIdComesFromDiscordBeforeTheCommandsAreRegistered(t *testing.T) {
	h := newBotHarness(t, nil)

	if got := h.recorder.applicationRead(); got != 1 {
		t.Fatalf("GET /applications/@me sent %d times, want 1", got)
	}
	if err := h.bot.Start(t.Context()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if registered := h.recorder.registered(); len(registered) != 3 {
		t.Fatalf("registered = %v, want the commands under the id Discord returned", registered)
	}
}

func TestAFailureToReadTheApplicationStopsTheBotNamingTheRequestAndNotTheToken(t *testing.T) {
	recorder := &discordRecorder{t: t}
	recorder.failApplication()

	bot, err := offlineBot(t, setupStore(t, ""), recorder)

	if err == nil {
		t.Fatalf("NewBot = %v, want the failure", bot)
	}
	if !errors.Is(err, discord.ErrReadApplication) {
		t.Errorf("error %v does not name the request", err)
	}
	if text := fmt.Sprint(err); strings.Contains(text, canary) {
		t.Errorf("error leaks the token: %q", text)
	}
}

func TestAStoreFailureStopsTheBotBeforeAnyRegistration(t *testing.T) {
	store := testkit.NewFakeSetupRecords()
	store.FailWith(errBoom)

	bot, err := discord.NewBot(t.Context(), botConfig(), store, bundles(t), testkit.TagEmoji(t), slog.New(slog.DiscardHandler))

	if !errors.Is(err, errBoom) {
		t.Fatalf("NewBot = %v, %v; want the store failure", bot, err)
	}
}

func TestAConnectFailureStopsTheStartBeforeAnyRegistration(t *testing.T) {
	h := newBotHarness(t, errBoom)

	err := h.bot.Start(t.Context())

	if !errors.Is(err, errBoom) {
		t.Fatalf("Start error = %v, want the connect failure", err)
	}
	if registered := h.recorder.registered(); len(registered) != 0 {
		t.Fatalf("registered = %v, want none", registered)
	}
}

func TestARegistrationFailureIsReturnedByStart(t *testing.T) {
	h := newBotHarness(t, nil)
	h.recorder.failPuts()

	if err := h.bot.Start(t.Context()); err == nil {
		t.Fatal("Start succeeded, want the registration failure")
	}
}

func TestBeforeTheFirstSetupAnotherCommandAnswersNeededAndOnlySetupRuns(t *testing.T) {
	h := newBotHarness(t, nil)
	if err := h.bot.Start(t.Context()); err != nil {
		t.Fatalf("Start: %v", err)
	}

	h.handler(h.gateway, gateway.EventTypeInteractionCreate, 5, interactionEvent(t, "preview"))
	h.bot.Close(t.Context())

	if text := h.recorder.replyText(t); !strings.Contains(text, "not set up yet") {
		t.Fatalf("reply = %q, want the command.setup.needed text", text)
	}
	for _, reply := range h.recorder.replies() {
		data, _ := reply["data"].(map[string]any)
		if flags, _ := data["flags"].(float64); int(flags)&64 == 0 {
			t.Fatalf("reply = %v, want it ephemeral", reply)
		}
	}
}

func TestAnInteractionForVacantReachesTheCommandsThroughCallFromEvent(t *testing.T) {
	h := newBotHarnessWith(t, nil, setupStore(t, app.LocaleEnglish))
	if err := h.bot.Start(t.Context()); err != nil {
		t.Fatalf("Start: %v", err)
	}

	h.handler(h.gateway, gateway.EventTypeInteractionCreate, 5, interactionEvent(t, "preview"))
	h.bot.Close(t.Context())

	text := h.recorder.replyText(t)
	if !strings.Contains(text, "Preview of a sample job") || !strings.Contains(text, "Backend") {
		t.Fatalf("reply = %q, want the preview from the bundle", text)
	}
	if h.gateway.closed.Load() != 1 {
		t.Fatalf("gateway closed %d times, want 1", h.gateway.closed.Load())
	}
}

func TestAnyOtherEventDoesNothing(t *testing.T) {
	h := newBotHarness(t, nil)
	if err := h.bot.Start(t.Context()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	other := strings.Replace(interactionPayload, `"name": "vacant"`, `"name": "other"`, 1)
	var otherEvent gateway.EventInteractionCreate
	if err := json.Unmarshal([]byte(other), &otherEvent); err != nil {
		t.Fatalf("decode the event: %v", err)
	}

	h.handler(h.gateway, gateway.EventTypeReady, 1, gateway.EventReady{})
	h.handler(h.gateway, gateway.EventTypeGuildCreate, 2, nil)
	h.handler(h.gateway, gateway.EventTypeInteractionCreate, 3, otherEvent)
	h.handler(h.gateway, gateway.EventTypeInteractionCreate, 4, gateway.EventReady{})
	h.bot.Close(t.Context())

	if replies, edits := h.recorder.replies(), h.recorder.edited(); len(replies) != 0 || len(edits) != 0 {
		t.Fatalf("replies %v and edits %v, want nothing", replies, edits)
	}
}

func TestAFailingCommandIsLoggedAndTheBotKeepsRunning(t *testing.T) {
	h := newBotHarnessWith(t, nil, setupStore(t, app.LocaleEnglish))
	if err := h.bot.Start(t.Context()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	h.recorder.failCallbacks()

	h.handler(h.gateway, gateway.EventTypeInteractionCreate, 5, interactionEvent(t, "preview"))
	h.bot.Close(t.Context())

	if !strings.Contains(h.logs.String(), "command failed") {
		t.Fatalf("logs lack the command failure:\n%s", h.logs.String())
	}
}

func TestTheRESTClientDoesNotRetryA429OnItsOwn(t *testing.T) {
	var requests atomic.Int32
	srv := testkit.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Retry-After", "0")
		w.WriteHeader(http.StatusTooManyRequests)
		if err := json.NewEncoder(w).Encode(map[string]any{"message": "rate limited", "retry_after": 0.001, "global": false}); err != nil {
			t.Errorf("encode: %v", err)
		}
	}))

	client := discord.NewREST(canary, rest.WithURL(srv.URL))
	channel, err := client.GetChannel(1000)

	if err == nil {
		t.Fatalf("GetChannel = %v, want the 429 error", channel)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("the server saw %d requests, want 1: the publisher owns the retry", got)
	}
}

func TestNewRESTRecordsBucketed429AndBlocksFollowUpWithinRetryAfter(t *testing.T) {
	var requests atomic.Int32
	srv := testkit.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-RateLimit-Bucket", "bucket-route")
		w.Header().Set("Via", "1.1 discord")
		w.Header().Set("Retry-After", "5")
		w.WriteHeader(http.StatusTooManyRequests)
		if err := json.NewEncoder(w).Encode(map[string]any{"message": "rate limited", "retry_after": 5, "global": false}); err != nil {
			t.Errorf("encode: %v", err)
		}
	}))

	client := discord.NewREST(canary, rest.WithURL(srv.URL))
	channel, err := client.GetChannel(1000)
	var restErr *rest.Error
	if !errors.As(err, &restErr) || restErr.Response == nil || restErr.Response.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("first GetChannel = (%v, %v), want HTTP 429 *rest.Error", channel, err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	channel, err = client.GetChannel(1000, rest.WithCtx(ctx))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("second GetChannel = (%v, %v), want context.DeadlineExceeded", channel, err)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("server saw %d requests, want 1", got)
	}
}

func TestNewRESTRecordsGlobal429AndBlocksOtherEndpoints(t *testing.T) {
	var requests atomic.Int32
	srv := testkit.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-RateLimit-Bucket", "bucket-global")
		w.Header().Set("X-RateLimit-Global", "true")
		w.Header().Set("Retry-After", "5")
		w.WriteHeader(http.StatusTooManyRequests)
		if err := json.NewEncoder(w).Encode(map[string]any{"message": "rate limited", "retry_after": 5, "global": true}); err != nil {
			t.Errorf("encode: %v", err)
		}
	}))

	client := discord.NewREST(canary, rest.WithURL(srv.URL))
	channel, err := client.GetChannel(1000)
	var restErr *rest.Error
	if !errors.As(err, &restErr) || restErr.Response == nil || restErr.Response.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("GetChannel = (%v, %v), want HTTP 429 *rest.Error", channel, err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	application, err := client.GetCurrentApplication(rest.WithCtx(ctx))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("GetCurrentApplication = (%v, %v), want context.DeadlineExceeded", application, err)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("server saw %d requests, want 1", got)
	}
}

func TestNewRESTPasses429WithoutBucketHeaderToCallerWithRetryAfter(t *testing.T) {
	var requests atomic.Int32
	srv := testkit.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Retry-After", "5")
		w.WriteHeader(http.StatusTooManyRequests)
		if err := json.NewEncoder(w).Encode(map[string]any{"message": "rate limited", "retry_after": 5, "global": false}); err != nil {
			t.Errorf("encode: %v", err)
		}
	}))

	client := discord.NewREST(canary, rest.WithURL(srv.URL))
	channel, err := client.GetChannel(1000)
	var restErr *rest.Error
	if !errors.As(err, &restErr) || restErr.Response == nil || restErr.Response.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("first GetChannel = (%v, %v), want HTTP 429 *rest.Error", channel, err)
	}
	if got := restErr.Response.Header.Get("Retry-After"); got != "5" {
		t.Fatalf("Retry-After = %q, want 5", got)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	channel, err = client.GetChannel(1000, rest.WithCtx(ctx))
	if !errors.As(err, &restErr) || restErr.Response == nil || restErr.Response.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("second GetChannel = (%v, %v), want HTTP 429 *rest.Error", channel, err)
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("server saw %d requests, want 2", got)
	}
}

func TestNewBotNamesAMissingMessage(t *testing.T) {
	all := bundles(t)
	delete(all[app.LocaleEnglish], "post.tag.area.qa")

	bot, err := discord.NewBot(t.Context(), botConfig(), setupStore(t, ""), all, testkit.TagEmoji(t), slog.New(slog.DiscardHandler))

	if !errors.Is(err, app.ErrMissingMessage) {
		t.Fatalf("NewBot = %v, %v; want ErrMissingMessage", bot, err)
	}
}

func TestTheBotHoldsTheForumPublisher(t *testing.T) {
	h := newBotHarness(t, nil)

	if h.bot.Publisher() == nil {
		t.Fatal("the bot has no publisher")
	}
	if h.bot.GonePoster() == nil {
		t.Fatal("the bot has no gone poster")
	}
	if h.bot.LogWriter() == nil {
		t.Fatal("the bot has no log writer")
	}
	if h.bot.ResultLog() == nil {
		t.Fatal("the bot has no result log")
	}
	h.bot.RunStarted(t.Context())
}

func serveFor(ctx context.Context, t *testing.T, h *botHarness, extra ...discord.BotOption) error {
	t.Helper()
	log := slog.New(startedHandler{Handler: slog.NewTextHandler(io.Discard, nil), started: h.started, once: &sync.Once{}})
	opts := append([]discord.BotOption{
		discord.WithRESTURL(h.serverURL), discord.WithGateway(func(_ string, handler gateway.EventHandlerFunc, _ gateway.CloseHandlerFunc, _ ...gateway.ConfigOpt) gateway.Gateway {
			h.handler = handler
			return h.gateway
		})}, extra...)
	err := discord.Serve(ctx, botConfig(), setupStore(t, ""), bundles(t), testkit.TagEmoji(t), log, opts...)
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}
	return nil
}

func TestServeStartsTheBotAndClosesItWhenTheContextEnds(t *testing.T) {
	h := newBotHarness(t, nil)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)

	go func() { done <- serveFor(ctx, t, h) }()
	<-h.started
	cancel()

	if err := <-done; err != nil {
		t.Fatalf("Serve: %v", err)
	}
	if h.gateway.closed.Load() != 1 {
		t.Fatalf("gateway closed %d times, want 1", h.gateway.closed.Load())
	}
}

func TestServeHandsThePublisherToTheStartedHookAndWaitsForIt(t *testing.T) {
	h := newBotHarness(t, nil)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	var got app.Publisher
	var gotGone app.GonePoster
	var ended bool

	go func() {
		done <- serveFor(ctx, t, h, discord.WithStarted(func(hookCtx context.Context, publisher app.Publisher, gone app.GonePoster) {
			got = publisher
			gotGone = gone
			<-hookCtx.Done()
			ended = true
		}))
	}()
	<-h.started
	cancel()

	if err := <-done; err != nil {
		t.Fatalf("Serve: %v", err)
	}
	if got == nil || gotGone == nil || !ended {
		t.Fatalf("publisher = %v, gone = %v, hook ended = %v; want both and a finished hook", got, gotGone, ended)
	}
}

func TestServeReturnsTheStartFailureAndClosesTheSession(t *testing.T) {
	h := newBotHarness(t, errBoom)

	err := serveFor(t.Context(), t, h)

	if !errors.Is(err, errBoom) {
		t.Fatalf("Serve error = %v, want the connect failure", err)
	}
	if h.gateway.closed.Load() != 1 {
		t.Fatalf("gateway closed %d times, want 1", h.gateway.closed.Load())
	}
}

func TestServeRefusesABundleWithAMissingMessage(t *testing.T) {
	empty := map[string]app.Messages{app.LocaleEnglish: {}}
	err := discord.Serve(t.Context(), botConfig(), setupStore(t, ""), empty, testkit.TagEmoji(t), slog.New(slog.DiscardHandler))

	if !errors.Is(err, app.ErrMissingMessage) {
		t.Fatalf("Serve error = %v, want ErrMissingMessage", err)
	}
}

func TestBeforeTheFirstSetupSearchAnswersNeededAndRunsNoSearch(t *testing.T) {
	store := setupStore(t, "")
	h := newBotHarnessWith(t, nil, store)
	searchJobSeed(t, h.repo, "1001", "Senior Go", "Acme", "",
		domain.AreaBackend, domain.LevelSenior, domain.WorkModelRemote, domain.ContractEmployee,
		domain.RemoteLocation(domain.WorldwideScope()), domain.Salary{},
		[]domain.ProgrammingLanguage{domain.LanguageGo}, time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
	if err := h.bot.Start(t.Context()); err != nil {
		t.Fatalf("Start: %v", err)
	}

	h.handler(h.gateway, gateway.EventTypeInteractionCreate, 5, slashSearchInteractionEvent(t, "jobs", "search", "en-US", nil))
	h.bot.Close(t.Context())
	if text := h.recorder.deferredReply(t, 0); !strings.Contains(text, "not set up yet") {
		t.Fatalf("reply = %q, want the command.setup.needed text", text)
	}

	record, err := app.NewSetupRecord("1", "1000", app.LocaleEnglish)
	if err != nil {
		t.Fatalf("NewSetupRecord: %v", err)
	}
	if err := store.WriteSetup(t.Context(), record); err != nil {
		t.Fatalf("WriteSetup: %v", err)
	}
	h.handler(h.gateway, gateway.EventTypeInteractionCreate, 6, slashSearchInteractionEvent(t, "jobs", "search", "en-US", nil))
	h.bot.Close(t.Context())

	if text := h.recorder.deferredReply(t, 1); !strings.Contains(text, "<#1001>") {
		t.Fatalf("reply after setup = %q, want search result without cooldown", text)
	}
}

func TestNewBotRejectsSearchRepositoryWithoutClock(t *testing.T) {
	recorder := &discordRecorder{t: t}
	srv := testkit.NewServer(t, recorder)
	bot, err := discord.NewBot(t.Context(), botConfig(), setupStore(t, ""), bundles(t), testkit.TagEmoji(t), slog.New(slog.DiscardHandler),
		discord.WithRESTURL(srv.URL), discord.WithSearchRepository(testkit.NewFakeRepository()))
	if err == nil || bot != nil {
		t.Fatalf("NewBot without clock = (%v, %v), want error", bot, err)
	}
}

func TestBotSearchCommandEnforcesCooldownWithInjectedClock(t *testing.T) {
	h := newBotHarnessWith(t, nil, setupStore(t, app.LocalePortuguese))
	searchJobSeed(t, h.repo, "1001", "Senior Go", "Acme", "",
		domain.AreaBackend, domain.LevelSenior, domain.WorkModelRemote, domain.ContractEmployee,
		domain.RemoteLocation(domain.WorldwideScope()), domain.Salary{},
		[]domain.ProgrammingLanguage{domain.LanguageGo}, time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
	if err := h.bot.Start(t.Context()); err != nil {
		t.Fatalf("Start: %v", err)
	}

	h.handler(h.gateway, gateway.EventTypeInteractionCreate, 5, slashSearchInteractionEvent(t, "vagas", "buscar", "en-US", nil))
	h.bot.Close(t.Context())
	if first := h.recorder.deferredReply(t, 0); !strings.Contains(first, "<#1001>") {
		t.Fatalf("first reply = %q, want search result", first)
	}

	h.handler(h.gateway, gateway.EventTypeInteractionCreate, 6, slashSearchInteractionEvent(t, "vagas", "buscar", "en-US", nil))
	h.bot.Close(t.Context())
	if second := h.recorder.deferredReply(t, 1); second != "Aguarde 5s antes de buscar de novo." {
		t.Fatalf("second reply = %q, want localized cooldown reply", second)
	}

	h.clock.Advance(5 * time.Second)
	h.handler(h.gateway, gateway.EventTypeInteractionCreate, 7, slashSearchInteractionEvent(t, "vagas", "buscar", "en-US", nil))
	h.bot.Close(t.Context())
	if third := h.recorder.deferredReply(t, 2); !strings.Contains(third, "<#1001>") {
		t.Fatalf("third reply after cooldown = %q, want search result", third)
	}
}

func TestAnInteractionForSearchAndAutocompleteReachesSearchCommandThroughBot(t *testing.T) {
	h := newBotHarnessWith(t, nil, setupStore(t, app.LocalePortuguese))
	searchJobSeed(t, h.repo, "1001", "Senior Go", "Acme", "",
		domain.AreaBackend, domain.LevelSenior, domain.WorkModelRemote, domain.ContractEmployee,
		domain.RemoteLocation(domain.WorldwideScope()), domain.Salary{},
		[]domain.ProgrammingLanguage{domain.LanguageGo}, time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
	if err := h.bot.Start(t.Context()); err != nil {
		t.Fatalf("Start: %v", err)
	}

	h.handler(h.gateway, gateway.EventTypeInteractionCreate, 5, slashSearchInteractionEvent(t, "vagas", "buscar", "en-US", []map[string]any{
		{"type": 3, "name": "area", "value": "backend"},
	}))
	h.bot.Close(t.Context())

	text := h.recorder.replyText(t)
	if !strings.Contains(text, "<#1001>") || !strings.Contains(text, bundles(t)[app.LocalePortuguese][app.MessageSalaryNone]) {
		t.Fatalf("reply = %q, want pt-BR search results although interaction locale is en-US", text)
	}

	autoHarness := newBotHarnessWith(t, nil, setupStore(t, app.LocalePortuguese))
	if err := autoHarness.bot.Start(t.Context()); err != nil {
		t.Fatalf("Start autoHarness: %v", err)
	}
	autoHarness.handler(autoHarness.gateway, gateway.EventTypeInteractionCreate, 6,
		autocompleteSearchEvent(t, "vagas", "buscar", "linguagem", "go", "en-US"))
	autoHarness.bot.Close(t.Context())

	replies := autoHarness.recorder.replies()
	if len(replies) != 1 || replies[0]["type"] != float64(8) {
		t.Fatalf("autocomplete replies = %v, want type 8 result", replies)
	}
}

func TestTheRealGatewayAndTheRealRESTClientNeedNoNetworkUntilStart(t *testing.T) {
	bot, err := offlineBot(t, setupStore(t, app.LocalePortuguese), &discordRecorder{t: t})
	if err != nil {
		t.Fatalf("%v", err)
	}

	bot.Close(t.Context())
}

func TestNewBotExposesItsProbeAndCallsWithProbe(t *testing.T) {
	srv := testkit.NewServer(t, &discordRecorder{t: t})
	var seen app.Probe
	bot, err := discord.NewBot(t.Context(), botConfig(), setupStore(t, app.LocaleEnglish), bundles(t), testkit.TagEmoji(t), slog.New(slog.DiscardHandler),
		discord.WithRESTURL(srv.URL),
		discord.WithProbe(func(probe app.Probe) {
			seen = probe
		}),
	)
	if err != nil {
		t.Fatalf("NewBot: %v", err)
	}
	defer bot.Close(t.Context())

	if seen == nil || seen != bot.Probe() || seen.Name() != "discord" {
		t.Fatalf("seen = %v, bot.Probe() = %v; want matching discord probe", seen, bot.Probe())
	}
	if err := seen.Check(t.Context()); err == nil {
		t.Fatal("Check before Start = nil, want error")
	}
}

type forumTagRecord struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	EmojiName string `json:"emoji_name,omitempty"`
	EmojiID   string `json:"emoji_id,omitempty"`
}

type forumStartRecorder struct {
	*discordRecorder
	mu          sync.Mutex
	tags        []forumTagRecord
	patchCalls  int
	getCalls    int
	failPatch   bool
	postedTags  []string
	postCreated int
}

func (f *forumStartRecorder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/channels/1000":
		f.mu.Lock()
		f.getCalls++
		tags := slices.Clone(f.tags)
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		f.check(json.NewEncoder(w).Encode(map[string]any{
			"id":             "1000",
			"type":           15,
			"name":           "vagas",
			"available_tags": tags,
		}))
	case r.Method == http.MethodPatch && r.URL.Path == "/channels/1000":
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.failPatch {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			f.check(json.NewEncoder(w).Encode(map[string]any{"message": "boom", "code": 0}))
			return
		}
		var body struct {
			AvailableTags []forumTagRecord `json:"available_tags"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			f.t.Errorf("decode patch body: %v", err)
		}
		f.tags = slices.Clone(body.AvailableTags)
		f.patchCalls++
		w.Header().Set("Content-Type", "application/json")
		f.check(json.NewEncoder(w).Encode(map[string]any{
			"id":             "1000",
			"type":           15,
			"name":           "vagas",
			"available_tags": f.tags,
		}))
	case r.Method == http.MethodPost && r.URL.Path == "/channels/1000/threads":
		var body struct {
			AppliedTags []string `json:"applied_tags"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			f.t.Errorf("decode post body: %v", err)
		}
		f.mu.Lock()
		f.postedTags = slices.Clone(body.AppliedTags)
		f.postCreated++
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		f.check(json.NewEncoder(w).Encode(map[string]any{
			"id":        "2001",
			"type":      11,
			"name":      "post",
			"parent_id": "1000",
		}))
	default:
		f.discordRecorder.ServeHTTP(w, r)
	}
}

func newForumBotHarness(t *testing.T, locale string, forum *forumStartRecorder) (*discord.Bot, *syncBuffer) {
	t.Helper()
	srv := testkit.NewServer(t, forum)
	logs := &syncBuffer{}
	gw := &orderedGateway{order: &orderLog{}}
	create := func(_ string, _ gateway.EventHandlerFunc, _ gateway.CloseHandlerFunc, _ ...gateway.ConfigOpt) gateway.Gateway {
		return gw
	}
	bot, err := discord.NewBot(t.Context(), botConfig(), setupStore(t, locale), bundles(t), testkit.TagEmoji(t),
		slog.New(slog.NewTextHandler(logs, nil)),
		discord.WithRESTURL(srv.URL), discord.WithGateway(create))
	if err != nil {
		t.Fatalf("NewBot: %v", err)
	}
	t.Cleanup(func() { bot.Close(t.Context()) })
	return bot, logs
}

func TestStartRenamesOldPortugueseContractTagsInPlaceAndPublishesWithThem(t *testing.T) {
	forum := &forumStartRecorder{
		discordRecorder: &discordRecorder{t: t},
		tags: []forumTagRecord{
			{ID: "1", Name: "Back-end", EmojiName: "\U0001F529"},
			{ID: "2", Name: "Remoto", EmojiName: "\U0001F3E0"},
			{ID: "3", Name: "Empregado", EmojiName: "\U0001F4BC"},
			{ID: "4", Name: "Contratado", EmojiName: "\U0001F91D"},
			{ID: "5", Name: "Est\u00e1gio", EmojiName: "\U0001F393"},
			{ID: "6", Name: "CLT", EmojiID: "99"},
			{ID: "7", Name: "PJ"},
		},
	}
	bot, logs := newForumBotHarness(t, app.LocalePortuguese, forum)

	if err := bot.Start(t.Context()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if strings.Contains(logs.String(), "cannot rename contract tags") {
		t.Fatalf("unexpected rename error in logs: %s", logs.String())
	}

	want := []forumTagRecord{
		{ID: "1", Name: "Back-end", EmojiName: "\U0001F529"},
		{ID: "2", Name: "Remoto", EmojiName: "\U0001F3E0"},
		{ID: "3", Name: "CLT/Efetivo", EmojiName: "\U0001F4BC"},
		{ID: "4", Name: "PJ/Freelancer", EmojiName: "\U0001F91D"},
		{ID: "5", Name: "Est\u00e1gio", EmojiName: "\U0001F393"},
		{ID: "6", Name: "CLT", EmojiID: "99"},
		{ID: "7", Name: "PJ"},
	}
	if !slices.Equal(forum.tags, want) {
		t.Fatalf("forum tags = %+v, want %+v", forum.tags, want)
	}

	postID, err := bot.Publisher().Publish(t.Context(), app.Post{
		Title: "title",
		Body:  "body",
		Tags:  []string{"Back-end", "Remoto", "CLT/Efetivo"},
	})
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if postID != "2001" {
		t.Fatalf("postID = %q, want 2001", postID)
	}
	if !slices.Equal(forum.postedTags, []string{"1", "2", "3"}) {
		t.Fatalf("postedTags = %v, want [1 2 3]", forum.postedTags)
	}
}

func TestStartChangesNothingWhenPortugueseContractTagsAreAlreadyRenamed(t *testing.T) {
	forum := &forumStartRecorder{
		discordRecorder: &discordRecorder{t: t},
		tags: []forumTagRecord{
			{ID: "3", Name: "CLT/Efetivo", EmojiName: "\U0001F4BC"},
			{ID: "4", Name: "PJ/Freelancer", EmojiName: "\U0001F91D"},
			{ID: "5", Name: "Est\u00e1gio", EmojiName: "\U0001F393"},
		},
	}
	bot, logs := newForumBotHarness(t, app.LocalePortuguese, forum)

	if err := bot.Start(t.Context()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if strings.Contains(logs.String(), "cannot rename contract tags") {
		t.Fatalf("unexpected rename error in logs: %s", logs.String())
	}

	if forum.patchCalls != 0 {
		t.Fatalf("patchCalls = %d, want 0", forum.patchCalls)
	}
}

func TestStartLogsFailedContractTagRenameAndKeepsTagsUnchanged(t *testing.T) {
	forum := &forumStartRecorder{
		discordRecorder: &discordRecorder{t: t},
		failPatch:       true,
		tags: []forumTagRecord{
			{ID: "3", Name: "Empregado", EmojiName: "\U0001F4BC"},
			{ID: "4", Name: "Contratado", EmojiName: "\U0001F91D"},
		},
	}
	bot, logs := newForumBotHarness(t, app.LocalePortuguese, forum)

	if err := bot.Start(t.Context()); err != nil {
		t.Fatalf("Start: %v", err)
	}

	logOutput := logs.String()
	if !strings.Contains(logOutput, "Empregado") || !strings.Contains(logOutput, "Contratado") || !strings.Contains(logOutput, "boom") {
		t.Fatalf("logs = %q, want Empregado, Contratado and error", logOutput)
	}
	if len(forum.tags) != 2 || forum.tags[0].Name != "Empregado" || forum.tags[1].Name != "Contratado" {
		t.Fatalf("forum tags = %+v, want unchanged", forum.tags)
	}
}

func cloudJob(t *testing.T) domain.Job {
	t.Helper()
	language, err := domain.NewContentLanguage("en")
	if err != nil {
		t.Fatalf("NewContentLanguage: %v", err)
	}
	job, err := domain.NewJob(domain.JobCandidate{
		Title: "Cloud Engineer", Company: "Acme", SourceName: "fixture",
		SourceURL: "https://jobs.example/cloud", Area: domain.AreaCloud,
		Language: language, PublishedAt: time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	return job
}

func TestStartRenamesTheDevOpsTagInPlaceAndACloudJobIsPublishedWithIt(t *testing.T) {
	for _, locale := range []string{app.LocaleEnglish, app.LocalePortuguese} {
		t.Run(locale, func(t *testing.T) {
			forum := &forumStartRecorder{
				discordRecorder: &discordRecorder{t: t},
				tags: []forumTagRecord{
					{ID: "1", Name: "DevOps", EmojiName: "\U0001F680"},
					{ID: "2", Name: "Cloud", EmojiName: "\u26C5"},
				},
			}
			bot, logs := newForumBotHarness(t, locale, forum)

			if err := bot.Start(t.Context()); err != nil {
				t.Fatalf("Start: %v", err)
			}

			want := []forumTagRecord{
				{ID: "1", Name: "DevOps / Cloud / SRE", EmojiName: "\U0001F680"},
				{ID: "2", Name: "Cloud", EmojiName: "\u26C5"},
			}
			if !slices.Equal(forum.tags, want) {
				t.Fatalf("forum tags = %+v, want %+v (logs %s)", forum.tags, want, logs.String())
			}
			renderer, err := app.NewPostRenderer(bundles(t)[locale])
			if err != nil {
				t.Fatalf("NewPostRenderer: %v", err)
			}
			post, err := renderer.Render(cloudJob(t), domain.LanguageEvaluation{})
			if err != nil {
				t.Fatalf("Render: %v", err)
			}
			if postID, err := bot.Publisher().Publish(t.Context(), post); err != nil || postID != "2001" {
				t.Fatalf("Publish = %q, %v; want the post 2001", postID, err)
			}
			if !slices.Equal(forum.postedTags, []string{"1"}) {
				t.Fatalf("postedTags = %v, want the renamed tag [1]", forum.postedTags)
			}
		})
	}
}

func TestStartLogsAFailedDevOpsTagRenameAndKeepsTheTags(t *testing.T) {
	forum := &forumStartRecorder{
		discordRecorder: &discordRecorder{t: t},
		failPatch:       true,
		tags:            []forumTagRecord{{ID: "1", Name: "DevOps", EmojiName: "\U0001F680"}},
	}
	bot, logs := newForumBotHarness(t, app.LocaleEnglish, forum)

	if err := bot.Start(t.Context()); err != nil {
		t.Fatalf("Start: %v", err)
	}

	if out := logs.String(); !strings.Contains(out, "DevOps") || !strings.Contains(out, "boom") {
		t.Fatalf("logs = %q, want the tag DevOps and the error", out)
	}
	if len(forum.tags) != 1 || forum.tags[0].Name != "DevOps" {
		t.Fatalf("forum tags = %+v, want unchanged", forum.tags)
	}
}

func TestStartDoesNotRenameContractTagsInEnglishLocale(t *testing.T) {
	forum := &forumStartRecorder{
		discordRecorder: &discordRecorder{t: t},
		tags: []forumTagRecord{
			{ID: "3", Name: "Empregado", EmojiName: "\U0001F4BC"},
		},
	}
	bot, logs := newForumBotHarness(t, app.LocaleEnglish, forum)

	if err := bot.Start(t.Context()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if strings.Contains(logs.String(), "cannot rename contract tags") {
		t.Fatalf("unexpected rename error in logs: %s", logs.String())
	}

	if forum.patchCalls != 0 {
		t.Fatalf("patchCalls = %d, want 0", forum.patchCalls)
	}
}

func TestBotStartDeliversPendingDMsAndStopsOnClose(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	queue := &workerQueue{
		entries: []app.PendingDM{
			{UserID: "12345", Fingerprint: "fp1", Title: "Senior Go", ThreadID: "777", CreatedAt: now},
		},
	}
	delivered := make(chan dmMessageCall, 1)
	dmSrv := &dmServer{t: t}
	rec := &discordRecorder{t: t}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/users/@me/channels" || strings.HasSuffix(r.URL.Path, "/messages") {
			dmSrv.ServeHTTP(w, r)
			if strings.HasSuffix(r.URL.Path, "/messages") {
				for _, m := range dmSrv.messages() {
					delivered <- m
				}
			}
			return
		}
		rec.ServeHTTP(w, r)
	})
	srv := testkit.NewServer(t, handler)
	gw := &orderedGateway{order: &orderLog{}}
	create := func(_ string, _ gateway.EventHandlerFunc, _ gateway.CloseHandlerFunc, _ ...gateway.ConfigOpt) gateway.Gateway {
		return gw
	}
	var notifier app.DMNotifier
	passEnded := make(chan struct{}, 1)
	bot, err := discord.NewBot(
		t.Context(),
		botConfig(),
		setupStore(t, app.LocaleEnglish),
		bundles(t),
		testkit.TagEmoji(t),
		slog.New(slog.DiscardHandler),
		discord.WithRESTURL(srv.URL),
		discord.WithGateway(create),
		discord.WithClock(testkit.NewFakeClock(now)),
		discord.WithPendingDMStore(queue),
		discord.WithDMWait(func(context.Context, time.Duration) error { return nil }),
		discord.WithOnDMNotifier(func(n app.DMNotifier) { notifier = n }),
		discord.WithOnDMsDelivered(func() { passEnded <- struct{}{} }),
	)
	if err != nil || notifier == nil {
		t.Fatalf("NewBot = (%v, %v), notifier = %v", bot, err, notifier)
	}
	if err := bot.Start(t.Context()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer bot.Close(t.Context())

	select {
	case msg := <-delivered:
		text := msg.containerText(t)
		if !strings.Contains(text, "Senior Go") || !strings.Contains(text, app.ForumPostLink("1", "777")) {
			t.Fatalf("DM text = %q, want title and link", text)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for DM delivery on bot.Start")
	}
	select {
	case <-passEnded:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for the end of the delivery")
	}
}

func TestBotRoutesNotifySlashAndComponentEventsAndSendsConfirmDM(t *testing.T) {
	dmSrv := &dmServer{t: t}
	rec := &discordRecorder{t: t}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/users/@me/channels" || strings.HasSuffix(r.URL.Path, "/messages") {
			dmSrv.ServeHTTP(w, r)
			return
		}
		rec.ServeHTTP(w, r)
	})
	srv := testkit.NewServer(t, handler)
	gw := &orderedGateway{order: &orderLog{}}
	var captured gateway.EventHandlerFunc
	create := func(_ string, h gateway.EventHandlerFunc, _ gateway.CloseHandlerFunc, _ ...gateway.ConfigOpt) gateway.Gateway {
		captured = h
		return gw
	}
	filters := testkit.NewFakeMemberFilterStore()
	logs := &syncBuffer{}
	bot, err := discord.NewBot(
		t.Context(),
		botConfig(),
		setupStore(t, app.LocalePortuguese),
		bundles(t),
		testkit.TagEmoji(t),
		slog.New(slog.NewTextHandler(logs, nil)),
		discord.WithRESTURL(srv.URL),
		discord.WithGateway(create),
		discord.WithMemberFilterStore(filters),
		discord.WithLanguagePolicy(testNotifyPolicy(t)),
		discord.WithSources(testNotifySources()),
	)
	if err != nil {
		t.Fatalf("NewBot: %v", err)
	}
	if err := bot.Start(t.Context()); err != nil {
		t.Fatalf("Start: %v", err)
	}

	setPayload := fmt.Sprintf(`{
	  "id": "%d", "application_id": "%d", "type": 2, "token": "%s",
	  "version": 1, "guild_id": "1", "channel_id": "2", "locale": "en-US",
	  "member": {"user": {"id": "42", "username": "dan", "discriminator": "0"}, "roles": [], "permissions": "0"},
	  "data": {"id": "600", "name": "notificar", "type": 1, "options": [{"type": 1, "name": "definir", "options": []}]}
	}`, interactionID, applicationID, interactionTok)
	var setEvent gateway.EventInteractionCreate
	if err := json.Unmarshal([]byte(setPayload), &setEvent); err != nil {
		t.Fatalf("decode set event: %v", err)
	}
	captured(gw, gateway.EventTypeInteractionCreate, 1, setEvent)

	compPayload := fmt.Sprintf(`{
	  "id": "%d", "application_id": "%d", "type": 3, "token": "%s",
	  "version": 1, "guild_id": "1", "channel_id": "2", "locale": "en-US",
	  "member": {"user": {"id": "42", "username": "dan", "discriminator": "0"}, "roles": [], "permissions": "0"},
	  "data": {"component_type": 3, "custom_id": "notify:set:areas", "values": ["backend"]}
	}`, interactionID, applicationID, interactionTok)
	var compEvent gateway.EventInteractionCreate
	if err := json.Unmarshal([]byte(compPayload), &compEvent); err != nil {
		t.Fatalf("decode component event: %v", err)
	}
	captured(gw, gateway.EventTypeInteractionCreate, 2, compEvent)
	bot.Close(t.Context())

	if len(dmSrv.messages()) != 1 {
		t.Fatalf("confirm DMs = %d, want 1", len(dmSrv.messages()))
	}
	gotFilter, found, err := filters.ReadFilter(t.Context(), "42")
	if err != nil || !found || !slices.Equal(gotFilter.Areas, []domain.Area{domain.AreaBackend}) {
		t.Fatalf("stored filter = (%+v, %v, %v)", gotFilter, found, err)
	}
}

type roleCleanupRecorder struct {
	*discordRecorder
	mu      sync.Mutex
	deleted []string
	failIDs map[string]int
}

func (r *roleCleanupRecorder) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	prefix := "/guilds/1/roles/"
	if req.Method == http.MethodDelete && strings.Contains(req.URL.Path, prefix) {
		id := req.URL.Path[strings.LastIndex(req.URL.Path, "/")+1:]
		r.mu.Lock()
		status := r.failIDs[id]
		if status == 0 {
			r.deleted = append(r.deleted, id)
		}
		r.mu.Unlock()
		if status != 0 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			r.check(json.NewEncoder(w).Encode(map[string]any{"code": 50013, "message": "Missing Permissions"}))
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	r.discordRecorder.ServeHTTP(w, req)
}

func (r *roleCleanupRecorder) deletedRoles() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.deleted)
}

func seedRoleRecord(t *testing.T, store *testkit.FakeSetupRecords, kind app.RoleKind, value, id string) {
	t.Helper()
	record, err := app.NewRoleRecord(kind, value, id)
	if err != nil {
		t.Fatalf("NewRoleRecord: %v", err)
	}
	if err := store.AddRole(t.Context(), record); err != nil {
		t.Fatalf("AddRole: %v", err)
	}
}

func TestBotStartDeletesRecordedRolesAndDropsRecordsWithoutTouchingOthers(t *testing.T) {
	store := setupStore(t, app.LocaleEnglish)
	seedRoleRecord(t, store, app.RoleKindArea, "backend", "9001")
	seedRoleRecord(t, store, app.RoleKindLevel, "senior", "9002")
	rec := &roleCleanupRecorder{discordRecorder: &discordRecorder{t: t}}
	srv := testkit.NewServer(t, rec)
	gw := &orderedGateway{order: &orderLog{}}
	bot, err := discord.NewBot(
		t.Context(),
		botConfig(),
		store,
		bundles(t),
		testkit.TagEmoji(t),
		slog.New(slog.DiscardHandler),
		discord.WithRESTURL(srv.URL),
		discord.WithGateway(func(_ string, _ gateway.EventHandlerFunc, _ gateway.CloseHandlerFunc, _ ...gateway.ConfigOpt) gateway.Gateway {
			return gw
		}),
	)
	if err != nil {
		t.Fatalf("NewBot: %v", err)
	}
	defer bot.Close(t.Context())

	if err := bot.Start(t.Context()); err != nil {
		t.Fatalf("Start: %v", err)
	}

	if got := rec.deletedRoles(); !slices.Equal(got, []string{"9001", "9002"}) {
		t.Fatalf("deleted roles = %v, want [9001 9002]", got)
	}
	remaining, err := store.ListRoles(t.Context())
	if err != nil {
		t.Fatalf("ListRoles: %v", err)
	}
	if len(remaining) != 0 {
		t.Fatalf("remaining records = %+v, want empty", remaining)
	}
}

func TestBotStartKeepsFailedRoleRecordKeepsRunningAndRetriesOnNextStart(t *testing.T) {
	store := setupStore(t, app.LocaleEnglish)
	seedRoleRecord(t, store, app.RoleKindArea, "backend", "9001")
	seedRoleRecord(t, store, app.RoleKindLevel, "senior", "9002")
	rec := &roleCleanupRecorder{
		discordRecorder: &discordRecorder{t: t},
		failIDs:         map[string]int{"9001": http.StatusForbidden},
	}
	srv := testkit.NewServer(t, rec)
	gw := &orderedGateway{order: &orderLog{}}
	logs := &syncBuffer{}
	bot, err := discord.NewBot(
		t.Context(),
		botConfig(),
		store,
		bundles(t),
		testkit.TagEmoji(t),
		slog.New(slog.NewTextHandler(logs, nil)),
		discord.WithRESTURL(srv.URL),
		discord.WithGateway(func(_ string, _ gateway.EventHandlerFunc, _ gateway.CloseHandlerFunc, _ ...gateway.ConfigOpt) gateway.Gateway {
			return gw
		}),
	)
	if err != nil {
		t.Fatalf("NewBot: %v", err)
	}
	defer bot.Close(t.Context())

	if err := bot.Start(t.Context()); err != nil {
		t.Fatalf("first Start = %v, want bot to keep running", err)
	}
	if got := rec.deletedRoles(); !slices.Equal(got, []string{"9002"}) {
		t.Fatalf("deleted on first start = %v, want [9002]", got)
	}
	remaining, err := store.ListRoles(t.Context())
	if err != nil {
		t.Fatalf("ListRoles: %v", err)
	}
	if len(remaining) != 1 || remaining[0].ID != "9001" {
		t.Fatalf("remaining = %+v, want only 9001", remaining)
	}
	if !strings.Contains(logs.String(), "9001") {
		t.Fatalf("logs = %q, want failed role id logged", logs.String())
	}

	rec.mu.Lock()
	delete(rec.failIDs, "9001")
	rec.mu.Unlock()

	if err := bot.Start(t.Context()); err != nil {
		t.Fatalf("second Start: %v", err)
	}
	if got := rec.deletedRoles(); !slices.Equal(got, []string{"9002", "9001"}) {
		t.Fatalf("deleted after retry = %v, want [9002 9001]", got)
	}
	remaining, err = store.ListRoles(t.Context())
	if err != nil {
		t.Fatalf("ListRoles after retry: %v", err)
	}
	if len(remaining) != 0 {
		t.Fatalf("remaining after retry = %+v, want empty", remaining)
	}
}

type guideBotRecorder struct {
	*discordRecorder
	order *orderLog
	mu    sync.Mutex
	posts int
	pins  int
}

func (g *guideBotRecorder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/channels/1000":
		g.order.add("rename-tags-read")
		w.Header().Set("Content-Type", "application/json")
		g.check(json.NewEncoder(w).Encode(map[string]any{
			"id": "1000", "type": 15, "name": "vagas",
			"available_tags": []forumTagRecord{
				{ID: "3", Name: "Empregado", EmojiName: "\U0001F4BC"},
			},
		}))
	case r.Method == http.MethodPatch && r.URL.Path == "/channels/1000":
		g.order.add("rename-tags-write")
		w.Header().Set("Content-Type", "application/json")
		g.check(json.NewEncoder(w).Encode(map[string]any{
			"id": "1000", "type": 15, "name": "vagas",
			"available_tags": []forumTagRecord{
				{ID: "3", Name: "CLT/Efetivo", EmojiName: "\U0001F4BC"},
			},
		}))
	case r.Method == http.MethodPost && r.URL.Path == "/channels/1000/threads":
		g.order.add("guide-create")
		g.mu.Lock()
		g.posts++
		g.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		g.check(json.NewEncoder(w).Encode(map[string]any{
			"id": "3001", "type": 11, "name": "guide", "parent_id": "1000",
		}))
	case r.Method == http.MethodPatch && r.URL.Path == "/channels/3001":
		g.order.add("guide-pin")
		g.mu.Lock()
		g.pins++
		g.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		g.check(json.NewEncoder(w).Encode(map[string]any{
			"id": "3001", "type": 11, "name": "guide", "parent_id": "1000", "flags": 2,
		}))
	default:
		g.discordRecorder.ServeHTTP(w, r)
	}
}

func TestBotStartCreatesAndPinsGuideAfterTagRenamesAndBeforeCollection(t *testing.T) {
	store := setupStore(t, app.LocalePortuguese)
	order := &orderLog{}
	rec := &guideBotRecorder{discordRecorder: &discordRecorder{t: t}, order: order}
	srv := testkit.NewServer(t, rec)
	gw := &orderedGateway{order: order}
	bot, err := discord.NewBot(
		t.Context(),
		botConfig(),
		store,
		bundles(t),
		testkit.TagEmoji(t),
		slog.New(slog.DiscardHandler),
		discord.WithRESTURL(srv.URL),
		discord.WithGateway(func(_ string, _ gateway.EventHandlerFunc, _ gateway.CloseHandlerFunc, _ ...gateway.ConfigOpt) gateway.Gateway {
			return gw
		}),
	)
	if err != nil {
		t.Fatalf("NewBot: %v", err)
	}
	defer bot.Close(t.Context())

	if err := bot.Start(t.Context()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	order.add("collection")

	want := []string{
		"open", "rename-tags-read", "rename-tags-read", "rename-tags-write", "rename-tags-read",
		"guide-create", "guide-pin", "collection",
	}
	if got := order.all(); !slices.Equal(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
	record, found, err := store.ReadSetup(t.Context())
	if err != nil || !found || record.GuideThreadID != "3001" || record.GuideTextHash == "" {
		t.Fatalf("record = (%+v, %v, %v), want GuideThreadID 3001 and hash", record, found, err)
	}
}
