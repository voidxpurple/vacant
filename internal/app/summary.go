package app

import (
	"regexp"
	"strings"
	"unicode/utf16"

	"vacant/internal/domain"
)

const summaryEllipsis = "…"

var (
	htmlCommentPattern    = regexp.MustCompile(`<!--[\s\S]*?-->`)
	markdownImagePattern  = regexp.MustCompile(`!\[([^\]]*)\]\([^)]+\)`)
	markdownLinkPattern   = regexp.MustCompile(`\[([^\]]+)\]\([^)]+\)`)
	boldAsteriskPattern   = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	boldUnderscorePattern = regexp.MustCompile(`__([^_]+)__`)
	strikePattern         = regexp.MustCompile(`~~([^~]+)~~`)
	inlineCodePattern     = regexp.MustCompile("`([^`]+)`")
	italicAsteriskPattern = regexp.MustCompile(`\*([^*\s][^*]*?[^*\s]|[^*\s])\*`)
	italicUnderPattern    = regexp.MustCompile(`(^|[^\pL\pN])_([^_\s][^_]*?[^_\s]|[^_\s])_([^\pL\pN]|$)`)
	headingPattern        = regexp.MustCompile(`^#{1,6}[ \t]+`)
	trailingHeadingHash   = regexp.MustCompile(`[ \t]+#+$`)
	taskBulletPattern     = regexp.MustCompile(`^[-*+][ \t]+\[[ xX]\][ \t]+`)
	unorderedListPattern  = regexp.MustCompile(`^[*+][ \t]+`)
	codeFencePattern      = regexp.MustCompile("^(`{3,}|~{3,})")
	horizontalSpace       = regexp.MustCompile(`[ \t]+`)
)

func ShortenSummary(body string) string {
	lines := cleanSummaryLines(body)
	text := strings.Join(lines, "\n")
	if utf16Units(text) <= domain.MaxSummaryLength {
		return text
	}
	return cutAtWord(lines, domain.MaxSummaryLength)
}

func cutAtWord(lines []string, limit int) string {
	return truncateSummaryLines(lines, limit-utf16Units(summaryEllipsis)) + summaryEllipsis
}

func utf16Units(s string) int { return len(utf16.Encode([]rune(s))) }

func cleanSummaryLines(body string) []string {
	normalized := strings.ReplaceAll(body, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	normalized = htmlCommentPattern.ReplaceAllString(normalized, "")

	rawLines := strings.Split(normalized, "\n")
	cleaned := make([]string, 0, len(rawLines))
	pendingBlank := false

	for _, raw := range rawLines {
		trimmed := strings.TrimSpace(raw)
		if codeFencePattern.MatchString(trimmed) || isHorizontalRule(trimmed) {
			if len(cleaned) > 0 {
				pendingBlank = true
			}
			continue
		}
		line := cleanSummaryLine(trimmed)
		if line == "" {
			if len(cleaned) > 0 {
				pendingBlank = true
			}
			continue
		}
		if pendingBlank {
			cleaned = append(cleaned, "")
			pendingBlank = false
		}
		cleaned = append(cleaned, line)
	}
	return cleaned
}

func isHorizontalRule(line string) bool {
	if len(line) < 3 {
		return false
	}
	var mark byte
	count := 0
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if ch == ' ' || ch == '\t' {
			continue
		}
		if ch != '-' && ch != '*' && ch != '_' {
			return false
		}
		if mark == 0 {
			mark = ch
		} else if ch != mark {
			return false
		}
		count++
	}
	return count >= 3
}

func cleanSummaryLine(line string) string {
	for strings.HasPrefix(line, ">") {
		line = strings.TrimSpace(strings.TrimPrefix(line, ">"))
	}
	line = headingPattern.ReplaceAllString(line, "")
	line = trailingHeadingHash.ReplaceAllString(line, "")
	line = taskBulletPattern.ReplaceAllString(line, "- ")
	line = unorderedListPattern.ReplaceAllString(line, "- ")
	line = stripInlineMarkdown(line)
	line = horizontalSpace.ReplaceAllString(line, " ")
	return strings.TrimSpace(line)
}

func stripInlineMarkdown(line string) string {
	line = markdownImagePattern.ReplaceAllString(line, "$1")
	line = markdownLinkPattern.ReplaceAllString(line, "$1")
	line = inlineCodePattern.ReplaceAllString(line, "$1")
	line = boldAsteriskPattern.ReplaceAllString(line, "$1")
	line = boldUnderscorePattern.ReplaceAllString(line, "$1")
	line = strikePattern.ReplaceAllString(line, "$1")
	line = italicAsteriskPattern.ReplaceAllString(line, "$1")
	line = italicUnderPattern.ReplaceAllString(line, "$1$2$3")
	return line
}

func truncateSummaryLines(lines []string, room int) string {
	kept := ""
	pendingBlank := false
	for _, line := range lines {
		if line == "" {
			pendingBlank = true
			continue
		}
		for i, word := range strings.Fields(line) {
			sep := wordSeparator(kept, i, pendingBlank)
			next := kept + sep + word
			if utf16Units(next) > room {
				return kept
			}
			kept = next
			pendingBlank = false
		}
	}
	return kept
}

func wordSeparator(kept string, wordIndex int, pendingBlank bool) string {
	if kept == "" {
		return ""
	}
	if wordIndex > 0 {
		return " "
	}
	if pendingBlank {
		return "\n\n"
	}
	return "\n"
}
