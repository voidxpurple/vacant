package domain_test

import (
	"strings"
	"testing"
	"time"

	"vacant/internal/domain"
)

func keptApplyLink(t *testing.T, link string) string {
	t.Helper()
	c := validCandidate(t)
	c.ApplyLink = link
	job, err := domain.NewJobKeepingApplyLink(c)
	if err != nil {
		t.Fatalf("NewJobKeepingApplyLink: %v", err)
	}
	return job.ApplyLink()
}

func TestAKeptApplyLinkHasItsTrackingParameters(t *testing.T) {
	link := "https://jobs.example/apply/7?utm_source=api&id=7"

	if got := keptApplyLink(t, link); got != link {
		t.Fatalf("ApplyLink = %q, want %q", got, link)
	}
}

func TestAKeptApplyLinkIsStillASCII(t *testing.T) {
	got := keptApplyLink(t, "https://jobs.example/"+string(rune(0xe3))+"?utm_source=api")

	if want := "https://jobs.example/%C3%A3?utm_source=api"; got != want {
		t.Fatalf("ApplyLink = %q, want %q", got, want)
	}
}

func TestAKeptApplyLinkStaysInItsBoundAndIsAWebLink(t *testing.T) {
	prefix := "https://jobs.example/?utm_source="
	for link, reason := range map[string]domain.RejectionReason{
		prefix + strings.Repeat("a", domain.MaxApplyLinkLength-len(prefix)+1): domain.ReasonApplyLinkTooLong,
		"ftp://jobs.example/a": domain.ReasonApplyLinkInvalid,
	} {
		c := validCandidate(t)
		c.ApplyLink = link

		job, err := domain.NewJobKeepingApplyLink(c)

		wantReason(t, err, reason)
		if got := job.ApplyLink(); got != "" {
			t.Errorf("rejected job has the apply link %q", got)
		}
	}
}

func TestAJobKeepsItsExpiryDateWhichIsOptional(t *testing.T) {
	c := validCandidate(t)
	without, err := domain.NewJob(c)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	c.ExpiresAt = time.Date(2027, time.January, 18, 0, 0, 0, 0, time.UTC)
	with, err := domain.NewJob(c)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}

	if !without.ExpiresAt().IsZero() || !with.ExpiresAt().Equal(c.ExpiresAt) {
		t.Fatalf("expiry = %v and %v, want none and %v", without.ExpiresAt(), with.ExpiresAt(), c.ExpiresAt)
	}
	if without.Fingerprint() != with.Fingerprint() {
		t.Fatal("the expiry date changed the fingerprint")
	}
}
