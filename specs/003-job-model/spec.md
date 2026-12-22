# 003: Job model and language policy

> Status: v0 (approved by the maintainers) | Date: 2026-11-30
> Protected file: changes only in a commit signed by a maintainer.
> Paths that start with `contracts/` are relative to this folder.

## 1. Why

Every job must be complete (location, posting language) and must respect
the community policy on programming languages. A salary is wanted but not
required: a job without one is accepted and ranks below the others. This
feature defines what a job is and which jobs are wanted. The location rules
follow the decisions of the maintainer recorded in
`docs/adr/0010-source-github.md`. Milestones: M1 and M3 (extractors).

## 2. Domain model (sketch)

`Job` (fields of R-001), `Salary` (kind, min and max in minor units,
currency, period), `Area`, `Level`, `ContractType`, `WorkModel`, `Country`,
`Location`, `ContentLanguage`, `ProgrammingLanguage`, `Fingerprint`,
`RejectionReason`. Invariants: a `Job` cannot be built without the required
fields; a `Job` can be built without a salary; the policy is a pure
function.

These types complete the sketch:

- `Money`: an amount in minor units with its `Currency`; the bounds of a
  `Salary` are two `Money` values.
- `SalaryKind`: `fixed`, `range` or `none` (R-003).
- `Location`: where a job is: one `Country` for an onsite or hybrid job, or
  a `RemoteScope` for a remote job (R-004).
- `RemoteScope`: who may apply to a remote job: `worldwide`, a `Region` or a
  list of countries (R-004).
- `Region`: a named set of countries, such as `latam` (R-004).
- `Currency`: an ISO 4217 code with its number of minor-unit digits.
- `Period`: the unit a `Salary` covers: `hour`, `month` or `year`.
- `Framework`: a framework name, such as `Nest.js`, that a language rule
  can except.
- `LanguageEvaluation`: the result of the language policy for one candidate:
  the reason and the banned languages found.
- `LanguageRule`: one rule of the language policy: languages, the areas
  where they are banned or allowed, and their framework exceptions.
- `FrameworkException`: a `Framework` and the areas where it is an
  exception to its `LanguageRule`.
- `JobCandidate`: the unvalidated fields of a `Job`; `NewJob` builds a
  `Job` from it or returns an error.

## 3. Requirements

### R-001 — Job record

- **Requirement:** An accepted job has: title, company, source name, source
  URL, contract type, work model, area, level, salary (R-003), location and
  posting language (R-004), stack languages (R-006) and a published date.
  The salary is always present as a value of kind `fixed`, `range` or `none`,
  so a job exists without a salary figure. It may also have an apply link, a
  short summary and an expiry date, the date that the source gives for the end
  of the posting (R-039 of `specs/005-collect-jobs/spec.md`).
- **Bounds:** Length is counted in UTF-16 code units, after trimming. Title
  at most 150, company 100, source name 40, source URL 300, apply link 400,
  short summary 300. A longer value is never cut: the job is rejected. The
  extractor shortens the short summary to its bound, counting the ellipsis,
  before it builds the Job; the Job never cuts. The stack holds distinct
  catalog values, so it needs no bound and a job is never rejected for its
  number of languages. The bounds keep the post of R-007 inside the Discord
  limit recorded in ADR-005.
- **Links:** The source URL and the apply link are stored in ASCII, with
  every non-ASCII character percent-encoded. The stored apply link has no
  tracking parameters, the same ones the fingerprint ignores (R-009), and
  keeps every other parameter. The one exception is a source whose terms ask
  for the apply link as it is: its adapter declares that in code, through the
  `JobSource` port, and the link keeps every parameter. The fingerprint still
  ignores tracking parameters. The bound applies to the stored form.
- **Acceptance of the links:** Given a source that asks for its apply link as
  it is and a link with `utm_source=api`, then the stored job and the post
  hold the link with that parameter. Given two links that differ only in
  tracking parameters, then the fingerprint is the same. Given a source that
  does not ask, then the tracking parameters are removed.
- **Acceptance:** Given a candidate missing any of the required fields, then
  it is rejected with a reason code naming the field, and it is never
  published. Given a value one unit over its bound, then it is rejected with
  a reason code naming the field (`<field>-too-long`). Given a value exactly
  at its bound, then it is accepted. Given a candidate with every required
  field and a salary of kind `none`, then it is accepted.

### R-002 — Catalogs

- **Requirement:** The catalogs are fixed lists in `contracts/catalogs.yaml`
  (protected). Contract: employee, contractor, internship. Model: remote,
  hybrid, onsite. Level: intern, trainee, junior, mid, senior, specialist.
  Area: backend, frontend, fullstack, gamedev, mobile, devops, cloud,
  infra-sre, security, qa, low-level, crypto-web3, architect,
  software-engineer.
- **Contract mapping:** CLT and PJ exist only in Brazil and stay as the
  Brazilian cases: the text "CLT" maps to `employee`, "PJ" maps to
  `contractor`, and "estagio" maps to `internship`. The English texts
  "employee", "contractor" and "intern" map to the value of the same name.
  The extractors keep the full list of texts in `contracts/aliases.yaml`.
  A text that names no contract maps to no value: the contract type is a
  required field (R-001), so the job is rejected with `contract-type-missing`.
  No default contract type is assumed.
- **Acceptance:** Given the Go enums and the YAML catalog, then a parity test
  fails when one has a value the other lacks. Given the texts "CLT", "PJ" and
  "estagio", then the contract types are `employee`, `contractor` and
  `internship`. Given the text "contractor", then the contract type is
  `contractor`. Given a posting that names no contract, then it is rejected
  with `contract-type-missing`.

### R-003 — Salary is optional

- **Requirement:** A job may have no salary. A salary has one of three kinds.
  `fixed` is one amount. `range` is a minimum and a maximum, the minimum
  lower than the maximum. `none` holds no figure. A `fixed` or `range` salary
  needs an ISO 4217 currency code and a period (hour, month or year). A
  figure that lacks the currency or the period is `none`, and no figure is
  kept. "Negotiable" is not a salary and is `none`. Money is stored in
  integer minor units; floating point is forbidden for money. Nothing
  rejects a job for its salary. A job without a salary is accepted and ranks
  below the others; how the kinds rank is written in the publication and
  search specs.
- **Acceptance:**
  - Given "USD 80 per hour", then the salary is `fixed`: 8000 USD minor units
    per hour.
  - Given "BRL 9,000 to 12,000 per month", then the salary is a `range`:
    900000 to 1200000 BRL minor units per month.
  - Given "USD 120,000" with no period, then the salary is `none` and no
    figure is kept.
  - Given "9,000 per month" with no currency, then the salary is `none` and
    no figure is kept.
  - Given "negotiable", then the salary is `none`.
  - Given a job with a salary of kind `none` and every required field, then
    it is accepted.

### R-004 — Location and posting language

- **Requirement:** Every job records its location and the language of the
  posting (BCP 47 primary tag).
- **Location of an onsite or hybrid job:** one country (ISO 3166-1 alpha-2).
- **Location of a remote job:** who may apply, as one of three scopes:
  `worldwide`; a region, whose value is a name from the region catalog (at
  least `latam`, the countries of Latin America, Brazil among them); or a
  list of one or more countries (ISO 3166-1 alpha-2). The countries of a
  region are listed in the `region_countries` key of
  `contracts/catalogs.yaml`. A region is open to Brazil when its countries
  include `BR`. A remote job is open to Brazil when its scope is `worldwide`,
  a region that is open to Brazil, or a list that contains `BR`. When the
  location text of a remote posting names no scope and the source gives a
  structured country field on the posting itself, the scope is the list of
  that one country; a scope in the text keeps priority. No default country
  is assumed for a source.
- **Remote job not open to Brazil:** it is rejected with the reason
  `remote-not-open-to-brazil`. This covers a region without `BR`, such as a
  job only for Europe, and a list of countries without `BR`.
- **Posting language:** any BCP 47 primary tag is accepted. No rule restricts
  the language of a posting, and the language policy of R-005 looks only at
  programming languages.
- **Location or language not determined:** a job whose location cannot be
  determined (an onsite or hybrid job with no country, or a remote job whose
  location text names no scope and whose posting has no structured country
  field) or whose language cannot be determined is rejected with the reason
  `country-missing` or `language-missing`.
- **Acceptance:**
  - Given an onsite job in Portugal, then its location is the country `PT`.
  - Given a hybrid job in Sao Paulo, Brazil, then its location is `BR`.
  - Given a remote job open to candidates anywhere, then its scope is
    `worldwide` and it is accepted.
  - Given a remote job for Latin America, then its scope is the region
    `latam` and it is accepted.
  - Given a remote job for Brazil, Argentina and Portugal, then its scope is
    the list `BR`, `AR`, `PT` and it is accepted.
  - Given a remote job for the United States and Canada only, then it is
    rejected with `remote-not-open-to-brazil`.
  - Given a remote job for Europe only, then it is rejected with
    `remote-not-open-to-brazil`.
  - Given a remote job whose text names no scope and whose source gives the
    country `BR` on the posting, then its scope is the list `BR` and it is
    accepted.
  - Given a remote job whose text names no scope and whose source gives the
    country `US` on the posting, then it is rejected with
    `remote-not-open-to-brazil`.
  - Given a remote job whose location text names no scope and whose posting
    has no structured country field, then it is rejected with
    `country-missing`.
  - Given an onsite job whose country cannot be determined, then it is
    rejected with `country-missing`.
  - Given a job whose language cannot be determined, then it is rejected with
    `language-missing`.
  - Given postings in Portuguese, English and German, then each is accepted
    on the language rule and none is rejected for its language.

### R-005 — Language policy

- **Requirement:** The policy is data in `contracts/language-policy.yaml`
  (protected). Banned everywhere: PHP, Ruby. Banned in the areas backend,
  frontend, fullstack and mobile: Python. TypeScript and JavaScript follow
  one rule: allowed in the area frontend, banned in every other area. Their
  only exception is the framework Nest.js: when the job names Nest.js, they
  are also allowed in backend and fullstack. Nest.js lifts no other ban and
  changes nothing in any other area.
  Priority languages: SQL, Rust, C, C++, C#, Java, Kotlin, Go, Elixir, Lua.
  The order in which languages appear does not matter. Decision: reject with
  `language-banned` when every detected language is banned for the job area.
  When at least one detected language is allowed, publish the job; if it
  also names languages that are banned for its area, it carries a warning
  (reason `language-warning`) that lists them (R-007). A job with no
  detected language is not rejected by this policy.
- **Acceptance:** Given a backend job whose only language is Python, then it
  is rejected with `language-banned`. Given the backend titles "Java or
  Python" and "Python and Java", then both are published with the same
  warning that names Python. Given a backend job in Java and TypeScript,
  then it is published with a warning that names TypeScript, and with no
  warning when it names Nest.js. Given a backend or fullstack job whose only
  language is TypeScript or JavaScript, then it is rejected unless it names
  Nest.js, and then it passes. Given a frontend job in TypeScript or in
  JavaScript, then it passes with no warning. Given a job in Java and PHP,
  then it is published with a warning that names PHP. Given TypeScript and
  Nest.js in mobile or devops, or Python and Nest.js in backend, then the
  job is rejected: Nest.js lifts only the JavaScript and TypeScript ban, and
  only in backend and fullstack.

### R-006 — Stack languages in title and description

- **Requirement:** Programming languages are not tags. The title lists up to
  three languages, priority languages first; the body lists all of them.
  The framework Nest.js is also detected in the title and description, as
  "NestJS", "Nest.js", "Nest JS" or an "@nestjs/" package. The bare word
  "Nest" alone, "nested" and "nest egg" are not Nest.js.
- **Acceptance:** Given a job with Java, SQL, Docker and Kotlin, then the
  title contains the three highest-priority languages and the body contains
  all detected languages. Given the texts "NestJS", "Nest.js", "Nest JS" and
  "@nestjs/core", then each names Nest.js; given "Nest", "nested" and "nest
  egg", then none does.

### R-009 — Deduplication

- **Requirement:** Each job has a fingerprint (sha256 of normalized company,
  title and canonical URL). The same fingerprint is never published twice,
  except when a post succeeds, recording its thread id fails and the
  process restarts: the job stays `pending`, later runs only retry the
  recording while the process runs, and after a restart the next run posts
  it again (R-010 of `specs/005-collect-jobs/spec.md`).
- **States:** A stored job is `pending` until its forum thread id is
  recorded, and `published` after. A duplicate is a job that is already
  `published`. A job found again while `pending` is not a duplicate: the run
  publishes it, unless its post exists and only its thread id is waiting to
  be recorded (R-010 of `specs/005-collect-jobs/spec.md`). The
  repository operation that records the thread id is the only one that moves
  a job from `pending` to `published`.
- **Gone:** a job can also be gone (R-039 of
  `specs/005-collect-jobs/spec.md`). Gone is a fact apart from the states
  above: the job keeps its state `pending` or `published`, and also records
  the time it became gone and the state of its action (R-040 of
  `specs/004-publish-jobs/spec.md`), which is `pending`, `done` or
  `given-up`. A gone job is never published again and is not a new job when
  a source lists it again.
- **Acceptance:** Given the same job from two collection runs, then one post
  exists. Given two sources with the same URL, then one post exists. Given a
  post whose thread id could not be recorded, then later runs only retry
  the recording, and the job may be posted a second time only after a
  restart of the process. Given a stored job with no thread id,
  then it is `pending` and not a duplicate. Given a stored job with a thread
  id, then it is `published` and a duplicate. Given a `published` job that
  becomes gone, then it records the time and the action state `pending`,
  stays `published` as a state, and a later run that lists it publishes no
  post.

## 4. Decisions

Decided on 2026-11-30 by the owner:

- Q1: 14 areas, so the forum uses 19 tags (R-002, R-008). Cybersec joins
  Security, Crypto joins Web3 and Blockchain, and Infra joins SRE.
- Q2: a job is published when at least one of its languages is allowed, with
  a warning for the banned ones; the order of languages does not matter
  (R-005).
- Q3: JavaScript follows the same rule as TypeScript (R-005).
- Q4: Nest.js is the only exception to the TypeScript and JavaScript ban,
  and it applies in backend and fullstack only (R-005).

Decided by the maintainer and recorded in `docs/adr/0010-source-github.md`:

- Q5: a remote job records worldwide, a region or a list of countries, and a
  remote job not open to Brazil is rejected; there is no default country per
  source (R-004).
- Q6: the contract type catalog is neutral (employee, contractor,
  internship), with CLT and PJ as the Brazilian cases (R-002).
- Q7: no rule restricts the posting language (R-004).

Decided by the maintainer on 2026-12-12:

- Q8: a job without a salary is accepted and ranks below the others, a
  salary has the kinds fixed, range and none, and nothing rejects a job for
  its salary (R-003).

## 5. Contracts

- `contracts/catalogs.yaml` (protected): the catalogs of R-002.
- `contracts/language-policy.yaml` (protected): the policy of R-005.
- `contracts/aliases.yaml`: synonyms for the extractors, open to
  contributions.
- `contracts/job.schema.json`: the structure of an accepted job.
