# Vacant

Vacant is a Discord bot for the Void community. It collects job postings from
public sources, keeps the ones that match the community policy, publishes each
one as a post in a forum channel with one fixed template, and lets members
search them and get matches by direct message.

The repository is governed by specs and enforced by machine: a behavior change
starts in a spec under `specs/`, tests come before code, git hooks and CI run
the same pipeline, and the files that define the rules change only in commits
signed by a maintainer. See [Governance](#governance).

## What it does

- Collects jobs on a schedule from the `backend-br/vagas` and
  `DevOps-Brasil/Vagas` repositories on GitHub, Jobicy, Himalayas and We Work
  Remotely, obeying robots.txt and rate limits. A Lever source exists and is
  switched off.
- Rejects incomplete jobs, remote jobs that are not open to Brazil and jobs
  whose programming languages the community policy bans. A salary is optional.
- Publishes each new job once, and marks the post of a job that is gone.
- Answers `/jobs search` with filters such as area, level, country and salary.
- Sends direct messages for the filters a member saves with `/notify`.
- Speaks English (`en`) or Brazilian Portuguese (`pt-BR`).

A maintainer turns a source on or off with its `Enabled` flag in
`approvedSources` in `cmd/vacant/collect.go`
([ADR-007](docs/adr/0007-source-policy.md), section 8).

## Quick start

You need Git, Bash, `make`, Go 1.27.5 (the version in `go.mod`) and the token
of a Discord application. The
[Discord setup runbook](docs/runbooks/discord-setup.md) shows how to create the
application and invite the bot to a server.

1. Clone the repository and start the bot:

   ```sh
   git clone https://github.com/voidxpurple/vacant.git
   cd vacant
   make run
   ```

   `make run` asks for `DISCORD_TOKEN` without echo when it is not set in your
   environment. `Ctrl+C` stops the bot.

2. In your server, an administrator runs `/vacant setup`. It chooses the forum
   channel and the language.

3. Restart the bot. Collection starts when the bot starts and finds the setup.

To run the bot in a container instead, install Docker with Compose and use
`make docker-run`. It builds the image and runs the bot in the foreground.
`make docker-logs` follows the logs and `make docker-down` stops the container
and keeps the data volume. Set `COMPOSE` to use another engine, for example
`make docker-run COMPOSE=podman-compose`.

## Architecture

Vacant is one Go module with a hexagonal layout
([ADR-001](docs/adr/0001-go-layout.md)):

| Path | Holds |
| --- | --- |
| `cmd/vacant` | The composition root, the only `main` package |
| `internal/adapters` | Discord, sources, storage, scheduler, config, HTTP |
| `internal/app` | Use cases and the ports they need |
| `internal/domain` | Job, salary, catalogs, language policy, fingerprint |
| `internal/testkit` | Fakes and fixtures, imported by tests only |

Dependencies point one way: `cmd` to `adapters`, `app` and `domain`;
`adapters` to `app` and `domain`; `app` to `domain`; and `domain` to the
standard library only. A test enforces the table in
`config/architecture/dependencies.yaml`. Jobs are stored in SQLite, and the
data model is in [docs/DATA-MODEL.md](docs/DATA-MODEL.md).

## Specs

Each feature has its own spec. The [spec index](specs/README.md) explains how
they work.

- [001: Governance and engineering rules](specs/001-governance/spec.md)
- [002: Foundations](specs/002-foundations/spec.md)
- [003: Job model and language policy](specs/003-job-model/spec.md)
- [004: Publish jobs](specs/004-publish-jobs/spec.md)
- [005: Collect jobs](specs/005-collect-jobs/spec.md)
- [006: Search jobs](specs/006-search-jobs/spec.md)

## Decision records

See [how ADRs work](docs/adr/README.md). Number 016 is planned for a later
milestone and has no record yet.

- [ADR-001: Go layout](docs/adr/0001-go-layout.md)
- [ADR-002: License and contribution terms](docs/adr/0002-license.md)
- [ADR-003: Pipeline tools](docs/adr/0003-pipeline-tools.md)
- [ADR-004: Discord library](docs/adr/0004-discord-library.md)
- [ADR-005: Forum tags and post limits](docs/adr/0005-forum-tags.md)
- [ADR-006: Storage engine](docs/adr/0006-storage.md)
- [ADR-007: Source policy](docs/adr/0007-source-policy.md)
- [ADR-008: HTTP layer](docs/adr/0008-http-layer.md)
- [ADR-009: TabNews as a source](docs/adr/0009-source-tabnews.md)
- [ADR-010: GitHub as a source](docs/adr/0010-source-github.md)
- [ADR-011: GitLab as a source](docs/adr/0011-source-gitlab.md)
- [ADR-012: LinkedIn as a source](docs/adr/0012-source-linkedin.md)
- [ADR-013: APInfo as a source](docs/adr/0013-source-apinfo.md)
- [ADR-014: Other job sources](docs/adr/0014-other-sources.md)
- [ADR-015: Scheduler](docs/adr/0015-scheduler.md)
- [ADR-017: Where the bot runs](docs/adr/0017-hosting.md)
- [ADR-018: National job platforms](docs/adr/0018-source-ats-national.md)
- [ADR-019: International ATS](docs/adr/0019-source-ats-international.md)
- [ADR-020: Job aggregators](docs/adr/0020-source-aggregators.md)

## Governance

Vacant is also a public reference for a governed Go repository, with code
written mostly by agents. The full rules are in the
[governance spec](specs/001-governance/spec.md), and [AGENTS.md](AGENTS.md)
states them for agents and people alike.

- **Spec first.** A maintainer approves a behavior change in the spec before
  code follows.
- **Tests first.** Tests never use the network or the real clock, and every
  package keeps at least 80% statement coverage.
- **No suppression.** No lint suppressions, skipped tests or relaxed settings.
  Layering and quality rules are [AST rules](docs/AST-RULES.md).
- **Protected files.** Specs, hooks, pipeline and policy files change only in
  commits signed by a key in `allowed_signers`.
- **One issue, one pull request.** Commits are atomic Conventional Commits,
  and history is never rewritten.

## Contribute

Start with [CONTRIBUTING.md](CONTRIBUTING.md). For now, contributions come from
members of the Void community. Pick an issue from the Ready column of the
[Project board][board]; `good first issue` marks the ones for newcomers.

## Development setup

These steps require Go 1.27.5, Git 2.9 or later, Bash and `make`. The tool
installer also needs `curl`, `awk`, `tar`, `unzip` and `sha256sum`. It builds
`govulncheck` with Go and downloads the other pinned tools for Linux on x86_64.

1. Set up the clone once:

   ```sh
   make install
   ```

   It enables the hooks with `git config core.hooksPath hooks`, then installs
   the pinned tools in `$HOME/.local/bin`. Set `TOOLS_BIN` to use another
   directory. The installer checks each downloaded archive and tool binary
   against `.devsecops/tools.lock` before installing it.

2. If `make install` prints a line that adds the tools directory to your PATH,
   add that line to your shell profile. The hooks find the tools with
   `command -v`. Check that the hooks are active with
   `git config --get core.hooksPath`; it should print `hooks`. The
   `commit-msg` hook checks commit scopes against `config/commit-scopes.txt`.

3. The `pre-push` hook runs the full pipeline on every push. To run the
   pipeline without pushing, use:

   ```sh
   .devsecops/runner.sh pre-push
   ```

## Security

Report vulnerabilities as described in [SECURITY.md](SECURITY.md).

## License

Apache License 2.0. See [LICENSE](LICENSE).

[board]: https://github.com/orgs/voidxpurple/projects/1

---

Copyright 2026 Vacant contributors
