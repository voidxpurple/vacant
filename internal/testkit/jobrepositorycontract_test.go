package testkit_test

import (
	"testing"
	"time"

	"vacant/internal/domain"
	"vacant/internal/testkit"
)

func TestFakeRepositoryPassesTheContract(t *testing.T) {
	testkit.RunJobRepositoryContract(t, func(testing.TB) testkit.RepositoryHarness {
		clock := testkit.NewFakeClock(time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC))
		repo := testkit.NewFakeRepositoryWithClock(clock)
		return testkit.RepositoryHarness{
			Repository: repo,
			Clock:      clock,
			Rejections: func(testing.TB) []testkit.StoredRejection { return repo.Rejections() },
			GoneAt:     func(_ testing.TB, fingerprint domain.Fingerprint) time.Time { return repo.GoneAt(fingerprint) },
			Reopen:     func(testing.TB) testkit.ContractRepository { return repo },
		}
	})
}
