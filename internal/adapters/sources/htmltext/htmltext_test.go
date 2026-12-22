package htmltext_test

import (
	"strings"
	"testing"

	"vacant/internal/adapters/sources/htmltext"
)

func TestPlainTextConvertsBlocksListsEntitiesAndStripsScriptsAndComments(t *testing.T) {
	cases := map[string]struct {
		raw  string
		want string
	}{
		"empty": {raw: "   ", want: ""},
		"blocks lists entities and tables": {
			raw: `<!-- hidden --><script>alert(1)</script><style>body{}</style>` +
				`<h2>About&nbsp;role</h2>` +
				`<p>Build tools &amp; APIs where x &lt; y.<br />Line&nbsp;two.</p>` +
				`<ul><li>First</li><li>Second</li></ul>` +
				`<table><tr><td>Go</td><td>SQL</td></tr></table>`,
			want: "About role\n\nBuild tools & APIs where x < y.\nLine two.\n\nFirst\nSecond\n\nGo SQL",
		},
		"normalizes carriage returns": {
			raw:  "<p>Line 1\r\nLine 2\rLine 3</p>",
			want: "Line 1\nLine 2\nLine 3",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := htmltext.PlainText(tc.raw); got != tc.want {
				t.Fatalf("PlainText = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestPlainTextFilteredSkipsMatchingLinesWithoutExtraBlankLines(t *testing.T) {
	raw := `<p>Metadata: skip</p><p>Keep first</p><p>Metadata: skip again</p><p>Keep second</p>`
	got := htmltext.PlainTextFiltered(raw, func(line string) bool {
		return strings.HasPrefix(line, "Metadata:")
	})
	want := "Keep first\n\nKeep second"
	if got != want {
		t.Fatalf("PlainTextFiltered = %q, want %q", got, want)
	}
}
