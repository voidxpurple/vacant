# 005: Collect jobs from public sources

> Status: v0 (draft, owner approval pending) | Date: 2026-11-30
> Protected file: changes only in a commit signed by a maintainer.
> Paths that start with `contracts/` are relative to this folder.

## 1. Why

The community finds jobs by hand today. Vacant collects them from public
sources, politely and without breaking any terms. Milestone: M3.

## 2. Scope

- In: TabNews, GitHub, GitLab, LinkedIn and APInfo as candidates, plus other
  sources, national or international, that pass the ADR criteria
  (R-012).
- Out for v1: company career pages (milestone M6).
- Never: scraping that a site forbids in its terms or robots.txt, and storing
  personal data of candidates.

## 3. Collection flow

A source adapter returns `RawJob` values, extractors build a `Candidate`, the
policy (feature 003) accepts or rejects it, the repository drops duplicates
(jobs already published), `PublishJob` (feature 004) saves the job as
pending, posts it and records the thread id, which makes it published.

## 4. Requirements

### R-010 — Collection pipeline

- **Requirement:** A run fetches raw jobs from each enabled source, extracts
  fields, applies the policy, drops duplicates, stores the result and
  publishes accepted jobs. A failure in one source never stops the others.
  Every rejection is stored with its reason code.
- **Rejections stored once:** A rejection is stored with the source name, the
  source link and the reason code. When a rejection with the same three
  values is already stored, it is updated, so its time becomes the time of
  the new rejection, and no new row is added. A posting rejected later for
  another reason is a new row.
- **Acceptance:** Given three fake sources where one fails, then the other two
  are processed and the failure is logged and counted.
- **Acceptance of the rejections:** Given a posting rejected in two runs for
  the same reason, then one row is stored, with the time of the second run.
  Given a posting rejected for a different reason after the source changed
  it, then the new rejection is a new row, and the first row stays.
- **Order of saving and publishing:** `PublishJob` (feature 004) owns the
  order; `CollectJobs` only decides whether an accepted job is a duplicate,
  then hands it over. For a job that is not `published` (R-009 of
  `specs/003-job-model/spec.md`), `PublishJob` runs three steps in this
  order: save the job as `pending` (saving a job that is already `pending`
  changes nothing and succeeds), publish it, then record the thread id with
  `RecordThread`, the one operation that moves a job from `pending` to
  `published`.
- **Failure:** When the publish fails, the job stays `pending`, the error is
  returned and counted as a publish failure, separate from the failures of
  the source (fetch or extraction), so a Discord outage never counts against
  the source or triggers its backoff, and no other job or source stops. When
  recording the thread id fails after a publish, the job also stays
  `pending`, and the log names the thread id so a maintainer can remove the
  extra post. A `pending` job is published again when a later run collects
  it again from a source; there is no retry loop inside a run. Limitation: a
  job that no source lists any more stays `pending`, and republishing such
  jobs from the repository is out of scope. A run that finds a `pending` job
  logs one line at level info with the fingerprint and the source name, and
  no text of the posting.
- **Discarded:** Publish first and save after: a failed save leaves a post
  with no record, so every run posts the job again. One transaction around
  both: Discord is not transactional, so a transaction cannot undo a post.
- **Acceptance of the order:** Given a job whose first publish fails, then
  the first run reports a failure and the job is `pending`. Given the next
  run, with the publisher working, then it publishes the job, records the
  thread id and counts it as published, not as a duplicate. Given a third
  run, then it reports the job as a duplicate and publishes nothing.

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
  APInfo, plus other sources, national or international, that pass the ADR
  criteria. Each is a spike first; the result decides if an adapter is
  built. LinkedIn is expected to be rejected unless its terms allow a route.
  Company career pages are milestone M6.
- **Acceptance:** Given the milestone M3, then every candidate has an ADR with
  a decision, and every accepted source has an adapter with fixture tests.
  Given a source that lists only Brazilian jobs and one that lists jobs from
  many countries, then both are candidates and each passes or fails by the
  same ADR criteria.

### R-013 — Persistence

- **Requirement:** The bot stores jobs, fingerprints, forum thread ids and
  rejections. Only structured fields, a short excerpt and the source link are
  kept; the full text of a posting is not stored. The storage technology is
  decided in ADR-006.
- **Acceptance:** Given a restart, then published jobs are not published
  again. Given a stored job, then no field holds the full posting text.

### R-039 — Jobs that are gone

- **Requirement:** A job is gone when it is no longer open at its source.
  The adapter of each source declares in code, through the `JobSource`
  port, exactly one way to tell and one action for the post (R-040 of
  `specs/004-publish-jobs/spec.md`), and the ADR of the source records the
  same. A source that declares nothing never makes a job gone.
- **Gone by status:** the source says the job is closed or expired. A status
  the source does not document, or that the bot does not know, does not make
  a job gone. A job that only left a time window of the source (for example
  a listing of recent jobs) is not gone.
- **Gone by absence:** the job was missing from N consecutive successful
  collections of that source. N is the setting `GONE_AFTER_MISSED_RUNS`
  (R-016 of `specs/002-foundations/spec.md`, default 3). A failed collection
  does not count and does not reset the count. A collection that lists the
  job resets the count to zero. A source declares this way only when one
  successful collection lists every job that is open at the source.
- **After the job is gone:** the job stays in storage, marked gone with the
  time from the injected clock. It is never published again, whatever the
  source lists later: a source that lists a gone job as open again changes
  nothing, and the job stays gone. A job that was `pending` and never had a
  post becomes gone with no action on any post. A post of a job that is not
  gone is never touched.
- **Acceptance:**
  - Given a source that declares gone by status and says a job is closed or
    expired, then the job is gone.
  - Given a job whose status the source does not document, then it is not
    gone.
  - Given a job that left the time window of its source, then it is not
    gone.
  - Given a source that declares nothing and a job missing from ten
    successful collections, then it is not gone.
  - Given a source that declares gone by absence with N of 3, when a job is
    missing from two successful collections, then it is not gone, and when
    it is missing from a third one in a row, then it is gone.
  - Given N of 3, a job missing from two collections, then one failed
    collection, then a third missing one, then the job is gone only after
    that third missing collection, because the failed one did not count.
  - Given N of 3, a job missing from two collections, then a collection that
    lists it, then two missing ones, then it is not gone.
  - Given a gone job that a source lists as open again, then it stays gone
    and no post is created.
  - Given a restart after a job became gone, then it is still gone with the
    same time.

### R-035 — Scheduler

- **Requirement:** Collection runs periodically per source, with its own
  interval, jitter and backoff after failures. The scheduler uses the
  injected clock and stops cleanly on shutdown. It runs one source at a
  time, as ADR-015 decides.
- **Interval:** the adapter of each source declares its interval in code,
  through the `JobSource` port, with the other settings of its source (as
  for R-039), and the ADR of the source records the same. No setting or
  environment variable changes it. A source that declares none gets the
  default of 1 hour. An interval below 1 hour, the minimum of ADR-007, is
  an error when the scheduler starts, and the bot does not start.
- **Jitter:** each delay gets a jitter drawn by the injected random
  function, where `J` is 10% of that delay. After a success or a start,
  the delay is the interval and the jitter is uniform in `[0, +J]`, so a
  source is never called faster than its interval. After a failure, the
  delay is the backoff and the jitter is uniform in `[-J, +J]`.
- **Backoff:** a failed collection (a `SourceReport.Err`, from the fetch or
  the extraction) adds one to the count of consecutive failures of the
  source, and the next run is due after `min(base * 2^(count-1), cap)`,
  with a base of 1 minute and a cap of 1 hour, the values of section 6 of
  ADR-007. The cap is never above the largest interval of any source. A
  success sets the count to zero and the source returns to its interval. A
  publish failure (R-010) never counts and never resets the count.
- **First run after a start:** the scheduler keeps nothing in storage. At
  every start, each source waits one interval, with jitter, before its
  first run, and its failure count is zero, so a loop of restarts never
  calls a source faster than its interval. A source that never ran is
  treated the same way: it runs one interval after the start, never at
  once.
- **Longest run:** every request of a run takes at most the 15 second
  timeout of R-011, and the 5 second rate limit only waits after a request
  that took less, so a run takes at most its request count times 15
  seconds, robots.txt fetches included. A `Retry-After` ends the run and
  never makes it wait (ADR-007, section 6). Lever reads 50 jobs per page,
  and each page of a company is one request (ADR-019). The adapter caps a
  company at 10 pages and a run at 200 requests of boards, plus one
  robots.txt fetch for each of the two Lever hosts, so at most 202
  requests and 50 min 30 s, below the interval of 1 hour. A company whose
  board fills 10 pages of 50 jobs, and any company after the run reaches 200
  requests, is an unsuccessful collection and no job of it is marked gone.
- **Order:** when the loop is free, the source with the earliest due time
  runs first; on a tie, the first by name runs first (ADR-015). A source
  due during the run of another waits until that run ends, then runs in
  that order, and its next delay is counted from the end of its own run.

Intervals of the sources with a decision:

| Source | ADR | Interval | Longest run |
| --- | --- | --- | --- |
| GitHub | ADR-010 | 1 hour | 5 requests, 1 min 15 s |
| Jobicy | ADR-014 | 1 hour | 4 requests, 1 min, plus status checks |
| Lever | ADR-019 | 1 hour | 202 requests, 50 min 30 s |

The longest run counts the robots.txt fetch. The Lever figure is the cap
of 200 board requests plus one robots.txt fetch for each of the two hosts,
at most 10 pages per company. The status checks of Jobicy
are not measured; its adapter counts them in the same bound. TabNews,
GitLab, LinkedIn, APInfo and the other rejected or deferred sources have no
adapter and no interval.

- **Acceptance:**
  - Given a fake clock, then two sources with different intervals run at
    their own times, and a failing source backs off.
  - Given a source that declares no interval, then it runs every hour.
  - Given a source that declares an interval of 59 minutes, then the
    scheduler returns an error at start and runs nothing.
  - Given an interval of 1 hour after a success or a start, and a random
    function that returns the lowest value, then the delay is 1 hour;
    given the highest value, then it is 1 hour 6 minutes.
  - Given a first failure, and a random function that returns the lowest
    value, then the delay is 54 seconds; given the highest value, then it
    is 66 seconds.
  - Given a source that fails three times in a row, then its delays are 1,
    2 and 4 minutes, each within 10% jitter either way, and given seven or
    more failures in a row, then the delay is 1 hour within 10% jitter
    either way.
  - Given the sources of the composition root, then the backoff cap is not
    above the largest interval among them.
  - Given a source that fails and then succeeds, then its next delay is its
    interval again.
  - Given a run with a publish failure and no source failure, then the
    count of failures of the source does not change.
  - Given a start, then no source runs before one interval has passed, and
    a source that never ran waits the same.
  - Given sources `b` due at 10:00 and `a` due at 10:05, both waiting while
    a run ends at 10:10, then `b` runs first, because its due time is the
    earliest.
  - Given sources `b` and `a` due at the same time, then `a` runs first,
    because it is the first by name.

## 5. Decisions as ADRs

- ADR-006: storage. ADR-007: scraping and source policy.
- ADR-009 to ADR-014: TabNews, GitHub, GitLab, LinkedIn, APInfo, others.
- ADR-015: scheduler.

## 6. Contracts

None yet. Source fixtures live next to the adapters, not here.
