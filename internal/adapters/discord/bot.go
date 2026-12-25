package discord

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"vacant/internal/adapters/config"
	"vacant/internal/app"
	"vacant/internal/domain"
)

const (
	publishAttempts = 3
	publishBackoff  = time.Second
	shutdownTimeout = 10 * time.Second
	dmSendPace      = 25 * time.Millisecond
	dmRetryInterval = 30 * time.Second
)

var ErrReadApplication = errors.New("GET /applications/@me failed")

type botSettings struct {
	restOpts       []rest.ClientConfigOpt
	create         gateway.CreateFunc
	started        func(ctx context.Context, publisher app.Publisher, gone app.GonePoster)
	onProbe        func(app.Probe)
	search         app.SearchRepository
	clock          app.Clock
	pendingDMs     app.PendingDMStore
	memberFilters  app.MemberFilterStore
	languagePolicy domain.LanguagePolicy
	sources        []app.SourceOption
	dmWait         Wait
	onDMNotifier   func(app.DMNotifier)
	onDMsDelivered func()
	logWait        Wait
	onResultLog    func(app.ResultLogWriter)
	startWait      Wait
}

func WithStartWait(wait Wait) BotOption {
	return func(s *botSettings) { s.startWait = wait }
}

type BotOption func(*botSettings)

func WithSearchRepository(repository app.SearchRepository) BotOption {
	return func(s *botSettings) { s.search = repository }
}

func WithClock(clock app.Clock) BotOption {
	return func(s *botSettings) { s.clock = clock }
}

func WithPendingDMStore(store app.PendingDMStore) BotOption {
	return func(s *botSettings) { s.pendingDMs = store }
}

func WithMemberFilterStore(store app.MemberFilterStore) BotOption {
	return func(s *botSettings) { s.memberFilters = store }
}

func WithLanguagePolicy(policy domain.LanguagePolicy) BotOption {
	return func(s *botSettings) { s.languagePolicy = policy }
}

func WithSources(sources []app.SourceOption) BotOption {
	return func(s *botSettings) { s.sources = sources }
}

func WithDMWait(wait Wait) BotOption {
	return func(s *botSettings) { s.dmWait = wait }
}

func WithOnDMNotifier(onDMNotifier func(app.DMNotifier)) BotOption {
	return func(s *botSettings) { s.onDMNotifier = onDMNotifier }
}

func WithOnDMsDelivered(onDMsDelivered func()) BotOption {
	return func(s *botSettings) { s.onDMsDelivered = onDMsDelivered }
}

func WithLogWait(wait Wait) BotOption {
	return func(s *botSettings) { s.logWait = wait }
}

func WithOnResultLog(onResultLog func(app.ResultLogWriter)) BotOption {
	return func(s *botSettings) { s.onResultLog = onResultLog }
}

func WithStarted(started func(ctx context.Context, publisher app.Publisher, gone app.GonePoster)) BotOption {
	return func(s *botSettings) { s.started = started }
}

func WithProbe(onProbe func(app.Probe)) BotOption {
	return func(s *botSettings) { s.onProbe = onProbe }
}

func WithRESTURL(url string) BotOption {
	return func(s *botSettings) { s.restOpts = append(s.restOpts, rest.WithURL(url)) }
}

func WithGateway(create gateway.CreateFunc) BotOption {
	return func(s *botSettings) { s.create = create }
}

type restRateLimiter struct {
	inner rest.RateLimiter
}

func (l restRateLimiter) MaxRetries() int { return l.inner.MaxRetries() }

func (l restRateLimiter) Close(ctx context.Context) { l.inner.Close(ctx) }

func (l restRateLimiter) Wait(ctx context.Context, endpoint *rest.CompiledEndpoint) error {
	if err := l.inner.Wait(ctx, endpoint); err != nil {
		return fmt.Errorf("wait for the discord rate limit: %w", err)
	}
	return nil
}

func (l restRateLimiter) Unlock(endpoint *rest.CompiledEndpoint, rs *http.Response) error {
	if rs != nil && rs.StatusCode == http.StatusTooManyRequests && rs.Header.Get("X-RateLimit-Bucket") == "" {
		// why: restore disgo 0.20 behavior by ignoring 429s without X-RateLimit-Bucket
		rs = nil
	}
	if err := l.inner.Unlock(endpoint, rs); err != nil {
		return fmt.Errorf("unlock the discord rate limit: %w", err)
	}
	return nil
}

func NewREST(token string, opts ...rest.ClientConfigOpt) rest.Rest {
	limiter := restRateLimiter{inner: rest.NewRateLimiter(rest.WithMaxRetries(0))}
	limited := append([]rest.ClientConfigOpt{rest.WithRateLimiter(limiter)}, opts...)
	return rest.New(rest.NewClient(token, limited...))
}

type Bot struct {
	session      *Session
	commands     *Commands
	publisher    *ForumPublisher
	gonePoster   *GonePoster
	logWriter    *LogWriter
	logWorker    *LogWorker
	dmWorker     *DMWorker
	cleanupRoles *app.CleanupRoles
	guidePost    *app.GuidePost
	cancelWorker context.CancelFunc
	started      func(ctx context.Context, publisher app.Publisher, gone app.GonePoster)
	log          *slog.Logger
	locale       string
	guildID      string
	startWait    Wait
	tags         app.TagForum
	tagNames     app.TagNames
	runCtx       context.Context
	inflight     sync.WaitGroup
}

func NewBot(
	ctx context.Context,
	cfg config.Config,
	store app.RecordStore,
	bundles map[string]app.Messages,
	emoji app.TagEmoji,
	log *slog.Logger,
	opts ...BotOption,
) (*Bot, error) {
	settings := botSettings{create: gateway.New}
	for _, opt := range opts {
		opt(&settings)
	}
	record, found, err := store.ReadSetup(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the setup record: %w", err)
	}
	locale, guildID := app.LocaleEnglish, ""
	if found {
		locale, guildID = record.Locale, record.GuildID
	}
	if _, ok := bundles[locale]; !ok {
		return nil, fmt.Errorf("no message bundle for the locale %q", locale)
	}
	renderers, err := app.RecordedPostRenderer(store, bundles)
	if err != nil {
		return nil, fmt.Errorf("start the bot: %w", err)
	}
	client := NewREST(cfg.DiscordToken.Reveal(), settings.restOpts...)
	startWait := settings.startWait
	if startWait == nil {
		startWait = Sleep
	}
	var application *discord.Application
	err = startRetry{wait: startWait, log: log}.run(ctx, "read the application", func(ctx context.Context) error {
		var readErr error
		application, readErr = client.GetCurrentApplication(rest.WithCtx(ctx))
		if readErr != nil {
			return fmt.Errorf("get the current application: %w", readErr)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrReadApplication, err)
	}
	applicationID := application.ID

	opener, err := NewForumOpener(applicationID, client, client, client)
	if err != nil {
		return nil, fmt.Errorf("forum opener: %w", err)
	}
	creator, err := NewForumCreator(applicationID, client)
	if err != nil {
		return nil, fmt.Errorf("forum creator: %w", err)
	}
	logSetup, err := NewLogForumSetup(applicationID, client, client, client)
	if err != nil {
		return nil, fmt.Errorf("log forum setup: %w", err)
	}
	guildRoles, err := NewGuildRoles(client, RetryPolicy{MaxAttempts: publishAttempts, Backoff: publishBackoff}, Sleep)
	if err != nil {
		return nil, fmt.Errorf("guild roles: %w", err)
	}
	cleanupRoles, err := app.NewCleanupRoles(store, guildRoles, log)
	if err != nil {
		return nil, fmt.Errorf("cleanup roles: %w", err)
	}
	guideForum, err := NewGuideForum(applicationID, client, client, client, client,
		RetryPolicy{MaxAttempts: publishAttempts, Backoff: publishBackoff}, Sleep)
	if err != nil {
		return nil, fmt.Errorf("guide forum: %w", err)
	}
	guidePost, err := app.NewGuidePost(store, guideForum, bundles, log)
	if err != nil {
		return nil, fmt.Errorf("guide post: %w", err)
	}
	setupForum, err := app.NewSetupForum(store, opener, creator, bundles, emoji,
		app.WithLogForumSetup(logSetup), app.WithGuidePost(guidePost))
	if err != nil {
		return nil, fmt.Errorf("setup: %w", err)
	}
	registrar := &lateRegistrar{}
	setup := NewSetupCommand(setupForum, registrar)
	preview := RequireSetup(store, NewPreviewCommand(app.NewPreviewPost(renderers)))
	dmClient, err := NewDMClient(client, client)
	if err != nil {
		return nil, fmt.Errorf("DM client: %w", err)
	}
	allCommands := []Command{setup, preview}
	if settings.memberFilters != nil {
		notify, err := app.NewNotify(
			settings.memberFilters, dmClient, bundles, settings.languagePolicy, settings.sources, log)
		if err != nil {
			return nil, fmt.Errorf("notify: %w", err)
		}
		notifyCommands, err := NewNotifyCommands(notify, bundles)
		if err != nil {
			return nil, fmt.Errorf("notify commands: %w", err)
		}
		for _, command := range notifyCommands {
			allCommands = append(allCommands, RequireSetup(store, command))
		}
	}
	if settings.search != nil {
		searchCommand, err := NewSearchCommand(app.NewSearchJobs(settings.search), settings.clock, bundles)
		if err != nil {
			return nil, fmt.Errorf("search command: %w", err)
		}
		allCommands = append(allCommands, RequireSetup(store, searchCommand))
	}
	commands, err := NewCommands(applicationID, locale, bundles, client, client, allCommands...)
	if err != nil {
		return nil, fmt.Errorf("commands: %w", err)
	}
	registrar.commands = commands
	publisher, err := NewForumPublisher(store, client, client,
		RetryPolicy{MaxAttempts: publishAttempts, Backoff: publishBackoff}, Sleep, log)
	if err != nil {
		return nil, fmt.Errorf("forum publisher: %w", err)
	}
	gonePoster, err := NewGonePoster(renderers, client,
		RetryPolicy{MaxAttempts: publishAttempts, Backoff: publishBackoff}, Sleep)
	if err != nil {
		return nil, fmt.Errorf("gone poster: %w", err)
	}
	logWait := settings.logWait
	if logWait == nil {
		logWait = Sleep
	}
	logWriter, err := NewLogWriter(store, store, client, client, logWait, log)
	if err != nil {
		return nil, fmt.Errorf("log writer: %w", err)
	}
	logWorker, err := NewLogWorker(logWriter, log)
	if err != nil {
		return nil, fmt.Errorf("log worker: %w", err)
	}
	bot := &Bot{
		commands:     commands,
		publisher:    publisher,
		gonePoster:   gonePoster,
		logWriter:    logWriter,
		logWorker:    logWorker,
		cleanupRoles: cleanupRoles,
		guidePost:    guidePost,
		started:      settings.started,
		log:          log,
		locale:       locale,
		guildID:      guildID,
		startWait:    startWait,
	}
	if settings.onResultLog != nil {
		settings.onResultLog(logWorker)
	}
	if settings.pendingDMs != nil {
		if settings.clock == nil {
			return nil, errors.New("bot needs a clock when pending DM store is configured")
		}
		wait := settings.dmWait
		if wait == nil {
			wait = Sleep
		}
		deliver, err := app.NewDeliverDMs(
			settings.pendingDMs, store, bundles, dmClient, settings.clock, app.DMWait(wait), log,
			app.WithDMPace(dmSendPace), app.WithOnDelivered(settings.onDMsDelivered),
		)
		if err != nil {
			return nil, fmt.Errorf("deliver DMs: %w", err)
		}
		dmWorker, err := NewDMWorker(deliver, dmRetryInterval, wait, log)
		if err != nil {
			return nil, fmt.Errorf("DM worker: %w", err)
		}
		bot.dmWorker = dmWorker
		if settings.onDMNotifier != nil {
			settings.onDMNotifier(dmWorker)
		}
	}
	if found && record.ForumID != "" {
		forumID, err := snowflake.Parse(record.ForumID)
		if err != nil {
			return nil, fmt.Errorf("forum id of the setup record: %w", err)
		}
		forumTags, err := NewForumTags(forumID, client)
		if err != nil {
			return nil, fmt.Errorf("forum tags: %w", err)
		}
		tagNames, err := app.NewTagNames(bundles[locale])
		if err != nil {
			return nil, fmt.Errorf("tag names of locale %q: %w", locale, err)
		}
		bot.tags = forumTags
		bot.tagNames = tagNames
	}
	bot.session = NewSession(cfg.DiscordToken, log, settings.create, WithEventHandler(bot.onEvent))
	if settings.onProbe != nil {
		settings.onProbe(bot.session)
	}
	return bot, nil
}

type lateRegistrar struct {
	commands *Commands
}

func (r *lateRegistrar) Register(ctx context.Context, locale, guildID string) error {
	return r.commands.Register(ctx, locale, guildID)
}

func Serve(
	ctx context.Context,
	cfg config.Config,
	store app.RecordStore,
	bundles map[string]app.Messages,
	emoji app.TagEmoji,
	log *slog.Logger,
	opts ...BotOption,
) error {
	bot, err := NewBot(ctx, cfg, store, bundles, emoji, log, opts...)
	if err != nil {
		return unlessShutdown(ctx, err)
	}
	defer func() {
		closing, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
		defer cancel()
		bot.Close(closing)
	}()
	if err := bot.Start(ctx); err != nil {
		return unlessShutdown(ctx, err)
	}
	var running sync.WaitGroup
	if bot.started != nil {
		running.Add(1)
		go func() {
			defer running.Done()
			bot.RunStarted(ctx)
		}()
	}
	<-ctx.Done()
	running.Wait()
	return nil
}

func unlessShutdown(ctx context.Context, err error) error {
	if ctx.Err() != nil && errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

func (b *Bot) Publisher() app.Publisher { return b.publisher }

func (b *Bot) GonePoster() app.GonePoster { return b.gonePoster }

func (b *Bot) LogWriter() *LogWriter { return b.logWriter }

func (b *Bot) ResultLog() app.ResultLogWriter { return b.logWorker }

func (b *Bot) Probe() app.Probe { return b.session }

func (b *Bot) DMNotifier() app.DMNotifier {
	if b.dmWorker == nil {
		return nil
	}
	return b.dmWorker
}

func (b *Bot) RunStarted(ctx context.Context) {
	if b.started != nil {
		b.started(ctx, b.publisher, b.gonePoster)
	}
}

func (b *Bot) CommandRoots() []string { return b.commands.Roots() }

func (b *Bot) Start(ctx context.Context) error {
	b.runCtx = ctx
	retry := startRetry{wait: b.waitDown, log: b.log}
	if err := retry.run(ctx, "open the gateway", b.session.Connect); err != nil {
		return err
	}
	register := func(ctx context.Context) error {
		return b.commands.Register(ctx, b.locale, b.guildID)
	}
	if err := retry.run(ctx, "register the commands", register); err != nil {
		return fmt.Errorf("register the commands: %w", err)
	}
	b.log.InfoContext(ctx, "discord commands registered")
	b.renameLegacyContractTags(ctx)
	b.renameOperationsTag(ctx)
	b.cleanupLegacyRoles(ctx)
	b.ensureGuidePost(ctx)
	if b.dmWorker != nil || b.logWorker != nil {
		if b.cancelWorker != nil {
			b.cancelWorker()
		}
		workerCtx, cancel := context.WithCancel(ctx)
		b.cancelWorker = cancel
		if b.dmWorker != nil {
			b.inflight.Add(1)
			go func() {
				defer b.inflight.Done()
				b.dmWorker.Run(workerCtx)
			}()
		}
		if b.logWorker != nil {
			b.inflight.Add(1)
			go func() {
				defer b.inflight.Done()
				b.logWorker.Run(workerCtx)
			}()
		}
	}
	return nil
}

func (b *Bot) waitDown(ctx context.Context, d time.Duration) error {
	b.session.holdDown()
	defer b.session.release()
	return b.startWait(ctx, d)
}

func (b *Bot) renameLegacyContractTags(ctx context.Context) {
	if b.tags == nil || b.locale != app.LocalePortuguese {
		return
	}
	if err := app.RenameContractTags(ctx, b.tags, b.tagNames); err != nil {
		var renameErr *app.ContractTagRenameError
		if errors.As(err, &renameErr) {
			b.log.ErrorContext(ctx, "cannot rename contract tags", "tags", renameErr.Tags, "error", renameErr.Err)
			return
		}
		b.log.ErrorContext(ctx, "cannot rename contract tags", "error", err)
	}
}

func (b *Bot) renameOperationsTag(ctx context.Context) {
	if b.tags == nil {
		return
	}
	if err := app.RenameOperationsTag(ctx, b.tags, b.tagNames); err != nil {
		b.log.ErrorContext(ctx, "cannot rename the operations tag", "error", err)
	}
}

func (b *Bot) cleanupLegacyRoles(ctx context.Context) {
	if b.cleanupRoles == nil {
		return
	}
	if err := b.cleanupRoles.Run(ctx); err != nil {
		b.log.ErrorContext(ctx, "cannot delete legacy notification roles", "error", err)
	}
}

func (b *Bot) ensureGuidePost(ctx context.Context) {
	if b.guidePost == nil {
		return
	}
	b.guidePost.Ensure(ctx)
}

func (b *Bot) Close(ctx context.Context) {
	if b.cancelWorker != nil {
		b.cancelWorker()
	}
	b.session.Close(ctx)
	b.inflight.Wait()
}

func (b *Bot) onEvent(eventType gateway.EventType, data gateway.EventData) {
	if eventType != gateway.EventTypeInteractionCreate {
		return
	}
	if call, ok := CallFromEvent(data); ok {
		b.inflight.Add(1)
		go func() {
			defer b.inflight.Done()
			if err := b.commands.Handle(b.runCtx, call); err != nil {
				b.log.ErrorContext(b.runCtx, "command failed", "command", call.Subcommand, "error", err)
			}
		}()
		return
	}
	if auto, ok := AutocompleteFromEvent(data); ok {
		b.inflight.Add(1)
		go func() {
			defer b.inflight.Done()
			if err := b.commands.HandleAutocomplete(b.runCtx, auto); err != nil {
				b.log.ErrorContext(b.runCtx, "autocomplete failed", "command", auto.Subcommand, "error", err)
			}
		}()
		return
	}
	if comp, ok := ComponentFromEvent(data); ok {
		b.inflight.Add(1)
		go func() {
			defer b.inflight.Done()
			if err := b.commands.HandleComponent(b.runCtx, comp); err != nil {
				b.log.ErrorContext(b.runCtx, "component failed", "custom_id", comp.CustomID, "error", err)
			}
		}()
	}
}
