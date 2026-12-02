# ADR-003: Pipeline tool set for Go

Status: proposed
Date: 2026-12-01

## Question

Which tools run the Go pipeline with the smallest dependency cost?

## Context

The pipeline modes and the steps come from
`specs/001-governance/spec.md` R-021, R-028 and R-029. The step issues that
need this decision are #9, #11, #12, #15, #17, #18 and #94, and all of them
are blocked by this ADR. They copy their step scripts from the
`danpamine/plinth` repository, where the same pipeline already runs on a
Rust stack.

The scaffold picked rumdl for Markdown, gitleaks for secrets, ast-grep for AST
rules and trivy for vulnerability scanning. The Go pipeline reuses the first
three and chooses the rest.

The Go standard library already covers part of the pipeline for free: `gofmt`
formats, `go vet` vets, `go test -coverprofile` tests and `go tool cover` reads
the coverage profile.

The project is Apache-2.0 inbound (ADR-002). A tool whose license is not
compatible must be recorded as such instead of assumed compatible.

As of the observation date, every tool is active and not archived.

## Options

### Formatter

The decision is between the `gofmt` formatter of the Go toolchain and the
stricter `gofumpt`.

- (a) `gofmt` from the Go toolchain. Standard library, BSD-3. No install, no
  checksum, no dependency. The default level; the observed toolchain version is
  go1.27.4.
- (b) `gofumpt` v0.12.0 (observed 2026-09-07, last release, BSD-3). Stricter.
  Installed with `go install mvdan.cc/gofumpt@latest` or from the release
  binary. The release publishes a sha256 digest per platform.

### Linter

- (a) `golangci-lint` v2.15.0 (observed 2026-10-16, last release, GPL-3.0).
  Installed from Homebrew, the release tarball or `go install`. Publishes
  `golangci-lint-2.15.0-checksums.txt`, one sha256 per platform. The strict
  default set is govet, errcheck, staticcheck, gosimple, ineffassign and
  unused. `depguard` reads the architecture table. No suppression.

### Vulnerability scan

- (a) `govulncheck` v1.1.4 (observed 2025-01-13, last release, BSD-3). Installed
  with `go install golang.org/x/vuln/cmd/govulncheck@latest`. No release asset.
  The checksum is the module checksum, for linux and macOS on amd64 and arm64.
- (b) The OSV scan with `osv-scanner` v2.7.1 (observed 2026-11-09, last release,
  Apache-2.0). Release binaries for linux and macOS on amd64 and arm64, with
  checksums in `osv-scanner_SHA256SUMS`.
- (c) `trivy` v0.77.0 (observed 2026-12-01, last release, Apache-2.0). Release
  binaries and `trivy_0.77.0_checksums.txt`.

### SBOM

- (a) `syft` v1.57.2 (observed 2026-11-16, last release, Apache-2.0). Release
  binaries and `syft_1.57.2_checksums.txt`. Emits CycloneDX.
- (b) The CycloneDX Go module v1.12.0 (observed 2026-11-23, last release,
  Apache-2.0). Installed with `go install`. Module checksum.

### Secret scan

- `gitleaks` v8.30.1 (observed 2026-03-21, last release, MIT). Checksums file
  published: `gitleaks_8.30.1_checksums.txt`. Install: Homebrew, Docker or the
  release binary.

### AST rules

- `ast-grep` v0.51.3 (observed 2026-11-16, last release, MIT). No published
  checksum file; the hash comes from the release asset. Go and Bash are built-in
  supported languages, with source
  <https://ast-grep.github.io/reference/languages>.

### Markdown lint

- `rumdl` v0.3.10 (observed 2026-11-29, last release, MIT) against
  `markdownlint-cli2` 0.24.2 (observed 2026-11-20, npm). `rumdl` is one
  binary and Beta, with a parity guard. The scaffold pinned it, from its
  release.

### OpenAPI lint

- `vacuum` v0.43.0 (observed 2026-11-25, last release, MIT). Rust binary, with
  `checksums.txt`, one binary, Spectral compatible, OpenAPI 3.0, 3.1 and 3.2.

### Coverage

- The Go standard library: `go test -coverprofile` and `go tool cover`. No tool,
  no last release date, no checksum.

## Decision

Adopt the tool set with the smallest dependency cost.

- `gofmt` for formatting, `golangci-lint` v2.15.0 for lint, the Go standard
  library for coverage, and no separate tool for vet beyond the linter.
- `govulncheck` v1.1.4 and `osv-scanner` v2.7.1, both module installed.
- `syft` v1.57.2 for the SBOM, `gitleaks` v8.30.1 for secrets, `ast-grep`
  v0.51.3 for AST rules, `rumdl` v0.3.10 for Markdown, `vacuum` v0.43.0 for
  OpenAPI.

## Consequences

Easier: the standard library covers format, vet, test and coverage, so no tool
and no checksum enter the dependency set.

Harder: the linter, the scanners and the Markdown linter are third-party tools
that need an entry in the dependency registry and a checksum in the lock file.

Watch: the license of `golangci-lint`, the Beta status of `rumdl` and the
release cadence of every tool.

## Sources

All sources accessed 2026-12-01.

- S1: `golangci-lint`, install methods:
  <https://golangci-lint.run/welcome/install/>.
- S2: `golangci-lint`, releases:
  <https://github.com/golangci/golangci-lint/releases>.
- S3: `go install`, module documentation:
  <https://pkg.go.dev/cmd/go#hdr-Modules>.
- S4: Go, "Install packages and commands":
  <https://go.dev/doc/install>.
- S5: `gofumpt`, releases:
  <https://github.com/mvdan/gofumpt/releases>.
- S6: `golangci-lint`, checksums:
  <https://github.com/golangci/golangci-lint/releases>.
- S7: `gitleaks`, checksums:
  <https://github.com/gitleaks/gitleaks/releases>.
- S8: `ast-grep`, supported languages:
  <https://ast-grep.github.io/reference/languages>.
- S9: `rumdl`, releases:
  <https://github.com/rvben/rumdl/releases>.
- S10: `vacuum`, releases:
  <https://github.com/daveshanley/vacuum/releases>.
- S11: `syft`, releases:
  <https://github.com/anchore/syft/releases>.
- S12: `osv-scanner`, releases:
  <https://github.com/google/osv-scanner/releases>.
