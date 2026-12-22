package architecture_test

import (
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

const tablePath = "../../config/architecture/dependencies.yaml"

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
	"internal/adapters/locale",
	"internal/adapters/logging",
	"internal/adapters/scheduler",
	"internal/adapters/sources/etiquette",
	"internal/adapters/sources/github",
	"internal/adapters/sources/himalayas",
	"internal/adapters/sources/htmltext",
	"internal/adapters/sources/jobicy",
	"internal/adapters/sources/lever",
	"internal/adapters/sources/weworkremotely",
	"internal/adapters/storage",
	"internal/app",
	"internal/domain",
	"internal/testkit",
}

var deniedStdlib = map[string]string{
	"os":           "the file system and the environment enter through a port (R-019)",
	"io/fs":        "the file system enters through a port (R-019)",
	"syscall":      "system calls reach the clock, the environment and the file system (R-019)",
	"os/signal":    "domain and app do not handle process signals",
	"log":          "logging is an adapter in the layout (ADR-001)",
	"database/sql": "storage is an adapter in the layout (ADR-001)",
	"math/rand":    "randomness enters through a port (R-019)",
	"crypto/rand":  "randomness enters through a port (R-019)",
}

var libraryAdapters = map[string]string{
	"github.com/disgoorg/": "internal/adapters/discord",
	"github.com/gorilla/":  "internal/adapters/discord",
	"modernc.org/":         "internal/adapters/storage",
}

func restrictedTo(importPath string) (string, bool) {
	for prefix, adapter := range libraryAdapters {
		if strings.HasPrefix(importPath, prefix) {
			return adapter, true
		}
	}
	return "", false
}

func inAdapter(pkg, adapter string) bool {
	return pkg == adapter || strings.HasPrefix(pkg, adapter+"/")
}

func isPureLayer(layer string) bool {
	return layer == "domain" || layer == "app"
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

func ignoredByGoTool(folder string) bool {
	return folder == "testdata" || strings.HasPrefix(folder, ".") || strings.HasPrefix(folder, "_")
}

func inAllowedFolder(pkg string) bool {
	for _, folder := range []string{"cmd", "internal"} {
		if pkg == folder || strings.HasPrefix(pkg, folder+"/") {
			return true
		}
	}
	return false
}

func exempt(rel string) bool {
	return rel == "internal/architecture" ||
		strings.HasPrefix(rel, "internal/architecture/")
}

func testkitHint(isTest bool, from string) string {
	switch {
	case !isTest:
		return "no production package imports testkit"
	case from == "domain":
		return "domain tests do not use testkit; use local fakes (ADR-001)"
	}
	return "testkit may be imported only from an external test package (name ends in _test)"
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

func violations(t *testing.T, root string, table map[string][]string) []string {
	t.Helper()
	mod := modulePath(t, root)
	var out []string
	reported := map[string]bool{}
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && ignoredByGoTool(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		relFile, err := filepath.Rel(root, path)
		if err != nil {
			return fmt.Errorf("relative path of %s: %w", path, err)
		}
		relFile = filepath.ToSlash(relFile)
		pkg := filepath.ToSlash(filepath.Dir(relFile))
		if !inAllowedFolder(pkg) {
			if !reported[pkg] {
				reported[pkg] = true
				out = append(out, fmt.Sprintf(
					"package %s is outside cmd/ and internal/, the only folders for Go packages: "+
						"the path globs of the ast-grep rules cover only those two folders, "+
						"so a package elsewhere escapes them", pkg))
			}
			return nil
		}
		if exempt(pkg) {
			return nil
		}
		isTest := strings.HasSuffix(path, "_test.go")
		from := layerOf(pkg)
		if from == "" {
			if strings.HasPrefix(pkg, "internal/") && !reported[pkg] {
				reported[pkg] = true
				out = append(out, fmt.Sprintf("package %s belongs to no layer", pkg))
			}
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return fmt.Errorf("parse %s: %w", path, err)
		}
		if !isTest {
			isMain := f.Name.Name == "main"
			if isMain && pkg != "cmd/vacant" {
				out = append(out, fmt.Sprintf(
					"%s declares package main, but cmd/vacant is the only main package", relFile))
			}
			if !isMain && pkg == "cmd/vacant" {
				out = append(out, fmt.Sprintf(
					"%s declares package %s, but cmd/vacant must be package main", relFile, f.Name.Name))
			}
		}
		externalTest := isTest && strings.HasSuffix(f.Name.Name, "_test")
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
			} else if why, denied := deniedStdlib[p]; denied && !isTest && isPureLayer(from) {
				out = append(out, fmt.Sprintf("%s (%s) imports %q: %s", relFile, from, p, why))
				continue
			} else if strings.Contains(strings.SplitN(p, "/", 2)[0], ".") {
				adapter, restricted := restrictedTo(p)
				switch {
				case from == "domain":
					out = append(out, fmt.Sprintf("%s imports third-party %s", relFile, p))
				case restricted && !inAdapter(pkg, adapter):
					out = append(out, fmt.Sprintf(
						"%s imports %s: the library stays inside %s", relFile, p, adapter))
				}
				continue
			} else {
				continue
			}
			if to == from {
				continue
			}
			allowed := externalTest && to == "testkit" && from != "domain"
			for _, a := range table[from] {
				allowed = allowed || a == to
			}
			if !allowed {
				msg := fmt.Sprintf("%s (%s) imports %s (%s)", relFile, from, p, to)
				if to == "testkit" {
					msg += "; " + testkitHint(isTest, from)
				}
				out = append(out, msg)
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
	return loadLists(t, tablePath)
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

func TestDeniedStdlibImportsFail(t *testing.T) {
	for _, layer := range []string{"domain", "app"} {
		for imp := range deniedStdlib {
			t.Run(layer+" imports "+imp, func(t *testing.T) {
				file := "internal/" + layer + "/x.go"
				v := runCase(t, map[string]string{
					file: "package x\n\nimport _ \"" + imp + "\"\n",
				})
				if len(v) != 1 {
					t.Fatalf("got %v, want one violation", v)
				}
				for _, want := range []string{file, "(" + layer + ")", "\"" + imp + "\"", deniedStdlib[imp]} {
					if !strings.Contains(v[0], want) {
						t.Errorf("message %q lacks %q", v[0], want)
					}
				}
			})
		}
	}
}

func TestDeniedStdlibListCoversThePurityPackages(t *testing.T) {
	for _, imp := range []string{
		"os", "io/fs", "syscall", "os/signal", "log",
		"database/sql", "math/rand", "crypto/rand",
	} {
		if deniedStdlib[imp] == "" {
			t.Errorf("deny list lacks %s", imp)
		}
	}
}

func TestRenamedDeniedImportFails(t *testing.T) {
	v := runCase(t, map[string]string{
		"internal/app/x.go": "package x\n\nimport r \"math/rand\"\n\nvar _ = r.Int\n",
	})
	if len(v) != 1 || !strings.Contains(v[0], "\"math/rand\"") {
		t.Fatalf("got %v, want one violation naming math/rand", v)
	}
}

func TestDeniedStdlibImportsAreAllowedElsewhere(t *testing.T) {
	v := runCase(t, map[string]string{
		"internal/adapters/storage/x.go":       "package x\n\nimport _ \"os\"\n",
		"cmd/vacant/main.go":                   "package main\n\nimport _ \"os\"\n",
		"internal/testkit/x.go":                "package x\n\nimport _ \"math/rand\"\n",
		"internal/app/x_test.go":               "package app\n\nimport _ \"os\"\n",
		"internal/domain/x_test.go":            "package domain_test\n\nimport _ \"log\"\n",
		"internal/domain/ok.go":                "package x\n\nimport _ \"io\"\n",
		"internal/app/ok.go":                   "package x\n\nimport _ \"math\"\n",
		"internal/app/usecase/ok.go":           "package x\n\nimport _ \"crypto/sha256\"\n",
		"internal/architecture/exempt_x.go":    "package architecture\n\nimport _ \"os\"\n",
		"internal/adapters/discord/ok_test.go": "package x\n\nimport _ \"log\"\n",
	})
	if len(v) != 0 {
		t.Fatalf("got %v, want none", v)
	}
}

func TestDiscordLibraryOutsideItsAdapterFails(t *testing.T) {
	const imp = "github.com/disgoorg/disgo/rest"
	cases := []struct {
		name, file, pkg string
	}{
		{"app", "internal/app/x.go", "app"},
		{"app test", "internal/app/x_test.go", "app_test"},
		{"testkit", "internal/testkit/x.go", "testkit"},
		{"cmd", "cmd/vacant/x.go", "main"},
		{"other adapter", "internal/adapters/storage/x.go", "storage"},
		{"other adapter test", "internal/adapters/storage/x_test.go", "storage_test"},
		{"folder named like the adapter", "internal/adapters/discordish/x.go", "discordish"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v := runCase(t, map[string]string{
				c.file: "package " + c.pkg + "\n\nimport _ \"" + imp + "\"\n",
			})
			if len(v) != 1 || !strings.Contains(v[0], c.file) || !strings.Contains(v[0], imp) {
				t.Fatalf("got %v, want one violation naming %s and %s", v, c.file, imp)
			}
			if !strings.Contains(v[0], "internal/adapters/discord") {
				t.Errorf("message %q does not name the allowed adapter", v[0])
			}
		})
	}
}

func TestDiscordLibraryInsideItsAdapterPasses(t *testing.T) {
	v := runCase(t, map[string]string{
		"internal/adapters/discord/x.go":          "package discord\n\nimport _ \"github.com/disgoorg/disgo/rest\"\n",
		"internal/adapters/discord/x_test.go":     "package discord\n\nimport _ \"github.com/disgoorg/snowflake/v2\"\n",
		"internal/adapters/discord/y_test.go":     "package discord_test\n\nimport _ \"github.com/disgoorg/disgo/discord\"\n",
		"internal/adapters/discord/sub/x.go":      "package sub\n\nimport _ \"github.com/disgoorg/disgo\"\n",
		"internal/adapters/storage/other_libs.go": "package storage\n\nimport _ \"github.com/x/y\"\n",
	})
	if len(v) != 0 {
		t.Fatalf("got %v, want none", v)
	}
}

func TestTheWebsocketLibraryStaysInTheDiscordAdapter(t *testing.T) {
	const imp = "github.com/gorilla/websocket"
	v := runCase(t, map[string]string{
		"internal/adapters/discord/x.go":    "package discord\n\nimport _ \"" + imp + "\"\n",
		"internal/adapters/httpserver/x.go": "package httpserver\n\nimport _ \"" + imp + "\"\n",
	})
	if len(v) != 1 || !strings.Contains(v[0], "internal/adapters/httpserver/x.go") {
		t.Fatalf("got %v, want one violation naming the other adapter", v)
	}
}

func TestSQLiteDriverOutsideItsAdapterFails(t *testing.T) {
	const imp = "modernc.org/sqlite"
	cases := []struct {
		name, file, pkg string
	}{
		{"app", "internal/app/x.go", "app"},
		{"app test", "internal/app/x_test.go", "app_test"},
		{"testkit", "internal/testkit/x.go", "testkit"},
		{"cmd", "cmd/vacant/x.go", "main"},
		{"other adapter", "internal/adapters/discord/x.go", "discord"},
		{"other adapter test", "internal/adapters/config/x_test.go", "config_test"},
		{"folder named like the adapter", "internal/adapters/storageish/x.go", "storageish"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v := runCase(t, map[string]string{
				c.file: "package " + c.pkg + "\n\nimport _ \"" + imp + "\"\n",
			})
			if len(v) != 1 || !strings.Contains(v[0], c.file) || !strings.Contains(v[0], imp) {
				t.Fatalf("got %v, want one violation naming %s and %s", v, c.file, imp)
			}
			if !strings.Contains(v[0], "internal/adapters/storage") {
				t.Errorf("message %q does not name the allowed adapter", v[0])
			}
		})
	}
}

func TestSQLiteDriverInsideItsAdapterPasses(t *testing.T) {
	v := runCase(t, map[string]string{
		"internal/adapters/storage/x.go":      "package storage\n\nimport _ \"modernc.org/sqlite\"\n",
		"internal/adapters/storage/x_test.go": "package storage\n\nimport _ \"modernc.org/sqlite\"\n",
		"internal/adapters/storage/y_test.go": "package storage_test\n\nimport _ \"modernc.org/sqlite\"\n",
		"internal/adapters/storage/sub/x.go":  "package sub\n\nimport _ \"modernc.org/sqlite\"\n",
	})
	if len(v) != 0 {
		t.Fatalf("got %v, want none", v)
	}
}

func TestEachRestrictedLibraryHasItsOwnAdapter(t *testing.T) {
	v := runCase(t, map[string]string{
		"internal/adapters/storage/x.go": "package storage\n\nimport _ \"github.com/disgoorg/disgo\"\n",
		"internal/adapters/discord/x.go": "package discord\n\nimport _ \"modernc.org/sqlite\"\n",
	})
	if len(v) != 2 {
		t.Fatalf("got %v, want two violations", v)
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

func TestPackageOutsideCmdAndInternalFails(t *testing.T) {
	cases := []struct {
		name, file, pkg string
	}{
		{"pkg folder", "pkg/x/x.go", "pkg/x"},
		{"tools folder", "tools/gen/main.go", "tools/gen"},
		{"module root", "main.go", "."},
		{"test-only package", "lib/x_test.go", "lib"},
		{"folder named like internal", "internals/x.go", "internals"},
		{"nested under an ignored name", "pkg/testdata/x/y.go", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			writeFile(t, filepath.Join(root, "go.mod"), "module example.test/m\n")
			writeFile(t, filepath.Join(root, c.file), "package x\n")
			v := violations(t, root, wantEdges)
			if c.pkg == "" {
				if len(v) != 0 {
					t.Fatalf("got %v, want none", v)
				}
				return
			}
			if len(v) != 1 {
				t.Fatalf("got %v, want one violation", v)
			}
			for _, want := range []string{
				"package " + c.pkg + " ",
				"cmd/",
				"internal/",
				"path globs of the ast-grep rules",
			} {
				if !strings.Contains(v[0], want) {
					t.Errorf("message %q lacks %q", v[0], want)
				}
			}
		})
	}
}

func TestPackageOutsideCmdAndInternalIsReportedOnce(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module example.test/m\n")
	writeFile(t, filepath.Join(root, "pkg/x/a.go"), "package x\n")
	writeFile(t, filepath.Join(root, "pkg/x/b.go"), "package x\n")
	writeFile(t, filepath.Join(root, "pkg/x/b_test.go"), "package x\n")
	if v := violations(t, root, wantEdges); len(v) != 1 {
		t.Fatalf("got %v, want one violation", v)
	}
}

func TestFoldersTheGoToolIgnoresAreIgnored(t *testing.T) {
	files := []string{
		"testdata/x.go",
		"pkg/testdata/x.go",
		"internal/domain/testdata/x.go",
		".hidden/x.go",
		"tools/.cache/x.go",
		"_scratch/x.go",
		"tools/_gen/x.go",
		"internal/_old/x.go",
	}
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module example.test/m\n")
	for _, f := range files {
		writeFile(t, filepath.Join(root, f), "package x\n\nimport _ \"example.test/m/cmd/vacant\"\n")
	}
	if v := violations(t, root, wantEdges); len(v) != 0 {
		t.Fatalf("got %v, want none", v)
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

func runCase(t *testing.T, files map[string]string) []string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module example.test/m\n")
	for name, content := range files {
		writeFile(t, filepath.Join(root, name), content)
	}
	return violations(t, root, wantEdges)
}

func TestTestFilesFollowTheTable(t *testing.T) {
	const mod = "example.test/m"
	cases := []struct {
		name, file, pkg, imp string
	}{
		{"domain test imports app", "internal/domain/x_test.go", "domain_test", mod + "/internal/app"},
		{"domain test imports adapter", "internal/domain/x_test.go", "domain_test", mod + "/internal/adapters/storage"},
		{"domain test imports testkit", "internal/domain/x_test.go", "domain_test", mod + "/internal/testkit"},
		{"app test imports testkit in same package", "internal/app/x_test.go", "app", mod + "/internal/testkit"},
		{"app test imports adapter", "internal/app/x_test.go", "app_test", mod + "/internal/adapters/storage"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v := runCase(t, map[string]string{
				c.file: "package " + c.pkg + "\n\nimport _ \"" + c.imp + "\"\n",
			})
			if len(v) != 1 || !strings.Contains(v[0], c.file) || !strings.Contains(v[0], c.imp) {
				t.Fatalf("got %v, want one violation naming %s and %s", v, c.file, c.imp)
			}
		})
	}
}

func TestExternalTestPackagesMayImportTestkit(t *testing.T) {
	const mod = "example.test/m"
	v := runCase(t, map[string]string{
		"internal/app/x_test.go": "package app_test\n\nimport _ \"" + mod + "/internal/testkit\"\n",
		"internal/adapters/storage/x_test.go": "package storage_test\n\nimport _ \"" +
			mod + "/internal/testkit\"\n",
		"internal/testkit/x_test.go": "package testkit_test\n\nimport _ \"" + mod + "/internal/testkit\"\n",
	})
	if len(v) != 0 {
		t.Fatalf("got %v, want none", v)
	}
}

func TestTestkitViolationsCarryAHint(t *testing.T) {
	const imp = "example.test/m/internal/testkit"
	cases := []struct {
		name, file, pkg, hint string
	}{
		{
			"internal test package", "internal/app/x_test.go", "app",
			"; testkit may be imported only from an external test package (name ends in _test)",
		},
		{
			"adapter internal test package", "internal/adapters/storage/x_test.go", "storage",
			"; testkit may be imported only from an external test package (name ends in _test)",
		},
		{
			"domain external test", "internal/domain/x_test.go", "domain_test",
			"; domain tests do not use testkit; use local fakes (ADR-001)",
		},
		{
			"domain internal test", "internal/domain/x_test.go", "domain",
			"; domain tests do not use testkit; use local fakes (ADR-001)",
		},
		{
			"production file", "internal/app/x.go", "app",
			"; no production package imports testkit",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v := runCase(t, map[string]string{
				c.file: "package " + c.pkg + "\n\nimport _ \"" + imp + "\"\n",
			})
			if len(v) != 1 || !strings.HasSuffix(v[0], c.hint) {
				t.Fatalf("got %v, want one violation ending with %q", v, c.hint)
			}
			if !strings.Contains(v[0], c.file+" (") || !strings.Contains(v[0], " imports "+imp+" (testkit)") {
				t.Errorf("message %q lost its existing text", v[0])
			}
		})
	}
}

func TestOtherViolationsCarryNoHint(t *testing.T) {
	v := runCase(t, map[string]string{
		"internal/domain/x.go": "package domain\n\nimport _ \"example.test/m/internal/app\"\n",
	})
	if len(v) != 1 || strings.Contains(v[0], "; ") {
		t.Fatalf("got %v, want one violation without a hint", v)
	}
}

func TestArchitectureFilesStayExempt(t *testing.T) {
	v := runCase(t, map[string]string{
		"internal/architecture/x_test.go": "package architecture\n\nimport _ \"example.test/m/internal/app\"\n",
	})
	if len(v) != 0 {
		t.Fatalf("got %v, want none", v)
	}
}

func TestMainPackageOnlyInCmdVacant(t *testing.T) {
	cases := []struct {
		name, file, pkg string
		want            bool
	}{
		{"main in internal", "internal/app/m.go", "main", true},
		{"main in other cmd folder", "cmd/other/m.go", "main", true},
		{"non-main in cmd/vacant", "cmd/vacant/m.go", "vacant", true},
		{"main in cmd/vacant", "cmd/vacant/m.go", "main", false},
		{"main test in cmd/vacant", "cmd/vacant/m_test.go", "main", false},
		{"external main test in cmd/vacant", "cmd/vacant/m_test.go", "main_test", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v := runCase(t, map[string]string{c.file: "package " + c.pkg + "\n"})
			if !c.want {
				if len(v) != 0 {
					t.Fatalf("got %v, want none", v)
				}
				return
			}
			if len(v) != 1 || !strings.Contains(v[0], c.file) {
				t.Fatalf("got %v, want one violation naming %s", v, c.file)
			}
		})
	}
}
