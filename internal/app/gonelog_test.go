package app_test

import (
	"strings"
	"testing"

	"vacant/internal/app"
)

func TestAFailedActionIsLoggedWithItsStepStatusAndErrorCode(t *testing.T) {
	cases := map[string]struct {
		err  error
		want []string
	}{
		"discord answer": {
			err:  &app.GonePostError{Step: "lock", Status: 403, Code: 50013, Err: errBoom},
			want: []string{"level=WARN", "step=lock", "status=403", "code=50013"},
		},
		"failure with no step": {
			err:  errBoom,
			want: []string{"level=WARN", "step=unknown", "status=0", "code=0"},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			g := newGoneHarness(t, byStatusClose, 3, jobURL)
			run(t, g.harness)
			g.listClosed(jobURL)
			g.poster.FailWith(c.err)

			run(t, g.harness)

			for _, want := range c.want {
				if !strings.Contains(g.logs.String(), want) {
					t.Errorf("log = %q, want %q", g.logs.String(), want)
				}
			}
		})
	}
}
