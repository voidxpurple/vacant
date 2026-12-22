package etiquette_test

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"vacant/internal/adapters/sources/etiquette"
)

func answerOnce(status int, retryAfter string) respondFunc {
	return func(w http.ResponseWriter, _ *http.Request, call int) {
		if call > 1 {
			w.WriteHeader(http.StatusOK)
			return
		}
		if retryAfter != "" {
			w.Header().Set("Retry-After", retryAfter)
		}
		w.WriteHeader(status)
	}
}

func TestClientSendsNothingToAHostBeforeTheTimeItStated(t *testing.T) {
	cases := map[string]struct {
		status     int
		retryAfter string
	}{
		"429 with seconds": {status: http.StatusTooManyRequests, retryAfter: "120"},
		"503 with seconds": {status: http.StatusServiceUnavailable, retryAfter: "120"},
		"429 with a date": {
			status:     http.StatusTooManyRequests,
			retryAfter: testStart.Add(2 * time.Minute).Format(http.TimeFormat),
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			host := startPageHost(t, answerOnce(c.status, c.retryAfter))
			rig := newClientRig(keepDefaults)
			mustGet(t, rig.client, host.jobsURL)

			rig.clock.Advance(time.Minute)
			early, err := rig.client.Get(t.Context(), host.base+"/other")

			if !errors.Is(err, etiquette.ErrHostHeld) {
				t.Fatalf("answer = %+v, err = %v, want ErrHostHeld", early, err)
			}
			if got := len(host.recorded()); got != 1 {
				t.Fatalf("requests = %d, want 1: nothing is sent while the host is held", got)
			}

			rig.clock.Advance(time.Minute)
			mustGet(t, rig.client, host.base+"/other")
		})
	}
}

func TestClientHoldsNoHostWithoutAStatedTime(t *testing.T) {
	cases := map[string]struct {
		status     int
		retryAfter string
	}{
		"429 with no header": {status: http.StatusTooManyRequests},
		"429 with nonsense":  {status: http.StatusTooManyRequests, retryAfter: "soon"},
		"200 with a header":  {status: http.StatusOK, retryAfter: "120"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			host := startPageHost(t, answerOnce(c.status, c.retryAfter))
			client := newTestClient()
			mustGet(t, client, host.jobsURL)

			mustGet(t, client, host.jobsURL)
		})
	}
}

func TestClientHoldsAHostThatAnAdapterNames(t *testing.T) {
	host := startPageHost(t, answerOK(t, "ok"))
	rig := newClientRig(keepDefaults)
	answer := mustGet(t, rig.client, host.jobsURL)

	rig.client.Hold(answer.Host, testStart.Add(time.Hour))
	rig.client.Hold(answer.Host, testStart.Add(time.Minute))
	rig.clock.Advance(30 * time.Minute)
	early, err := rig.client.Get(t.Context(), host.jobsURL)

	if !errors.Is(err, etiquette.ErrHostHeld) {
		t.Fatalf("answer = %+v, err = %v, want the later time to stand", early, err)
	}
}
