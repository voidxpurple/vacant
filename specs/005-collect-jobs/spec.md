# 005: Collect jobs from public sources

> Status: v0 (draft, owner approval pending) | Date: 2026-11-30
> Protected file: changes only in a commit signed by a maintainer.
> Paths that start with `contracts/` are relative to this folder.

## 1. Why

The community finds jobs by hand today. Vacant collects them from public
sources, politely and without breaking any terms. Milestone: M3.

## 2. Scope

- In: TabNews, GitHub, GitLab, LinkedIn and APInfo as candidates, plus other
  global sources that pass the ADR criteria (R-012).
- Out for v1: company career pages (milestone M6).
- Never: scraping that a site forbids in its terms or robots.txt, and storing
  personal data of candidates.

## 3. Collection flow

A source adapter returns `RawJob` values, extractors build a `Candidate`, the
policy (feature 003) accepts or rejects it, the repository drops duplicates,
the publisher (feature 004) posts it, and the repository records the thread
id.

## 4. Requirements

### R-010 — Collection pipeline

- **Requirement:** A run fetches raw jobs from each enabled source, extracts
  fields, applies the policy, drops duplicates, stores the result and
  publishes accepted jobs. A failure in one source never stops the others.
  Every rejection is stored with its reason code.
- **Acceptance:** Given three fake sources where one fails, then the other two
  are processed and the failure is logged and counted.

### R-011 — Source etiquette

- **Requirement:** All source access goes through one HTTP client that sets an
  identifying User-Agent, a timeout, a body size limit, robots.txt checks, a
  per-host rate limit and conditional requests. Each source has an ADR with
  its terms, access method and decision. A source whose terms forbid
  automated access is not implemented.
- **Acceptance:** Given a path disallowed by robots.txt, then the client
  makes no request. Given two requests to one host, then the second waits for
  the rate limit.

### R-012 — Sources for v1

- **Requirement:** Candidates are TabNews, GitHub, GitLab, LinkedIn and
  APInfo, plus other global sources that pass the ADR criteria. Each is a
  spike first; the result decides if an adapter is built. LinkedIn is
  expected to be rejected unless its terms allow a route. Company career
  pages are milestone M6.
- **Acceptance:** Given the milestone M3, then every candidate has an ADR with
  a decision, and every accepted source has an adapter with fixture tests.

### R-013 — Persistence

- **Requirement:** The bot stores jobs, fingerprints, forum thread ids and
  rejections. Only structured fields, a short excerpt and the source link are
  kept; the full text of a posting is not stored. The storage technology is
  decided in ADR-006.
- **Acceptance:** Given a restart, then published jobs are not published
  again. Given a stored job, then no field holds the full posting text.

### R-035 — Scheduler

- **Requirement:** Collection runs periodically per source, with its own
  interval, jitter and backoff after failures. The scheduler uses the
  injected clock and stops cleanly on shutdown.
- **Acceptance:** Given a fake clock, then two sources with different
  intervals run at their own times, and a failing source backs off.

## 5. Decisions as ADRs

- ADR-006: storage. ADR-007: scraping and source policy.
- ADR-009 to ADR-014: TabNews, GitHub, GitLab, LinkedIn, APInfo, others.
- ADR-015: scheduler.

## 6. Contracts

None yet. Source fixtures live next to the adapters, not here.
