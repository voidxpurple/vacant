package testkit_test

import (
	"testing"

	"vacant/internal/testkit"
)

func TestFakeLastRunsPassTheContract(t *testing.T) {
	testkit.RunLastRunContract(t, func(testing.TB) testkit.LastRunHarness {
		harness := testkit.LastRunHarness{Runs: testkit.NewFakeLastRuns()}
		harness.Reopen = func(testing.TB) testkit.LastRunHarness { return harness }
		return harness
	})
}
