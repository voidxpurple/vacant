package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"sort"
	"strings"
)

type Fingerprint string

func NewFingerprint(company, title, rawURL string) (Fingerprint, error) {
	canonical, ok := canonicalURL(rawURL)
	if !ok {
		return "", &JobError{Reason: ReasonSourceURLInvalid}
	}
	sum := sha256.Sum256([]byte(
		normalizeText(company) + "\n" + normalizeText(title) + "\n" + canonical))
	return Fingerprint(hex.EncodeToString(sum[:])), nil
}

func normalizeText(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(s)), " ")
}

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
	// why: servers treat the case of the path and of the values as significant
	b.WriteString(strings.TrimRight(u.EscapedPath(), "/"))
	if len(names) > 0 {
		b.WriteString("?" + query.Encode())
	}
	return b.String(), true
}

func isDefaultPort(scheme, port string) bool {
	return (scheme == "https" && port == "443") || (scheme == "http" && port == "80")
}
