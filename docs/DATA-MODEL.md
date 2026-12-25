# Data model of the storage

Status: approved by the maintainer on 2026-12-16, with decisions A to G as
recommended and the answers to AS-1, AS-2, AS-10, AS-11 and AS-14 (section
8). The change of 005 R-010 of decision E and the text of section 7 for
`CONTRIBUTING.md` are now in signed commits of the maintainer.
Date: 2026-12-16

This document is the logical model of the storage chosen in ADR-006
(`docs/adr/0006-storage.md`). The first migration,
`internal/adapters/storage/migrations/0001_jobs_and_rejections.sql`, was
written from a sketch. This document comes before any more SQL: the next
migration issue follows the decisions marked here once a maintainer
approves them.

It holds no SQL and no Go code. Where it proposes a change to a spec or an
ADR, the change is a proposal; no spec or ADR is edited here.

## How to read this document

- A rule is cited as `NNN R-xxx`, where `NNN` is the feature folder under
  `specs/`: `003` is `specs/003-job-model/spec.md`, `004` is
  `specs/004-publish-jobs/spec.md`, `005` is
  `specs/005-collect-jobs/spec.md` and `006` is
  `specs/006-search-jobs/spec.md`.
- A functional dependency `A -> B` means that a value of `A` fixes one
  value of `B` in every legal row. A multivalued dependency is written
  `A ->> B`. A set of columns is written between braces.
- Something that no spec or ADR states is marked **ASSUMED** and has an
  identifier `AS-n`. Section 8 lists them all.
- A table or column marked **exists** is built by a migration of
  `internal/adapters/storage/migrations/`.
- The 0001 table `job` is called "job now". The table after decisions A
  and B is called "job next".

## 1. Entities

| Table            | State   | Holds                                      |
| ---------------- | ------- | ------------------------------------------ |
| `job`            | exists  | one accepted job, its post and its gone    |
|                  |         | state                                      |
| `stack_language` | exists  | one programming language of a job (A)      |
| `remote_country` | exists  | one country of a remote scope (A)          |
| `job_framework`  | exists  | one framework detected on a job (005 R-010)|
| `rejection`      | exists  | one rejected posting and its reason        |
| `setup`                       | exists  | the record of `/vacant setup`        |
| `role`                        | exists  | one notification role still recorded |
| `member_filter`               | exists  | one member's notification preferences|
| `member_filter_stack`         | exists  | one stack language of a member filter|
| `member_filter_area`          | exists  | one area of a member filter          |
| `member_filter_level`         | exists  | one level of a member filter         |
| `member_filter_work_model`    | exists  | one work model of a member filter    |
| `member_filter_contract_type` | exists  | one contract type of a member filter |
| `member_filter_location`      | exists  | one location of a member filter      |
| `member_filter_muted_source`  | exists  | one source that a member muted       |
| `pending_dm`                  | exists  | one queued DM delivery for a job     |
| `log_post`                    | exists  | the log forum post of one source     |
| `notification_day`            | exists  | the notification counts of one day   |
| `pending_dm_match`            | exists  | one matched filter of a queued DM    |
| `collection_run`              | exists  | the last run of one source           |

A `source` table and a `company` table are not proposed (decision F).

## 2. Attributes

Types are the SQLite types of the adapter. Times are unix seconds from the
injected clock (ADR-006, "How it is used"). A Discord id is `TEXT`, as in
0001 (`thread_id`): the adapter never does arithmetic on it. "Null" is
`no` when the column is `NOT NULL`.

### 2.1 Table job

| Attribute          | Type    | Null | Rule that gives it                   |
| ------------------ | ------- | ---- | ------------------------------------ |
| `fingerprint`      | TEXT    | no   | 003 R-009: sha256 of company, title  |
|                    |         |      | and canonical URL, in hex            |
| `title`            | TEXT    | no   | 003 R-001: at most 150 units         |
| `company`          | TEXT    | no   | 003 R-001: at most 100 units         |
| `source_name`      | TEXT    | no   | 003 R-001: at most 40 units          |
| `source_url`       | TEXT    | no   | 003 R-001: ASCII, at most 300        |
| `apply_link`       | TEXT    | no   | 003 R-001: optional, at most 400,    |
|                    |         |      | ASCII; the empty text means none     |
| `summary`          | TEXT    | no   | 003 R-001: optional, at most 1500    |
|                    |         |      | units; the empty text means none     |
| `contract_type`    | TEXT    | yes  | exists, migration 0012. 003 R-002:   |
|                    |         |      | catalog of 3; null when not informed |
| `work_model`       | TEXT    | yes  | exists, migration 0012. 003 R-002:   |
|                    |         |      | catalog of 3; null when not informed |
| `area`             | TEXT    | no   | 003 R-002: catalog of 17             |
| `level`            | TEXT    | yes  | exists, migration 0012. 003 R-002:   |
|                    |         |      | catalog of 6; null when not informed |
| `salary_kind`      | TEXT    | no   | 003 R-003: `fixed`, `range`, `none`  |
| `salary_currency`  | TEXT    | yes  | 003 R-003: ISO 4217, null for `none` |
| `salary_min`       | INTEGER | yes  | 003 R-003: minor units               |
| `salary_max`       | INTEGER | yes  | 003 R-003: minor units               |
| `salary_period`    | TEXT    | yes  | 003 R-003: `hour`, `month`, `year`   |
| `country`          | TEXT    | yes  | 003 R-004: ISO 3166-1 alpha-2, for   |
|                    |         |      | an onsite, hybrid or unknown-model   |
|                    |         |      | job; null when remote or omitted     |
| `remote_scope`     | TEXT    | yes  | 003 R-004: `worldwide`, `region`,    |
|                    |         |      | `countries`; null if not remote/set  |
| `remote_region`    | TEXT    | yes  | 003 R-004: a region catalog value    |
| `language`         | TEXT    | no   | 003 R-004: BCP 47 primary tag        |
| `published_at`     | INTEGER | no   | 003 R-001: the published date        |
| `expires_at`       | INTEGER | yes  | exists, migration 0010. 005 R-039:   |
|                    |         |      | the expiry date the source gives;    |
|                    |         |      | null when it gives none              |
| `state`            | TEXT    | no   | 003 R-009: `pending`, `published`,   |
|                    |         |      | `listed` (migration 0013, 004 R-045) |
| `thread_id`        | TEXT    | yes  | 003 R-009: set by `RecordThread`     |
| `classic_post`     | INTEGER | no   | exists, migration 0017. 004 R-007:   |
|                    |         |      | 1 for a post created as a classic    |
|                    |         |      | message, before Components V2; 0     |
|                    |         |      | for any other job                    |
| `missed_runs`      | INTEGER | no   | exists, migration 0004. 005 R-039:   |
|                    |         |      | consecutive successful collections   |
|                    |         |      | that did not list the job; from 0    |
| `gone_at`          | INTEGER | yes  | exists, migration 0004. 005 R-039,   |
|                    |         |      | 003 R-009: when the job became gone  |
| `action_state`     | TEXT    | yes  | exists, migration 0004. 004 R-040:   |
|                    |         |      | `pending`, `done`, `given-up`; null  |
|                    |         |      | unless gone and with a post (F7)     |
| `action_attempts`  | INTEGER | no   | exists, migration 0004. 004 R-040:   |
|                    |         |      | failed attempts, at most 5; from 0   |
| `action_steps`     | INTEGER | no   | exists, migration 0004. 004 R-040:   |
|                    |         |      | finished steps, 0 to 3; from 0       |

"Units" are UTF-16 code units, counted after trimming (003 R-001).

Migration 0002 removed the columns `stack_languages` and `remote_countries`
of migration 0001. The comma texts moved to the child tables
`stack_language` (2.2) and `remote_country` (2.3), one row per value, and
the migration copied every stored value. A salary figure is a positive
integer (AS-14).

Two answers of the maintainer (2026-12-16) shape the gone group:

- 004 R-040 says that a step of the action that already finished is not
  repeated (AS-1). The maintainer decided that a column holds the number
  of finished steps, 0 to 3. Migration 0004 adds the column `action_steps`.
  No code writes it yet.
- 004 R-040 says "the number of attempts", and also that the action is
  `given-up` after it "has failed 5 times in all" (AS-2). The maintainer
  decided that `action_attempts` counts failed attempts.

### 2.2 Table stack_language (exists, decision A)

| Attribute     | Type | Null | Rule that gives it                     |
| ------------- | ---- | ---- | -------------------------------------- |
| `fingerprint` | TEXT | no   | the job; a reference to `job`          |
| `language`    | TEXT | no   | 003 R-006: a programming language of   |
|               |      |      | the Go catalog                         |

003 R-001 says the stack holds distinct catalog values and 003 R-005 says
the order of languages does not matter, so the list is a set: there is no
position column. The order of the title (003 R-006) is computed from the
priority list of `language-policy.yaml`.

### 2.3 Table remote_country (exists, decision A)

| Attribute     | Type | Null | Rule that gives it                     |
| ------------- | ---- | ---- | -------------------------------------- |
| `fingerprint` | TEXT | no   | the job; a reference to `job`          |
| `country`     | TEXT | no   | 003 R-004: ISO 3166-1 alpha-2; the     |
|               |      |      | scope `countries` holds one or more    |

### 2.4 Table job_framework (exists, migration 0006)

| Attribute     | Type | Null | Rule that gives it                    |
| ------------- | ---- | ---- | ------------------------------------- |
| `fingerprint` | TEXT | no   | the job; a reference to `job`         |
| `framework`   | TEXT | no   | 003 R-005, R-006; 005 R-010: catalog  |
|               |      |      | value of `domain.Frameworks()`        |

Rows saved before migration 0006 have no rows in `job_framework` and keep
their `pending` state without being rejected on re-evaluation.

### 2.5 Table rejection

| Attribute     | Type    | Null | Rule that gives it                    |
| ------------- | ------- | ---- | ------------------------------------- |
| `source_name` | TEXT    | no   | 005 R-010: the source of the posting  |
| `source_url`  | TEXT    | no   | 005 R-010, R-013: the source link     |
| `reason`      | TEXT    | no   | 005 R-010: the reason code; 003 R-001 |
|               |         |      | to R-004 list the codes (decision E); |
|               |         |      | lowercase letters and `-` only        |
| `rejected_at` | INTEGER | no   | exists. The time of the newest        |
|               |         |      | rejection with the same three values  |

The key of `rejection` is `{source_name, source_url, reason}` (migration
0002). The column `id` of migration 0001 is gone.

### 2.6 Table setup (exists, migrations 0003, 0008, 0009 and 0015)

| Attribute         | Type | Null | Rule that gives it                        |
| ----------------- | ---- | ---- | ----------------------------------------- |
| `guild_id`        | TEXT | no   | 004 R-008: "the bot records the guild id" |
| `forum_id`        | TEXT | no   | 004 R-008: the forum id                   |
| `locale`          | TEXT | no   | 004 R-008, R-018: `pt-BR` or `en`         |
| `log_forum_id`    | TEXT | yes  | 004 R-041: private log forum id           |
| `guide_thread_id` | TEXT | yes  | 004 R-042: pinned guide thread id         |
| `guide_text_hash` | TEXT | yes  | 004 R-042: hash of guide title and body   |

004 R-008 ("One guild") says the bot keeps one record of setup: the table
holds at most one row. ADR-006 says the same ("at most one row").

### 2.7 Table role (exists, migration 0003)

004 R-037 moved notifications to direct messages. The bot adds no row to
this table now: at start it deletes each recorded role and its row. The
attributes are those of the roles of earlier versions.

| Attribute | Type | Null | Rule that gives it                         |
| --------- | ---- | ---- | ------------------------------------------ |
| `kind`    | TEXT | no   | 004 R-037: `area` or `level`               |
| `value`   | TEXT | no   | 004 R-037: a value of the catalog of kind  |
| `role_id` | TEXT | no   | 004 R-037: the Discord id of the role      |

The name of a role is not stored: 004 R-037 sets it from the bundle keys
`role.area.<value>` and `role.level.<value>` in the recorded locale, so it
is a function of `kind`, `value` and the locale of `setup`.

### 2.8 Table member_filter (exists, migration 0007)

| Attribute              | Type    | Null | Rule that gives it                |
| ---------------------- | ------- | ---- | --------------------------------- |
| `user_id`              | TEXT    | no   | 004 R-037: Discord user id        |
| `include_no_stack`     | INTEGER | no   | 004 R-037: `1` (default) or `0`   |
| `include_missing_data` | INTEGER | no   | exists, migration 0013. 004       |
|                        |         |      | R-045: `1` (default) or `0`       |

No other personal data (such as username or display name) is stored (004
R-037).

### 2.9 Child tables of member_filter (exists, migrations 0007, 0011 and 0019)

Each of the six filter dimensions of 004 R-037, and the set of muted
sources, has its own child table referencing `member_filter (user_id)` with
`ON DELETE CASCADE` and `ON UPDATE CASCADE`:

| Table                         | Attribute       | Type | Null | Rule        |
| ----------------------------- | --------------- | ---- | ---- | ----------- |
| `member_filter_stack`         | `user_id`       | TEXT | no   | FK          |
|                               | `language`      | TEXT | no   | 004 R-037   |
| `member_filter_area`          | `user_id`       | TEXT | no   | FK          |
|                               | `area`          | TEXT | no   | 003 R-002   |
| `member_filter_level`         | `user_id`       | TEXT | no   | FK          |
|                               | `level`         | TEXT | no   | 003 R-002   |
| `member_filter_work_model`    | `user_id`       | TEXT | no   | FK          |
|                               | `work_model`    | TEXT | no   | 003 R-002   |
| `member_filter_contract_type` | `user_id`       | TEXT | no   | FK          |
|                               | `contract_type` | TEXT | no   | 003 R-002   |
| `member_filter_location`      | `user_id`       | TEXT | no   | FK          |
|                               | `location`      | TEXT | no   | 004 R-037   |
| `member_filter_muted_source`  | `user_id`       | TEXT | no   | FK          |
|                               | `source_name`   | TEXT | no   | 004 R-037   |

A muted source is not a filter: a member with rows only in
`member_filter_muted_source` has no saved filter and receives nothing. The
table holds the muted sources, not the wanted ones, so a source added later
reaches every member. `source_name` is the value of `job.source_name` and
not a foreign key, because a source is not a table (decision F).

### 2.10 Table pending_dm (exists, migration 0007)

| Attribute     | Type    | Null | Rule that gives it                    |
| ------------- | ------- | ---- | ------------------------------------- |
| `user_id`     | TEXT    | no   | FK to `member_filter (user_id)`       |
| `fingerprint` | TEXT    | no   | FK to `job (fingerprint)`             |
| `created_at`  | INTEGER | no   | 004 R-037: queue time (24h expiry)    |

Both foreign keys use `ON DELETE CASCADE` and `ON UPDATE CASCADE`, so
deleting a member's filters via `/notify clear` removes their pending
deliveries too (004 R-037).

### 2.11 What the search needs

006 R-014 filters on nine fields, leaves out gone jobs and sorts by four
keys. Every one is answered by the tables above; no table is added for it.

| Need                          | Answered by                             |
| ----------------------------- | --------------------------------------- |
| area, level, work model,      | the columns of `job`                    |
| contract                      |                                         |
| programming language          | `stack_language` (a row for the         |
|                               | language); with comma text it would be  |
|                               | a text search                           |
| currency                      | `salary_currency`                       |
| country                       | `country`, `remote_scope`,              |
|                               | `remote_region`, `remote_country` (AS-7)|
| minimum salary                | `salary_max`, `salary_period` (AS-8)    |
| keyword                       | a text search on the columns of AS-9    |
| gone jobs left out            | `gone_at` is null                       |
| key 1: priority language      | `stack_language` against the priority   |
|                               | list, passed to the query (see below)   |
| key 2: missing fields count   | null count of `contract_type`, `level`, |
|                               | `work_model`, location and `salary_kind`|
| key 3: salary kind            | `salary_kind`                           |
| key 4: newest first           | `published_at` (see AS-10)              |
| link to the forum post        | `thread_id`; a pending job has none     |

The priority list is data of `language-policy.yaml` (003 R-005). It is not
copied into a table: a copy would be a second source of truth, and no
priority flag is stored on a job, because it would be a value derived from
`stack_language` (a dependency, see section 3.1). Indexes are a matter of
the migration, not of the logical model: migration 0002 adds one on
`stack_language.language` and one on `remote_country.country` for the
filters of the search, and migration 0005 adds partial indexes on `job`
for `state = 'published' AND gone_at IS NULL` covering publication time,
area, level, work model, contract type, salary, country and remote scope.
Migration 0013 widens them to `state IN ('published', 'listed')`.

### 2.12 Diagram of the logical model

```mermaid
erDiagram
    JOB ||--o{ STACK_LANGUAGE : lists
    JOB ||--o{ REMOTE_COUNTRY : "open to"
    JOB ||--o{ JOB_FRAMEWORK : names
    JOB ||--o{ PENDING_DM : queues
    MEMBER_FILTER ||--o{ MEMBER_FILTER_STACK : filters
    MEMBER_FILTER ||--o{ MEMBER_FILTER_AREA : filters
    MEMBER_FILTER ||--o{ MEMBER_FILTER_LEVEL : filters
    MEMBER_FILTER ||--o{ MEMBER_FILTER_WORK_MODEL : filters
    MEMBER_FILTER ||--o{ MEMBER_FILTER_CONTRACT_TYPE : filters
    MEMBER_FILTER ||--o{ MEMBER_FILTER_LOCATION : filters
    MEMBER_FILTER ||--o{ MEMBER_FILTER_MUTED_SOURCE : mutes
    MEMBER_FILTER ||--o{ PENDING_DM : receives
    PENDING_DM ||--o{ PENDING_DM_MATCH : "matched by"
    JOB {
        text fingerprint PK
        text title
        text company
        text source_name
        text source_url
        text apply_link
        text summary
        text contract_type "null"
        text work_model "null"
        text area
        text level "null"
        text salary_kind
        text salary_currency "null"
        int salary_min "null"
        int salary_max "null"
        text salary_period "null"
        text country "null"
        text remote_scope "null"
        text remote_region "null"
        text language
        int published_at
        int expires_at "null"
        text state
        text thread_id "null, unique"
        int classic_post
        int missed_runs
        int gone_at "null"
        text action_state "null"
        int action_attempts
        int action_steps
    }
    STACK_LANGUAGE {
        text fingerprint PK, FK
        text language PK
    }
    REMOTE_COUNTRY {
        text fingerprint PK, FK
        text country PK
    }
    JOB_FRAMEWORK {
        text fingerprint PK, FK
        text framework PK
    }
    REJECTION {
        text source_name PK
        text source_url PK
        text reason PK
        int rejected_at
    }
    SETUP {
        text guild_id
        text forum_id
        text locale
        text log_forum_id "null, unique"
        text guide_thread_id "null, unique"
        text guide_text_hash "null"
    }
    ROLE {
        text kind PK
        text value PK
        text role_id "unique"
    }
    MEMBER_FILTER {
        text user_id PK
        int include_no_stack
        int include_missing_data
    }
    MEMBER_FILTER_STACK {
        text user_id PK, FK
        text language PK
    }
    MEMBER_FILTER_AREA {
        text user_id PK, FK
        text area PK
    }
    MEMBER_FILTER_LEVEL {
        text user_id PK, FK
        text level PK
    }
    MEMBER_FILTER_WORK_MODEL {
        text user_id PK, FK
        text work_model PK
    }
    MEMBER_FILTER_CONTRACT_TYPE {
        text user_id PK, FK
        text contract_type PK
    }
    MEMBER_FILTER_LOCATION {
        text user_id PK, FK
        text location PK
    }
    MEMBER_FILTER_MUTED_SOURCE {
        text user_id PK, FK
        text source_name PK
    }
    PENDING_DM {
        text user_id PK, FK
        text fingerprint PK, FK
        int created_at
    }
    PENDING_DM_MATCH {
        text user_id PK, FK
        text fingerprint PK, FK
        int position PK
        text filter
        text value "null when the job has none"
    }
    LOG_POST {
        text source_name PK
        text thread_id "unique"
    }
    NOTIFICATION_DAY {
        text day PK
        int queued
        int delivered
        int refused
        int members "null while open"
    }
    COLLECTION_RUN {
        text source_name PK
        int ran_at
    }
```

`REJECTION`, `SETUP`, `ROLE`, `LOG_POST`, `NOTIFICATION_DAY` and
`COLLECTION_RUN` have no line to another table, on purpose.

- A rejected posting is never stored as a job, so `rejection` has nothing
  to refer to (005 R-010).
- `setup` holds the one guild. A role belongs to that guild, so `role` has
  no `guild_id`; 004 R-008 ("One guild") refuses a second guild, so the
  column would hold one value in every row.
- A source is an entry of the source list of the bot and is not a table
  (decision F). A source gets a `log_post` row at its first logged result,
  whether or not any of its jobs is stored. It gets a `collection_run` row
  when its first run starts, also before any job is stored.
- `notification_day` holds counts only. A line to `member_filter` would store
  who was notified, which 004 R-046 forbids.

### 2.13 Table log_post (exists, migration 0014)

| Attribute     | Type | Null | Rule that gives it                   |
| ------------- | ---- | ---- | ------------------------------------ |
| `source_name` | TEXT | no   | 004 R-041: one post for each source  |
| `thread_id`   | TEXT | no   | 004 R-041: "records its thread id"   |

The forum is not stored in the row: `setup` holds the one log forum. When a
forum is replaced, Discord answers that the recorded post does not exist and
the bot records the new one in the same row. The post of the daily summary
(004 R-046) has a row too, with the fixed `source_name`
`notification-summary`, so a change of locale keeps the same post.

### 2.14 Table notification_day (exists, migration 0018)

| Attribute   | Type    | Null | Rule that gives it                      |
| ----------- | ------- | ---- | --------------------------------------- |
| `day`       | TEXT    | no   | 004 R-046: a UTC day, as `YYYY-MM-DD`   |
| `queued`    | INTEGER | no   | 004 R-046: notifications queued         |
| `delivered` | INTEGER | no   | 004 R-046: notifications delivered      |
| `refused`   | INTEGER | no   | 004 R-046: refused with `50007`         |
| `members`   | INTEGER | yes  | 004 R-046: members with a saved filter, |
|             |         |      | taken when the day is closed            |

A null `members` marks a day that is still open. Closing a day sets it once,
before the summary is sent, so no summary is sent twice. Each count is added
in the transaction that queues the entry in `pending_dm` or removes it.

### 2.15 Table pending_dm_match (exists, migration 0020)

| Attribute     | Type    | Null | Rule that gives it                      |
| ------------- | ------- | ---- | --------------------------------------- |
| `user_id`     | TEXT    | no   | FK to `pending_dm`                      |
| `fingerprint` | TEXT    | no   | FK to `pending_dm`                      |
| `position`    | INTEGER | no   | 004 R-037: the order of the lines and   |
|               |         |      | of the languages of the job             |
| `filter`      | TEXT    | no   | 004 R-037: one of the six filters       |
| `value`       | TEXT    | yes  | 004 R-037: the job value that matched;  |
|               |         |      | null when the job has none              |

The foreign key `{user_id, fingerprint}` uses `ON DELETE CASCADE` and
`ON UPDATE CASCADE`, so the matched filters leave with their queue entry. The
rows are written in the transaction that queues the entry and never change,
so a later change of the filters does not reach a waiting message. An entry
with no row was queued before migration 0020 and is sent with no filter line.

### 2.16 Table collection_run (exists, migration 0021)

| Attribute     | Type    | Null | Rule that gives it                     |
| ------------- | ------- | ---- | -------------------------------------- |
| `source_name` | TEXT    | no   | 005 R-035: one moment for each source  |
| `ran_at`      | INTEGER | no   | 005 R-035: the moment of the last run  |

Recording a moment replaces the one of the source, so the table holds no
history. A source with no row has no record. The table holds no personal
data.

## 3. Keys and dependencies

### 3.1 Table job

Candidate keys:

- `{fingerprint}`: 003 R-009, "each job has a fingerprint"; it is the
  primary key.
- `{thread_id}`: 003 R-009 and 005 R-010 record one thread id per job, and
  0001 makes it `UNIQUE` (kept by 0002). It is a key only for a published
  job: SQLite
  allows many nulls in a `UNIQUE` column, so a pending or listed job has no
  key value here. This matters for the rule of `state` below.
- `{company, title, source_url}`: **ASSUMED** (AS-3). The fingerprint is a
  function of these three columns (NewFingerprint in
  `internal/domain/fingerprint.go` gets exactly their stored values), so
  two legal rows cannot agree on the three: they would have the same
  fingerprint, and the primary key refuses it. The database does not
  declare this key; it holds because of the fingerprint.

Functional dependencies. Every column depends on the key, so the lines
below list only the dependencies whose left side is not the key, then the
key dependencies in one line.

- **F1**: `fingerprint ->` every other column. Rule: 003 R-009.
- **F2**: `thread_id ->` every other column, for a job that has a thread
  id. Rule: 003 R-009 and 005 R-010 (one post per job).
- **F3**: `{company, title, source_url} -> fingerprint`. A computation,
  not a stored lookup. ASSUMED (AS-3); the computation is 003 R-009.
- **F4**: `{salary_min, salary_max} -> salary_kind`. Rule: 003 R-003.
  `none` holds no figure, `fixed` is one amount (min equals max) and
  `range` has min lower than max.
- **F5**: `{country, remote_region} -> remote_scope` does **not** hold
  after migration 0002 (decision A). With the countries in
  `remote_country`, a row with a null country and a null region can be
  `worldwide` or `countries`, so the scope is an attribute of its own. The
  CHECK of the location shape still fixes the scope when `country` or
  `remote_region` is set; the scope `countries` needs rows in
  `remote_country`, a rule across tables that stays in the code (5.2).
  Rule: 003 R-004. In migration 0001 the dependency held, with
  `remote_countries` as a third column.
- **F6**: `thread_id is null -> state` does **not** hold after migration
  0013: a `pending` job and a `listed` job both have no thread id. It held
  before, when a job was pending until its thread id was recorded. What
  remains is a rule across two columns, kept by a CHECK: `state` is
  `published` if and only if `thread_id` is set. Rule: 003 R-009.
- **F7**: `action_state` is set if and only if `gone_at` is set and
  `thread_id` is set. Rule: 005 R-039 and 004 R-040; the action acts on a
  post, so a gone job with no post has a null `action_state`.
- **F8**: `action_attempts = 5` and not done `-> action_state` is
  `given-up`. Rule: 004 R-040; given up after 5 failures.

Dependencies that do **not** hold, and a reader may expect them:

- `source_url -> source_name` does not hold. 003 R-009 ("two sources with
  the same URL, then one post exists") lets one URL come from two sources;
  the stored row keeps the first. The URL does not fix the name.
- `company -> anything`: no spec ties an attribute to a company.
- `source_name -> action` (close or delete) holds in the adapter code
  (005 R-039 says the source declares it through the `JobSource` port), but
  the action is not stored, so it is no dependency of the table. If it
  were stored it would add `source_name -> action`, a dependency on a
  non-key.
- `area -> level`, `level -> contract_type` and the other pairs of
  catalogs: no spec correlates two catalogs.
- `country -> region`, `currency -> minor-unit digits`: data of the Go
  catalogs, not stored.

Multivalued dependencies:

- The job has two independent sets, the programming languages and the
  countries of a remote scope: `fingerprint ->> language` and
  `fingerprint ->> country`. No spec relates a language to a country of the
  scope: AS-4 states that they are independent. Since migration 0002 the
  two sets are not columns of `job`: each is a table of its own (section
  3.2), so `job` has no multivalued dependency left over them. They are the
  reason for the two separate tables of decision A.
- No other multivalued dependency exists in `job`: every column holds one
  value per job. (A functional dependency such as F4 is also a multivalued
  one; 4.3 counts it.)

### 3.2 Tables stack_language, remote_country and job_framework

Candidate key of each: all of its columns, `{fingerprint, language}`,
`{fingerprint, country}` and `{fingerprint, framework}`. A set has no
duplicates: 003 R-001 says the stack holds distinct values; 003 R-004 lists
"one or more countries" with no repeat (AS-5); 003 R-006 detects each
framework as a set. Migrations 0002 and 0006 declare each key as the
primary key of the table. The column `fingerprint` is a foreign key to
`job (fingerprint)` with `ON DELETE CASCADE` and `ON UPDATE CASCADE`, so a
child row has a job and goes with it. Each of `stack_language` and
`remote_country` has an index on its second column for the filter of the
search.

No functional dependency beyond the key. Multivalued dependencies: only
the trivial ones. If the lists were in one table, the independent sets
`fingerprint ->> language`, `fingerprint ->> country` and
`fingerprint ->> framework` would have a left side that is not a key, a 4NF
violation and a cartesian product (decision A, option A4).

### 3.3 Table rejection

Candidate key: `{source_name, source_url, reason}`, the primary key of
migration 0002. In 0001 the key was a surrogate `{id}` with no spec behind
it, and no natural key was declared. 005 R-010 now says that a rejection
with the same three values is updated and not repeated, so the key is a
rule of the spec (AS-6 assumed it before). The migration merged the rows
that repeated the three values into one, with the newest time.

Functional dependencies: `{source_name, source_url, reason} ->
rejected_at`, from the key, and none else. In particular
`{source_name, source_url} -> reason` does not hold, since the same
posting can fail for another reason after the source changes it (005
R-010: a posting rejected later for another reason is a new row).

### 3.4 Table setup

One row (004 R-008, "One guild"). Candidate keys: `{guild_id}`, `{forum_id}`,
`{log_forum_id}` and `{guide_thread_id}` (for a setup with a log forum or
guide post; SQLite allows null in a `UNIQUE` index).
`guild_id -> forum_id, locale, log_forum_id, guide_thread_id, guide_text_hash`
is 004 R-008, R-041 and R-042: the record holds one forum, one locale, at most
one log forum and at most one guide thread with its text hash per guild.
`forum_id -> guild_id`, `log_forum_id -> guild_id` and
`guide_thread_id -> guild_id` hold in Discord (a channel or thread belongs to
one guild); they are not rules of the project. No other dependency: the locale
is a choice of the maintainer.

### 3.5 Table role

Candidate keys:

- `{kind, value}`: the roles of earlier versions were created idempotently,
  so a value has at most one recorded role (AS-5).
- `{role_id}`: a Discord role id is unique in a guild (Discord, not a
  project rule). It also keeps one role from standing for two values.

Functional dependencies: `{kind, value} -> role_id` and
`role_id -> {kind, value}`, both only from the two keys. No multivalued
dependency.

### 3.6 Table member_filter and its child tables

Candidate key of `member_filter`: `{user_id}`, with the single functional
dependency `user_id -> include_no_stack, include_missing_data`. No
multivalued dependency.

Candidate key of each of the seven child tables: all of its columns
(`{user_id, language}`, `{user_id, area}`, `{user_id, level}`,
`{user_id, work_model}`, `{user_id, contract_type}`,
`{user_id, location}`, `{user_id, source_name}`). Each filter dimension and
the muted sources are a set without duplicates, so there are no dependencies
beyond the key and only trivial multivalued dependencies. Splitting the
seven sets into seven tables avoids the 4NF violation of storing independent
multivalued attributes together (decision A).

### 3.7 Table pending_dm

Candidate key: `{user_id, fingerprint}`, enforcing "one entry per member
and job" (004 R-037). Functional dependency:
`{user_id, fingerprint} -> created_at`, from the key alone. No multivalued
dependency.

### 3.8 Join dependencies

No join dependency is stated or assumed beyond those that the keys imply,
in any table. The only decomposition the rules suggest, the salary group
or the location group split from `job`, is a decision (B), not a
dependency of the data.

### 3.9 Table log_post

Candidate keys: `{source_name}` (004 R-041, one post for each source) and
`{thread_id}` (a Discord thread id is unique). Functional dependencies:
`source_name -> thread_id` and `thread_id -> source_name`, both only from the
keys. No multivalued dependency. The table is in every form of 4.1, 6NF
included.

### 3.10 Table notification_day

Candidate key: `{day}`. Functional dependency:
`day -> queued, delivered, refused, members`, from the key alone. No
multivalued dependency. The table is in every form of 4.1 except 6NF: it
keeps four counts in one row, because they are always read together.

### 3.11 Table pending_dm_match

Candidate key: `{user_id, fingerprint, position}`. Functional dependency:
`{user_id, fingerprint, position} -> filter, value`, from the key alone. No
multivalued dependency. The code writes each pair of `filter` and `value`
once for an entry; no constraint states it, so the table is not in DKNF. It
is not in 6NF either: `filter` and `value` share one row, because one says
nothing without the other. It is in every other form of 4.1.

### 3.12 Table collection_run

Candidate key: `{source_name}` (005 R-035, one moment for each source).
Functional dependency: `source_name -> ran_at`, from the key alone. No
multivalued dependency. The table is in every form of 4.1, 6NF included.

## 4. Normal forms

### 4.1 Definitions used

Written in plain words, for the check below. Each form needs the previous
ones, except where noted.

- **1NF**: every column holds one atomic value and no group repeats.
- **2NF**: no non-key column depends on part of a candidate key.
- **3NF**: for every dependency `X -> A`, either `X` contains a key or `A`
  is part of some candidate key.
- **EKNF** (elementary key normal form): for every elementary dependency
  `X -> A`, either `X` contains a key or `A` is part of an elementary key.
- **BCNF**: for every non-trivial dependency `X -> A`, `X` contains a key.
- **4NF**: for every non-trivial multivalued dependency `X ->> Y`, `X`
  contains a key.
- **ETNF** (essential tuple normal form): BCNF, and every non-trivial join
  dependency that holds has a component that contains a key.
- **5NF**: every join dependency that holds is implied by the keys.
- **DKNF** (domain-key normal form): every constraint of the table is a
  consequence of its domain constraints and its key constraints.
- **6NF**: no non-trivial join dependency at all: the table is a key and
  at most one other attribute (a form made for temporal data).

These are the definitions of the literature (Codd, Boyce, Zaniolo for
EKNF, Fagin for 4NF, 5NF and DKNF, Darwen, Date and Fagin for ETNF and
Date, Darwen and Lorentzos for 6NF). A maintainer who wants the exact
statements finds them there. Where a form depends on BCNF, a table that is
not in BCNF is not in that form either.

### 4.2 Result

| Form | job now | job next | stack | remote | rejection | setup | role | mf  | mf child | pending_dm |
| ---- | ------- | -------- | ----- | ------ | --------- | ----- | ---- | --- | -------- | ---------- |
| 1NF  | no      | yes      | yes   | yes    | yes       | yes   | yes  | yes | yes      | yes        |
| 2NF  | yes     | yes      | yes   | yes    | yes       | yes   | yes  | yes | yes      | yes        |
| 3NF  | no      | no       | yes   | yes    | yes       | yes   | yes  | yes | yes      | yes        |
| EKNF | no      | no       | yes   | yes    | yes       | yes   | yes  | yes | yes      | yes        |
| BCNF | no      | no       | yes   | yes    | yes       | yes   | yes  | yes | yes      | yes        |
| 4NF  | no      | no       | yes   | yes    | yes       | yes   | yes  | yes | yes      | yes        |
| ETNF | no      | no       | yes   | yes    | yes       | yes   | yes  | yes | yes      | yes        |
| 5NF  | no      | no       | yes   | yes    | yes       | yes   | yes  | yes | yes      | yes        |
| DKNF | no      | no       | yes   | no     | yes       | yes   | no   | yes | yes      | yes        |
| 6NF  | no      | no       | yes   | yes    | yes       | no    | yes  | no  | yes      | yes        |

"Stack" is `stack_language` and "remote" is `remote_country`. They differ
only in DKNF: the rule of the scope `countries` (decision A) concerns
`remote_country` alone. "Mf" is `member_filter` and "mf child" covers its
seven child tables. "Job now" is `job` of migration 0001. "Job next"
is `job` as migration 0002 leaves it (decision A done, decision B kept as
recommended), and with the gone columns of migration 0004. Its failures are
the
accepted exceptions of 4.4. The columns "stack", "remote" and
"rejection" are the tables as migration 0002 builds them; "rejection"
changed with it (key, DKNF and 6NF are re-checked in 4.3).

### 4.3 Evidence

**Job now (0001).**

- 1NF: no. `stack_languages` and `remote_countries` hold a list in one
  text value (decision A). `apply_link` and `summary` use the empty text
  for "none"; this is a convention and not a list, so it does not break
  1NF.
- 2NF: yes. The key has one column, so no dependency on part of a key
  exists. (The table is not in 1NF, so this is a reading of the key only.)
- 3NF: no. F4 has the left side `{salary_min, salary_max}`, not a key, and
  `salary_kind` is not part of a key. F6 and F5 are of the same kind for
  `state` and `remote_scope`. F5 and F6 hold through the CHECKs of 0001.
- EKNF: no, for the same dependencies: their right sides are in no key.
- BCNF: no, for F4, F5 and F6.
- 4NF: no. A functional dependency is also a multivalued one, so F4 is a
  non-trivial multivalued dependency with a left side that is not a key.
- ETNF and 5NF: no. Both include BCNF, and `job` is not in BCNF.
- DKNF: no. Three constraints of 0001 relate several columns and are
  neither a domain nor a key constraint: the salary shape, the location
  shape, and `state` with `thread_id`. Migration 0004 adds a fourth, the
  gone group.
- 6NF: no. The table has far more than a key and one attribute.

**Job next (migration 0002).** The lists left the table, so 1NF holds.
The rest is as for "job now" for `salary_kind` and `state`, which stay
(B1), and for the gone group of migration 0004. Migration 0013 ends F6
(3.1) and keeps its CHECK. `remote_scope` is no
longer a function of the columns of `job`: with the countries in
`remote_country`, the same row (country null, region null) can be
`worldwide` or `countries`, so F5 no longer holds and the scope becomes an
attribute of its own, tied to the child rows by a constraint across tables
(decision A, kept in the code, 5.2). So the failures of 3NF, EKNF, BCNF and
4NF come from F4 (and from F7 and F8, members of the same family). DKNF
still fails: the CHECKs of the salary shape, the location shape, `state`
with `thread_id` and the work model with the location relate several
columns. The catalog, length, ASCII and positive figure CHECKs of 0002 are
domain constraints and do not change that.

**Child tables.**

- 1NF, 2NF: yes. One atomic value per column; the key is both columns, and
  there is no other column.
- 3NF, EKNF, BCNF: yes. There is no dependency beyond the key.
- 4NF, ETNF, 5NF: yes. Only trivial multivalued dependencies; this is the
  reason the two lists are two tables (A4 would break 4NF).
- DKNF of `stack_language` and `job_framework`: yes. Their constraints are
  the key, the domain of `language` (not empty) or `framework` (catalog
  value) and the reference to `job`; no rule across tables concerns them.
- DKNF of `remote_country`: no. The rule "the scope `countries` needs at
  least one country, and the other scopes none" is a constraint across
  `job` and this table. It is neither a domain nor a key constraint
  (decision A).
- 6NF, both: yes. Each table is a key and no other attribute.

**Rejection.**

- 1NF to 5NF, ETNF: yes. One key, `{source_name, source_url, reason}`;
  the only dependency, `rejected_at` on the key, comes from it. In 0001
  the key was `id` and the natural key was not declared, so the duplicates
  of one posting were a redundancy of the data; migration 0002 declares
  the key and merged the duplicates (decision E).
- DKNF: yes. The constraints are the key and the domain of `reason`
  (not empty, lowercase letters and `-`).
- 6NF: yes. The table is a key and one attribute, `rejected_at`. (In 0001
  it was no: four attributes besides `id`.)

**Setup (migrations 0003, 0009 and 0015).**

- 1NF to 5NF, ETNF: yes. The keys `guild_id`, `forum_id`, `log_forum_id` and
  `guide_thread_id` hold all dependencies.
- DKNF: yes. `locale` and non-empty checks (`guild_id <> ''`, `forum_id <> ''`,
  `log_forum_id IS NULL OR log_forum_id <> ''`,
  `guide_thread_id IS NULL OR guide_thread_id <> ''`,
  `guide_text_hash IS NULL OR guide_text_hash <> ''`) are domain constraints;
  "at most one row" is a key constraint (`setup_one_row`).
- 6NF: no, accepted: the table has six attributes and one row, and the project
  keeps no history of it.

**Role.**

- 1NF to 5NF, ETNF: yes. Both keys are candidate keys and every
  dependency starts at one of them.
- DKNF: no. The domain of `value` depends on `kind` (the 14 areas of earlier
  versions for `area`, 6 levels for `level`), so the check is a constraint
  across two columns.
- 6NF: yes. A key and one attribute (`role_id`).

**Member filter (`member_filter` and its seven child tables).**

- 1NF, 2NF: yes. Atomic values, single-column key `{user_id}` on
  `member_filter` and composite keys on the child tables.
- 3NF, EKNF, BCNF: yes. Every non-trivial dependency starts at the key.
- 4NF, ETNF, 5NF (PJNF): yes. Only trivial multivalued dependencies; each
  dimension and the muted sources have their own child table, and no join
  dependency exists beyond the keys.
- DKNF: yes. Every constraint is a key constraint, a single-column domain
  CHECK (`user_id <> ''`, `include_no_stack IN (0, 1)`,
  `include_missing_data IN (0, 1)`, `language <> ''`,
  `source_name <> ''`, catalog CHECKs on `area`, `level`, `work_model`,
  `contract_type`, `location`), or a foreign key to `member_filter`.
- 6NF of the child tables: yes. Each is all key.
- 6NF of `member_filter`: no, accepted. Since migration 0013 it has two
  attributes besides the key, `include_no_stack` and `include_missing_data`.

**Pending DM (`pending_dm`).**

- 1NF to 5NF (PJNF), ETNF: yes. One key `{user_id, fingerprint}` determines
  `created_at`, with no other functional, multivalued, or join dependency.
- DKNF: yes. The constraints are the key, the foreign keys to
  `member_filter` and `job`, and the domain types.
- 6NF: yes. The table is a key and one attribute, `created_at`.

### 4.4 Violations: the change or the accepted exception

| Violation              | Change that removes it | Or accepted, because  |
| ---------------------- | ---------------------- | --------------------- |
| lists in `job`         | two child tables (A),  | no exception          |
|                        | done in migration 0002 |                       |
| `salary_kind` (F4)     | a generated column, or | a CHECK makes a wrong |
|                        | a `salary` table (B)   | value impossible      |
| `remote_scope` (F5)    | none needed: A ends    | a CHECK, and a check  |
|                        | the dependency         | in the repository (A) |
| `state` and            | a `post` table (B)     | a CHECK makes a wrong |
| `thread_id`            |                        | pair impossible       |
| gone group (F7, F8)    | a `post` table (B)     | CHECKs on the group   |
| DKNF of `job`          | one table per null     | the CHECKs are the    |
|                        | group (B3)             | constraints           |
| DKNF of `role`         | one table per kind     | one CHECK on the      |
|                        |                        | pair, and a parity    |
|                        |                        | test                  |
| 6NF of `job`, `setup`  | split every attribute  | no history is kept;   |
| and `member_filter`    | into its own table     | 6NF is made for       |
|                        |                        | temporal data         |

What each accepted exception costs, and what keeps it safe:

- **F4 and the pair of `state` and `thread_id`.** F5 and F6 no longer
  hold (3.1). Cost: two writes could disagree (an update anomaly) if the
  CHECK were missing; the code must write the derived column with its
  source. Constraint that keeps it safe: the CHECK on the salary shape
  (kind with the figures), the CHECK on the location shape and the CHECK
  `(state = 'published') = (thread_id is not null)`, all in 0001, rebuilt
  in 0002 and tested by `TestJobTableEnforcesTheShapeOfAJob`. The decision
  of each is B.
- **F7, F8 (the gone group).** Cost: the same, and one more rule:
  `action_state` is set only for a gone job that has a post (F7).
  Constraint: the CHECK of migration 0004 keeps F7; F8 is kept by the code.
- **DKNF of `job` and `role`.** Cost: the constraints are written by hand
  in CHECKs, and each one is a line to keep in step with the catalogs
  (section 5). Constraint: the CHECKs, and the parity test between the Go
  catalogs and the YAML (003 R-002), which this model extends to the
  database in decision C.
- **6NF.** Cost: none that a user sees; the price of satisfying it is one
  table per attribute and a join for every read.

## 5. Where each rule is enforced

"Database" means a constraint of the SQLite schema, which refuses a wrong
write whatever the code does. "Code" means the domain constructors, the
use cases and the adapter, with a test; the database accepts a wrong value.
A rule can be in both: the database is then a second line (a net), and the
code gives the reason code of the spec.

### 5.1 Enforced by the database

Done by migration 0001 or 0002 (the tables as 0002 leaves them):

- Keys and uniqueness: `fingerprint` primary key, `thread_id` unique (003
  R-009), the primary key of each child table (`{fingerprint, language}`,
  `{fingerprint, country}` and `{fingerprint, framework}`) and the primary key
  of `rejection`, `{source_name, source_url, reason}`, which stores a
  repeated rejection once (005 R-010). The keys of `setup` (3.4) and `role`
  (3.5) come from migration 0003.
- `NOT NULL` of every required column of 003 R-001.
- `salary_kind`, `salary_period`, `remote_scope` and `state` are in their
  lists; `state` has `listed` since migration 0013.
- The small catalogs of decision C: `contract_type`, `work_model`, `area`
  and `level` are in their lists, and `remote_region` is `latam`. A test
  ties each list to the Go catalog.
- The salary shape (003 R-003): `none` has no figure; `fixed` has the
  currency, the period and `min = max`; `range` has them and `min < max`.
  A salary figure is above zero (AS-14).
- The location shape (003 R-004, migration 0012): none (`country`,
  `remote_scope` and `remote_region` all null), or a country alone (when
  `work_model` is null, `onsite` or `hybrid`), or `worldwide`, `region`
  with its region, or `countries` with no region (only when `work_model`
  is `remote`).
- `state` against `thread_id` (003 R-009).
- `classic_post` in `(0, 1)`, and 1 only when `thread_id` is set (migration
  0017, 004 R-007).
- The length nets of 5.3 (`title`, `company`, `source_name`, `summary`) and
  the exact bound of the two links, which are ASCII.
- References from the child tables to `job (fingerprint)`, with `ON DELETE
  CASCADE` and `ON UPDATE CASCADE`: a child row with no job is refused, and
  a deleted job takes its child rows. `storage.Open` turns the setting on
  for every connection (decision G), and the migrator runs
  `PRAGMA foreign_key_check` before it sets the version.
- The shape of `reason` (decision E): not empty, lowercase letters and `-`.
- A value of a child row is not empty.
- `job_framework.framework` is in the catalog `('Nest.js')` (migration
  0006, 003 R-005, R-006).
- `setup` (migrations 0003, 0009 and 0015, 004 R-008, R-041, R-042): unique
  non-empty `guild_id` and `forum_id`, `locale` in `('pt-BR', 'en')`, unique
  null or non-empty `log_forum_id` and `guide_thread_id`, null or non-empty
  `guide_text_hash`, and `setup_one_row` enforcing at most one row.
- `log_post` (migration 0014, 004 R-041): one non-empty `thread_id` for each
  non-empty `source_name`, and no thread for two sources.
- `collection_run` (migration 0021, 005 R-035): one `ran_at`, never null, for
  each non-empty `source_name`.
- `notification_day` (migration 0018, 004 R-046): one row for each `day`,
  which has the shape `YYYY-MM-DD`, and no count below 0.
- `pending_dm_match` (migration 0020, 004 R-037): `filter` in the six
  filters, `position` not below 0, null or non-empty `value`, and
  `ON DELETE CASCADE` from `pending_dm`.
- `member_filter`, its seven child tables and `pending_dm` (migrations 0007,
  0011, 0013 and 0019, 004 R-037, R-045): non-empty `user_id`,
  `include_no_stack` and `include_missing_data` in `(0, 1)`, catalog CHECKs
  on `area`, `level`, `work_model`, `contract_type` and `location`,
  non-empty `language` and `source_name`,
  unique `{user_id, fingerprint}` in `pending_dm`, and `ON DELETE CASCADE`
  from `member_filter` and `job`.

Done by migration 0004 (005 R-039, 004 R-040): `action_state` in its list
and set if and only if `gone_at` and `thread_id` are set (F7),
`action_attempts` between 0 and 5, `action_steps` between 0 and 3, and
`missed_runs` at least 0.

### 5.2 Enforced only by the code

- The reason codes and the rejection of an invalid candidate (003 R-001 to
  R-004, 005 R-010).
- The language policy of 003 R-005, the detection of languages (003 R-006)
  and the rule that a remote job is open to Brazil (003 R-004).
- The ISO 3166-1 and ISO 4217 values, the BCP 47 tag of `language` and the
  programming languages: decision C proposes the domain only.
- The exact bounds of `title`, `company`, `source_name` and `summary`, in
  UTF-16 code units after trimming (5.3), and the trimming itself.
- The fingerprint: its normalization and its hash (decision D).
- The rule that `RecordThread` is the only operation that moves a job from
  `pending` to `published`, that a `listed` job stays `listed` (003 R-009),
  and that a gone job is never published again and never stops being gone
  (005 R-039). A trigger could guard the direction of a change; this model
  proposes none, and one connection writes (ADR-006).
- The count of `missed_runs`: reset to zero on a listing, unchanged on a
  failed collection, gone at `GONE_AFTER_MISSED_RUNS` (005 R-039).
- The steps and the retries of the action of a gone job (004 R-040).
- A rule across tables: "the scope `countries` needs at least one country,
  and the other scopes none" (decision A, option R2). The database cannot
  see it: a CHECK sees one row, and no deferred trigger exists in SQLite.
  The repository checks it in the transaction that saves the job and its
  child rows, with a test per scope. Until the repository does, a job with
  the scope `countries` and no `remote_country` row is accepted.
- That a `role` row names a role of the recorded guild (004 R-008, R-037).
- The time: the clock is a port, and no SQL reads it (ADR-006).

### 5.3 The length bounds

The bounds of 003 R-001 count UTF-16 code units. The SQLite function
`length()` counts characters (code points). They differ for a character
outside the Basic Multilingual Plane, such as an emoji: it is one
character and two units. For every text, `length()` is at most the number
of units, so a CHECK that uses the unit bound with `length()` never refuses
a valid value; it can accept a value that has up to twice as many units.

| Column        | Bound | By the database                      | By the code  |
| ------------- | ----- | ------------------------------------ | ------------ |
| `title`       | 150   | a net: `length() <= 150`             | the exact    |
| `company`     | 100   | a net: `length() <= 100`             | rule         |
| `source_name` | 40    | a net: `length() <= 40`              |              |
| `summary`     | 1500  | exists: `length() <= 1500`, a net    |              |
| `source_url`  | 300   | exact, because the text is ASCII     | also, to     |
| `apply_link`  | 400   | exact, because the text is ASCII     | give the     |
|               |       |                                      | reason code  |

The two links are stored in ASCII with every other character
percent-encoded (003 R-001), so one character is one unit and `length()`
is exact for them. An ASCII CHECK is needed to keep that true. The adapter
could also register its own scalar function that counts units; this adds
code to the adapter on every connection and is not proposed.

## 6. Decisions

Each decision lists its options with their cost and a recommendation.
The maintainer approved every recommendation on 2026-12-16, so the
migration issue (the next one) can start. The text of each decision is kept
as it was written, with its options and costs. A change that needs a spec
change is still a proposal until a signed commit of the maintainer; no
spec is edited here.

### 6.1 Decision A: the two lists (approved)

Approved: A2, with R2.

Note, 2026-12-18: migration 0002 did A2. `stack_languages` and
`remote_countries` are gone from `job`, so "today" below describes
migration 0001. R2 is not built: the repository issue implements it.

Today `stack_languages` and `remote_countries` hold comma separated text,
so they break 1NF. A query for "jobs in Go" is a text search, a country or
a language cannot refer to its catalog, and the three-key sort of 006
R-014 needs to know whether any priority language is in the list.

| Option | What it is                              | Cost                      |
| ------ | --------------------------------------- | ------------------------- |
| A1     | keep the comma text                     | breaks 1NF; search by     |
|        |                                         | text; no reference; a     |
|        |                                         | `LIKE '%C%'` finds `C++`  |
|        |                                         | and `C#`; no CHECK of     |
|        |                                         | the items                 |
| A2     | two child tables `stack_language` and   | two tables and a join;    |
|        | `remote_country`                        | the rule of the scope     |
|        |                                         | becomes a rule across     |
|        |                                         | tables                    |
| A3     | a JSON array in the column              | still not atomic for the  |
|        |                                         | relational model; no      |
|        |                                         | reference; needs the JSON |
|        |                                         | functions                 |
| A4     | one child table with both lists         | breaks 4NF; a product of  |
|        |                                         | the two lists, or null    |
|        |                                         | padding                   |

**Recommendation: A2.** Two separate tables, because the two lists are
independent (AS-4) and one table would break 4NF (A4). Each list is a set,
so a key of both columns and no position. A reference to `job` with
`ON DELETE CASCADE` and `ON UPDATE CASCADE` (decision D).

**What it costs.** Today one CHECK on one row says: if the scope is
`countries`, `remote_countries` is not null (0001). With a child table no
CHECK can say "at least one row", because a CHECK sees one row. The rule
"the scope `countries` has one or more countries, and any other scope has
none" has these options:

| Option | What it is                              | Cost                      |
| ------ | --------------------------------------- | ------------------------- |
| R1     | a trigger                               | SQLite has no deferred    |
|        |                                         | trigger: the job row is   |
|        |                                         | inserted before its       |
|        |                                         | countries, so a trigger   |
|        |                                         | on insert sees none. It   |
|        |                                         | can guard only the delete |
|        |                                         | of the last country; it   |
|        |                                         | is code in the schema     |
| R2     | a check in the repository, inside the   | one query in the          |
|        | transaction that saves the job, with a  | transaction; a test per   |
|        | test                                    | scope; another writer     |
|        |                                         | could skip it             |
| R3     | accept: the domain already builds a     | no second line; a bug in  |
|        | scope of countries with one or more     | the adapter could store   |
|        | (003 R-004)                             | a scope with no country   |

**Recommendation: R2.** The adapter is the only writer (ADR-006: only that
package imports the driver), and the check is in the transaction that
writes the job and its rows. The test saves a job of each scope and
expects the repository to refuse a scope of countries with no row and a
`worldwide` scope with a row. R1 is rejected: it cannot see the rows that
are not yet inserted. R3 loses the only line of defense for a rule of 003
R-004.

### 6.2 Decision B: derived columns (approved)

Approved: B1.

Three columns are derived: `salary_kind` from the figures (F4),
`remote_scope` from the other location columns (F5, only before A) and
the link between `state` and `thread_id` (F6). The gone group of
004 R-040 adds another (F7, F8).

| Option | What it is                              | Cost                      |
| ------ | --------------------------------------- | ------------------------- |
| B1     | keep the columns as accepted            | the redundancy stays; the |
|        | exceptions; the CHECKs keep them        | code writes both values;  |
|        | consistent                              | no migration; already     |
|        |                                         | tested in 0001            |
| B2     | a generated column for `salary_kind`    | a rebuild of the table    |
|        | and for `state`                         | (see C); no write of the  |
|        |                                         | derived value; a          |
|        |                                         | generated column cannot   |
|        |                                         | read other tables, so     |
|        |                                         | `remote_scope` cannot be  |
|        |                                         | generated after A         |
| B3     | split into tables: `salary` (a row only | fewer null columns and no |
|        | with a figure), `post` (a row only      | cross-column CHECK, but   |
|        | with a thread id, with the gone         | a join in every search    |
|        | action) and a remote location table     | and in the sort of 006    |
|        |                                         | R-014; more writes in one |
|        |                                         | transaction               |

**Recommendation: B1 for `salary_kind`, `remote_scope` and `state`, and
the same pattern (CHECKs) for the gone group.** The kind is part of the
vocabulary of the specs (003 R-003, 006 R-014 sorts by it), the sort needs
no join, and the CHECKs of 0001 already make a wrong value impossible; a
change to B2 or B3 later is a table rebuild and does not lose data. B3 for
`post` is the one worth a second look when the gone group lands, because
the action columns exist only for a job that has a post: it is the
maintainer's call, and it is the only part of B that I would move if the
group grows (for example with the finished step of AS-1).

### 6.3 Decision C: the closed catalogs (approved)

Approved: C1 for contract type, work model, level, area, region and the
pair `kind` and `value` of `role`; C3 for country, currency and
programming language.

Catalogs: contract type, work model, area, level (all in
`specs/003-job-model/contracts/catalogs.yaml`), the region catalog (the
same file, one value, `latam`), currency (ISO 4217), country (ISO 3166-1
alpha-2) and programming language (the Go catalog, with the policy in
`language-policy.yaml`).

Which can change, and how often, from the specs:

- The four of `catalogs.yaml` are "fixed lists" (003 R-002). A change is a
  change of a protected spec, signed by a maintainer. They have changed
  before the first database: Q1 of 003 (14 areas, 2026-11-30) and Q6 (a
  neutral contract type instead of CLT and PJ). Expect a change a few times
  a year at most. The area list is the likeliest to grow.
- The region list says "at least `latam`" (003 R-004): it grows with the
  spec, not with the data.
- ISO 4217 and ISO 3166-1 change rarely (a few entries a year, on the
  order of the standard) and the lists are long: about 250 countries.
- Programming languages grow when the detection of 003 R-006 grows or the
  policy file gains a language; the list is open at the end.

| Option | What it is                             | Cost                       |
| ------ | -------------------------------------- | -------------------------- |
| C1     | a CHECK `... IN (...)` in the table    | SQLite cannot change a     |
|        |                                        | CHECK in place: a change   |
|        |                                        | of a catalog is a rebuild  |
|        |                                        | of the table (create a new |
|        |                                        | one, copy, drop, rename);  |
|        |                                        | a long list is a long      |
|        |                                        | CHECK                      |
| C2     | a lookup table per catalog, filled by  | a new value is one         |
|        | the migration, with a foreign key from | `INSERT`, with no          |
|        | the column                             | rebuild; but a lookup      |
|        |                                        | table has no attribute of  |
|        |                                        | its own, `role.value`      |
|        |                                        | cannot refer to two        |
|        |                                        | catalogs by one key, and   |
|        |                                        | the table repeats a list   |
|        |                                        | that the Go enum and the   |
|        |                                        | YAML already hold          |
| C3     | the domain code only                   | no net in the database;    |
|        |                                        | the constructors and the   |
|        |                                        | parity test (003 R-002)    |
|        |                                        | are the only line          |

**Recommendation.** C1 for the small catalogs that the specs fix and a
signed commit changes: contract type, work model, level, area and region,
and the pair `kind` and `value` of `role`. A change of one of them is a
change of a spec, which already needs a migration, and the rebuild of a
table of this size is cheap. C3 for country, currency and programming
language: the lists are long or open, the domain constructors are the
validation, and a parity test between the Go catalog and the data keeps
them honest. C2 for none now, because no lookup table has an attribute of
its own today. The condition that would change this: a catalog gets an
attribute (for example a label or the priority rank of a language) or an
area is added more than about twice a year; then C2 for that catalog.

### 6.4 Decision D: the fingerprint and its normalization (approved)

Approved: D1.

The fingerprint is the sha256 of the normalized company, the normalized
title and the canonical URL (003 R-009; `NewFingerprint`). The
normalization lowercases and collapses spaces, and the canonical URL drops
tracking parameters and the end slash. If one of these rules changes, the
stored fingerprints stop matching those the code computes, and a published
job could be published again (005 R-013 and 003 R-009 promise no double
post after a restart).

Two facts help. All three inputs of the fingerprint are stored columns:
`company`, `title` and `source_url` (AS-3). So the new value can be
recomputed from the table; no input is lost, provided the columns keep the
original text and never the normalized text. And `domain` has a golden test
with a fixed hash (`internal/domain/fingerprint_test.go`): a change of the
normalization fails that test.

| Option | What it is                              | Cost                      |
| ------ | --------------------------------------- | ------------------------- |
| D1     | the golden test, and a re-fingerprint   | the migrator applies only |
|        | step in the same pull request that      | `.sql` files, and SQL     |
|        | changes the normalization               | cannot run the Go         |
|        |                                         | normalization: it needs a |
|        |                                         | step in Go and so a new   |
|        |                                         | rule in the migrator      |
| D2     | a version of the fingerprint stored     | a column or a one-row     |
|        | (a column, or one row), checked at      | table; a start that       |
|        | start; the bot refuses to run on a      | fails is better than a    |
|        | mismatch                                | double post, but it does  |
|        |                                         | not repair the data       |
| D3     | a surrogate integer key for `job`; the  | one more column and a     |
|        | fingerprint becomes a unique column     | join key; a rewrite of    |
|        | that can be rewritten without touching  | the fingerprint is then   |
|        | the child tables                        | one `UPDATE`              |

**Recommendation: D1, with `ON UPDATE CASCADE` on the child references
(decision A), and D2 only if the maintainer wants a guard at start.** D1
costs nothing until a change happens, and then the change carries its own
repair. A re-fingerprint can make two rows equal: the step keeps the row
that has a thread id and reports the others, since the key refuses a
duplicate. This needs a new rule for the migrator (a step in Go), a change
for a later issue and a decision in ADR-006; this document does not make
it. D3 is not needed while `ON UPDATE CASCADE` is available.

### 6.5 Decision E: the reason of a rejection and its retention (approved)

Approved: E2 for the reason and R2 for the retention. The change of 005
R-010 that R2 needs waits for a signed commit of the maintainer.

Note, 2026-12-18: the change of 005 R-010 is in a signed commit, and
migration 0002 did E2 and R2. `rejection` has the key `{source_name,
source_url, reason}` and no `id`, the old repeats are merged with the
newest time, and `reason` is checked for its shape. The text below
describes migration 0001.

The column `reason` is free text with only `reason <> ''` (0001), while 003
R-001 to R-004 and 005 R-010 call it a reason code, and #202 asks for typed
codes. The table also grows with no limit: a source is collected every
hour (005 R-035), a rejected posting stays in the source listing and is
rejected again on every run, and each time a new row is added with a new
`id`.

As an illustration only: a source that lists 100 postings that stay
rejected adds 2400 rows a day, about 876 thousand rows a year; at roughly
150 bytes a row that is on the order of 130 MB a year for one source,
against a volume whose size ADR-017 does not state. The figures are an
estimate, not a measurement.

For the reason:

| Option | What it is                             | Cost                       |
| ------ | -------------------------------------- | -------------------------- |
| E1     | keep text with `<> ''`                 | a typo is a new code       |
| E2     | a CHECK on the shape of a code         | no list to keep; accepts   |
|        | (lowercase letters and `-`) and a      | a code that no spec names, |
|        | parity test against the Go list of     | which the test catches     |
|        | reasons                                |                            |
| E3     | a CHECK `IN (...)` of every code, or a | a rebuild for each new     |
|        | lookup table                           | code (003 has a            |
|        |                                        | `<field>-too-long` per     |
|        |                                        | field)                     |

**Recommendation for the reason: E2.** The Go list of reasons already has
a test that counts them (`internal/domain/reasons_test.go`). The domain is
the typed form; the database keeps a net on the shape.

For the retention:

| Option | What it is                             | Cost                       |
| ------ | -------------------------------------- | -------------------------- |
| R1     | keep every row                         | unbounded growth           |
| R2     | one row per `{source_name, source_url, | a spec change: a repeat of |
|        | reason}`; a repeat updates             | a rejection is no longer   |
|        | `rejected_at`                          | a new row; the history of  |
|        |                                        | each time is lost          |
| R3     | delete the rows older than a number    | a spec change and a        |
|        | of days                                | setting; one more job; a   |
|        |                                        | clock port in the cleanup  |

**Recommendation for the retention: R2**, and R3 only if R2 is not enough.
R2 bounds the table by the number of distinct postings and reasons, keeps
"every rejection is stored with its reason code" true for the last time, and
makes `{source_name, source_url, reason}` the natural key, so `id` can go
(AS-6). It **needs a spec change**: a maintainer approves, in 005, a
sentence that says a rejection already stored for the same source, link and
reason is updated and not repeated. R3 needs the same approval plus a
retention period that no spec gives.

### 6.6 Decision F: a source table or a company table (approved)

Approved: neither table.

- **`source`.** What a source has of its own is declared in code, through
  the `JobSource` port: the interval (005 R-035), the way and the action of
  gone (005 R-039). No setting changes them. The one value of the scheduler
  kept across restarts is the moment of the last run (005 R-035), which
  `collection_run` holds by source name (2.16). So a `source` table would
  add one attribute, the name, which the other tables already hold. Not
  needed now. The condition that makes it necessary: more stored attributes
  per source that change at run time, such as an enabled flag set by a
  command or a conditional-request validator that a spec asks to persist.
- **`company`.** No spec gives a company an attribute: the company is one
  text of the job (003 R-001) and the fingerprint normalizes it. Not
  needed. The condition: a rule about a company as an entity, such as a
  block list, a merge of two spellings by a maintainer, or a count per
  company.

**Recommendation: neither table now**; both would be a table with no
attribute of its own.

### 6.7 Decision G: foreign keys in SQLite (approved)

Approved: the setting in the data source name.

SQLite does not enforce a foreign key unless `PRAGMA foreign_keys` is on,
and the setting is per connection. Executing it once after opening is not
enough: `database/sql` may close a connection and open another, for example
after a driver error, and the new connection starts with the pragma off.
Two more facts: the pragma does nothing inside a transaction, and the
migrator runs each migration in a transaction (ADR-006).

**How the adapter turns them on.** The driver `modernc.org/sqlite` v1.64.0
runs the setting on every new connection when the data source name carries
it. `internal/adapters/storage/storage.go` has `Open(ctx, dsn)`; the
adapter adds `_pragma=foreign_keys(1)` to the name before `sql.Open`, so
that every connection of the pool has it, including the one that replaces
a lost one. This is the form of the example in the driver's own
documentation (`driver.go`, v1.64.0); the maintainer chose it, and the
document names no shorthand key.
Pool size is already 1 (`SetMaxOpenConns(1)`). The migration issue adds
these tests:

1. `PRAGMA foreign_keys` returns 1 on a new database.
2. A child row with no job is refused.
3. The same holds after the connection is closed and the pool opens
   another one.

A migration that rebuilds a table (decision C) needs the pragma off while
it runs, and that cannot be set inside a transaction. The migrator then
turns it off on the pinned connection before it starts the transaction and
runs `PRAGMA foreign_key_check` before it turns it on again. This is the
procedure that SQLite documents for a rebuild; a follow-up to the
migrator, not part of this document.

Note, 2026-12-18: `storage.Open` adds `_pragma=foreign_keys(1)` to the data
source name, and the migrator runs `PRAGMA foreign_key_check` in the
transaction of each migration. Migration 0002 needed no pragma change: it
renames the old tables, builds the new ones and drops the old ones while no
foreign key refers to them, so the rebuild stays in one transaction.

## 7. Rule for the future

Every change to a migration updates this document in the same pull
request. This is the text for a maintainer to add to
`CONTRIBUTING.md`; this pull request does not edit that protected file.

```text
A pull request that adds or changes a migration under
internal/adapters/storage/migrations/ also updates docs/DATA-MODEL.md in
the same pull request: the attributes, the keys, the functional
dependencies with their rules, the normal forms and the list of rules that
the database enforces, for every table that the migration touches. A
change to a migration with no change to the document does not merge.
```

A reviewer can check it by one question: does the diff of the migration
have a matching diff in the document. A test could check that the document
names every table and column of the schema; this is a proposal, not part
of this issue.

## 8. Assumptions and gaps

Each one is a dependency or a column that no spec states. The maintainer
answered AS-1, AS-2, AS-10, AS-11 and AS-14 on 2026-12-16; each answer is
written in its row. The others are still assumptions: a maintainer
confirms them, or asks for a spec change before the migration issue.

| Id    | What is assumed or missing                                     |
| ----- | -------------------------------------------------------------- |
| AS-1  | 004 R-040 says a finished step is not repeated, but no column  |
|       | records the step. ANSWERED: a column holds the number of       |
|       | finished steps, 0 to 3 (`action_steps`).                       |
| AS-2  | 004 R-040 says "the number of attempts" and "failed 5 times in |
|       | all (the first try included)". ANSWERED: `action_attempts`     |
|       | counts failed attempts.                                        |
| AS-3  | `{company, title, source_url}` is a candidate key in every     |
|       | legal state, because the fingerprint is computed from them.    |
| AS-4  | The stack languages and the countries of a remote scope are    |
|       | independent: no rule ties a language to a country.             |
| AS-5  | A list holds no repeat (003 R-004 does not say it for the      |
|       | countries); a value of `role` has at most one role.            |
| AS-6  | With the deduplication of decision E, `{source_name,           |
|       | source_url, reason}` is a key. 005 R-010 does not say it.      |
| AS-7  | The filter `country` of 006 R-014 means the `country` of an    |
|       | onsite or hybrid job. Whether it also matches a remote job     |
|       | whose scope lists that country is not stated. ANSWERED:        |
|       | matches onsite/hybrid `country`, remote `worldwide`, a         |
|       | `remote_region` whose `region_countries` contains it, or       |
|       | `remote_country` containing it.                                |
| AS-8  | The "minimum salary" filter of 006 R-014 compares which figure |
|       | (`salary_min`?) and in which period and currency is not        |
|       | stated; a salary per hour and one per month are not            |
|       | comparable without a rule. ANSWERED: compares `salary_max` (in |
|       | minor units) for the requested `currency` and `salary_period`  |
|       | (both required, no conversion); `none` never matches.          |
| AS-9  | The "keyword" of 006 R-014 searches title, company and summary |
|       | (not stated). ANSWERED: searches `title`, `company` and        |
|       | `summary`, ignoring case and accents.                          |
| AS-10 | "Newest first" in 006 R-014 means `published_at`, the date of  |
|       | 003 R-001 from the source, and not the time the bot first saw  |
|       | the job. ANSWERED: it uses `published_at`; no `created_at`.    |
| AS-11 | `work_model` `remote` means the location is a scope, and       |
|       | `onsite` or `hybrid` means a country (003 R-004). 0001 has no  |
|       | CHECK between them. ANSWERED: the migration adds a CHECK.      |
| AS-12 | A job that is gone while `pending` has no post, so no action.  |
|       | Its `action_state` is null: it is set if and only if `gone_at` |
|       | and `thread_id` are set (F7). 005 R-039 says "no action on any |
|       | post" and does not name the state; this follows from F7.       |
| AS-13 | `missed_runs` stays as it is when a job becomes gone (not      |
|       | stated).                                                       |
| AS-14 | 003 R-003 says integer minor units and does not forbid zero or |
|       | a negative. ANSWERED: a salary figure is a positive integer.   |

Note, 2026-12-18: AS-6 is no longer an assumption: 005 R-010 says that a
rejection with the same source name, source link and reason is updated, and
migration 0002 makes the three columns the key. The answers to AS-11 and
AS-14 are built in migration 0002 as CHECKs.

Note, 2026-12-20: the maintainer answered AS-7, AS-8 and AS-9 for 006 R-014
and added `region_countries` to `catalogs.yaml` for `latam`. Migration
0005 adds the partial search indexes on `job` without changing tables,
columns, keys or constraints.

Note, 2026-12-21: migration 0006 adds `job_framework` (same 6NF child-table
pattern as `stack_language`) so pending jobs keep their detected frameworks
across restarts.

Note, 2026-12-22: migration 0008 adds `log_channel_id` (nullable, unique,
non-empty when set) to `setup` so an already configured server keeps its
existing setup row without a log channel until `/vacant setup` runs again.

Note, 2026-12-22: migration 0009 adds `guide_thread_id` (nullable, unique,
non-empty when set) and `guide_text_hash` (nullable, non-empty when set) to
`setup` so an existing server keeps its setup row and gets the pinned guide
post at the first start.

Note, 2026-12-22: migration 0011 adds `member_filter_location` (same 6NF
child-table pattern as the other five filter dimensions, CHECK
`location IN ('brazil', 'international')`, FK to `member_filter` with
`ON DELETE CASCADE` and `ON UPDATE CASCADE`), preserving all existing
stored member filters and pending DM deliveries with `locations` empty.

Note, 2026-12-24: migration 0012 makes `contract_type`, `work_model` and
`level` nullable in `job` and relaxes the location CHECKs so a job without
location or work model is stored with nulls (`work_model = 'remote'` still
forbids a `country`, and `remote_scope` requires `work_model = 'remote'`).
It rebuilds `job` and its direct child tables (`stack_language`,
`remote_country`, `job_framework`, `pending_dm`) in one transaction under
`foreign_keys(1)`, keeping every stored job, child row, filter and index
intact without changing keys, dependencies or normal forms.

Note, 2026-12-24: migration 0013 adds `include_missing_data` to
`member_filter` and the state `listed` to `job` (004 R-045). It rebuilds
`job` and its direct child tables and widens the partial search indexes. No
key changes; F6 no longer holds, and `member_filter` leaves 6NF.

Note, 2026-12-24: migration 0014 adds `log_post`, and migration 0015 adds
`log_forum_id` (nullable, unique, non-empty when set) to `setup` and drops
`log_channel_id`. A configured server keeps its setup row with no log forum
until `/vacant setup` runs again. The old text channel stays in Discord.

Note, 2026-12-24: migration 0016 adds `data`, `ai` and `dba` to the area
CHECKs of `job` and `member_filter_area` (003 R-002). It rebuilds both
tables and the direct child tables of `job`, keeping every row and index
without changing keys, dependencies or normal forms. The `role` table keeps
its CHECK, because no new role is recorded.

Note, 2026-12-24: migration 0017 raises the length net of `summary` from 300
to 1500 (003 R-001) and adds `classic_post` to `job` (004 R-007). A post is
edited in the form it was created in, and the bot cannot ask Discord for that
form, because Read Message History is optional. So the migration sets
`classic_post` to 1 for every job that already has a thread, and every later
post keeps the default 0. It rebuilds `job` and its direct child tables like
migration 0012, keeping every row and index without changing keys or normal
forms.

Note, 2026-12-24: migration 0018 adds `notification_day` (004 R-046) and
touches no other table, so every stored job and filter stays as it is. The
counts start at zero on the day the migration runs.

Note, 2026-12-24: migration 0020 adds `pending_dm_match` (004 R-037) and
touches no other table. A delivery queued before it has no matched filter and
is still sent.

Note, 2026-12-25: migration 0021 adds `collection_run` (005 R-035) and
touches no other table. No source has a record on the day the migration
runs.
