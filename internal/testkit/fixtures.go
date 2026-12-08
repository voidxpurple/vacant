package testkit

import (
	"bytes"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testdataDir = "testdata"

func LoadFixture(tb testing.TB, name string) []byte {
	tb.Helper()
	path := filepath.Join(testdataDir, name)
	data, err := fs.ReadFile(os.DirFS(testdataDir), name)
	if err != nil {
		tb.Fatalf("fixture %s: %v", path, err)
	}
	return data
}

func AssertGolden(tb testing.TB, name string, got []byte) {
	tb.Helper()
	path := filepath.Join(testdataDir, name+".golden")
	want, err := fs.ReadFile(os.DirFS(testdataDir), name+".golden")
	if err != nil {
		tb.Fatalf("golden file %s: %v", path, err)
	}
	if bytes.Equal(want, got) {
		return
	}
	tb.Fatalf("output differs from %s (- golden, + got):\n%s",
		path, lineDiff(string(want), string(got)))
}

func NewServer(tb testing.TB, handler http.Handler) *httptest.Server {
	tb.Helper()
	srv := httptest.NewServer(handler)
	tb.Cleanup(srv.Close)
	return srv
}

func lineDiff(want, got string) string {
	a := strings.SplitAfter(want, "\n")
	b := strings.SplitAfter(got, "\n")
	a = trimEmpty(a)
	b = trimEmpty(b)

	// why: lcs[i][j] is the length of the common subsequence of a[i:] and b[j:]
	lcs := make([][]int, len(a)+1)
	for i := range lcs {
		lcs[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			switch {
			case a[i] == b[j]:
				lcs[i][j] = lcs[i+1][j+1] + 1
			case lcs[i+1][j] >= lcs[i][j+1]:
				lcs[i][j] = lcs[i+1][j]
			default:
				lcs[i][j] = lcs[i][j+1]
			}
		}
	}

	var out strings.Builder
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		switch {
		case i < len(a) && j < len(b) && a[i] == b[j]:
			writeLine(&out, "  ", a[i])
			i++
			j++
		case j == len(b) || (i < len(a) && lcs[i+1][j] >= lcs[i][j+1]):
			writeLine(&out, "- ", a[i])
			i++
		default:
			writeLine(&out, "+ ", b[j])
			j++
		}
	}
	return out.String()
}

func trimEmpty(lines []string) []string {
	if n := len(lines); n > 0 && lines[n-1] == "" {
		return lines[:n-1]
	}
	return lines
}

func writeLine(out *strings.Builder, prefix, line string) {
	out.WriteString(prefix)
	out.WriteString(strings.TrimSuffix(line, "\n"))
	out.WriteString("\n")
}
