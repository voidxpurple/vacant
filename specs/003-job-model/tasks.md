# Tasks for 003: Job model and language policy

The issues are the source of truth, and GitHub holds their status. This file
lists them in dependency order so the plan can be read in one place. The
numbers are filled in when the issues are created on GitHub.

- #33
  Catalog enums and the catalog parity test
  Size S. Milestone M1. Blocked by: #32.
- #36
  ProgrammingLanguage catalog and LanguagePolicy
  Size M. Milestone M1. Blocked by: #33.
- #37
  language-policy.yaml and its loader
  Size S. Milestone M1. Blocked by: #36.
- #34
  Money and Salary value objects
  Size S. Milestone M1. Blocked by: #32, #180.
- #35
  Country and ContentLanguage value objects
  Size S. Milestone M1. Blocked by: #32, #180.
- #38
  Job aggregate, fingerprint and rejection reasons
  Size M. Milestone M1. Blocked by: #33, #34, #35,
  #36.
- #45
  Job schema and message bundles with parity tests
  Size S. Milestone M1. Blocked by: #32, #38.
- #188
  Length bounds for the text fields of a Job
  Size S. Milestone M1. Blocked by: #38, #49.
- #196
  Job schema: apply link, summary and length bounds
  Size XS. Milestone M1. Blocked by: #45, #188.
- #201
  Order of saving and publishing a job, and the state of a job not yet
  published
  Size S. Milestone M2. Blocked by: none.
- #202
  Typed reason codes and the salary period check
  Size S. Milestone M2. Blocked by: #38.
- #203
  Job schema: ASCII pattern for the source URL
  Size XS. Milestone M2. Blocked by: #196.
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
- #243
  Job model for jobs outside Brazil: location scope, neutral contract,
  optional salary, any posting language
  Size M. Milestone M3. Blocked by: none.
- #244
  Implement the job model for jobs outside Brazil
  Size M. Milestone M3. Blocked by: #243.
- #250
  Extractors: remote eligibility scope and contract aliases
  Size M. Milestone M3. Blocked by: #66, #68, #244.
- #69
  Extraction chain and policy stage
  Size M. Milestone M3. Blocked by: #65, #66, #67,
  #68, #246, #244, #250, #40.
- #386
  Report of the Lever list: what each company yields, before the source is
  enabled
  Size S. Milestone M3. Blocked by: #286.
- #389
  Remote scope reader: read "Anywhere in" followed by a region or a country
  Size S. Milestone M3. Blocked by: #386.
- #391
  Lever: take the scope of a remote job from its country field when the
  location text names none
  Size S. Milestone M3. Blocked by: #286, #386.
- #398
  Extractor of backend-br/vagas (Portuguese form), its opener and its entry
  Size M. Milestone M5. Blocked by: #396, #397.
- #399
  Extractor of DevOps-Brasil/Vagas, its opener and its entry
  Size M. Milestone M5. Blocked by: #396, #397.
- #427
  Extractor of Jobicy, its opener and its entry, switched on when it works
  Size M. Milestone M5. Blocked by: #396, #400, #440, #441, #442, #443.
- #428
  Extractor of Himalayas, its opener and its entry, switched on when it works
  Size M. Milestone M5. Blocked by: #396, #400, #440, #441, #442, #443.
- #429
  Extractor of We Work Remotely, its opener and its entry, switched on when it
  works
  Size M. Milestone M5. Blocked by: #396, #400, #440, #441, #442, #443.
- #430
  Extractor of Lever, its opener and its entry, switched on when it works
  Size M. Milestone M5. Blocked by: #396, #400, #440, #441, #442, #443.
- #438
  Keep the line breaks of the summary and drop Markdown noise
  Size S. Milestone M5. Blocked by: #436.
- #439
  Classify the area by the first one the job title names
  Size S. Milestone M5. Blocked by: none.
- #492
  Keep the Himalayas apply link unchanged and remove its expired jobs
  Size M. Milestone M5. Blocked by: none.
- #523
  SQL is a complement and does not save a job from the language policy
  Size M. Milestone v0.2.0. Blocked by: #529.
- #526
  Accept jobs with missing data and rank them lower
  Size M. Milestone v0.2.0. Blocked by: #529.
- #532
  Add the data, AI and DBA areas
  Size M. Milestone v0.2.0. Blocked by: #526, #529.
