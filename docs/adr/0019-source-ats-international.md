# ADR-019: international applicant-tracking systems as sources

Status: accepted
Date: 2026-12-15

## Question

Can Vacant collect jobs from international applicant-tracking systems (ATS)
that publish company job boards through a public API or feed? This ADR
examines Greenhouse, Lever and Ashby, named in the issue as examples, and five
more found by search because each is reported to publish a job feed per
company: Workable, SmartRecruiters, Recruitee, Personio and Teamtailor. For
each product it checks, in this order, the terms of use, robots.txt, an
official public API or feed, the rate limits, the structured fields and
personal data, and stops the decision at the first gate of ADR-007 that
fails. It satisfies R-011 and R-012 of `specs/005-collect-jobs/spec.md`.

For an ATS the unit of a source is a company, not the product. This ADR also
says how a company is added and removed, and how the bot keeps only jobs open
to candidates in Brazil. Company career pages in general belong to ADR-016;
this ADR covers only boards published through an ATS. This is not legal
advice: the maintainers decide.

## Evidence

Access date: 2026-12-15. Every request was unauthenticated, used the
User-Agent of ADR-007, and was meant to be sent at least 5 seconds after
the previous one to the same host. One exception is known: two requests to
`www.greenhouse.com/legal` went out back to back. Some requests sent as
separate steps had no timed pause; the time between steps was not
measured. No token or account was used (ER-009). No job board of a company was
requested and no posting was read, so nothing is quoted from a posting. The
only job structures seen are the examples in the public documentation. No
browser and no workaround was used: a page that answers 406 or 429, or that
holds no text without scripts, is reported as it is.

### Classification

| Product | Kind | Route for a reader | Unit of a source |
| --- | --- | --- | --- |
| Greenhouse | ATS | Job Board API, no key [S3] | A company board |
| Lever | ATS | Postings API, no key [S8] | A company site |
| Ashby | ATS | Job posting API, no key [S12] | A company board |
| Workable | ATS | Jobs API with a token [S16] | A company account |
| SmartRecruiters | ATS | API host disallowed [S17] | A company |
| Recruitee | ATS | Careers Site API, token [S19] | A company |
| Personio | HR suite with an ATS | XML feed, no key [S21] | A company |
| Teamtailor | ATS | RSS feed, no key [S24] | A company site |

The kinds and routes come from the developer documentation and the support
pages of each product. Every product documents its route as a tool for the
company to show its own jobs: Greenhouse to "build careers pages" [S3], Lever
to "create a job site" [S8], Ashby to populate a careers page that the
company hosts [S12], Personio to integrate open positions into a company
site [S21], and Teamtailor to send the data of a careers site to other
systems [S24].

### Gate 1: terms of use

The terms forbid automated access (the product is rejected):

- **SmartRecruiters.** The terms of use apply to anyone who uses its platform
  and services, and forbid to "use automatic means to access content or data
  from other users" [S18]. The jobs of a company are content of another
  user.

The terms are unreadable (the product is rejected):

- **Personio.** `https://www.personio.com/legal/` answered 429 to the bot.
  ADR-007 reads a 429 as a request to stop, so it was not retried [S23].

No terms for a reader of a job board were found (the product is rejected
until a maintainer decides, because silent terms are not permission):

- **Greenhouse.** The legal page lists a master subscription agreement, a
  data processing addendum, privacy and cookie notices, and no terms of use
  for a visitor or for the Job Board API [S4]. The developer site links no
  terms [S3]. The job seeker site `my.greenhouse.io` answered 406 to the bot.
- **Lever.** The terms of service govern a customer that signs an order form
  [S9]. They hold no sentence about automated reading. The documentation of
  the Postings API says instead that published postings "are publicly
  viewable" and "may be scraped by third parties" [S8]. That is a statement
  of fact to customers, not a license to third parties.
- **Ashby.** The terms of service are an agreement with a customer, and say
  nothing about readers of a job board [S13].
- **Workable.** The terms of service govern customers; one clause forbids a
  customer to harvest candidates for improper purposes. The candidate terms
  cover applicants [S14] [S15]. Neither speaks of a reader of a job board.
- **Recruitee.** The terms are a subscription agreement with Tellent, the
  owner of Recruitee [S20]. Nothing about readers of a careers site.
- **Teamtailor.** The terms and conditions are the agreement with a
  customer [S26]. The RSS guide says that all of the data in the feed is
  publicly available [S24], which is a description, not a license.

This is a reading, not legal advice, and the maintainers decide.

### Gate 2: robots.txt of the API or feed host

Recorded for every product, even after the terms gate, because the result
decides whether a maintainer can reverse the terms gate at all.

| Host | Status | Effect under section 2 of ADR-007 |
| --- | --- | --- |
| `boards-api.greenhouse.io` | 200 [S1] | Blocks `/embed/` only |
| `job-boards.greenhouse.io` | 200 [S2] | No rule |
| `api.lever.co` | 200 [S5] | Allow all; Crawl-delay 1 |
| `api.eu.lever.co` | 200 [S6] | Allow all; Crawl-delay 1 |
| `jobs.lever.co` | 200 [S7] | Allow all for `*`; blocks AI crawlers |
| `api.ashbyhq.com` | 401 [S10] | 401 means all paths disallowed |
| `jobs.ashbyhq.com` | 200 [S11] | Blocks `/api/` |
| `apply.workable.com` | 200 [S25] | Empty Disallow: all open |
| `api.smartrecruiters.com` | 200 [S17] | `Disallow: /` except LinkedInBot |
| `career.teamtailor.com` | 200 [S27] | Blocks app and internal jobs |

Two products fail this gate as well. The robots.txt of the Ashby API host
answers 401, which ADR-007 reads as a full disallow, and the site host blocks
`/api/`. SmartRecruiters allows its API host only to LinkedInBot. A
Crawl-delay of 1 second at Lever is below the default, so the 5 seconds of
ADR-007 still apply. Recruitee and Personio serve each company on its own
subdomain; no company host was requested, so their robots.txt is not known.

### Gate 3: official API or feed

- **Greenhouse.** Documented, no key to read [S3]. The list endpoint is
  `GET https://boards-api.greenhouse.io/v1/boards/{board_token}/jobs`, and
  `content=true` adds the description. The pay range comes only from the
  endpoint of one job with `pay_transparency=true`. The documentation says
  requests "may be rate limited for security and traffic reasons" and gives
  no number [S3].
- **Lever.** Documented, no key to read [S8]. The list endpoint is
  `GET https://api.lever.co/v0/postings/{site}?mode=json`, with `skip` and
  `limit` for pages, and an EU instance at `api.eu.lever.co`. The list
  already holds every field, so a company costs one request per page. The
  only rate limit documented is 2 application posts per second, which the
  bot never sends [S8].
- **Ashby.** Documented, no key to read [S12], at
  `GET https://api.ashbyhq.com/posting-api/job-board/{name}`, but its host is
  disallowed (gate 2).
- **Workable.** The documented jobs endpoint needs a token with the scope
  `r_jobs` from the account of the company [S16]. A token per company is a
  credential per source (ER-009). The keyless widget endpoint named by third
  parties is not in the official documentation, and an undocumented endpoint
  is not an API under ADR-007.
- **SmartRecruiters.** A documented Posting API exists [S28], but gates 1
  and 2 failed, so it was only mapped: its host is disallowed to the bot.
- **Recruitee.** The support center says the Careers Site API requires
  authentication with a token that the company generates [S19]. Same
  problem as Workable. For both, the token is issued to the customer
  company, not to developers by the site, so the key rule of ADR-007 does
  not cover it, and research cannot get one.
- **Personio.** A public XML feed per company at
  `https://{company}.jobs.personio.de/xml`, documented by Personio [S21]
  [S22]. Its terms could not be read (gate 1).
- **Teamtailor.** A public RSS feed per careers site at `/jobs.rss`, with
  100 jobs by default and `offset` and `per_page` for pages [S24].
- **Official MCP server.** None was found for reading job boards on the
  pages read. The Greenhouse site links a product page about an MCP server
  [S4]; it was not read, and nothing here depends on it.

### Fields

The table says whether each field of R-001 of `specs/003-job-model/spec.md`
is a structured field of the documented response. "Text" means only free
text, which an extractor would have to parse.

| Field | Greenhouse | Lever | Ashby |
| --- | --- | --- | --- |
| Salary figure | Yes, `min_cents`, `max_cents` | Yes, `min`, `max` | Yes |
| Currency | Yes, `currency_type` | Yes, `currency` | Yes, `currencyCode` |
| Period | No | Yes, `interval` | Yes, `interval` |
| Country | Text, `location.name` | Yes, ISO 3166 `country` | Text name |
| Remote scope | No | Text, location | Text, location |
| Work model | No | Yes, `workplaceType` | Yes, `workplaceType` |
| Level | No | Filter only | No |
| Contract type | No | Text, `commitment` | Yes, `employmentType` |

| Field | Workable | Recruitee | Personio | Teamtailor |
| --- | --- | --- | --- | --- |
| All fields | Not read: token | Not read: token | See below | See below |

Sources of the table: Greenhouse [S3], Lever [S8], Ashby [S12]. Personio
documents `office`, `employmentType`, `seniority`, `schedule` and
`yearsOfExperience`, and no salary, currency, country or remote field
[S22]. Teamtailor lists title, description, date, URL, remote status,
location, department, role and division, and no salary or country code
[S24]. SmartRecruiters documents a location with a two-letter `country` and
a `remote` flag, an `experienceLevel` and a `typeOfEmployment`, and no
salary or currency field was found on the objects page [S28]; it has no
remote scope and no work model beyond the flag.

Lever is the best of the products. It is the only one with an ISO country
code, and its salary carries a currency and an interval, which R-003 needs.
Its gap is the remote scope: a remote job has a country and a location text,
not a list of who may apply, so the scope of R-004 comes from the location
text and the aliases of `specs/003-job-model/contracts/aliases.yaml`.

Greenhouse cannot give a salary under R-003: its pay range has no period, so
every Greenhouse salary is `none`, and it has no work model field.

Two hand-written examples for Lever. They are made up from the documented
schema [S8], not read from a posting.

```text
Example 1, accepted:
  salaryRange:    currency "USD", interval "per-year-salary",
                  min 90000, max 120000
  country:        "BR"
  workplaceType:  "remote"
  location text:  "Remote - Brazil"
  result:         salary range USD per year, remote scope list BR

Example 2, skipped before extraction:
  salaryRange:    absent
  country:        "US"
  workplaceType:  "remote"
  location text:  "Remote - United States"
  result:         remote scope list US, dropped by the filter as
                  remote-not-open-to-brazil
```

The value set of `interval` is not listed in the documentation [S8]; the
values above are illustrative, and the adapter issue must map the real set
with a hand-written fixture.

### Strong currency

No spec change is needed. R-003 never rejects a job for its salary, and
R-014 of `specs/006-search-jobs/spec.md` already sorts by salary kind:
`fixed` first, then `range`, then `none` (after the priority languages).
What limits the volume is the company list, not a currency rule.

### Volume and personal data

Not measured, by design: no company board was read. The documented
responses carry no recruiter field. The description of a job is free text
that may name a person or an e-mail; the extractor reads it only for the
summary and the stack languages, and drops contact data (ER-009, section 7
of ADR-007). Greenhouse also returns application questions, including
demographic questions, when `questions=true` [S3]; the adapter never sets it.

## Options

- **Build an adapter for Lever.** Best fields, open robots.txt, one request
  per company. Its terms are silent; the documentation only expects third
  parties to read the postings. Needs a maintainer to accept that sentence.
- **Build an adapter for Greenhouse.** Open robots.txt and a documented API,
  but silent terms, no salary period and no work model, and one request per
  job for the pay range.
- **Build an adapter for Teamtailor or Personio.** Feeds without salary or
  country codes; Personio terms unreadable, Teamtailor terms silent.
- **Build for Ashby, SmartRecruiters, Workable or Recruitee.** Not possible
  under ADR-007: a disallowed host, terms that forbid, or a token per
  company.
- **Do not build.** No request to the boards and no risk.

## Decision

Lever is accepted with the limits of this ADR (see the note below). No
other product publishes terms that allow a third party to read its boards.
Greenhouse is deferred to a maintainer decision because every other gate
passes or can pass; the rest are not built.

| Product | Decision | First gate that failed |
| --- | --- | --- |
| Lever | Build with limits | Terms silent; accepted by the maintainer |
| Greenhouse | Defer | Terms silent; no salary period |
| Teamtailor | Do not build | Terms silent; no country, no salary |
| Personio | Do not build | Terms unreadable (429) |
| Ashby | Do not build | Terms silent; API host disallowed |
| Workable | Do not build | Terms silent; token per company |
| Recruitee | Do not build | Terms silent; token per company |
| SmartRecruiters | Do not build | Terms forbid automatic means |

Note, 2026-12-15: the maintainer accepts Lever with the limits of this ADR,
because robots.txt allows all and the documentation of [S8] says that
published postings may be read by third parties. The terms are silent, and
the maintainer assumes that risk.

Note, 2026-12-20: under rule 1 of "Keeping only jobs open to Brazil", when
the location text of a remote posting (by `workplaceType` or through the
work-model aliases) names no scope and the posting carries a `country`
code, the scope is the list of that one country: kept when it is `BR`,
dropped as `remote-not-open-to-brazil` otherwise. A location text that
names a scope keeps priority; when neither text nor `country` gives a
scope, it stays `country-missing`. No default country is assumed.

Note, 2026-12-24: the maintainer replaces the evidence requirement of rule 2
under "Rule for adding and removing a company". A company with no public
evidence that it hires in Brazil, in Latin America or worldwide may be
added. Its entry is marked, and the adapter then takes only the jobs whose
own location names one of the three. A company with the evidence follows the
normal filters. The rest of rule 2 stands. The Lever adapter does not read
the mark yet, so no company without the evidence is added until it does.
See ADR-016.

Note, 2026-12-24: the maintainer narrows the mark of the note above to remote
jobs. From a marked entry, a remote job is taken only when its own scope is
open to Brazil (R-004), and an onsite or hybrid job is taken in any country.

Note, 2026-12-24: ADR-021 accepts Greenhouse, which this ADR deferred. Its
terms are silent, robots.txt allows the path and the API is documented. The
rules below and the limits of this ADR apply to it.

The rules below apply to Lever. Greenhouse would follow the same rules, with
the extra cost given under Requests per run, if a maintainer accepts it.

### Rule for adding and removing a company

1. The list of companies is a file under `config/`, which only maintainers
   change (R-023). Each entry names the product, the site or board name, and
   the instance (Lever global or EU).
2. A company is added in a pull request that shows, for that company: the
   board answers on the documented API, robots.txt of the API host allows
   the path, and a public page of the company says it hires in Brazil, in
   Latin America or worldwide. A company with no such evidence is not
   added.
3. The adapter reads only the list. It never discovers a company by itself
   and never reads a board that is not on the list.
4. A company leaves the list in a pull request when it asks to leave, when
   robots.txt blocks the path, when the board answers 404 or 410 for three
   runs in a row, or when ten runs in a row yield no job open to Brazil.
   Section 8 of ADR-007 applies to the product as a whole.

### Keeping only jobs open to Brazil

The Lever list holds every field, so there is no second fetch to avoid. The
adapter applies the filter on the structured fields of each item, before the
extractor reads the description:

1. `workplaceType` is `remote`: the scope comes from the location text and
   the aliases. A scope without `BR` is dropped as
   `remote-not-open-to-brazil`; a missing scope is `country-missing`
   (R-004).
2. `workplaceType` is `on-site` or `hybrid`: R-004 accepts an onsite or
   hybrid job in any country, so the item passes when `country` holds a
   code, and is dropped as `country-missing` when it is null.
3. `workplaceType` is `unspecified`: the item passes only when the location
   text names a work model through the aliases; otherwise the job cannot be
   built (R-001) and is dropped.

Only the items that pass reach the extractor, so the description of a
dropped job is never parsed or stored. For Greenhouse the list is requested
without `content`, the filter runs on the location text, and only the jobs
that pass are fetched one by one. Under R-004 "not open to Brazil" applies
to remote jobs only; skipping onsite jobs abroad would need a spec change.

### Requests per run

At 1 request per 5 seconds per host, with one host shared by all companies
(ADR-007, section 4). A page of 50 jobs keeps a response under the 2 MiB
limit of ADR-007 with margin; the size is not measured, so the adapter issue
checks it.

| Case | Requests | Time at 1 per 5 s |
| --- | --- | --- |
| Lever, 50 companies, 1 page each | 50 + 1 robots.txt | 4 min 15 s |
| Lever, 100 companies, 1 page each | 100 + 1 robots.txt | 8 min 25 s |
| Greenhouse, 50 boards, 100 jobs pass | 150 + 1 robots.txt | 12 min 35 s |

The expected list starts at 50 companies or fewer, chosen by the evidence of
rule 2. Every case fits the minimum interval of 1 hour (ADR-007, section 4).
A company with more than 50 jobs costs one request per extra page. The EU
instance of Lever is a second host with its own limit.

Note, 2026-12-24: a page of Lever that times out is requested once more in
the same run. The retry waits for the rate limit and counts toward the 200
requests of a run (R-035), so the longest run does not change. A second
timeout fails that company only, and none of its jobs is treated as gone.
The timeout stays at 15 seconds: why Lever answered slowly is not measured.

### Proposed issue for Lever

```text
Title: feat(sources): Lever postings adapter for listed companies
Spec: specs/005-collect-jobs/spec.md R-011, R-012; ADR-007; ADR-019
Scope: an adapter that reads the company list of ADR-019, calls
  GET /v0/postings/{site}?mode=json&skip&limit=50 on api.lever.co or
  api.eu.lever.co through the shared client, filters on workplaceType,
  country and location text before extraction, and maps salaryRange,
  commitment and workplaceType to the job model.
Verification: hand-written fixtures from the documented schema, a local
  test server, no network; one test per filter rule above; a page of more
  than 50 jobs; a 404 board; a salaryRange without interval is none.
Out of scope: Greenhouse, any other ATS, discovering companies.
Dependencies: the shared HTTP client (#70), robots.txt and limiter (#71).
```

No issue is proposed for any other product.

## Consequences

- **Easier.** The rejections are recorded, so the next person who asks
  about these eight products starts from here (R-012). The Lever adapter is
  small: one documented JSON route, one request per company and an ISO
  country code.
- **Harder.** The company list is manual work, and the remote scope still
  depends on parsing location text.
- **Risk.** The terms of Lever are silent, and the maintainer assumes that
  risk. The maintainers will not write to Lever or to companies for
  permission. If Lever or a company asks the bot to stop, section 8 of
  ADR-007 applies.
- **To watch.** A product may publish terms for readers of its API or a
  public jobs API. Lever may change its documentation or its robots.txt.
  Ashby may change the robots.txt of its API host. Each is a reason for a new
  ADR that supersedes this one.
- **Open point for the maintainer.** Greenhouse stays deferred: its terms
  are silent and its documentation has no sentence about third-party
  readers.
- **Spec.** `specs/005-collect-jobs/spec.md` needs no change. This ADR edits
  no protected file. The company list under `config/` is created by the
  Lever adapter issue.

## Not examined

The bound of five products beyond the named ones was reached. Not examined:
Workday, iCIMS, Jobvite, BambooHR, JazzHR, Breezy HR, Pinpoint, Comeet and
Rippling. A maintainer can ask for a new ADR for any of them.

## Checklist (ADR-007, section 10)

```text
Source:            8 products (Lever accepted), see the Decision table
Host(s):           see the Gate 2 table
Access date:       2026-12-15

Terms
[ ] Terms page found: customer contracts only; Personio answered 429
[x] Quote that allows or forbids automated access: forbidden at
    SmartRecruiters; none allows; Lever documentation expects scraping
[x] Public API, feed or export exists: Greenhouse, Lever, Ashby,
    Personio, Teamtailor; Workable and Recruitee need a company token
[x] No login, key form or bypass is needed: yes for the keyless routes

robots.txt
[x] Fetched on the access date: see the Gate 2 table
[ ] Paths needed by the adapter are allowed for "Vacant": yes for
    Greenhouse, Lever, Teamtailor; no for Ashby and SmartRecruiters
[x] Crawl-delay: Lever 1 second, below the 5 second default

Collection
[x] Requests per run, at 1 per 5 s, fit the interval: see Requests
[ ] Responses fit the 2 MiB limit: not measured; page of 50 proposed
[ ] Responses give ETag or Last-Modified: not known
[x] Fields of section 7 can be filled without storing the full text
[x] No personal data is read, or it is dropped by the extractor
[ ] Fixture is hand-written, with no personal data: for the adapter issue

Decision
[x] Lever accepted with limits by the maintainer, who assumes the risk
    of silent terms; the other seven are not accepted
[x] How to stop the source: remove the product or company from the list
```

## Sources

Accessed 2026-12-15.

- S1: robots.txt of `boards-api.greenhouse.io`:
  <https://boards-api.greenhouse.io/robots.txt>
- S2: robots.txt of `job-boards.greenhouse.io`:
  <https://job-boards.greenhouse.io/robots.txt>
- S3: Greenhouse Job Board API documentation:
  <https://developers.greenhouse.io/job-board.html>
- S4: Greenhouse legal page: <https://www.greenhouse.com/legal>
- S5: robots.txt of `api.lever.co`: <https://api.lever.co/robots.txt>
- S6: robots.txt of `api.eu.lever.co`: <https://api.eu.lever.co/robots.txt>
- S7: robots.txt of `jobs.lever.co`: <https://jobs.lever.co/robots.txt>
- S8: Lever Postings API documentation:
  <https://github.com/lever/postings-api>
- S9: Lever terms of service:
  <https://www.lever.co/legal/terms-of-service>
- S10: robots.txt answer of `api.ashbyhq.com`:
  <https://api.ashbyhq.com/robots.txt>
- S11: robots.txt of `jobs.ashbyhq.com`:
  <https://jobs.ashbyhq.com/robots.txt>
- S12: Ashby public job posting API:
  <https://developers.ashbyhq.com/docs/public-job-posting-api>
- S13: Ashby terms of service: <https://www.ashbyhq.com/resources/terms>
- S14: Workable terms of service: <https://www.workable.com/terms>
- S15: Workable candidate terms: <https://www.workable.com/candidate-terms>
- S16: Workable API reference, jobs endpoint:
  <https://workable.readme.io/reference/jobs>
- S17: robots.txt of `api.smartrecruiters.com`:
  <https://api.smartrecruiters.com/robots.txt>
- S18: SmartRecruiters terms of use:
  <https://www.smartrecruiters.com/legal/terms-of-use/>
- S19: Recruitee support, API tokens and the Careers Site API:
  <https://support.recruitee.com/en/articles/1066282>
- S20: Recruitee (Tellent) terms: <https://recruitee.com/terms>
- S21: Personio developer guide, integration of open positions:
  <https://developer.personio.de/docs/integration-of-open-positions>
- S22: Personio reference, XML feed of open positions:
  <https://developer.personio.de/v1.0/reference/get_xml>
- S23: Personio legal page, answered 429:
  <https://www.personio.com/legal/>
- S24: Teamtailor RSS feed guide:
  <https://support.teamtailor.com/en/articles/11171756-rss-feed-how-to-guide>
- S25: robots.txt of `apply.workable.com`:
  <https://apply.workable.com/robots.txt>
- S26: Teamtailor terms and conditions:
  <https://www.teamtailor.com/en/terms-and-conditions/>
- S27: robots.txt of `career.teamtailor.com`, the careers site of
  Teamtailor itself: <https://career.teamtailor.com/robots.txt>
- S28: SmartRecruiters Posting API, objects:
  <https://developers.smartrecruiters.com/docs/objects>
