package scheduler

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var ErrAbandoned = errors.New("run abandoned past its bound")

func SleepUnlessWoken(ctx context.Context, sleep Sleep, d time.Duration, wake <-chan struct{}) (bool, error) {
	sleepCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var sleepErr error
	slept := make(chan struct{})
	go func() {
		defer close(slept)
		sleepErr = sleep(sleepCtx, d)
	}()
	select {
	case <-wake:
		cancel()
		<-slept
		return true, nil
	case <-slept:
		if sleepErr != nil {
			return false, fmt.Errorf("sleep: %w", sleepErr)
		}
		return false, nil
	}
}

func RunWithin(ctx context.Context, sleep Sleep, bound time.Duration, run func(context.Context)) error {
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		run(runCtx)
	}()
	var sleepErr error
	expired := make(chan struct{})
	go func() {
		defer close(expired)
		sleepErr = sleep(runCtx, bound)
	}()
	select {
	case <-done:
		cancel()
		<-expired
		return nil
	case <-expired:
		if sleepErr != nil {
			return fmt.Errorf("%w: %w", ErrAbandoned, sleepErr)
		}
		return ErrAbandoned
	}
}
