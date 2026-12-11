package discord

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"vacant/internal/app"
	"vacant/internal/domain"
)

var (
	ErrUnknownTag  = errors.New("unknown forum tag")
	ErrNotAForum   = errors.New("channel is not a forum")
	ErrRateLimited = errors.New("discord rate limit not cleared")
)

type UnknownTagError struct {
	Tag   string
	Forum snowflake.ID
}

func (e *UnknownTagError) Error() string {
	return fmt.Sprintf("%v: %q is not a tag of forum %s", ErrUnknownTag, e.Tag, e.Forum)
}

func (e *UnknownTagError) Unwrap() error { return ErrUnknownTag }

var _ app.Publisher = (*ForumPublisher)(nil)

type ForumChannels interface {
	GetChannel(channelID snowflake.ID, opts ...rest.RequestOpt) (discord.Channel, error)
}

type ForumThreads interface {
	CreatePostInThreadChannel(channelID snowflake.ID, post discord.ThreadChannelPostCreate, opts ...rest.RequestOpt) (*discord.ThreadChannelPost, error)
}

type Wait func(ctx context.Context, d time.Duration) error

type RetryPolicy struct {
	MaxAttempts int
	Backoff     time.Duration
}

type ForumPublisher struct {
	forumID  snowflake.ID
	channels ForumChannels
	threads  ForumThreads
	renderer app.PostRenderer
	retry    RetryPolicy
	wait     Wait
}

func NewForumPublisher(
	forumID snowflake.ID,
	channels ForumChannels,
	threads ForumThreads,
	renderer app.PostRenderer,
	retry RetryPolicy,
	wait Wait,
) (*ForumPublisher, error) {
	switch {
	case channels == nil:
		return nil, errors.New("forum publisher needs a channels client")
	case threads == nil:
		return nil, errors.New("forum publisher needs a threads client")
	case wait == nil:
		return nil, errors.New("forum publisher needs a wait function")
	case retry.MaxAttempts < 1:
		return nil, fmt.Errorf("forum publisher needs at least 1 attempt, got %d", retry.MaxAttempts)
	case retry.Backoff <= 0:
		return nil, fmt.Errorf("forum publisher needs a positive backoff, got %s", retry.Backoff)
	}
	return &ForumPublisher{
		forumID:  forumID,
		channels: channels,
		threads:  threads,
		renderer: renderer,
		retry:    retry,
		wait:     wait,
	}, nil
}

func Sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return fmt.Errorf("wait interrupted: %w", ctx.Err())
	case <-timer.C:
		return nil
	}
}

func (p *ForumPublisher) Publish(ctx context.Context, job domain.Job, evaluation domain.LanguageEvaluation) (string, error) {
	post, err := p.renderer.Render(job, evaluation)
	if err != nil {
		return "", fmt.Errorf("render post: %w", err)
	}
	tagIDs, err := p.resolveTags(ctx, post.Tags)
	if err != nil {
		return "", err
	}
	create := discord.ThreadChannelPostCreate{
		Name:        post.Title,
		Message:     discord.MessageCreate{Content: post.Body},
		AppliedTags: tagIDs,
	}
	var created *discord.ThreadChannelPost
	err = p.withRetry(ctx, func() error {
		var callErr error
		created, callErr = p.threads.CreatePostInThreadChannel(p.forumID, create, rest.WithCtx(ctx))
		if callErr != nil {
			return fmt.Errorf("create post in forum %s: %w", p.forumID, callErr)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return created.ID().String(), nil
}

func (p *ForumPublisher) resolveTags(ctx context.Context, names []string) ([]snowflake.ID, error) {
	var channel discord.Channel
	err := p.withRetry(ctx, func() error {
		var callErr error
		channel, callErr = p.channels.GetChannel(p.forumID, rest.WithCtx(ctx))
		if callErr != nil {
			return fmt.Errorf("read forum %s: %w", p.forumID, callErr)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	forum, ok := channel.(discord.GuildForumChannel)
	if !ok {
		return nil, fmt.Errorf("%w: channel %s is %T", ErrNotAForum, p.forumID, channel)
	}
	byName := make(map[string]snowflake.ID, len(forum.AvailableTags))
	for _, tag := range forum.AvailableTags {
		byName[tag.Name] = tag.ID
	}
	ids := make([]snowflake.ID, 0, len(names))
	for _, name := range names {
		id, found := byName[name]
		if !found {
			return nil, &UnknownTagError{Tag: name, Forum: p.forumID}
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func (p *ForumPublisher) withRetry(ctx context.Context, call func() error) error {
	backoff := p.retry.Backoff
	for attempt := 1; ; attempt++ {
		err := call()
		if err == nil {
			return nil
		}
		retryAfter, limited := rateLimit(err)
		if !limited {
			return err
		}
		if attempt >= p.retry.MaxAttempts {
			return fmt.Errorf("%w after %d attempts: %w", ErrRateLimited, attempt, err)
		}
		delay := retryAfter
		if delay <= 0 {
			delay = backoff
		}
		backoff *= 2
		if waitErr := p.wait(ctx, delay); waitErr != nil {
			return fmt.Errorf("wait before retry: %w", waitErr)
		}
	}
}

func rateLimit(err error) (time.Duration, bool) {
	var restErr *rest.Error
	if !errors.As(err, &restErr) || restErr.Response == nil ||
		restErr.Response.StatusCode != http.StatusTooManyRequests {
		return 0, false
	}
	seconds, parseErr := strconv.Atoi(restErr.Response.Header.Get("Retry-After"))
	if parseErr != nil || seconds <= 0 {
		return 0, true
	}
	return time.Duration(seconds) * time.Second, true
}
