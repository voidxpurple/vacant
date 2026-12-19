package scheduler

import "context"

func Background(ctx context.Context, run func(context.Context) error, report func(error)) (stop func()) {
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := run(runCtx); err != nil {
			report(err)
		}
	}()
	return func() {
		cancel()
		<-done
	}
}
