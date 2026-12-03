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
  #132, #135.
- #136
  SBOM step in app mode
  Size XS. Milestone M1. Blocked by: #18, #44.
- #98
  README with the claim, quick start and architecture overview
  Size S. Milestone M5. Blocked by: #57, #82.
- #100
  Onboarding dry-run: a newcomer follows CONTRIBUTING
  Size S. Milestone M5. Blocked by: #98.
