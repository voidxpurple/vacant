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
- #257
  ADR-020: aggregators and job APIs with an official developer key as sources
  Size M. Milestone M3. Blocked by: none.
- #303
  Data model of the storage: entities, dependencies, keys and normal forms
  Size M. Milestone M3. Blocked by: #72.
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
- #80
  TabNews source adapter
  Size M. Milestone M3. Blocked by: #61, #70, #71,
  #39, #41.
- #81
  GitHub source adapter
  Size M. Milestone M3. Blocked by: #62, #70, #71,
  #39, #41.
- #258
  Jobicy source adapter
  Size M. Milestone M3. Blocked by: #77, #70, #71,
  #39, #41, #262, #103.
- #259
  Himalayas source adapter
  Size M. Milestone M3. Blocked by: #77, #70, #71,
  #39, #41, #262, #103.
- #248
  ADR-018: national applicant-tracking systems and job platforms as sources
  Size M. Milestone M3. Blocked by: none.
- #249
  ADR-019: international applicant-tracking systems as sources
  Size M. Milestone M3. Blocked by: none.
- #260
  We Work Remotely source adapter
  Size M. Milestone M3. Blocked by: #77, #70, #71,
  #39, #41, #262, #103.
- #286
  Lever postings adapter for the listed companies
  Size M. Milestone M3. Blocked by: #249, #70, #71,
  #39, #41, #262, #103, #244, #250.
- #287
  First companies of the Lever list, with the evidence for each
  Size S. Milestone M3. Blocked by: #286.
- #292
  Collection schedule: interval per source, jitter, backoff and the first run
  after a start
  Size S. Milestone M3. Blocked by: #78.
- #79
  Scheduler: per-source intervals, jitter and backoff
  Size M. Milestone M3. Blocked by: #78, #40, #292.
- #308
  Rejections: one stored row for the same source, link and reason
  Size S. Milestone M3. Blocked by: #303.
- #304
  Migration for the approved data model: child tables, constraints and foreign
  keys
  Size M. Milestone M3. Blocked by: #303, #308.
- #73
  JobRepository implementation
  Size M. Milestone M3. Blocked by: #72, #39, #201,
  #304.
- #264
  Store gone jobs and the consecutive missed collections
  Size M. Milestone M3. Blocked by: #262, #73, #103,
  #304.
- #309
  CONTRIBUTING and AGENTS: the data model document with a migration, and the
  pipeline that runs on push
  Size S. Milestone M3. Blocked by: #303.
- #383
  Spec 005: state the cap of a Lever run in the text on the longest run
  Size XS. Milestone M3. Blocked by: #286.
- #388
  Raise the cap of pages of a Lever company from 10 to 40
  Size S. Milestone M3. Blocked by: #286, #386.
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
- #290
  Backup with VACUUM INTO and the restore runbook
  Size S. Milestone M3. Blocked by: #73.
- #82
  Wire sources, storage, scheduler and publisher
  Size M. Milestone M3. Blocked by: #73, #79, #81,
  #53, #289, #300.
- #329
  Run the storage backup once a day
  Size S. Milestone M3. Blocked by: #290, #82.
- #83
  M3 architecture review
  Size S. Milestone M3. Blocked by: #61, #62, #74,
  #75, #76, #77, #63, #64, #78, #65,
  #66, #67, #68, #69, #70, #71, #72,
  #73, #79, #80, #81, #82, #243, #246,
  #244, #247, #251, #339, #340, #341, #250,
  #248, #249, #245, #257, #258, #259, #260,
  #261, #262, #263, #264, #265, #276, #277,
  #278, #279, #280, #281, #286, #287, #289,
  #290, #329, #292, #297, #298, #299, #331,
  #332, #333, #300, #301, #302, #311, #352,
  #354, #355, #358, #303, #308, #322, #309,
  #304, #362, #363, #364, #366, #365, #372,
  #373, #374, #378, #383, #386, #388, #389,
  #391.
- #396
  One HTTP client for all the sources, and the build version in the User-Agent
  Size S. Milestone M5. Blocked by: #82.
- #397
  GitHub adapter: read as ADR-010 decides (since, two pages on the first run,
  number and labels)
  Size M. Milestone M5. Blocked by: #396.
- #400
  Switch on every approved source that has an adapter and an extractor
  Size S. Milestone M5. Blocked by: #395, #396, #398,
  #399.
- #102
  ADR-016: company career pages as a source
  Size S. Milestone M6. Blocked by: #101.
- #104
  Command /vacant sources: status per source
  Size S. Milestone M6. Blocked by: #101.
- #107
  Members submit a job by link, with a moderation queue
  Size S. Milestone M6. Blocked by: #101.
- #440
  Collection limits: age limit, stale postings, cap per run and pending queue
  Size S. Milestone M5. Blocked by: none.
- #441
  Do not publish jobs older than 30 days or marked Stale
  Size S. Milestone M5. Blocked by: #440.
- #442
  Publish pending jobs from the database
  Size M. Milestone M5. Blocked by: #440.
- #443
  At most 15 posts per run and per source, newest first
  Size S. Milestone M5. Blocked by: #442, #441.
- #506
  Keep a copy of the database outside the host
  Size M. Milestone v0.2.0. Blocked by: none.
- #519
  Check the stored Jobicy jobs and switch the source on again
  Size M. Milestone v0.2.0. Blocked by: #101.
- #521
  Read Himalayas through a path that robots.txt allows
  Size S. Milestone v0.2.0. Blocked by: none.
- #528
  A Lever request that times out does not lose the company
  Size S. Milestone v0.2.0. Blocked by: none.
- #534
  ADR-021: accept sources whose terms are silent
  Size S. Milestone v0.2.0. Blocked by: none.
- #535
  Review ADR-010: more GitHub job repositories
  Size S. Milestone v0.2.0. Blocked by: none.
- #537
  Add Lever companies from the career page list
  Size XS. Milestone v0.2.0. Blocked by: none.
- #561
  Extract jobs from frontendbr/vagas
  Size S. Milestone v0.2.0. Blocked by: #535.
- #564
  ADR-023: evaluate SponsorJobs and ZipRecruiter
  Size S. Milestone v0.2.0. Blocked by: none.
- #600
  ADR-024: the backup key can read the bucket, so the bot can restore
  Size S. Milestone v0.2.1. Blocked by: none.
- #601
  Backups: restore the newest copy at start and take copies after the events
  that change data
  Size S. Milestone v0.2.1. Blocked by: #600.
- #602
  Scheduler: record the last run of each source and use it at start
  Size S. Milestone v0.2.1. Blocked by: none.
- #603
  Restore the newest valid copy from the bucket when the database file is
  missing
  Size M. Milestone v0.2.1. Blocked by: #601.
- #604
  Take a snapshot after each event that changes data, and when the bot is told
  to stop
  Size M. Milestone v0.2.1. Blocked by: #601, #603.
- #605
  Table and port for the last run of each source
  Size S. Milestone v0.2.1. Blocked by: #602.
- #606
  Scheduler: the first run of each source comes from its last recorded run
  Size M. Milestone v0.2.1. Blocked by: #602, #605.
- #607
  Runbooks: restore from the bucket, the key, and the deploy test
  Size S. Milestone v0.2.1. Blocked by: #603, #604.
- #618
  A read error during the restore must not skip the newest copy
  Size S. Milestone v0.2.1. Blocked by: none.
