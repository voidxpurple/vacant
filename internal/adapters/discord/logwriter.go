package discord

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"vacant/internal/app"
)

const (
	logFlags               = discord.MessageFlagSuppressEmbeds | discord.MessageFlagSuppressNotifications
	defaultLogRetryBackoff = time.Second
)

type LogWriter struct {
	setup      app.SetupReader
	posts      app.LogPostStore
	channels   rest.Channels
	threads    rest.Threads
	wait       Wait
	log        *slog.Logger
	unrecorded map[string]snowflake.ID
}

func NewLogWriter(
	setup app.SetupReader,
	posts app.LogPostStore,
	channels rest.Channels,
	threads rest.Threads,
	wait Wait,
	log *slog.Logger,
) (*LogWriter, error) {
	switch {
	case setup == nil:
		return nil, errors.New("log writer needs a setup reader")
	case posts == nil:
		return nil, errors.New("log writer needs a log post store")
	case channels == nil:
		return nil, errors.New("log writer needs a channels client")
	case threads == nil:
		return nil, errors.New("log writer needs a threads client")
	case wait == nil:
		return nil, errors.New("log writer needs a wait function")
	}
	return &LogWriter{
		setup:      setup,
		posts:      posts,
		channels:   channels,
		threads:    threads,
		wait:       wait,
		log:        log,
		unrecorded: map[string]snowflake.ID{},
	}, nil
}

func (w *LogWriter) WriteBatch(ctx context.Context, batch app.ResultBatch) error {
	entries := slices.DeleteFunc(slices.Clone(batch.Entries), func(entry string) bool { return entry == "" })
	if len(entries) == 0 {
		return nil
	}
	forumID, ok, err := w.recordedForum(ctx)
	if err != nil || !ok {
		return err
	}
	for _, entry := range entries {
		if err := w.deliver(ctx, forumID, batch, entry); err != nil {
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

func (w *LogWriter) recordedForum(ctx context.Context) (snowflake.ID, bool, error) {
	record, found, err := w.setup.ReadSetup(ctx)
	if err != nil {
		return 0, false, fmt.Errorf("read setup for log forum: %w", err)
	}
	if !found || record.LogForumID == "" {
		return 0, false, nil
	}
	id, err := snowflake.Parse(record.LogForumID)
	if err != nil {
		return 0, false, fmt.Errorf("log forum id %q: %w", record.LogForumID, err)
	}
	return id, true, nil
}

func (w *LogWriter) deliver(ctx context.Context, forumID snowflake.ID, batch app.ResultBatch, entry string) error {
	threadID, found, err := w.recordedPost(ctx, batch.Source)
	if err != nil {
		return err
	}
	if found {
		if err := w.comment(ctx, threadID, entry); !isUnknownChannel(err) {
			return err
		}
	}
	threadID, err = w.openPost(ctx, forumID, batch)
	if err != nil {
		return err
	}
	return w.comment(ctx, threadID, entry)
}

func (w *LogWriter) recordedPost(ctx context.Context, source string) (snowflake.ID, bool, error) {
	if threadID, ok := w.unrecorded[source]; ok {
		w.recordPost(ctx, source, threadID)
		return threadID, true, nil
	}
	recorded, found, err := w.posts.LogPostThread(ctx, source)
	if err != nil {
		w.warn(ctx, "read log post failed", "source", source, "error", err)
		return 0, false, fmt.Errorf("read the log post of %s: %w", source, err)
	}
	if !found {
		return 0, false, nil
	}
	threadID, err := snowflake.Parse(recorded)
	if err != nil {
		return 0, false, fmt.Errorf("log post id %q of %s: %w", recorded, source, err)
	}
	return threadID, true, nil
}

func (w *LogWriter) openPost(ctx context.Context, forumID snowflake.ID, batch app.ResultBatch) (snowflake.ID, error) {
	create := discord.ThreadChannelPostCreate{
		Name:    batch.Source,
		Message: silentMessage(batch.Intro),
	}
	var post *discord.ThreadChannelPost
	err := w.onceAllowed(ctx, func() error {
		var callErr error
		post, callErr = w.threads.CreatePostInThreadChannel(forumID, create, rest.WithCtx(ctx))
		if callErr != nil {
			return fmt.Errorf("create post in forum %s: %w", forumID, callErr)
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("create log post: %w", err)
	}
	if post == nil {
		return 0, errors.New("create log post: discord returned no post")
	}
	w.recordPost(ctx, batch.Source, post.ID())
	return post.ID(), nil
}

func (w *LogWriter) recordPost(ctx context.Context, source string, threadID snowflake.ID) {
	if err := w.posts.RecordLogPostThread(ctx, source, threadID.String()); err != nil {
		w.unrecorded[source] = threadID
		w.warn(ctx, "record log post failed", "source", source, "error", err)
		return
	}
	delete(w.unrecorded, source)
}

func (w *LogWriter) comment(ctx context.Context, threadID snowflake.ID, content string) error {
	create := silentMessage(content)
	var message *discord.Message
	err := w.onceAllowed(ctx, func() error {
		var callErr error
		message, callErr = w.channels.CreateMessage(threadID, create, rest.WithCtx(ctx))
		if callErr != nil {
			return fmt.Errorf("create message in thread %s: %w", threadID, callErr)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("send log message: %w", err)
	}
	if message == nil {
		return errors.New("send log message: discord returned no message")
	}
	return nil
}

func silentMessage(content string) discord.MessageCreate {
	none := noMentions()
	return discord.MessageCreate{
		Content:         content,
		AllowedMentions: &none,
		Flags:           logFlags,
	}
}

func (w *LogWriter) onceAllowed(ctx context.Context, call func() error) error {
	for {
		err := call()
		delay, limited := logRateLimit(err)
		if !limited {
			return err
		}
		if delay <= 0 {
			delay = defaultLogRetryBackoff
		}
		if waitErr := w.wait(ctx, delay); waitErr != nil {
			return fmt.Errorf("wait log rate limit: %w", waitErr)
		}
	}
}

func (w *LogWriter) warn(ctx context.Context, message string, args ...any) {
	if w.log != nil {
		w.log.WarnContext(ctx, message, args...)
	}
}

func (w *LogWriter) logDrop(ctx context.Context, err error) {
	status, code := 0, 0
	var restErr *rest.Error
	if errors.As(err, &restErr) {
		code = int(restErr.Code)
		if restErr.Response != nil {
			status = restErr.Response.StatusCode
		}
	}
	w.warn(ctx, "log entry dropped", "status", status, "code", code)
}

func logRateLimit(err error) (time.Duration, bool) {
	var restErr *rest.Error
	if !errors.As(err, &restErr) || restErr.Response == nil ||
		restErr.Response.StatusCode != http.StatusTooManyRequests {
		return 0, false
	}
	return retryAfterDelay(restErr), true
}
