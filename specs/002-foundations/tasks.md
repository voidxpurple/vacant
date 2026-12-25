# Tasks for 002: Foundations: architecture, runtime and release

The issues are the source of truth, and GitHub holds their status. This file
lists them in dependency order so the plan can be read in one place. The
numbers are filled in when the issues are created on GitHub.

- #1
  ADR-001: Go layout that enforces the hexagon
  Size S. Milestone M0. Blocked by: none.
- #32
  Go module skeleton, dependency table and architecture test
  Size M. Milestone M1. Blocked by: #1, #10, #12,
  #16, #27.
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
- #180
  Move the Go module to the repository root
  Size M. Milestone M1. Blocked by: #44, #136.
- #39
  Ports and fakes: source, repository, publisher, clock, probe, rate limiter
  Size M. Milestone M1. Blocked by: #38.
- #41
  testkit: fixtures, golden files, fake HTTP server
  Size S. Milestone M1. Blocked by: #32, #180.
- #187
  Architecture test fails on Go packages outside cmd and internal
  Size XS. Milestone M1. Blocked by: #180.
- #47
  M1 architecture review
  Size S. Milestone M1. Blocked by: #33, #37, #40,
  #41, #44, #45, #46, #188, #187, #189,
  #196.
- #199
  Architecture test covers test files and the main package
  Size S. Milestone M2. Blocked by: #187.
- #200
  Purity of the domain and app layers: standard-library deny list
  Size S. Milestone M2. Blocked by: #199.
- #106
  ADR-017: where the bot runs
  Size S. Milestone M2. Blocked by: none.
- #204
  Sync the M1 specs, the spec 003 names and the architecture ADR with the code
  Size XS. Milestone M2. Blocked by: none.
- #230
  Discord adapter: library interfaces, Embed Links, one forum-channel helper
  Size S. Milestone M2. Blocked by: #59.
- #231
  Architecture test keeps the Discord library inside its adapter
  Size XS. Milestone M2. Blocked by: #59.
- #245
  Discord setup runbook: configuration keys and how to run the bot
  Size S. Milestone M3. Blocked by: none.
- #281
  Makefile to run, build and test locally, and .env in .gitignore
  Size S. Milestone M3. Blocked by: none.
- #322
  Configuration: the optional path of the database file
  Size S. Milestone M3. Blocked by: #280.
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
- #300
  Configuration holds only the token
  Size S. Milestone M3. Blocked by: #278, #298, #299,
  #331, #332, #333, #96, #322.
- #97
  Container build and scan step
  Size S. Milestone M5. Blocked by: #96, #17.
- #368
  Makefile targets to run the bot in Docker, next to make run
  Size S. Milestone M5. Blocked by: #96.
- #99
  Release workflow: binaries, checksums, SBOM
  Size S. Milestone M5. Blocked by: #27, #96, #396.
- #119
  Sync tasks, ADR index and spec 002 with ADR-017
  Milestone M0. Blocked by: none.
- #410
  Runbook: deploy on Discloud, first-deploy checklist, and where the secrets
  live
  Size S. Milestone M5. Blocked by: #409.
- #413
  A healthcheck subcommand and a HEALTHCHECK in the Dockerfile
  Size S. Milestone M5. Blocked by: #95, #97.
- #416
  Put the build version into the image and the Discloud package
  Size S. Milestone M5. Blocked by: #396, #409.
- #419
  Discloud Free plan: the app creation is refused for high demand. How common
  is it, is there a workaround, which plan
  Size M. Milestone M5. Blocked by: none.
- #101
  Final architecture review and the v0.1.0 tag
  Size S. Milestone M5. Blocked by: #93, #95, #97, #99, #100, #83, #395, #396,
  #397, #398, #399, #400, #406, #409, #410, #413, #416, #419.
- #109
  Metrics endpoint
  Size S. Milestone M6. Blocked by: #101.
- #432
  Release: the runtime files archive carries every file the bot reads
  Size S. Milestone M5. Blocked by: #99, #368.
- #481
  The deploy shows why Discloud refused it
  Size S. Milestone M5. Blocked by: none.
- #482
  The bot waits and retries when Discord refuses it at startup
  Size M. Milestone M5. Blocked by: none.
- #487
  The deploy checks that the bot connected to Discord
  Size S. Milestone M5. Blocked by: #481, #482.
- #552
  Architecture review and the v0.2.0 tag
  Size S. Milestone v0.2.0. Blocked by: #102, #519, #520, #521, #522, #525,
  #527, #528, #531, #532, #533, #534, #535, #537, #538, #545, #561, #562,
  #563, #564, #566, #572, #589.
- #608
  v0.2.1 review
  Size S. Milestone v0.2.1. Blocked by: #600, #601, #602, #603, #604, #605,
  #606, #607, #618.
