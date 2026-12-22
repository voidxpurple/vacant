package weworkremotely_test

import (
	"errors"
	"net/http"
	"testing"

	"vacant/internal/adapters/sources/etiquette"
	"vacant/internal/adapters/sources/weworkremotely"
)

func TestNoRequestGoesOutBeforeTheTimeTheFeedStates(t *testing.T) {
	for _, status := range []int{http.StatusTooManyRequests, http.StatusServiceUnavailable} {
		r := newRig(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
			w.Header().Set("Retry-After", "3600")
			w.WriteHeader(status)
		})
		if first := r.fetchError(t); !errors.Is(first, weworkremotely.ErrUnexpected) {
			t.Fatalf("status %d: first err = %v, want ErrUnexpected", status, first)
		}

		err := r.fetchError(t)

		if !errors.Is(err, etiquette.ErrHostHeld) {
			t.Errorf("status %d: err = %v, want ErrHostHeld", status, err)
		}
		if got := len(r.host.requests()); got != 1 {
			t.Errorf("status %d: requests = %d, want 1", status, got)
		}
	}
}
