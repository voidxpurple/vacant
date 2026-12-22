package discord

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/disgo/rest"
	"github.com/gorilla/websocket"
)

const (
	firstStartWait   = time.Minute
	longestStartWait = 15 * time.Minute
)

type startRetry struct {
	wait Wait
	log  *slog.Logger
}

func (r startRetry) run(ctx context.Context, step string, attempt func(context.Context) error) error {
	backoff := firstStartWait
	for {
		err := attempt(ctx)
		if err == nil {
			return nil
		}
		asked, transient := transientFailure(err)
		if !transient {
			return err
		}
		delay := max(backoff, asked)
		r.log.WarnContext(ctx, "discord start step failed, waiting to try again",
			"step", step, "wait", delay, "error", err)
		if waitErr := r.wait(ctx, delay); waitErr != nil {
			return fmt.Errorf("%s: %w", step, waitErr)
		}
		backoff = min(2*backoff, longestStartWait)
	}
}

func transientFailure(err error) (time.Duration, bool) {
	var closed *websocket.CloseError
	if errors.As(err, &closed) && !gateway.CloseEventCodeByCode(closed.Code).Reconnect {
		return 0, false
	}
	var refused *gatewayError
	if errors.As(err, &refused) {
		if refused.status == 0 || refused.status == http.StatusSwitchingProtocols {
			return 0, true
		}
		return retryAfter(refused.header), transientStatus(refused.status)
	}
	var response *rest.Error
	if errors.As(err, &response) && response.Response != nil {
		return retryAfter(response.Response.Header), transientStatus(response.Response.StatusCode)
	}
	var network net.Error
	return 0, errors.As(err, &network) || errors.Is(err, io.ErrUnexpectedEOF)
}

func transientStatus(status int) bool {
	return status == http.StatusTooManyRequests || status >= http.StatusInternalServerError
}

func retryAfter(header http.Header) time.Duration {
	seconds, err := strconv.Atoi(header.Get("Retry-After"))
	if err != nil {
		return 0
	}
	return time.Duration(seconds) * time.Second
}
