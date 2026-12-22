# Contributing to Vacant

Vacant is a Discord bot that collects jobs, filters them with the community
policy, posts them in a forum channel with one fixed template, and answers
search commands. It is also a public reference for a governed Go repository,
so the rules below are strict on purpose and enforced by machine.

By taking part you agree to the [Code of Conduct](CODE_OF_CONDUCT.md).

For now, contributions come only from members of the Void community (see
"License of contributions" below).

## Two ways to help

1. **Take an issue.** Every planned task is an issue with a clear goal and
   checkable acceptance criteria.
2. **Propose something.** Use an issue form for a bug, an idea, a new job
   source or a new AST rule. A maintainer triages it.

## Find work

- Open the [Project board][board] and look at the **Ready** column.
  Ready means:
  the spec is complete (`sdd: ready`) and no blocker is open.
- Newcomers: filter by `good first issue`. Each one has hints and a mentor.
- External contributors: take only issues labeled `help wanted`.
- Issues labeled `maintainers only` or `touches: protected files` are for
  the team (see "Protected files" below).
- Pick by **Priority**, then by the lowest issue number.
- **Claim it by commenting.** A maintainer assigns it to you. Work on one
  issue at a time. If you stop, say so and we will free it.
- Read the `Dependencies` section. Do not start while a blocker is open.

If nothing in Ready fits you, tell a maintainer. A person with nothing to do
is a bug in the backlog, and we want to fix it.

## Internal and external contributors

- **Internal (team member):** you can push branches to this repository. Your
  pull request uses the "Internal" part of the template.
- **External (everyone else):** fork the repository, push a branch to your
  fork and open the pull request from it. Your pull request uses the
  "External" part of the template. Maintainers review it the same way.

Both follow the same rules. The differences are only where the branch lives,
who may take which issue, and who may touch protected files.

## Set up

The tool installer supports only Linux on x86_64.

1. Get the code. Internal contributors clone this repository. External
   contributors fork it on GitHub and clone their fork.
2. Install the requirements listed under "Development setup" in the
   [README](README.md#development-setup).
3. In the clone, run `make install` once, as the README says. It enables the
   git hooks and installs the pinned tools, checking every download against
   `tools.lock`.
4. The `pre-push` hook runs the pipeline on every push, and a failing step
   blocks the push. To run it without pushing, use
   `.devsecops/runner.sh pre-push`.

## Workflow

1. Read the whole issue and the feature spec under `specs/` that it cites.
2. Start a branch from the remote main, never from a stale copy:
   `git fetch origin`, then
   `git switch --no-track -c <issue>-<slug> origin/main`, for example
   `42-salary-parser`. In a fork, `origin` is your fork, so first update its
   `main` with **Sync fork** on the fork's GitHub page.
3. Write the tests of the Verification section first. Then write the least
   code that makes them pass.
4. Stay inside the issue. Do not touch what it lists under Out of scope.
5. If the issue is unclear or contradicts the spec, stop and ask in a
   comment. Do not guess.
6. Push once, at the end: `git push -u origin HEAD`. Open the pull request
   with the template and `Closes #<issue>`.
7. A maintainer reviews. Answer comments with new commits. Do not rebase,
   amend or force-push. If your branch is behind `main`, comment and a
   maintainer will update it.

## Commits

- Atomic: one logical change each.
- Format: `type(scope): description`, in English, at most 72 characters.
- The scope comes from `config/commit-scopes.txt`.
- Summary line only: no body and no trailers, not even `Co-Authored-By`.
  Credit other people in the pull request description.

Example: `feat(domain): add salary type`

## The quality bar

- Spec first. A change in behavior starts in the feature spec under
  `specs/`, approved by a maintainer.
- Statement coverage is at least 80% for the module and for every package.
- No lint suppression, skipped tests, coverage exclusions or relaxed
  configuration. Fix the cause.
- Tests never use the network or the real clock.
- Repository content is English. Accents live only in the locale bundles.
- A new dependency needs an entry in `docs/DEPENDENCIES.md` with what it
  solves, why the standard library is not enough, and what it costs to
  maintain. "Use no library" is often the right answer.
- No secrets or personal data anywhere.
- No comments in Go code, tests included. Rename or extract until the code
  says it. Only a `//go:` directive, an `Example` output block and a
  one-line `// why:` comment of at most 100 characters are allowed
  (`no-comments`, R-028). Open an issue instead of a TODO.
- Layering rules are tests and AST rules (`docs/AST-RULES.md`). If you see
  the same review comment twice, open a "New AST rule" issue.
- A pull request that adds or changes a migration under
  `internal/adapters/storage/migrations/` also updates
  `docs/DATA-MODEL.md` in the same pull request: the attributes, the keys,
  the functional dependencies with their rules, the normal forms and the
  list of rules that the database enforces, for every table that the
  migration touches. A change to a migration with no change to the
  document does not merge.

## New AST rules

Layering and quality rules are ast-grep rules under `config/ast-grep/rules/`,
and `docs/AST-RULES.md` lists each one with its reason. To propose a rule:

1. Open a "New AST rule" issue. Name the review comment that came up twice
   or the requirement it enforces, and give one failing and one passing
   example.
2. A maintainer triages it and marks it `sdd: ready`.
3. The pull request adds three files: the rule `<id>.yml`, its test
   `<id>-test.yml` with at least one `valid` and one `invalid` example, and
   an entry in `docs/AST-RULES.md` with the id and the reason.

The `ast-rules-catalog` step fails when a rule file has no entry in the
catalog, or an entry has no rule file. The `ast-grep` step fails when a rule
has no failing example. The rule files, the test files and the step are
protected paths, so a maintainer commits them signed.

## Protected files

Some files define the rules, so an unreviewed change could weaken them. They
change only in a commit signed by a maintainer listed in `allowed_signers`.
The list is in `specs/001-governance/spec.md` (R-023): `AGENTS.md`,
`CLAUDE.md`, every `specs/*/spec.md`, `.claude/`, `.opencode/`, `.agents/`,
`.devsecops/`, `hooks/`, `config/`, `.github/`, `allowed_signers`,
`CONTRIBUTING.md`, `SECURITY.md`, `LICENSE`, `.golangci.yml`, and the two
policy files
`catalogs.yaml` and `language-policy.yaml` in
`specs/003-job-model/contracts/`.

If your task needs one of them:

1. Write the change in your working tree. Do **not** commit it.
2. Finish the rest of the issue and open the pull request.
3. Put the exact diff and the reason in the pull request or the issue. An
   agent shows them only in the session with you.
4. A maintainer commits it, signed, and credits you.

The `guard` step fails any unsigned commit that touches these files. The
`post-commit` hook runs it right after each commit, so a mistake shows up
at once.

## When a hook or a check fails

Read the message, fix the cause and go on. Do not wait for permission and do
not bypass the check. If a commit of yours is local, not yet pushed and not
signed by a maintainer, you may drop it with `git reset` (never `--hard`)
and commit again correctly, or add a new commit that fixes it. Never rewrite
a commit that is pushed or signed by someone else. Stop and ask only if the
fix would break a rule or leave the issue scope.

## Using AI agents

You may use an agent such as Claude Code, OpenCode or the Antigravity CLI.
The agent reads `AGENTS.md` and follows the same rules, and so do you: you
are responsible for every line you submit. An agent never commits protected
files and never disables a hook. It fixes failing hooks and checks by itself
and keeps going.

An agent posts no comments or reviews on issues or pull requests. Where this
guide says to comment or ask, the agent does it in the session with you, and
you post it if needed.

## Security

Do not open a public issue for a vulnerability. Follow `SECURITY.md`.

## License of contributions

Vacant is licensed under the Apache License, Version 2.0 (Apache-2.0).
Contributions are licensed under the same terms. By submitting a change
for inclusion, you license it under Apache-2.0 and confirm that you wrote
it or have the right to submit it under those terms. No separate CLA and
no sign-off trailer are required. For now, contributions come only from
members of the Void community; maintainers close pull requests from
others with a short note. See `LICENSE` and ADR-002.

## Questions

Open an issue with the `question` label, or comment on the issue you are
working on.

[board]: https://github.com/orgs/voidxpurple/projects/1
