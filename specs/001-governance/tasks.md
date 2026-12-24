# Tasks for 001: Governance and engineering rules

The issues are the source of truth, and GitHub holds their status. This file
lists them in dependency order so the plan can be read in one place. The
numbers are filled in when the issues are created on GitHub.

- #2
  ADR-002: license and contribution terms, then add LICENSE
  Size XS. Milestone M0. Blocked by: none.
- #3
  ADR-003: pipeline tool set for Go
  Size M. Milestone M0. Blocked by: none.
- #4
  AGENTS.md and CLAUDE.md for Vacant
  Size S. Milestone M0. Blocked by: #1.
- #5
  commit-msg hook with self-tests and commit scopes
  Size S. Milestone M0. Blocked by: none.
- #6
  Pipeline runner: DAG, three modes, status labels
  Size M. Milestone M0. Blocked by: none.
- #7
  Install community files, templates and labels guide
  Size S. Milestone M0. Blocked by: none.
- #8
  Self-tests step for shell tests
  Size S. Milestone M0. Blocked by: #6.
- #9
  Markdown lint step
  Size XS. Milestone M0. Blocked by: #6, #3.
- #10
  Git hooks that run the pipeline
  Size S. Milestone M0. Blocked by: #6, #5.
- #11
  Secret scan step
  Size S. Milestone M0. Blocked by: #6, #3.
- #12
  Go steps: build, format, vet, lint
  Size M. Milestone M0. Blocked by: #6, #3.
- #13
  Go test step: race detector, no tests is a failure
  Size S. Milestone M0. Blocked by: #12.
- #14
  Coverage step: 80% per package, no exclusions
  Size S. Milestone M0. Blocked by: #13.
- #15
  ast-grep step and rule-test harness
  Size M. Milestone M0. Blocked by: #6, #3.
- #16
  guard step and allowed_signers
  Size M. Milestone M0. Blocked by: #6, #4.
- #17
  tools.lock and the tool installer with sha256
  Size S. Milestone M0. Blocked by: #6, #3.
- #132
  Pipeline modes: build, vet and lint in pre-commit, no repeated steps
  Size M. Milestone M0. Blocked by: #8, #9, #11,
  #12, #13, #14, #15.
- #141
  Protect nested AGENTS.md and CLAUDE.md, and review ADRs through CODEOWNERS
  Size S. Milestone M0. Blocked by: #16, #4, #7.
- #18
  SBOM and vulnerability steps
  Size S. Milestone M0. Blocked by: #6, #3.
- #134
  Pin and install govulncheck, with a reproducible-build proof
  Size M. Milestone M0. Blocked by: #17, #18.
- #19
  Rule batch A: code hygiene and test honesty
  Size M. Milestone M0. Blocked by: #15.
- #20
  Rule batch B: determinism
  Size M. Milestone M0. Blocked by: #15.
- #21
  Rule batch C: purity and layering
  Size M. Milestone M0. Blocked by: #15.
- #22
  Rule batch D: errors and concurrency
  Size M. Milestone M0. Blocked by: #15.
- #24
  Rule batch F: pipeline hygiene for shell and workflows
  Size M. Milestone M0. Blocked by: #15.
- #25
  AST rules catalog and its step
  Size S. Milestone M0. Blocked by: #15.
- #26
  Dependency registry step
  Size S. Milestone M0. Blocked by: #6.
- #27
  GitHub Actions workflow for the ci mode
  Size M. Milestone M0. Blocked by: #8, #9, #11,
  #18, #13, #14, #15, #26, #16, #17,
  #134.
- #28
  Protect main: rulesets, required checks, signed commits
  Size S. Milestone M0. Blocked by: #27, #7.
- #29
  Agent roles for Claude Code and OpenCode with a parity test
  Size M. Milestone M0. Blocked by: #4.
- #31
  specs-structure step: every feature has spec, tasks and contracts
  Size S. Milestone M0. Blocked by: #6.
- #114
  Design rules in AGENTS.md and the architecture-auditor role
  Size S. Milestone M0. Blocked by: #29.
- #135
  Tool entries in the dependency registry, checked against tools.lock
  Size S. Milestone M0. Blocked by: #26, #17, #134.
- #30
  M0 architecture review
  Size S. Milestone M0. Blocked by: #19, #20, #21,
  #22, #23, #24, #25, #29, #28, #114,
  #132, #135, #141.
- #157
  Fix the M0 review findings on ADR-001, spec 002, an AST rule and tasks.md
  Size S. Milestone M0. Blocked by: #30.
- #158
  Guard: stop reading allowed_signers from the working tree
  Size S. Milestone M0. Blocked by: #16.
- #161
  Agents report in the session, never in issue or PR comments
  Size S. Milestone M0. Blocked by: #29.
- #163
  Agents edit protected paths only through the edit tools
  Size S. Milestone M0. Blocked by: #161.
- #169
  Record the live protect-main policy in R-033, the ruleset file and the
  runbook
  Size S. Milestone M0. Blocked by: #28.
- #159
  Parity test reads the protected list from the guard
  Size S. Milestone M0. Blocked by: #141.
- #167
  Align the PR template and the R-024 acceptance with the new agent rules
  Size S. Milestone M0. Blocked by: #161.
- #136
  SBOM step in app mode
  Size XS. Milestone M1. Blocked by: #18, #44.
- #189
  No comments in Go code, and remove the existing ones
  Size M. Milestone M1. Blocked by: #180.
- #215
  Move the Go toolchain pin to 1.27.5 (standard library vulnerabilities)
  Size S. Milestone M2. Blocked by: none.
- #217
  Every ci step also runs locally: move the vulnerability scan and the SBOM to
  pre-push
  Size M. Milestone M2. Blocked by: none.
- #218
  Add the signing key of laporeon to allowed_signers
  Size XS. Milestone M2. Blocked by: none.
- #219
  Run ci every day on main
  Size XS. Milestone M2. Blocked by: none.
- #302
  README: enable the git hooks, install the pinned tools and run the pipeline
  Size S. Milestone M3. Blocked by: none.
- #354
  Self-tests: print the time of each test file in the log
  Size S. Milestone M3. Blocked by: none.
- #355
  Self-tests: no pipeline inside a test and no cold govulncheck build in every
  case
  Size S. Milestone M3. Blocked by: none.
- #358
  Self-tests: the time of every file in the run summary, and the files in
  parallel
  Size M. Milestone M3. Blocked by: none.
- #362
  Pipeline: steps run as a graph, show progress while they run, and run only
  when their inputs changed
  Size S. Milestone M3. Blocked by: none.
- #363
  Pipeline: steps and self-test files declare their inputs and run only when
  one changed
  Size M. Milestone M3. Blocked by: #362.
- #364
  Pipeline: run the steps as a graph in parallel and show a line when each
  step and each test file starts and ends
  Size M. Milestone M3. Blocked by: #363.
- #365
  Linux x86_64 only: drop the macOS and ARM platforms from the tool lock, the
  installer and the spec
  Size M. Milestone M3. Blocked by: none.
- #311
  Makefile: an install target for the git hooks and the pinned tools, and the
  README steps that use it
  Size S. Milestone M3. Blocked by: #281, #302.
- #352
  Self-tests: stop recompiling Go from zero in every test
  Size S. Milestone M3. Blocked by: none.
- #366
  Antigravity CLI: the four roles and the permission rules, with the parity
  test
  Size M. Milestone M3. Blocked by: none.
- #372
  Linux x86_64 only, second pass: no GOARM64 and no shasum fallback
  Size S. Milestone M3. Blocked by: #363.
- #373
  CI: restore the Go module and build cache in the pipeline job
  Size XS. Milestone M3. Blocked by: none.
- #374
  Language scan as a pipeline step, so that the Go tests can skip when no Go
  input changed
  Size S. Milestone M3. Blocked by: #363.
- #378
  Self-tests: shorten the critical path, starting with agents-parity-cases
  Size M. Milestone M3. Blocked by: #372, #374.
- #98
  README with the claim, quick start and architecture overview
  Size S. Milestone M5. Blocked by: #57, #82.
- #100
  Onboarding dry-run: a newcomer follows CONTRIBUTING
  Size S. Milestone M5. Blocked by: #98.
- #406
  Agents report a protected change in the session only, not in the pull
  request
  Size XS. Milestone M5. Blocked by: #167.
- #409
  Deploy to Discloud after a merge into main: package the zip and upload it
  Size M. Milestone M5. Blocked by: #96, #27.
- #460
  The pre-push hook refuses a push with uncommitted files
  Size S. Milestone M5. Blocked by: none.
- #502
  A failed test step names the failing tests
  Size S. Milestone M5. Blocked by: none.
- #533
  Open contributions to people outside the Void community
  Size XS. Milestone v0.2.0. Blocked by: none.
