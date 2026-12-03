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
- **Why not the standard library:** `go vet` covers a small set of checks;
  the standard library has no linter runner for style, error handling and
  security rules.
- **Maintenance cost:** one pinned version in `tools.lock`; a bump needs new
  checksums and a run of the lint rules, a few times a year.

### govulncheck

- **What it solves:** reports known vulnerabilities in the Go modules and
  the standard library that the code actually calls.
- **Why not the standard library:** the Go toolchain has no vulnerability
  scanner and no access to the Go vulnerability database.
- **Maintenance cost:** built from source with `go install`, so the pin is
  tied to a Go toolchain version; a toolchain bump needs new hashes.

### cyclonedx-gomod

- **What it solves:** generates the software bill of materials of the Go
  module in the CycloneDX format.
- **Why not the standard library:** `go list` and `go version -m` give raw
  module data, not a CycloneDX document.
- **Maintenance cost:** one pinned version; a bump needs new checksums and a
  check that the SBOM format did not change.

### gitleaks

- **What it solves:** scans commits and the working tree for secrets before
  they are pushed (ER-009).
- **Why not the standard library:** secret detection needs a maintained set
  of rules and entropy checks that the standard library does not provide.
- **Maintenance cost:** one pinned version; rule updates arrive with new
  releases, and a bump needs new checksums.

### ast-grep

- **What it solves:** checks the architecture rules of the Go code as
  syntax-tree patterns (ER-010).
- **Why not the standard library:** `go/ast` can do it, but each rule would
  be Go code to write and test; ast-grep states a rule as a pattern.
- **Maintenance cost:** one pinned version with no checksum file, so the
  digest comes from the release asset; the rule syntax may change.

### rumdl

- **What it solves:** lints Markdown with the project rules, including the
  line length of 80 columns (R-031).
- **Why not the standard library:** the standard library has no Markdown
  parser or linter.
- **Maintenance cost:** one pinned version; a bump needs new checksums and a
  run over all Markdown files, because rules can change between releases.

### vacuum

- **What it solves:** lints the OpenAPI contracts under `specs/`.
- **Why not the standard library:** the standard library has no OpenAPI
  parser or rule engine.
- **Maintenance cost:** one pinned version; a bump needs new checksums and a
  run over the contracts, because rule sets can change between releases.
