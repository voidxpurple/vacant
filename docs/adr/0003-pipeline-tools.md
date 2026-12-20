# ADR-003: Pipeline tool set for Go

Status: accepted
Date: 2026-12-01

Note, 2026-12-07: `.golangci.yml` turns off exactly two revive rules,
`exported` and `package-comments`, because the rule `no-comments` (R-028)
bans the comments they demand. Every other linter and revive rule stays at
its default, and nothing else may be relaxed. The decision is as below.

Note, 2026-12-19: the macOS and ARM entries were removed from the lock
because only Linux on x86_64 is supported; adding one back needs its hashes
and its cross build again.

## Question

Which tools run the Go pipeline with the smallest dependency cost?

Dependency cost is the number of third-party binaries and runtimes the
pipeline must install, pin and verify by checksum, and the pin updates
each one asks for; an option with a lower cost wins.

## Context

The pipeline modes and the steps come from
`specs/001-governance/spec.md` R-021, R-028 and R-029. The step issues that
need this decision are #9, #11, #12, #15, #17, #18 and #94, and all of them
are blocked by this ADR. They copy their step scripts from the
`danpamine/plinth` repository, where the same pipeline already runs on a
Rust stack. Its `tools.lock` pins rumdl, ast-grep, gitleaks and trivy, and
its SBOM step runs the language-native `cargo-cyclonedx` [S38].

The Go standard library already covers part of the pipeline for free: `gofmt`
formats, `go vet` vets, `go test -coverprofile` tests and `go tool cover` reads
the coverage profile.

The project is Apache-2.0 inbound (ADR-002). A tool whose license is not
compatible must be recorded as such instead of assumed compatible.

Versions below are observed and dated, not pinned. The pins live in the
tools lock file that the step issues create. The install commands use the
observed version instead of `@latest`, so the version is fixed.

A checksum file or a release `digest` verifies the downloaded archive.
`tools.lock` records the sha256 of the extracted tool binary, one per
platform, as the `plinth` lock does [S38], and R-029 asks for one sha256
per platform. The step issues (#18 and the others) extract each archive
and hash the binary.

### How the versions were observed

All observations were made on 2026-12-02.

- GitHub releases: `gh release view -R <owner>/<repo> --json
  tagName,publishedAt,isPrerelease,assets`. Every observed release is a
  full release, not a pre-release.
- Licenses: `gh api repos/<owner>/<repo>/license`, read with the license
  file linked in the sources.
- Archive status: `gh repo view <owner>/<repo> --json isArchived`. No
  repository listed in this ADR is archived. This ADR makes no other claim
  about how active a project is.
- Assets with no checksum file: the `digest` field that `gh release view
  --json assets` returns for each asset.
- `golang.org/x/vuln`: the module proxy,
  `curl https://proxy.golang.org/golang.org/x/vuln/@latest`. Its GitHub
  mirror publishes releases that stop at v1.1.4 and are not the source.
- `markdownlint-cli2`: the npm registry,
  `curl https://registry.npmjs.org/markdownlint-cli2`.
- Go toolchain: `curl 'https://go.dev/dl/?mode=json'`.

## Options

### Formatter

- (a) `gofmt` from the Go toolchain, BSD-3-Clause [S2]. No install, no
  checksum, no dependency. The observed toolchain is go1.27.4 [S1].
- (b) `gofumpt` v0.12.0, released 2026-09-07 [S3], BSD-3-Clause [S5]. It
  enforces a stricter format than `gofmt` and stays compatible with it
  [S4]. Install: `go install mvdan.cc/gofumpt@v0.12.0`, or the release
  binary. No checksum file; each linux and macOS asset on amd64 and arm64
  carries a sha256 `digest` [S3].

`gofumpt` lost: it adds one binary and one pin for a format that `gofmt`,
at no cost, already makes consistent.

### Linter

- (a) `golangci-lint` v2.15.0, released 2026-10-16 [S6], GPL-3.0 [S7].
  Install in CI: the release tarball [S10], checked against
  `golangci-lint-2.15.0-checksums.txt`, one sha256 per asset for linux and
  macOS on amd64 and arm64 [S6].

The default set in v2 is the `standard` group: `errcheck`, `govet`,
`ineffassign`, `staticcheck` and `unused` [S9]. v2 has no `gosimple`
linter: `gosimple` and `stylecheck` were merged into `staticcheck` [S8].
No suppression.

`golangci-lint` is GPL-3.0 [S7]. The project runs it as an external binary
in CI. It is not a module in `go.mod`, it is not linked into the bot, and
the project does not distribute it. This ADR draws no legal conclusion
from these facts.

`golangci-lint` is chosen because `specs/002-foundations/spec.md` already
requires "golangci-lint without suppression". `go vet` runs as `govet`
inside it [S9], so no separate vet step exists.

### Vulnerability scan

- (a) `govulncheck` from `golang.org/x/vuln` v1.10.0, released 2026-11-17
  [S11], BSD-3-Clause [S12]. It uses static analysis to report only
  vulnerabilities that the code can reach [S13]. It has no release asset,
  so it is built with
  `go install -trimpath golang.org/x/vuln/cmd/govulncheck@v1.10.0` and
  `CGO_ENABLED=0` under the pinned Go toolchain (go1.27.5), and
  `tools.lock` records the sha256 of the resulting binary for each
  platform (R-029). The hashes belong to that toolchain version. The rule
  for a tool with no release asset is: build it from its module with
  `-trimpath` and pin the binary hash only. The module checksum database
  verifies the module source, not the compiled binary [S39].
  Reproducibility was checked in issue #134: two builds with different
  build caches give equal hashes with `-trimpath`, while without it the
  hash changes with the GOPATH. The proof lives in the installer
  self-test of issue #134, which builds twice offline and compares; it
  moved there from the step of issue #18.
  Note, 2026-12-11: the pin moved from go1.27.4 to go1.27.5 (issue #215).
  Under go1.27.4 `govulncheck` reported two vulnerabilities in the
  standard library: GO-2026-7038 in `encoding/json`, fixed in go1.27.5,
  and one in the HTTP/2 code of `net/http`. Under go1.27.5 it reports
  nothing. The four binary hashes in `tools.lock` were built again under
  go1.27.5, and `go.mod` requires go 1.27.5.
- (b) The OSV scan with `osv-scanner` v2.7.1, released 2026-11-09 [S15],
  Apache-2.0 [S16]. Release binaries for linux and macOS on amd64 and
  arm64, with checksums in `osv-scanner_SHA256SUMS` [S15].
- (c) `trivy` v0.77.0, released 2026-12-01 [S17], Apache-2.0 [S18].
  Release binaries and `trivy_0.77.0_checksums.txt` [S17]. It scans many
  targets with several scanners [S19].

These rejections apply to scanning the Go source dependencies (`go.mod`)
only. `go.mod` is the only dependency manifest of the source code; the
container image of M5-03 is a separate target (see "Container image scan").

`osv-scanner` lost: the Go vulnerability database that `govulncheck`
reads already serves its entries in the OSV schema [S14]. A second scanner
adds a binary and a pin for the same data. Revisit it if a manifest of
another ecosystem enters the source code.

`trivy` lost for the same reason, and because it reports every module in
`go.mod` whether the code calls the vulnerable symbol or not, where
`govulncheck` narrows the report to reachable code [S13].

### Container image scan

R-034 requires that a container image build passes a scan
(`specs/002-foundations/spec.md`), and issue M0-12 (#18) puts container
scanning out of scope. This ADR does not choose the tool. Issue M5-04
(#97) decides it, using the tool pinned in `tools.lock`, after the
Dockerfile of M5-03 exists and where the bot runs (Q5) is known. `trivy`
is the candidate because the scaffold already pins it [S38]. No version
is pinned here.

Note, 2026-12-20: `trivy` v0.77.0 (Apache-2.0) is chosen and pinned in
`.devsecops/tools.lock` for `linux-amd64` (issue #97). On 2026-12-20,
v0.77.0 was still the latest stable release [S17], [S18]. The
`container-scan` step builds `infra/Dockerfile` and runs `trivy image` with
`--scanners vuln`, `--severity UNKNOWN,LOW,MEDIUM,HIGH,CRITICAL` and
`--ignore-unfixed`, so any fixable vulnerability fails the scan. `trivy`
runs as an external binary in `ci` only and is not linked into the bot.

### SBOM

- (a) `cyclonedx-gomod` v1.12.0, released 2026-08-22 [S20], Apache-2.0
  [S21]. The release assets [S20] are
  `cyclonedx-gomod_1.12.0_darwin_amd64.tar.gz`, `..._darwin_arm64.tar.gz`,
  `..._linux_amd64.tar.gz` and `..._linux_arm64.tar.gz` (plus Windows
  zips), one `.bom.json` per platform,
  `cyclonedx-gomod_1.12.0_checksums.txt` and its `.sig` and `.pem` files.
  Its `app` mode lists only the modules compiled into the
  application [S22]. Install: the release binary. The archive is verified
  against the checksum file or the asset `digest` [S20], and the step
  issue records the hash of the extracted binary.
- (b) `syft` v1.57.2, released 2026-11-16 [S23], Apache-2.0 [S24]. Release
  binaries and `syft_1.57.2_checksums.txt` [S23]. It reads container
  images, file systems and archives across dozens of ecosystems [S25].

`syft` lost: both are one binary with a checksum file, but `syft` covers
ecosystems a Go-only repository does not have, and `cyclonedx-gomod`
matches the language-native SBOM step of `plinth` [S38].

### Secret scan

- `gitleaks` v8.30.1, released 2026-03-21 [S26], MIT [S27]. Checksum file:
  `gitleaks_8.30.1_checksums.txt` [S26]. Install: the release binary for
  linux and macOS on x64 and arm64 [S26]. Reused from the scaffold.

### AST rules

- `ast-grep` 0.51.3, released 2026-11-16 [S28], MIT [S29]. No checksum
  file; each linux and macOS asset on x86_64 and aarch64 carries a sha256
  `digest` [S28]. Go and Bash are built-in languages [S30]. Reused from
  the scaffold.

### Markdown lint

- (a) `rumdl` v0.3.10, released 2026-11-29 [S31], MIT [S32]. One binary,
  with a `.sha256` file per asset for linux and macOS on x86_64 and
  aarch64 [S31]. It reads markdownlint configuration files and is
  currently Beta [S33]. The scaffold already pins it [S38].
- (b) `markdownlint-cli2` 0.24.2, published 2026-11-20 on npm, MIT [S34].
  It needs Node.js 22 or newer and nine direct npm dependencies [S35].

`markdownlint-cli2` lost: it adds the Node.js runtime and an npm
dependency tree to a Go pipeline.

`rumdl` differs from the markdownlint defaults in MD004, MD010, MD027,
MD051 and extra MD013 exemptions [S40]. R-031 names the default
markdownlint rules, so `rumdl` meets it only under the parity
configuration of the scaffold [S40], enforced by its Markdown step [S38]:

- every rule enabled;
- MD013 at 80 columns, code blocks included;
- MD010 `code-blocks = true`;
- MD027 `list-items = true`;
- MD051 `ignore-case = false`;
- inline disable comments and relaxed configuration files rejected.

`rumdl` is the canonical Markdown linter. The pipeline checks Markdown
with `rumdl` under that parity configuration; its exit status decides the
step.
`markdownlint-cli2` is not installed.

### OpenAPI lint

- `vacuum` v0.43.0, released 2026-11-25 [S36], MIT [S37]. A Go binary with
  `checksums.txt` for linux and macOS on x86_64 and arm64 [S36].

### Coverage

- The Go standard library: `go test -coverprofile` and `go tool cover`. No
  tool, no release, no checksum.

## Decision

Adopt the tool set with the smallest dependency cost, as defined in the
question. Besides the Go toolchain, the result is seven third-party tools:
`golangci-lint`, `govulncheck`, `cyclonedx-gomod`, `gitleaks`,
`ast-grep`, `rumdl` and `vacuum`.

- `gofmt` for formatting, `golangci-lint` for lint with the `standard`
  set (vet runs there as `govet`), and the Go standard library for tests
  and coverage.
- `govulncheck` for vulnerabilities in the Go source dependencies, with no
  second scanner. The container image scan is decided in M5-04 (#97).
- `cyclonedx-gomod` for the SBOM, `gitleaks` for secrets, `ast-grep` for
  AST rules, `rumdl` as the canonical Markdown linter and `vacuum` for
  OpenAPI.

The architecture table is read by the Go architecture test with
`go list`, as ADR-001 decides; the linter does not read it.

## Consequences

Easier: the standard library covers format, test and coverage, so no tool
and no checksum enter the dependency set for them.

Harder: all seven third-party tools (`golangci-lint`, `govulncheck`,
`cyclonedx-gomod`, `gitleaks`, `ast-grep`, `rumdl` and `vacuum`) need an
entry in the dependency registry and a checksum in the lock file.

Watch: the license of `golangci-lint` if the way the project uses it
changes, any non-Go manifest that would bring back an OSV scan, the Beta
status of `rumdl` [S33] and its diagnostics against the parity
configuration on every version bump [S40], and the release cadence of
every tool.

## Sources

All sources accessed 2026-12-02.

- S1: Go, downloads in JSON: <https://go.dev/dl/?mode=json>.
- S2: Go, license: <https://go.dev/LICENSE>.
- S3: `gofumpt` v0.12.0 release:
  <https://github.com/mvdan/gofumpt/releases/tag/v0.12.0>.
- S4: `gofumpt`, README: <https://github.com/mvdan/gofumpt>.
- S5: `gofumpt`, license:
  <https://github.com/mvdan/gofumpt/blob/master/LICENSE>.
- S6: `golangci-lint` v2.15.0 release:
  <https://github.com/golangci/golangci-lint/releases/tag/v2.15.0>.
- S7: `golangci-lint`, license:
  <https://github.com/golangci/golangci-lint/blob/main/LICENSE>.
- S8: `golangci-lint`, v2 migration guide:
  <https://golangci-lint.run/docs/product/migration-guide/>.
- S9: `golangci-lint` v2.15.0 source, `WithGroups(config.GroupStandard)`
  calls in `pkg/lint/lintersdb/builder_linter.go`:
  <https://github.com/golangci/golangci-lint/blob/v2.15.0/pkg/lint/lintersdb/builder_linter.go>.
- S10: `golangci-lint`, install in CI:
  <https://golangci-lint.run/docs/welcome/install/ci/>.
- S11: Go module proxy, `golang.org/x/vuln` latest:
  <https://proxy.golang.org/golang.org/x/vuln/@latest>.
- S12: `golang.org/x/vuln`, license:
  <https://github.com/golang/vuln/blob/master/LICENSE>.
- S13: `govulncheck`, documentation:
  <https://pkg.go.dev/golang.org/x/vuln/cmd/govulncheck>.
- S14: Go vulnerability database, OSV schema:
  <https://go.dev/security/vuln/database>.
- S15: `osv-scanner` v2.7.1 release:
  <https://github.com/google/osv-scanner/releases/tag/v2.7.1>.
- S16: `osv-scanner`, license:
  <https://github.com/google/osv-scanner/blob/main/LICENSE>.
- S17: `trivy` v0.77.0 release:
  <https://github.com/aquasecurity/trivy/releases/tag/v0.77.0>.
- S18: `trivy`, license:
  <https://github.com/aquasecurity/trivy/blob/main/LICENSE>.
- S19: `trivy`, README: <https://github.com/aquasecurity/trivy>.
- S20: `cyclonedx-gomod` v1.12.0 release:
  <https://github.com/CycloneDX/cyclonedx-gomod/releases/tag/v1.12.0>.
- S21: `cyclonedx-gomod`, license:
  <https://github.com/CycloneDX/cyclonedx-gomod/blob/main/LICENSE>.
- S22: `cyclonedx-gomod`, README:
  <https://github.com/CycloneDX/cyclonedx-gomod>.
- S23: `syft`, releases: <https://github.com/anchore/syft/releases>.
- S24: `syft`, license: <https://github.com/anchore/syft/blob/main/LICENSE>.
- S25: `syft`, README: <https://github.com/anchore/syft>.
- S26: `gitleaks` v8.30.1 release:
  <https://github.com/gitleaks/gitleaks/releases/tag/v8.30.1>.
- S27: `gitleaks`, license:
  <https://github.com/gitleaks/gitleaks/blob/master/LICENSE>.
- S28: `ast-grep` 0.51.3 release:
  <https://github.com/ast-grep/ast-grep/releases/tag/0.51.3>.
- S29: `ast-grep`, license:
  <https://github.com/ast-grep/ast-grep/blob/main/LICENSE>.
- S30: `ast-grep`, supported languages:
  <https://ast-grep.github.io/reference/languages>.
- S31: `rumdl` v0.3.10 release:
  <https://github.com/rvben/rumdl/releases/tag/v0.3.10>.
- S32: `rumdl`, license:
  <https://github.com/rvben/rumdl/blob/main/LICENSE>.
- S33: `rumdl`, README: <https://github.com/rvben/rumdl>.
- S34: npm registry, `markdownlint-cli2`:
  <https://registry.npmjs.org/markdownlint-cli2>.
- S35: `markdownlint-cli2`, `package.json`:
  <https://github.com/DavidAnson/markdownlint-cli2/blob/main/package.json>.
- S36: `vacuum` v0.43.0 release:
  <https://github.com/daveshanley/vacuum/releases/tag/v0.43.0>.
- S37: `vacuum`, license:
  <https://github.com/daveshanley/vacuum/blob/main/LICENSE>.
- S38: `plinth`, `.devsecops/` (`tools.lock`, `steps/sbom.sh` and
  `steps/markdown.sh`):
  <https://github.com/danpamine/plinth/tree/main/.devsecops>.
- S39: Go modules reference, checksum database:
  <https://go.dev/ref/mod#checksum-database>.
- S40: `plinth`, ADR-005, file `0005-markdown-linter.md`, section "Rule
  coverage": <https://github.com/danpamine/plinth/tree/main/docs/adr>.
