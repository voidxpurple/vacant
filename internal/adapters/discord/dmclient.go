package discord

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"vacant/internal/app"
)

var (
	_ app.DMSender    = (*DMClient)(nil)
	_ app.JobDMSender = (*DMClient)(nil)
)

type DMClient struct {
	users    rest.Users
	channels rest.Channels

	mu    sync.Mutex
	dmIDs map[string]snowflake.ID
}

func NewDMClient(users rest.Users, channels rest.Channels) (*DMClient, error) {
	switch {
	case users == nil:
		return nil, errors.New("DM client needs a users client")
	case channels == nil:
		return nil, errors.New("DM client needs a channels client")
	}
	return &DMClient{
		users:    users,
		channels: channels,
		dmIDs:    map[string]snowflake.ID{},
	}, nil
}

func (c *DMClient) SendDM(ctx context.Context, userID, message string) error {
	none := noMentions()
	return c.send(ctx, userID, discord.MessageCreate{
		Content:         message,
		AllowedMentions: &none,
		Flags:           discord.MessageFlagSuppressEmbeds,
	})
}

func (c *DMClient) SendJobDM(ctx context.Context, userID, message string) error {
	none := noMentions()
	return c.send(ctx, userID, discord.MessageCreate{
		Components:      []discord.LayoutComponent{discord.NewContainer(discord.NewTextDisplay(message))},
		AllowedMentions: &none,
		Flags:           layoutPostFlags,
	})
}

func (c *DMClient) send(ctx context.Context, userID string, create discord.MessageCreate) error {
	uid, err := snowflake.Parse(userID)
	if err != nil {
		return fmt.Errorf("parse dm user id: %w", err)
	}
	channelID, err := c.ensureChannel(ctx, userID, uid)
	if err != nil {
		return err
	}
	msg, err := c.channels.CreateMessage(channelID, create, rest.WithCtx(ctx))
	if err != nil {
		if isUnknownChannel(err) {
			c.evictChannel(userID)
		}
		return classifyDMError("send dm message", err)
	}
	if msg == nil {
		return errors.New("send dm message: discord returned no message")
	}
	return nil
}

func (c *DMClient) ensureChannel(ctx context.Context, userID string, uid snowflake.ID) (snowflake.ID, error) {
	c.mu.Lock()
	cached, ok := c.dmIDs[userID]
	c.mu.Unlock()
	if ok {
		return cached, nil
	}
	channel, err := c.users.CreateDMChannel(uid, rest.WithCtx(ctx))
	if err != nil {
		return 0, classifyDMError("create dm channel", err)
	}
	c.mu.Lock()
	c.dmIDs[userID] = channel.ID()
	c.mu.Unlock()
	return channel.ID(), nil
}

func (c *DMClient) evictChannel(userID string) {
	c.mu.Lock()
	delete(c.dmIDs, userID)
	c.mu.Unlock()
}

func classifyDMError(action string, err error) error {
	var restErr *rest.Error
	if !errors.As(err, &restErr) {
		return fmt.Errorf("%s: %w", action, err)
	}
	if restErr.Response != nil && restErr.Response.StatusCode == http.StatusForbidden &&
		restErr.Code == rest.JSONErrorCodeCannotSendMessagesToThisUser {
		return fmt.Errorf("%s: %w", action, app.ErrDMBlocked)
	}
	if retryAfter, limited := dmRateLimit(restErr); limited {
		return &app.RateLimitError{RetryAfter: retryAfter, Err: fmt.Errorf("%s: %w", action, err)}
	}
	return fmt.Errorf("%s: %w", action, err)
}

func isUnknownChannel(err error) bool {
	var restErr *rest.Error
	return errors.As(err, &restErr) && restErr.Code == rest.JSONErrorCodeUnknownChannel
}

func dmRateLimit(restErr *rest.Error) (time.Duration, bool) {
	tooMany := restErr.Response != nil && restErr.Response.StatusCode == http.StatusTooManyRequests
	tooFast := restErr.Code == rest.JSONErrorCodeOpeningDirectMessagesTooFast
	if !tooMany && !tooFast {
		return 0, false
	}
	return retryAfterDelay(restErr), true
}

func retryAfterDelay(restErr *rest.Error) time.Duration {
	if restErr.Response != nil {
		if raw := strings.TrimSpace(restErr.Response.Header.Get("Retry-After")); raw != "" {
			if secs, err := strconv.ParseFloat(raw, 64); err == nil && secs > 0 {
				return time.Duration(secs * float64(time.Second))
			}
		}
	}
	var payload struct {
		RetryAfter float64 `json:"retry_after"`
	}
	if len(restErr.RsBody) > 0 && json.Unmarshal(restErr.RsBody, &payload) == nil && payload.RetryAfter > 0 {
		return time.Duration(payload.RetryAfter * float64(time.Second))
	}
	return 0
}
