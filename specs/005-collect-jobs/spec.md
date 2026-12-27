# 005: Collect jobs from public sources

> Status: v0 (approved by the maintainers) | Date: 2026-11-30
> Protected file: changes only in a commit signed by a maintainer.
> Paths that start with `contracts/` are relative to this folder.

## 1. Why

The community finds jobs by hand today. Vacant collects them from public
sources, politely and without breaking any terms. Milestone: M3.

## 2. Scope

- In: TabNews, GitHub, GitLab, LinkedIn and APInfo as candidates, plus other
  sources, national or international, that pass the ADR criteria
  (R-012).
- In: company career boards and pages, each read only from a list under
  `config/` (R-012).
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
  another reason is a new row. Only a new row gives an entry in the log
  forum (R-041 of `specs/004-publish-jobs/spec.md`).
- **Acceptance of the log entry:** Given a rejection stored as a new row,
  then it gives one log entry. Given the same rejection in a later run,
  then it gives none.
- **Acceptance:** Given three fake sources where one fails, then the other two
  are processed and the failure is logged and counted.
- **Acceptance of the rejections:** Given a posting rejected in two runs for
  the same reason, then one row is stored, with the time of the second run.
  Given a posting rejected for a different reason after the source changed
  it, then the new rejection is a new row, and the first row stays.
- **Order of saving and publishing:** `CollectJobs` decides whether an
  accepted job is a duplicate and saves every accepted job that is neither
  `published` nor `listed` as `pending` before the cap is applied (see Cap
  per run), then hands the chosen jobs at or above the forum minimum to
  `PublishJob`
  (feature 004). `PublishJob` owns the order of its own steps and stays safe
  on its own, so it does not rely on that save. For such a job (R-009 of
  `specs/003-job-model/spec.md`), it runs three steps in this order: save
  the job as `pending` (saving a job that is already `pending` changes
  nothing and succeeds), publish it, then record the thread id with
  `RecordThread`, the one operation that moves a job from `pending` to
  `published`.
- **Listed jobs:** a chosen job below the forum minimum (R-045 of
  `specs/004-publish-jobs/spec.md`) is not handed to `PublishJob`. It moves
  from `pending` to `listed`, and its direct messages are queued in the same
  storage operation. A `listed` job is not a candidate.
- **Failure:** When the publish fails, the job stays `pending`, the error is
  returned and counted as a publish failure, separate from the failures of
  the source (fetch or extraction), so a Discord outage never counts against
  the source or triggers its backoff, and no other job or source stops. When
  recording the thread id fails after a publish, the job also stays
  `pending`, the process keeps the thread id in memory, and the log names it
  so a maintainer can find the post if the bot restarts (see Thread id not
  recorded). A `pending` job with no post is published again when a later
  run collects it again from a source or, when the source does not return
  it, from the repository (see Pending jobs); there is no retry loop inside
  a run. A run that finds a `pending` job logs one line at level info with
  the fingerprint and the source name, and no text of the posting.
- **Discarded:** Publish first and save after: a failed save leaves a post
  with no record, so every run posts the job again. One transaction around
  both: Discord is not transactional, so a transaction cannot undo a post.
- **Acceptance of the order:** Given a job whose first publish fails, then
  the first run reports a failure and the job is `pending`. Given the next
  run, with the publisher working, then it publishes the job, records the
  thread id and counts it as published, not as a duplicate. Given a third
  run, then it reports the job as a duplicate and publishes nothing.
- **Age limit:** A job is too old when its published date, the `published_at`
  of the job as the source gives it, is more than 30 days before the time of
  the run, read from the injected clock. A job published exactly 30 days
  before is not too old. The age is never counted from the time the bot
  first saw the job. A too old job is rejected with the reason code
  `too-old`, stored once as in Rejections stored once, and never published.
  The limit applies only to a job that is neither `published` nor `listed`:
  such a job is a duplicate, and its post is never touched by the age.
- **Stale postings:** A GitHub issue that has the label `Stale` is rejected
  with the reason code `stale`, stored once, and never published. A label of
  another name, or in another case, does not make a job stale. A source that
  has no such label never rejects a job as `stale`.
- **Cap per run:** A run publishes or lists at most 15 jobs for each source,
  the two counted together, so it queues direct messages for at most 15 jobs
  of a source. Each publish or list attempt counts, whether it succeeds or
  fails. The candidates are the accepted jobs that are neither `published`
  nor `listed`: the jobs the source returned
  in this run and the `pending` jobs of that source in the repository, each
  fingerprint once. The age limit is applied first, so a job that is too old
  never uses a place of the cap. The 15 newest candidates by published date
  are chosen; on a tie the lower fingerprint comes first. The chosen jobs
  are then published or listed, in the order of R-038 of
  `specs/004-publish-jobs/spec.md`.
  Before the cap is applied, every candidate is saved as `pending`, chosen
  or not, so a job over the cap is already stored when the run ends. Saving
  a job that is already `pending` changes nothing. A candidate that is not
  chosen stays `pending`, with nothing else stored for it.
- **Pending jobs:** A `pending` job is a candidate in every run of its
  source, from the repository, whether or not the source returns it again.
  Its post is built from the stored fields (R-013), never from the text of
  the posting. A `pending` job keeps the frameworks it was collected with,
  such as Nest.js (R-006 of `specs/003-job-model/spec.md`), so the language
  evaluation of the stored job is the same as in the run that collected it.
  A `pending` job whose source is not enabled is not a candidate. A
  `pending` job that is too old is dropped: it is no longer published, its
  rejection `too-old` is stored once, and a source that returns it later is
  rejected for the same reason. A `pending` job that a source returns later
  with the label `Stale` gets the stored rejection `stale`, and a `pending`
  job that has a stored rejection `stale` is not a candidate. A `pending`
  job that is gone (R-039) is not a candidate. A `pending` job whose thread
  id is waiting to be recorded is not a candidate either.
- **Thread id not recorded:** When a post succeeds and recording its thread
  id fails, the job stays `pending` and the process keeps the thread id in
  memory, with the fingerprint. The job is no longer a candidate to publish.
  Each later run of its source only retries `RecordThread` with the same
  thread id, creates no post, and does not use a place of the cap. The retry
  runs whether or not the source returns the job, and whatever its age or
  label, because the post exists. When it succeeds, the job is `published`
  and the thread id leaves the memory. A second post of the job is possible
  only after a restart of the process, which loses the thread id.
- **One post for one job:** A job is posted at most once per run, because the
  candidates hold each fingerprint once, and a job that the source returns
  and the repository holds as `pending` is one candidate. A published job is
  never a candidate, because only `RecordThread` moves a job to `published`
  and it records the thread id in the same step. A run of a source never
  overlaps another run of the same source (R-035). The one case of a second
  post is the restart described in Thread id not recorded.
- **Acceptance of the limits:**
  - Given a job published 31 days before the run, then it is rejected with
    `too-old`, stored, and not published. Given a job published exactly 30
    days before, then it is accepted. Given a job first seen today but
    published 40 days ago, then it is rejected with `too-old`.
  - Given a GitHub issue labeled `Stale`, then it is rejected with `stale`
    and not published. Given an issue labeled `stale` in lower case, then it
    is not rejected for its label.
  - Given a source that returns 20 new accepted jobs, then 15 are published,
    the 15 newest by published date, and 5 stay `pending`. Given two jobs
    with the same published date, then the one with the lower fingerprint is
    chosen first.
  - Given the 15 chosen jobs, then their posts follow R-038, not the order
    of the published dates.
  - Given a source that returns 20 new accepted jobs below the forum
    minimum, then 15 are `listed` and queue direct messages, and 5 stay
    `pending`, queue none and are listed by a later run. Given 10 such jobs
    and 10 at or above the minimum, then the 15 newest of the 20 are
    published or listed.
  - Given 5 `pending` jobs in the repository and a source that returns none
    of them, when the run happens, then the 5 jobs are published and their
    thread ids are recorded.
  - Given 20 new accepted jobs, when the next run gets none of them back
    from the source, then the 5 left are published.
  - Given a job collected with Nest.js that stays `pending` over the cap,
    when a later run publishes it from the repository, then its language
    evaluation is the same as in the first run, and the job is not
    rejected for its language.
  - Given a `pending` job that the source returns later with the label
    `Stale`, then the rejection `stale` is stored and the job is not
    published. Given a `pending` job with a stored rejection `stale`, when a
    run does not get it back from the source, then it is not a candidate.
  - Given a post that succeeds and recording its thread id that fails and
    then works in a later run, then one post exists, the job is `published`,
    and the later run creates no post.
  - Given a thread id waiting to be recorded and 15 other candidates, then
    the retry does not use a place of the cap and the 15 are published.
  - Given a thread id that failed to be recorded and a restart of the
    process, then the next run may post the job a second time, and only then.
  - Given 20 candidates of which 3 are `pending` and too old, then the 3 are
    dropped, 15 of the 17 left are published and 2 stay `pending`.
  - Given a `pending` job that the source returns again in the same run,
    then one post is created and the thread id is recorded once.
  - Given a published job that the source returns again, then it is a
    duplicate and nothing is posted.
  - Given a publish failure in a run with 15 chosen jobs, then the failed job
    stays `pending`, no sixteenth job is tried in that run, and the next run
    tries it again from the repository.
  - Given a database that already holds published and `pending` jobs when
    this rule is first deployed, then no published job is touched, each
    `pending` job under 30 days old is published by a later run within the
    cap, and each older one is dropped.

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
- **Acceptance:** Given the milestone M3, then every candidate has an ADR with
  a decision, and every accepted source has an adapter with fixture tests.
  Given a source that lists only Brazilian jobs and one that lists jobs from
  many countries, then both are candidates and each passes or fails by the
  same ADR criteria.
- **Company boards and pages:** company career boards of an applicant
  tracking system and company career pages are inside collection (ADR-016).
  R-011 applies to them as to any source. Each adapter has its own list of
  companies under `config/`, which only maintainers change (R-023 of
  `specs/001-governance/spec.md`). An adapter reads only its list and never
  discovers a company by itself.
- **Marked company:** a company with public evidence that it hires in Brazil,
  in Latin America or worldwide follows the normal filters. A company with no
  such evidence may be listed, and its entry is marked. The mark restricts
  only remote jobs. From a marked company, a remote job is kept only when its
  own scope is open to Brazil (R-004 of `specs/003-job-model/spec.md`). Every
  other remote job is rejected with `remote-not-open-to-brazil`, also one
  with no scope in its text and no structured country field, which R-004
  would accept. An onsite or hybrid job is kept in any country, and so is a
  job whose work model is not informed. An adapter that does not read the
  mark takes no marked entry.
- **Adding a company:** a pull request shows that the board or page answers,
  that robots.txt allows the path, that the terms do not forbid automated
  reading and, for an entry with no mark, the hiring evidence. An entry of a
  JSON-LD reader also names the career page and how its job pages are found.
- **Removing a company:** a pull request removes it when the company asks,
  when robots.txt blocks the path, when the terms change to forbid automated
  reading, when the address answers 404 or 410 for three runs in a row, or
  when it yields no acceptable job for 90 days. A job is acceptable when the
  adapter and the policy would take it and the age limit (R-010) does not
  reject it, so for a marked company only a job that the mark lets through
  counts. Section 8 of ADR-007 applies to each product.
- **Acceptance of the company lists:**
  - Given a company that is on no list, then no adapter reads its board or
    page.
  - Given a marked company, when it has a remote job for Latin America, then
    the job is kept.
  - Given a marked company, when it has a remote job for Europe only, or one
    that names no scope and has no structured country field, then the job is
    rejected with `remote-not-open-to-brazil`.
  - Given a marked company, when it has an onsite or hybrid job in Portugal,
    or one with no country, then the job is kept.
  - Given a company with no mark, when it has a remote job that names no
    scope and has no structured country field, then the job is accepted with
    the location not informed (R-004).

### R-013 — Persistence

- **Requirement:** The bot stores jobs, fingerprints, forum thread ids and
  rejections. Only structured fields, the short summary and the source link
  are kept. The summary holds at most 1500 UTF-16 code units (R-001 of
  `specs/003-job-model/spec.md`): a shorter posting is held whole, and the
  rest of a longer one is not stored. No other copy of the posting is kept.
  The storage technology is decided in ADR-006.
- **Backups:** While running, the bot writes a consistent SQLite snapshot
  with `VACUUM INTO` at the times of Snapshot triggers, keeping the newest
  seven snapshots in `backups/` next to the database. When `B2_KEY_ID`,
  `B2_APPLICATION_KEY` and `B2_BUCKET` are set (R-016 of
  `specs/002-foundations/spec.md`), after each snapshot is written the bot
  uploads a copy to the root of that private Backblaze B2 bucket under its
  local file name (`vacant-<UTC time>.db`) over the B2 Native API using the
  Go standard library (ADR-022), unless uploads are blocked (see Blocked
  uploads). An upload failure is logged at level error without credentials,
  Discord user ids or job data, leaves the local snapshot in place and
  never stops the bot. When all three B2 variables are unset, the bot writes
  only local snapshots, restores nothing and logs one warning at level warn
  at start.
- **Empty database:** the bot never takes a snapshot, and so never uploads a
  copy, of a database that has no setup record and no job. So an empty
  database never becomes the newest copy.
- **Snapshot triggers:** the bot takes a snapshot:
  - at start;
  - every 24 hours after the start;
  - after a collection run that stored a new job or published at least one;
  - after a setup record is saved;
  - after a member filter is saved or removed;
  - after a delivery of direct messages that sent at least one;
  - when it receives the signal to stop.
- **Gap between uploads:** two uploads of one process are at least 5 minutes
  apart (a proposal), counted from the start of the last attempt, whether it
  succeeded or failed. A trigger inside that window is held, and the
  snapshot and its upload happen when the window ends. Several triggers held
  in one window give one snapshot. The same gap holds between snapshots when
  nothing is uploaded.
- **Signal to stop:** its snapshot and upload are not held. They are a best
  effort that takes at most 8 seconds in total (a proposal). When the bound
  passes, the bot abandons them, logs one line at level error and stops.
- **Bucket and key:** the key can list, read and write the files of that one
  bucket, and cannot delete them (ADR-024). The bot never deletes objects
  from the bucket. A lifecycle rule on the prefix `vacant-` works by the age
  of each copy: a copy is hidden 30 days after its upload and deleted 30
  days after it is hidden (ADR-024). The number of copies does not change
  this.
- **Restore at start:** when the three B2 variables are set and the database
  file does not exist or is empty, the bot restores before it opens the
  database and runs the migrations. Opening creates the file, which would
  hide that it was missing, and the migrations run after the restore bring
  an older copy up to date. A database file with content is never replaced,
  and then the bot restores nothing.
  - The bot lists every copy with the prefix `vacant-`, all pages of the
    listing included, and takes the newest by name that qualifies: SQLite
    opens it, `PRAGMA integrity_check` answers `ok`, and it holds at least
    one setup record or one job.
  - A copy is skipped for the next older one only when it is proven not to
    qualify: SQLite reports that it is not a database or is corrupt,
    `PRAGMA integrity_check` answers other than `ok`, or it holds no setup
    record and no job. Each skipped copy gives one log line at level warn
    with its file name.
  - A copy reaches the path of the database only when it is complete and
    qualifies. No journal file left beside that path is applied to it.
  - When the bucket cannot be listed, a download fails or cannot be written
    to disk, or the check of a downloaded copy gives any other error, the
    restore fails: the bot tries no older copy and leaves no partial or
    temporary file.
  - When no copy qualifies or the restore fails, the bot logs one line at
    level error without credentials, Discord user ids or job data, starts
    with an empty database and does not stop for this.
- **Blocked uploads:** when the restore fails, the bot takes no upload, so
  that a new and almost empty copy never becomes the newest one. Local
  snapshots go on.
  - The block is a file beside the database, named as the database file plus
    `.upload-block` (`vacant.db.upload-block` by default). The bot creates it
    before it opens the database. So the block survives a restart and a new
    setup. No variable holds it.
  - While the file exists, the bot uploads nothing and logs one warning at
    level warn at start that names the file. When the file cannot be
    created, the bot logs one line at level error and uploads nothing until
    it stops.
  - A maintainer releases the block by deleting the file and restarting the
    bot.
  - A restore that succeeds also deletes the file. Because a file with
    content is never replaced, a maintainer who wants the restore to run
    again removes the database file and restarts the bot.
  - A listing that succeeds and holds no copy that qualifies, with no failed
    download or check, creates no block, so a new bucket receives its first
    copy. It does not delete an existing block.
- **Acceptance:** Given a restart, then published and listed jobs are not
  published or listed again. Given a posting longer than the bound of the
  summary, then no field holds its full text.
  - Given a database with a setup record or a job, when the bot starts, then
    a local snapshot is written at start and again 24 hours later, and only
    the newest seven are kept.
  - Given a new snapshot, B2 configured and no block, then a copy is uploaded
    to the root of the bucket under its local name (`vacant-<UTC time>.db`)
    over the B2 Native API (tested against a local test server, R-020).
  - Given an upload failure, then an error is logged without credentials,
    Discord user ids or job data, the local snapshot stays and the bot keeps
    running.
  - Given B2 unset at start, then local snapshots still run, nothing is
    restored and one warning is logged at start.
  - Given a database with no setup record and no job, when any trigger
    happens, then no snapshot is written and nothing is uploaded.
- **Acceptance of the triggers**, each with a fake clock and a fake bucket,
  on a database that has data and more than 5 minutes after the last upload:
  - Given a collection run that stored a new job, or one that published a
    job, when it ends, then one copy is uploaded.
  - Given a collection run that stored and published nothing, when it ends,
    then no snapshot is taken.
  - Given a setup record or a member filter, when it is saved, then one copy
    is uploaded.
  - Given a member filter, when it is removed, then one copy is uploaded.
  - Given a delivery of direct messages that sent at least one, when it ends,
    then one copy is uploaded.
  - Given an upload at 10:00 and two triggers at 10:01 and 10:03, then
    nothing is uploaded before 10:05, and one copy is uploaded at 10:05.
  - Given an upload that failed at 10:00 and a trigger at 10:01, then the
    next attempt is at 10:05.
  - Given an upload at 10:00 and the signal to stop at 10:01, then a copy is
    uploaded at 10:01.
  - Given a bucket that does not answer, when the signal to stop arrives and
    8 seconds pass on the clock, then the bot logs one error and stops.
- **Acceptance of the restore**, each with a fake bucket:
  - Given no database file, or an empty one, and copies that qualify, when
    the bot starts, then the newest by name is at the path of the database
    before the migrations run.
  - Given a copy made with an older schema, when it is restored, then the
    migrations bring it up to date and its data stays.
  - Given a database file with content, when the bot starts, then the bucket
    is not listed and the file is not replaced.
  - Given a newest copy that is not a database, is corrupt, fails the
    integrity check, or has no setup record and no job, and an older one that
    qualifies, then one warn line names the newest and the older one is
    restored.
  - Given any other error while a downloaded copy is checked, then no older
    copy is tried, one error is logged, no partial or temporary file is left,
    the bot starts empty and the block is created.
  - Given more copies than one page of the listing holds, then the newest of
    all of them is restored.
  - Given a listing that succeeds with no copies, or with none that
    qualifies, then one error is logged, the bot starts empty and no block is
    created. When a setup record is then saved, a copy is uploaded.
  - Given a listing or a download that fails, then one error is logged
    without credentials, no partial file is at the path of the database, the
    bot starts empty and the block is created.
  - Given a block, when the bot restarts, a new setup record is saved and a
    job is published, then nothing is uploaded and local snapshots are
    written.
  - Given a block whose file a maintainer deleted, when the bot restarts,
    then uploads happen again.
  - Given a block, no database file and a restore that succeeds, then the
    block is deleted and uploads happen.
  - Given a block, no database file and a listing with no copy that
    qualifies, then the block stays.
  - Given any of these cases, then the bot deletes no object of the bucket.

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
- **Gone by expiry date:** this applies besides the declared way, to a source
  that declares one. When the source gives an expiry date for a job, the bot
  stores it, and a later listing with another date replaces it. A listing
  with no date keeps the stored one. In a run whose fetch succeeded, a stored
  job whose expiry date is not after the time of the injected clock is gone,
  whether or not the source lists it, with the post action that the source
  declares. A `pending` job whose expiry date has passed is not a candidate.
  A job with no expiry date is not affected.
- **After the job is gone:** the job stays in storage, marked gone with the
  time from the injected clock. It is never published again, whatever the
  source lists later: a source that lists a gone job as open again changes
  nothing, and the job stays gone. A job that was `pending` or `listed` and
  never had a post becomes gone with no action on any post. A post of a job
  that is not gone is never touched.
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
  - Given a stored job whose expiry date has passed and that the source no
    longer lists, when a run fetches the source, then the job is gone, with
    the post action that the source declares.
  - Given a stored job with an expiry date and a later listing with a later
    date, when the first date passes, then the job is not gone.
  - Given a job with no expiry date, then nothing changes.
  - Given a failed fetch after the expiry date, then the job is not gone.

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
  function, where `J` is 10% of that delay. After a success, the delay is
  the interval and the jitter is uniform in `[0, +J]`, so a source is
  never called faster than its interval. After a failure, the delay is
  the backoff and the jitter is uniform in `[-J, +J]`. No jitter is added
  to the first run after a start.
- **Backoff:** a failed collection (a `SourceReport.Err`, from the fetch or
  the extraction) adds one to the count of consecutive failures of the
  source, and the next run is due after `min(base * 2^(count-1), cap)`,
  with a base of 1 minute and a cap of 1 hour, the values of section 6 of
  ADR-007. The cap is never above the largest interval of any source. A
  success sets the count to zero and the source returns to its interval. A
  publish failure (R-010) never counts and never resets the count.
- **Last run record:** the bot keeps one moment for each source in its
  database. It records the moment a run starts, before the first request
  of the run, and records again the moment the run ends, whether it
  succeeded or failed. The later moment replaces the earlier one. So a run
  cut short by a stop leaves the moment it started, and still counts for
  the interval. The record lives in the same database as the jobs, so when
  the database is lost, every source runs at start.
- **First run after a start:** the first run of a source is due at the
  moment of its record plus its interval. A due moment that is not after
  the time of the start is kept as it is, and the source is due at once.
  A source with no record is due at once too, and its due moment is before
  that of every source that has a record. So the order below runs the
  sources with no record first, then the most overdue one. A record later
  than the time of the start counts as a record made at the start. The
  count of failures is not stored: it is zero at every start. So a restart
  never makes a source be called sooner than its interval after its
  previous run ended, or after it started when a stop cut it short, and a
  loop of restarts never calls it faster than that. The backoff applies
  only between runs of the same process.
- **Longest run:** every request of a run takes at most the 15 second
  timeout of R-011, and the 5 second rate limit only waits after a request
  that took less, so a run takes at most its request count times 15
  seconds, robots.txt fetches included. A `Retry-After` ends the run and
  never makes it wait (ADR-007, section 6). Lever reads 50 jobs per page,
  and each page of a company is one request (ADR-019). The adapter caps a
  company at 40 pages and a run at 200 requests of boards, plus one
  robots.txt fetch for each of the two Lever hosts, so at most 202
  requests and 50 min 30 s, below the interval of 1 hour. A company whose
  board fills 40 pages of 50 jobs, and any company after the run reaches 200
  requests, is an unsuccessful collection and no job of it is marked gone.
- **Order:** when the loop is free, the source with the earliest due time
  runs first; on a tie, the first by name runs first (ADR-015). A source
  due during the run of another waits until that run ends, then runs in
  that order, and its next delay is counted from the end of its own run.

Intervals of the sources with a decision:

| Source | ADR | Interval | Longest run |
| --- | --- | --- | --- |
| GitHub | ADR-010 | 1 hour | 5 requests, 1 min 15 s |
| Himalayas | ADR-014 | 1 hour | 31 requests, 7 min 45 s |
| Jobicy | ADR-014 | 1 hour | 4 requests, 1 min, plus status checks |
| Lever | ADR-019 | 1 hour | 202 requests, 50 min 30 s |

The longest run counts the robots.txt fetch. The Lever figure is the cap
of 200 board requests plus one robots.txt fetch for each of the two hosts,
at most 40 pages per company. The status checks of Jobicy
are not measured; its adapter counts them in the same bound. TabNews,
GitLab, LinkedIn, APInfo and the other rejected or deferred sources have no
adapter and no interval.

- **Acceptance:**
  - Given a fake clock, then two sources with different intervals run at
    their own times, and a failing source backs off.
  - Given a source that declares no interval, then it runs every hour.
  - Given a source that declares an interval of 59 minutes, then the
    scheduler returns an error at start and runs nothing.
  - Given an interval of 1 hour after a success, and a random function
    that returns the lowest value, then the delay is 1 hour; given the
    highest value, then it is 1 hour 6 minutes.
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
  - Given a run that starts at 09:55, then the record of the source is
    09:55 before its first request. Given that the run ends at 10:00 with
    success, then the record is 10:00. Given that it ends at 10:00 with a
    failure, then the record is 10:00 too.
  - Given a run that starts at 09:55 and is cut short by a stop, and a
    start at 10:10, with an interval of 1 hour, then the record is 09:55
    and the first run is at 10:55.
  - Given a clock at 10:00, an interval of 1 hour and no record, when the
    scheduler starts, then the first run is at 10:00.
  - Given a clock at 10:00, an interval of 1 hour and a record at 09:50,
    and a random function that returns the highest value, then the first
    run is at 10:50.
  - Given a clock at 10:00, an interval of 1 hour and a record at 09:00,
    then the first run is at 10:00. Given a record at 07:00, then the due
    moment is 08:00, the first run is at 10:00, and it runs once.
  - Given a clock at 10:00, intervals of 1 hour, `a` with a record at
    08:30 and `b` with a record at 07:00, then `b` runs first and `a` runs
    when the run of `b` ends.
  - Given a clock at 10:00, `a` with a record at 05:00 and `b` with no
    record, then `b` runs first.
  - Given a clock at 10:00, an interval of 1 hour and a record at 12:00,
    then the first run is at 11:00.
  - Given sources `b` and `a` with no record, then `a` runs at the start
    and `b` runs when the run of `a` ends.
  - Given a source that failed three times in a row and a restart, when it
    fails again, then its delay is 1 minute within 10% jitter either way.
  - Given a clock at 10:00 and a record at 09:50 of a failed run, with an
    interval of 1 hour, then the first run is at 10:50.
  - Given restarts at 10:10 and 10:20 after a run that ended at 10:00,
    with an interval of 1 hour, then the source is not called before
    11:00.
  - Given a database with no records, when the scheduler starts, then
    every source is due at once.
  - Given sources `b` due at 10:00 and `a` due at 10:05, both waiting while
    a run ends at 10:10, then `b` runs first, because its due time is the
    earliest.
  - Given sources `b` and `a` due at the same time, then `a` runs first,
    because it is the first by name.

## 5. Decisions as ADRs

- ADR-006: storage. ADR-007: scraping and source policy.
- ADR-009 to ADR-014: TabNews, GitHub, GitLab, LinkedIn, APInfo, others.
- ADR-015: scheduler.
- ADR-022: off-host backup destination.
- ADR-024: backup key that can restore.

## 6. Contracts

None yet. Source fixtures live next to the adapters, not here.
