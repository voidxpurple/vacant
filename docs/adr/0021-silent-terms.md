# ADR-021: sources whose terms are silent

Status: accepted
Date: 2026-12-24

## Question

May Vacant collect from a source whose terms say nothing about automated
reading, and which of these products then qualify: Greenhouse, InHire,
Solides, Nube, CIEE, Quickin, Recrutei, Revelo, ProgramaThor, Remotar and
GeekHunter? This ADR amends ADR-007 and ADR-018 and settles the deferral of
Greenhouse in ADR-019. It satisfies R-011 and R-012 of
`specs/005-collect-jobs/spec.md`. This is not legal advice: the maintainers
decide and accept the risk.

The maintainer approved the rule on 2026-12-23 (issue #534), after ADR-019
had accepted Lever with silent terms.

## Options

- **Keep ADR-007 as it is.** Silent terms need a decision per source. No new
  risk, and no new source.
- **Accept silent terms by a general rule.** A source qualifies by three
  tests that anyone can check. The maintainers carry the risk that the owner
  objects.
- **Ask each owner for permission.** The safest, and slow. ADR-019 records
  that the maintainers will not write for permission.

## Decision

Take the general rule. A source whose terms are silent about automated
reading is accepted when all three are true:

1. robots.txt allows the paths that the adapter needs.
2. A public path exists: a documented API, a feed, an official server or a
   page that the shared client reads with no login, token or browser. An
   endpoint that only the scripts of a site call, with no documentation, is
   not a public path.
3. No published text that applies to a visitor forbids automated reading or
   reuse of the content. A privacy policy counts when it has such a sentence.
   A contract that binds only the client company about the software does not.

Terms that cannot be read are not silent. The other criteria and the limits
of ADR-007 still apply, and a doubt still means no.

By this rule Greenhouse, InHire and Quickin are accepted. The other eight are
not.

| Product | Terms of a visitor | Public path | Decision |
| --- | --- | --- | --- |
| Greenhouse | Silent | Job Board API | Accept |
| InHire | Silent | Careers page API | Accept |
| Quickin | Silent | Careers page API | Accept |
| Solides | Forbid reuse | MCP server | Reject |
| Remotar | Forbid robots | None found | Reject |
| GeekHunter | Forbid bots | Job pages | Reject |
| ProgramaThor | Limit reuse | Job pages | Reject, doubt |
| Nube | Silent | None found | Reject |
| CIEE | Silent | None found | Reject |
| Recrutei | Silent | None found | Reject |
| Revelo | Silent | None: no job list | Reject |

### Amendments to ADR-007

- **Section 3, last rule.** Terms that are silent no longer wait for a
  decision per source: the three tests above decide. Terms that are unclear,
  unreadable or contradict robots.txt still wait for a maintainer.
- **Section 9, criterion 1.** It is also met when the source passes the three
  tests.
- **Section 10.** The line that asks for a quote may be answered "silent",
  with the pages that were read. The source ADR still records the result.

### Amendments to ADR-018

- **Gate 2.** "No terms for a visitor" no longer rejects a product by itself.
- **InHire and Quickin** change from "Do not build" to accepted.
- **Public routes.** InHire, Quickin and Solides have documented routes that
  ADR-018 did not find.
- **Terms now read.** Remotar and GeekHunter forbid automated collection.
- **Solides** stays rejected, for a new reason: a reuse ban.
- The other products listed here stay rejected, for the reasons below. Gupy
  and the products not listed here are unchanged.

## Evidence

Access date: 2026-12-24. Requests were sent with `curl` and the User-Agent of
ADR-007, not with the client of the bot. No account, token, key or browser
was used, and no page was saved in the repository. Where a public path was
called, only its shape and field names were read, and nothing is quoted from
a posting. The sentences of the sites in Portuguese are paraphrased in
English (ER-002).

The limits of ADR-007 were not fully kept, and the maintainers should know:

- Several requests to one host went out with less than 5 seconds between
  them, and the Crawl-delay of 10 seconds of `solides.com.br` was not timed.
- `www.geekhunter.com/vagas` redirected to `/en/vagas`, which robots.txt
  disallows, and the redirect was followed.
- `my.greenhouse.io` was requested once before its robots.txt was read. It
  answered 406.

### Accepted

**Greenhouse.** [robots.txt](https://boards-api.greenhouse.io/robots.txt)
disallows only `/embed/`. The [legal page](https://www.greenhouse.com/legal)
lists no terms for a visitor, and the
[privacy policy](https://www.greenhouse.com/privacy-policy) has no sentence
about robots or reuse. Public path, documented with no key in the
[Job Board API](https://developers.greenhouse.io/job-board.html):
`GET https://boards-api.greenhouse.io/v1/boards/{board}/jobs`. The
documentation was read for ADR-019 on 2026-12-15, and ADR-016 read boards on
2026-12-24. The limits of ADR-019 stand: no salary period and no work model,
which no longer reject a job (R-001, R-003).

**InHire.** [robots.txt](https://api.inhire.app/robots.txt) of the API host
allows `*` and blocks some named AI crawlers, not `Vacant`. No terms of use
for a visitor were found; the
[privacy policy](https://www.inhire.com.br/privacidade/politica-de-privacidade)
has no sentence about robots or reuse. Public path, in the
[API documentation](https://docs.inhire.com.br/api/obter-pagina-de-carreira):
`GET https://api.inhire.app/job-posts/public/pages` with the header
`X-Tenant`, and one job at `/job-posts/public/pages/{jobId}`
([reference](https://docs.inhire.com.br/api/obter-uma-pagina-de-divulgacao)).
The reference lists a 401 among the answers. The
[guide](https://docs.inhire.com.br/guides/guias/pagina-de-divulgacao/listar/)
says the endpoint is public and needs no token, and the list answered 200 with
no token for the board of InHire. The list showed an id, a name, a
status, a work place type and a location. The single job was not called, so
whether it gives a description, a date and a salary is not known.

**Quickin.** [robots.txt](https://api.quickin.io/robots.txt) answers 404,
which allows. The [terms](https://www.quickin.io/termos-e-condicoes) are the
contract of the client company; its ban on copying is about the system and
binds that company. That contract mentions terms of use of the site, which
were not found. The
[privacy policy](https://www.quickin.io/politica-de-privacidade) has no
sentence about robots or reuse. Public path, documented as needing no token
in the
[careers page endpoint](https://intercom.help/quickin/pt-BR/articles/5546094-endpoint-pagina-de-carreiras):
`GET https://api.quickin.io/public/{account_id}/jobs`. It answered 200 with
an `ETag` for the board of Quickin. The documentation and the answer show
title, description, country, city, contract, work place type, salary with
currency and period, link and date. The `account_id` appears in the source of
the career page of the company.

### Rejected

**Solides.** [robots.txt](https://vagas.solides.com.br/robots.txt) of the job
portal allows. The portal links the
[privacy policy](https://solides.com.br/politica-de-privacidade/), which says
that the content of the platforms is protected and must not be reproduced, in
whole or in part, without express authorization. That forbids reuse, so the
silent-terms rule does not apply. The public path exists:
[an MCP server](https://solides.com.br/lp/mcp-solides-vagas/) with no login,
at `https://mcp.solides.com.br/ats/candidate`
([robots.txt](https://mcp.solides.com.br/robots.txt) answers 404), offered
for a candidate to search with an AI tool. Only its list of tools was read.
A written authorization would change this decision.

**Remotar.** [robots.txt](https://remotar.com.br/robots.txt) answers 404. The
[terms](https://remotar.com.br/termos-de-uso) forbid a candidate to use
software or scripts on the site, name Robot and Crawler copies as expressly
forbidden, and forbid reproducing the content. The text is not in the HTML:
it was read from the public script file of that page. The home page links no
job page without scripts.

**GeekHunter.** [robots.txt](https://www.geekhunter.com/robots.txt) disallows
several job paths and not `/pt/vagas`. The
[terms](https://www.geekhunter.com/pt/termos-de-uso), also in
[English](https://www.geekhunter.com/en/terms-of-use), forbid robots,
scraping, crawlers and bots to collect data from the platform without prior
written authorization. Public path: the pages under `/pt/vagas`.

**ProgramaThor.** [robots.txt](https://programathor.com.br/robots.txt) allows
`/jobs`, the public path. The [terms](https://programathor.com.br/terms) have
no sentence about automated reading. Clause 7.5 forbids the registered user
and company to use data obtained through the platform, directly or through
an API, for purposes other than those of the terms. The bot registers as
neither, so this is the closest call here. It is a limit on reuse of the
data, and under ADR-007 a doubt means no.

**Nube.** [robots.txt](https://www.nube.com.br/robots.txt) allows. No terms
page was found, and the
[privacy page](https://www.nube.com.br/politica-uso-privacidade) has no text
without scripts. The [sitemap](https://www.nube.com.br/sitemap-vagas.xml)
lists vacancy pages, and the one opened has no vacancy text without scripts.
The [feed](https://www.nube.com.br/nube_rss) carries blog news, not jobs.

**CIEE.** [robots.txt](https://portal.ciee.org.br/robots.txt) is empty. No
terms of use were found; the
[privacy policy](https://portal.ciee.org.br/politica-de-privacidade/) has no
sentence about robots or reuse. The region pages of the portal hold
invitations to register and no pay; the vacancy list is filled by scripts and
leads to a login. No documented API or job feed was found.

**Recrutei.** [robots.txt](https://recrutei.com.br/robots.txt) has no rule.
The [terms](https://recrutei.com.br/termos-de-uso) are for candidates and
forbid copying parts of the platform and its code, with no sentence about
automated reading. The
[privacy page](https://recrutei.com.br/privacidade-e-seguranca) has none
either. A career page at `jobs.recrutei.com.br/{company}` holds the data of
the company without scripts and not its vacancies. No documented public API
was found.

**Revelo.** [robots.txt](https://www.revelo.com/robots.txt) disallows search
addresses only. The [terms](https://www.revelo.com/terms-of-service) bind the
client company, and the
[privacy policy](https://www.revelo.com/privacy-policy) has no sentence about
robots or reuse. No public job list was found on the
[pages for talent](https://www.revelo.com/work) or the sitemap.

## Proposed issues

For a maintainer to create, one per accepted source. All three are company
boards, which R-012 and section 2 of `specs/005-collect-jobs/spec.md` place
in milestone M6, so the spec change that ADR-016 proposes comes first
(ER-001). Each follows the company list and the hiring evidence rule of
ADR-016.

```text
Title: feat(sources): Greenhouse board adapter for listed companies
Spec: specs/005-collect-jobs/spec.md R-011, R-012; ADR-007, ADR-021
Scope: read a company list under config/, call the documented Job Board
  API through the shared client, filter before extraction, map to the job
  model. A job of an entry without hiring evidence needs its own location
  to name Brazil, Latin America or worldwide. Measure the body size.
Verification: hand-written fixtures from the documented schema and a local
  test server; one test per filter rule; a 404 board.
Out of scope: other products, discovering companies, questions=true.
Dependencies: the spec change for company boards.
```

```text
Title: feat(sources): InHire careers page adapter for listed companies
Spec: specs/005-collect-jobs/spec.md R-011, R-012; ADR-007, ADR-021
Scope: first confirm that the documented single job route answers without
  a token and gives what a Job needs; stop and report if it does not. Then
  list a company with X-Tenant, filter on work place type and location,
  and fetch only the jobs that pass. Same company list rules as Greenhouse.
Verification: hand-written fixtures and a local test server; an unknown
  tenant; a 401 ends the run of the source.
Out of scope: authenticated routes, other products.
Dependencies: the spec change for company boards.
```

```text
Title: feat(sources): Quickin careers page adapter for listed companies
Spec: specs/005-collect-jobs/spec.md R-011, R-012; ADR-007, ADR-021
Scope: read the account id of each listed company, call the documented
  public jobs endpoint with its pages, map salary, currency, period,
  country and work place type. Same company list rules as Greenhouse.
Verification: hand-written fixtures from the documented schema and a local
  test server; several pages; a job with no salary.
Out of scope: the apply and media routes, other products.
Dependencies: the spec change for company boards.
```

## Consequences

- **Easier.** A source with silent terms is decided by three tests, with no
  wait for a maintainer. Three more ATS products can be built.
- **Harder.** Each ATS needs a company list kept by hand. A privacy policy
  must be read as well as the terms.
- **Risk.** Silence is not permission. An owner may object, and then section
  8 of ADR-007 applies: the source stops and its data is deleted on request.
- **To watch.** The terms of the accepted products. Quickin may publish the
  site terms that its contract mentions. InHire may ask for a token on the
  public routes, which would reject it.
- **Not covered.** ADR-016 also names Teamtailor for this decision. Issue
  #534 does not list it, so it stays undecided.
- **Spec.** This ADR edits no protected file.

## Checklist (ADR-007, section 10)

```text
Source:            11 products (Greenhouse, InHire, Quickin accepted)
Host(s):           see each product above
Access date:       2026-12-24

Terms
[x] Terms or policy pages read: see each product above
[x] Quote that allows or forbids: forbidden at Solides, Remotar and
    GeekHunter; limited at ProgramaThor; silent for the other seven
[x] Public API, feed or export exists: Greenhouse, InHire, Quickin,
    Solides
[x] No login, key form or bypass is needed: yes for the three accepted

robots.txt
[x] Fetched on the access date for the hosts of the public paths
[x] Paths needed are allowed for "Vacant": yes for the three accepted
[x] Crawl-delay: solides.com.br, 10 seconds

Collection
[ ] Requests per run fit the interval: depends on the company list
[ ] Responses fit the 2 MiB limit: not measured
[ ] Responses give ETag or Last-Modified: Quickin ETag; others not checked
[ ] Fields of section 7 can be filled: Quickin yes; InHire not known
[ ] No personal data is read, or it is dropped: for the adapter issues
[ ] Fixture is hand-written, with no personal data: for the adapter issues

Decision
[x] Three accepted and eight rejected, by the three tests
[x] How to stop a source: remove the product or company from its list
```
