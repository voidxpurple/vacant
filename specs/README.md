# Feature specs

Vacant has no single product spec. Each feature has its own folder, so the
work can be read, reviewed and split before anyone writes code (SDD,
Spec-Driven Development).

## Layout

```text
specs/
  README.md                 this index
  _template/                copy it to start a feature
  001-governance/
    spec.md                 what and why, requirements, acceptance criteria
    tasks.md                the issues of the feature, in dependency order
    contracts/              interfaces that belong to this feature
  002-foundations/
  ...
```

- Number folders `001`, `002` and so on, in the order they are created,
  followed by a short lowercase name.
- Requirement ids (`R-001`, `R-002`) are global. A new requirement takes the
  next free number, in whichever feature it belongs to.
- `spec.md` is a protected file: a maintainer approves it, in a signed
  commit, before its issues are marked `sdd: ready` (ER-001).
- `tasks.md` lists the feature's issues. The issues are the source of truth
  and GitHub holds their status.
- `contracts/` holds the interfaces of that feature: schemas, catalogs,
  message bundles, API definitions. Paths in a spec that start with
  `contracts/` are relative to the feature folder.

## Index

- `001-governance`: engineering rules, pipeline, hooks, guard, agent roles,
  coverage, AST rules, supply chain, community files, repository settings.
  Requirements R-019 to R-026, R-028 to R-033 and R-036. Milestone M0.
- `002-foundations`: hexagonal layout, configuration, health check, tested
  dependency table, release. Requirements R-016, R-017, R-027 and R-034.
  Milestones M1 and M5.
- `003-job-model`: what a job is, salary, country and language, language
  policy, deduplication. Requirements R-001 to R-006 and R-009. Milestone M1,
  and the extractors of M3.
- `004-publish-jobs`: the post template, forum tags, command permissions and
  message bundles. Requirements R-007, R-008, R-015 and R-018. Milestone M2.
- `005-collect-jobs`: sources, the collection pipeline, source etiquette,
  storage and the scheduler. Requirements R-010 to R-013 and R-035.
  Milestone M3.
- `006-search-jobs`: the search command. Requirement R-014. Milestone M4.

## Milestones and stories

Milestones are the epics and stories are a Project field (`Story`). Each
issue is standalone: there are no parent issues and no sub-issues.

- **M0 Governance and community.** The repository enforces its rules and
  welcomes contributors before feature code.
  - ST-01: rules are enforced by machine (pipeline, hooks, guard, AST rules).
  - ST-02: a newcomer can find, understand and start an issue.
- **M1 Foundations.** A clean hexagonal base with tested domain rules.
  - ST-03: the domain, ports, fakes and wiring exist and are tested.
- **M2 Publish to Discord.** A job renders and posts to the forum.
  - ST-04: every post follows one template with the right tags.
- **M3 Collect jobs.** Sources feed the pipeline under the policy.
  - ST-05: jobs arrive from the chosen sources.
  - ST-06: only wanted jobs pass the policy.
  - ST-07: jobs are stored, deduplicated and collected on a schedule.
- **M4 Search command.**
  - ST-08: a member finds jobs with one command.
- **M5 Release v0.1.0.**
  - ST-09: the bot is observable, documented and releasable.
- **M6 Later.**
  - ST-10: ideas after v1 (career pages, expiry, English locale, hosting).

## What a developer does with an issue

The specs are written before the issues, and each issue is one slice of a
spec. Nobody creates a spec folder to pick up an issue.

1. Take an issue from the Ready column. Its "Spec reference" section names
   the `spec.md` and the requirement ids it implements.
2. Read those requirements and the issue's acceptance criteria. Turn each
   criterion into a test first (ER-004), then write the least code that
   passes.
3. The contract files the issue touches are in the `contracts/` folder of
   that feature.
4. Open the pull request with `Closes #<issue>`. The issue is done; the
   spec does not change.
5. If the issue needs behavior that no requirement states, stop: the spec
   comes first. A maintainer approves a spec change in a signed commit, then
   the work goes on.

A new feature, or a community idea that no spec covers, starts a new folder
from `_template/`. That is a spec task of its own and it ends with an
approved `spec.md` and the issues derived from it.

ADRs are not here: they live in `docs/adr/` (see its README).

## Rules

- A spec never contradicts `AGENTS.md`. If it must, a maintainer changes
  `AGENTS.md` first.
- Write in English, with lines of at most 80 columns.
- Open questions stay marked `[NEEDS CLARIFICATION]` until answered. An issue
  with an open question is not ready.
