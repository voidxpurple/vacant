package discord

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"

	"github.com/gorilla/websocket"
)

const responseHeadLimit = 16 << 10

type gatewayError struct {
	status int
	header http.Header
	cause  error
}

func (e *gatewayError) Error() string {
	if e.status == 0 {
		return e.cause.Error()
	}
	if e.status == http.StatusSwitchingProtocols {
		return "the gateway closed the connection before it was ready"
	}
	return fmt.Sprintf("the gateway answered %d %s", e.status, http.StatusText(e.status))
}

func (e *gatewayError) Unwrap() error { return e.cause }

type attemptKey struct{}

func watchGatewayAttempt(ctx context.Context) (context.Context, context.CancelCauseFunc) {
	ctx, cancel := context.WithCancelCause(ctx)
	return context.WithValue(ctx, attemptKey{}, cancel), cancel
}

func newGatewayDialer() *websocket.Dialer {
	// why: no Proxy, because gorilla cannot send the TLS dial below through one
	return &websocket.Dialer{
		HandshakeTimeout:  websocket.DefaultDialer.HandshakeTimeout,
		NetDialContext:    watchedDial((&net.Dialer{}).DialContext),
		NetDialTLSContext: watchedDial((&tls.Dialer{Config: &tls.Config{MinVersion: tls.VersionTLS12}}).DialContext),
	}
}

type dialFunc func(ctx context.Context, network, address string) (net.Conn, error)

func watchedDial(dial dialFunc) dialFunc {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		failed, watched := ctx.Value(attemptKey{}).(context.CancelCauseFunc)
		conn, err := dial(ctx, network, address)
		if err != nil {
			err = fmt.Errorf("dial the gateway: %w", err)
			if watched {
				failed(&gatewayError{cause: err})
			}
			return nil, err
		}
		if !watched {
			return conn, nil
		}
		return &watchedConn{Conn: conn, failed: failed}, nil
	}
}

type watchedConn struct {
	net.Conn
	failed context.CancelCauseFunc

	mu   sync.Mutex
	head []byte
}

func (c *watchedConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	c.mu.Lock()
	c.head = append(c.head, p[:min(n, responseHeadLimit-len(c.head))]...)
	c.mu.Unlock()
	switch {
	case err == nil:
		return n, nil
	case errors.Is(err, io.EOF):
		// why: the websocket reader compares this value with ==, so it goes on unwrapped
		return n, io.EOF
	default:
		return n, fmt.Errorf("read the gateway connection: %w", err)
	}
}

func (c *watchedConn) Close() error {
	c.failed(c.failure())
	if err := c.Conn.Close(); err != nil {
		return fmt.Errorf("close the gateway connection: %w", err)
	}
	return nil
}

func (c *watchedConn) failure() *gatewayError {
	c.mu.Lock()
	defer c.mu.Unlock()
	response, err := http.ReadResponse(bufio.NewReader(bytes.NewReader(c.head)), nil)
	if err != nil {
		return &gatewayError{cause: fmt.Errorf("read the gateway response: %w", err)}
	}
	failure := &gatewayError{status: response.StatusCode, header: response.Header}
	if err := response.Body.Close(); err != nil {
		failure.cause = fmt.Errorf("close the gateway response: %w", err)
	}
	return failure
}
