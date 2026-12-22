package htmltext

import (
	"html"
	"regexp"
	"strings"
)

var (
	scriptBlockPattern = regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script>`)
	styleBlockPattern  = regexp.MustCompile(`(?is)<style\b[^>]*>.*?</style>`)
	commentPattern     = regexp.MustCompile(`(?s)<!--.*?-->`)
	paragraphTag       = regexp.MustCompile(`(?i)</?(?:p|div|h[1-6]|blockquote|ul|ol|pre|section|article|header|footer|hr)(?:\s[^>]*)?/?>`)
	listBreakTag       = regexp.MustCompile(`(?i)</(?:li|tr)>\s*<(?:li|tr)(?:\s[^>]*)?>`)
	lineTag            = regexp.MustCompile(`(?i)<(?:br|li|tr)(?:\s[^>]*)?/?>`)
	cellTag            = regexp.MustCompile(`(?i)</?(?:td|th)(?:\s[^>]*)?/?>`)
	anyTag             = regexp.MustCompile(`<[^>]*>`)
	horizontalSpace    = regexp.MustCompile("[\t \u00a0]+")
)

func PlainText(raw string) string {
	return PlainTextFiltered(raw, nil)
}

func PlainTextFiltered(raw string, skipLine func(string) bool) string {
	text := scriptBlockPattern.ReplaceAllString(raw, "")
	text = styleBlockPattern.ReplaceAllString(text, "")
	text = commentPattern.ReplaceAllString(text, "")
	text = paragraphTag.ReplaceAllString(text, "\n\n")
	text = listBreakTag.ReplaceAllString(text, "\n")
	text = lineTag.ReplaceAllString(text, "\n")
	text = cellTag.ReplaceAllString(text, " ")
	text = anyTag.ReplaceAllString(text, "")
	text = html.UnescapeString(text)
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")

	var lines []string
	pendingBlank := false
	for _, rawLine := range strings.Split(text, "\n") {
		line := strings.TrimSpace(horizontalSpace.ReplaceAllString(rawLine, " "))
		if line == "" {
			if len(lines) > 0 {
				pendingBlank = true
			}
			continue
		}
		if skipLine != nil && skipLine(line) {
			continue
		}
		if pendingBlank {
			lines = append(lines, "")
			pendingBlank = false
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}
