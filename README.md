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

## Contribute

Read `CONTRIBUTING.md`. Pick an issue from the Ready column of the
[Project board][board]; issues labeled `good first issue` are made for
newcomers.

## Development setup

These steps require Go 1.27.5 (the version in `go.mod`), Git 2.9 or later,
and Bash. The tool installer also needs `curl`, `awk`, `tar`,
`unzip`, and either `sha256sum` or `shasum`. It builds `govulncheck` with
Go and downloads the other pinned tools for Linux or macOS.

1. Enable the hooks once in each clone:

   ```sh
   git config core.hooksPath hooks
   ```

   Check that the setting is active with
   `git config --get core.hooksPath`; it should print `hooks`. The
   `commit-msg` hook checks commit scopes against
   `config/commit-scopes.txt`.

2. Install the pinned tools in a directory on your PATH:

   ```sh
   TOOLS_BIN="$HOME/.local/bin" .devsecops/install-tools.sh
   export PATH="$HOME/.local/bin:$PATH"
   ```

   The installer checks each downloaded archive and tool binary against
   `.devsecops/tools.lock` before installing it. `TOOLS_BIN` selects the
   install directory; without it, the tools go into a temporary directory.

3. The `pre-push` hook runs the full pipeline on every push. To run the
   pipeline without pushing, use:

   ```sh
   .devsecops/runner.sh pre-push
   ```

## Security

Report vulnerabilities as described in `SECURITY.md`.

[board]: https://github.com/orgs/voidxpurple/projects/1

---

Copyright 2026 Vacant contributors
