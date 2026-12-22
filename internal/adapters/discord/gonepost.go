package discord

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"vacant/internal/app"
	"vacant/internal/domain"
)

const permissionManageThreads = "ManageThreads"

var ErrMissingPermission = errors.New("discord permission missing")

type MissingPermissionError struct {
	Permission string
	ThreadID   string
}

func (e *MissingPermissionError) Error() string {
	return fmt.Sprintf("%v: the bot needs %s to act on thread %s", ErrMissingPermission, e.Permission, e.ThreadID)
}

func (e *MissingPermissionError) Unwrap() error { return ErrMissingPermission }

var _ app.GonePoster = (*GonePoster)(nil)

type GonePoster struct {
	renderer app.PostRenderer
	roles    app.RoleReader
	channels rest.Channels
	retry    RetryPolicy
	wait     Wait
}

func NewGonePoster(
	renderer app.PostRenderer,
	roles app.RoleReader,
	channels rest.Channels,
	retry RetryPolicy,
	wait Wait,
) (*GonePoster, error) {
	switch {
	case roles == nil:
		return nil, errors.New("gone poster needs a role reader")
	case channels == nil:
		return nil, errors.New("gone poster needs a channels client")
	case wait == nil:
		return nil, errors.New("gone poster needs a wait function")
	case retry.MaxAttempts < 1:
		return nil, fmt.Errorf("gone poster needs at least 1 attempt, got %d", retry.MaxAttempts)
	case retry.Backoff <= 0:
		return nil, fmt.Errorf("gone poster needs a positive backoff, got %s", retry.Backoff)
	}
	return &GonePoster{renderer: renderer, roles: roles, channels: channels, retry: retry, wait: wait}, nil
}

func (p *GonePoster) Apply(ctx context.Context, post app.GonePost) error {
	threadID, err := snowflake.Parse(post.ThreadID)
	if err != nil {
		return fmt.Errorf("thread id %q of the gone post: %w", post.ThreadID, err)
	}
	var applied error
	switch post.Action {
	case app.GoneActionClose:
		applied = p.closePost(ctx, post, threadID)
	case app.GoneActionDelete:
		applied = p.step(ctx, threadID, func() error {
			if err := p.channels.DeleteChannel(threadID, rest.WithCtx(ctx)); err != nil {
				return fmt.Errorf("delete thread %s: %w", threadID, err)
			}
			return nil
		})
	case app.GoneActionNone:
		return errors.New("the action none has nothing to apply to a post")
	default:
		return fmt.Errorf("unknown action %d on the gone post", post.Action)
	}
	if isGone(applied) {
		return nil
	}
	return applied
}

func (p *GonePoster) closePost(ctx context.Context, post app.GonePost, threadID snowflake.ID) error {
	records, err := p.roles.ListRoles(ctx)
	if err != nil {
		return fmt.Errorf("read the notification roles: %w", err)
	}
	closed, err := p.renderer.RenderClosed(
		post.Job, domain.LanguageEvaluation{}, app.NotificationRoleIDs(records, post.Job))
	if err != nil {
		return fmt.Errorf("render the closed post of %s: %w", post.Job.Fingerprint(), err)
	}
	title, body, none, yes := closed.Title, closed.Body, noMentions(), true
	closeAndLock := discord.GuildThreadUpdate{Archived: &yes, Locked: &yes}
	steps := []func() error{
		func() error {
			updated, err := p.channels.UpdateChannel(threadID, discord.GuildThreadUpdate{Name: &title}, rest.WithCtx(ctx))
			if err != nil {
				return fmt.Errorf("edit the title of thread %s: %w", threadID, err)
			}
			return answeredFor(updated.ID(), threadID)
		},
		func() error {
			flags := discord.MessageFlagSuppressEmbeds
			update := discord.MessageUpdate{Content: &body, AllowedMentions: &none, Flags: &flags}
			edited, err := p.channels.UpdateMessage(threadID, threadID, update, rest.WithCtx(ctx))
			if err != nil {
				return fmt.Errorf("edit the starter message of thread %s: %w", threadID, err)
			}
			return answeredFor(edited.ChannelID, threadID)
		},
		func() error {
			updated, err := p.channels.UpdateChannel(threadID, closeAndLock, rest.WithCtx(ctx))
			if err != nil {
				return fmt.Errorf("close and lock thread %s: %w", threadID, err)
			}
			return answeredFor(updated.ID(), threadID)
		},
	}
	for _, call := range steps {
		if err := p.step(ctx, threadID, call); err != nil {
			return err
		}
	}
	return nil
}

func (p *GonePoster) step(ctx context.Context, threadID snowflake.ID, call func() error) error {
	err := retryOnRateLimit(ctx, p.retry, p.wait, call)
	if err != nil && statusOf(err) == http.StatusForbidden {
		return &MissingPermissionError{Permission: permissionManageThreads, ThreadID: threadID.String()}
	}
	return err
}

func answeredFor(got, want snowflake.ID) error {
	if got != want {
		return fmt.Errorf("discord answered for thread %s, want thread %s", got, want)
	}
	return nil
}

func isGone(err error) bool {
	return err != nil && statusOf(err) == http.StatusNotFound
}

func statusOf(err error) int {
	var restErr *rest.Error
	if !errors.As(err, &restErr) || restErr.Response == nil {
		return 0
	}
	return restErr.Response.StatusCode
}

func noMentions() discord.AllowedMentions {
	return discord.AllowedMentions{
		Parse: []discord.AllowedMentionType{},
		Roles: []snowflake.ID{},
		Users: []snowflake.ID{},
	}
}
