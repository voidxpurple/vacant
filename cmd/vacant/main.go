package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"vacant/internal/adapters/config"
	"vacant/internal/adapters/discord"
	"vacant/internal/adapters/httpserver"
	"vacant/internal/adapters/locale"
	"vacant/internal/adapters/logging"
	"vacant/internal/adapters/scheduler"
	"vacant/internal/adapters/storage"
	"vacant/internal/app"
)

const envDatabasePath = "DATABASE_PATH"

var version = "dev"

type serveFunc func(
	ctx context.Context,
	cfg config.Config,
	store app.RecordStore,
	bundles map[string]app.Messages,
	emoji app.TagEmoji,
	log *slog.Logger,
	opts ...discord.BotOption,
) error

func loadTexts() (map[string]app.Messages, app.TagEmoji, error) {
	bundles := map[string]app.Messages{}
	var emoji app.TagEmoji
	for _, name := range []string{app.LocaleEnglish, app.LocalePortuguese} {
		messages, table, err := locale.LoadTexts(name)
		if err != nil {
			return nil, app.TagEmoji{}, fmt.Errorf("load the %s texts: %w", name, err)
		}
		bundles[name], emoji = messages, table
	}
	return bundles, emoji, nil
}

func main() {
	os.Exit(runWithSignals(os.Args[1:], os.LookupEnv, os.Stdout))
}

func runWithSignals(
	args []string,
	lookup func(string) (string, bool),
	stdout io.Writer,
) int {
	ctx, stop := signal.NotifyContext(
		context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if len(args) > 0 && args[0] == leverReportCommand {
		return runLeverReport(ctx, args[1:], productionLeverReportDeps(), stdout, os.Stderr)
	}
	if len(args) > 0 && args[0] == healthcheckCommand {
		return runHealthcheckCommand(ctx, stdout, os.Stderr)
	}
	return run(ctx, args, lookup, stdout, discord.Serve)
}

func newLogger(w io.Writer, level slog.Leveler, cfg config.Config) *slog.Logger {
	return logging.New(w, level,
		cfg.DiscordToken.Reveal(),
		cfg.B2KeyID.Reveal(),
		cfg.B2ApplicationKey.Reveal(),
	)
}

func run(
	ctx context.Context,
	args []string,
	lookup func(string) (string, bool),
	stdout io.Writer,
	serve serveFunc,
) int {
	return runWith(ctx, args, lookup, stdout, serve, defaultCollectionRuntime())
}

type collectionRuntime struct {
	Entries     []sourceEntry
	Clock       app.Clock
	Sleep       scheduler.Sleep
	DayWait     app.DayWait
	Random      scheduler.Random
	Starter     func(context.Context, collectionDeps) error
	HealthAddr  string
	HTTPServe   func(context.Context, string, *app.Health, *slog.Logger) error
	B2AuthURL   string
	B2Transport http.RoundTripper
	BackupClock app.Clock
	BackupSleep scheduler.Sleep
}

func defaultCollectionRuntime() collectionRuntime {
	return collectionRuntime{
		Entries:    approvedSources(),
		Clock:      systemClock{},
		Sleep:      scheduler.SleepContext,
		Random:     rand.Float64,
		Starter:    startCollection,
		HealthAddr: ":" + healthPort,
		HTTPServe:  httpserver.Serve,
	}
}

type deferredProbe struct {
	name  string
	mu    sync.RWMutex
	probe app.Probe
}

func (p *deferredProbe) Name() string { return p.name }

func (p *deferredProbe) Set(probe app.Probe) {
	p.mu.Lock()
	p.probe = probe
	p.mu.Unlock()
}

func (p *deferredProbe) Check(ctx context.Context) error {
	p.mu.RLock()
	probe := p.probe
	p.mu.RUnlock()
	if probe == nil {
		return errors.New("discord session is not initialized")
	}
	if err := probe.Check(ctx); err != nil {
		return fmt.Errorf("check %s: %w", p.name, err)
	}
	return nil
}

func runWith(
	ctx context.Context,
	_ []string,
	lookup func(string) (string, bool),
	stdout io.Writer,
	serve serveFunc,
	runtime collectionRuntime,
) int {
	cfg, err := config.Load(lookup)
	if err != nil {
		logging.New(stdout, slog.LevelError).Error("invalid config", "error", err)
		return 1
	}

	log := newLogger(stdout, slog.LevelInfo, cfg)
	bundles, emoji, err := loadTexts()
	if err != nil {
		log.ErrorContext(ctx, "cannot load the message bundles and the tag emoji table", "error", err)
		return 1
	}

	policy, err := config.LoadLanguagePolicy(ctx, languagePolicyPath)
	if err != nil {
		log.ErrorContext(ctx, "cannot load the language policy", "error", err)
		return 1
	}

	if removed := config.RemovedVariables(lookup); len(removed) > 0 {
		log.WarnContext(ctx, "removed variables are set and not used", "variables", removed)
	}

	clock := runtime.Clock
	if clock == nil {
		clock = systemClock{}
	}
	uploadBackup := prepareOffHostBackups(ctx, cfg, runtime, clock, log)

	db, err := storage.Open(ctx, storage.DSN(cfg.DatabasePath))
	if err != nil {
		log.ErrorContext(ctx, "cannot open the database", "variable", envDatabasePath, "error", err)
		return 1
	}
	defer func() {
		if err := db.Close(); err != nil {
			log.ErrorContext(ctx, "cannot close the database", "error", err)
		}
	}()

	requests := newSnapshotRequests()
	records := triggeringRecords{SetupRecords: storage.NewSetupRecords(db), request: requests.request}
	repository := storage.NewJobRepository(db, clock)
	memberFilters := storage.NewMemberFilterRepository(db, clock)
	savedFilters := triggeringFilters{MemberFilterRepository: memberFilters, request: requests.request}
	onRun := collectionTrigger(ctx, repository, log, requests.request)
	var dmNotifier app.DMNotifier
	var resultLog app.ResultLogWriter
	stopSummaries := func() {}
	defer func() { stopSummaries() }()
	collect := discord.WithStarted(func(ctx context.Context, publisher app.Publisher, gone app.GonePoster) {
		stopSummaries = startNotificationSummaries(ctx, summaryDeps{
			Filters:   memberFilters,
			Setup:     records,
			Bundles:   bundles,
			ResultLog: resultLog,
			Clock:     clock,
			Wait:      runtime.DayWait,
			Log:       log,
		})
		err := runtime.Starter(ctx, collectionDeps{
			Setup:      records,
			Bundles:    bundles,
			Repository: repository,
			Publisher:  publisher,
			Entries:    runtime.Entries,
			Clock:      clock,
			Sleep:      runtime.Sleep,
			Random:     runtime.Random,
			LastRuns:   storage.NewCollectionRuns(db),
			Log:        log,

			GonePoster:          gone,
			GoneAfterMissedRuns: cfg.GoneAfterMissedRuns,
			DMNotifier:          dmNotifier,
			ResultLog:           resultLog,
			OnRun:               onRun,
		})
		if err != nil {
			log.ErrorContext(ctx, "collection stopped", "error", err)
		}
	})

	backups := backupDeps{
		DB:       db,
		Dir:      backupDir(cfg.DatabasePath),
		Interval: backupInterval,
		Keep:     backupKeep,
		Clock:    runtime.BackupClock,
		Sleep:    runtime.BackupSleep,
		Log:      log,
		Upload:   uploadBackup,
		Requests: requests,
		Signal:   ctx.Done(),
	}
	if backups.Clock == nil {
		backups.Clock = systemClock{}
	}
	if backups.Sleep == nil {
		backups.Sleep = scheduler.SleepContext
	}
	stopBackups := scheduler.Background(ctx, func(ctx context.Context) error {
		return runBackups(ctx, backups)
	}, func(err error) {
		reportBackupStop(ctx, log, err)
	})
	defer stopBackups()

	discordProbe := &deferredProbe{name: "discord"}
	health := app.NewHealth(discordProbe, storage.NewProbe(db))
	if runtime.HTTPServe != nil {
		stopHTTP := scheduler.Background(ctx, func(ctx context.Context) error {
			return runtime.HTTPServe(ctx, runtime.HealthAddr, health, log)
		}, func(err error) {
			log.ErrorContext(ctx, "health server stopped", "error", err)
		})
		defer stopHTTP()
	}

	log.InfoContext(ctx, "bot starting")
	if err := serve(ctx, cfg, records, bundles, emoji, log, collect,
		discord.WithSearchRepository(repository),
		discord.WithMemberFilterStore(savedFilters),
		discord.WithOnDMsDelivered(requests.request),
		discord.WithSources(sourceOptions(runtime.Entries)),
		discord.WithLanguagePolicy(policy),
		discord.WithClock(clock),
		discord.WithPendingDMStore(memberFilters),
		discord.WithOnDMNotifier(func(n app.DMNotifier) { dmNotifier = n }),
		discord.WithOnResultLog(func(w app.ResultLogWriter) { resultLog = w }),
		discord.WithProbe(discordProbe.Set)); err != nil {
		log.ErrorContext(ctx, "bot failed", "error", err)
		return 1
	}
	log.Info("bot stopped")
	return 0
}
