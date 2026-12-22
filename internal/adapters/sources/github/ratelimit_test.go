package github_test

import (
	"errors"
	"net/http"
	"strconv"
	"testing"
	"time"

	"vacant/internal/adapters/sources/github"
)

func TestNoRequestGoesOutBeforeTheTimeGitHubStates(t *testing.T) {
	reset := strconv.FormatInt(testStart.Add(30*time.Minute).Unix(), 10)
	cases := map[string]struct {
		status  int
		headers map[string]string
	}{
		"429 retry-after": {status: http.StatusTooManyRequests, headers: map[string]string{"Retry-After": "1800"}},
		"403 retry-after": {status: http.StatusForbidden, headers: map[string]string{"Retry-After": "1800"}},
		"403 reset": {
			status:  http.StatusForbidden,
			headers: map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": reset},
		},
		"429 reset": {
			status:  http.StatusTooManyRequests,
			headers: map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": reset},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			host := startHost(t, func(w http.ResponseWriter, _ *http.Request, call int) {
				if call > 1 {
					writeText(t, w, []byte("[]"))
					return
				}
				for header, value := range c.headers {
					w.Header().Set(header, value)
				}
				w.WriteHeader(c.status)
			})
			r := newRig(t, host)
			if err := r.fetchError(t); !errors.Is(err, github.ErrRateLimited) {
				t.Fatalf("first run err = %v, want ErrRateLimited", err)
			}

			r.clock.Advance(20 * time.Minute)
			err := r.fetchError(t)

			if !errors.Is(err, github.ErrRateLimited) {
				t.Fatalf("early run err = %v, want ErrRateLimited", err)
			}
			if got := len(host.requests()); got != 1 {
				t.Fatalf("requests = %d, want 1: none before the stated time", got)
			}

			r.clock.Advance(20 * time.Minute)
			r.fetch(t)
		})
	}
}
