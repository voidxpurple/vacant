# How work is organized

Vacant keeps all its work in one repository and one GitHub Project:
<https://github.com/orgs/voidxpurple/projects/1>. There are
no parent issues and no sub-issues: **every issue is standalone** and ends in
one pull request.

## Epics, stories and issues

- **Epic = Milestone.** Each milestone (M0 to M6) holds a goal, a scope and a
  "done when" in its description. Milestones are listed in
  `specs/README.md`.
- **Story = the `Story` field** of the Project (ST-01 to ST-10). It groups
  issues that deliver one observable result. Filter or group by it.
- **Issue = one unit of work**, four hours or less, with acceptance criteria
  written as Given, When, Then.

## Project fields

- **Status:** Backlog, Ready, In progress, In review, Done.
- **Priority:** High, Medium, Low (from the `priority:` label).
- **Size:** XS (about 1 hour), S (about 2 hours), M (about 4 hours).
- **Story:** ST-01 to ST-10.

## What "Ready" means

An issue is **Ready** when both are true:

- it has the label `sdd: ready` (its spec slice is complete, with no open
  question);
- every issue it is blocked by is closed (GitHub shows "Blocked" on the
  issue, from the `Dependencies` section).

Ready does not depend on the milestone. Anything that can start now is
Ready, so nobody waits.

## How to pick the next issue

1. Open the Ready column.
2. Take the highest Priority that you may do (see the labels below).
3. Break ties with the lowest issue number.
4. Comment to claim it. One issue at a time.

## Who can take what

- `good first issue` and `help wanted`: open to everyone, including newcomers
  and external contributors.
- `touches: protected files`: team members prepare a proposal; a maintainer
  commits it signed. Not for external contributors.
- `maintainers only`: needs a maintainer decision or an admin action.
- `needs decision`: a maintainer must answer a question first.

## Keeping everyone busy

The backlog is built as a graph, not a queue:

- Research spikes (ADRs) and documentation have no code dependencies and can
  start on day one, in parallel.
- Ports and fakes come early, so adapters can be built and tested without the
  real thing: a source adapter needs only its ADR, the shared HTTP client and
  fixtures.
- After the foundations, the lanes are independent: domain rules, extractors,
  Discord adapter, sources, storage, search, release.
- Governance work (pipeline steps, AST rule batches) runs in parallel with
  features, once the CI exists.

If you finish and nothing in Ready fits you, tell a maintainer. We will split
or re-order issues.

## Labels

See `docs/LABELS.md`.
