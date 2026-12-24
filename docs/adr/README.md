# Architecture decision records

An ADR records one decision: the question, the options, the choice and why.
ADRs live here, not inside a feature folder, because a decision outlives the
feature that raised it and often serves several features (the scraping
policy, for example, applies to every source).

## Rules

- File name: `NNNN-short-name.md`, numbered in the order of creation.
- A decision issue (`type: spike`) produces exactly one ADR. The agent
  drafts it, a maintainer approves it in the pull request.
- Every claim about a tool, a library or a platform limit cites a source with
  its date. Nothing comes from memory (ER-002 applies: English only).
- "Use no library" is a valid decision. The standard library is the baseline.
- An accepted ADR is not edited. A new ADR supersedes it and links back.
- A feature spec lists, under "Decisions as ADRs", the ADRs it depends on.

## Template

```text
# ADR-NNN: Title

Status: proposed | accepted | superseded by ADR-NNN
Date: YYYY-MM-DD

## Question
What must be decided, in one or two sentences.

## Options
Each option with its cost, risk and what it needs, with sources.

## Decision
The choice, in one paragraph.

## Consequences
What gets easier, what gets harder, what to watch.
```

## Planned ADRs

- ADR-001: Go layout that enforces the hexagon (002-foundations).
- ADR-002: license and contribution terms (001-governance).
- ADR-003: pipeline tool set (001-governance).
- ADR-004: Discord library or none (004-publish-jobs).
- ADR-005: forum tags and post limits (004-publish-jobs).
- ADR-006: storage (005-collect-jobs).
- ADR-007: scraping and source policy (005-collect-jobs).
- ADR-008: HTTP layer (002-foundations).
- ADR-009 to ADR-014: TabNews, GitHub, GitLab, LinkedIn, APInfo and other
  sources (005-collect-jobs).
- ADR-015: scheduler (005-collect-jobs).
- ADR-016: company career pages (005-collect-jobs, milestone M6).
- ADR-017: where the bot runs (002-foundations, milestone M2).
- ADR-021: sources whose terms are silent (005-collect-jobs).
- ADR-022: off-host backup destination (005-collect-jobs).
- ADR-023: SponsorJobs and ZipRecruiter (005-collect-jobs).
