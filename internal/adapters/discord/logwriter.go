package discord

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"vacant/internal/app"
)

const (
	logChannelFlags        = discord.MessageFlagSuppressEmbeds | discord.MessageFlagSuppressNotifications
	defaultLogRetryBackoff = time.Second
)

type LogWriter struct {
	setup    app.SetupReader
	channels rest.Channels
	wait     Wait
	log      *slog.Logger
}

func NewLogWriter(
	setup app.SetupReader,
	channels rest.Channels,
	wait Wait,
	log *slog.Logger,
) (*LogWriter, error) {
	switch {
	case setup == nil:
		return nil, errors.New("log writer needs a setup reader")
	case channels == nil:
		return nil, errors.New("log writer needs a channels client")
	case wait == nil:
		return nil, errors.New("log writer needs a wait function")
	}
	return &LogWriter{setup: setup, channels: channels, wait: wait, log: log}, nil
}

func (w *LogWriter) Write(ctx context.Context, content string) error {
	if content == "" {
		return nil
	}
	channelID, ok, err := w.recordedChannel(ctx)
	if err != nil || !ok {
		return err
	}
	if err := w.sendOne(ctx, channelID, content); err != nil {
		w.logDrop(ctx, err)
		return err
	}
	return nil
}

func (w *LogWriter) WriteBatch(ctx context.Context, contents []string) error {
	if len(contents) == 0 {
		return nil
	}
	channelID, ok, err := w.recordedChannel(ctx)
	if err != nil || !ok {
		return err
	}
	for _, content := range contents {
		if content == "" {
			continue
		}
		if err := w.sendOne(ctx, channelID, content); err != nil {
			if ctx.Err() != nil {
				return fmt.Errorf("write log batch: %w", ctx.Err())
			}
			w.logDrop(ctx, err)
			if status := statusOf(err); status == http.StatusForbidden || status == http.StatusNotFound {
				break
			}
		}
	}
	return nil
}

func (w *LogWriter) recordedChannel(ctx context.Context) (snowflake.ID, bool, error) {
	record, found, err := w.setup.ReadSetup(ctx)
	if err != nil {
		return 0, false, fmt.Errorf("read setup for log channel: %w", err)
	}
	if !found || record.LogChannelID == "" {
		return 0, false, nil
	}
	id, err := snowflake.Parse(record.LogChannelID)
	if err != nil {
		return 0, false, fmt.Errorf("log channel id %q: %w", record.LogChannelID, err)
	}
	return id, true, nil
}

func (w *LogWriter) sendOne(ctx context.Context, channelID snowflake.ID, content string) error {
	none := noMentions()
	create := discord.MessageCreate{
		Content:         content,
		AllowedMentions: &none,
		Flags:           logChannelFlags,
	}
	for {
		msg, err := w.channels.CreateMessage(channelID, create, rest.WithCtx(ctx))
		if err == nil {
			if msg == nil {
				return errors.New("send log message: discord returned no message")
			}
			return nil
		}
		delay, limited := logRateLimit(err)
		if !limited {
			return fmt.Errorf("send log message: %w", err)
		}
		if delay <= 0 {
			delay = defaultLogRetryBackoff
		}
		if waitErr := w.wait(ctx, delay); waitErr != nil {
			return fmt.Errorf("wait log rate limit: %w", waitErr)
		}
	}
}

func (w *LogWriter) logDrop(ctx context.Context, err error) {
	if w.log == nil {
		return
	}
	var restErr *rest.Error
	if errors.As(err, &restErr) {
		status := 0
		if restErr.Response != nil {
			status = restErr.Response.StatusCode
		}
		w.log.WarnContext(ctx, "log entry dropped", "status", status, "code", restErr.Code)
		return
	}
	w.log.WarnContext(ctx, "log entry dropped", "status", 0, "code", 0)
}

func logRateLimit(err error) (time.Duration, bool) {
	var restErr *rest.Error
	if !errors.As(err, &restErr) || restErr.Response == nil ||
		restErr.Response.StatusCode != http.StatusTooManyRequests {
		return 0, false
	}
	return retryAfterDelay(restErr), true
}
