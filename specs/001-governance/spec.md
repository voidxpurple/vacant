# 001: Governance and engineering rules

> Status: v0 (approved by the maintainers) | Date: 2026-11-30
> Protected file: changes only in a commit signed by a maintainer.
> Paths that start with `contracts/` are relative to this folder.

## 1. Why

The repository enforces its rules by machine, so quality does not depend on
anyone's memory or good will, and agents can write most of the code safely.
It rests on a pipeline, git hooks, signed protected files and AST rules.
Milestone: M0.

## 2. Engineering rules

Issues cite these rules by id. They also live in `AGENTS.md`.

- **ER-001 Spec first.** Behavior changes start in the feature spec under
  `specs/`, approved by a maintainer. Code follows the spec, never the
  other way around.
- **ER-002 English only.** All repository content is English. Accented text
  lives only in locale bundles (R-018).
- **ER-003 Dependencies need a reason.** A new direct Go module or tool is
  added only with an entry in `docs/DEPENDENCIES.md`: what it solves, why the
  standard library is not enough, and the cost to maintain it.
- **ER-004 Tests first.** Acceptance criteria become tests before the code.
  Tests never use the network or the real clock.
- **ER-005 No suppression.** No lint suppression, skipped tests, coverage
  exclusions or relaxed configuration. A violation is fixed by a real change.
  One exception: the revive rules `exported` and `package-comments` are off
  because the rule `no-comments` (R-028) bans the comments they demand. Every
  other linter and revive rule stays at its default.
- **ER-006 Commits.** Atomic Conventional Commits in English: summary line
  only, at most 72 characters, no body, no trailers. The scope comes from
  `config/commit-scopes.txt`.
- **ER-007 Protected files.** They change only in a commit signed by a key
  listed in `allowed_signers`. Everyone else writes a proposal and finishes
  the rest of the work.
- **ER-008 One issue, one pull request.** Stay inside the issue scope. Do
  not start another issue in the same branch.
- **ER-009 No secrets.** No secrets or personal data in commits, logs,
  fixtures or test data.
- **ER-010 Architecture is tested.** Layer rules are a dependency table plus
  AST rules, enforced by the pipeline. A review comment that repeats becomes
  a rule.
- **ER-011 Respect sources.** Collection obeys robots.txt, the terms of the
  source, a rate limit and an identifying User-Agent (R-011).
- **ER-012 Fix, then go on.** When a hook or a pipeline step fails, read the
  message, fix the cause and continue without waiting. Stop and report only
  when the fix would go against these rules or against the issue scope.

## 3. Requirements

### R-019 — Determinism

- **Requirement:** Time comes from an injected clock. The domain and
  application layers never read the system clock, random numbers, the
  environment or the file system. The same input gives the same output.
- **Acceptance:** Given the same fixtures twice, then the rendered posts are
  byte-identical. AST rules reject the forbidden calls in those layers.

### R-020 — No network in tests

- **Requirement:** Tests use fixtures and local test servers only.
- **Acceptance:** Given a test that contacts a real host, then an AST rule
  fails the pipeline.

### R-021 — Pipeline modes

- **Requirement:** The pipeline has the modes `pre-commit`, `pre-push` and
  `ci`; there is no `verify` mode. A step runs in the earliest mode where it
  can, and a later local mode does not repeat it. `pre-commit` holds the
  checks that keep a bad commit out of the history, because history rewrites
  are forbidden: format, Markdown lint, OpenAPI lint, specs structure,
  secret scan, language scan, ast-grep, AST rules catalog, build, vet and
  lint. The Go steps, the secret scan, the language scan, the OpenAPI lint
  step and the specs structure step of `pre-commit` judge the staged content,
  not the working tree. The OpenAPI lint step runs `vacuum` on
  `specs/002-foundations/contracts/openapi.yaml` with warnings treated as
  errors, and rejects relaxed configuration files, `x-lint-ignore`,
  `x-zally-ignore` and rule-disabling comments; while that contract does not
  exist, it skips with exit code 10. The language scan reads every tracked
  file, so it declares no input. It fails with exit code 1 and prints each
  path that holds an accented Latin letter (U+00C0 to U+00D6, U+00D8 to
  U+00F6 or U+00F8 to U+024F), except the files under
  `specs/004-publish-jobs/contracts/messages/` and
  `internal/adapters/locale/messages/pt-BR.yaml`; a file that is not valid
  UTF-8 text is ignored. A red test commit must compile: a stub is enough,
  because `pre-commit` does not run tests. `pre-push` holds the heavier ones:
  self-tests, tests, coverage, dependency registry, guard, SBOM and
  vulnerability scan. `ci` registers every step; `pre-commit` and `pre-push`
  split those same steps between them and no step is registered in both. No
  step is registered for `ci` alone: every step runs locally, with one narrow
  exception. The step `container-scan` runs in `ci` alone, because building
  and scanning the container image requires Docker, which is not a
  prerequisite for contributors, and the daily scheduled `ci` run covers new
  advisories; no other step may use this exception. `container-scan` builds
  `infra/Dockerfile` and scans it with `trivy image` (`--scanners vuln`,
  `--severity UNKNOWN,LOW,MEDIUM,HIGH,CRITICAL`, `--ignore-unfixed`), failing
  on any fixable advisory, scan error or missing tool. The runner
  schedules the steps of a mode as a graph. A step runs as soon as every
  step it depends on has passed or been skipped. Steps that do not depend on
  each other run at the same time, at most `PIPELINE_JOBS` at once (default:
  the number of CPUs, never below 1). A step that fails does not stop the
  steps that are running; the steps that depend on it are `[BLOCKED]` and do
  not run. The summary lists the steps in the order they were registered,
  and `Total time` is the elapsed time of the whole run. Each step prints a
  line when it starts and its one result line with its time as soon as it
  ends, not at the end of the run. A step may print progress lines, which
  the runner shows at once with the label of the step in front; the
  self-tests step prints one for every test file when it starts and one when
  it ends, with the time of the file. The output of a passing step is not
  shown, and the output of a failing step is shown in the summary. A step
  may declare the paths it reads, and so may a self-test file. In a run that
  knows which paths changed, a step whose inputs have no changed path is
  skipped with the reason `no input changed`, and so is a self-test file. A
  step or a file with no declared input always runs. A change to the runner,
  the engine, the logging helper or the script of the step counts as a
  change of its inputs. The changed paths are: the staged files in
  `pre-commit`; the files changed since the merge base with `origin/main` in
  `pre-push`; the files changed between the base and the head of the pull
  request in `ci` on a pull request. `ci` on a push to `main` and on the
  daily schedule knows no changed paths, so it runs every step and every
  test file: `main` is fully checked on every merge and every day, and that
  is what makes the skip safe. The verification of `tools.lock` is not a step of
  the runner. It is the check that `.devsecops/install-tools.sh` makes
  against the sha256 values of the lock whenever it installs the tools, in
  `ci` and on a developer machine alike, and its self-tests run in
  `pre-push`. The vulnerability scan keeps the rule of R-029: a finding, a
  scan error and a missing scanner are failures. A finding of any local
  step, including one that the issue did not introduce (a new advisory on the
  standard library, for example), is fixed on the branch of the issue and
  counts as part of delivering it, not as a change outside its scope
  (ER-012); a protected file stays uncommitted for a maintainer to sign.
  Because `pre-push` tests the working tree, the `pre-push` hook refuses a
  push when any file that is not a protected path of R-023 has uncommitted
  changes (staged, unstaged or untracked, excluding ignored files), and names
  each offending file. Uncommitted protected files do not block the push, so a
  contributor can keep them uncommitted as a proposal (ER-007). Running
  `.devsecops/runner.sh pre-push` by hand does not apply this check and keeps
  testing uncommitted changes.
- **Acceptance:** Given the runner, then it rejects a `verify` mode, and `ci`
  registers every step. Given any step other than `container-scan` registered
  for `ci` alone, or any step registered in both `pre-commit` and `pre-push`,
  then a self-test fails. Given `container-scan`, then it runs in `ci` alone,
  fails on a fixable advisory, a scan error or a missing tool, and is skipped
  in `ci` on a pull request when none of its inputs changed. Given the
  vulnerability scan or the SBOM, then they run in `pre-push` and a failing
  scan fails the push. Given a tracked file outside the two excluded places
  with an accented letter, then the language scan fails and names the file,
  and in `pre-commit` the staged content decides; given an accented letter
  in an excluded place, the multiplication sign, the division sign, the
  middle dot or the em dash, or a file that is not valid UTF-8 text, then
  it passes. Given an invalid OpenAPI contract, a relaxed configuration file
  or a rule-disabling comment in the contract, then the OpenAPI lint step
  fails; given a valid contract, then it passes; while
  `specs/002-foundations/contracts/openapi.yaml` does not exist, then it
  skips. Given a pull request that changes only Markdown files outside
  `specs/003-job-model/contracts/` and `specs/004-publish-jobs/contracts/`,
  then `go-test` and `go-coverage` are skipped with the reason
  `no input changed`. Each step prints exactly one of `[ OK ]`, `[FAIL]`,
  `[SKIP]` or `[BLOCKED]`. Given steps that depend on each other, then a
  step runs when its dependencies have passed or been skipped. Given steps
  that do not depend on each other, then they run together, up to
  `PIPELINE_JOBS`. Given a failed step, then only the steps that depend on
  it are `[BLOCKED]`. Given a running step, then its start line and its
  result line with its time appear as soon as they happen, its progress
  lines appear at once with its label, and the output of a passing step is
  not shown. Given a step or a self-test file whose inputs have no changed
  path, then it is skipped with the reason `no input changed`. Given a step
  or a file with no declared input, then it always runs. Given `pre-commit`,
  `pre-push` and `ci` on a pull request, then the changed paths are the
  staged files, the files changed since the merge base with `origin/main`,
  and the files changed between the base and the head of the pull request.
  Given `ci` on a push to `main` or on the daily schedule, then it runs every
  step and every test file.
  Given a modified, staged or untracked file that is not protected, when a push
  runs, then the `pre-push` hook fails and names the file. Given only
  protected files or ignored files uncommitted, when a push runs, then the
  check passes. Given the same dirty tree, when the runner runs by hand in
  `pre-push` mode, then the check does not apply.

### R-022 — Commit message hook

- **Requirement:** A shell `commit-msg` hook accepts only
  `type(scope): description`, in English, at most 72 characters, with no
  body and no trailers. Allowed scopes are in `config/commit-scopes.txt`.
  CI repeats the check for every commit of a pull request.
- **Acceptance:** Given a message with a body or any trailer, then the hook
  and CI reject it.

### R-023 — Protected files and guard

- **Requirement:** A `guard` step rejects a change to a protected path unless
  every commit that touches it is signed by a key in `allowed_signers`, in
  `pre-push` and in `ci`. The trust list is read from the base commit only:
  the guard never falls back to the file in the working tree, so a branch
  cannot authorize its own key. When the base commit has no
  `allowed_signers`, the guard fails and says that the trust list is missing
  at the base. A `post-commit` hook runs the same guard on the
  commit that was just created, after every commit, and prints the failure
  together with the way to fix it. Git ignores the exit status of
  `post-commit`, so the hook cannot block the commit: it fails loudly, and
  `pre-push` and `ci` stay the blocking gates.
  An agent does not stop at a hook failure: it fixes the cause and goes on
  (ER-012). If the bad commit is its own, still local and not signed by a
  maintainer, it drops that commit with `git reset` (never `--hard`) and
  commits again correctly, or it adds a new commit that fixes it. A protected
  file that the issue truly needs is not something to work around: the agent
  leaves that change uncommitted in the working tree, finishes the rest,
  lists the paths and shows the diff in the session, and says nothing about
  it in the pull request (ER-007).
  Protected paths: `AGENTS.md` and `CLAUDE.md` at any depth, `specs/*/spec.md`,
  `.claude/`, `.opencode/` and `.agents/` at any depth, `.devsecops/`,
  `hooks/`, `config/`, `.github/`,
  `allowed_signers`, `CONTRIBUTING.md`, `SECURITY.md`, `LICENSE`,
  `.golangci.yml`, and the two policy files
  `specs/003-job-model/contracts/catalogs.yaml` and
  `specs/003-job-model/contracts/language-policy.yaml`.
  `CODEOWNERS` requires a maintainer review on them, and also on `docs/adr/`,
  which is not a protected path: the guard does not change for it.
  The agent tools load instruction files and configuration found in
  subdirectories (Claude Code reads nested `CLAUDE.md` and
  `.claude/agents/`; OpenCode reads nested `AGENTS.md`, `.opencode/` and
  `opencode.jsonc`), so a root-only list would let an unsigned commit plant
  instructions there.
- **Acceptance:** Given an unsigned commit that touches a protected file,
  then `post-commit` prints the failure right after that commit, naming the
  commit, the paths and the fix, and `pre-push` and `ci` fail. Given an
  unsigned commit that adds `internal/app/AGENTS.md` or `internal/app/CLAUDE.md`,
  then the guard fails and names the path; given the same commit signed by a
  key in `allowed_signers`, then it passes. Given three
  commits where only the second touches a protected file unsigned, then the
  failure appears right after the second commit, before the third exists.
  Given a base commit without `allowed_signers`, then the guard fails and
  says that the trust list is missing at the base. Given a branch that adds
  `allowed_signers` and signs a protected change with a key from that file,
  then the guard fails. Given a base commit with `allowed_signers` and a
  change signed by one of its keys, then the guard passes.

### R-024 — Agent instructions and roles

- **Requirement:** `AGENTS.md` is the source and `CLAUDE.md` imports it.
  The roles `spec-architect`, `architecture-auditor`, `tdd-test-engineer` and
  `go-implementer` exist for Claude Code (`.claude/agents`, rules in
  `.claude/settings.json`) and for OpenCode (`.opencode/agents`, rules in
  `.opencode/opencode.jsonc`). The permission rules are the same in both
  tools:
  - **Ask first.** The agent must ask before editing any protected path of
    R-023 (the files and folders it could edit), so a person approves each
    edit. Approving an edit does not replace the signed commit that the
    guard requires.
  - **Deny.** `git commit` and `git push` with `--no-verify` or `-n`;
    changing `core.hooksPath` with `git config` or `git -c`; `chmod`, `rm` and
    `mv` on `hooks/`; `gh issue comment`, `gh pr comment`, `gh pr review`
    and `gh api` calls on a `/comments` or `/reviews` path; the inline
    interpreters `python`, `python3` and the `-e` forms of `perl`, `ruby`
    and `node`; the in-place flags `sed -i`, `sed --in-place`, `perl -i` and
    `perl -pi`; and `tee`.
  - **Edit tools only.** The agent changes any file, protected or not,
    only through the edit tools of its own tool. It never writes a file
    with a script, a heredoc, a redirection, an in-place flag or `tee`.
    The deny list stops the forms its patterns can express. Heredocs and
    redirections stay open, so this rule covers them and the signed-commit
    guard of R-023 remains the control. Formatters and generators of the
    pipeline and of the language toolchain (for example `gofmt -w` and
    `go mod tidy`) are allowed, because rewriting files is their
    documented function; the agent runs them and does not reproduce their
    effect by hand. Writing a file with a command the agent wrote itself
    stays forbidden.
  - **Report in the session.** The agent writes nothing to GitHub except
    commits, pushes and the body of a pull request it was asked to open.
    It posts no comments or reviews on issues or pull requests. Every
    report, question and proposed diff goes to the maintainer in the
    session, and a protected change stays uncommitted in the working
    tree with its diff shown there (ER-007).
  - **Never, by instruction.** Rebase, amend, force push, merge commits and
    commit trailers (written in `AGENTS.md`). Dropping its own unpushed
    commit with `git reset` is allowed (R-023).
  - **Keep going.** Outside the rules above, the agent works alone: it fixes
    failing hooks and steps and continues (ER-012).
- **Acceptance:** Given the three role folders and the rule files, then a
  parity test fails when a role exists on one side only, when a role
  differs, when the ask or deny lists differ between the tools, when one
  tool lacks a comment, review or file-writing denial, when `AGENTS.md`
  has more than 24,000 bytes (the Antigravity CLI cuts it there), or when
  the protected list is not met. The Antigravity CLI reads no project
  permission file, so its rules are the JSON block of
  `docs/runbooks/antigravity-cli.md`. The protected list is the
  `protected` array of the guard (`.devsecops/steps/guard.sh`). The test
  compares it with five files: the Claude Code rules, the OpenCode rules,
  the runbook block, `AGENTS.md` and `CODEOWNERS`. It fails when a guard
  path is missing from any of the five, and when a tool or `AGENTS.md`
  protects a path the guard does not. `CODEOWNERS` may list more paths
  than the guard (for example `docs/adr/`).

### R-025 — Coverage

- **Requirement:** Statement coverage is at least 80% for the whole module
  and for each package, with no exclusion annotations or build-tag tricks.
- **Acceptance:** Given a package below 80%, then the coverage step fails.

### R-026 — No tests is a failure

- **Requirement:** A test step that finds no tests fails. It is never skipped.
- **Acceptance:** Given a module with its test files deleted, then the test
  step fails.

### R-044 — Failed test summary

- **Requirement:** When the `go-test` step fails (`go test` exits non-zero),
  after printing the full test output it prints a short summary that fits
  within the failure tail of the engine (`ENGINE_TAIL_LINES`). Every failed
  package is named, with its `-test.shuffle` seed when present, a data race
  note when the race detector reported a data race, and its failure reason
  when available (such as a compile error or panic), before any failing test
  name is listed. Failing test names follow afterward. When all lines do not
  fit within `ENGINE_TAIL_LINES`, only test names are left out and the summary
  states how many failing tests were omitted. If even the failed package lines
  (together with the header and omission line) exceed `ENGINE_TAIL_LINES` —
  which cannot happen in this module while its package count stays below
  `ENGINE_TAIL_LINES` — package lines are capped to fit and the summary states
  how many failed packages and failing tests were omitted. A passing run
  keeps its existing output unchanged.
- **Acceptance:** Given a failing test in a package that is not the last one,
  when the runner runs `go-test`, then the failure tail names the package, the
  test and the `-test.shuffle` value. Given a data race, then the tail says so
  and names the package. Given a package that does not compile or a test that
  panics, then the tail names the package. Given more failures than
  `ENGINE_TAIL_LINES` can hold (for example many failing tests in one package
  and one in another), then every failed package is named with its shuffle
  seed and data race note before any test name, only test names are left out
  and the tail says how many. Given more failed packages than
  `ENGINE_TAIL_LINES` can hold, then the summary fits within
  `ENGINE_TAIL_LINES` and says how many packages and tests were left out. Given
  a passing run, then the output does not change.

### R-028 — AST rules

- **Requirement:** ast-grep rules enforce code quality and layering. Each rule
  has a failing and a passing test case. A rule without a failing case fails
  the step. `docs/AST-RULES.md` lists every rule with its reason. The
  `ast-rules-catalog` step fails when a rule file has no entry there, when an
  entry has no rule file, and when an entry has no reason.
- **Shell strict mode:** Every shell script, whether run directly or
  sourced, declares `set -u` (nounset), in any form: `-u`, `-eu`,
  `-u -o pipefail` or `-euo pipefail`. A bash script should also set
  `pipefail`; a POSIX `sh` script, such as a hook, cannot rely on it.
  `set -e` is not required, because the pipeline steps and the self-tests
  handle exit statuses explicitly.
- **Go comments:** Go code carries no comments, in production and in test
  files. A comment signals that a name or a structure failed. Three forms
  are allowed: a `//go:` directive, the `// Output:` or `// Unordered
  output:` comment block of an `Example` test, which `go test` reads, and a
  one-line `// why: <text>` comment of at most 100 characters that records
  a constraint the code cannot show. A TODO comment is not allowed: open an
  issue. The rule `no-comments` enforces this over `cmd/` and `internal/`,
  and the rules `no-commented-out-code`, `todo-needs-issue-reference` and
  `no-lint-suppression` stay as they are.
- **Acceptance:** Given code that violates a rule, then the ast-grep step
  fails. Given a Go file with a `//` or `/* */` comment, then the step
  fails; given a `//go:` directive, an `Example` output comment or a valid
  one-line `why:` comment, then it passes; given a `why:` comment that is
  longer than 100 characters, continues on a second comment line or has no
  text, then it fails. Given a rule file without a catalog entry, then the
  `ast-rules-catalog` step fails. Given a catalog entry without a rule file
  or without a reason, then the step fails.
  Given a shell script without `set -u`, then the step fails.

### R-029 — Supply chain and tool pinning

- **Requirement:** Pipeline tools are pinned in `.devsecops/tools.lock` with
  two sha256 values per platform: one for the downloaded archive, taken from
  the publisher's checksum file or release asset digest, and one for the
  binary extracted from it. The installer checks the archive before it
  extracts it and the binary before it installs it. A tool with no release
  asset (`govulncheck`) is built with
  `go install -trimpath <module>@v<version>` and `CGO_ENABLED=0` under the
  Go toolchain version recorded in its lock entry, and the lock holds the
  binary sha256 only; the hashes belong to that toolchain version. The build
  of a tool from source runs with every variable that changes the compiler
  or linker output set to its default (`GOAMD64`, `GOFLAGS`,
  `GOEXPERIMENT`, `GOFIPS140`) and with `GOENV=off`, so the hash does not
  depend on the machine environment; `GOPROXY` and `GOSUMDB` come from the
  environment, not from `go env -w`. GitHub Actions are pinned by commit SHA
  with least privilege. The pipeline produces an SBOM and runs a
  vulnerability scan. The SBOM step runs `cyclonedx-gomod` in `app` mode on
  the main package `cmd/vacant`, so it lists only the modules compiled into
  the application. The SBOM does not include licenses (`-licenses=false`):
  license detection is heuristic and reads module sources, and the SBOM
  step does not need it. In `ci`, `container-scan` builds `infra/Dockerfile`
  with `docker` and scans the image with `trivy` (`--scanners vuln`,
  `--severity UNKNOWN,LOW,MEDIUM,HIGH,CRITICAL`, `--ignore-unfixed`), failing
  on any fixable vulnerability, scan error or missing tool.
- **Acceptance:** Given an archive with a different hash, then the install
  fails before extraction. Given a tool binary with a different hash, then
  the install fails. Given a tool built from source, then two builds with
  the same toolchain and flags give equal sha256 values, a binary that
  differs from the lock fails the install naming the tool and the platform,
  and the build-twice self-test runs offline from the module cache. Given a
  build environment that changes the compiler or linker output (for example
  `GOAMD64` or `GOFLAGS`), then the binary still has the sha256 of the lock.
  Given an unpinned action, then a pipeline step fails. Given a module
  required in `go.mod` that no package of the application imports, then the
  SBOM does not list it. Given the real module, then `ci` writes the SBOM in
  `app` mode and the step passes.

### R-030 — Dependency registry

- **Requirement:** Every direct module in `go.mod` (a `require` without
  `// indirect`) and every tool in `.devsecops/tools.lock` has an entry in
  `docs/DEPENDENCIES.md` (ER-003). Modules are listed under `## Go modules`
  and tools under `## Tools`.
- **Acceptance:** Given a new direct module without an entry, then the
  `dependencies` step fails. Given a tool in `tools.lock` with no entry,
  then the step fails and names the tool. Given an entry that names a tool
  not in `tools.lock`, then the step fails.

### R-031 — Markdown and language

- **Requirement:** All Markdown passes the default markdownlint rules with
  80-column lines and no suppression. Repository content is English.
- **Acceptance:** Given a line over 80 columns, then the step fails in
  `pre-commit` and `ci`.

### R-032 — Community files and labels

- **Requirement:** The repository has `CONTRIBUTING.md`, `SECURITY.md`,
  `CODE_OF_CONDUCT.md`, a pull request template that separates internal and
  external contributors, issue forms, `CODEOWNERS` and the label set in
  `docs/LABELS.md`. Issues suited to newcomers carry `good first issue` and
  `help wanted`.
- **Acceptance:** Given the repository page, then GitHub shows the community
  profile as complete.

### R-033 — Repository settings

- **Requirement:** The ruleset `protect-main` blocks deletion and
  non-fast-forward updates of the default branch and requires a pull
  request. It requires the checks `pipeline (ci mode)` and
  `commit messages`, and requires the branch to be up to date before the
  merge, because CI tests the head of the pull request, not the result of
  the merge. It requires review conversations to be resolved. It allows
  only the `merge` method; squash and rebase are never allowed. One
  approval and code-owner review for protected paths are required once a
  second maintainer contributes. While only one maintainer is active, both
  are off, because they would block all work; the guard (R-023) still
  enforces signed commits for protected paths. Signed commits are not a
  ruleset rule. A runbook records the settings and the step that turns the
  reviews on.
- **Acceptance:** Given a direct push to `main`, then GitHub rejects it.
  Given a pull request whose branch is behind `main`, then GitHub blocks
  the merge until the branch is updated. Given a pull request with an
  unresolved review conversation, then GitHub blocks the merge.

### R-036 — Feature specs

- **Requirement:** There is no single product spec. Each feature has a folder
  `specs/NNN-name/` with `spec.md` (what and why, with acceptance
  criteria), `tasks.md` (the issues of the feature in dependency order; the
  status lives on GitHub) and `contracts/` (the interfaces of that feature:
  schemas, catalogs, message bundles). Requirement ids are global. Every
  `spec.md` is a protected file (R-023), so a maintainer approves each spec
  before its issues are ready. `specs/_template/` is the starting point and
  `specs/README.md` is the index.
- **Acceptance:** Given a numbered folder under `specs/` without a
  `spec.md`, a `tasks.md` or a `contracts/` folder holding at least one
  file, then the `specs-structure` step fails and names the folder and
  what is missing. `specs/_template/` is ignored. The step runs in
  `pre-commit` when a file under `specs/` is staged, including a
  deletion, and judges the staged content; it runs in `ci` on the working
  tree.

## 4. Review plan

The architecture-auditor role runs at the end of each milestone. Its report
and the maintainer verdict go to `docs/reviews/`.

## 5. Decisions as ADRs

- ADR-002: license and contribution terms.
- ADR-003: pipeline tool set (formatter, linter, ast-grep, scanners).

## 6. Open questions

- `[NEEDS CLARIFICATION]` Q6: the organization name and who owns the Discord
  application and its token. It affects `CODEOWNERS` and the settings of R-033.
