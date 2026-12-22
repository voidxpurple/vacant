package httpserver_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"vacant/internal/adapters/httpserver"
	"vacant/internal/app"
	"vacant/internal/testkit"
)

type healthPayload struct {
	Status string            `json:"status"`
	Checks map[string]string `json:"checks"`
}

func doHealthGet(t *testing.T, client *http.Client, url string) (int, []byte) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatalf("NewRequestWithContext: %v", err)
	}
	res, err := client.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	raw, readErr := io.ReadAll(res.Body)
	if closeErr := res.Body.Close(); closeErr != nil {
		t.Errorf("close body: %v", closeErr)
	}
	if readErr != nil {
		t.Fatalf("read body: %v", readErr)
	}
	return res.StatusCode, raw
}

func TestHandlerReturns200WhenAllProbesAreUp(t *testing.T) {
	discord := testkit.NewFakeProbe("discord")
	storage := testkit.NewFakeProbe("storage")
	handler := httpserver.NewHandler(app.NewHealth(discord, storage), slog.New(slog.DiscardHandler))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	var body healthPayload
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Status != "ok" {
		t.Errorf("body.Status = %q, want ok", body.Status)
	}
	if body.Checks["discord"] != "ok" || body.Checks["storage"] != "ok" {
		t.Errorf("body.Checks = %v, want discord=ok and storage=ok", body.Checks)
	}
}

func TestHandlerReturns503NamingTheDownDependency(t *testing.T) {
	discord := testkit.NewFakeProbe("discord")
	storage := testkit.NewFakeProbe("storage")
	storage.SetDown(errors.New("closed"))
	handler := httpserver.NewHandler(app.NewHealth(discord, storage), slog.New(slog.DiscardHandler))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
	var body healthPayload
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Status != "unavailable" {
		t.Errorf("body.Status = %q, want unavailable", body.Status)
	}
	if body.Checks["discord"] != "ok" || body.Checks["storage"] != "down" {
		t.Errorf("body.Checks = %v, want discord=ok and storage=down", body.Checks)
	}
}

func TestHandlerRejectsNonGetMethodsWith405(t *testing.T) {
	handler := httpserver.NewHandler(app.NewHealth(testkit.NewFakeProbe("discord")), slog.New(slog.DiscardHandler))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/health", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}

func TestEndpointServesHealthAndRecoversAcrossRequests(t *testing.T) {
	discord := testkit.NewFakeProbe("discord")
	discord.SetDown(errors.New("connecting"))
	storage := testkit.NewFakeProbe("storage")
	srv := httptest.NewServer(httpserver.NewHandler(app.NewHealth(discord, storage), slog.New(slog.DiscardHandler)))
	defer srv.Close()

	code, downRaw := doHealthGet(t, srv.Client(), srv.URL+"/health")
	if code != http.StatusServiceUnavailable || len(downRaw) == 0 {
		t.Fatalf("status (down) = %d, body = %q; want %d", code, downRaw, http.StatusServiceUnavailable)
	}

	discord.SetUp()
	code, raw := doHealthGet(t, srv.Client(), srv.URL+"/health")
	if code != http.StatusOK {
		t.Fatalf("status (up) = %d, want %d", code, http.StatusOK)
	}
	var body healthPayload
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Status != "ok" || body.Checks["discord"] != "ok" || body.Checks["storage"] != "ok" {
		t.Fatalf("body = %+v, want all ok", body)
	}
}

func TestNewServerSetsReadHeaderTimeout(t *testing.T) {
	srv := httpserver.NewServer(":0", app.NewHealth(), slog.New(slog.DiscardHandler))
	if srv.ReadHeaderTimeout <= 0 {
		t.Fatalf("ReadHeaderTimeout = %v, want > 0", srv.ReadHeaderTimeout)
	}
}

func TestServeListenerServesAndShutsDownGracefully(t *testing.T) {
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- httpserver.ServeListener(ctx, ln, app.NewHealth(testkit.NewFakeProbe("storage")), slog.New(slog.DiscardHandler))
	}()

	client := &http.Client{Timeout: 2 * time.Second}
	code, raw := doHealthGet(t, client, "http://"+ln.Addr().String()+"/health")
	if code != http.StatusOK || len(raw) == 0 {
		t.Fatalf("status = %d, body = %q; want %d", code, raw, http.StatusOK)
	}
	cancel()

	if err := <-done; err != nil {
		t.Fatalf("ServeListener returned %v, want nil", err)
	}
}

func TestServeListenerReturnsErrorWhenListenerClosed(t *testing.T) {
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	if err := ln.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := httpserver.ServeListener(t.Context(), ln, app.NewHealth(), slog.New(slog.DiscardHandler)); err == nil {
		t.Fatal("ServeListener on closed listener = nil, want error")
	}
}

func TestServeReturnsErrorOnInvalidAddress(t *testing.T) {
	err := httpserver.Serve(t.Context(), "invalid:port:addr", app.NewHealth(), slog.New(slog.DiscardHandler))
	if err == nil {
		t.Fatal("Serve on invalid address = nil, want error")
	}
}

func TestServeReturnsNilWhenContextAlreadyCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := httpserver.Serve(ctx, "127.0.0.1:0", app.NewHealth(), slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("Serve on canceled context = %v, want nil", err)
	}
}
