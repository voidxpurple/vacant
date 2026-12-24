# ADR-007: scraping and source policy

Status: accepted
Date: 2026-12-12

Note, 2026-12-23: the maintainer raised the short summary from 300 to 1500
UTF-16 units (R-001 of `specs/003-job-model/spec.md`). A posting of up to
that length is therefore held whole as the summary, and the rest of a longer
one is not stored. Section 7, the checklist and the consequences say so.

Note, 2026-12-24: ADR-021 amends the last rule of section 3, criterion 1 of
section 9 and the checklist of section 10. A source whose terms are silent is
accepted when robots.txt allows it, a public path exists and no published
text forbids automated reading or reuse.

## Question

What rules must every source follow? The policy covers robots.txt, the
terms of use, the default rate limit, the User-Agent, conditional requests
and caching, what the bot stores, and what to do when a site asks to stop.
It also gives the criteria to accept a source and a checklist that the
source ADRs (ADR-009 to ADR-014) use. This is not legal advice: the
maintainers decide, and a doubt about a site means the source is not
implemented.

## Context

R-011 of `specs/005-collect-jobs/spec.md` requires one HTTP client with an
identifying User-Agent, a timeout, a body size limit, robots.txt checks, a
per-host rate limit and conditional requests, and an ADR per source. R-013
limits what is stored. ER-011 and ER-009 of `AGENTS.md` apply to every
source. The shared client (issue #70) and the robots.txt checks with the
rate limiter (issue #71) are built from this ADR.

How the evidence was gathered: the standards below were read in full on
2026-12-12 from the RFC editor, and every claim cites its section. Nothing
comes from memory. The numbers that the standards leave open (rate,
timeout, size) are choices of this project and are marked as such.

## Options

### robots.txt

RFC 9309 defines the protocol [S1]. The points that matter:

- The crawler fetches `/robots.txt` and follows at least five consecutive
  redirects (section 2.3.1.2).
- A 4xx answer means the file is "unavailable" and the crawler MAY access
  any resource (section 2.3.1.3).
- A 5xx answer or a network error means "unreachable" and the crawler MUST
  assume complete disallow (section 2.3.1.4).
- The crawler SHOULD NOT use a cached copy for more than 24 hours, unless
  the file is unreachable (section 2.4).
- The parsing limit MUST be at least 500 KiB (section 2.5).
- The most specific match, the one with the most octets, wins (sections 2.2
  and 5.2).

Option A: follow RFC 9309, with the deliberate exceptions of section 2, for
every host and every request.
Option B: check robots.txt only for HTML pages and skip it for documented
APIs. Option B is rejected: a documented API with terms that allow access
usually has no robots.txt (a 4xx answer, so allowed), but when one exists
the owner wrote it for crawlers like this bot, and ignoring it breaks
ER-011.

### Rate limit

RFC 9309 sets no rate. The project picks a rate that a small site survives
without noticing. Options: 1 request per second per host, 1 request per 5
seconds per host, or only the `Crawl-delay` of the site. `Crawl-delay` is
not part of RFC 9309 [S1], so a site that omits it still needs a default.
One request per second is a common figure for polite crawlers, but this
bot runs a few times a day and gains nothing from speed: a source of 200
jobs finishes in under 17 minutes at 1 request per 5 seconds, which is
inside any collection interval.

### What to store

Option A: store the full text of the posting. Rejected by R-013: it copies
the work of the site, grows the database, and holds personal data that the
bot has no use for. Option B: store the structured fields of R-001 of
`specs/003-job-model/spec.md`, a short summary and the link. This keeps
what the community needs (find the job, open the original) and sends the
traffic back to the source.

## Decision

Every source follows these rules. The shared client (issue #70, issue #71)
enforces the technical ones; the checklist enforces the rest.

### 1. Identity

- The User-Agent is
  `Vacant/<version> (+https://github.com/voidxpurple/vacant)`, where
  `<version>` is the build version, and `dev` when the build has none.
  The URL is the contact page: a site owner opens it and finds the project
  and a way to reach a maintainer [S2, section 10.1.5].
- The URL lives in one constant of the code, so that renaming the
  repository or the organization changes one line and must update that
  constant.
- The robots.txt product token is `Vacant`.
- The client never sends another User-Agent, never rotates it and never
  uses proxies or other means to hide the origin of the requests.

### 2. robots.txt

- Before the first request to a host, and again when the cached copy is
  24 hours old, the client fetches `/robots.txt` of that host and follows up
  to five redirects [S1].
- A 4xx answer allows all paths, except 429, 401 and 403. A 5xx answer, a
  429, a 401, a 403, more than five redirects, a network error or a timeout
  means the file is unreachable: all paths are disallowed until a later
  fetch succeeds (the client retries the file at the next run, not in a
  loop) [S1].
- This is stricter than RFC 9309 on purpose. The RFC does not name 429, 401
  and 403 and treats every 4xx as unavailable, but a refusal or a rate
  limit on robots.txt is the site asking the bot to stop. A `Retry-After`
  on a 429 of robots.txt is still obeyed (section 6).
- The client reads at most 512 KiB of the file [S1] and matches the group of
  the token `Vacant`, or the `*` group when there is none, with the longest
  match winning [S1].
- A disallowed path is never requested, and the result is a typed error
  that the source reports as "blocked by robots.txt". It is not retried.
- The check runs for every request, including a documented API, on the host
  of that request.

### 3. Terms of use

- Every source ADR records the terms page (URL and access date) and quotes
  the sentence that decides. A source whose terms forbid automated access,
  scraping or reuse of the content is not implemented (R-011).
- A route the site offers on purpose (a public API, a feed, an export with a
  stated license) is preferred over reading pages.
- No login, no account, no API key obtained by a form that the bot fills
  and no bypass of any access control. A key that the site issues to
  developers for this use is allowed when its terms allow it, and its value
  lives only in the configuration, never in the repository (ER-009).
- When the terms are unclear, silent or contradict the robots.txt, the
  source is not implemented until a maintainer decides and records it in
  the source ADR.

### 4. Rate limit and limits of the client

Politeness limits protect the site:

| Limit | Default | Notes |
| --- | --- | --- |
| Requests per host | 1 per 5 seconds | Concurrency 1 per host |
| `Crawl-delay` | Larger of 5 s and value | Above 60 s: not collected |
| Collection interval | At least 1 hour per source | Set per source in R-035 |
| Redirect hops | Each one checked | Each hop obeys robots.txt, rate |

Protection limits protect the bot:

| Limit | Default | Notes |
| --- | --- | --- |
| Request timeout | 15 seconds | The whole request, body included |
| Body size | 2 MiB per response | Read stops at the limit |
| Redirect cap | At most 5 | More ends the request |

- The limit is per host, not per source: two sources on one host share it.
- A response over the body limit is an error, not a truncated page.
- The values are defaults in the configuration of the client.
- A source ADR may lower a politeness limit and may never raise it without
  the written permission of the site, quoted in the ADR.
- A source ADR may lower a protection limit, and may raise it with
  evidence, for example the documented size of the answer of the public
  API of the site itself, plus one sentence of justification.

### 5. Conditional requests and caching

- For every URL that the client fetches more than once, it keeps the `ETag`
  and `Last-Modified` of the last good answer and sends `If-None-Match` and
  `If-Modified-Since` on the next request [S2, section 13.1].
- A `304 Not Modified` answer counts as "no new data": the source returns
  nothing and the run is not an error [S2].
- The client sends `Accept-Encoding` for compressed answers and reads the
  decoded body under the same size limit.
- The client keeps no copy of a page between runs. Only the validators
  (`ETag`, `Last-Modified`) are kept. Where they live is decided with the
  storage in ADR-006; until then they are kept in memory and a restart
  costs one full request per URL.

### 6. Failures and backoff

- `429 Too Many Requests` and `503 Service Unavailable` with a
  `Retry-After` header, a delay in seconds or an HTTP date: the client
  never sleeps. The run of that source for that host ends, and no request
  goes to that host until the stated time has passed [S2, section 10.2.3]
  [S3].
- Without `Retry-After`, the wait starts at 1 minute, doubles on each
  consecutive failure with jitter, and stops at 1 hour (this matches the
  per-source backoff of R-035).
- `403 Forbidden` or `401 Unauthorized` on a path that robots.txt allowed
  means the site refuses the bot. A single one only ends the run of that
  source. After three consecutive runs with this answer, the bot pauses the
  source by itself until a maintainer reviews it, and that opens the
  procedure of section 8.
- Other 4xx answers are not retried. A 5xx answer is retried at the next
  run, not inside the same run.
- A failing source never stops the other sources (R-010).

### 7. What is stored

Stored per job, and nothing else of the posting:

| Group | Fields |
| --- | --- |
| Identity | Source name, source URL, optional apply link |
| Job | Title, company, contract type, work model, area, level |
| Pay and place | Salary (minor units and currency), country |
| Language | Posting language, stack languages |
| Time | Published date, collection time |
| Summary | Short summary, at most 1500 UTF-16 units, cut by the extractor |
| Bookkeeping | Fingerprint, state, forum thread id, rejection reason code |

- The fields and bounds are those of R-001 of
  `specs/003-job-model/spec.md`. This ADR adds no field.
- A posting of up to 1500 UTF-16 units is stored whole, as the summary. Of a
  longer one, only the summary is stored and the rest is dropped (R-013).
- No other copy of the posting is kept: its full text beyond the summary,
  its HTML, a screenshot, the company logo and any other copy of the page are
  not stored, not logged and not kept in a fixture of real data (ER-009,
  R-013).
- Personal data is not stored: no name, e-mail, phone or profile link of a
  recruiter, a poster or a candidate. An extractor that meets one drops it
  before it builds the candidate.
- The apply link and the source URL are stored without tracking parameters
  (R-001), so every post links back to the original.
- Logs carry the source name, the fingerprint and counts, never the text of
  a posting (R-010).
- Test fixtures are small, written or edited by hand from the shape of the
  source, and contain no real personal data (R-020, ER-009).

### 8. When a site asks to stop

A request to stop is any of: a `Disallow` for the bot in robots.txt, a
change of the terms that forbids the use, a message from the owner, three
consecutive runs of a source with `401` or `403` on an allowed path (section
6), a `429` that does not end or a legal notice. The criterion for "does
not end" is defined by ADR-015 (the scheduler) and by R-035, not here.

1. No further request goes to the host. For three consecutive runs with
   `401` or `403` the bot has already paused the source by itself. In every
   case a maintainer then disables the source in the configuration, and the
   disabling is a commit, not a promise.
2. A maintainer is told in the repository (an issue) and decides the rest:
   whether to delete the data already stored from that source and whether
   to answer the owner. Deleting stored data on request is the default.
3. The source ADR is superseded by a new one that records the date, the
   request and the decision (ADR rules: an accepted ADR is not edited).
4. The bot does not retry later "to check", does not change its identity and
   does not look for another route to the same content. Re-enabling needs a
   new ADR with the written permission of the site.

### 9. Criteria to accept a source

A source is accepted only when all of these are true. One "no" rejects it.

1. The terms allow automated access to the content, or a public API or feed
   exists for this use, and the ADR quotes the proof.
2. robots.txt allows the paths that the adapter needs for the token
   `Vacant`, or the host has none.
3. The access method needs no login, no bypass and no CAPTCHA.
4. The data is public job information, and the adapter can build the fields
   of section 7 keeping no more of the posting than the summary.
5. The default limits of section 4 are enough, and a full collection fits
   in the interval at that rate.
6. A maintainer can describe a way to stop the source quickly (section 8).
7. The source adds jobs that are open to the community in the scope of
   `specs/003-job-model/spec.md` (country and language policy).

### 10. Checklist for a new source

A contributor fills this in the source ADR, in about ten minutes. Each line
has a yes, a no or a "not known", and "not known" counts as no.

```text
Source:            <name>
Host(s):           <hosts the adapter calls>
Access date:       <YYYY-MM-DD>

Terms
[ ] Terms page found: <URL>
[ ] Quote that allows or forbids automated access: "<sentence>"
[ ] Public API, feed or export exists: <URL or none>
[ ] No login, key form or bypass is needed

robots.txt
[ ] Fetched <host>/robots.txt on the access date: <status>
[ ] Paths needed by the adapter are allowed for "Vacant": <paths>
[ ] Crawl-delay: <value or none> (above 60 s: stop)

Collection
[ ] Requests per run, at 1 per 5 s, fit the interval: <count>
[ ] Responses fit the 2 MiB limit, or the ADR raises it with evidence
    and one sentence of justification: <size, source of the size>
[ ] Responses give ETag or Last-Modified: <yes/no>
[ ] Fields of section 7 can be filled, keeping at most 1500 units of text
[ ] No personal data is read, or it is dropped by the extractor
[ ] Fixture is hand-written, with no personal data

Decision
[ ] Accepted / Rejected, with the one sentence that decided it
[ ] How to stop the source: <config switch>
```

A source that fails a line in Terms or robots.txt is rejected, and the ADR
still records the rejection, because that record is the answer to the next
person who asks about the same source (R-012).

## Consequences

- **Easier.** One policy for every source: the HTTP client (issue #70) and
  the robots.txt and rate limiter (issue #71) take their defaults from the
  table of section 4, and a source ADR is a filled checklist.
- **Harder.** The 5 second rate makes a large source slow, and a source that
  needs more is not accepted without the written permission of its owner.
  A source that needs a bigger body or a longer timeout can get it with
  evidence in its ADR, but a politeness limit never rises without that
  permission. A 5xx, 429, 401 or 403 on robots.txt blocks a host until the
  next good fetch, which can pause a source on a site outage.
- **Stored data.** The summary of at most 1500 units and the link are all
  that remain of the text of a posting. A posting up to that length is
  therefore kept whole, and of a longer one a job whose source later
  disappears shows only the beginning. Deleting a source's data on request is
  possible because every row carries the source name.
- **To watch.** `Crawl-delay` is outside RFC 9309, so it is honored as a
  courtesy and its handling may differ between sites. The numbers (5 s,
  15 s, 2 MiB, 1 h) are choices of this project, not standards. The
  protection limits (timeout, body size, redirect cap) are raised per
  source with evidence in the source ADR; the politeness limits change only
  by a new ADR if real sources show they do not fit. The handling of
  429, 401 and 403 on robots.txt is stricter than RFC 9309, and a site
  that answers so by mistake stays blocked until it answers well. Until
  ADR-015 defines when a 429 does not end, a maintainer judges it.
- **Spec.** `specs/005-collect-jobs/spec.md` lists ADR-007 as a planned
  decision and needs no change. This ADR proposes no edit to a protected
  file.

## Sources

Accessed 2026-12-12.

- S1: RFC 9309, Robots Exclusion Protocol, sections 2.2, 2.3.1.2 to 2.3.1.4,
  2.4, 2.5 and 5.2: <https://www.rfc-editor.org/rfc/rfc9309>
- S2: RFC 9110, HTTP Semantics, sections 10.1.5 (User-Agent), 10.2.3
  (Retry-After) and 13.1 (conditional requests):
  <https://www.rfc-editor.org/rfc/rfc9110>
- S3: RFC 6585, Additional HTTP Status Codes, section 4 (429 Too Many
  Requests): <https://www.rfc-editor.org/rfc/rfc6585>
