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

## Security

Report vulnerabilities as described in `SECURITY.md`.

[board]: https://github.com/orgs/voidxpurple/projects/1

---

Copyright 2026 Vacant contributors
