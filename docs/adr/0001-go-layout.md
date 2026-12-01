# ADR-001: Go layout that enforces the hexagon

Status: proposed
Date: 2026-12-01

## Question

How should the Go code be laid out so that the dependency direction
`cmd` -> `adapters` -> `app` -> `domain` is enforced by a test rather than
by convention, and what format and parser does that enforcement need?

## Context

`specs/002-foundations/spec.md` proposes a hexagonal Go module at
`apps/bot`; R-027 fixes the allowed package edges and requires a Go
test to enforce them. The issue asks for at least three candidates
compared on testability, enforcement strength, onboarding cost and
tooling support, plus a decision on the formats of
`config/architecture/dependencies.toml`, `catalogs.yaml` and
`language-policy.yaml`.

The project has one deployable, a small maintainer group and open
contributors. The layout must therefore be easy to learn, must keep the
domain independent of I/O, and must fail in CI when someone imports
across a layer. The architecture test itself should use the standard
library where possible; every new dependency needs an entry in
`docs/DEPENDENCIES.md` before it is used.

## Options

### (a) One module with `internal/` layers

```text
apps/bot/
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
apps/bot/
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
apps/bot/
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
workspace still needs the same TOML table and architecture test for
edges inside a layer, so it adds a mechanism rather than replacing one.

### Comparison

| Criterion | (a) One module | (b) Slices | (c) Workspace |
| --- | --- | --- | --- |
| Testability | Layers, no I/O | Features, fakes | Modules, wiring |
| Enforcement | Table + test | Imports + review | Single-module only |
| Onboarding | One `go.mod` | Find by feature | Many `go.mod` |
| Tooling | Plain `go test` | Plain `go test` | Needs `go.work` |

Candidate (a) wins because the project has one deployable and the
hexagon is a package-level rule, not a release-boundary rule. Candidate
(c) would enforce less than it appears to: it stops `domain` from
importing `app` only when the workspace is off, and it cannot stop
`internal/domain/salary` from importing `internal/domain/job`, or one
adapter from calling another.
Candidate (b) optimises for feature locality at the cost of the
invariant the ADR exists to protect.

## Decision

Adopt option (a): one Go module at `apps/bot`, with the layers below.
The module path is whatever `apps/bot/go.mod` declares; `internal/...`
below is shorthand for `MODULE/internal/...`. `cmd/vacant` is the only
`main` package. Production imports between layers must follow the table
exactly; every layer edge not listed is forbidden. External modules are
governed by `docs/DEPENDENCIES.md`, except that `domain` may use only the
standard library. The adapter packages are
`internal/adapters/discord`, `internal/adapters/sources/<name>`,
`internal/adapters/storage`, `internal/adapters/scheduler`,
`internal/adapters/config`, `internal/adapters/logging` and
`internal/adapters/httpserver`.

### Packages and allowed edges

| Layer | Packages | May import |
| --- | --- | --- |
| `cmd` | `cmd/vacant` | `adapters`, `app`, `domain` |
| `adapters` | `internal/adapters/...` | `app`, `domain` |
| `app` | `internal/app` | `domain` |
| `testkit` | `internal/testkit` | `app`, `domain` |
| `domain` | `internal/domain` | standard library only |

In particular: `domain` imports no other layer and no third-party
module; `app` imports no adapter, no `testkit` and no `cmd`; `adapters`
imports no `cmd`; and no production package imports `testkit`.
`internal/testkit` is for `_test.go` files only, as
`specs/002-foundations/spec.md` says.

### How the architecture test reads the table

`config/architecture/dependencies.toml` is protected. The proposed shape
is:

```toml
[layers]
cmd = ["cmd/vacant"]
adapters = ["internal/adapters"]
app = ["internal/app"]
testkit = ["internal/testkit"]
domain = ["internal/domain"]

[allowed]
cmd = ["adapters", "app", "domain"]
adapters = ["app", "domain"]
app = ["domain"]
testkit = ["app", "domain"]
domain = []
```

The test itself lives in `apps/bot/internal/architecture`. That package
is tooling, not a layer: the checker skips it, but fails any other
package under the module that has non-test `.go` files and no layer.

The test does this:

1. Run `go list -deps -json -test ./...` from `apps/bot`. The `Package`
   struct exposes `ImportPath`, `Imports`, `TestImports`, `XTestImports`
   and `Standard` (S3). Decode the stream with `encoding/json` (S6).
2. Build a prefix map from `[layers]`. Longest prefix wins, so
   `internal/adapters/discord` resolves to `adapters` even when a broader
   prefix is also present.
3. For each package in the module, inspect `Imports`. Use `Standard` to
   skip standard-library targets, and treat other targets outside the
   module as third-party; a `domain` package fails on any non-standard
   import. Resolve imports of other in-module packages to a layer; an
   import of an in-module package with no layer fails. Require the edge
   in `[allowed]`. This enforces R-027 without turning
   `docs/DEPENDENCIES.md` into a second layer table.
4. Apply the same rule to `TestImports` and `XTestImports`, with one
   addition: a test file in `cmd`, `adapters` or `app` may import
   `internal/testkit`. Production `Imports` may never contain `testkit`.
   This is the test-only exception that makes the fakes usable.
5. Skip the synthetic test-main packages that `go list -test` adds, for
   example packages whose `ForTest` field is non-empty or whose path ends
   in `.test` (S3).

The failure message must name the importing package, the forbidden
import, the resolved target layer and the allowed list. For example, an
`internal/app` file importing `internal/adapters/discord` fails because
`app` may import only `domain`.

### Data formats and parser cost

`config/architecture/dependencies.toml` is TOML because
`specs/002-foundations/spec.md` fixes the name and format. The Go
standard library has no TOML parser (S7). Use
`github.com/pelletier/go-toml/v2` v2.4.3: MIT, TOML v1.1.0, release
2026-07-05, with a strict decoder that rejects unknown fields (S8, S9).
It is a test-only dependency: it is not linked into the bot binary. The
cost is one direct module in `go.mod`, its transitive requirements, a
license record, SBOM and vulnerability-scan coverage, and a
`docs/DEPENDENCIES.md` entry before the first use. `BurntSushi/toml`
v1.6.0 (MIT, TOML v1.1.0, release 2025-12-18) is an acceptable fallback
if the strict decoder causes trouble (S10, S11).

`catalogs.yaml` and `language-policy.yaml` are YAML because protected
`specs/003-job-model/spec.md` fixes their names and the contracts are
data, not code. The standard library has no YAML parser (S7). Use
`go.yaml.in/yaml/v4` v4.0.0: stable, active, Apache-2.0 with MIT for the
libyaml-derived files, and most of YAML 1.2 with selected YAML 1.1
compatibility (S12, S13). Do not start new code on the v3 line
(`gopkg.in/yaml.v3` or `go.yaml.in/yaml/v3`); the v2 and v3 APIs are
frozen and receive security fixes only (S14). The cost is one runtime
dependency in the contract loader, plus the same license, SBOM, scan
and `docs/DEPENDENCIES.md` work. v4.0.0 was released 2026-11-04, so
pin the exact version, load with known fields and unique keys, and keep
parsing behind a small loader so the version can move without touching
the domain (S12, S13).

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
intentional friction.

Watch: `domain` staying free of third-party imports; `app` staying free
of adapter types; adapter packages importing each other; `testkit`
leaking into production; parser versions and their licenses; and the
YAML v4 release being young enough to need a quick rollback path. If the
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
- S14: yaml/go-yaml README, version support:
  <https://github.com/yaml/go-yaml>.
