# AGENTS.md

Instructions for AI coding agents in Vacant, a Discord bot written in Go.
They apply to Claude Code, OpenCode, the Antigravity CLI and people alike.
`CLAUDE.md` only imports this file.

`specs/001-governance/spec.md` holds the engineering rules (ER-001 to
ER-012) and the requirements cited below. `AGENTS.md` is the source for
agents. A spec never contradicts this file: if it must, a maintainer
changes `AGENTS.md` first.

## Taking an issue

Take only an issue that meets all of these conditions:

- It is labeled `sdd: ready`.
- It is assigned to you.
- It has no open blocker in its Dependencies section.

Work on one issue at a time. Do not start another issue, and do not touch
anything under Out of scope.

1. Read the whole issue and the feature spec under `specs/` that it
   cites.

2. Fetch the remote main and branch from it, never from a stale local
   copy:

   ```bash
   git fetch origin
   git switch --no-track -c <issue>-<slug> origin/main
   ```

   The `--no-track` keeps a plain `git push` from targeting `main`.

3. Write the tests of the Verification section first (ER-004), then the
   least code that makes them pass.

4. If the issue is ambiguous, contradicts a spec, or needs behavior that
   no spec states, stop and ask in the session. Do not guess.

5. When the work is done, push the branch and open the pull request (see
   Git flow).

## Reporting (R-024)

- Write nothing to GitHub except commits, pushes and the body of a pull
  request you were asked to open.
- Never post a comment or a review on an issue or a pull request, by any
  command or API call. Report, ask and show proposed diffs to the
  maintainer in the session.
- A protected change stays uncommitted in the working tree; list the
  paths and show its diff in the session, and say nothing about it in
  the pull request (ER-007).

## Feature specs (R-036)

- There is no single product spec. Each feature has a folder
  `specs/NNN-name/` with `spec.md` (what and why, acceptance criteria),
  `tasks.md` (its issues in dependency order) and `contracts/` (its
  interfaces).
- `specs/_template/` is the starting point and `specs/README.md` is the
  index. Requirement ids (`R-001`, `R-002`) are global.
- Every `spec.md` is protected (R-023). A behavior change starts in the
  spec, and a maintainer approves it in a signed commit before code
  follows (ER-001).

## Editing files (R-024)

- Change any file, protected or not, only through the edit tools of your
  own tool.
- Never write a file with a script, a heredoc, a redirection (`>`, `>>`),
  an in-place flag (`sed -i`, `perl -i`) or `tee`.
- The configs deny the inline interpreters, the in-place flags and `tee`.
  Heredocs and redirections cannot be denied by pattern, so this rule
  covers them.
- Formatters and generators of the pipeline and of the language toolchain
  (for example `gofmt -w` and `go mod tidy`) are allowed, because
  rewriting files is their documented function. Run them; do not
  reproduce their effect by hand. Writing a file with a command you wrote
  yourself stays forbidden.

## Git flow

- Never commit on `main` and never push to `main`.
- Commits are atomic: one logical change each.
- Format: `type(scope): description`, in English, at most 72 characters.
  The scope comes from `config/commit-scopes.txt`.
- Summary line only: no body and no trailers, not even `Co-Authored-By`
  or `Claude-Session`. Credit people in the pull request.
- Never rebase, amend, force push or create merge commits: the project
  forbids history rewrites.
- Never use `--no-verify` or `-n` on `git commit` or `git push`, never
  change `core.hooksPath`, and never change anything under `hooks/`.
- A branch that is only behind `main` is fine. If it conflicts with
  `main`, stop and say so. Do not rebase it and do not merge `main` into
  it.
- Push the branch when the work is done: `git push -u origin HEAD`. Open
  the pull request with `.github/PULL_REQUEST_TEMPLATE.md`, the
  "Internal" part when the branch is in this repository, and a body that
  ends with `Closes #<issue>`.
- After review comments, add new commits and push them. Never force
  push.

Example: `feat(domain): add salary type`

## When a hook or a step fails (ER-012)

- Read the message, fix the cause and continue without waiting.
- Never bypass a check: no suppression, no `--no-verify`, no changed
  hook path, no disabled step.
- Stop and report only when the fix would break a rule or leave the
  issue scope.
- If the failing commit is yours, still local and not signed by a
  maintainer, you may drop it with `git reset` (never `--hard`) and
  commit again correctly, or add a new commit that fixes it.
- Never drop or rewrite a commit that is pushed or that is signed by a
  maintainer. Dropping your own local commit with `git reset` is the only
  history change allowed.

## Protected files (R-023, ER-007)

A protected file changes only in a commit signed by a key listed in
`allowed_signers`. `CODEOWNERS` also requires a maintainer review. The
protected paths are:

- `AGENTS.md` and `CLAUDE.md`, at any depth
- `specs/*/spec.md`
- `.claude/`, `.opencode/` and `.agents/`, at any depth
- `.devsecops/`
- `hooks/`
- `config/`
- `.github/`
- `allowed_signers`
- `CONTRIBUTING.md`, `SECURITY.md` and `LICENSE`
- `.golangci.yml`
- `specs/003-job-model/contracts/catalogs.yaml`
- `specs/003-job-model/contracts/language-policy.yaml`

Rules:

- Ask before editing any protected path, so a person approves each edit.
  An approval does not replace the signed commit that the guard
  requires.
- Proposal and stop: when the issue truly needs a protected change,
  write it in the working tree and do not stage or commit it. Finish the
  rest of the issue and open the pull request without mentioning the
  protected change in its body. List each path and show its exact diff
  in the session; a maintainer reviews it and commits it signed.
- If every change of the issue is protected, there is nothing to push.
  Do not create empty commits and do not open a pull request. Report each
  path and the exact change in your final message. A maintainer commits
  it signed and opens the pull request with `Closes #<issue>`.
- Never work around the list: do not copy a protected file to another
  path, weaken a rule, or change the guard.

## Architecture

Hexagonal, in one Go module at the repository root, decided in ADR-001 and
`specs/002-foundations/spec.md`:

- `cmd/vacant`: the composition root. It is the only `main` package.
- `internal/adapters`: Discord, sources, storage, scheduler,
  configuration, logging and the HTTP server.
- `internal/app`: the use cases and the ports they need.
- `internal/domain`: job, salary, catalogs, language policy and
  fingerprint. Standard library only; no I/O, clock, randomness,
  environment or file system.
- `internal/testkit`: fakes and fixtures, imported by tests only.

Dependencies point one way: `cmd` to `adapters`, `app` and `domain`;
`adapters` to `app` and `domain`; `app` to `domain`; `testkit` to `app`
and `domain`; `domain` to nothing outside the standard library.
`config/architecture/dependencies.yaml` holds the allowed edges
(protected), and a Go test enforces them (R-027). Production packages
never import `testkit`.

The repository also holds `docs/` (ADRs, reviews, runbooks), `infra/`,
`specs/` and the pipeline files at the root (`.devsecops/`, `hooks/`,
`config/`, `.github/`).

### Design rules

- Names in code follow the terms of `specs/003-job-model/spec.md`.
  No synonyms.
- Domain types validate in their constructors: an invalid job, salary or
  language policy cannot be built.
- Ports are small interfaces declared in `internal/app`. No interface
  without a port or a second implementation.
- No package-level mutable state and no `init` with side effects. Time
  and randomness enter through ports.
- Wrap errors with `%w` and add context. No `panic` under `internal/`.
- Write no comments in Go code, tests included: rename or extract instead.
  Only a `//go:` directive, an `Example` output block and a one-line
  `// why:` comment (at most 100 characters) that records a constraint the
  code cannot show are allowed. Open an issue instead of a TODO (R-028).
- Functions that do I/O take `context.Context` as the first parameter.
- No abstraction for a caller that does not exist yet.

## Engineering rules

- **ER-001 Spec first.** A behavior change starts in the feature spec
  under `specs/`, approved by a maintainer, before code follows.
- **ER-002 English only.** All repository content is English. Accented
  text lives only in the locale bundles (R-018).
- **ER-003 Dependencies need a reason.** A new direct Go module or tool
  needs an entry in `docs/DEPENDENCIES.md`: what it solves, why the standard
  library is not enough, and its maintenance cost.
- **ER-004 Tests first.** Acceptance criteria become tests before the
  code. Tests never use the network or the real clock.
- **ER-005 No suppression.** No lint suppression, skipped tests,
  coverage exclusions or relaxed configuration. Fix the cause. One
  exception: the revive rules `exported` and `package-comments` are off
  because the rule `no-comments` (R-028) bans the comments they demand.
  Every other linter and revive rule stays at its default.
- **ER-006 Commits.** Atomic Conventional Commits in English: summary
  line only, at most 72 characters, no body and no trailers.
- **ER-007 Protected files.** They change only in a commit signed by a
  maintainer. Everyone else writes a proposal and finishes the rest.
- **ER-008 One issue, one pull request.** Stay inside the issue scope.
- **ER-009 No secrets.** No secrets or personal data in commits, logs,
  fixtures or test data.
- **ER-010 Architecture is tested.** Layer rules are a dependency table
  plus AST rules. A review comment that repeats becomes a rule.
- **ER-011 Respect sources.** Collection obeys robots.txt, the terms of
  the source, a rate limit and an identifying User-Agent (R-011).
- **ER-012 Fix, then go on.** Fix a failing hook or step yourself and
  continue. Stop only when the fix would break a rule or the issue
  scope.

## Quality rules

- Tests first. No test uses the network or the real clock (R-020).
  Tests use fixtures and local test servers.
- Statement coverage is at least 80% for the module and for every
  package, with no exclusion annotations or build-tag tricks (R-025).
- A test step that finds no tests fails; it is never skipped (R-026).
- No lint suppression of any kind. Warnings are errors.
- Every shell script, run directly or sourced, declares `set -u`; bash
  scripts should also set `pipefail`. `set -e` is not required (R-028).
- All Markdown passes the default markdownlint rules with lines of at
  most 80 columns and no suppression (R-031).
- Every direct module in `go.mod` and every tool in `.devsecops/tools.lock`
  has an entry in `docs/DEPENDENCIES.md` (ER-003, R-030).
- No secrets or personal data anywhere.
- While the pipeline does not exist yet, run the commands in the
  issue's Verification section. Afterwards, the `pre-push` hook runs the
  pipeline on every push, and a failing step blocks the push. Run
  `.devsecops/runner.sh pre-push` by hand only to check a change that is
  not committed yet (for example a protected file left for the maintainer),
  and say which mode you ran.

## Sources

Accessed 2026-12-01.

- Claude Code memory files and `@path` imports:
  <https://docs.claude.com/en/docs/claude-code/memory>
- OpenCode instructions and `AGENTS.md`:
  <https://opencode.ai/docs/rules/>
- Antigravity CLI rules and `AGENTS.md`:
  <https://antigravity.google/docs/rules>
- Git `reset` modes, including `--hard`:
  <https://git-scm.com/docs/git-reset>
- Git `switch` and `--no-track`:
  <https://git-scm.com/docs/git-switch>
- Conventional Commits 1.0.0:
  <https://www.conventionalcommits.org/en/v1.0.0/>
