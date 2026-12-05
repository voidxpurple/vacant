package architecture_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

// parseLists decodes a YAML document that maps keys to lists of strings.
// A duplicate key, a scalar where a list is expected and a non-string item
// are errors.
func parseLists(data string) (map[string][]string, error) {
	out := map[string][]string{}
	if err := yaml.Unmarshal([]byte(data), &out); err != nil {
		return nil, fmt.Errorf("decode yaml: %w", err)
	}
	return out, nil
}

func readLists(path string) (map[string][]string, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return parseLists(string(data))
}

// loadLists reads the YAML file at path with the one parser of this module.
func loadLists(t *testing.T, path string) map[string][]string {
	t.Helper()
	lists, err := readLists(path)
	if err != nil {
		t.Fatal(err)
	}
	return lists
}

func TestParseListsReadsKeysAndLists(t *testing.T) {
	in := "# comment\ncmd:\n  - app\n  - domain\ndomain: []\n"
	got, err := parseLists(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || strings.Join(got["cmd"], ",") != "app,domain" {
		t.Fatalf("got %v", got)
	}
	if v, ok := got["domain"]; !ok || len(v) != 0 {
		t.Fatalf("domain = %v, %v", v, ok)
	}
}

func TestParseListsRejectsDuplicateKey(t *testing.T) {
	inputs := map[string]string{
		"dependency table": "cmd:\n  - app\ncmd:\n  - domain\n",
		"catalogs":         "areas:\n  - backend\nareas:\n  - qa\n",
	}
	for name, in := range inputs {
		t.Run(name, func(t *testing.T) {
			if got, err := parseLists(in); err == nil {
				t.Fatalf("parseLists(%q) = %v, want an error", in, got)
			}
		})
	}
}

func TestParseListsRejectsMalformedInput(t *testing.T) {
	inputs := []string{
		"  - app\n",
		"- app\n",
		"cmd: x\n",
		"cmd:\n  app\n",
		"noColon\n",
		"cmd:\n  - [a, b]\n",
		"cmd:\n  - {a: b}\n",
		"cmd:\n  a: b\n",
		"cmd: [a\n",
	}
	for _, in := range inputs {
		if got, err := parseLists(in); err == nil {
			t.Errorf("parseLists(%q) = %v, want an error", in, got)
		}
	}
}

func TestReadListsReportsMissingFile(t *testing.T) {
	got, err := readLists(filepath.Join(t.TempDir(), "missing.yaml"))
	if err == nil {
		t.Fatalf("readLists = %v, want an error", got)
	}
}

func TestReadListsRejectsDuplicateKeyInFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dup.yaml")
	if err := os.WriteFile(path, []byte("a:\n  - x\na:\n  - y\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := readLists(path); err == nil {
		t.Fatalf("readLists = %v, want an error", got)
	}
}
