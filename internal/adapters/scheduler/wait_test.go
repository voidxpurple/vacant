package scheduler_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"vacant/internal/adapters/scheduler"
)

func untilCancelled(ctx context.Context, _ time.Duration) error {
	<-ctx.Done()
	return fmt.Errorf("sleep: %w", ctx.Err())
}

func elapsed(context.Context, time.Duration) error { return nil }

func TestSleepUnlessWokenReturnsOnTheWakeSignalAndStopsTheSleep(t *testing.T) {
	wake := make(chan struct{}, 1)
	wake <- struct{}{}
	stopped := false
	sleep := func(ctx context.Context, d time.Duration) error {
		err := untilCancelled(ctx, d)
		stopped = true
		return err
	}

	woken, err := scheduler.SleepUnlessWoken(t.Context(), sleep, time.Hour, wake)

	if !woken || err != nil || !stopped {
		t.Fatalf("woken = %t, err = %v, stopped = %t; want a woken sleep that ended", woken, err, stopped)
	}
}

func TestSleepUnlessWokenReturnsWhenTheSleepEnds(t *testing.T) {
	woken, err := scheduler.SleepUnlessWoken(t.Context(), elapsed, time.Hour, nil)

	if woken || err != nil {
		t.Fatalf("woken = %t, err = %v; want a whole sleep", woken, err)
	}
}

func TestSleepUnlessWokenReportsASleepFailure(t *testing.T) {
	failing := func(context.Context, time.Duration) error { return errBackground }

	woken, err := scheduler.SleepUnlessWoken(t.Context(), failing, time.Hour, nil)

	if woken || !errors.Is(err, errBackground) {
		t.Fatalf("woken = %t, err = %v; want %v", woken, err, errBackground)
	}
}

func TestRunWithinWaitsForARunThatEndsInsideTheBound(t *testing.T) {
	ran := false

	err := scheduler.RunWithin(t.Context(), untilCancelled, time.Hour, func(context.Context) { ran = true })

	if err != nil || !ran {
		t.Fatalf("err = %v, ran = %t; want a finished run", err, ran)
	}
}

func TestRunWithinAbandonsAndCancelsARunPastTheBound(t *testing.T) {
	release := make(chan struct{})
	cancelled := make(chan error, 1)
	run := func(ctx context.Context) {
		<-ctx.Done()
		cancelled <- ctx.Err()
		<-release
	}
	defer close(release)

	err := scheduler.RunWithin(t.Context(), elapsed, time.Hour, run)

	if !errors.Is(err, scheduler.ErrAbandoned) || !errors.Is(<-cancelled, context.Canceled) {
		t.Fatalf("err = %v, want an abandoned run with a cancelled context", err)
	}
}
