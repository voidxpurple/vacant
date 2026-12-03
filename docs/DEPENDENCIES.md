# Dependencies

Every direct module in `apps/bot/go.mod` (a `require` without
`// indirect`) and every tool pinned in `.devsecops/tools.lock` has an entry
here (ER-003, R-030, ADR-003). The `dependencies` step fails when a module or
tool has no entry, when a field is empty, or when an entry names a module
that is not a direct requirement or a tool that is not in `tools.lock`.

Module entries live under the `## Go modules` section and tool entries under
the `## Tools` section, with the same layout. The step ignores every other
section and every fenced code block. Each entry is a
`### <module path>` heading followed by three bullets, with the text on the
same line as the label:

```markdown
### example.com/module

- **What it solves:** the problem the module addresses.
- **Why not the standard library:** why the standard library is not enough.
- **Maintenance cost:** the upkeep the module adds.
```

## Go modules

There are no direct modules yet.

## Tools

Each entry is named as in `.devsecops/tools.lock`, which holds the pinned
version and the sha256 values.

### golangci-lint

- **What it solves:** runs the Go linters of the project in one pass, with
  the configuration of `.golangci.yml`, and fails on any warning.
- **Why not the standard library:** The standard library covers formatting, vet,
  tests and coverage only (ADR-003, Context). The `standard` set adds
  `errcheck`, `ineffassign`, `staticcheck` and `unused`, and runs `go vet` as
  `govet`, so no separate vet step exists; `specs/002-foundations/spec.md`
  already requires it (ADR-003, Linter).
- **Maintenance cost:** pinned in `tools.lock` with the sha256 of the release
  archive, from the checksum file, and of the binary. It is GPL-3.0 and runs as
  an external binary that is not linked or distributed; watch its license if
  that use changes, and its release cadence (ADR-003, Linter and Consequences).

### govulncheck

- **What it solves:** reports known vulnerabilities in the Go modules and
  the standard library that the code actually calls.
- **Why not the standard library:** no step of the standard library in ADR-003,
  Context, scans for vulnerabilities. `govulncheck` reports only vulnerabilities
  that the code can reach, and a second scanner would add a binary and a pin for
  the same data (ADR-003, Vulnerability scan).
- **Maintenance cost:** no release asset, so it is built with `go install
  -trimpath` under the pinned Go toolchain and only the binary sha256 is pinned.
  The hashes belong to that toolchain version (ADR-003, Vulnerability scan).

### cyclonedx-gomod

- **What it solves:** generates the software bill of materials of the Go
  module in the CycloneDX format.
- **Why not the standard library:** no step of the standard library in ADR-003,
  Context, produces an SBOM. `cyclonedx-gomod` lists only the modules compiled
  into the application and matches the language-native SBOM step of `plinth`
  (ADR-003, SBOM).
- **Maintenance cost:** a release binary verified against the checksum file or
  the asset digest; the lock records the hash of the extracted binary. Watch its
  release cadence (ADR-003, SBOM and Consequences).

### gitleaks

- **What it solves:** scans commits and the working tree for secrets before
  they are pushed (ER-009).
- **Why not the standard library:** no step of the standard library in ADR-003,
  Context, scans for secrets, and the ADR names no alternative. It is reused
  from the scaffold (ADR-003, Secret scan).
- **Maintenance cost:** a release binary for linux and macOS on x64 and arm64
  with a checksum file, pinned in `tools.lock`. Watch its release cadence
  (ADR-003, Secret scan and Consequences).

### ast-grep

- **What it solves:** checks the architecture rules of the Go code as
  syntax-tree patterns (ER-010).
- **Why not the standard library:** no step of the standard library in ADR-003,
  Context, checks AST rules. `ast-grep` has Go and Bash built in and is reused
  from the scaffold (ADR-003, AST rules).
- **Maintenance cost:** no checksum file is published, so the archive sha256 is
  the release asset `digest`. Watch its release cadence (ADR-003, AST rules and
  Consequences).

### rumdl

- **What it solves:** lints Markdown with the project rules, including the
  line length of 80 columns (R-031).
- **Why not the standard library:** no step of the standard library in ADR-003,
  Context, lints Markdown. `rumdl` is the canonical Markdown linter, chosen over
  `markdownlint-cli2` because that adds a Node.js runtime and an npm dependency
  tree (ADR-003, Markdown lint).
- **Maintenance cost:** it is Beta and differs from the markdownlint defaults,
  so every version bump needs its diagnostics checked against the parity
  configuration; it has a `.sha256` file per asset (ADR-003, Markdown lint and
  Consequences).

### vacuum

- **What it solves:** lints the OpenAPI contracts under `specs/`.
- **Why not the standard library:** no step of the standard library in ADR-003,
  Context, lints OpenAPI, and the ADR names no alternative (ADR-003, OpenAPI
  lint).
- **Maintenance cost:** a Go binary with `checksums.txt` for linux and macOS on
  x86_64 and arm64, pinned in `tools.lock`. Watch its release cadence (ADR-003,
  OpenAPI lint and Consequences).
