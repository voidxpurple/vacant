# ADR-016: company career pages as a source

Status: accepted
Date: 2026-12-24

## Question

How can Vacant read jobs from as many company career pages as possible,
through public applicant tracking system (ATS) job boards and through the
companies' own sites, under which terms, and how is the company list kept?
It reuses ADR-012, ADR-018 and ADR-019 and follows the gates of ADR-007.
This is not legal advice: the maintainers decide.

### The rule for silent terms

On 2026-12-23 the maintainer approved that a source may be accepted when
robots.txt allows it, a public path exists and the terms say nothing about
automated reading; a source whose terms forbid automated reading or reuse
stays rejected. The decision is recorded in issue #534. ADR-021, which is to
record it and apply it to each candidate, is not written yet. This ADR uses
the rule to decide what to measure and accepts no new source by itself.

## Evidence

Access date: 2026-12-24. The input was the list of 387 companies that the
maintainers hold. It is not committed, and no company of it is named here.

A temporary program, not committed, used the HTTP client of the bot, so
each request carried the User-Agent of ADR-007, obeyed robots.txt and
waited 5 seconds per host. It used no account, token, browser or
workaround, and it kept no page.

- **First pass, company sites and hosted pages:** robots.txt, the career
  page, at most one job page and one sitemap (`/sitemap.xml`, or the first
  one that robots.txt names; robots.txt was read a second time to find it).
- **Second pass, own sites:** asked for by the maintainer, it replaces the
  one-page limit of issue #102. Each of the 116 sites with `JobPosting` or
  with job URLs in the sitemap got up to 5 job pages, from the links of the
  career page or, when it links none, from up to 5 sitemap files. 353 of 364
  requested pages opened, 32 of the sites had none opened and 53 showed
  `JobPosting`. Job links to another domain were followed only to hosts
  whose terms are silent; where a redirect ended was not checked.
- **Greenhouse, Lever and Teamtailor:** the board of each company, taken
  from the list or from the first board link on its career page.
- **Not requested:** LinkedIn, Indeed, other third-party job boards, and
  the SmartRecruiters and Gupy boards.

A job is **acceptable** when the code of the bot would take it: the
extraction chain builds a `Job`, the language policy does not reject it and
it is at most 30 days old. This includes onsite jobs outside Brazil and
remote jobs with no stated scope (R-004), so the tables also give the jobs
whose location names Brazil, Latin America or worldwide ("Brazil").

Limits of the measurement:

- At most 5 job pages of a site were opened, so the JSON-LD counts are a
  lower bound. 2 sites showed `JobPosting` in the first pass and not in the
  second; they are still counted.
- A board link on a career page was not checked by hand to be the board of
  that company.
- The survey raised the body limit from 2 MiB to 30 MiB for boards. The
  sizes of the responses were not recorded.
- The careers-page.com pages were requested before the terms of the product
  were read.
- Both passes ran on one day.

## Access methods

| Method | What it reads | Terms for a reader | Use |
| --- | --- | --- | --- |
| Greenhouse | Job Board API [S1] | Silent [S2] | Needs ADR-021 |
| Lever | Postings API [S3] | Silent [S4] | Accepted, ADR-019 |
| Teamtailor | `/jobs.rss` [S5] | Silent [S6] | Needs ADR-021 |
| JSON-LD | `JobPosting` [S7] [S8] | Per site | Per company |
| Sitemap | Job page URLs [S9] | Per site | Discovery only |
| Site feed | RSS or Atom of a site | Per site | Not verified |
| HTML of one site | Its own markup | Per site | Not measured |
| Ashby | Posting API [S10] | Silent [S11] | No: robots.txt [S12] |
| Workable | Jobs API [S13] | Silent [S14] | No: token |
| Recruitee | Careers Site API [S15] | Silent [S16] | API no: token |
| SmartRecruiters | Posting API [S17] | Forbid [S18] | No |
| careers-page.com | Hosted pages [S19] | Forbid [S20] | No |
| iCIMS | Hosted pages | Forbid [S25] | No |
| Workday | Hosted pages | Unclear [S26] | No, until decided |
| JazzHR | Hosted pages | Silent [S27] | No reader yet |
| Recruiterflow | Hosted pages | Silent [S28] | No reader yet |
| Zoho Recruit | Hosted pages | Silent [S29] | No reader yet |
| LinkedIn | Company pages [S23] | Forbid [S24] | No, ADR-012 |
| Indeed | Company pages | ADR-018 [S21] | No |

Notes:

- **careers-page.com** is a service of Manatal [S19]. Its terms forbid,
  without written consent, programs that send automatic requests to the
  Manatal services, and access for reproduction [S20]. Reading those terms
  as covering the hosted pages is an interpretation; under ADR-007 a doubt
  means the source is not implemented.
- **iCIMS** terms bind guests on icims.com "or its related domains and
  subdomains" and forbid to "Use any robot, spider or other automatic
  device, process, or means to access the Website" [S25].
- **Workday** site terms forbid to "Use any data mining, robots or similar
  data gathering or extraction methods designed to scrape" its "Sites",
  which include pages "that directly reference these Terms" [S26]. They do
  not name the career sites on `myworkdayjobs.com`, and whether those pages
  refer to them was not checked. Under ADR-007 unclear terms mean no.
- **JazzHR** terms "govern a customer's acquisition and use" of the service,
  and no sentence about robots or scraping was found [S27].
- **Recruiterflow** publishes an agreement with its customers, with no
  sentence about robots or scraping [S28].
- **Zoho** terms bind the users of its services and have no sentence about
  robots or scraping [S29]. The page is served in Portuguese.
- The Workday, iCIMS and Manatal pages were read in part; the sentences
  quoted are from the part read.
- **Recruitee** hosted job pages carry JSON-LD and can be read as a site.
  Only its API needs a token.
- **JSON-LD** is meant for the page of a single job, not for a list [S8].
- **Embedded boards** are a way to find a board, not a method: a career page
  on the company's own domain often links one.
- **JobScore** hosts one page read through JSON-LD. Its terms were not
  found: the address tried answered 404 [S22].

## Coverage

Each of the 387 companies is counted once. A Greenhouse, Lever or
Teamtailor board that was read, or a careers-page.com link, decides before
JSON-LD. Otherwise `JobPosting` found on the pages of the company counts as
JSON-LD.

### Readable companies

Ranked by the companies with an acceptable job, then by maintenance cost.

| Method | Companies | With a job | Jobs | Brazil | Upkeep |
| --- | --- | --- | --- | --- | --- |
| JSON-LD reader | 56 | 21 | 40 | 8 | High |
| Greenhouse API | 34 | 16 | 81 | 7 | Low |
| Lever API | 10 | 4 | 23 | 4 | Low, built |
| Teamtailor RSS | 7 | 1 | 11 | 0 | Low |
| Total | 107 | 42 | 155 | 19 | |

"With a job" counts companies; "Brazil" counts jobs. The 56 JSON-LD
companies are 52 own sites, 3 Recruitee pages and 1 JobScore page. JSON-LD
has a high upkeep because each company needs its own way to find the job
pages, and a site can change its markup at any time.

The methods below unlock no company today. They are ranked by maintenance
cost, because the number of companies with an acceptable job is zero or
cannot be used:

| Method | Companies held | Why none is unlocked |
| --- | --- | --- |
| Sitemap or site feed | 113 | No `JobPosting` seen |
| Ashby | 25 | API host disallowed, pages need JavaScript |
| Workable | 16 | Token per company, pages need JavaScript |
| careers-page.com | 12 | Terms forbid; 1 had an acceptable job |
| JazzHR, Recruiterflow, Zoho Recruit | 10 | No reader studied |
| Workday | 9 | Terms unclear |
| SmartRecruiters | 3 | Terms forbid |
| iCIMS | 3 | Terms forbid |
| LinkedIn | 9 | Rejected source |
| Indeed | 3 | Rejected source |

### Companies that are not readable

| Reason | Companies |
| --- | --- |
| Own site: sitemap or feed, no `JobPosting` seen | 113 |
| Own site: no `JobPosting`, feed or sitemap | 9 |
| JazzHR, Recruiterflow or Zoho Recruit, no reader | 10 |
| Workday, terms unclear | 9 |
| iCIMS, terms forbid | 3 |
| InHire (ADR-018) or Recruitee without JSON-LD | 4 |
| Another ATS, no reader studied and terms not read | 11 |
| Ashby | 25 |
| Third-party job board or directory, not requested | 23 |
| Career page or robots.txt not read | 25 |
| Workable | 16 |
| careers-page.com | 12 |
| LinkedIn | 9 |
| SmartRecruiters | 3 |
| Indeed | 3 |
| Greenhouse link whose board answered 404 | 3 |
| Gupy, terms unreadable (ADR-018) | 1 |
| Lever board that timed out twice | 1 |
| Total | 280 |

With the 107 readable ones, this is 387.

Of the 122 companies counted in the two "own site" rows, 79 never had a job
page opened, 2 had one requested in the first pass with no answer recorded,
and 41 had at least one opened. "No `JobPosting` seen" is therefore not
evidence that most of them publish none.

- **Terms not read (11):** BambooHR 2, Freshteam 2, Join 2, and ADP, Breezy,
  Dover, JobDiva and Rippling 1 each.
- **Not read (25):** 403 on the page or on robots.txt 10, timeout or network
  error 6, disallowed by robots.txt 3, 404 2, 429 or 503 2, over 2 MiB 1,
  certificate error 1. None was retried by another route.

## Own sites

268 companies of the list have a career page on a domain that is not an ATS,
LinkedIn, Indeed or a third-party board. 249 pages were read.

| On a site that was read | Sites |
| --- | --- |
| Publishes `JobPosting` JSON-LD | 55 |
| Links a job feed (RSS or Atom) | 21 |
| Has a sitemap | 214 |
| Of those, with URLs that look like jobs | 107 |
| None of `JobPosting`, feed or sitemap | 33 |

The rows overlap. Only 2 sites had `JobPosting` on the career page itself;
the others had it on a job page, 13 of them on one found only through the
sitemap.

Of the 194 sites read with no `JobPosting` seen, 140 never had a job page
opened, 2 had one requested with no answer recorded and 52 had at least one
opened. So 55 is a lower bound.

**JavaScript.** 7 pages held almost no text without scripts, 5 of them with
no board link. A job link was found in the static HTML of 89 sites, and 97
had neither a job link nor a board link. Many of the 97 probably need
JavaScript or list jobs elsewhere; this was not checked. All 14 Workable
pages and the 8 Ashby pages that answered held no readable content.

## Options

- **One adapter per ATS.** One adapter serves every company of the product,
  with structured data and one request per company (Greenhouse, Lever,
  Teamtailor). Limited to products whose terms and robots.txt allow it.
- **A generic JSON-LD reader.** One adapter for any site that publishes
  `JobPosting`. It needs one request per job, a way to find the job pages
  for each company and a terms check for each site.
- **One scraper per site.** It could reach the sites without JSON-LD, at one
  parser to write and repair per company. The unlock was not measured.
- **A headless browser.** It would read the JavaScript pages. It adds a
  heavy dependency (ER-003) and does not change the terms or robots.txt.
- **Do nothing more.** Lever stays the only company board.

## Decision

Grow by ATS first, then by JSON-LD:

1. Add the Lever companies of the list (issue #537). Those with the hiring
   evidence need no code; the others wait for the mark described below. Of
   the boards not yet listed that were read, 2 have an acceptable job, and
   only 1 of them has a job that a marked entry would take.
2. Build a Greenhouse adapter once ADR-021 accepts it. It gives the most
   jobs, 81, from 16 companies, with little upkeep. The two objections of
   ADR-019, no salary period and no work model, no longer reject a job
   (R-001, R-003).
3. Then a generic JSON-LD reader for listed companies only, starting with
   the companies that had an acceptable job. It unlocks the most companies,
   21, but gives half the jobs of Greenhouse and needs a terms check and
   upkeep for each site, so it comes second. That lead in jobs needs the
   hiring evidence: with every entry marked, Greenhouse gives 7 jobs from 3
   companies and JSON-LD gives 8 from 7.
4. A Teamtailor adapter comes last: 1 company has an acceptable job.

Do not build readers for Ashby, Workable, SmartRecruiters, careers-page.com,
iCIMS, Workday, LinkedIn or Indeed, no scraper per site and no headless
browser.

Few acceptable jobs name Brazil: 19 of 155. In Greenhouse, Lever and
Teamtailor, `area-missing`, `remote-not-open-to-brazil` and `too-old` are
the main rejection reasons.

### Maintenance model of the company list

- Each adapter has its own list under `config/`, which only maintainers
  change (R-023), like `config/lever-companies.yaml`.

- **Add:** a pull request shows that the board or page answers, robots.txt
  allows the path and the terms do not forbid automated reading. A JSON-LD
  entry also names the career page and how its job pages are found.

- **Hiring evidence (maintainer decision, 2026-12-24):** this replaces, for
  every company board and career page list, the rule of ADR-019 that adds a
  company only with public evidence that it hires in Brazil, in Latin America
  or worldwide. A company with that evidence, shown in the pull request,
  follows the normal filters. A company without it may be added: its entry
  is marked, and the adapter then takes only the jobs whose own location
  names Brazil, Latin America or worldwide. A job with no location is not
  taken from a marked entry. Every adapter, the Lever one included, needs
  this mark.

  Note, 2026-12-24: the maintainer narrows the mark to remote jobs. From a
  marked entry, a remote job is taken only when its own scope is open to
  Brazil (R-004), and an onsite or hybrid job is taken in any country, as
  from an entry with evidence. Whether a member could move to that country is
  a separate check, not built yet. The "Marked" counts below follow the
  earlier rule and were not measured again.

- **Remove:** a pull request, when the company asks, robots.txt blocks the
  path, the terms change to forbid it, the address answers 404 or 410 for
  three runs in a row, or it yields no acceptable job for 90 days. For a
  marked entry, only a job that the mark lets through counts. Once this ADR
  is accepted, the 90 days replace the ten runs of rule 4 of ADR-019.

- An adapter reads only its list and never discovers a company by itself.
  Section 8 of ADR-007 applies.

### What qualifies under the hiring evidence rule

The evidence was not collected company by company, so each method has two
bounds. "Marked" takes every company as having no evidence: only jobs whose
location names Brazil, Latin America or worldwide count. "With evidence"
takes every company as having it: the normal filters apply.

| Method | Marked: companies | Jobs | With evidence: companies | Jobs |
| --- | --- | --- | --- | --- |
| JSON-LD reader | 7 | 8 | 21 | 40 |
| Greenhouse API | 3 | 7 | 16 | 81 |
| Lever API | 2 | 4 | 4 | 23 |
| Teamtailor RSS | 0 | 0 | 1 | 11 |
| Total | 12 | 19 | 42 | 155 |

Every readable company may be added under either mark; the table counts those
with at least one job to take on 2026-12-24. The real figure lies between the
two bounds. The methods that are not built qualify none. The Lever companies
already in `config/lever-companies.yaml` were added with evidence, so they
follow the normal filters.

The survey matched the words for Brazil, Latin America, Sao Paulo, worldwide
and anywhere, and the country code `BR`. A location that names only another
Brazilian city was not matched, so the marked figures can be low. The adapter
issue defines the exact match.

### Proposed implementation issues, in order

1. ADR-021 (#534) decides the silent terms of Greenhouse and Teamtailor.
2. #537: add the Lever companies of the list that have the evidence.
3. Spec: bring company career boards into collection, with the mark of a
   company without hiring evidence. R-012 and section 2 of
   `specs/005-collect-jobs/spec.md` place them in milestone M6, outside v1,
   so this comes before any new code (ER-001).
4. Lever adapter: read the mark and take only the matching jobs from a marked
   entry. Then add the Lever companies without the evidence.
5. Greenhouse adapter for listed companies, with the mark and with the body
   size measured.
6. Add the Greenhouse companies of the list, marked when without evidence.
7. JSON-LD career page adapter for listed companies, with the mark.
8. Teamtailor RSS adapter, with the mark, only if ADR-021 accepts the
   product.

## Consequences

- **Easier.** Three ATS adapters cover 51 companies with little upkeep.
- **Harder.** Most of the list stays out of reach: 280 companies. Each list
  entry is manual work, and the terms of each own site must be read before
  the company is added; this ADR did not read them.
- **To watch.** Robots.txt or terms of a product may change. Ashby may open
  its API host. The counts move with the age limit of 30 days, so they are a
  snapshot.
- **Spec.** This ADR edits no protected file.

## Sources

S7, S8, S9, S19, S20, S22 and S25 to S29 were accessed on 2026-12-24. The
others are taken from ADR-012, ADR-018 and ADR-019, with the access dates given
there.

- S1: Greenhouse Job Board API:
  <https://developers.greenhouse.io/job-board.html>
- S2: Greenhouse legal page: <https://www.greenhouse.com/legal>
- S3: Lever Postings API: <https://github.com/lever/postings-api>
- S4: Lever terms of service: <https://www.lever.co/legal/terms-of-service>
- S5: Teamtailor RSS feed guide:
  <https://support.teamtailor.com/en/articles/11171756-rss-feed-how-to-guide>
- S6: Teamtailor terms and conditions:
  <https://www.teamtailor.com/en/terms-and-conditions/>
- S7: schema.org `JobPosting`: <https://schema.org/JobPosting>
- S8: Google, job posting structured data:
  <https://developers.google.com/search/docs/appearance/structured-data/job-posting>
- S9: Sitemaps protocol: <https://www.sitemaps.org/protocol.html>
- S10: Ashby public job posting API:
  <https://developers.ashbyhq.com/docs/public-job-posting-api>
- S11: Ashby terms of service: <https://www.ashbyhq.com/resources/terms>
- S12: robots.txt of the Ashby API host:
  <https://api.ashbyhq.com/robots.txt>
- S13: Workable API, jobs endpoint:
  <https://workable.readme.io/reference/jobs>
- S14: Workable terms of service: <https://www.workable.com/terms>
- S15: Recruitee, API tokens and the Careers Site API:
  <https://support.recruitee.com/en/articles/1066282>
- S16: Recruitee (Tellent) terms: <https://recruitee.com/terms>
- S17: SmartRecruiters Posting API:
  <https://developers.smartrecruiters.com/docs/objects>
- S18: SmartRecruiters terms of use:
  <https://www.smartrecruiters.com/legal/terms-of-use/>
- S19: careers-page.com: <https://www.careers-page.com/>
- S20: Manatal terms and conditions:
  <https://www.manatal.com/terms-and-conditions>
- S21: Indeed legal page: <https://br.indeed.com/legal>
- S22: JobScore terms address, 404: <https://www.jobscore.com/terms>
- S23: LinkedIn talent solutions, developer documentation:
  <https://learn.microsoft.com/en-us/linkedin/talent/>
- S24: robots.txt of `www.linkedin.com`, whose notice states the terms:
  <https://www.linkedin.com/robots.txt>
- S25: iCIMS terms of use: <https://www.icims.com/legal/terms-of-use/>
- S26: Workday site terms:
  <https://www.workday.com/en-us/legal/site-terms.html>
- S27: JazzHR terms of service: <https://www.jazzhr.com/terms-of-service>
- S28: Recruiterflow agreement: <https://recruiterflow.com/user-agreement>
- S29: Zoho terms of service: <https://www.zoho.com/terms.html>
