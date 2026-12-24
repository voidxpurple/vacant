# ADR-023: SponsorJobs and ZipRecruiter

Status: accepted
Date: 2026-12-24

## Question

May Vacant collect jobs from SponsorJobs (`sponsorjobs.co`) and ZipRecruiter
(`www.ziprecruiter.com`), and by which public path? This ADR applies ADR-007
and ADR-021 and satisfies R-011 and R-012 of
`specs/005-collect-jobs/spec.md`. This is not legal advice: the maintainers
decide.

## Evidence

Access date: 2026-12-24. Requests were sent with `curl` and the User-Agent of
ADR-007, not with the client of the bot. No account, key or browser was used.
Pages were saved only in a temporary directory outside the repository, and
nothing is quoted from a posting.

SponsorJobs received 12 requests and no job page was opened. ZipRecruiter
received three: `robots.txt` on two hosts and `llms.txt`, the one path that
its rules allow.

Two points the maintainers should know:

- Requests to one host inside one script were 6 seconds apart. The gap
  between two scripts was not timed.
- Six of the SponsorJobs requests went out after its terms were read: the two
  listing pages, two sitemaps and two role pages. The terms forbid automation
  frameworks and harvesting above normal human browsing.

### SponsorJobs

It lists United Kingdom jobs at employers licensed to sponsor a visa,
gathered from public job boards and employer career sites [S3].

**robots.txt** [S1] answers 200. The `*` group allows `/` and disallows
`/api/`, the account paths and the filtered listing addresses, among them
those with `q=`, `sort=` and `page=`. It sets no `Crawl-delay`. It carries
the content signals `search=yes`, `ai-input=yes` and `ai-train=yes`.

**Terms.** The [terms of use](https://sponsorjobs.co/terms), version
2026-11-09, say "By using the site you agree to these terms" [S2]. Section 4
forbids the visitor to:

> Scrape, crawl, or programmatically harvest data from the site at volumes
> that exceed normal human browsing. Use of headless browsers, automation
> frameworks, or distributed scraping infrastructure is prohibited.

and to:

> Resell, republish, or redistribute any meaningful portion of the site's
> data without our prior written permission.

Section 5 adds that "bulk extraction or republishing of the underlying
database is not permitted", and allows a visitor to share the address of a
single listing. The bot would store titles, companies and summaries and post
them run after run. This ADR reads that as republishing a meaningful portion,
and under ADR-007 a doubt means no. The
[privacy policy](https://sponsorjobs.co/privacy) was searched for words about
robots, scraping, copying and reuse; the matches are about how the site
blocks scrapers and about the data of its own users.

**Public path.** No API or feed was found: the home page links none and
`/api/` is disallowed. The listing pages and sitemaps answer with no login.
`page=` is disallowed, so a listing cannot be paged. The manifest of the site
says that a free account "is needed to apply or to view more than a few job
and company pages a day" [S3], so an adapter could not read the job pages
without an account, which criterion 3 of ADR-007 does not allow.

**Recent software jobs open to Brazil: 0 of 42.** How it was measured:

- The first page of the roles "software engineer" [S4] and "developer" [S5]
  was read from the HTML, 30 cards each, 60 distinct jobs.
- "Recent" is a card dated in hours, days or up to four weeks. 42 jobs pass.
  Cards dated in months or years are left out.
- "Open to Brazil" is the measure of ADR-014: the location says worldwide,
  Brazil or Latin America. No card does.

Every one of the 42 cards shows a place in the United Kingdom; three add more
places that the card does not name. They are 1 remote, 21 hybrid, 5 on site
and 15 with no work model. The labels say that 11 adverts offer sponsorship,
30 can be sponsored from abroad and 1 may sponsor. R-004 would accept the
on-site and hybrid ones as United Kingdom jobs, so someone in Brazil who
obtains a visa could apply. The one remote card names no scope beyond
London.

The sample is the first page of each role, not a random one. The same pages
announced 816 software engineer jobs and 407 developer jobs.

### ZipRecruiter

**robots.txt** [S6] answers 200. Named groups allow search engines, link
previews and some AI agents. None names `Vacant`, so the `*` group applies:

```text
User-agent: *
Allow: /llms.txt
Disallow: /
```

The file of `api.ziprecruiter.com` is identical [S7].

**Public path.** The manifest [S8] publishes two routes: an MCP server at
`https://api.ziprecruiter.com/mcp`, described as "Read only, no auth
required", and Markdown pages under `/c/` and `/Jobs/` on request. Both are
on paths that `robots.txt` disallows for `Vacant`. Section 2 of ADR-007
covers every request, documented APIs included, so neither was requested, nor
was the MCP documentation. There is no public path for Vacant.

**Terms.** The
[Global Terms of Use](https://www.ziprecruiter.com/terms) were not read, since
the path is disallowed. The address comes from a web search [S9]. Under ADR-021,
terms that cannot be read are not silent.

**Recent software jobs open to Brazil: not measured.** Every way to count
them, the job pages and the `search_jobs` tool of the MCP server, reads a
disallowed path. No number is claimed. The address patterns in the manifest
use cities and state abbreviations, which suggests a directory shaped for the
United States. That is an inference, not a count.

## Options

- **Read the SponsorJobs listing pages.** No login and allowed by
  `robots.txt`. Rejected: the terms forbid republishing without written
  permission, and the job pages are limited without an account.
- **Use the ZipRecruiter MCP server.** Official and with no key. Rejected:
  `robots.txt` disallows it for `Vacant`.
- **Send a User-Agent that a named group allows.** Rejected: ADR-007 forbids
  any other identity.
- **Ask for permission.** The maintainers do not write to sources.
- **Do not collect.** No new risk and no new source.

## Decision

Do not build an adapter for either source.

| Source | Terms | Public path | Decision |
| --- | --- | --- | --- |
| SponsorJobs | Forbid reuse | HTML listings only | Reject |
| ZipRecruiter | Not readable | None for `Vacant` | Reject |

No source is accepted, so this ADR proposes no adapter issue.

## Consequences

- **Easier.** Two candidates are settled. No adapter, list or key is added.
- **Harder.** The visa sponsorship jobs of SponsorJobs stay out of reach.
- **To watch.** SponsorJobs may publish a feed or terms that allow reuse.
  ZipRecruiter may open its API host in `robots.txt`; its terms then need to
  be read. Each is a reason for a new ADR that supersedes this one.
- **Spec.** `specs/005-collect-jobs/spec.md` needs no change. This ADR edits
  no protected file.

## Checklist (ADR-007, section 10)

```text
Source:            SponsorJobs
Host(s):           sponsorjobs.co
Access date:       2026-12-24

Terms
[x] Terms page found: https://sponsorjobs.co/terms
[x] Quote that allows or forbids: forbids, see the section above
[ ] Public API, feed or export exists: none found
[ ] No login, key form or bypass is needed: account needed for job pages

robots.txt
[x] Fetched on the access date: 200
[x] Paths needed are allowed for "Vacant": listing and job pages
[x] Crawl-delay: none

Collection
[ ] Requests per run fit the interval: not studied, terms forbid
[x] Responses fit the 2 MiB limit: largest page read was 210 KB
[ ] Responses give ETag or Last-Modified: not on every page
[ ] Fields of section 7 can be filled: not studied
[ ] No personal data is read, or it is dropped: not studied
[ ] Fixture is hand-written: not applicable

Decision
[x] Rejected: the terms forbid republishing the data
[x] How to stop the source: not applicable, no source is built
```

```text
Source:            ZipRecruiter
Host(s):           www.ziprecruiter.com, api.ziprecruiter.com
Access date:       2026-12-24

Terms
[ ] Terms page found: https://www.ziprecruiter.com/terms, not read
[ ] Quote that allows or forbids: not known
[x] Public API, feed or export exists: MCP server, disallowed
[x] No login, key form or bypass is needed: none, says the manifest

robots.txt
[x] Fetched on the access date: 200 on both hosts
[ ] Paths needed are allowed for "Vacant": no
[x] Crawl-delay: none

Collection
[ ] Not studied: robots.txt disallows the paths

Decision
[x] Rejected: robots.txt disallows every path but /llms.txt
[x] How to stop the source: not applicable, no source is built
```

## Sources

Accessed 2026-12-24.

- S1: robots.txt of `sponsorjobs.co`: <https://sponsorjobs.co/robots.txt>
- S2: SponsorJobs terms of use: <https://sponsorjobs.co/terms>
- S3: SponsorJobs manifest: <https://sponsorjobs.co/llms.txt>
- S4: SponsorJobs software engineer jobs:
  <https://sponsorjobs.co/visa-sponsorship-jobs/software-engineer>
- S5: SponsorJobs developer jobs:
  <https://sponsorjobs.co/visa-sponsorship-jobs/developer>
- S6: robots.txt of `www.ziprecruiter.com`:
  <https://www.ziprecruiter.com/robots.txt>
- S7: robots.txt of `api.ziprecruiter.com`:
  <https://api.ziprecruiter.com/robots.txt>
- S8: ZipRecruiter manifest: <https://www.ziprecruiter.com/llms.txt>
- S9: ZipRecruiter Global Terms of Use, address only, page not read:
  <https://www.ziprecruiter.com/terms>
