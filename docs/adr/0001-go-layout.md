# ADR-001: Go layout that enforces the hexagon

Status: accepted
Date: 2026-12-01

Note, 2026-12-07: the module moved from `apps/bot` to the repository root,
because the project has one deployable and `apps/bot/cmd/vacant` named the
same thing three times. Only the path changed; the decision did not. The
module path, the layers, the table and the test are as decided below.

## Question

How should the Go code be laid out so that the dependency direction
`cmd` -> `adapters` -> `app` -> `domain` is enforced by a test rather than
by convention, and what format and parser does that enforcement need?

## Context

`specs/002-foundations/spec.md` proposes a hexagonal Go module at
the repository root; R-027 fixes the allowed package edges, names
`config/architecture/dependencies.yaml`, and requires a Go test to
enforce the edges. The first draft of R-027 named the file
`dependencies.toml`; the spec now says `.yaml`. The issue asks for at
least three candidates compared on testability, enforcement strength,
onboarding cost and tooling support, plus a decision on the formats of the dependency
table, `catalogs.yaml` and `language-policy.yaml`.

The project has one deployable, a small maintainer group and open
contributors. The layout must therefore be easy to learn, must keep the
domain independent of I/O, and must fail in CI when someone imports
across a layer. The architecture test itself should use the standard
library where possible; every new dependency needs an entry in
`docs/DEPENDENCIES.md` before it is used.

## Options

### (a) One module with `internal/` layers

```text
./
  go.mod
  cmd/vacant/
  internal/domain/
  internal/app/
  internal/adapters/
    discord/
    sources/<name>/
    storage/
    scheduler/
    config/
    logging/
    httpserver/
  internal/testkit/
```

One `go.mod` owns every package (S4). `internal/` makes the packages
unimportable by other modules, so the repository exposes no Go API and
can refactor freely; `cmd/` is the conventional home for commands
(S1, S2). Tests import the layer they test directly and get fakes from
`internal/testkit`. Enforcement comes from one architecture test that
reads a table and checks `go list` output (S3). The test can see every
package, including imports inside a feature. The cost is that the
compiler does not know the layers: a wrong import is caught in CI, not
at build time, and the table is another file to keep current.

### (b) Vertical slices, one package per feature

```text
./
  internal/collectjobs/
  internal/publishjob/
  internal/searchjobs/
  internal/synctags/
  internal/health/
  internal/testkit/
```

Each package owns the domain, use cases and adapters for one feature.
Code for a feature is in one place, which is easy for a new contributor
to find. The risk is that shared domain types and ports either move to
a common package (which recreates layers without naming them) or get
duplicated. A package-level test can only see that one feature package
does not import another; it cannot see that the code inside
`collectjobs` calls Discord directly from what should be a pure use
case. Enforcing "domain has no I/O" then needs file-level or
subpackage rules, and the R-027 edges no longer map cleanly to package
names. Tooling is the ordinary `go test ./...`; no new tool is needed.

### (c) Go workspace with one module per layer

```text
./
  go.work
  domain/go.mod
  app/go.mod
  adapters/go.mod
  testkit/go.mod
  cmd/vacant/go.mod
```

Each layer is a module. When a module is built alone (`GOWORK=off`),
`domain` has no `require` on `app` or `adapters`, so the compiler cannot
resolve the forbidden import (S4). That is the strongest direction
check. It comes at the highest cost: several `go.mod` files, a `go.work`
file for local development, and workspace-aware CI. More importantly, a
workspace treats every module named by `use` as a main module (S4), so in
workspace mode `domain` can import `app` without a `require`; the check
disappears in the setup developers use. CI would have to run
`GOWORK=off` for every module to get it back. The Go documentation also
says a committed `go.work` file can override a developer's own file and
can make CI test the wrong dependency versions, and calls committing one
generally inadvisable (S4). Workspaces were introduced in Go 1.18 (S5),
so the toolchain requirement is modern. One deployable with five modules
also complicates versioning, release tags and dependency review. The
workspace still needs the same dependency table and architecture test
for edges inside a layer, so it adds a mechanism rather than replacing
one.

### Comparison

Each row compares the same property across the three options.

| Criterion   | (a) One module | (b) Slices      | (c) Workspace  |
| ----------- | -------------- | --------------- | -------------- |
| Testability | Layers, fakes  | Features, fakes | Modules, fakes |
| Enforcement | Table test     | Review          | Compiler       |
| Onboarding  | One module     | One module      | Five modules   |
| Tooling     | `go test`      | `go test`       | `go.work`      |

Candidate (a) wins because the project has one deployable and the
hexagon is a package-level rule, not a release-boundary rule. Candidate
(c) would enforce less than it appears to: it stops `domain` from
importing `app` only when the workspace is off, and it cannot stop
`internal/domain/salary` from importing `internal/domain/job`, or one
adapter from calling another.
Candidate (b) optimises for feature locality at the cost of the
invariant the ADR exists to protect.

## Decision

Adopt option (a): one Go module at the repository root, with the layers
below. The module path is whatever `go.mod` declares; `internal/...`
below is shorthand for `MODULE/internal/...`. `cmd/vacant` is the only
`main` package. Production imports between layers must follow the table
exactly; every layer edge not listed is forbidden. External modules are
governed by `docs/DEPENDENCIES.md`, except that `domain` may use only the
standard library. The dependency table lives at
`config/architecture/dependencies.yaml`, as R-027 says. The adapter packages are
`internal/adapters/discord`, `internal/adapters/sources/<name>`,
`internal/adapters/storage`, `internal/adapters/scheduler`,
`internal/adapters/config`, `internal/adapters/logging` and
`internal/adapters/httpserver`.

### Packages and allowed edges

| Layer      | Packages                | May import                  |
| ---------- | ----------------------- | --------------------------- |
| `cmd`      | `cmd/vacant`            | `adapters`, `app`, `domain` |
| `adapters` | `internal/adapters/...` | `app`, `domain`             |
| `app`      | `internal/app`          | `domain`                    |
| `testkit`  | `internal/testkit`      | `app`, `domain`             |
| `domain`   | `internal/domain`       | standard library only       |

In particular: `domain` imports no other layer and no third-party
module; `app` imports no adapter, no `testkit` and no `cmd`; `adapters`
imports no `cmd`; and no production package imports `testkit`.
`internal/testkit` is for `_test.go` files only, as
`specs/002-foundations/spec.md` says.

### How the architecture test reads the table

`config/architecture/dependencies.yaml` is protected. The proposed
shape is:

```yaml
layers:
  cmd: [cmd/vacant]
  adapters: [internal/adapters]
  app: [internal/app]
  testkit: [internal/testkit]
  domain: [internal/domain]

allowed:
  cmd: [adapters, app, domain]
  adapters: [app, domain]
  app: [domain]
  testkit: [app, domain]
  domain: []
```

The test itself lives in `internal/architecture`. That package
is tooling, not a layer: the checker skips it, but fails any other
package under the module that has non-test `.go` files and no layer.

The test does this:

1. Run `go list -deps -json -test ./...` from the repository root. The `Package`
   struct exposes `ImportPath`, `Imports`, `TestImports`, `XTestImports`
   and `Standard` (S3). Decode the stream with `encoding/json` (S6).
2. Build a prefix map from `layers`. Longest prefix wins, so
   `internal/adapters/discord` resolves to `adapters` even when a broader
   prefix is also present.
3. For each package in the module, inspect `Imports`. Use `Standard` to
   skip standard-library targets, and treat other targets outside the
   module as third-party; a `domain` package fails on any non-standard
   import. Resolve imports of other in-module packages to a layer; an
   import of an in-module package with no layer fails. Require the edge
   in `allowed`. This enforces R-027 without turning
   `docs/DEPENDENCIES.md` into a second layer table.
4. Apply the same rule to `TestImports` and `XTestImports`, allowing
   `testkit` only in `XTestImports`. Every test that imports
   `internal/testkit` is an external test package (`package x_test`, for
   example `app_test`; `cmd/vacant` uses `main_test`). For `app` this is
   required: `testkit` imports `app`, so an in-package test would make
   `app` import `testkit` and create an import cycle (S15, S26). The
   same rule applies to `cmd` and `adapters` so there is one rule for
   every `testkit` user. Domain tests do not use `testkit`; they use
   local fakes, because `testkit` imports `app` and `domain` may not
   import `app`. Production `Imports` may never contain `testkit`.
5. Skip the synthetic test-main packages that `go list -test` adds, for
   example packages whose `ForTest` field is non-empty or whose path ends
   in `.test` (S3).

The failure message must name the importing package, the forbidden
import, the resolved target layer and the allowed list. For example, an
`internal/app` file importing `internal/adapters/discord` fails because
`app` may import only `domain`.

### Build or buy the checker

`depguard` in golangci-lint checks whether package imports match an
allow or deny list per file glob (S16). It is maintained, needs no
custom code, and is already available if the project runs
golangci-lint. But it does not read the R-027 table: the same edges
would also have to live in `.golangci.yml`, with no longest-prefix layer
map and no single message that names a layer edge. A custom `go list`
test (S3) reads the one table, applies the layer map, handles the
`testkit` exception and names the broken edge. Build the test; buy
depguard only if the rule ever collapses to a short deny list.

### Data formats and parser cost

The dependency table is configuration for maintainers and CI, not
runtime data. Three formats are credible.

- (a) TOML at `config/architecture/dependencies.toml`, read with
  `github.com/pelletier/go-toml/v2` v2.4.3: comments plus explicit
  tables and arrays (S17); MIT, TOML v1.1.0, release 2026-07-05, with a
  strict decoder that rejects unknown fields (S8, S9). Its `go.mod`
  has no `require` directive (S20). This adds one test-only module to
  `go.mod`, plus its license, SBOM, scan and `docs/DEPENDENCIES.md`
  work. The project still needs a YAML parser for the contracts, so
  the total is two parser modules.
- (b) YAML at `config/architecture/dependencies.yaml`, read with
  `go.yaml.in/yaml/v4`: comments (S18) and a typed decoder with known
  fields and unique keys (S14). Its `go.mod` has no `require` directive
  (S21). This adds no module beyond the YAML parser that
  `catalogs.yaml` and `language-policy.yaml` already need, so the total
  is one parser module and one syntax for all project data files.
- (c) JSON at `config/architecture/dependencies.json`, read with
  `encoding/json` (S6): no test-only module, because it is in the
  standard library, but the project still needs the YAML parser for the
  contracts, so the total is one parser module. The RFC 8259 grammar has
  no comment production (S19), so a maintainer cannot explain why an
  edge exists next to the edge, and trailing commas are invalid, which
  makes hand edits less forgiving.

Use (b). It keeps one parser in the dependency graph, one syntax for
the table and the contracts, and comments next to each edge. The cost
is that YAML's larger syntax and tag resolution (S18) need a typed
decode with known fields and unique keys, and the file is
`dependencies.yaml`, as R-027 now says. If the maintainer
prefers TOML, use (a); it costs one extra module and
a second parser. The test logic is unchanged; only the decoder changes.
`BurntSushi/toml` v1.6.0 (MIT, TOML v1.1.0) is an acceptable fallback
for (a) if the strict decoder causes trouble (S10, S11).

The two contracts under `specs/003-job-model/contracts/` are YAML
because protected `specs/003-job-model/spec.md` fixes their names and
the contracts are data, not code. The standard library has no YAML
parser (S7). Use `go.yaml.in/yaml/v4` v4.0.0, the first release
without an rc suffix, published 2026-11-04 (S13, S24, S25). The
repository `LICENSE` file is Apache-2.0 (S22), and its `NOTICE` keeps
the libyaml-derived files under MIT (S23). The package covers most of
YAML 1.2 with selected YAML 1.1 compatibility (S12, S18). Do not start
new code on the v3 line (`gopkg.in/yaml.v3` or `go.yaml.in/yaml/v3`);
the v2 and v3 APIs are frozen and receive security fixes only (S14).
The parser lives in `internal/adapters/config`, which reads both
contracts at startup and returns domain values; `internal/domain`
cannot import the loader or the YAML package. The architecture test
parses its own table under `internal/architecture`, because that package
is tooling, not a layer.

This ADR adds no dependency. The parser entries and the files themselves
belong to the implementation issues; this ADR only fixes the choices so
those issues do not reopen them.

## Consequences

Easier: one `go.mod` and one `go test ./...` command; `internal/` hides
the packages from other modules; the domain and app tests need no
network, database or clock; the architecture test reads one small table
and gives a precise failure. The table also documents the design for
reviewers and new contributors.

Harder: the compiler does not enforce the layers, so a broken import
lands in CI; the architecture test must be kept fast and must handle
`go list` output changes across Go versions; the `testkit` exception and
the longest-prefix rule need tests of their own. Adding a layer or an
edge means changing the protected table with a maintainer, which is
intentional friction. The file format changed from the first draft:
the table is `dependencies.yaml`, not `dependencies.toml`.

Watch: `domain` staying free of third-party imports; `app` staying free
of adapter types; adapter packages importing each other; `testkit`
leaking into production; parser versions and their licenses; and the
v4.0.0 release being recent enough to need a quick rollback path. If the
project later splits into several deployables with independent release
cadences, revisit this ADR before introducing a workspace.

## Sources

All sources accessed 2026-12-01.

- S1: Go command, "Internal packages":
  <https://pkg.go.dev/cmd/go#hdr-Internal_packages>.
- S2: Go, "Organizing a Go module":
  <https://go.dev/doc/modules/layout>.
- S3: Go command, "List packages or modules":
  <https://pkg.go.dev/cmd/go#hdr-List_packages_or_modules>.
- S4: Go modules reference, "Workspaces":
  <https://go.dev/ref/mod#workspaces>.
- S5: Go 1.18 release notes, "Workspace mode":
  <https://go.dev/doc/go1.18>.
- S6: `encoding/json` package:
  <https://pkg.go.dev/encoding/json>.
- S7: Go standard library package index:
  <https://pkg.go.dev/std>.
- S8: `github.com/pelletier/go-toml/v2`:
  <https://pkg.go.dev/github.com/pelletier/go-toml/v2>.
- S9: `go-toml/v2` versions:
  <https://pkg.go.dev/github.com/pelletier/go-toml/v2?tab=versions>.
- S10: `github.com/BurntSushi/toml`:
  <https://pkg.go.dev/github.com/BurntSushi/toml>.
- S11: BurntSushi/toml v1.6.0 release:
  <https://github.com/BurntSushi/toml/releases/tag/v1.6.0>.
- S12: `go.yaml.in/yaml/v4`:
  <https://pkg.go.dev/go.yaml.in/yaml/v4>.
- S13: `go.yaml.in/yaml/v4` versions:
  <https://pkg.go.dev/go.yaml.in/yaml/v4?tab=versions>.
- S14: yaml/go-yaml README, version support and strict loading:
  <https://github.com/yaml/go-yaml>.
- S15: Go command, "Test packages":
  <https://pkg.go.dev/cmd/go#hdr-Test_packages>.
- S16: golangci-lint, "depguard" settings:
  <https://golangci-lint.run/docs/linters/configuration/#depguard>.
- S17: TOML v1.1.0 specification:
  <https://toml.io/en/v1.1.0>.
- S18: YAML 1.2.2 specification:
  <https://yaml.org/spec/1.2.2/>.
- S19: RFC 8259, "JSON Data Interchange Format":
  <https://www.rfc-editor.org/rfc/rfc8259>.
- S20: `go-toml/v2` `go.mod`:
  <https://raw.githubusercontent.com/pelletier/go-toml/v2/go.mod>.
- S21: `go.yaml.in/yaml/v4` `go.mod`:
  <https://raw.githubusercontent.com/yaml/go-yaml/main/go.mod>.
- S22: `go.yaml.in/yaml/v4` `LICENSE`:
  <https://raw.githubusercontent.com/yaml/go-yaml/main/LICENSE>.
- S23: `go.yaml.in/yaml/v4` `NOTICE`:
  <https://raw.githubusercontent.com/yaml/go-yaml/main/NOTICE>.
- S24: `go.yaml.in/yaml/v4` tags:
  <https://github.com/yaml/go-yaml/tags>.
- S25: `go.yaml.in/yaml/v4` v4.0.0 release:
  <https://github.com/yaml/go-yaml/releases/tag/v4.0.0>.
- S26: Go specification, "Package initialization":
  <https://go.dev/ref/spec#Package_initialization>.

Note, 2026-12-09: the architecture test as built differs from the
description above in several ways; the decision (one module, the layers and
the allowed edges) did not change. The table
`config/architecture/dependencies.yaml` is a flat map from a layer to the
layers it may import, with no `layers:` or `allowed:` keys. The test does
not run `go list -deps -json -test`: it walks the repository and reads the
imports of each `.go` file with `go/parser` (`parser.ImportsOnly`). The
failure message names the importing file and its layer, the import and its
layer, as in `FILE (from) imports PATH (to)`; it does not list the allowed
edges. The `testkit` rule is applied by package name: a test file may import
`testkit` only when its package name ends in `_test`, and a failure for a
`testkit` import ends with a hint that says so. The test also checks that
`cmd/vacant` is the only `main` package and denies a list of standard-library
imports in `domain` and `app`.
