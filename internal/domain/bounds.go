package domain

import (
	"fmt"
	"strings"
	"unicode/utf16"
)

const (
	MaxTitleLength      = 150
	MaxCompanyLength    = 100
	MaxSourceNameLength = 40
	MaxSourceURLLength  = 300
	MaxApplyLinkLength  = 400
	MaxSummaryLength    = 1500
)

func utf16Length(s string) int {
	n := 0
	for _, r := range s {
		n += len(utf16.Encode([]rune{r}))
	}
	return n
}

func tooLong(s string, limit int, reason RejectionReason) error {
	if utf16Length(s) > limit {
		return &JobError{Reason: reason}
	}
	return nil
}

func asciiLink(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if r < 0x80 {
			b.WriteRune(r)
			continue
		}
		for _, octet := range []byte(string(r)) {
			fmt.Fprintf(&b, "%%%02X", octet)
		}
	}
	return b.String()
}

func withoutTrackingParameters(link string) string {
	rest, fragment, hasFragment := strings.Cut(link, "#")
	base, query, hasQuery := strings.Cut(rest, "?")
	if hasQuery {
		kept := []string{}
		for _, pair := range strings.Split(query, "&") {
			name := strings.SplitN(pair, "=", 2)[0]
			if !isTrackingParameter(strings.ToLower(name)) {
				kept = append(kept, pair)
			}
		}
		base += "?" + strings.Join(kept, "&")
		if len(kept) == 0 {
			base = strings.TrimSuffix(base, "?")
		}
	}
	if hasFragment {
		base += "#" + fragment
	}
	return base
}

func checkBounds(c JobCandidate, sourceURL, applyLink string) error {
	checks := []struct {
		value  string
		max    int
		reason RejectionReason
	}{
		{c.Title, MaxTitleLength, ReasonTitleTooLong},
		{c.Company, MaxCompanyLength, ReasonCompanyTooLong},
		{c.SourceName, MaxSourceNameLength, ReasonSourceNameTooLong},
		{sourceURL, MaxSourceURLLength, ReasonSourceURLTooLong},
		{applyLink, MaxApplyLinkLength, ReasonApplyLinkTooLong},
		{c.Summary, MaxSummaryLength, ReasonSummaryTooLong},
	}
	for _, check := range checks {
		if err := tooLong(strings.TrimSpace(check.value), check.max, check.reason); err != nil {
			return err
		}
	}
	return nil
}

func ValidLogURL(raw string, maxUnits int) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.ContainsAny(trimmed, " \t\r\n") {
		return "", false
	}
	canonical, ok := canonicalURL(trimmed)
	if !ok || canonical == "" {
		return "", false
	}
	encoded := asciiLink(trimmed)
	if utf16Length(encoded) > maxUnits {
		return "", false
	}
	return encoded, true
}
