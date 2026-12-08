package main

import (
	"context"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"vacant/internal/adapters/config"
	"vacant/internal/adapters/logging"
)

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
	return run(ctx, args, lookup, stdout)
}

func newLogger(w io.Writer, level slog.Leveler, cfg config.Config) *slog.Logger {
	return logging.New(w, level, cfg.DiscordToken.Reveal())
}

func run(
	ctx context.Context,
	_ []string,
	lookup func(string) (string, bool),
	stdout io.Writer,
) int {
	cfg, err := config.Load(lookup)
	if err != nil {
		logging.New(stdout, slog.LevelError).Error("invalid config", "error", err)
		return 1
	}

	log := newLogger(stdout, slog.LevelInfo, cfg)
	log.InfoContext(ctx, "bot starting")
	<-ctx.Done()
	log.Info("bot stopped")
	return 0
}
