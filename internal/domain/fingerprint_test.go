package domain_test

import (
	"errors"
	"testing"

	"vacant/internal/domain"
)

func TestNewFingerprintIgnoresCapitalizationAndSpacing(t *testing.T) {
	base, err := domain.NewFingerprint("Acme", "Backend Developer", "https://jobs.example/jobs/1")
	if err != nil {
		t.Fatalf("NewFingerprint: %v", err)
	}
	same := []struct{ name, company, title, url string }{
		{"company case", "ACME", "Backend Developer", "https://jobs.example/jobs/1"},
		{"title case", "Acme", "BACKEND developer", "https://jobs.example/jobs/1"},
		{"outer space", "  Acme ", "\tBackend Developer\n", "https://jobs.example/jobs/1"},
		{"inner space", "Acme", "Backend   Developer", "https://jobs.example/jobs/1"},
		{"host case", "Acme", "Backend Developer", "HTTPS://Jobs.EXAMPLE/jobs/1"},
		{"utm parameters", "Acme", "Backend Developer", "https://jobs.example/jobs/1?utm_source=x&utm_medium=y"},
		{"click ids", "Acme", "Backend Developer", "https://jobs.example/jobs/1?fbclid=1&gclid=2"},
		{"fragment", "Acme", "Backend Developer", "https://jobs.example/jobs/1#apply"},
		{"trailing slash", "Acme", "Backend Developer", "https://jobs.example/jobs/1/"},
		{"default port", "Acme", "Backend Developer", "https://jobs.example:443/jobs/1"},
	}
	for _, tt := range same {
		t.Run(tt.name, func(t *testing.T) {
			got, err := domain.NewFingerprint(tt.company, tt.title, tt.url)
			if err != nil {
				t.Fatalf("NewFingerprint: %v", err)
			}
			if got != base {
				t.Fatalf("fingerprint %s differs from %s", got, base)
			}
		})
	}
}

func TestNewFingerprintKeepsIdentifyingParameters(t *testing.T) {
	a, err := domain.NewFingerprint("Acme", "Dev", "https://jobs.example/jobs?id=1&utm_source=x")
	if err != nil {
		t.Fatalf("NewFingerprint: %v", err)
	}
	b, err := domain.NewFingerprint("Acme", "Dev", "https://jobs.example/jobs?utm_source=y&id=1")
	if err != nil {
		t.Fatalf("NewFingerprint: %v", err)
	}
	if a != b {
		t.Fatal("parameter order or tracking values changed the fingerprint")
	}
	c, err := domain.NewFingerprint("Acme", "Dev", "https://jobs.example/jobs?id=2")
	if err != nil {
		t.Fatalf("NewFingerprint: %v", err)
	}
	if a == c {
		t.Fatal("a different id gave the same fingerprint")
	}
}

func TestNewFingerprintDiffers(t *testing.T) {
	base, err := domain.NewFingerprint("Acme", "Dev", "https://jobs.example/jobs/1")
	if err != nil {
		t.Fatalf("NewFingerprint: %v", err)
	}
	different := []struct{ name, company, title, url string }{
		{"company", "Other", "Dev", "https://jobs.example/jobs/1"},
		{"title", "Acme", "Senior Dev", "https://jobs.example/jobs/1"},
		{"path", "Acme", "Dev", "https://jobs.example/jobs/2"},
		{"path case", "Acme", "Dev", "https://jobs.example/Jobs/1"},
		{"host", "Acme", "Dev", "https://other.example/jobs/1"},
		{"field boundary", "AcmeDev", "", "https://jobs.example/jobs/1"},
	}
	for _, tt := range different {
		t.Run(tt.name, func(t *testing.T) {
			got, err := domain.NewFingerprint(tt.company, tt.title, tt.url)
			if err != nil {
				t.Fatalf("NewFingerprint: %v", err)
			}
			if got == base {
				t.Fatalf("fingerprint equals the base one")
			}
		})
	}
}

func TestNewFingerprintIsAStableSHA256(t *testing.T) {
	got, err := domain.NewFingerprint("Acme", "Dev", "https://jobs.example/jobs/1")
	if err != nil {
		t.Fatalf("NewFingerprint: %v", err)
	}
	// sha256 of "acme\ndev\nhttps://jobs.example/jobs/1", computed with
	// sha256sum: the normalized company, title and canonical URL joined by
	// newlines.
	const want = "9002056dbde50b2aa45f56ca911e7a01f0b64c7d680a8ea21286c219e74d4e86"
	if string(got) != want {
		t.Fatalf("fingerprint = %s, want %s", got, want)
	}
}

func TestNewFingerprintRejectsAnUnusableURL(t *testing.T) {
	for _, raw := range []string{"", "not a url", "/relative", "ftp://jobs.example/x", "https://", "https://jobs.example:port/x"} {
		t.Run(raw, func(t *testing.T) {
			fp, err := domain.NewFingerprint("Acme", "Dev", raw)
			if fp != "" {
				t.Fatalf("got fingerprint %s for an unusable URL", fp)
			}
			if !errors.Is(err, domain.ErrInvalidJob) {
				t.Fatalf("NewFingerprint error = %v, want ErrInvalidJob", err)
			}
		})
	}
}
