# Tasks for 005: Collect jobs from public sources

The issues are the source of truth, and GitHub holds their status. This file
lists them in dependency order so the plan can be read in one place. The
numbers are filled in when the issues are created on GitHub.

- #23
  Rule batch E: HTTP, scraping and security
  Size M. Milestone M0. Blocked by: #15.
- #40
  CollectJobs use case with fakes
  Size M. Milestone M1. Blocked by: #39.
- #61
  ADR-009: TabNews as a source
  Size S. Milestone M3. Blocked by: none.
- #62
  ADR-010: GitHub as a source
  Size S. Milestone M3. Blocked by: none.
- #63
  ADR-007: scraping and source policy
  Size M. Milestone M3. Blocked by: none.
- #64
  ADR-006: storage engine
  Size M. Milestone M3. Blocked by: #106.
- #70
  Shared HTTP client: User-Agent, timeout, body limit, conditional requests
  Size M. Milestone M3. Blocked by: #63, #41.
- #71
  robots.txt checks and per-host rate limiter
  Size M. Milestone M3. Blocked by: #63, #39, #41.
- #72
  Schema and migrations
  Size M. Milestone M3. Blocked by: #64, #32.
- #73
  JobRepository implementation
  Size M. Milestone M3. Blocked by: #72, #39.
- #74
  ADR-011: GitLab as a source
  Size S. Milestone M3. Blocked by: none.
- #75
  ADR-012: LinkedIn as a source (terms first)
  Size S. Milestone M3. Blocked by: none.
- #76
  ADR-013: APInfo as a source
  Size S. Milestone M3. Blocked by: none.
- #77
  ADR-014: other global job sources worth adding
  Size M. Milestone M3. Blocked by: none.
- #78
  ADR-015: scheduler approach
  Size S. Milestone M3. Blocked by: none.
- #79
  Scheduler: per-source intervals, jitter and backoff
  Size M. Milestone M3. Blocked by: #78, #40.
- #80
  TabNews source adapter
  Size M. Milestone M3. Blocked by: #61, #70, #71,
  #39, #41.
- #81
  GitHub source adapter
  Size M. Milestone M3. Blocked by: #62, #70, #71,
  #39, #41.
- #82
  Wire sources, storage, scheduler and publisher
  Size M. Milestone M3. Blocked by: #73, #79, #80,
  #53.
- #83
  M3 architecture review
  Size S. Milestone M3. Blocked by: #69, #82, #77.
- #84
  GitLab source adapter
  Size M. Milestone M3. Blocked by: #74, #70, #71,
  #39, #41.
- #85
  APInfo source adapter
  Size M. Milestone M3. Blocked by: #76, #70, #71,
  #39, #41.
- #86
  LinkedIn source adapter
  Size M. Milestone M3. Blocked by: #75, #70, #71,
  #39, #41.
- #102
  ADR-016: company career pages as a source
  Size S. Milestone M6. Blocked by: #101.
- #104
  Command /vacant sources: status per source
  Size S. Milestone M6. Blocked by: #101.
- #107
  Members submit a job by link, with a moderation queue
  Size S. Milestone M6. Blocked by: #101.
