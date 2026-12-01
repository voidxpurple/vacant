# Tasks for 003: Job model and language policy

The issues are the source of truth, and GitHub holds their status. This file
lists them in dependency order so the plan can be read in one place. The
numbers are filled in when the issues are created on GitHub.

- #33
  Catalog enums and the catalog parity test
  Size S. Milestone M1. Blocked by: #32.
- #34
  Money and Salary value objects
  Size S. Milestone M1. Blocked by: #32.
- #35
  Country and ContentLanguage value objects
  Size S. Milestone M1. Blocked by: #32.
- #36
  ProgrammingLanguage catalog and LanguagePolicy
  Size M. Milestone M1. Blocked by: #33.
- #37
  language-policy.yaml and its loader
  Size S. Milestone M1. Blocked by: #36.
- #38
  Job aggregate, fingerprint and rejection reasons
  Size M. Milestone M1. Blocked by: #33, #34, #35,
  #36.
- #45
  Job schema and message bundles with parity tests
  Size S. Milestone M1. Blocked by: #32, #38.
- #65
  Extractor: salary parser for pt-BR and English texts
  Size M. Milestone M3. Blocked by: #34.
- #66
  Extractor: country and posting language
  Size M. Milestone M3. Blocked by: #35.
- #67
  Extractor: programming languages in title and description
  Size M. Milestone M3. Blocked by: #36.
- #68
  Extractor: area, level, contract and work model with aliases
  Size M. Milestone M3. Blocked by: #33.
- #69
  Extraction chain and policy stage
  Size M. Milestone M3. Blocked by: #65, #66, #67,
  #68, #40.
