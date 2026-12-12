# 004: Publish jobs to the Discord forum

> Status: v0 (draft, owner approval pending) | Date: 2026-11-30
> Protected file: changes only in a commit signed by a maintainer.
> Paths that start with `contracts/` are relative to this folder.

## 1. Why

Every accepted job reaches the community as one forum post with the same
template and a small, stable set of tags. Milestone: M2.

## 2. Requirements

### R-007 — Post template

- **Requirement:** Every post follows one template. The title is
  `[<level>] <area> · <languages> — <company>` and is at most 100
  characters. The body has these fields in this order: company, level, area,
  contract, work model, salary with currency and period, country and posting
  language, stack, source and date, apply link, then a short summary. The
  field labels come from the locale bundle (R-018). A job with a
  `language-warning` (R-005) shows a warning line, from the bundle, right
  after the stack field. The length of each field is bounded by R-001 of
  `specs/003-job-model/spec.md`. When the job has no apply link, the apply
  link field shows the source URL.
- **Acceptance:** Given any accepted job, then a golden test shows the same
  structure, a title of at most 100 characters and a body inside the limit
  that ADR-005 records for Discord.

### R-008 — Forum tags

- **Requirement:** A forum channel allows at most 20 tags and a post at most
  5. Vacant uses 19: 14 areas, 3 work models and 2 contract types. The level
  lives in the title. The bot creates missing tags idempotently and never
  deletes a tag that has posts. The sync never deletes any tag: it keeps and
  reports every tag outside the 19, and when the 19 plus the kept tags would
  pass 20 it fails before changing anything and names the extra tags.
- **Acceptance:** Given an empty forum, when `/vacant setup` runs twice, then
  the forum has exactly 19 tags. Given a job, then its post has at most 4
  tags.

### R-015 — Command permissions

- **Requirement:** Administrative commands (`/vacant ...`) are limited to the
  maintainer role configured for the guild.
- **Acceptance:** Given a member without the role, then the command answers
  with a refusal and changes nothing.

### R-018 — Messages and locales

- **Requirement:** User-facing text lives in bundles under
  `contracts/messages/` (`pt-BR` default, `en`). Repository text stays
  English (ER-002).
- **Acceptance:** Given the bundles, then a parity test fails when a key is
  missing in one locale. A scan for accented letters finds hits only in the
  bundles.

## 3. Decisions

- Q4 (2026-11-30): repository text is English; the bot speaks pt-BR, and the
  bundles are ready for English and Spanish (R-018).

## 4. Decisions as ADRs

- ADR-004: Discord library or none.
- ADR-005: forum tags and post limits (verified against Discord's
  documentation).

## 5. Contracts

- `contracts/messages/`: the locale bundles (`pt-BR` default, `en`; room
  for `es`). Accented text lives only here.
