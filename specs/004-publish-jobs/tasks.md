# Tasks for 004: Publish jobs to the Discord forum

The issues are the source of truth, and GitHub holds their status. This file
lists them in dependency order so the plan can be read in one place. The
numbers are filled in when the issues are created on GitHub.

- #49
  ADR-005: forum tags and post limits
  Size S. Milestone M2. Blocked by: none.
- #50
  PostRenderer: Job to title, body and tags (golden tests)
  Size M. Milestone M2. Blocked by: #38, #41, #49.
- #51
  PublishJob use case
  Size S. Milestone M2. Blocked by: #39, #50.
- #48
  ADR-004: Discord library or none
  Size M. Milestone M2. Blocked by: #106.
- #52
  Discord session: connect, reconnect, shutdown, probe
  Size M. Milestone M2. Blocked by: #48, #44.
- #53
  Forum publisher with applied tags and retry
  Size M. Milestone M2. Blocked by: #52, #50.
- #54
  SyncTags use case and the Discord tag adapter
  Size M. Milestone M2. Blocked by: #52, #49.
- #55
  Slash-command framework with maintainer permission
  Size M. Milestone M2. Blocked by: #52, #45.
- #56
  Command /vacant setup
  Size S. Milestone M2. Blocked by: #54, #55.
- #57
  Runbook: create the Discord application, forum and permissions
  Size S. Milestone M2. Blocked by: #49.
- #58
  In-process end-to-end: fake source to fake forum
  Size S. Milestone M2. Blocked by: #40, #51.
- #59
  M2 architecture review
  Size S. Milestone M2. Blocked by: #53, #54, #56,
  #57, #58.
- #60
  Command /vacant preview
  Size S. Milestone M2. Blocked by: #50, #55.
- #103
  Archive or lock posts of jobs that are gone
  Size S. Milestone M6. Blocked by: #101.
- #105
  English locale bundle completeness and switch
  Size S. Milestone M6. Blocked by: #101.
- #108
  Edit the forum post when a job changes
  Size S. Milestone M6. Blocked by: #101.
