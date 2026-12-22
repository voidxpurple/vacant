package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTheLeverReportNamesTheBuildVersionInItsUserAgent(t *testing.T) {
	previous := version
	version = "9.9.9"
	t.Cleanup(func() { version = previous })
	var agent string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		agent = r.Header.Get("User-Agent")
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()
	clock := &fixedClock{now: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)}
	deps := newLeverReportDeps(clock, func(_ context.Context, d time.Duration) error {
		clock.advance(d)
		return nil
	})

	answer, err := deps.Client.Get(t.Context(), server.URL+"/board")

	if err != nil || !strings.HasPrefix(agent, "Vacant/9.9.9 ") {
		t.Fatalf("answer = %+v, err = %v, User-Agent = %q, want the build version", answer, err, agent)
	}
}
