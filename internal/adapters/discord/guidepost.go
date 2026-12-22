package discord

import (
	"context"
	"errors"
	"fmt"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"vacant/internal/app"
)

var _ app.GuideForum = (*GuideForum)(nil)

const guideCreateFlags = discord.MessageFlagSuppressEmbeds | discord.MessageFlagSuppressNotifications

type GuideForum struct {
	botID    snowflake.ID
	channels rest.Channels
	threads  rest.Threads
	guilds   rest.Guilds
	members  rest.Members
	retry    RetryPolicy
	wait     Wait
}

func NewGuideForum(
	botID snowflake.ID,
	channels rest.Channels,
	threads rest.Threads,
	guilds rest.Guilds,
	members rest.Members,
	retry RetryPolicy,
	wait Wait,
) (*GuideForum, error) {
	switch {
	case channels == nil:
		return nil, errors.New("guide forum needs a channels client")
	case threads == nil:
		return nil, errors.New("guide forum needs a threads client")
	case guilds == nil:
		return nil, errors.New("guide forum needs a guilds client")
	case members == nil:
		return nil, errors.New("guide forum needs a members client")
	case wait == nil:
		return nil, errors.New("guide forum needs a wait function")
	case retry.MaxAttempts < 1:
		return nil, fmt.Errorf("guide forum needs at least 1 attempt, got %d", retry.MaxAttempts)
	case retry.Backoff <= 0:
		return nil, fmt.Errorf("guide forum needs a positive backoff, got %s", retry.Backoff)
	}
	return &GuideForum{
		botID:    botID,
		channels: channels,
		threads:  threads,
		guilds:   guilds,
		members:  members,
		retry:    retry,
		wait:     wait,
	}, nil
}

func (g *GuideForum) ReadThread(ctx context.Context, threadID string) (app.GuideThread, error) {
	id, err := snowflake.Parse(threadID)
	if err != nil {
		return app.GuideThread{}, fmt.Errorf("guide thread id %q: %w", threadID, err)
	}
	var channel discord.Channel
	err = retryOnRateLimit(ctx, g.retry, g.wait, func() error {
		var readErr error
		channel, readErr = g.channels.GetChannel(id, rest.WithCtx(ctx))
		if readErr != nil {
			return fmt.Errorf("get channel: %w", readErr)
		}
		return nil
	})
	if err != nil {
		return app.GuideThread{}, classifyGuideError("read guide thread", err)
	}
	thread, ok := channel.(discord.GuildThread)
	if !ok {
		return app.GuideThread{}, fmt.Errorf("read guide thread %s: got %T, want thread", id, channel)
	}
	return app.GuideThread{
		ID:       thread.ID().String(),
		Pinned:   thread.IsPinned(),
		Archived: thread.ThreadMetadata.Archived,
	}, nil
}

func (g *GuideForum) HasReadMessageHistory(ctx context.Context, forumID string) (bool, error) {
	id, err := snowflake.Parse(forumID)
	if err != nil {
		return false, fmt.Errorf("forum id %q: %w", forumID, err)
	}
	var perms discord.Permissions
	err = retryOnRateLimit(ctx, g.retry, g.wait, func() error {
		var permErr error
		perms, permErr = forumPermissions(ctx, id, g.botID, g.channels, g.guilds, g.members)
		return permErr
	})
	if err != nil {
		return false, classifyGuideError("check forum permissions", err)
	}
	return perms.Has(discord.PermissionReadMessageHistory), nil
}

func (g *GuideForum) StarterMessageExists(ctx context.Context, threadID string) (bool, error) {
	id, err := snowflake.Parse(threadID)
	if err != nil {
		return false, fmt.Errorf("guide thread id %q: %w", threadID, err)
	}
	err = retryOnRateLimit(ctx, g.retry, g.wait, func() error {
		msg, readErr := g.channels.GetMessage(id, id, rest.WithCtx(ctx))
		if readErr != nil {
			return fmt.Errorf("get message: %w", readErr)
		}
		if msg == nil {
			return errors.New("get message: discord returned no message")
		}
		return nil
	})
	if err == nil {
		return true, nil
	}
	classified := classifyGuideError("read guide starter message", err)
	var guideErr *app.GuideDiscordError
	if errors.As(classified, &guideErr) && guideErr.Kind == app.GuideErrorUnknownMessage {
		return false, nil
	}
	return false, classified
}

func (g *GuideForum) CreateGuide(ctx context.Context, forumID, title, body string) (string, error) {
	id, err := snowflake.Parse(forumID)
	if err != nil {
		return "", fmt.Errorf("forum id %q: %w", forumID, err)
	}
	none := noMentions()
	create := discord.ThreadChannelPostCreate{
		Name: title,
		Message: discord.MessageCreate{
			Content:         body,
			AllowedMentions: &none,
			Flags:           guideCreateFlags,
		},
	}
	var created *discord.ThreadChannelPost
	err = retryOnRateLimit(ctx, g.retry, g.wait, func() error {
		var postErr error
		created, postErr = g.threads.CreatePostInThreadChannel(id, create, rest.WithCtx(ctx))
		if postErr != nil {
			return fmt.Errorf("create post: %w", postErr)
		}
		return nil
	})
	if err != nil {
		return "", classifyGuideError("create guide post", err)
	}
	return created.ID().String(), nil
}

func (g *GuideForum) UnarchiveThread(ctx context.Context, threadID string) error {
	archived := false
	return g.updateThread(ctx, threadID, "unarchive guide thread", discord.GuildThreadUpdate{Archived: &archived})
}

func (g *GuideForum) EditGuide(ctx context.Context, threadID, title, body string) error {
	id, err := snowflake.Parse(threadID)
	if err != nil {
		return fmt.Errorf("guide thread id %q: %w", threadID, err)
	}
	none := noMentions()
	flags := discord.MessageFlagSuppressEmbeds
	update := discord.MessageUpdate{
		Content:         &body,
		AllowedMentions: &none,
		Flags:           &flags,
	}
	err = retryOnRateLimit(ctx, g.retry, g.wait, func() error {
		msg, editErr := g.channels.UpdateMessage(id, id, update, rest.WithCtx(ctx))
		if editErr != nil {
			return fmt.Errorf("update message: %w", editErr)
		}
		if msg == nil {
			return errors.New("update message: discord returned no message")
		}
		return nil
	})
	if err != nil {
		return classifyGuideError("edit guide starter message", err)
	}
	return g.updateThread(ctx, threadID, "edit guide title", discord.GuildThreadUpdate{Name: &title})
}

func (g *GuideForum) PinThread(ctx context.Context, threadID string) error {
	flags := discord.ChannelFlagPinned
	return g.updateThread(ctx, threadID, "pin guide thread", discord.GuildThreadUpdate{Flags: &flags})
}

func (g *GuideForum) UnpinThread(ctx context.Context, threadID string) error {
	flags := discord.ChannelFlagsNone
	return g.updateThread(ctx, threadID, "unpin guide thread", discord.GuildThreadUpdate{Flags: &flags})
}

func (g *GuideForum) updateThread(ctx context.Context, threadID, action string, update discord.GuildThreadUpdate) error {
	id, err := snowflake.Parse(threadID)
	if err != nil {
		return fmt.Errorf("guide thread id %q: %w", threadID, err)
	}
	err = retryOnRateLimit(ctx, g.retry, g.wait, func() error {
		ch, patchErr := g.channels.UpdateChannel(id, update, rest.WithCtx(ctx))
		if patchErr != nil {
			return fmt.Errorf("update channel: %w", patchErr)
		}
		if ch == nil {
			return errors.New("update channel: discord returned no channel")
		}
		return nil
	})
	if err != nil {
		return classifyGuideError(action, err)
	}
	return nil
}

func classifyGuideError(action string, err error) error {
	var restErr *rest.Error
	if !errors.As(err, &restErr) {
		return fmt.Errorf("%s: %w", action, err)
	}
	status := 0
	if restErr.Response != nil {
		status = restErr.Response.StatusCode
	}
	var kind app.GuideErrorKind
	switch restErr.Code {
	case rest.JSONErrorCodeUnknownChannel:
		kind = app.GuideErrorUnknownThread
	case rest.JSONErrorCodeUnknownMessage:
		kind = app.GuideErrorUnknownMessage
	case rest.JSONErrorCodeMaximumPinnedThreadsInForumChannelReached:
		kind = app.GuideErrorPinLimit
	}
	return &app.GuideDiscordError{
		Kind:   kind,
		Status: status,
		Code:   int(restErr.Code),
		Err:    fmt.Errorf("%s: %w", action, err),
	}
}
