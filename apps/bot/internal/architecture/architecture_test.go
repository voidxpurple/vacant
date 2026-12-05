package architecture_test

import (
	"bufio"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

const tablePath = "../../../../config/architecture/dependencies.yaml"

// wantEdges holds the edges of R-027, written out independently of the
// table so that a change to the table is caught.
var wantEdges = map[string][]string{
	"cmd":      {"adapters", "app", "domain"},
	"adapters": {"app", "domain"},
	"app":      {"domain"},
	"testkit":  {"app", "domain"},
	"domain":   {},
}

var wantPackages = []string{
	"cmd/vacant",
	"internal/adapters/config",
	"internal/adapters/discord",
	"internal/adapters/httpserver",
	"internal/adapters/logging",
	"internal/adapters/scheduler",
	"internal/adapters/storage",
	"internal/app",
	"internal/domain",
	"internal/testkit",
}

// parseTable reads the flat YAML subset of the table: `layer:` or
// `layer: []` lines, each followed by `  - target` lines.
func parseTable(data string) (map[string][]string, error) {
	table := map[string][]string{}
	current := ""
	sc := bufio.NewScanner(strings.NewReader(data))
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		if strings.HasPrefix(line, " ") {
			item, ok := strings.CutPrefix(strings.TrimSpace(line), "- ")
			if !ok || current == "" {
				return nil, fmt.Errorf("line %d: unexpected %q", n, line)
			}
			table[current] = append(table[current], strings.TrimSpace(item))
			continue
		}
		name, rest, ok := strings.Cut(line, ":")
		rest = strings.TrimSpace(rest)
		if !ok || (rest != "" && rest != "[]") {
			return nil, fmt.Errorf("line %d: unexpected %q", n, line)
		}
		current = strings.TrimSpace(name)
		table[current] = []string{}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("scan table: %w", err)
	}
	return table, nil
}

func layerOf(rel string) string {
	switch {
	case strings.HasPrefix(rel, "cmd/"):
		return "cmd"
	case strings.HasPrefix(rel, "internal/adapters/"):
		return "adapters"
	}
	for _, layer := range []string{"app", "domain", "testkit"} {
		root := "internal/" + layer
		if rel == root || strings.HasPrefix(rel, root+"/") {
			return layer
		}
	}
	return ""
}

// exempt reports whether a package under internal/ may belong to no
// layer: the package that holds this test.
func exempt(rel string) bool {
	return rel == "internal/architecture" ||
		strings.HasPrefix(rel, "internal/architecture/")
}

func modulePath(t *testing.T, root string) string {
	t.Helper()
	r, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	})
	data, err := r.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range strings.Split(string(data), "\n") {
		if m, ok := strings.CutPrefix(l, "module "); ok {
			return strings.TrimSpace(m)
		}
	}
	t.Fatal("go.mod has no module line")
	return ""
}

// violations lists every production import under root that crosses an
// edge missing from the table.
func violations(t *testing.T, root string, table map[string][]string) []string {
	t.Helper()
	mod := modulePath(t, root)
	var out []string
	reported := map[string]bool{}
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") ||
			strings.HasSuffix(path, "_test.go") {
			return err
		}
		relFile, err := filepath.Rel(root, path)
		if err != nil {
			return fmt.Errorf("relative path of %s: %w", path, err)
		}
		relFile = filepath.ToSlash(relFile)
		pkg := filepath.ToSlash(filepath.Dir(relFile))
		from := layerOf(pkg)
		if from == "" {
			if strings.HasPrefix(pkg, "internal/") && !exempt(pkg) && !reported[pkg] {
				reported[pkg] = true
				out = append(out, fmt.Sprintf("package %s belongs to no layer", pkg))
			}
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return fmt.Errorf("parse %s: %w", path, err)
		}
		for _, imp := range f.Imports {
			p, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return fmt.Errorf("unquote import in %s: %w", path, err)
			}
			var to string
			if rel, ok := strings.CutPrefix(p, mod+"/"); ok {
				to = layerOf(rel)
				if to == "" {
					to = "?" + rel
				}
			} else if strings.Contains(strings.SplitN(p, "/", 2)[0], ".") {
				if from == "domain" {
					out = append(out, fmt.Sprintf("%s imports third-party %s", relFile, p))
				}
				continue
			} else {
				continue
			}
			if to == from {
				continue
			}
			allowed := false
			for _, a := range table[from] {
				allowed = allowed || a == to
			}
			if !allowed {
				out = append(out, fmt.Sprintf("%s (%s) imports %s (%s)", relFile, from, p, to))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func loadTable(t *testing.T) map[string][]string {
	t.Helper()
	data, err := os.ReadFile(tablePath)
	if err != nil {
		t.Fatal(err)
	}
	table, err := parseTable(string(data))
	if err != nil {
		t.Fatal(err)
	}
	return table
}

func TestTableHoldsOnlyTheEdgesOfR027(t *testing.T) {
	table := loadTable(t)
	if len(table) != len(wantEdges) {
		t.Fatalf("table has %d layers, want %d", len(table), len(wantEdges))
	}
	for layer, want := range wantEdges {
		got := append([]string(nil), table[layer]...)
		sort.Strings(got)
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s: got %v, want %v", layer, got, want)
		}
	}
}

func TestLayoutPackagesExist(t *testing.T) {
	for _, p := range wantPackages {
		files, err := filepath.Glob(filepath.Join("../..", p, "*.go"))
		if err != nil || len(files) == 0 {
			t.Errorf("package %s has no Go file", p)
		}
	}
}

func TestModuleRespectsTheTable(t *testing.T) {
	if v := violations(t, "../..", loadTable(t)); len(v) != 0 {
		t.Fatalf("forbidden imports:\n%s", strings.Join(v, "\n"))
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestForbiddenImportsFail(t *testing.T) {
	const mod = "example.test/m"
	cases := []struct {
		name, dir, imp string
	}{
		{"domain imports app", "internal/domain", mod + "/internal/app"},
		{"domain imports third party", "internal/domain", "github.com/x/y"},
		{"app imports adapters", "internal/app", mod + "/internal/adapters/storage"},
		{"app imports testkit", "internal/app", mod + "/internal/testkit"},
		{"adapters import cmd", "internal/adapters/storage", mod + "/cmd/vacant"},
		{"domain sub-package imports app", "internal/domain/job", mod + "/internal/app"},
		{"domain sub-package imports third party", "internal/domain/job", "github.com/x/y"},
		{"app sub-package imports adapters", "internal/app/usecase", mod + "/internal/adapters/storage"},
		{"app imports testkit sub-package", "internal/app", mod + "/internal/testkit/fakes"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			writeFile(t, filepath.Join(root, "go.mod"), "module "+mod+"\n")
			writeFile(t, filepath.Join(root, c.dir, "x.go"),
				"package x\n\nimport _ \""+c.imp+"\"\n")
			if v := violations(t, root, wantEdges); len(v) != 1 {
				t.Fatalf("got %v, want one violation", v)
			}
		})
	}
}

func TestAllowedSubPackageImportsPass(t *testing.T) {
	const mod = "example.test/m"
	cases := []struct {
		name, dir, imp string
	}{
		{"app imports domain sub-package", "internal/app", mod + "/internal/domain/job"},
		{"adapter imports app sub-package", "internal/adapters/storage", mod + "/internal/app/usecase"},
		{"testkit sub-package imports app", "internal/testkit/fakes", mod + "/internal/app"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			writeFile(t, filepath.Join(root, "go.mod"), "module "+mod+"\n")
			writeFile(t, filepath.Join(root, c.dir, "x.go"),
				"package x\n\nimport _ \""+c.imp+"\"\n")
			if v := violations(t, root, wantEdges); len(v) != 0 {
				t.Fatalf("got %v, want none", v)
			}
		})
	}
}

func TestPackageInNoLayerFails(t *testing.T) {
	const mod = "example.test/m"
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module "+mod+"\n")
	writeFile(t, filepath.Join(root, "internal/util/x.go"), "package util\n")
	writeFile(t, filepath.Join(root, "internal/architecture/x.go"), "package architecture\n")
	v := violations(t, root, wantEdges)
	if len(v) != 1 || !strings.Contains(v[0], "internal/util") {
		t.Fatalf("got %v, want one violation naming internal/util", v)
	}
}

func TestAllowedImportsPass(t *testing.T) {
	const mod = "example.test/m"
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module "+mod+"\n")
	writeFile(t, filepath.Join(root, "internal/app/x.go"),
		"package x\n\nimport (\n\t_ \"fmt\"\n\t_ \""+mod+"/internal/domain\"\n)\n")
	writeFile(t, filepath.Join(root, "internal/adapters/storage/x.go"),
		"package x\n\nimport _ \"github.com/x/y\"\nimport _ \""+mod+"/internal/app\"\n")
	if v := violations(t, root, wantEdges); len(v) != 0 {
		t.Fatalf("got %v, want none", v)
	}
}

func TestParseTableRejectsMalformedInput(t *testing.T) {
	for _, in := range []string{"  - app\n", "cmd: x\n", "cmd:\n  app\n", "noColon\n"} {
		if got, err := parseTable(in); err == nil {
			t.Errorf("parseTable(%q) = %v, want an error", in, got)
		}
	}
}
