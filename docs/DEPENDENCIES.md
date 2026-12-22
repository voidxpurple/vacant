# Dependencies

Every direct module in `go.mod` (a `require` without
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

### go.yaml.in/yaml/v4

- **What it solves:** decodes YAML (v4.0.0, Apache-2.0). The architecture test
  reads `config/architecture/dependencies.yaml` and the parity test reads
  `specs/003-job-model/contracts/catalogs.yaml` with it, so the module has
  one YAML parser. It rejects duplicate keys and a scalar where a list is
  expected. The `internal/architecture` tests and the language policy loader
  in `internal/adapters/config` import it; `internal/domain` keeps the
  standard library only.
- **Why not the standard library:** the standard library has no YAML decoder.
  Two hand-written parsers accepted duplicate keys and nested values without
  an error, and each had to be kept in step with the files it reads.
- **Maintenance cost:** the module is the maintained successor of the
  archived `gopkg.in/yaml.v3` and has no dependencies of its own (its
  `go.mod` has no `require`). Tagged v4.0.0 on 2026-11-04; the loader of
  `language-policy.yaml` links it into the bot binary. Watch its release
  cadence and advisories (`govulncheck`).

### github.com/disgoorg/disgo

- **What it solves:** the Discord gateway client (v0.21.0, Apache-2.0,
  released 2026-12-21), chosen in ADR-004. `internal/adapters/discord` uses
  its `gateway` package to connect, identify, resume, heartbeat and
  reconnect, and to read the connection state for the readiness probe
  (R-017). The same module is meant to carry slash commands, forum posts with
  applied tags and the REST rate limits in later issues.
- **Why not the standard library:** the standard library has no WebSocket
  client, and `golang.org/x/net/websocket` says it lacks features. Writing
  the heartbeat, Identify, Resume, close-code rules and the gateway send limit
  in the project is the most code for needs that the module already covers,
  and a bug there shows up as a ban (ADR-004).
- **Maintenance cost:** the module is v0.x, so its API may break between
  releases, and the adapter keeps the use of it behind `app.Probe`. The
  `gateway` package compiles in six more modules: `disgoorg/json/v2`,
  `disgoorg/omit`, `disgoorg/snowflake/v2`, `gorilla/websocket`,
  `klauspost/compress` and `sasha-s/go-csync`. All but `snowflake`, `omit`
  and `gorilla/websocket`, which have their own entries, are indirect. All
  are covered by `govulncheck` and the SBOM. `gorilla/websocket` and
  `klauspost/compress` are pinned above the versions disgo asks for, because
  those versions carry known advisories (GO-2026-6278, GO-2026-6865); the
  pin moves up with `golang.org/x/net`. Watch its releases and advisories,
  and re-read the Discord limits when it is upgraded.

### github.com/disgoorg/snowflake/v2

- **What it solves:** the Discord ID type (v2.0.3, Apache-2.0) that every
  `rest` call of disgo takes and returns. The forum publisher in
  `internal/adapters/discord` names `snowflake.ID` in its method signatures
  for the forum channel and the applied tags.
- **Why not the standard library:** the `rest` methods of disgo are declared
  with `snowflake.ID`, so the adapter cannot call them or fake them in tests
  with a plain integer or string.
- **Maintenance cost:** the module was already compiled into the bot as an
  indirect requirement of disgo, so this entry adds no new code to the
  binary. It is small, it moves with disgo, and it is covered by
  `govulncheck` and the SBOM.

### github.com/gorilla/websocket

- **What it solves:** the WebSocket library under the disgo gateway
  (BSD-2-Clause). `internal/adapters/discord` gives the gateway its own
  `Dialer`, so a refused start reports the status and `Retry-After` of the
  handshake, which disgo otherwise retries on its own and never returns.
- **Why not the standard library:** the standard library has no WebSocket
  client, and `gateway.WithDialer` takes the `Dialer` type of this module.
- **Maintenance cost:** the module was already compiled into the bot as an
  indirect requirement of disgo, so this entry adds no new code to the
  binary. It stays pinned as described under disgo and is covered by
  `govulncheck` and the SBOM.

### github.com/disgoorg/omit

- **What it solves:** the optional-field type (v1.0.0, Apache-2.0) that disgo
  uses for `default_member_permissions`. `internal/adapters/discord` sets it
  to the Administrator bit when it registers `/vacant` (R-015).
- **Why not the standard library:** the field of `SlashCommandCreate` is
  declared as `omit.Omit[*Permissions]`, and only the module builds a value
  of that type.
- **Maintenance cost:** the module was already compiled into the bot as an
  indirect requirement of disgo, so this entry adds no new code to the
  binary. It is tiny, it moves with disgo, and it is covered by
  `govulncheck` and the SBOM.

### modernc.org/sqlite

- **What it solves:** the embedded SQL database of R-013 and R-014
  (v1.64.0, BSD-3-Clause), chosen in ADR-006. `internal/adapters/storage`
  opens it through `database/sql` with the driver name `sqlite` and keeps
  jobs, fingerprints, thread ids, rejections, the setup record and the
  role records in one file.
- **Why not the standard library:** the standard library has
  `database/sql` but no database engine. A hand-written file store would
  need its own atomic writes, indexes, filters and three-key sort for
  R-014, and it guards against double posts (ADR-006, option D).
- **Maintenance cost:** a CGo-free port of SQLite that compiles eleven
  more modules, among them `modernc.org/libc`, which must stay at the
  exact version the driver's `go.mod` names. Each bump changes the bundled
  SQLite version; read its release notes and run the adapter tests. Watch
  advisories with `govulncheck` and the SBOM.

### golang.org/x/text

- **What it solves:** provides CLDR display names for ISO 3166-1 countries
  and ISO 639-1 languages (`language` and `language/display`, v0.45.0,
  BSD-3-Clause). `internal/app` uses it to render localized location and
  posting language names in job posts (R-007).
- **Why not the standard library:** the standard library has no locale
  display-name tables for countries or languages, and maintaining 249
  country names and 184 language names per locale in the bundles would
  duplicate CLDR data by hand.
- **Maintenance cost:** maintained by the Go team with no external runtime
  dependencies, and already compiled in as an indirect requirement of
  `golang.org/x/net`. Watch advisories with `govulncheck`.

## Tools

Each entry is named as in `.devsecops/tools.lock`, which holds the pinned
version and the sha256 values.

### golangci-lint

- **What it solves:** runs the `standard` linter set, without suppression
  (ADR-003, Linter).
- **Why not the standard library:** The standard library covers formatting, vet,
  tests and coverage (ADR-003, Context). The `standard` set adds `errcheck`,
  `ineffassign`, `staticcheck` and `unused`, and runs `go vet` as `govet`;
  `specs/002-foundations/spec.md` already requires it (ADR-003, Linter).
- **Maintenance cost:** pinned in `tools.lock` with the sha256 of the release
  archive, from the checksum file, and of the binary. It is GPL-3.0 and runs as
  an external binary that is not linked or distributed; watch its license if
  that use changes, and its release cadence (ADR-003, Linter and Consequences).

### govulncheck

- **What it solves:** reports the vulnerabilities in the Go source
  dependencies that the code can reach (ADR-003, Vulnerability scan).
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
  Context, produces an SBOM. In its `app` mode `cyclonedx-gomod` lists only the
  modules compiled into the application, and it matches the language-native
  SBOM step of `plinth` (ADR-003, SBOM). The step runs its `app` mode on
  `cmd/vacant` (`.devsecops/steps/sbom.sh`, R-029).
- **Maintenance cost:** a release binary verified against the checksum file or
  the asset digest; the lock records the hash of the extracted binary. Watch its
  release cadence (ADR-003, SBOM and Consequences).

### gitleaks

- **What it solves:** scans for secrets (ER-009; ADR-003, Secret scan).
- **Why not the standard library:** no step of the standard library in ADR-003,
  Context, scans for secrets, and the ADR names no alternative. It is reused
  from the scaffold (ADR-003, Secret scan).
- **Maintenance cost:** a release binary for linux and macOS on x64 and arm64
  with a checksum file, pinned in `tools.lock`. Watch its release cadence
  (ADR-003, Secret scan and Consequences).

### ast-grep

- **What it solves:** enforces the code quality and layering rules (R-028).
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

- **What it solves:** lints the OpenAPI contracts, such as
  `contracts/openapi.yaml` (ADR-003, OpenAPI lint;
  `specs/002-foundations/spec.md`).
- **Why not the standard library:** no step of the standard library in ADR-003,
  Context, lints OpenAPI, and the ADR names no alternative (ADR-003, OpenAPI
  lint).
- **Maintenance cost:** a Go binary with `checksums.txt` for linux and macOS on
  x86_64 and arm64, pinned in `tools.lock`. Watch its release cadence (ADR-003,
  OpenAPI lint and Consequences).

### trivy

- **What it solves:** scans the container image built from `infra/Dockerfile`
  for known vulnerabilities that have fixes available (R-029, R-034; ADR-003,
  Container image scan).
- **Why not the standard library:** no step of the standard library in ADR-003,
  Context, scans container image layers or OS packages, and `govulncheck` covers
  Go source dependencies only.
- **Maintenance cost:** Apache-2.0 release binary for `linux-amd64`, verified
  against `trivy_0.77.0_checksums.txt` and pinned in `.devsecops/tools.lock`.
  Runs as an external binary in `ci` only; watch its release cadence (ADR-003,
  Container image scan).
