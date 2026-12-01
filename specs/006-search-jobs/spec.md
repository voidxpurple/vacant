# 006: Search jobs with a command

> Status: v0 (draft, owner approval pending) | Date: 2026-11-30
> Protected file: changes only in a commit signed by a maintainer.
> Paths that start with `contracts/` are relative to this folder.

## 1. Why

A member finds jobs with one command instead of scrolling the forum.
Milestone: M4.

## 2. Requirements

### R-014 — Search command

- **Requirement:** `/vagas buscar` filters by area, level, work model,
  contract, programming language, currency, country, minimum salary and
  keyword. Results are ephemeral, limited to ten per page, sorted with
  priority languages first and then by newest, and link to the forum posts.
  A per-user cooldown applies.
- **Acceptance:** Given stored jobs, when a member searches with two filters,
  then only matching jobs return, in the documented order.

## 3. Contracts

None yet.
