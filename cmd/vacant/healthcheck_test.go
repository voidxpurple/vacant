package main

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRunHealthcheckExitsZeroOnOK(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/health" {
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	var stdout, stderr bytes.Buffer

	code := runHealthcheck(context.Background(), server.URL+"/health", &stdout, &stderr)

	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if strings.Count(stdout.String(), "\n") != 1 || stderr.Len() != 0 {
		t.Fatalf("stdout = %q, stderr = %q, want one line and no error", stdout.String(), stderr.String())
	}
}

func TestRunHealthcheckExitsOneOnAnythingButOK(t *testing.T) {
	for _, status := range []int{http.StatusServiceUnavailable, http.StatusNoContent, http.StatusInternalServerError} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
		}))
		var stdout, stderr bytes.Buffer

		code := runHealthcheck(context.Background(), server.URL+"/health", &stdout, &stderr)
		server.Close()

		if code != 1 {
			t.Fatalf("status %d: exit code = %d, want 1", status, code)
		}
		if stdout.Len() != 0 || strings.Count(stderr.String(), "\n") != 1 {
			t.Fatalf("status %d: stdout = %q, stderr = %q", status, stdout.String(), stderr.String())
		}
	}
}

func TestRunHealthcheckExitsOneWhenConnectionIsRefused(t *testing.T) {
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	target := "http://" + ln.Addr().String() + "/health"
	if err := ln.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	var stdout, stderr bytes.Buffer

	code := runHealthcheck(context.Background(), target, &stdout, &stderr)

	if code != 1 || stdout.Len() != 0 || strings.Count(stderr.String(), "\n") != 1 {
		t.Fatalf("code = %d, stdout = %q, stderr = %q", code, stdout.String(), stderr.String())
	}
}

func TestRunHealthcheckExitsOneWhenContextEndsBeforeAnAnswer(t *testing.T) {
	arrived := make(chan struct{})
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		close(arrived)
		<-release
	}))
	defer server.Close()
	defer close(release)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-arrived
		cancel()
	}()
	var stdout, stderr bytes.Buffer
	done := make(chan int, 1)

	go func() { done <- runHealthcheck(ctx, server.URL+"/health", &stdout, &stderr) }()

	select {
	case code := <-done:
		if code != 1 {
			t.Fatalf("exit code = %d, want 1", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("runHealthcheck did not return after the context ended")
	}
}

func TestHealthcheckTargetIsLoopbackAtTheServerPort(t *testing.T) {
	if got, want := healthcheckTarget(), "http://127.0.0.1:"+healthPort+"/health"; got != want {
		t.Fatalf("target = %q, want %q", got, want)
	}
	if got, want := defaultCollectionRuntime().HealthAddr, ":"+healthPort; got != want {
		t.Fatalf("server address = %q, want %q", got, want)
	}
}
