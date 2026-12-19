package scheduler_test

import (
	"context"
	"errors"
	"testing"

	"vacant/internal/adapters/scheduler"
)

var errBackground = errors.New("background")

func TestBackgroundStopCancelsAndWaitsForTheRun(t *testing.T) {
	finished := false
	stop := scheduler.Background(context.Background(), func(ctx context.Context) error {
		<-ctx.Done()
		finished = true
		return nil
	}, func(error) { t.Error("report called") })

	stop()

	if !finished {
		t.Fatal("stop returned before the run finished")
	}
}

func TestBackgroundReportsTheErrorOfTheRun(t *testing.T) {
	var got error
	stop := scheduler.Background(context.Background(), func(context.Context) error {
		return errBackground
	}, func(err error) { got = err })

	stop()

	if !errors.Is(got, errBackground) {
		t.Fatalf("reported = %v, want %v", got, errBackground)
	}
}
