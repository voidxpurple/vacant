package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"vacant/internal/app"
)

const (
	readHeaderTimeout = 5 * time.Second
	shutdownTimeout   = 5 * time.Second
)

type healthResponse struct {
	Status string            `json:"status"`
	Checks map[string]string `json:"checks"`
}

func NewHandler(health *app.Health, log *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		report := health.Check(r.Context())
		checks := make(map[string]string, len(report.Checks))
		for _, check := range report.Checks {
			if check.Up {
				checks[check.Name] = "ok"
			} else {
				checks[check.Name] = "down"
			}
		}
		payload, err := json.Marshal(healthResponse{
			Status: string(report.Status),
			Checks: checks,
		})
		if err != nil {
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if report.OK() {
			w.WriteHeader(http.StatusOK)
		} else {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		if n, err := w.Write(payload); err != nil && log != nil {
			log.ErrorContext(r.Context(), "write health response", "bytes", n, "error", err)
		}
	})
	return mux
}

func NewServer(addr string, health *app.Health, log *slog.Logger) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           NewHandler(health, log),
		ReadHeaderTimeout: readHeaderTimeout,
	}
}

func Serve(ctx context.Context, addr string, health *app.Health, log *slog.Logger) error {
	select {
	case <-ctx.Done():
		return nil
	default:
	}
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", addr, err)
	}
	return ServeListener(ctx, ln, health, log)
}

func ServeListener(ctx context.Context, ln net.Listener, health *app.Health, log *slog.Logger) error {
	srv := NewServer(ln.Addr().String(), health, log)
	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Serve(ln)
	}()
	if log != nil {
		log.InfoContext(ctx, "health server listening", "addr", ln.Addr().String())
	}
	select {
	case serveErr := <-errCh:
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			return fmt.Errorf("serve health: %w", serveErr)
		}
		return nil
	case <-ctx.Done():
		shutCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
		defer cancel()
		if shutErr := srv.Shutdown(shutCtx); shutErr != nil {
			return fmt.Errorf("shutdown health server: %w", shutErr)
		}
		if serveErr := <-errCh; serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			return fmt.Errorf("serve health: %w", serveErr)
		}
		return nil
	}
}
