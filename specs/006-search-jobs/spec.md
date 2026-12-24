# 006: Search jobs with a command

> Status: v0 (approved by the maintainers) | Date: 2026-11-30
> Protected file: changes only in a commit signed by a maintainer.
> Paths that start with `contracts/` are relative to this folder.

## 1. Why

A member finds jobs with one command instead of scrolling the forum.
Milestone: M4.

## 2. Requirements

### R-014 — Search command

- **Requirement:** `/jobs search` filters by area, level, work model,
  contract, programming language, currency, country, minimum salary and
  keyword. Results are ephemeral, limited to ten per page, and link to the
  forum post, or to the source for a `listed` job. Only `published` and
  `listed` jobs (R-009 of `specs/003-job-model/spec.md`) are returned;
  `pending` jobs and gone jobs (R-039 of `specs/005-collect-jobs/spec.md`)
  are never returned, whatever the filters. Results are sorted by four keys
  in this order: priority languages first, then the count of missing fields,
  lowest first (R-001 of `specs/003-job-model/spec.md`), then the salary
  kind (`fixed`, then `range`, then `none`), then newest first. A 5-second
  per-user cooldown applies.
- **Jobs with missing data:** the boolean option `include_missing_data`
  works as in R-045 of `specs/004-publish-jobs/spec.md`, for that search. It
  is on when omitted: a job whose contract type, level, work model or
  location is not informed passes the filter of that field. When it is off,
  no job with missing data is returned.
- **Filter rules:**
  - `country` matches an onsite or hybrid job whose country is that
    country, and a remote job whose scope is `worldwide`, a region whose
    countries include it (for example `latam` for `BR`), or a list of
    countries that includes it.
  - `minimum salary` takes a minimum amount in whole units of the currency
    and a period (`hour`, `month` or `year`), using the `currency` option
    of the search as its currency (not a second option). The query requires
    both `currency` and period with it; when the command gets a minimum
    salary without a period option, it fills `month`, and converts the
    amount to minor units with the digits of the currency. It compares, with
    no conversion, only jobs with that currency and period, matching a
    `fixed` salary at or above the minimum and a `range` whose upper bound
    is at or above the minimum. A job with salary kind `none` never matches.
  - `keyword` matches title, company and summary, ignoring case and
    accents.
- **Result format:** the message is a Components V2 message whose text is
  at most 4000 UTF-16 code units (R-007 of
  `specs/004-publish-jobs/spec.md`). Each hit is one line, numbered across
  pages (page 2 starts at 11): `<number>. <#thread_id> · <salary>` for a
  posted job, and `<number>. [<title>](<source URL>) · <source> · <salary>`
  for a `listed` job, where `<source>` is the source name and `<title>` has
  its Markdown marks escaped. `<salary>` follows R-007 or the bundle key
  `post.salary.none` when the job has no salary. When a page would pass the
  limit, the titles of the `listed` hits are cut, ending with `…`, and never
  a number, a link, a source or a salary. The last line is the page
  indicator from the bundle key `search.page`, where `pages` is
  `ceil(total / 10)`. When `total` is zero, the output is only the text of
  `search.none`. When `total` is above zero and `page` is past `pages`, the
  output is only the text of `search.page_out_of_range`. A rendered page over
  4000 UTF-16 code units fails.
- **Names:** the command follows the locale recorded by `/vacant setup`,
  like every command (R-018 of `specs/004-publish-jobs/spec.md`): it is
  `/jobs search` in `en`, and without a record, and `/vagas buscar` in
  `pt-BR`. The names and the descriptions of its options come from the
  bundles of the same locale. The rest of this spec names it by its `en`
  name.
- **Cooldown:** 5 seconds per member, keyed by user id. Only a search that
  passes setup and query validation starts the cooldown, whatever its
  result; an invalid query or a call before the first setup does not. A
  search by the same member before the 5 seconds pass replies with
  `command.jobs.cooldown` in the recorded locale, with `{seconds}` set to
  the remaining wait rounded up to whole seconds, and runs no search.
- **Acceptance:**
  - Given stored jobs, when a member searches with two filters, then only
    matching jobs return, in the documented order.
  - Given three jobs that all match, A with no priority language and a fixed
    salary, B with a priority language and no salary, C with a priority
    language and a fixed salary, and no other missing field, then the results
    are C, B, A.
  - Given two jobs with a priority language, one with a fixed salary and no
    level and one with a range salary and every field, then the second comes
    first.
  - Given a search by level `senior`, then a job with no level is returned
    after the `senior` jobs of the same priority that miss nothing; with
    `include_missing_data` off, then it is not returned.
  - Given a `listed` job that matches, then its line has the number, the
    title linked to the source URL, the source name and the salary. Given
    ten `listed` jobs with titles and links at their bounds, then the page
    is at most 4000 and every link is whole.
  - Given two matching jobs with the same priority and a `range` salary, the
    second newer, then the newer comes first. Given a job with a `range`
    and one with a `fixed` salary, both with a priority language and the
    range newer, then the fixed one comes first.
  - Given onsite, hybrid and remote jobs (`worldwide`, `latam` and
    countries `[BR, AR]`), when searching with country `BR`, then all of
    them match; a remote job for `[US, CA]` does not.
  - Given a minimum salary of `10000` with currency `BRL` and period `month`,
    then a `fixed` `BRL 10000.00 / month` and a `range`
    `BRL 8000.00 - 12000.00 / month` match, while `USD 10000.00 / month`,
    `BRL 12000.00 / year` and salary kind `none` do not. A query with
    minimum salary without currency or period is invalid; in the command, a
    minimum salary without a period option fills `month`, and one without
    currency replies with the bundle message naming the currency option and
    runs no search.
  - Given jobs matching a keyword in title, company or summary with
    different case or accents, then searching that keyword matches all
    three.
  - Given a gone job that matches every filter of a search, and an open job
    that matches too, then only the open job is returned.
  - Given a `pending` job that matches every filter of a search, then it is
    not returned.
  - Given a record in `pt-BR`, then the command is registered as `vagas`
    with the subcommand `buscar`. Given a record in `en`, or no record,
    then it is `jobs` with the subcommand `search`. In both, the names and
    the descriptions of the options are the texts of their keys in the
    bundle of that locale.
  - Given a record in `pt-BR` and a member whose client is in English, then
    the command is `/vagas buscar` and the results come from the `pt-BR`
    bundle.
  - Given ten posted jobs on page 2, then the output is at most 4000 UTF-16
    code units, lines are numbered 11 to 20 as
    `<number>. <#thread_id> · <salary>` with no title, company, level or
    area, and a job without a salary shows
    `post.salary.none` in the recorded locale.
  - Given matching jobs across multiple pages, then the last line is the
    page indicator from `search.page` with `page`, `pages` and `total`.
  - Given zero matches, then the output is only `search.none` in the
    recorded locale. Given matches above zero and a page past the last page,
    then the output is only `search.page_out_of_range`.
  - Given two searches by one member inside the 5-second cooldown, then the
    second replies with `command.jobs.cooldown` in the recorded locale and
    the remaining seconds rounded up, and runs no search.
  - Given one member who ran a search and the clock advancing past the
    5-second cooldown, then the member's next search runs.
  - Given two different members searching inside the 5-second cooldown, then
    both searches run without affecting each other.
  - Given a member whose search fails query validation, then the cooldown is
    not started and an immediate valid search runs.

## 3. Contracts

None yet.
