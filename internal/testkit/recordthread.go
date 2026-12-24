package testkit

import (
	"testing"

	"vacant/internal/app"
	"vacant/internal/domain"
)

func MustRecordThread(
	tb testing.TB, repo app.JobRepository, fingerprint domain.Fingerprint, threadID string,
) int {
	tb.Helper()
	queued, err := repo.RecordThread(tb.Context(), fingerprint, threadID)
	if err != nil {
		tb.Fatalf("RecordThread(%s): %v", threadID, err)
	}
	return queued
}
