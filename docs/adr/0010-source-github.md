# ADR-010: GitHub as a source

Status: accepted
Date: 2026-12-12

## Question

Can Vacant collect jobs from GitHub within its terms, and how? GitHub is not
one source. The real sources are public community repositories where jobs
are posted as issues, so the unit of a source is a repository and the
decision is about a method plus a short list of approved repositories. This
ADR follows the gates and the checklist of ADR-007 and satisfies R-012 of
`specs/005-collect-jobs/spec.md`. The maintainer confirmed the reading of
the job-board clause of the GitHub terms: the bot does not sell personal
data, and it drops the author and the contact data.

The first version of this ADR looked only at Brazilian repositories in
Portuguese, because the discovery search was "vagas in:name". That was a
bias of the research, not a rule: R-012 allows "other global sources", and
`specs/003-job-model/spec.md` accepts any country and any currency. The
maintainer wants English jobs that pay in a strong currency (USD, EUR, GBP,
CAD, AUD, CHF) and are open to candidates in Brazil. This revision adds a
second round of discovery in English and keeps the first round.

## Evidence

Access date: 2026-12-12. Every request was unauthenticated, used the
User-Agent of ADR-007, and was sent at least 5 seconds after the previous
one. No token or credential was used (ER-009). Issue bodies were read only
to find the structure of the posts, never in bulk, and nothing quoted from a
post is kept here.

### Gate 1: terms

The terms read were the GitHub Terms of Service (effective 2026-04-27) [S1]
and the Acceptable Use Policies [S2]. Section H of the Terms holds the API
terms [S1]. The sentences that decide:

- API terms: "You may not use the API to download data or Content from
  GitHub for spamming purposes, including for the purposes of selling
  GitHub users' personal information, such as to recruiters, headhunters,
  and job boards." [S1, section H]
- Same limit for any collection: information from the Service, scraped or
  collected through the API, may not be used for spamming, including
  "sending unsolicited emails to users or selling personal information,
  such as to recruiters, headhunters, and job boards", and its use must
  follow the GitHub Privacy Statement [S2, Information Usage Restrictions].
- Scraping is defined as extraction by a bot or crawler; the same page says
  scraping "does not refer to the collection of information through our
  API" [S2]. Vacant uses the API only.
- Abuse or excessively frequent API requests may lead to suspension of the
  access, and GitHub alone decides what is excessive [S1, section H].

Does the bot break these clauses? Plainly: no, on one condition. The
clauses forbid spam and the sale of personal information about users. The
bot sends no e-mail, sells nothing, and posts a short summary of a job
offer, with a link back to the issue, into a community Discord forum. The
condition is that the bot never stores or posts personal data of the author
or of a contact (section 4 of the decision): a bot that kept names, e-mails
or profile links of the people who post jobs would fall into the clause
about job boards. The word "job boards" in the clause is aimed at the sale
of personal information. The maintainer confirmed this reading when it
accepted the ADR: the bot does not sell personal data and drops the author
and the contact data.

### Gate 1: robots.txt

| Host | Status | Effect under section 2 of ADR-007 |
| --- | --- | --- |
| `github.com` | 200 [S3] | Group `*`: 282 `Disallow`, none is `/` |
| `api.github.com` | 404 | Unavailable: all paths allowed |
| `docs.github.com` | 200 | Group `*` with no rule: all paths allowed |

`github.com` says that anyone who wants to crawl should contact GitHub and
points to the API instead [S3]. The adapter therefore calls only
`api.github.com`, and never fetches a page of `github.com`: the issue URL
is stored and linked, not requested. The disallowed paths of `github.com`
(for example `/*/*/issues/new`) are not used.

### Gate 1: rate limits and good practice

| Limit | Value |
| --- | --- |
| Primary, unauthenticated | 60 requests per hour, per IP address [S4] |
| Primary, authenticated | 5,000 requests per hour for a user [S4] |
| Secondary | 100 concurrent requests, 900 points a minute [S4] |
| After a limit | 403 or 429, see the list below [S4, S5] |

- After a limit, obey `retry-after`; when `x-ratelimit-remaining` is 0, wait
  for `x-ratelimit-reset` [S4, S5].
- Requests should be serial, not concurrent [S5].
- Most endpoints return `etag`, and many `last-modified`; a `304 Not
  Modified` is free for the primary limit only when the request is
  authorized with an `Authorization` header, so unauthenticated 304s still
  count [S5].
- The issues endpoint can be used without authentication for public
  repositories [S6]. It also returns pull requests, which carry a
  `pull_request` key [S6].

The gates pass: the terms allow the API for this use, the API hosts are not
blocked, and the limits fit the plan below. The reading of the clause
above was confirmed by the maintainer, so nothing blocks the gates.

### Candidates in Portuguese (first round)

Discovery used one repository search for names with "vagas" (Search API,
unauthenticated, two calls [S7]), then one listing of the 30 newest open
issues of each of six repositories [S6]. "New" counts non-PR issues created
since 2026-11-14. Posts were classified by title and labels. The sample is the
newest page only.

| Repository | Open | New (28 d) | Form or labels | License | Decision |
| --- | --- | --- | --- | --- | --- |
| backend-br/vagas | 30+ | 9 | Form, labels | MIT | Approve |
| DevOps-Brasil/Vagas | 8 | 5 | Form, labels | MIT | Approve |
| frontendbr/vagas | 10 | 7 | Template, labels | MIT | Defer |
| dotnetdevbr/vagas | 3 | 3 | Labels | MIT | Defer |
| soujava/vagas-java | 12 | 10 | Labels | none | Drop |
| remotejobsbr/design-ux-vagas | 15 | 0 | Labels | MIT | Drop |

- **backend-br/vagas.** An issue form fills the level, hiring regime, work
  model, location and stack labels, and has a salary-range field. The
  maintainers review posts with an automated triage, close a refused post
  with a comment, check the apply links, and add a `verificada` label [S8].
  The README has no rule on reuse of the posts beyond the MIT license of the
  repository.
- **DevOps-Brasil/Vagas.** An issue form has fields for level, work model,
  location, hiring type, currency, salary range and stack. Bots add labels
  from the content, including a label that says the salary is given. The
  salary is optional [S9].
- **frontendbr/vagas.** None of the sampled posts has a salary heading, and
  the maintainers review posts against a rule list [S10]. Deferred because
  R-003 would reject most posts; revisit if the template adds a salary.
- **dotnetdevbr/vagas.** Three new posts in four weeks and no salary label.
  Deferred for volume.
- **soujava/vagas-java.** The API shows no license, and the new posts have
  near-identical templated titles, so the origin of the posts is not clear.
  Dropped: no stated terms for reuse.
- **remotejobsbr/design-ux-vagas.** No post since 2026-07-10. Dropped as
  dead.
- Also seen and dropped without a listing: react-brasil/vagas, qa-brasil/
  vagas, vuejs-br/vagas, datascience-br/vagas and techmagiccube/vagas (last
  push in 2023 or 2024), alinebastos/vagas-junior-estagio (no open issue),
  backend-pt/vagas, frontend-pt/vagas and nodejsdevbr/vagas (one or no
  open issue), and the SouJunior repositories (applications, not posts).

### Candidates in English (second round)

Discovery used 4 repository searches [S7], sorted by stars, for "remote
jobs", "hiring" in the name, "job board" and "who is hiring", all with
`archived:false`. Of the 80 repositories on the first pages, the ones that
could hold jobs as issues were judged with one listing of the 30 newest open
items each [S6], 6 calls, and one README read [S11]. The others were judged
from the search data only (name, description, open count, last push,
license) and are marked below.
"New" counts non-PR issues created since 2026-11-14.

| Repository | Issues | New (28 d) | Language | License | Decision |
| --- | --- | --- | --- | --- | --- |
| rebase-network/who-is-hiring | 909 open | 22 of 29 | Chinese | CC0 | Defer |
| matildaexp/remote-latam | 2 | 0 | English | none | Drop |
| remoteintech/remote-jobs | 4 | 0 | English | NOASSERTION | Drop |
| zero-to-mastery/ZtM-Job-Board | 2 | 0 | English | MIT | Drop |
| hacker-job/hacker-job | 0 | 0 | English | MIT | Drop |
| tramcar/awesome-job-boards | 0 (30 PRs) | 0 | English | none | Drop |
| lukasz-madon/awesome-remote-job | PRs | n/a | English | none | Drop |
| poteto/hiring-without-whiteboards | Search data | n/a | English | MIT | Drop |

- **rebase-network/who-is-hiring.** The only repository found with real
  issue volume. Hiring teams open an issue per job and the maintainers lay
  out the list; the README says the jobs are published by the hiring side
  and that the community takes no responsibility for them [S11]. The posts
  are written for the Web3 and crypto industry and for China and Hong
  Kong. Pay is often in RMB or in USD. The repository is CC0, but that
  license covers the repository, not a promise about the text of each post.
  Deferred, not dropped, for relevance, not for language: no sampled title
  names Brazil or LATAM, and 1 of 29 is complete under R-003. It is
  reconsidered if its posts start to name Brazil or LATAM.
- **matildaexp/remote-latam.** LATAM-focused by its name, but the newest
  open item is from 2024-07 and there is no license. Dropped as dead and
  with no stated terms.
- **remoteintech/remote-jobs.** 12 of the 16 newest open items are pull
  requests, the 4 issues are not new, and the license is not asserted.
  Dropped: no flow of postings as issues.
- **zero-to-mastery/ZtM-Job-Board.** 2 open issues, none new in 28 days.
  **hacker-job/hacker-job.** No open issue. Both dropped for volume.
- **tramcar/awesome-job-boards, lukasz-madon/awesome-remote-job,
  poteto/hiring-without-whiteboards.** Curated lists of links or companies
  that change by pull request. They hold no postings, and two have no
  license. Dropped as off-scope.
- Also seen in the searches and not listed: job board applications (code,
  not jobs), regional lists (for example for Spain, Germany and China),
  repositories with no push since 2022 to 2024, and repositories with no
  license.

Result, plainly: the English search found no repository worth an adapter.
Among the public repositories where jobs are posted as issues, the English
ones are either lists maintained by pull request or dead, and the one that
is alive shows no sign of being open to Brazil.

### Yield of the best candidates

Only one repository from the English search qualifies for a count, so the
two best are `rebase-network/who-is-hiring` and, for comparison,
`backend-br/vagas`, which turned out to hold English posts too. The counts
are on the newest page of 30 items of each, by title and by the named
sections of the form (a section was read only to count a figure, a currency,
a period or a place; nothing is quoted). `backend-br/vagas` was listed again
on 2026-12-12 for this count.

| Measure | rebase-network | backend-br/vagas |
| --- | --- | --- |
| Issues in the sample | 29 | 30 |
| Posts in English | 0 | 3 (English form) |
| Remote | 19 (title) | 18 (label) |
| Figure in USD, EUR, GBP, CAD, AUD or CHF | 6 (title) | 2 (section) |
| Figure, currency and period (R-003) | 1 | 2 |
| Strong currency and R-003 complete | 1 | 1 |
| Names Brazil or LATAM | 0 | 6 |

- In `backend-br/vagas`, 3 of 30 posts use an English form. All 3 are
  remote and contract work. One gives a USD range per month for Latin
  America, one says the pay is told in the application, and one is paid on
  commission. The 2 posts with a figure, a currency and a period are that
  USD post and one post that gives a BRL hourly rate. A fourth post gives a
  EUR range with no period.
- So the goal of the maintainer (English, strong currency, open to Brazil)
  is met by 1 post in 30 in the best repository, about one a month. The 6
  posts that name Brazil or LATAM are 4 Brazilian ones and 2 Latin
  American ones.
- In `rebase-network`, 5 more titles give a USD figure with no period, which
  a maintainer could read as per month; with that guess the share is about 1
  in 5, but R-003 does not allow the guess. None of the 29 titles names
  Brazil or LATAM, none is in English, and 16 name an operations, business
  development, product, support, tax or media role (some also list
  developer roles). "Open to Brazil" is not shown by the evidence.
- Compared with the Portuguese posts (2 in 30 complete in R-003 terms, one
  in BRL and one in USD), the English search does not add yield by itself.
  The English posts that exist are in an approved repository.

### Country, contract type and language policy

The maintainer took the decisions below. The details belong to a spec issue:
this ADR writes no new rule and edits no spec.

**Country (R-004).** R-004 rejects a job whose country cannot be determined.
In `rebase-network`, 19 of 29 titles are remote and 17 of those name no city
or country, so 17 of 29 sampled posts would be rejected with
`country-missing`; the other 10 titles are not remote. The same happens in
the approved repository: the 3 English-form posts of `backend-br/vagas` say
"Latin America" or give no location, so all 3 would be rejected with
`country-missing`, including the only post that meets the goal of the
maintainer. For "remote, worldwide" or "remote, LATAM" posts the extractor
can record nothing reliable: a worldwide job has no country, and a LATAM job
has several. The options:

1. Record the country of the company when the post names it, and reject
   otherwise. Simple, and it rejects most worldwide posts.
2. A per-repository default country in the configuration (for example `BR`
   for the Portuguese repositories). Right for a Brazilian form, wrong for
   a global one, and wrong for the English form of `backend-br/vagas`,
   whose posts say "Latin America": it would label them by guess.
3. A spec change that defines a value for "worldwide" and a rule for "LATAM
   or a list of countries". Needed before any global source is built.
4. Keep rejecting such posts. Safe, and it makes every global source nearly
   empty.

Decision of the maintainer: option 3. `specs/003-job-model/spec.md` will be
amended to accept a worldwide or regional scope (for example worldwide,
LATAM, or a list of countries) for remote jobs, and a remote job that is
not open to Brazil is rejected. There is no default country per repository.
A Portuguese-form post gets its country from the location section (a state
or a city implies BR), as the field table says. The English variant of the
extractor waits for that spec change, and until then a post that names only
a region is rejected with `country-missing`.

**Contract type (R-002).** The catalog has only CLT and PJ, and an English
post says full time, part time or contractor. Decision of the maintainer:
the contract type catalog will be made neutral, because CLT and PJ do not
exist outside Brazil. CLT and PJ stay as the Brazilian cases, and the final
list of values goes in the spec issue.

**Language policy (R-005), by title words only.** Of the 29 sampled titles
of `rebase-network`, 8 name a language: Go (4), C++ (2), Java (1) and
Node.js (1). The policy would reject at most 1 of 29: the Node.js backend
post, if no other language and no Nest.js is named, because JavaScript is
banned in the backend area. The other 7 pass, and 21 of 29 name no language
and are not rejected by the policy. Posting language is a separate point:
R-004 records any BCP 47 tag, and the maintainer decided that there will be
no restriction by posting language.

### Fields of the best candidates

The examples are written by hand from the structure of one issue each. No
name, e-mail, phone, profile link or quoted text of a post is kept. The
first two come from the Portuguese round and the third is the best English
example, found inside an approved repository.

1. `backend-br/vagas` issue 12493, opened 2026-11-07. Labels give the level
   (junior), the hiring regime (PJ), the work model (remote) and the stack
   (JavaScript, Python, TypeScript and others). The title carries the work
   model in brackets, the role and the company after the word "na". The
   location section says Brazil, any city, so the country is BR. The salary
   section gives a reference rate in BRL per hour, so the salary, the
   currency and the period (hour) are readable. The apply section holds the
   way to apply. Area is not a field: it comes from the role words and the
   stack.
2. `DevOps-Brasil/Vagas` issue 507, opened 2026-11-18. Labels give the level
   (Pleno), the regime (CLT), the work model (remote), the state (RJ) and the
   stack. The form has a currency field with BRL and a salary-range section
   with two amounts in BRL described as gross. The period is not written, so
   a monthly period would be an assumption: R-003 needs it, and the
   extractor rejects the post unless a maintainer approves the assumption for
   a CLT job.
3. `backend-br/vagas` issue 12495, opened 2026-11-18, the best English
   example (the English form of the same repository). It is written in
   English, with its own section names: work model, contract type, location,
   salary range, job description and how to apply. The work model is remote.
   The contract type says contractor and PJ, so the contract is PJ. The
   salary range gives a USD range per month, so the salary (two amounts in
   minor units), the currency and the period (month) are readable, and the
   currency is a strong one. The location says Latin America, so the post
   is open to Brazil but names no country: under R-004 the extractor cannot
   record one and the post would be rejected with `country-missing` (see
   the decision below). The posting language is `en`. This one post is the
   whole yield of the maintainer's goal in the sample.

| Field of R-001 and R-003 | Where it is read |
| --- | --- |
| Title, company | Title; company after the word "na" or a dash |
| Source URL | `html_url` of the issue |
| Contract type | Regime label, or the form section |
| Work model | Work-model label, or the title prefix |
| Level | Level label |
| Area | Role words in the title and the stack labels |
| Salary, currency, period | Salary section; currency field if any |
| Country | Location section; the Brazilian state or city implies BR |
| Posting language | Detected from the text |
| Stack languages | Technology labels |
| Published date | `created_at` of the issue |
| Apply link | The apply section, only when it is an http or https link |
| Short summary | The first words of the job description, cut by the extractor |

Salary is the weak field. In the 30 newest issues of `backend-br/vagas`, 10
use the Portuguese form, and 9 of them have a salary section. Only 2 of those
9 hold a figure ("a combinar", an unfilled answer, a stock option offer and
a training grant are not a salary), and only one of the two has a period.
Counting the 3 English-form posts, 2 of 30 posts are complete under R-003
(one BRL hourly rate and one USD monthly range), and with `REQUIRE_SALARY`
on, the salary rule alone leaves about one job in 15 posts, a few a month
at the volume seen. In `DevOps-Brasil/Vagas`, 1 of 8 newest issues carries
the label for a stated salary.

Note, 2026-12-18: the switch REQUIRE_SALARY no longer exists. A job without a
salary is accepted with the salary kind none and ranks below the others.

## Options

- **Build the adapter for all candidates.** Rejected: two candidates have no
  salary field, one has no license, one is dead, and the only live result of
  the English search shows no sign of being open to Brazil.
- **Build with limits.** One adapter for the method, a fixed list of two
  approved repositories, open issues only, no search. Cost: a few requests a
  day. Gain: a small, steady flow of jobs from two moderated communities,
  inside the terms.
- **Do not build.** Nothing breaks, but it drops the only public source seen
  so far with structured posts, labels and open licenses.

## Decision

Build with limits, because the gates pass and two moderated repositories
post 14 new posts in four weeks in a fixed form, but only 2 of 30 posts (1
in 15) are complete under R-003, so the adapter starts small and is limited
to two repositories.

The English search changes the list by nothing: no English repository is
approved, because none is alive with postings that can be read (see the
second round above). The English and strong-currency jobs that exist come
from the approved `backend-br/vagas`, which has an English form, and they
are about one post in 30. GitHub issues are the wrong place to look for
English volume. Three other kinds of global source each need their own ADR,
not this one, by the route of R-012, and none was examined here:

- public feeds or APIs of remote-job boards;
- national applicant tracking systems (ATS);
- international ATS.

For an ATS the unit of a source is a company, not a repository: each
company that publishes its jobs through one is a candidate to be approved
on its own. No product is decided by this ADR.

The model, one sentence each:

1. **Unit and name.** A source is one repository, named `github:<owner>/
   <repo>` (for example `github:DevOps-Brasil/Vagas`); the name must fit the
   40 characters of R-001, so owner and repository together are at most 33
   characters.
2. **List.** The approved repositories are a fixed list in the configuration,
   in priority order: `backend-br/vagas` and `DevOps-Brasil/Vagas`. The bot
   never searches GitHub, and a new repository needs its own entry in this
   ADR through a checklist of ADR-007.
3. **Switch.** Each repository has an `enabled` flag in the configuration,
   which is the switch of section 8 of ADR-007: disabling it ends all
   requests for that repository.
4. **What is read.** Open issues only (`state=open`), skipping every item
   with a `pull_request` key. Fields read: number, URL, title, labels, body,
   creation date. Never read: the author, assignees, comments, reactions.
5. **Requests.** `GET /repos/{owner}/{repo}/issues?state=open&sort=created&
   direction=desc&per_page=50`, with `since` set to the time of the last
   good run and `If-None-Match` with the last `etag`. The first run reads up
   to 2 pages, then it stops. The calls are serial, 1 per 5 seconds, and
   only to `api.github.com`. A page of 50 is about 440 KB by the size of the
   30-issue page of `backend-br/vagas` (263 KB), under the 2 MiB limit.
6. **Token.** Not needed to start: 2 repositories need 2 calls per run, far
   under 60 per hour. A token is recommended because unauthenticated 304s
   count, and the IP address of a host is shared. If used, it is a
   fine-grained personal access token with read-only access to public
   repositories and no other permission [S6]. Its value lives only in the
   configuration, and a new configuration key will be needed; this ADR edits
   no protected spec, and a maintainer adds the key.
7. **Personal data.** The extractor reads the labels, the title and the
   named sections, and builds the candidate from those only. It does not
   copy the author, mentions, e-mail addresses, phone numbers or links to
   profiles, and it keeps an apply link only when it is an http or https
   link. Contact data in a section is dropped before the candidate exists.
8. **Duplicates.** A job posted in two repositories is handled by the
   fingerprint of R-009: the first repository in the configuration order
   keeps the job and the second is counted as a duplicate.
9. **Budget.** At steady state a run costs 2 requests, 10 seconds at 1 per
   5 seconds, for an interval of at least 1 hour: 2 calls an hour against 60
   unauthenticated. The first run costs up to 4 requests, 20 seconds.
10. **Rate-limit answers.** A 403 or 429 with `x-ratelimit-remaining` 0 or a
    `retry-after` header is a rate limit, not a refusal: it follows section
    6 of ADR-007 (the run ends, no request until the time stated). Any other
    401 or 403 follows the three-run rule of section 6.
11. **Extractor per repository.** Each approved repository has its own
    extractor, because the forms differ. `backend-br/vagas` has two
    forms, the Portuguese one and the English one (3 posts in 30 use the
    English one). Only the Portuguese variant is built now; the English
    variant waits for the spec change of item 13. `DevOps-Brasil/Vagas`
    needs one extractor.
12. **Currencies.** The extractor reads any ISO 4217 currency from the
    salary section or the currency field, as R-003 allows. It does not
    filter by currency and does not convert: the maintainer's strong
    currencies (USD, EUR, GBP, CAD, AUD, CHF) are accepted like BRL.
13. **Decisions of the maintainer.** They do not block the adapter for the
    Portuguese posts. (a) `specs/003-job-model/spec.md` will be amended to
    accept a worldwide or regional scope (for example worldwide, LATAM, or a
    list of countries) for remote jobs, and a remote job that is not open to
    Brazil is rejected; until then there is no default country and a post
    that names only a region is rejected with `country-missing`. (b) The
    contract type catalog will be made neutral, with CLT and PJ kept as the
    Brazilian cases. (c) There will be no restriction by posting language.
    The new rules and the final list of values go in a spec issue, not here;
    the English variant of the extractor waits for that spec change.

Note, 2026-12-20: the switch of item 3 is not a configuration key. R-016
allows only three environment variables, so the approved repositories and
their `enabled` flags are a fixed list in the code (`approvedSources` in
`cmd/vacant/collect.go`), which is the switch of section 8 of ADR-007;
turning a repository on is a code change reviewed like any other. The M3
review also found that the adapter reads less than items 4 and 5 decide (no
`since`, one page, no number or labels) and that neither repository has an
extractor. The issues #397, #398 and #399 close that gap, #396 gives the
two repositories one shared client before they are turned on, and #400
turns the sources on.

## Consequences

- **Easier.** Two moderated repositories, MIT-licensed, give structured posts
  at a cost of 2 requests per run, and nothing is stored beyond ADR-007
  section 7. Issue #81 (the GitHub adapter) can start from this model.
- **Harder.** The yield is low: salary is mandatory and 2 of 30 posts (1 in
  15) are complete under R-003. A maintainer may decide to relax
  `REQUIRE_SALARY` for these sources or to approve a monthly period for CLT
  posts, but this ADR does not change R-003. The extractors need one parser
  for the form of each repository, and they break when a repository changes
  its form.
- **To watch.** The count is one page of 30 issues on one date; the 5 second
  rate leaves a wide margin, but a shared IP address can exhaust the 60 per
  hour of unauthenticated calls, which is the trigger to add a token. A
  maintainer may later approve `frontendbr/vagas` if its template adds a
  salary field, or reconsider `rebase-network/who-is-hiring` if its posts
  start to name Brazil or LATAM. The one post in 30 that meets the English
  goal is not collected: its English variant is not built, and such a post
  would be rejected with `country-missing`, until the spec change of item 13
  is made.
- **Spec.** `specs/005-collect-jobs/spec.md` lists GitHub as a candidate and
  needs no change. The configuration key for the token and the list of
  repositories need a spec change before code (ER-001), and so do the
  decisions of item 13 for `specs/003-job-model/spec.md`: a spec issue
  carries them. This ADR edits no protected file.

## Checklist (ADR-007, section 10)

```text
Source:            github:backend-br/vagas, github:DevOps-Brasil/Vagas
Host(s):           api.github.com
Access date:       2026-12-12

Terms
[x] Terms page found: https://docs.github.com/en/site-policy/github-terms/github-terms-of-service
[x] Quote that allows or forbids automated access: API use is allowed;
    spam and sale of personal data to job boards are forbidden (section H)
[x] Public API exists: https://docs.github.com/en/rest
[x] No login, key form or bypass is needed

robots.txt
[x] Fetched api.github.com/robots.txt on the access date: 404 (allowed)
[x] Paths needed by the adapter are allowed for "Vacant": /repos/*/issues
[x] Crawl-delay: none

Collection
[x] Requests per run, at 1 per 5 s, fit the interval: 2 per run
[x] Responses fit the 2 MiB limit: about 440 KB for 50 issues (estimate
    from a measured 263 KB for 30)
[x] Responses give ETag: yes
[x] Fields of section 7 can be filled without storing the full text
[x] No personal data is read, or it is dropped by the extractor
[ ] Fixture is hand-written, with no personal data: to do in issue #81

Decision
[x] Accepted with limits: two repositories, open issues only
[x] How to stop the source: set `enabled` to false for the repository
```

## Sources

Accessed 2026-12-12.

- S1: GitHub Terms of Service, effective 2026-04-27, section H:
  <https://docs.github.com/en/site-policy/github-terms/github-terms-of-service>
- S2: GitHub Acceptable Use Policies, Information Usage Restrictions:
  <https://docs.github.com/en/site-policy/acceptable-use-policies/github-acceptable-use-policies>
- S3: robots.txt of github.com, api.github.com and docs.github.com:
  <https://github.com/robots.txt>
- S4: Rate limits for the REST API:
  <https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api>
- S5: Best practices for using the REST API:
  <https://docs.github.com/en/rest/using-the-rest-api/best-practices-for-using-the-rest-api>
- S6: REST API endpoints for issues:
  <https://docs.github.com/en/rest/issues/issues>
- S7: Search API, repositories (6 calls in all: 2 with "vagas in:name" and
  4 in English, "remote jobs", "hiring", "job board", "who is hiring"):
  <https://api.github.com/search/repositories>
- S8: README of `backend-br/vagas`: <https://github.com/backend-br/vagas>
- S9: README of `DevOps-Brasil/Vagas`:
  <https://github.com/DevOps-Brasil/Vagas>
- S10: README of `frontendbr/vagas`: <https://github.com/frontendbr/vagas>
- S11: README of `rebase-network/who-is-hiring`:
  <https://github.com/rebase-network/who-is-hiring>

## Amendment 2026-12-24: more repositories

Amendment status: proposed until a maintainer merges it.

This amendment answers issue #535. The salary is now optional (R-003), so
the reason that deferred `frontendbr/vagas` is gone. It looks at seven
repositories and changes the list of item 2 of the decision. The terms
page still has effective date 2026-04-27 and the same API sentence about
job boards [S1], and `api.github.com/robots.txt` still answers 404, so the
gates of this ADR hold.

### Amendment evidence

Access date: 2026-12-24. Every request was unauthenticated, used the
User-Agent of ADR-007, and was sent at least 5 seconds after the previous
one. For each repository: its metadata [S12], the 50 newest issues of any
state [S6], its file list [S13], its post template and its README [S14].
Only counts, titles, labels and section names were read out of the posts,
and nothing personal is kept here.

"New" counts non-PR issues created since 2026-11-26 (28 days), open or
closed. It differs from the first rounds of this ADR, which listed open
issues only. Every window fits inside the first page of 50.

| Repository | New | Still open | Newest post | License | Decision |
| --- | --- | --- | --- | --- | --- |
| frontendbr/vagas | 5 | 5 | 2026-12-14 | MIT | Approve |
| dotnetdevbr/vagas | 1 | 1 | 2026-12-01 | MIT | Defer |
| androiddevbr/vagas | 0 | 0 | 2026-10-30 | MIT | Defer |
| flutterbr/vagas | 0 | 0 | 2026-08-05 | MIT | Defer |
| phpdevbr/vagas | 4 | 0 | 2026-12-10 | MIT | Drop |
| Gommunity/vagas | 0 | 0 | 2026-09-24 | MIT | Defer |
| CocoaHeadsBrasil/vagas | 0 | 0 | 2026-10-14 | MIT | Defer |

The license is the one the API reports for the repository [S12]. No
repository is archived.

Form of the posts, from the template [S14] and the 20 newest issues:

| Repository | Template sections | Labels on posts | Salary field |
| --- | --- | --- | --- |
| frontendbr/vagas | Markdown headings | 19 of 20 | none |
| dotnetdevbr/vagas | Markdown headings | 20 of 20 | none |
| androiddevbr/vagas | Markdown headings | 17 of 20, 17 Stale | none |
| flutterbr/vagas | Markdown headings | 17 of 20, all stale | none |
| phpdevbr/vagas | Markdown headings | 0 of 20 | none |
| Gommunity/vagas | Markdown headings | 2 of 20 | none |
| CocoaHeadsBrasil/vagas | Markdown headings | 7 of 20 | none |

All seven templates are free Markdown, not issue forms, so a poster may
change or delete a section.

### Amendment decisions

- **frontendbr/vagas: approve.** It has 5 new posts, all open, the same
  volume that approved `DevOps-Brasil/Vagas`. The sections are those of
  the Portuguese form of `backend-br/vagas` in name (company, description,
  location, requirements, hiring, how to apply), the title has the place
  in brackets and the company after "na", and a workflow labels new issues
  with the work model, regime and level. A stale workflow marks a post
  after 60 days without activity and closes it 5 days later [S14]. The
  label is `Stale`, which R-010 already rejects.
- **dotnetdevbr/vagas: defer.** It has 1 new post, against 3 when it was
  first deferred for volume.
- **androiddevbr/vagas, flutterbr/vagas, Gommunity/vagas and
  CocoaHeadsBrasil/vagas: defer.** None has a new post in 28 days.
- **phpdevbr/vagas: drop.** PHP is banned everywhere (R-005), and the
  repository asks for PHP posts only, so it mostly gives rejections or a
  warning on a mixed stack. The 4 new posts were closed 5 to 14 days after
  they opened.

A deferred repository is reconsidered by a new amendment when its posts
return, with at least the volume of an approved one.

### Amendment consequences

- The approved list of item 2 becomes, in priority order,
  `backend-br/vagas`, `DevOps-Brasil/Vagas` and `frontendbr/vagas`. The
  source name `github:frontendbr/vagas` fits the 40 characters of R-001.
- `frontendbr/vagas` needs its own extractor (item 11), in an issue of its
  own. Until that extractor exists, the source is not turned on. Its posts
  have no salary section, so most jobs have the salary kind none.
- The budget of item 9 grows from 2 to 3 requests per run at steady state,
  still far under 60 an hour. The first run reads up to 2 pages.
- The same job can be posted in two repositories. One title of 2026-12-01
  appears in both `frontendbr/vagas` and `dotnetdevbr/vagas`. The
  fingerprint of R-009 includes the canonical URL, and each issue has its
  own, so item 8 does not hold for cross-posts: such a job is posted once
  per repository. This amendment changes no rule about it.

### Amendment checklist (ADR-007, section 10)

```text
Source:            github:frontendbr/vagas
Host(s):           api.github.com
Access date:       2026-12-24

Terms
[x] Terms page found: https://docs.github.com/en/site-policy/github-terms/github-terms-of-service
[x] Quote that allows or forbids automated access: API use is allowed;
    spam and sale of personal data to job boards are forbidden (section H)
[x] Public API exists: https://docs.github.com/en/rest
[x] No login, key form or bypass is needed

robots.txt
[x] Fetched api.github.com/robots.txt on the access date: 404 (allowed)
[x] Paths needed by the adapter are allowed for "Vacant": /repos/*/issues
[x] Crawl-delay: none

Collection
[x] Requests per run, at 1 per 5 s, fit the interval: 1 per run
[x] Responses fit the 2 MiB limit: 330 KB for 50 issues, measured
[x] Responses give ETag: yes
[x] Fields of section 7 can be filled, keeping at most 1500 units of text
[x] No personal data is read, or it is dropped by the extractor
[ ] Fixture is hand-written, with no personal data: to do with the extractor

Decision
[x] Accepted with limits: open issues only
[x] How to stop the source: set `Enabled` to false in `approvedSources`
```

### Amendment sources

Accessed 2026-12-24. S1 and S6 are listed above.

- S12: REST API endpoints for repositories:
  <https://docs.github.com/en/rest/repos/repos>
- S13: REST API endpoints for Git trees:
  <https://docs.github.com/en/rest/git/trees>
- S14: README, post template and workflows of the seven repositories:
  <https://github.com/frontendbr/vagas>,
  <https://github.com/dotnetdevbr/vagas>,
  <https://github.com/androiddevbr/vagas>,
  <https://github.com/flutterbr/vagas>,
  <https://github.com/phpdevbr/vagas>,
  <https://github.com/Gommunity/vagas> and
  <https://github.com/CocoaHeadsBrasil/vagas>
