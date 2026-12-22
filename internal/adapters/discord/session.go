package discord

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/disgoorg/disgo/gateway"

	"vacant/internal/adapters/config"
	"vacant/internal/app"
)

const (
	probeName = "discord"
	redacted  = "[REDACTED]"
)

var ErrNotReady = errors.New("discord session is not ready")

var _ app.Probe = (*Session)(nil)

type Session struct {
	gateway   gateway.Gateway
	token     config.Secret
	log       *slog.Logger
	onEvent   func(gateway.EventType, gateway.EventData)
	closeOnce sync.Once
	held      atomic.Bool
}

type SessionOption func(*Session)

func WithEventHandler(handler func(gateway.EventType, gateway.EventData)) SessionOption {
	return func(s *Session) { s.onEvent = handler }
}

func NewSession(token config.Secret, log *slog.Logger, create gateway.CreateFunc, opts ...SessionOption) *Session {
	s := &Session{token: token, log: log}
	for _, opt := range opts {
		opt(s)
	}
	s.gateway = create(token.Reveal(), s.handle,
		gateway.WithLogger(log),
		gateway.WithAutoReconnect(true),
		gateway.WithDialer(newGatewayDialer()),
	)
	return s
}

func (s *Session) Connect(ctx context.Context) error {
	attempt, done := watchGatewayAttempt(ctx)
	defer done(nil)
	if err := s.gateway.Open(attempt); err != nil {
		if cause := context.Cause(attempt); cause != nil && errors.Is(err, context.Canceled) {
			err = cause
		}
		hidden := s.hideToken(err)
		s.log.ErrorContext(ctx, "discord connect failed", "error", hidden)
		return fmt.Errorf("connect to discord: %w", hidden)
	}
	s.log.InfoContext(ctx, "discord connected")
	return nil
}

func (s *Session) Close(ctx context.Context) {
	s.closeOnce.Do(func() {
		s.gateway.Close(ctx)
		s.log.InfoContext(ctx, "discord session closed")
	})
}

func (s *Session) Name() string { return probeName }

func (s *Session) holdDown() { s.held.Store(true) }

func (s *Session) release() { s.held.Store(false) }

func (s *Session) Check(_ context.Context) error {
	if s.held.Load() {
		return fmt.Errorf("%w: waiting to try the start again", ErrNotReady)
	}
	status := s.gateway.Status()
	if status == gateway.StatusReady {
		return nil
	}
	return fmt.Errorf("%w: gateway is %s", ErrNotReady, status)
}

func (s *Session) handle(_ gateway.Gateway, eventType gateway.EventType, _ int, data gateway.EventData) {
	switch eventType {
	case gateway.EventTypeReady:
		s.log.Info("discord session ready")
	case gateway.EventTypeResumed:
		s.log.Info("discord session resumed")
	}
	if s.onEvent != nil {
		s.onEvent(eventType, data)
	}
}

type hiddenTokenError struct {
	message string
	cause   error
}

func (e *hiddenTokenError) Error() string { return e.message }

func (e *hiddenTokenError) Unwrap() error { return e.cause }

func (s *Session) hideToken(err error) error {
	token := s.token.Reveal()
	if token == "" {
		return err
	}
	return &hiddenTokenError{
		message: strings.ReplaceAll(err.Error(), token, redacted),
		cause:   err,
	}
}
