# Vacant

Vacant is a Discord bot for the Void community. It collects jobs from public
sources, keeps only the ones that match the community policy, publishes each
one in a forum channel with one fixed template, and answers a search command.

The first screen of this file is a placeholder written before any code
exists. The README issue of milestone M5 replaces it.

## What it will do

- Collect jobs from public sources, politely and within their terms.
- Keep only jobs that show salary, currency, country and posting language.
- Apply the language policy of the community.
- Publish each job as a forum post with the same template and a small set of
  tags.
- Let members search jobs with a command instead of scrolling the forum.

## Not in scope for v1

- Hosting and deployment (a container image is delivered).
- Collecting from company career pages (planned after v1).
- Moderation features, user accounts, payments, a web interface.
- Scraping that a site forbids in its terms or robots.txt, and storing
  personal data of candidates (never).

## A reference project

Vacant is also a public reference for a governed Go repository: rules
enforced by machine, protected files that change only in signed commits, many
AST rules, and code written mostly by agents.

## Where things are

- `specs/`: one folder per feature (spec, tasks, contracts). Start at
  `specs/README.md`.
- `AGENTS.md`: the rules for agents and people alike (written in milestone
  M0).
- `docs/`: ADRs, reviews, runbooks, the label guide and the project board
  guide.

Approved job sources and their switches live in `approvedSources` in
`cmd/vacant/collect.go`. A maintainer turns a source on or off by setting its
`Enabled` flag to `true` or `false` and committing the change (ADR-007,
section 8).

## Contribute

Read `CONTRIBUTING.md`. Pick an issue from the Ready column of the
[Project board][board]; issues labeled `good first issue` are made for
newcomers.

## Development setup

These steps require Go 1.27.5 (the version in `go.mod`), Git 2.9 or later,
and Bash. The tool installer also needs `curl`, `awk`, `tar`,
`unzip`, and `sha256sum`. It builds `govulncheck` with Go and downloads
the other pinned tools for Linux on x86_64.

1. Set up the clone once:

   ```sh
   make install
   ```

   It enables the hooks with `git config core.hooksPath hooks`, then
   installs the pinned tools in `$HOME/.local/bin`. Set `TOOLS_BIN` to
   use another directory. The installer checks each downloaded archive
   and tool binary against `.devsecops/tools.lock` before installing it.

2. If `make install` prints a line that adds the tools directory to your
   PATH, add that line to your shell profile. The hooks find the tools
   with `command -v`. Check that the hooks are active with
   `git config --get core.hooksPath`; it should print `hooks`. The
   `commit-msg` hook checks commit scopes against
   `config/commit-scopes.txt`.

3. The `pre-push` hook runs the full pipeline on every push. To run the
   pipeline without pushing, use:

   ```sh
   .devsecops/runner.sh pre-push
   ```

## Run the bot

There are two ways to run the bot. Both ask for `DISCORD_TOKEN` without
echo when it is not set in your environment, and both stop on `Ctrl+C`.
The setup of the Discord application is in
`docs/runbooks/discord-setup.md`.

- `make run` starts the bot with `go run`. It needs Go.
- `make docker-run` builds the image and starts the bot in a container,
  in the foreground and without a restart. It needs Docker with Compose.
  `make docker-logs` follows the logs and `make docker-down` stops the
  container and keeps the data volume. Set `COMPOSE` to use another
  engine, for example `make docker-run COMPOSE=podman-compose`.

## Security

Report vulnerabilities as described in `SECURITY.md`.

[board]: https://github.com/orgs/voidxpurple/projects/1

---

Copyright 2026 Vacant contributors
