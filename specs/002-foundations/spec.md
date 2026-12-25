# 002: Foundations: architecture, runtime and release

> Status: v0 (ADR-001 accepted, approved by the maintainers) | Date: 2026-11-30
> Protected file: changes only in a commit signed by a maintainer.
> Paths that start with `contracts/` are relative to this folder.

## 1. Why

One clean base that every other feature builds on: a hexagonal Go module, a
tested dependency table, validated configuration, a health check and a
release. Milestones: M1 and M5.

## 2. Architecture

- **Style (accepted in ADR-001):** hexagonal, inside one Go module at
  the repository root (`go.mod`, `cmd/` and `internal/`). The dependency
  table is in `config/architecture/dependencies.yaml` (protected) and a test
  enforces it (R-027).
  - `internal/domain`: job, salary, catalogs, language policy, fingerprint.
    Standard library only; no I/O, no clock, no randomness.
  - `internal/app`: use cases (`CollectJobs`, `PublishJob`, `SearchJobs`,
    `SyncTags`, `Health`) and the ports they need: `JobSource`,
    `JobRepository`, `Publisher`, `Clock`, `Probe`, `RateLimiter`.
  - `internal/adapters`: `discord`, `sources/<name>`, `storage`,
    `scheduler`, `config`, `logging`, `httpserver`.
  - `internal/testkit`: fakes and fixture helpers; imported by tests only.
  - `cmd/vacant`: the composition root with a testable `run()`.
- **Repository layout:** `cmd/` and `internal/` (the Go module is at the
  root, with `go.mod` and `go.sum`), `docs/` (adr, reviews, runbooks),
  `infra/`, `specs/` (one folder per feature, each with its own
  `contracts/`), and the pipeline files at the root (`.devsecops/`,
  `hooks/`, `config/`, `.github/`).
- **Rules enforced by tooling:** `gofmt` or its stricter variant, `go vet`,
  golangci-lint without suppression, ast-grep rules (R-028), the dependency
  table, coverage, secret scan, vulnerability scan, SBOM, Markdown lint.
  The tool set is decided in ADR-003.

## 3. Technical plan

- **Language:** Go. The toolchain version comes from `go.mod` and
  `.devsecops/tools.lock`, never from this document.
- **Libraries:** the HTTP layer, the Discord client, the storage engine and
  the scheduler are decided in ADRs. "Use no library" is a valid outcome of
  each ADR; the standard library is the baseline to beat.
- **Testing:** unit tests on the domain; use cases with fakes; golden files
  for rendered posts; fixtures for every source; an in-process end-to-end
  test with a fake source and a fake Discord (R-020).
- **CI:** one Linux job runs `ci` mode. Developers can work on Linux on x86_64
  or WSL.

## 4. Requirements

### R-016 — Configuration and secrets

- **Requirement:** Configuration comes from environment variables, validated
  at start. Secrets use a type that prints as redacted. The bot fails fast on
  missing required settings.
- **Variables:** `DISCORD_TOKEN` is required and is a secret. It is the
  only Discord setting in the environment. No variable holds a channel, a
  locale or a role:
  - the forum channel and the message locale are chosen by `/vacant setup`
    and kept in storage (R-008 of `specs/004-publish-jobs/spec.md`); until
    then the locale is `en` (R-018 of that spec);
  - member notification filters and pending DM deliveries are stored by
    the bot (R-037 of `specs/004-publish-jobs/spec.md`); no role id is
    stored;
  - the administrative commands are limited by the Administrator
    permission (R-015 of `specs/004-publish-jobs/spec.md`).
- **Application id:** no variable holds it. At start, before it registers
  the commands, the bot reads its id from `GET /applications/@me`, which
  returns the application of the requesting bot user
  ([Discord, Get Current Application](https://docs.discord.com/developers/resources/application#get-current-application)).
  A failure of that request that is not retried (R-043) stops the start with
  an error that names the request and never prints the token.
- **Removed variables:** `DISCORD_FORUM_CHANNEL_ID`,
  `DISCORD_APPLICATION_ID`, `MESSAGE_LOCALE` and `DISCORD_NOTIFY_ROLES`
  are not read. When one of them is set, the bot starts and logs one
  warning at level warn that names the variable and not its value.
- **Other settings:**
  `GONE_AFTER_MISSED_RUNS` is optional, defaults to 3 and holds an integer
  of at least 1: the number of consecutive successful collections of a
  source that must miss a job before it is gone (R-039 of
  `specs/005-collect-jobs/spec.md`). A value that is not an integer of at
  least 1 stops the start with an error that names the variable.
  `DATABASE_PATH` is optional, defaults to `vacant.db` (a file in the
  working directory) and holds a non-empty text: the path of the SQLite
  database file (ADR-006). When it is missing or empty, the default is
  used. The bot creates the file when it does not exist. A path that
  cannot be opened or written stops the start with an error that names
  the variable. The path is not a secret.
  `B2_KEY_ID`, `B2_APPLICATION_KEY` and `B2_BUCKET` are optional together
  and configure the off-host backup copies to a private Backblaze B2 bucket
  and the restore from it at start (R-013 of
  `specs/005-collect-jobs/spec.md`, ADR-022, ADR-024). `B2_APPLICATION_KEY`
  is a secret; `B2_KEY_ID` and `B2_BUCKET` are non-empty strings. No log
  line or error ever prints `B2_KEY_ID` or `B2_APPLICATION_KEY`. When all
  three are missing or empty, configuration loads with off-host backups
  disabled and the bot logs one warning at level warn at start. When one
  or two of the three are non-empty and another is missing or empty, the
  process fails at start with an error that names the missing variables
  and never prints any value.
  A missing or invalid variable stops the start with an error that names
  it.
- **Acceptance:**
  - Given a missing token, then the process exits non-zero with a message
    naming the variable and never printing a secret.
  - Given `DISCORD_TOKEN` and no other variable, then the configuration
    loads. Given also no record of setup, then the message locale is `en`.
  - Given `DISCORD_FORUM_CHANNEL_ID`, `DISCORD_APPLICATION_ID`,
    `MESSAGE_LOCALE` or `DISCORD_NOTIFY_ROLES` next to the token, then the
    configuration loads, the value is not used and the log has one warning
    that names the variable and not its value.
  - Given a start, then the bot reads its application id from
    `GET /applications/@me` before it registers the commands. Given that
    request fails and is not retried (R-043), then the process exits
    non-zero with a message that names the request and never prints the
    token.
  - Given no `GONE_AFTER_MISSED_RUNS`, then the setting is 3. Given
    `GONE_AFTER_MISSED_RUNS` of 5, then it is 5. Given `0`, `-1` or `three`,
    then the process exits non-zero naming the variable.
  - Given no `DATABASE_PATH`, then the database file is `vacant.db` in the
    working directory. Given `DATABASE_PATH` set to an empty text, then the
    default is used too. Given a path of a file that does not exist, then
    the bot creates it.
  - Given a `DATABASE_PATH` that cannot be opened or written, then the
    process exits non-zero with a message that names `DATABASE_PATH`.
  - Given `B2_KEY_ID`, `B2_APPLICATION_KEY` and `B2_BUCKET` all unset or
    empty, then the configuration loads with off-host backups disabled and
    logs one warning at start.
  - Given one or two of `B2_KEY_ID`, `B2_APPLICATION_KEY` and `B2_BUCKET`
    set and another missing or empty, then the process exits non-zero
    naming each missing variable and never printing any value.
  - Given all three B2 variables set, then the configuration loads and
    redacts `B2_APPLICATION_KEY` and `B2_KEY_ID`.

### R-017 — Health check

- **Requirement:** `GET /health` is declared in `contracts/openapi.yaml`, backed
  by a use case and a probe port, and reports liveness and readiness (Discord
  session and storage). It is permanent, not an example.
- **Subcommand:** `vacant healthcheck` makes one `GET /health` to the
  loopback address at the port of the HTTP server, with a timeout of 3
  seconds, prints one line and exits 0 on a 200 and 1 on anything else (a
  503, a refused connection or no answer in time). It reads no setting, needs
  no `DISCORD_TOKEN` and opens no database. The image runs it as its
  `HEALTHCHECK` in exec form, because the distroless base has no shell and no
  `curl`.
- **Acceptance:** Given both probes up, then the answer is 200. Given one
  down, then 503 naming the dependency. Given a 200, then `vacant
  healthcheck` exits 0; given a 503, a refused connection or no answer in
  time, then it exits 1.

### R-027 — Architecture as tests

- **Requirement:** `config/architecture/dependencies.yaml` lists the allowed
  package edges: `cmd` to `adapters`, `app` and `domain`; `adapters` to `app`
  and `domain`; `app` to `domain`; `testkit` to `app` and `domain`; `domain`
  to nothing outside the standard library. A Go test enforces it.
- **Acceptance:** Given an import that crosses an edge, then the test fails.

### R-034 — Release

- **Requirement:** A tag builds Linux binaries (amd64, arm64) with sha256
  checksums and an SBOM, and a container image build passes a scan.
- **Acceptance:** Given the tag `v0.1.0`, then the release has the binaries,
  the checksums and the SBOM.

### R-043 — Start while Discord refuses

- **Requirement:** Three steps of the start call Discord: reading the
  application, opening the gateway and registering the commands. When one of
  them gets a 429, a 5xx or a network error, the bot does not exit: it waits
  and tries the same step again, with no limit of attempts. The waits of a
  step start at 1 minute and double up to 15 minutes. When `Retry-After` asks
  for longer, the bot waits that long. An invalid token and every other 4xx
  stop the start at once. A shutdown signal ends a wait at once. Each wait
  writes one log line with the step and the delay, never the token. During a
  wait the health check (R-017) reports Discord as down.
- **Acceptance:**
  - Given a 429, a 5xx or a network error on any of the three steps, then the
    process does not exit, waits and tries the step again.
  - Given a `Retry-After` longer than the backoff, then the bot waits at
    least that long.
  - Given repeated failures, then the waits double from 1 minute and never
    pass 15 minutes, unless `Retry-After` asks for more.
  - Given a 401, then the process exits non-zero at once.
  - Given a shutdown signal during a wait, then the bot stops without
    waiting.
  - Given each wait, then one log line says which step failed and how long
    the bot waits, without the token.
  - Given a wait, then `GET /health` answers 503 and names Discord.

## 5. Decisions as ADRs

- ADR-001: Go layout that enforces the hexagon.
- ADR-008: HTTP layer (standard library, chi, Gin or other).
- ADR-017: where the bot runs (Discloud, Platinum plan since 2026-12-21,
  deployed as a zip, with a gateway connection for now). It shapes the
  Dockerfile and the release.
- ADR-022: off-host backup destination (private Backblaze B2 bucket).

## 6. Contracts

- `contracts/openapi.yaml`: the health endpoint (R-017).

## 7. Open questions

None. Q5 (where the bot runs) is answered by ADR-017.
