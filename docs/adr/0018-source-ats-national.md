# ADR-018: national ATS and job platforms as sources

Status: accepted
Date: 2026-12-12

Note, 2026-12-24: ADR-021 amends this ADR. InHire and Quickin are accepted.
Solides, Remotar and GeekHunter stay rejected, now for terms that forbid. A
product with no terms for a visitor is no longer rejected for that alone.

## Question

Can Vacant collect jobs from Brazilian applicant-tracking systems (ATS) and
job platforms, and from the global portals that Brazilian candidates use?
This ADR covers 19 products: Gupy, InHire, Solides and Remotar; Glassdoor,
Indeed, Catho, Nube and CIEE; and ten more found by search (Vagas.com,
InfoJobs, Trampos.co, ProgramaThor, Coodesh, Revelo, GeekHunter, Pandape,
Quickin and Recrutei). It classifies each product, then follows the gates of
ADR-007 in order and stops at the first that fails, product by product. It
satisfies R-011 and R-012 of `specs/005-collect-jobs/spec.md`. Every product
stopped at the terms gate or earlier, so no job list was read and no sample
was counted.

For an ATS the unit of a source is a company career page, not the product.
The rule for adding a company is in the Decision, for the day a maintainer
reverses a rejection.

## Evidence

Access date: 2026-12-12. Every request was unauthenticated, used the
User-Agent of ADR-007, and was sent at least 5 seconds after the previous
one. No token or account was used (ER-009). No job list and no posting was
read, and nothing is quoted from a posting. No browser and no workaround was
used: a page that answers 403, or that holds no text without scripts, is
reported as it is. The sites are in Portuguese or English; the passages below
are paraphrased in English by the author (ER-002).

### Classification

| Product | Kind | Unit of a source |
| --- | --- | --- |
| Gupy | ATS, plus a job portal | A company career page |
| InHire | ATS | A company career page |
| Solides | ATS, plus a job portal | A company page |
| Remotar | Job board for remote jobs | The site |
| Glassdoor | Job board, with company reviews | The site |
| Indeed | Job board and aggregator | The site |
| Catho | Job board | The site |
| Nube | Internship agency and job board | The site |
| CIEE | Internship agency and job portal | The site |
| Vagas.com | Job board | The site |
| InfoJobs | Job board | The site |
| Trampos.co | Job board, creative and digital | The site |
| ProgramaThor | Job board for developers | The site |
| Coodesh | Developer marketplace, plus an ATS | The site |
| Revelo | Talent marketplace, staffing | None: no public job list |
| GeekHunter | Tech recruiting marketplace | The site |
| Pandape | ATS | A company career page |
| Quickin | ATS | A company career page |
| Recrutei | ATS | A company career page |

The kinds come from the home page of each product and from its terms or
policy [S3] [S4] [S9] [S12] [S15] [S17] [S19] [S26] [S28] [S30] [S32] [S34]
[S36] [S38] [S40] [S42] [S44]. Indeed says that it publishes jobs of other
sites automatically and links to them, which makes it an aggregator as well
[S19]. Whether Remotar collects
jobs from other sites was not decided, because its terms could not be read.
Catho, Nube and CIEE were classified from their names and home pages only,
because the first answers 403 to the bot and the other two show no terms.

### Gate 1: robots.txt

| Host | Status | Effect under section 2 of ADR-007 |
| --- | --- | --- |
| `www.gupy.io` | 200 [S1] | Blocks tracking and preview URLs |
| `portal.gupy.io` | 200 [S2] | Empty Disallow: all open |
| `solides.com.br` | 200 [S7] | Blocks query URLs; Crawl-delay 10 |
| `vagas.solides.com.br` | 200 [S8] | All open |
| `remotar.com.br` | 404 [S11] | 4xx means allowed |
| `www.inhire.com.br` | 200 [S14] | Blocks account and form pages |
| `www.glassdoor.com.br` | 200 [S16] | Blocks job detail paths |
| `br.indeed.com` | 200 [S18] | Blocks click tracking, tools |
| `www.catho.com.br` | 200 [S20] | Blocks `/buscar/vagas/` |
| `www.nube.com.br` | 200 [S21] | Blocks manager areas |
| `portal.ciee.org.br` | 200, empty [S23] | Nothing blocked |
| `www.vagas.com.br` | 200 [S25] | Blocks search, `/api/` |
| `www.infojobs.com.br` | 200 [S27] | Blocks legal and static pages |
| `trampos.co` | 200 [S29] | Blocks `/admin/` |
| `programathor.com.br` | 200 [S31] | Blocks user and company areas |
| `coodesh.com` | 200 [S33] | Blocks account areas |
| `www.revelo.com` | 200 [S35] | Blocks `/search?*` |
| `www.geekhunter.com.br` | 200 [S37] | Blocks candidate areas |
| `www.pandape.com.br` | 200 [S39] | Blocks `/Apply/` |
| `www.quickin.io` | 200 [S41] | Allow all |
| `recrutei.com.br` | 200 [S43] | No rule |

No host blocks the `Vacant` token as a whole, so the first gate passes for
all. Four limits matter for a later ADR: Solides asks for a crawl delay of
10 seconds on its marketing host; the job search of Vagas.com and Catho is
blocked; Glassdoor blocks its job detail paths; and three hosts answer 403
to the bot on the home page (Glassdoor, Indeed and Catho). That 403 is a
refusal of the host. It was not worked around.

### Gate 2: terms

The terms forbid automated access or reuse (the product is rejected):

- **Glassdoor.** The terms forbid software or automated agents, and access
  to the service to obtain or mine data, without express written permission
  [S17].
- **InfoJobs.** The legal notice for candidates forbids mechanisms, software
  or scripts, and names Robot and Crawler copies as expressly forbidden. It
  also forbids reproducing the content of the portal [S28].
- **Trampos.co.** The terms for candidates say the same as InfoJobs: no
  scripts, and Robot or Crawler copies are expressly forbidden. They also
  forbid reproducing content without the owner's permission [S30].
- **Coodesh.** The terms forbid bots, scripts or automated means to access
  the services without prior authorization [S34].
- **Vagas.com.** The terms forbid any software or device that interferes
  with its operations, and forbid reproducing the content of the screens
  without express authorization [S26].
- **Pandape.** The legal notice forbids reproducing the elements of the site
  or making them available to the public without written authorization. It
  names InfoJobs as the rights holder [S40].

The terms are unreadable (the page holds no text without scripts). The
product is marked unreadable and rejected, with its exact URL in the open
point for the maintainer. No browser was used and no content is guessed:

- **Gupy.** `https://portal.gupy.io/termos-de-uso` answers 200, but the
  response holds only the title and application data [S3]. The privacy notice
  of `www.gupy.io` has no sentence about robots or automated access [S13].
- **Remotar.** `https://remotar.com.br/termos-de-uso` answers 200 with the
  footer, a newsletter form and ad scripts, and no text of the terms [S12].
- **GeekHunter.** `https://www.geekhunter.com/pt/termos-de-uso` answers 200
  with a title and style rules, and no text of the terms [S38].

No terms for a visitor were found (the product is rejected, because unclear
terms are not permission):

- **InHire.** The home page links a privacy policy, a cookie policy and a
  privacy portal, and no terms of use. The policy has no sentence about
  automated access [S15].
- **Solides.** The only terms are a service contract with the client company,
  which forbids the client from copying or redistributing the software and
  its data [S9]. The job portal has no terms page (404), and the privacy
  policy has no sentence about automated access [S10].
- **Quickin and Recrutei.** The terms are service contracts for client
  companies, and their clauses forbid copying or adapting the platform and its
  code [S42] [S44]. No terms for a visitor of a career page were found.
- **Revelo.** The terms of service are an agreement with the client
  company that hires, with no sentence about visitors [S36].
- **ProgramaThor.** The terms govern users and companies of the platform. They
  have no sentence about automated reading, and one clause limits the use of
  data obtained through the platform, including by API, to the purpose of the
  terms [S32]. Nothing allows reuse.
- **Indeed.** The legal page forbids automation of the application process
  outside the official tools. It has no sentence about reading job pages
  that was found, and it governs APIs for partners under a separate contract
  [S19]. The host answers 403 to the bot, so the product is blocked.
- **Catho, Nube and CIEE.** No terms page was found. Catho answers 403 on its
  home page and 404 on a likely terms URL. Nube and CIEE link no terms of use
  from the home page; CIEE links a privacy policy only [S24].

This is a reading, not legal advice, and the maintainers decide.

### Gate 3: official API or feed

Gate 2 failed or stopped for every product, so a route was only mapped.

- **Gupy** has a documented API, but it is not public. It needs a Bearer
  token that a company generates in the advanced settings of its own account,
  with the Jobs endpoint enabled, and the guide describes it as the way for a
  company to show its own jobs [S4]. Vacant would need a token from each
  company, which is a credential per source (ER-009), not an open feed. The
  search of the portal uses an endpoint that is not in the documentation, and
  an undocumented endpoint is not an API under ADR-007. The documentation asks
  for respect of the rate limits and for caching [S6]; no number is given on
  the pages read.
- **Nube** links an RSS feed at `/nube_rss`, described as news about
  internships and internship jobs [S22]. It was not read further, because
  the terms gate has no text.
- **CIEE** links the usual blog feed of its site [S24], not a job feed.
- **Indeed** has APIs for partners under a contract [S19].
- **Solides** has no public API or feed that was found: the help center has
  no result for "API", and none of three likely documentation hosts answered.
- **Other products** were not mapped: the gate before it failed.
- **Official MCP server.** None was found for any product on the pages read.

### Fields

Only Gupy documents its fields, in the reference of the Jobs endpoint [S5].
For the other products the fields are unknown.

| Field of the model | Gupy, documented fields [S5] |
| --- | --- |
| Salary figure | `salary.startsAt` and `salary.endsAt`, numbers |
| Currency | `salary.currency`, up to 3 characters, example is a symbol |
| Period | None: the salary has no period |
| Country | `addressCountry`, with a short code `addressCountryShortName` |
| Work model | `workplaceType`, values include remote; `remoteWorking` is old |
| Level | None as a field; only the free `roleName` |
| Contract type | `type`, such as effective, internship or freelancer |

Gupy is the best of the products, and still falls short of R-003: a salary
has no period and the currency may be a symbol, not an ISO 4217 code, so a
job would need a rule to be accepted. Two hand-written examples show this.
They are made up from the schema, not read from a posting.

```text
Example 1, accepted if the rule accepts R$ as BRL and a monthly default:
  salary:   startsAt 8000, endsAt 10000, currency "R$"
  country:  Brazil (BR)
  work:     workplaceType remote
  type:     effective (CLT)
  result:   figure and currency are present, the period is guessed

Example 2, rejected with salary-missing:
  salary:   absent
  country:  Brazil (BR)
  work:     workplaceType hybrid
  result:   no salary, so the job is rejected
```

Guessing a monthly period is not allowed by R-003. Example 1 would need a
spec change that a maintainer approves, or the job is rejected.

### Volume and personal data

Not measured, by design. Every product stopped before the job lists. No
count of salaries with a currency and a period, of remote jobs or of jobs open
to Brazil exists for these products, and none is claimed. A career page names
a recruiter in some ATS; whether the postings carry personal data was not
checked, and an adapter would drop it (ER-009).

## Options

- **Build an adapter for a portal.** Rejected for every job board in this
  ADR: the terms forbid automated access or reuse, are unreadable, or are
  absent.
- **Build an adapter that uses the Gupy API with company tokens.** Rejected:
  it needs a secret per company, and each company would have to join first.
- **Build an adapter for an ATS career page.** Rejected: InHire, Pandape,
  Quickin and Recrutei show no terms for the visitor of a career page, and
  only a company can allow its own page.
- **Ask for written authorization or read the terms by hand.** A maintainer
  can read the three unreadable pages and can ask a product for permission.
  If a product allows it, a new ADR starts from section 10 of ADR-007.
- **Do not build.** No request to the job pages and no risk.

## Decision

Do not build an adapter for any of the 19 products now. Each is rejected
until a maintainer decides otherwise, because its terms forbid automated
access or reuse, cannot be read, or do not exist for a visitor, and because
no open API exists. This ADR proposes no issue to create.

| Product | Decision | Reason |
| --- | --- | --- |
| Gupy | Do not build | Terms unreadable; token per company |
| InHire | Do not build | No terms for a visitor |
| Solides | Do not build | No portal terms, no public API |
| Remotar | Do not build | Terms unreadable |
| Glassdoor | Do not build | Terms forbid automated agents |
| Indeed | Do not build | Host blocks the bot; API for partners |
| Catho | Do not build | Host blocks the bot; no terms |
| Nube | Do not build | No terms found |
| CIEE | Do not build | No terms found |
| Vagas.com | Do not build | Terms forbid reuse |
| InfoJobs | Do not build | Terms forbid robots and reuse |
| Trampos.co | Do not build | Terms forbid robots and reuse |
| ProgramaThor | Do not build | No allowing text, no feed |
| Coodesh | Do not build | Terms forbid bots |
| Revelo | Do not build | No visitor terms, no job list |
| GeekHunter | Do not build | Terms unreadable |
| Pandape | Do not build | Terms forbid reuse |
| Quickin | Do not build | No visitor terms |
| Recrutei | Do not build | No visitor terms |

**Rule for adding a company.** It applies only if a maintainer accepts an ATS
in a new ADR. A company career page is one source, and a maintainer adds it:

1. The company is named in a pull request that edits the list of companies,
   a file under `config/` that maintainers own (R-023).
2. The pull request records, for that company, the career page host, the
   result of the robots.txt gate and the terms of the ATS for that page.
3. The adapter reads only the list. It never discovers a company by itself,
   and it never reads a page of a company that is not on the list.
4. A company leaves the list in a pull request when its robots.txt blocks
   the bot, when it asks to leave, or when its page returns 404 or 410 for
   three runs in a row.

The list is kept by the maintainers. The adapter has no token and no account.

## Consequences

- **Easier.** Milestone M3 drops nineteen sources that the terms do not open.
  Issue #83, which this issue blocks, can proceed without them. Jobs open to
  Brazil come from the sources that pass ADR-007, such as ADR-010 and
  ADR-014.
- **Harder.** The large Brazilian job boards and ATS stay out of reach. A
  company that uses an ATS can still be reached through its own feed or
  repository, if it has one.
- **To watch.** A maintainer may read the three unreadable pages, and a
  product may publish terms for visitors or a public jobs API. Each is a
  reason for a new ADR that supersedes this one.
- **Open point for the maintainer.** Read these three pages by hand, in a
  browser, because they hold no text without scripts, and record in a new
  ADR whether they allow automated access:
  - `https://portal.gupy.io/termos-de-uso`
  - `https://remotar.com.br/termos-de-uso`
  - `https://www.geekhunter.com/pt/termos-de-uso`
- **Spec.** `specs/005-collect-jobs/spec.md` needs no change. This ADR edits
  no protected file.

## Not examined

The bound of ten products beyond the named ones was reached. These names
were not examined: Abler and Kenoby (ATS), Jooble and Adzuna (global
aggregators), and the other Brazilian job boards that were not named. A
maintainer can ask for a new ADR for any of them.

## Checklist (ADR-007, section 10)

```text
Source:            19 products (none accepted), see the Decision table
Host(s):           see the Gate 1 table
Access date:       2026-12-12

Terms
[ ] Terms page found: no, for InHire, Solides portal, Catho, Nube, CIEE
[x] Quote that allows or forbids automated access: forbidden at Glassdoor,
    InfoJobs, Trampos.co, Coodesh, Vagas.com and Pandape
[ ] Public API, feed or export exists: Gupy only, needs a token per company
[ ] No login, key form or bypass is needed: no, the Gupy API needs a token

robots.txt
[x] Fetched on the access date: 200 for 20 hosts, 404 for Remotar
[x] Paths needed by the adapter are allowed for "Vacant": yes where read
[x] Crawl-delay: Solides marketing host, 10 seconds

Collection
[ ] Not studied: the terms gate failed before collection

Decision
[x] Rejected until a maintainer decides: terms forbid, unreadable or absent
[x] How to stop the source: not applicable, no source is built
```

## Sources

Accessed 2026-12-12.

- S1: robots.txt of `www.gupy.io`: <https://www.gupy.io/robots.txt>
- S2: robots.txt of `portal.gupy.io`: <https://portal.gupy.io/robots.txt>
- S3: Gupy portal, terms of use page:
  <https://portal.gupy.io/termos-de-uso>
- S4: Gupy developer guide, external career page flow:
  <https://developers.gupy.io/docs/fluxo-de-pagina-de-carreiras>
- S5: Gupy API reference, Jobs endpoint:
  <https://developers.gupy.io/reference/findjobs>
- S6: Gupy guide to good practice in API use:
  <https://developers.gupy.io/docs/guia-de-boas-pr%C3%A1ticas-no-consumo-de-api>
- S7: robots.txt of `solides.com.br`: <https://solides.com.br/robots.txt>
- S8: robots.txt of `vagas.solides.com.br`:
  <https://vagas.solides.com.br/robots.txt>
- S9: Solides terms of use, a client service contract:
  <https://solides.com.br/termos-de-uso/>
- S10: Solides privacy policy:
  <https://solides.com.br/politica-de-privacidade/>
- S11: robots.txt answer of `remotar.com.br`:
  <https://remotar.com.br/robots.txt>
- S12: Remotar terms of use page: <https://remotar.com.br/termos-de-uso>
- S13: Gupy privacy notice of the site:
  <https://www.gupy.io/aviso-de-privacidade-site>
- S14: robots.txt of `www.inhire.com.br`:
  <https://www.inhire.com.br/robots.txt>
- S15: InHire privacy policy:
  <https://www.inhire.com.br/privacidade/politica-de-privacidade>
- S16: robots.txt of `www.glassdoor.com.br`:
  <https://www.glassdoor.com.br/robots.txt>
- S17: Glassdoor terms of use: <https://www.glassdoor.com.br/about/terms/>
- S18: robots.txt of `br.indeed.com`: <https://br.indeed.com/robots.txt>
- S19: Indeed legal page: <https://br.indeed.com/legal>
- S20: robots.txt of `www.catho.com.br`:
  <https://www.catho.com.br/robots.txt>
- S21: robots.txt of `www.nube.com.br`: <https://www.nube.com.br/robots.txt>
- S22: Nube RSS feed: <https://www.nube.com.br/nube_rss>
- S23: robots.txt of `portal.ciee.org.br`:
  <https://portal.ciee.org.br/robots.txt>
- S24: CIEE home page: <https://portal.ciee.org.br/>
- S25: robots.txt of `www.vagas.com.br`:
  <https://www.vagas.com.br/robots.txt>
- S26: Vagas.com terms of use for candidates:
  <https://www.vagas.com.br/candidatos/termos-de-uso>
- S27: robots.txt of `www.infojobs.com.br`:
  <https://www.infojobs.com.br/robots.txt>
- S28: InfoJobs legal notice for candidates:
  <https://www.infojobs.com.br/legal/aviso-legal-para-candidatos__15727.aspx>
- S29: robots.txt of `trampos.co`: <https://trampos.co/robots.txt>
- S30: Trampos.co terms of use:
  <https://trampos.co/legal/termos-uso-condicoes-legais>
- S31: robots.txt of `programathor.com.br`:
  <https://programathor.com.br/robots.txt>
- S32: ProgramaThor terms: <https://programathor.com.br/terms>
- S33: robots.txt of `coodesh.com`: <https://coodesh.com/robots.txt>
- S34: Coodesh terms: <https://coodesh.com/terms>
- S35: robots.txt of `www.revelo.com`: <https://www.revelo.com/robots.txt>
- S36: Revelo terms of service:
  <https://www.revelo.com/terms-of-service>
- S37: robots.txt of `www.geekhunter.com.br`:
  <https://www.geekhunter.com.br/robots.txt>
- S38: GeekHunter terms of use:
  <https://www.geekhunter.com/pt/termos-de-uso>
- S39: robots.txt of `www.pandape.com.br`:
  <https://www.pandape.com.br/robots.txt>
- S40: Pandape legal notice: <https://www.pandape.com/pt-br/aviso-legal/>
- S41: robots.txt of `www.quickin.io`: <https://www.quickin.io/robots.txt>
- S42: Quickin terms and conditions:
  <https://www.quickin.io/termos-e-condicoes>
- S43: robots.txt of `recrutei.com.br`: <https://recrutei.com.br/robots.txt>
- S44: Recrutei terms of use: <https://recrutei.com.br/termos-de-uso>
