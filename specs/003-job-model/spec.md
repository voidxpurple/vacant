# 003: Job model and language policy

> Status: v0 (approved by the maintainers) | Date: 2026-11-30
> Protected file: changes only in a commit signed by a maintainer.
> Paths that start with `contracts/` are relative to this folder.

## 1. Why

Every job must be complete (salary, currency, country, posting language) and
must respect the community policy on programming languages. This feature
defines what a job is and which jobs are wanted. Milestones: M1 and M3
(extractors).

## 2. Domain model (sketch)

`Job` (fields of R-001), `Salary` (min and max in minor units, currency,
period), `Area`, `Level`, `ContractType`, `WorkModel`, `Country`,
`ContentLanguage`, `ProgrammingLanguage`, `Fingerprint`,
`RejectionReason`. Invariants: a `Job` cannot be built without the required
fields; the policy is a pure function.

These types complete the sketch:

- `Money`: an amount in minor units with its `Currency`; the bounds of a
  `Salary` are two `Money` values.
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
  URL, contract type, work model, area, level, salary (R-003), country and
  posting language (R-004), stack languages (R-006) and a published date.
  It may also have an apply link and a short summary.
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
  keeps every other parameter. The bound applies to the stored form.
- **Acceptance:** Given a candidate missing any of the required fields, then
  it is rejected with a reason code naming the field, and it is never
  published. Given a value one unit over its bound, then it is rejected with
  a reason code naming the field (`<field>-too-long`). Given a value exactly
  at its bound, then it is accepted.

### R-002 — Catalogs

- **Requirement:** The catalogs are fixed lists in `contracts/catalogs.yaml`
  (protected). Contract: CLT, PJ. Model: remote, hybrid, onsite. Level:
  intern, trainee, junior, mid, senior, specialist. Area: backend, frontend,
  fullstack, gamedev, mobile, devops, cloud, infra-sre, security, qa,
  low-level, crypto-web3, architect, software-engineer.
- **Acceptance:** Given the Go enums and the YAML catalog, then a parity test
  fails when one has a value the other lacks.

### R-003 — Salary is mandatory

- **Requirement:** A job needs a salary: a fixed amount or a range, an ISO
  4217 currency code and a period (hour, month or year). Money is stored in
  integer minor units; floating point is forbidden for money. "Negotiable"
  is not a salary. The rule is configurable (`REQUIRE_SALARY`, default true).
- **Acceptance:** Given a job with no parsable salary or no currency, then
  it is rejected with the reason `salary-missing`. Given "R$ 9.000 a 12.000",
  then the salary is 900000 to 1200000 BRL minor units per month.

### R-004 — Country and posting language

- **Requirement:** Every job records the country of the job (ISO 3166-1
  alpha-2) and the language of the posting (BCP 47 primary tag).
- **Acceptance:** Given a job whose country or language cannot be determined,
  then it is rejected with the reason `country-missing` or `language-missing`.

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
  except when a post succeeds and recording its thread id fails: the job
  stays `pending` and the next run posts it again (R-010 of
  `specs/005-collect-jobs/spec.md`).
- **States:** A stored job is `pending` until its forum thread id is
  recorded, and `published` after. A duplicate is a job that is already
  `published`. A job found again while `pending` is not a duplicate: the run
  publishes it again (R-010 of `specs/005-collect-jobs/spec.md`). The
  repository operation that records the thread id is the only one that moves
  a job from `pending` to `published`.
- **Acceptance:** Given the same job from two collection runs, then one post
  exists. Given two sources with the same URL, then one post exists. Given a
  post whose thread id could not be recorded, then the next run may post the
  job a second time, and only then. Given a stored job with no thread id,
  then it is `pending` and not a duplicate. Given a stored job with a thread
  id, then it is `published` and a duplicate.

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

## 5. Contracts

- `contracts/catalogs.yaml` (protected): the catalogs of R-002.
- `contracts/language-policy.yaml` (protected): the policy of R-005.
- `contracts/aliases.yaml`: synonyms for the extractors, open to
  contributions.
- `contracts/job.schema.json`: the structure of an accepted job.
