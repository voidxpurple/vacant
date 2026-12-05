// Command vacant is the composition root of the bot.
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

// runWithSignals runs the bot until SIGINT or SIGTERM arrives.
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

// newLogger is a temporary stub without redaction.
func newLogger(w io.Writer, level slog.Leveler, _ config.Config) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level}))
}

// run loads the configuration, builds the logger and blocks until ctx is
// done. It returns the process exit code: zero after a clean shutdown,
// non-zero when the configuration is invalid.
func run(
	ctx context.Context,
	_ []string,
	lookup func(string) (string, bool),
	stdout io.Writer,
) int {
	cfg, err := config.Load(lookup)
	if err != nil {
		// The error names the variable and never holds a value.
		logging.New(stdout, slog.LevelError).Error("invalid config", "error", err)
		return 1
	}

	log := logging.New(stdout, slog.LevelInfo, cfg.DiscordToken.Reveal())
	log.InfoContext(ctx, "bot starting")
	<-ctx.Done()
	log.Info("bot stopped")
	return 0
}
