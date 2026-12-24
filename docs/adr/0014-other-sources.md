# ADR-014: other global job sources worth adding

Status: accepted
Date: 2026-12-12

Note, 2026-12-12: the maintainer decided to build the Himalayas adapter.

Note, 2026-12-12: salary is optional in the job model, so the adapter for We
Work Remotely, deferred for its missing salary, is built. It declares no way
to tell a job is gone, because the feed lists only the latest 100 items.

Note, 2026-12-22: to meet the API terms of Himalayas, its adapter keeps the
`applicationLink` unchanged, and a stored job is gone when its `expiryDate`
passes, even if the search no longer lists it (R-039 of
`specs/005-collect-jobs/spec.md`).

Note, 2026-12-23: the maintainer raised the short summary to 1500 UTF-16
units (ADR-007), so item 3 of the Jobicy source cuts the excerpt there. The
source still uses the excerpt and not the description.

Note, 2026-12-24: item 8 of the Jobicy source is built for every stored open
job, also when the feed answers 304. The status endpoint takes only ids, up
to 100 in a request [S3], and the id of a stored job is read from its URL,
for example `/jobs/171168-infrastructure-engineer-7`. All 10 jobs of a sample
taken on this date have that form, but the documentation does not promise it.
So a feed with a job whose URL does not hold its id is a failed collection,
because the bot could never ask about that job again.

Note, 2026-12-24: the Himalayas adapter reads the browse feed `/jobs/api` and
follows `cursor`, no longer the search with `country=BR&page=`, which
robots.txt blocked with `Disallow: /jobs*&page=`. On this date the file also
has `Allow: /jobs/api/*page=`, a longer match that allows the search again.
The adapter stays on the feed, which both versions of the file allow.

- **Filter.** The feed has no country filter. The adapter keeps a job with no
  `locationRestrictions` or with one open to Brazil and drops the others, as
  the search did, so they are not stored as rejections.
- **Requests.** At most 30 per run, 1 per 5 seconds, every hour. The feed is
  ordered by most recently updated, 20 jobs a page. In a sample of this date,
  400 jobs covered 2.5 hours and 2000 jobs 21.6 hours, and an answer may come
  from a cache of up to 2 hours. So 30 pages, 600 jobs, cover the hour between
  two runs and the cache. With robots.txt a run takes at most 31 requests, 7
  min 45 s. After a longer stop of the bot, the jobs past page 30 are missed.
- **Yield.** 2 of 100 jobs of the sample were open to Brazil, against 20 of 20
  in the search.
- **Unchanged feed.** The first page is a conditional request only when the
  last run read the feed to its end or limit. After a failed run it is read in
  full, because that run returned no job.

## Question

Which other global sources have an official API or feed, allow reuse, and
publish salary and country? This ADR ranks seven remote-job boards and public
job feeds by the criteria of ADR-007 and proposes one issue per accepted
source. Applicant-tracking systems (ADR-018, ADR-019) and the sources of
ADR-009 to ADR-013 are out of scope. It satisfies R-012 of
`specs/005-collect-jobs/spec.md`. The maintainer wants jobs in any language
that are open to candidates in Brazil, paid in a strong currency when
possible; the model accepts worldwide or regional remote jobs (section
"Country, contract type and language policy" of ADR-010).

## Evidence

Access date: 2026-12-12. Every request was unauthenticated, used the
User-Agent of ADR-007, and was sent at least 5 seconds after the previous
one. No key or account was used (ER-009). Each source was checked in the
order of ADR-007: robots.txt, then terms, then the API or feed
documentation, then one request for a sample. A source stopped at its first
failed gate. Samples are the 30 newest items of the API or feed (the Himalayas
API returns at most 20), counted from structured fields only. No description
was read, nothing is quoted from a posting, and no personal data was kept.

### Result of the gates

| Source | robots.txt | Terms | Access method |
| --- | --- | --- | --- |
| Jobicy | Pass | Allows storing and reuse with credit | Public JSON API |
| Himalayas | Pass | Allows the API; one clause unclear | Public JSON API |
| Remote OK | Pass (crawl delay 1 s) | Link back required | Public JSON API |
| We Work Remotely | Pass | Feed free with attribution | RSS feed |
| Arbeitnow | Pass | API allowed, link back | Public JSON API |
| Working Nomads | Pass | No reuse terms found | JSON endpoint, undocumented |
| Remotive | Fail | Not read | Public API (disallowed) |

### Sample of the 30 newest items

"Complete salary" means a figure with a currency and a period in structured
fields, as R-003 requires. "Open to Brazil" means the structured location says
worldwide, Brazil or Latin America.

| Source | Items | Remote | Open to Brazil | Complete salary |
| --- | --- | --- | --- | --- |
| Jobicy, no filter | 30 | 30 | 0 | 16 |
| Jobicy, `geo=latam` | 30 | 30 | 12 | 8 (5 open to Brazil) |
| Himalayas, no filter | 20 | 20 | 0 | 9 |
| Himalayas, `country=BR` | 20 | 20 | 20 | 4 |
| Remote OK | 30 | 30 | 1 (3 not stated) | 0 (10 have a figure) |
| We Work Remotely | 30 | 30 | 29 | 0 |
| Working Nomads | 30 | 30 | 6 | 0 |
| Arbeitnow | 30 | 5 | 0 | 0 |
| Remotive | Not sampled | - | - | - |

Currencies of the complete salaries: all 16 at Jobicy are USD (15 yearly,
1 hourly); at Himalayas, 7 USD and 2 GBP without a filter, and 4 USD with
`country=BR` (annual, hourly and monthly). The Himalayas `country=BR` filter
returns jobs that its own rule treats as open to Brazil; the unfiltered feed
had none. The two Brazil counts that depend on a filter (Jobicy `geo=latam`,
Himalayas `country=BR`) are the realistic yield, since an adapter would use
the filter.

## Options, source by source

### 1. Jobicy: accept

- **Robots.** `jobicy.com/robots.txt` (200) does not disallow `/api/` [S1].
- **Terms.** The Terms of Service say the use of the data is governed by the
  API documentation and Fair Use Guidelines and that users may access,
  store, cache, process, display and integrate API data in personal and
  commercial products, including aggregators; the permission does not extend
  to unauthorized scraping [S2, section 4.7]. The documentation asks to credit
  Jobicy as the source and to keep apply links from the free API pointing to
  the Jobicy pages, and allows storing and redistributing the data. There is
  no fixed retention period, but closed or expired jobs must be marked
  unavailable and excluded from active listings [S3].
- **API.** `GET https://jobicy.com/api/jobs`, no key. Up to 100 jobs per page,
  a cursor, filters `geo`, `industry` and `tag`, a window of the last 7 days
  with a publication delay of three hours, and a rate limit of 30 requests
  per second per IP address; a 429 carries `Retry-After`. A free status
  endpoint, `/api/jobs/status?ids=`, answers `active`, `closed` or `unknown`
  for stored job ids [S3].
- **Structured fields.** Salary minimum and maximum, `salaryCurrency` (ISO
  code) and `salaryPeriod`; a location field `jobGeo` with names such as
  `USA`, `LATAM`, `Anywhere` or a list of countries, which are names and not
  ISO codes; level, type and category; a supplied excerpt; the publication
  date; the Jobicy URL [S3].
- **Limits.** 7-day window and a three-hour publication delay, and a job that
  leaves the window may still be open; no ISO country; no posting language and
  no stack; the apply link is the Jobicy page, because the original link needs
  a paid key [S3].

### 2. Himalayas: hold, rejected until a maintainer decides

Note, 2026-12-20: the maintainer decided on 2026-12-12 to build the Himalayas
adapter (first note at the top of this ADR), and it is built. The text of
this section is the evidence and the first ranking, not the current decision.

- **Robots.** `himalayas.app/robots.txt` (200) allows `/` and disallows only
  page and search paths [S4].
- **Terms.** Clause 30A of the Terms says the ban on robots and scraping does
  not restrict the use of the public API and job feeds in line with their
  documentation and rate limits [S5]. The API terms (clause 113) allow
  personal and commercial use without asking, on conditions: use the
  `applicationLink` unchanged for every apply action, show a visible link to
  Himalayas as the source, cache and remove expired jobs, and "show the jobs
  only on sites and apps you operate" without passing them on to other job
  boards, aggregators, search engines or feeds [S5].
- **Why it holds.** Whether a Discord forum of a community server is a "site or
  app you operate" is unclear. Under the acceptance criteria of this issue, a
  source with unclear terms is rejected until a maintainer decides, or until
  Himalayas confirms in writing. The terms name a contact for higher limits
  and for checking a display [S5].
- **API and fields.** `GET /jobs/api` (20 per page, cursor) and
  `GET /jobs/api/search` with `country` (ISO alpha-2), `worldwide`,
  `seniority`, `employment_type` and `timezone`; structured `minSalary`,
  `maxSalary`, `currency`, `salaryPeriod`, `locationRestrictions` and
  `timezoneRestrictions`; a limit of 60 requests a minute and 10,000 a day with
  a free key, and lower limits without one [S6].
- **Yield.** The best fields of all sources for Brazil (an ISO country filter
  that counts worldwide jobs), with 4 complete salaries in 20 jobs open to
  Brazil.

### 3. Remote OK: defer, salary has no currency or period

- **Robots.** Allows `/` for all agents with a crawl delay of 1 second, and a
  content signal that reserves rights over AI training [S7].
- **Terms.** The legal text requires a link back with `follow` to the Remote OK
  URL and a mention of Remote OK as the source, or API access is suspended;
  the logo may not be used without permission [S8].
- **Fields.** The API returns `salary_min` and `salary_max` as numbers, with
  no currency and no period, and a free-text `location` [S9]. Under R-003 a
  figure without a currency or a period is not a salary, so no sampled job is
  complete, although 10 of 30 have a figure.
- **Next step.** A maintainer may decide that the figures are annual USD,
  which the site does not document; until then Remote OK is deferred.

### 4. We Work Remotely: defer, no salary field

Note, 2026-12-20: the adapter for We Work Remotely is built, because salary is
optional in the job model (second note at the top of this ADR). The text of
this section is the evidence and the first ranking, not the current decision.

- **Robots.** Allows `/` and blocks only account and admin paths [S10].
- **Terms.** The RSS page says anyone can use the feed, and asks that the
  links be attributed back to We Work Remotely [S11]. The Terms and Conditions
  have no rule against automated reading of the feed [S12].
- **Feed.** `https://weworkremotely.com/remote-jobs.rss`, 100 items, ETag and a
  2-minute cache, with `region`, `country`, `state`, `category`, `type` and
  `skills` elements [S11]. 29 of 30 items say "Anywhere in the World".
- **Fields.** There is no salary element, so every job would be rejected with
  `salary-missing` unless the salary is parsed from the text, which is outside
  the structured fields. Deferred.

### 5. Arbeitnow: do not build for now

- **Robots.** Allows everything [S13].
- **Terms.** The API is provided as is; the user agrees to link back to
  Arbeitnow, and the permission can be revoked at any time [S14, clause 11].
- **Fields.** `remote`, `location` (a city), tags and job types; no salary.
  Only 5 of 30 items are remote and none names Brazil or a region; it is a
  German job board. A response has a header `x-ratelimit-limit: 50`.
- **Reason.** No salary and almost no remote jobs: the volume for the goal is
  zero in the sample.

### 6. Working Nomads: rejected, terms unclear

- **Robots.** Allows everything [S15].
- **Terms.** The Terms and Conditions cover users and employers and say
  nothing on reuse of the job data. The footer links a JSON endpoint,
  `/api/exposed_jobs/`, with no page of documentation, no licence and no
  attribution rule [S16].
- **Fields.** Title, company, location, tags, category, date and URL; no
  salary. 6 of 30 name a global or Latin American scope.
- **Reason.** The terms for reuse are unclear, so it is rejected until a
  maintainer decides or until the site publishes terms for its endpoint.

### 7. Remotive: rejected, robots.txt disallows the API

- **Robots.** Group `*` has `Disallow: /api/*` and `Disallow: /v2/feed` [S17].
  Under section 2 of ADR-007 a disallowed path is never requested. The first
  gate fails, and the terms and the volume were not read.

## Ranking

By the criteria of ADR-007 and the goal of the maintainer:

1. Jobicy: accepted. All gates pass, the terms allow storage and reuse with
   credit, and salary, currency and period are structured. 5 of 30 jobs of the
   Latin America filter are open to Brazil with a complete salary.
2. Himalayas: held. The best location fields, but the clause on sites and
   apps you operate needs a maintainer decision.
3. Remote OK: deferred. Terms allow reuse with a link back, but the salary has
   no currency or period.
4. We Work Remotely: deferred. Free feed, wide worldwide scope, no salary.
5. Arbeitnow: not built. Terms allow it, but it is not remote and has no
   salary.
6. Working Nomads: rejected until the terms are clear.
7. Remotive: rejected, robots.txt.

Not examined: sources that need an account or a key, and sources found only
by search. None was looked for beyond these seven.

## Decision

Accept Jobicy as a source and propose one issue for it, because it is the
only source that passes every gate, allows storage and reuse of the data with
credit, and gives a structured salary with currency and period for jobs open
to Brazil. Keep Himalayas on hold until a maintainer decides whether a Discord
forum is a site or app the project operates. Defer Remote OK and We Work
Remotely, and reject Remotive and Working Nomads, as above.

Model points for the Jobicy source:

1. **Name.** The source name is `jobicy`.
2. **Requests.** `GET https://jobicy.com/api/jobs?count=100&geo=latam`, with the
   cursor when the answer has more, serial and 1 per 5 seconds; at most 3
   requests per run (a cap of this plan, to be checked against the real
   volume of 7 days) and a collection interval of at least 1 hour.
   Retry-After is obeyed as in section 6 of ADR-007.
3. **Fields.** Title, company, URL, level, type, category, excerpt,
   publication date, salary, currency and period come from the API fields. The
   extractor cuts the excerpt to 1500 units. The URL is the Jobicy page and is
   also the apply link (the free API gives no other).
4. **Credit.** The post names Jobicy as the source and links to its page, as
   the terms require. A job is never presented as an own posting.
5. **Country.** `jobGeo` is a name, not an ISO code. Its values `Anywhere`,
   `LATAM` and lists that include Brazil depend on the maintainer's decisions
   in ADR-010 (a worldwide or regional scope in the spec). Until the spec is
   amended, a job whose only country is a region is rejected with
   `country-missing`.
6. **Language and stack.** The API gives neither. The posting language is
   detected from the text and the stack from the title and the excerpt.
7. **Window and delay.** The API returns only 7 days, so a run that fails for a
   few days loses nothing older than the window and nothing is lost on a short
   outage. A job appears about three hours after it is published, so a run
   does not expect a job in the minutes after its date.
8. **Expired jobs.** There is no fixed retention period, but a closed or
   expired job must be marked unavailable and excluded from active listings.
   The adapter checks the stored ids with the status endpoint. Only an explicit
   `closed` answer marks a job unavailable: `unknown`, and the absence of a
   job from the 7-day feed, do not prove closure.

## Proposed issues

For a maintainer to create. One per accepted source, plus one conditional.

1. **`[SOURCE] Jobicy source adapter`.**
   - Scope: an adapter in `internal/adapters` that reads the public Jobicy API
     as in the model above and returns `RawJob` values; an extractor from the
     API fields; a hand-written fixture of three jobs with no personal data.
   - Out of scope: any other source; the country and contract type changes in
     `specs/003-job-model/spec.md`.
   - Dependencies: the shared HTTP client and the robots.txt checks of
     ADR-007, and the spec change for a worldwide or regional scope.
   - Acceptance: given a fixture answer with a complete salary, then the job
     has the salary in minor units, the currency and the period; given a job
     with no salary, then it is rejected with `salary-missing`; given a 429
     with `Retry-After`, then no request goes out before the time stated.
   - Acceptance, expired jobs: given a stored Jobicy job whose status answer
     is `closed`, then it is marked unavailable and excluded from active
     listings; given a job whose answer is `unknown`, or that only left the
     7-day feed, then it is not marked closed.
2. **`[SOURCE] Himalayas source adapter` (create only if a maintainer
   decides that the clause on sites and apps you operate allows the Discord
   forum, or Himalayas confirms it in writing).** The same shape, with the
   `country=BR` filter, the `applicationLink` used unchanged and a visible
   link to Himalayas.

## Consequences

- **Easier.** One more source with a structured salary and a clear licence for
  reuse, for a few requests a run.
- **Harder.** The country of a regional job needs the spec change that the
  maintainer decided in ADR-010, and the contract type needs the neutral
  catalog. Before then most jobs open to Brazil are rejected for the country.
- **To watch.** The terms and robots.txt of all seven can change. Himalayas is
  the most valuable source for Brazil and is blocked only by one clause.
  Jobicy's free API keeps no direct apply link, so the post links to Jobicy.
- **Open point for the maintainer.** `specs/004-publish-jobs/spec.md` and
  `specs/005-collect-jobs/spec.md` say nothing about jobs that expire or
  close. Only the task list of feature 004 mentions it: issue #103, "Archive
  or lock posts of jobs that are gone", milestone M6. The duty of Jobicy to
  mark closed jobs unavailable needs a decision on who does it and when, and
  a spec change if it is a requirement. This ADR edits no spec.
- **Spec.** `specs/005-collect-jobs/spec.md` needs no change: R-012 asks for an
  ADR per source and this ranks seven. This ADR proposes no edit to a protected
  file.

## Checklist (ADR-007, section 10), accepted source

```text
Source:            jobicy
Host(s):           jobicy.com
Access date:       2026-12-12

Terms
[x] Terms page found: https://jobicy.com/terms-and-conditions
[x] Quote that allows or forbids automated access: users may access,
    store, cache, process, display and integrate API data (section 4.7)
[x] Public API exists: https://jobicy.com/jobs-rss-feed (documentation)
[x] No login, key form or bypass is needed

robots.txt
[x] Fetched jobicy.com/robots.txt on the access date: 200
[x] Paths needed by the adapter are allowed for "Vacant": /api/jobs
[x] Crawl-delay: none

Collection
[x] Requests per run, at 1 per 5 s, fit the interval: up to 3 per run
[x] Responses fit the 2 MiB limit: 217 KB for 30 jobs, so about 700 KB for
    100 jobs (estimate)
[x] Responses give ETag or Last-Modified: Last-Modified yes, no ETag seen;
    the 7-day window and the fingerprint avoid republishing
[x] Fields of section 7 can be filled without storing the full text
    (use the excerpt, not the description)
[x] No personal data is read, or it is dropped by the extractor
[ ] Fixture is hand-written, with no personal data: in the issue

Decision
[x] Accepted: public API with credit
[x] How to stop the source: set `enabled` to false for the source
```

## Sources

Accessed 2026-12-12.

- S1: robots.txt of `jobicy.com`: <https://jobicy.com/robots.txt>
- S2: Jobicy Terms and Conditions, section 4.7:
  <https://jobicy.com/terms-and-conditions>
- S3: Jobicy Remote Jobs API documentation and fair use:
  <https://jobicy.com/jobs-rss-feed>
- S4: robots.txt of `himalayas.app`: <https://himalayas.app/robots.txt>
- S5: Himalayas Terms, clause 30A and API terms: <https://himalayas.app/terms>
- S6: Himalayas Remote Jobs API documentation: <https://himalayas.app/api>
- S7: robots.txt of `remoteok.com`: <https://remoteok.com/robots.txt>
- S8: Remote OK legal terms: <https://remoteok.com/legal>
- S9: Remote OK API (the legal text is the first element of the answer):
  <https://remoteok.com/api>
- S10: robots.txt of `weworkremotely.com`:
  <https://weworkremotely.com/robots.txt>
- S11: We Work Remotely RSS feed page:
  <https://weworkremotely.com/remote-job-rss-feed>
- S12: We Work Remotely Terms and Conditions:
  <https://weworkremotely.com/terms-and-conditions>
- S13: robots.txt of `www.arbeitnow.com`:
  <https://www.arbeitnow.com/robots.txt>
- S14: Arbeitnow terms: <https://www.arbeitnow.com/terms>; its API, the
  documentation being the endpoint:
  <https://www.arbeitnow.com/api/job-board-api>
- S15: robots.txt of `www.workingnomads.com`:
  <https://www.workingnomads.com/robots.txt>
- S16: Working Nomads Terms and Conditions and API endpoint:
  <https://www.workingnomads.com/terms-and-conditions>
- S17: robots.txt of `remotive.com`: <https://remotive.com/robots.txt>
