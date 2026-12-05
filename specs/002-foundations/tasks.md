# Tasks for 002: Foundations: architecture, runtime and release

The issues are the source of truth, and GitHub holds their status. This file
lists them in dependency order so the plan can be read in one place. The
numbers are filled in when the issues are created on GitHub.

- #1
  ADR-001: Go layout that enforces the hexagon
  Size S. Milestone M0. Blocked by: none.
- #30
  M0 architecture review
  Size S. Milestone M0. Blocked by: #19, #20, #21,
  #22, #23, #24, #25, #29, #28, #114,
  #132, #135.
- #32
  Go module skeleton, dependency table and architecture test
  Size M. Milestone M1. Blocked by: #1, #10, #12,
  #16, #27.
- #39
  Ports and fakes: source, repository, publisher, clock, probe
  Size M. Milestone M1. Blocked by: #38.
- #41
  testkit: fixtures, golden files, fake HTTP server
  Size S. Milestone M1. Blocked by: #32.
- #42
  Configuration from the environment and a Secret type
  Size S. Milestone M1. Blocked by: #32.
- #43
  Structured logging with redaction
  Size S. Milestone M1. Blocked by: #32.
- #44
  Composition root with a testable run function
  Size S. Milestone M1. Blocked by: #42, #43.
- #46
  ADR-008: HTTP layer for the health endpoint
  Size S. Milestone M1. Blocked by: none.
- #47
  M1 architecture review
  Size S. Milestone M1. Blocked by: #33, #37, #40,
  #41, #44, #45, #46.
- #106
  ADR-017: where the bot runs
  Size S. Milestone M2. Blocked by: none.
- #94
  OpenAPI lint step
  Size S. Milestone M5. Blocked by: #6, #3.
- #95
  Health check: use case, probes and GET /health
  Size M. Milestone M5. Blocked by: #52, #73, #46,
  #94.
- #96
  Dockerfile and compose file for local runs
  Size S. Milestone M5. Blocked by: #44.
- #97
  Container build and scan step
  Size S. Milestone M5. Blocked by: #96, #17.
- #99
  Release workflow: binaries, checksums, SBOM
  Size S. Milestone M5. Blocked by: #27, #96.
- #101
  Final architecture review and the v0.1.0 tag
  Size S. Milestone M5. Blocked by: #93, #95, #97,
  #99, #100, #83.
- #109
  Metrics endpoint
  Size S. Milestone M6. Blocked by: #101.
