# Labels

This is the reference for every label of the repository. The Project
filters by label name, so the names never change.

## Type

What kind of work the issue is.

- `type: task`: Small unit of work: one pull request, 4 hours or less.
- `type: spike`: Time-boxed research; the output is a written decision (ADR).
- `type: bug`: Something is broken compared to the spec.
- `type: feature`: New behavior proposed by the community (needs a spec
  first).
- `type: docs`: Documentation only.
- `type: chore`: Maintenance, tooling, CI, dependencies.

## Area

Which part of the system it touches.

- `area: governance`: Pipeline, hooks, guard, AST rules, repository rules.
- `area: domain`: Pure business rules: job, salary, policy.
- `area: app`: Use cases and ports.
- `area: discord`: Discord adapter, commands, forum posts.
- `area: sources`: Job sources, extractors, HTTP client.
- `area: storage`: Database, migrations, repository.
- `area: contracts`: Catalogs, policy data, schemas, message bundles.
- `area: infra`: Container, release, runtime setup.
- `area: docs`: README, guides, runbooks, ADRs.

## Priority

How soon it is needed.

- `priority: high`: Do now; it blocks other work.
- `priority: medium`: Needed for the current milestone.
- `priority: low`: Later; nice to have.

## Size

How big it is. There is no size above M: split first.

- `size: xs`: About 1 hour or less.
- `size: s`: About 2 hours.
- `size: m`: About 4 hours (the maximum for a task).

## Readiness (SDD)

SDD is Spec-Driven Development: the spec comes before the code.

- `sdd: ready`: Spec is complete; can start without asking questions.
- `sdd: needs-clarification`: Open questions remain; do not start yet.

## Who can take it

Who may work on an issue and what extra steps it needs.

- `needs decision`: A maintainer must decide before work starts.
- `maintainers only`: Needs signed protected-file commits or a maintainer
  decision.
- `touches: protected files`: Changes files only a signed maintainer commit
  may change.
- `good first issue`: Good for newcomers; small, clear and mentored.
- `help wanted`: Open to external contributors: comment to claim it.

## Sources

Work about one job source.

- `source: tabnews`: Work about the TabNews source.
- `source: github`: Work about the GitHub source.
- `source: gitlab`: Work about the GitLab source.
- `source: linkedin`: Work about the LinkedIn source (terms apply).
- `source: apinfo`: Work about the APInfo source.
- `source: other`: Other global sources and company career pages.

## Triage and defaults

Labels used while sorting incoming issues.

- `needs triage`: New issue; a maintainer has not reviewed it yet.
- `duplicate`: This issue already exists.
- `invalid`: This does not seem right.
- `question`: Further information is requested.
- `wontfix`: This will not be worked on.

## Contributing

GitHub shows `good first issue` and `help wanted` on the repository's
contribute page, so keep those two names exactly.
