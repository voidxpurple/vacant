package testkit_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strings"
	"testing"

	"vacant/internal/testkit"
)

// recorder stands in for *testing.T: it records the failure message and
// stops the goroutine the way FailNow does.
type recorder struct {
	testing.TB
	failed  bool
	message string
}

func (r *recorder) Helper() {}

func (r *recorder) Fatalf(format string, args ...any) {
	r.failed = true
	r.message = fmt.Sprintf(format, args...)
	runtime.Goexit()
}

// run calls fn with a recorder in its own goroutine and returns the recorder
// once fn finished or failed.
func run(fn func(tb testing.TB)) *recorder {
	r := &recorder{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn(r)
	}()
	<-done
	return r
}

func TestLoadFixture(t *testing.T) {
	got := testkit.LoadFixture(t, "sample.txt")
	if want := "first line\nsecond line\n"; string(got) != want {
		t.Fatalf("LoadFixture = %q, want %q", got, want)
	}
}

func TestLoadFixtureMissingNamesThePath(t *testing.T) {
	r := run(func(tb testing.TB) { testkit.LoadFixture(tb, "absent.txt") })
	if !r.failed {
		t.Fatal("LoadFixture did not fail for a missing fixture")
	}
	if !strings.Contains(r.message, "testdata/absent.txt") {
		t.Fatalf("message %q does not name the path", r.message)
	}
}

func TestAssertGoldenEqual(t *testing.T) {
	r := run(func(tb testing.TB) {
		testkit.AssertGolden(tb, "equal", []byte("alpha\nbeta\n"))
	})
	if r.failed {
		t.Fatalf("AssertGolden failed on equal content: %s", r.message)
	}
}

func TestAssertGoldenDifferentPrintsDiff(t *testing.T) {
	r := run(func(tb testing.TB) {
		testkit.AssertGolden(tb, "equal", []byte("alpha\ngamma\n"))
	})
	if !r.failed {
		t.Fatal("AssertGolden did not fail on different content")
	}
	for _, want := range []string{
		"testdata/equal.golden",
		"  alpha",
		"- beta",
		"+ gamma",
	} {
		if !strings.Contains(r.message, want) {
			t.Fatalf("message %q lacks %q", r.message, want)
		}
	}
}

func TestAssertGoldenReportsAddedAndRemovedLines(t *testing.T) {
	r := run(func(tb testing.TB) {
		testkit.AssertGolden(tb, "equal", []byte("beta\nomega\n"))
	})
	if !r.failed {
		t.Fatal("AssertGolden did not fail on different content")
	}
	for _, want := range []string{"- alpha", "  beta", "+ omega"} {
		if !strings.Contains(r.message, want) {
			t.Fatalf("message %q lacks %q", r.message, want)
		}
	}
}

func TestAssertGoldenMissingFailsAndWritesNothing(t *testing.T) {
	r := run(func(tb testing.TB) {
		testkit.AssertGolden(tb, "absent", []byte("anything"))
	})
	if !r.failed {
		t.Fatal("AssertGolden did not fail for a missing golden file")
	}
	if !strings.Contains(r.message, "testdata/absent.golden") {
		t.Fatalf("message %q does not name the path", r.message)
	}
	// A second call fails the same way: the first one created nothing.
	again := run(func(tb testing.TB) {
		testkit.AssertGolden(tb, "absent", []byte("anything"))
	})
	if !again.failed {
		t.Fatal("the golden file was created by the helper")
	}
}

func TestNewServerAnswersLocally(t *testing.T) {
	srv := testkit.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n, err := io.WriteString(w, "pong")
		if err != nil || n != len("pong") {
			t.Errorf("write response: %d bytes, error %v", n, err)
		}
	}))
	if !strings.HasPrefix(srv.URL, "http://127.0.0.1:") {
		t.Fatalf("URL = %q, want a loopback address", srv.URL)
	}
	resp, err := get(srv.URL)
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if err := resp.Body.Close(); err != nil {
		t.Fatalf("close body: %v", err)
	}
	if string(body) != "pong" {
		t.Fatalf("body = %q, want pong", body)
	}
}

func TestNewServerClosesWhenTheTestEnds(t *testing.T) {
	var url string
	t.Run("inner", func(t *testing.T) {
		url = testkit.NewServer(t, http.NotFoundHandler()).URL
	})
	resp, err := get(url)
	if err == nil {
		if cerr := resp.Body.Close(); cerr != nil {
			t.Fatalf("close body: %v", cerr)
		}
		t.Fatal("the server still answers after its test ended")
	}
}

func get(url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("send request: %w", err)
	}
	return resp, nil
}
