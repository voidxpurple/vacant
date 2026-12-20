package discord

import "testing"

func TestParseSearchQueryNamesTheReasonOfANonNumericMinimumSalary(t *testing.T) {
	query, qErr := parseSearchQuery(map[string]string{SearchOptionMinSalary: "abc"})

	if query.MinSalary != 0 {
		t.Fatalf("MinSalary = %d, want 0", query.MinSalary)
	}
	if qErr == nil {
		t.Fatal("parseSearchQuery accepted a non-numeric minimum salary")
	}
	if qErr.Field != "minimum_salary" || qErr.Reason != "not-a-number" {
		t.Fatalf("error = %+v, want field minimum_salary and reason not-a-number", qErr)
	}
}

func TestIsKnownRootAcceptsTheSearchRoots(t *testing.T) {
	for _, root := range []string{SearchRoot, SearchRootPortuguese, CommandRoot, NotifyRoot, "notificar"} {
		if !isKnownRoot(root) {
			t.Fatalf("isKnownRoot(%q) = false, want true", root)
		}
	}
	if isKnownRoot("unknown") {
		t.Fatal("isKnownRoot(unknown) = true, want false")
	}
}
