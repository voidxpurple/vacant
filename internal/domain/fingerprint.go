package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"sort"
	"strings"
)

// Fingerprint identifies a job across collection runs and sources (R-009):
// the hex sha256 of the normalized company, the normalized title and the
// canonical URL, joined by newlines.
type Fingerprint string

// NewFingerprint returns the fingerprint of a job. Company and title are
// lower-cased and their white space is collapsed. The URL is canonical: see
// canonicalURL. It fails with a *JobError when the URL is not an absolute
// http or https URL.
func NewFingerprint(company, title, rawURL string) (Fingerprint, error) {
	canonical, ok := canonicalURL(rawURL)
	if !ok {
		return "", &JobError{Reason: ReasonSourceURLInvalid}
	}
	sum := sha256.Sum256([]byte(
		normalizeText(company) + "\n" + normalizeText(title) + "\n" + canonical))
	return Fingerprint(hex.EncodeToString(sum[:])), nil
}

// normalizeText lower-cases s and collapses every run of white space into
// one space.
func normalizeText(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(s)), " ")
}

// isTrackingParameter reports whether a query parameter only tracks where a
// visitor came from: the utm_ family and the usual click and campaign ids.
func isTrackingParameter(name string) bool {
	if strings.HasPrefix(name, "utm_") {
		return true
	}
	switch name {
	case "fbclid", "gclid", "msclkid", "mc_cid", "mc_eid":
		return true
	}
	return false
}

// canonicalURL returns the URL in canonical form, and false when raw is not
// an absolute http or https URL with a host. The canonical form has a lower
// case scheme and host, no user information, no default port, no fragment,
// no trailing slash on the path, and a sorted query without tracking
// parameters. The case of the path and of the values is kept, because
// servers treat them as significant.
func canonicalURL(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if (scheme != "http" && scheme != "https") || u.Hostname() == "" {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if port := u.Port(); port != "" && !isDefaultPort(scheme, port) {
		host += ":" + port
	}

	query := u.Query()
	names := make([]string, 0, len(query))
	for name := range query {
		if isTrackingParameter(strings.ToLower(name)) {
			delete(query, name)
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)

	var b strings.Builder
	b.WriteString(scheme + "://" + host)
	b.WriteString(strings.TrimRight(u.EscapedPath(), "/"))
	if len(names) > 0 {
		b.WriteString("?" + query.Encode())
	}
	return b.String(), true
}

func isDefaultPort(scheme, port string) bool {
	return (scheme == "https" && port == "443") || (scheme == "http" && port == "80")
}
