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
)

var (
	ErrUnknownTag  = errors.New("unknown forum tag")
	ErrNotAForum   = errors.New("channel is not a forum")
	ErrRateLimited = errors.New("discord rate limit not cleared")
	ErrNotSetUp    = errors.New("no forum is recorded: run the setup command")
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

type Wait func(ctx context.Context, d time.Duration) error

type RetryPolicy struct {
	MaxAttempts int
	Backoff     time.Duration
}

type ForumPublisher struct {
	setup    app.SetupReader
	channels rest.Channels
	threads  rest.Threads
	retry    RetryPolicy
	wait     Wait
}

func NewForumPublisher(
	setup app.SetupReader,
	channels rest.Channels,
	threads rest.Threads,
	retry RetryPolicy,
	wait Wait,
) (*ForumPublisher, error) {
	switch {
	case setup == nil:
		return nil, errors.New("forum publisher needs a setup reader")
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
		setup:    setup,
		channels: channels,
		threads:  threads,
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

func (p *ForumPublisher) recordedForum(ctx context.Context) (snowflake.ID, error) {
	record, found, err := p.setup.ReadSetup(ctx)
	if err != nil {
		return 0, fmt.Errorf("read the setup record: %w", err)
	}
	if !found || record.ForumID == "" {
		return 0, ErrNotSetUp
	}
	forumID, err := snowflake.Parse(record.ForumID)
	if err != nil {
		return 0, fmt.Errorf("forum id of the setup record: %w", err)
	}
	return forumID, nil
}

func (p *ForumPublisher) Publish(ctx context.Context, post app.Post) (string, error) {
	forumID, err := p.recordedForum(ctx)
	if err != nil {
		return "", err
	}
	tagIDs, err := p.resolveTags(ctx, forumID, post.Tags)
	if err != nil {
		return "", err
	}
	allowed, err := allowedMentionsOf(post)
	if err != nil {
		return "", err
	}
	create := discord.ThreadChannelPostCreate{
		Name: post.Title,
		Message: discord.MessageCreate{
			Content:         post.Body,
			AllowedMentions: &allowed,
			Flags:           discord.MessageFlagSuppressEmbeds,
		},
		AppliedTags: tagIDs,
	}
	var created *discord.ThreadChannelPost
	err = p.withRetry(ctx, func() error {
		var callErr error
		created, callErr = p.threads.CreatePostInThreadChannel(forumID, create, rest.WithCtx(ctx))
		if callErr != nil {
			return fmt.Errorf("create post in forum %s: %w", forumID, callErr)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return created.ID().String(), nil
}

func allowedMentionsOf(post app.Post) (discord.AllowedMentions, error) {
	roles := make([]snowflake.ID, len(post.RoleIDs))
	for i, id := range post.RoleIDs {
		parsed, err := snowflake.Parse(id)
		if err != nil {
			return discord.AllowedMentions{}, fmt.Errorf("role id %q of the post: %w", id, err)
		}
		roles[i] = parsed
	}
	return discord.AllowedMentions{
		Parse: []discord.AllowedMentionType{},
		Roles: roles,
		Users: []snowflake.ID{},
	}, nil
}

func (p *ForumPublisher) resolveTags(ctx context.Context, forumID snowflake.ID, names []string) ([]snowflake.ID, error) {
	var forum discord.GuildForumChannel
	err := p.withRetry(ctx, func() error {
		var readErr error
		forum, readErr = readForum(ctx, p.channels, forumID)
		return readErr
	})
	if err != nil {
		return nil, err
	}
	byName := make(map[string]snowflake.ID, len(forum.AvailableTags))
	for _, tag := range forum.AvailableTags {
		byName[tag.Name] = tag.ID
	}
	ids := make([]snowflake.ID, 0, len(names))
	for _, name := range names {
		id, found := byName[name]
		if !found {
			return nil, &UnknownTagError{Tag: name, Forum: forumID}
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func (p *ForumPublisher) withRetry(ctx context.Context, call func() error) error {
	return retryOnRateLimit(ctx, p.retry, p.wait, call)
}

func retryOnRateLimit(ctx context.Context, retry RetryPolicy, wait Wait, call func() error) error {
	backoff := retry.Backoff
	for attempt := 1; ; attempt++ {
		err := call()
		if err == nil {
			return nil
		}
		retryAfter, limited := rateLimit(err)
		if !limited {
			return err
		}
		if attempt >= retry.MaxAttempts {
			return fmt.Errorf("%w after %d attempts: %w", ErrRateLimited, attempt, err)
		}
		delay := retryAfter
		if delay <= 0 {
			delay = backoff
		}
		backoff *= 2
		if waitErr := wait(ctx, delay); waitErr != nil {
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
