# ADR-005: Forum tags and post limits

Status: accepted
Date: 2026-12-07

Note, 2026-12-09: the Job does not bound the stack. The stack holds
distinct values of the programming language catalog, so the budget uses
the whole catalog and not 12 items. The catalog has 15 languages and the
longest name has 10 units (`TypeScript`, `JavaScript`). The worst case of
the stack is the sum of every name plus 2 units each: 67 + 30 = 97 units,
instead of 168. The total is 448 + 97 + 1140 = 1685, at most 2000. The
decision is as below.

Note, 2026-12-13: the job model now covers jobs outside Brazil, and the
publication spec changes four numbers of this decision. The limits of
Discord and the rest of the decision stand.

- Tags: the contract types are `employee`, `contractor` and `internship`,
  so the forum uses 14 + 3 + 3 = 20 tags, the channel maximum, and no slot
  is free. Per post a job still has one area, one work model and one
  contract type, so at most 3 tags are applied, at most 4 (R-008) and at
  most 5. A 21st tag needs a new ADR. Tags named `CLT` and `PJ` are extra
  tags, and the sync fails and names them until a maintainer removes them
  (R-008).
- Title: the template is
  `[<language>][<scope>] [<level>] <area> · <languages> — <company>`. The
  prefix is a language of at most 3 letters in brackets (5 units), a scope
  of at most 12 units in brackets (14) and a space (1): 20 units. The
  scope is a country code, the word `Worldwide` of the bundle, a region
  name, or at most three country codes joined by `/` plus `+<n>`, and ISO
  3166-1 has 249 codes, so `<n>` has at most 3 digits and `AA/BB/CC+246` has
  12. The level, the area and the prefix are never cut. The proof becomes
  40 + 20 = 60, at most 100, and with display names of 20 units
  53 + 20 = 73, at most 100.
- Body: the country and language line holds `<scope> / <language>`, at
  most 12 + 3 + 3 = 18 units instead of the 8 budgeted, 10 more. A role
  mention line holds at most two mentions of the form `<@&id>` (24 units
  each with an id of 20 digits), a space and a line break: 50 more. The
  salary line of a job with no salary holds a label of at most 20 units,
  below the 60 budgeted. The total 1685 becomes 1685 + 60 = 1745, at most
  2000.
- Mentions: the message no longer sets `allowed_mentions` to none. It lists
  exactly the notification roles of the post (R-037) and nothing else, so
  source text still cannot ping anyone.

Note, 2026-12-13 (second): a job that is gone changes its post, and the
publication spec adds a title marker and a body notice. The limits of
Discord and the decision stand.

- Title: the marker of the bundle and a space come before the title. The
  marker has at most 12 units, so 13 units are reserved and the template
  gets 87. The proof of the first note, 60 and 73, is at most 87, so the
  marker, the prefix, the level and the area are never cut. When the title
  is too long, the end is cut by the same order: first the company, then
  the languages.
- Body: the notice is one line of at most 100 units plus a line break, 101
  more. The total 1745 becomes 1745 + 101 = 1846, at most 2000, so the
  truncation rules do not change. The apply link is never cut.
- Mentions: every edit sets `allowed_mentions` to none, even when
  notification roles are configured.
- Permission: closing, locking, deleting and editing a locked post need
  the `MANAGE_THREADS` permission. The Discord documentation says that
  setting a post to archived or locked requires it, that deleting a thread
  requires it, and that only holders of it can unarchive a locked thread.

Note, 2026-12-19: the renderer builds the mention line. A role id is a
snowflake of at most 19 digits, so a mention `<@&id>` has at most 22 units
and the line holds 22 + 1 + 22 + 1 = 46 units, within the 50 budgeted. The
total stays 1846, at most 2000. The renderer counts the line in the body
before it cuts the summary or the stack, so the line is never cut, and a
test renders the largest job with two mentions. The message sets
`allowed_mentions` with no parse kind, no user and exactly the role ids of
the post.

Note, 2026-12-19 (second): the bot now speaks `en` until `/vacant setup`
records another locale (R-018 of `specs/004-publish-jobs/spec.md`), instead
of defaulting to `pt-BR`. The UTF-16 count and the rest of this decision
stand.

Note, 2026-12-24: the first message of a post is now a Components V2 message
(R-007 of `specs/004-publish-jobs/spec.md`), so its body is the text of the
components and not `content`, with a limit of 4000 instead of 2000. The
message of a forum post accepts the flag `IS_COMPONENTS_V2` together with
`SUPPRESS_EMBEDS`
([Discord, Forum and Media Thread Message Params](https://docs.discord.com/developers/resources/channel#start-thread-in-forum-or-media-channel-forum-and-media-thread-message-params-object)),
so the post still shows no link preview. The short summary is at most 1500
units instead of 300. A test renders the largest job, every field at its
bound, and the body fits with nothing cut. A post created before this change
stays a classic message, and closing it keeps the limit of 2000, because the
flag cannot be removed from a message once it is set.

## Question

What are the exact Discord limits for forum channels and posts, does the
19-tag design of R-008 fit, and which title and body rules must the
renderer follow (R-007 and R-008 of `specs/004-publish-jobs/spec.md`)?

## Options

The limits come from the official Discord API documentation, read on
2026-12-07 from the `main` branch of the `discord/discord-api-docs`
repository (the source of the developer site). The last commit that touched
`channel.mdx` is dated 2026-11-17. No blog post is used.

### Limits

- Tags per forum channel (`available_tags`): 20 [S1].
- Tags per post (`applied_tags`): 5 [S1].
- Tag name: 0-20 characters [S3].
- Tag emoji: at most one of `emoji_id` and `emoji_name` [S3].
- Post title (`name`): 1-100 characters [S2].
- First message `content`: up to 2000 characters [S2].
- First message `embeds`: up to 10 `rich` embeds, 6000 characters in
  total [S2].
- Embed title: 256 characters [S4].
- Embed description: 4096 characters [S4].
- Embed fields: up to 25; name 256, value 1024 characters [S4].
- Embed footer text: 2048 characters [S4].
- Embed author name: 256 characters [S4].
- Embed total: 6000 characters over title, description, field names and
  values, footer and author of all embeds [S4].
- Request size when sending a message: 25 MiB [S2].

Notes on the sources:

- [S2] says a message needs at least one of `content`, `embeds`,
  `sticker_ids`, `components` or `files`.
- [S4] says leading and trailing whitespace is trimmed before the count.
- With the `IS_COMPONENTS_V2` flag a message can carry only `components`:
  `content` and `embeds` fail with a 400 error [S5]. Vacant does not use it.
- The documentation says "characters" and does not define the unit.
  Titles carry `·` and `—` and the bot speaks pt-BR, so a byte count would
  be wrong. The renderer counts UTF-16 code units, which is never lower
  than the count of Unicode code points, so a limit holds under either
  reading.

### Option A: tags carry the level too

The level would add 6 tags (intern, trainee, junior, mid, senior,
specialist): 14 + 3 + 2 + 6 = 25 tags. This is above 20. Rejected, as R-008
already states: the level lives in the title.

### Option B: 14 areas, 3 work models, 2 contract types (R-008)

19 tags, one below the channel limit, so one slot stays free. Accepted.

### Option C: carry the body in embeds

Embeds allow 4096 characters in the description but add a layer of
structure, and the labels must stay in the locale bundle. Plain `content`
is enough for the template of R-007 and is simpler to test. Rejected for
now; the 2000-character rule below is the cost.

## Decision

Use option B and put the whole post in the first message `content`.

### Final tag list (19)

Names are the catalog values of
`specs/003-job-model/contracts/catalogs.yaml`, and the longest is 17
characters, below the limit of 20. The display form comes from the locale
bundle (R-018) and must also stay at 20 characters or fewer. The locale
bundle parity test (R-018) must also assert that every tag display name is
at most 20 UTF-16 code units, because a pt-BR name can be longer than the
catalog value.

- Areas (14): `backend`, `frontend`, `fullstack`, `gamedev`, `mobile`,
  `devops`, `cloud`, `infra-sre`, `security`, `qa`, `low-level`,
  `crypto-web3`, `architect`, `software-engineer`.
- Work models (3): `remote`, `hybrid`, `onsite`.
- Contract types (2): `CLT`, `PJ`.

### Proof that the design fits

- Per channel: 14 + 3 + 2 = 19, and 19 is at most 20 [S1]. One slot is
  free.
- Per post: a job has one area, one work model and one contract type, so
  at most 3 tags are applied. 3 is at most 4 (the cap of R-008) and at most
  5 [S1].
- Setup creates a missing tag by name and never deletes a tag that has
  posts, so running it twice leaves exactly 19 tags.
- If a later spec adds a tag, 1 slot remains. A 21st tag needs a new ADR.

### Title rules (R-007)

- Template: `[<level>] <area> · <languages> — <company>`.
- Maximum 100 characters, counted as described above, after trimming.
- When the title is too long, truncate in this order and stop as soon as it
  fits: first the company, then the languages. The level and the area are
  never cut.
- A truncated part ends with `…`, which counts as one character. A part is
  never cut to fewer than one character plus `…`.
- The title is never empty, so the minimum of 1 is met.
- Proof that the level and the area never need cutting. No bundle with
  display names exists yet, so the catalog values of R-002 are used. The
  longest level is `specialist` (10), the longest area is
  `software-engineer` (17), and the fixed characters of the template are
  `[`, `]` and a space (3), ` · ` (3) and ` — ` (3), 9 in all. The two
  other parts at their minimum are one character plus `…`, twice (4).
  10 + 17 + 9 + 4 = 40, which is at most 100, so 60 characters remain.
  Display names of at most 20 code units would still fit (20 + 20 + 9 + 4
  = 53).

### Body rules (R-007)

- The body is `content`, at most 2000 characters after trimming. No embeds,
  no components.
- Fields keep the order of R-007. Labels come from the locale bundle.
- When the body is too long, cut only the short summary, the last field,
  and end it with `…`. If it is still too long without the summary, cut the
  stack list, keeping whole items. If the body still exceeds 2000
  characters, the renderer fails (see "Failure" below).
- The apply link is never truncated: a cut link is a broken link.
- Mentions are not parsed: the message sets `allowed_mentions` to none, so
  source text cannot ping anyone.

### Which fields have a length bound

Read from R-001 to R-006 of `specs/003-job-model/spec.md` and R-007 and
R-008 of `specs/004-publish-jobs/spec.md`:

- Bounded by a catalog or a format: contract type (at most 3), work model
  (at most 6), level (at most 10), area (at most 17), country (ISO 3166-1
  alpha-2, 2), posting language (BCP 47 primary tag, a few letters),
  currency (ISO 4217, 3), period (`hour`, `month` or `year`) and the
  published date. Salary amounts are integers in minor units, so their
  width is bounded by the integer type.
- Not bounded by any spec: the company, the job title, the source name,
  the source URL, the apply link and the short summary. R-001 and R-007
  state no maximum length for them.
- The stack: each language comes from a catalog, but the spec states
  neither the size of the catalog nor a maximum number of items per job.

With the specs as they are, the worst case of the template cannot be
proven to fit in 2000 characters. The section "Field bounds" proposes the
maximum lengths that close this gap.

### Field bounds

This section is a proposal for the specs. It does not edit them. The unit
is the UTF-16 code unit, as above. Links count in their stored form, which
must be ASCII (non-ASCII characters percent-encoded), so one character is
one unit.

#### Assumed labels

The locale bundle does not exist yet (R-018), so the budget assumes the
longest label foreseeable for each field:

- Every field of R-007 is one line: a label of at most 20 units, a colon
  and a space (2 units), the value and a line break (1 unit). That is 23
  fixed units per field, for 11 fields (company, level, area, contract, work model,
  salary, country and language, stack, source and date, apply link,
  summary): 11 x 23 = 253.
- The `language-warning` line (R-005) is at most 80 units plus a line
  break: 81.
- Fixed part: 253 + 81 = 334.

The bundle parity test (R-018) must also assert these label lengths: at
most 20 units per label and at most 80 for the warning line.

#### Bounded fields at their maximum

- Level 10 (`specialist`), area 17 (`software-engineer`), contract type 3,
  work model 6: 36.
- Salary: currency 3, a space, two amounts of the widest integer (19 digits
  each, 38), the range separator (3), the period word (5) and its separator
  (3) make 53. Thousands separators and decimals are not counted by the
  integer width, so the budget takes 60.
- Country 2 plus posting language of at most 3 letters, with separators:
  8. Published date `YYYY-MM-DD`: 10.
- Stack at its maximum: 12 items, each with a name of at most 12 units
  and a comma plus a space (14): 168. The longest known name is `JavaScript` or
  `TypeScript` (10); 12 leaves room for catalog growth.
- Sum: 36 + 60 + 8 + 10 + 168 = 282.

Fixed part and bounded fields: 334 + 282 = 616. The room left for the
unbounded fields is 2000 - 616 = 1384.

#### Proposed maximum per field

- Company: 100. It is also the longest part of the title that can be
  cut (see the title rules), so 100 matches the Discord title limit.
- Source name: 40. It is a short name such as a board or a repository.
  The specs do not bound it either, so this ADR adds it to the list.
- Source URL: 300. It is the page of the listing, usually short.
- Apply link: 400. It is never cut, so it gets the largest share of the
  links; many job links carry an id or a slug and some a long token.
- Short summary: 300 at most. Its minimum after truncation is 100.
- Job title: 150. It is stored and used in the fingerprint (R-009) but
  the post does not show it, so it costs nothing in the 2000. The bound
  only keeps the record sane.

Sum of the five fields shown in the post: 100 + 40 + 300 + 400 + 300 =
1140. Check: 616 + 1140 = 1756, which is at most 2000, with a reserve of
244. The reserve covers longer labels, markup such as bold around labels
(about 4 units per field, 44 in all) and growth of the catalogs. The
summary can also shrink to its minimum of 100, which frees 200 more, so
the truncation rule has room to work before anything else is cut.

#### The apply link and tracking parameters

R-009 of `specs/003-job-model/spec.md` hashes the canonical URL. In the
repository, `internal/domain/fingerprint.go` strips tracking parameters
(the `utm_` family and click or campaign ids) for the fingerprint. The
spec does not say whether the stored link keeps them. The bound applies to
the link as posted. If the stored link keeps tracking parameters and the
post shows the stored link, the bound applies to the stored link, tracking
parameters included; if the renderer posts the canonical link, the bound
applies to that. The proposal is to store and post the link without
tracking parameters, so the two are the same and the post stays short. A
spec change must state which.

The URL bounds are provisional. The only URLs in the repository are
synthetic test values on `jobs.example`; the longest is 53 units
(`https://jobs.example/jobs/1?utm_source=x&utm_medium=y`), far below 300
and 400. Real links from the sources of `specs/005-collect-jobs/spec.md`
would confirm them: the 99th percentile and the maximum of the apply link
and source URL lengths over the fixtures of each adapter.

#### Effect on `post-too-long`

Once the spec carries these bounds and the `Job` enforces them (a job over
a bound is rejected with a reason naming the field, as R-001 asks for a
missing field), `post-too-long` is unreachable for any valid `Job`. It
stays only as a defensive error.

### Failure

"The renderer fails" means this: the renderer returns a typed error, the
job is not posted, and the use case records a rejection with a reason
code. As a proposal only, the code is `post-too-long`. The `RejectionReason`
type is built later (M1-07); this ADR writes no code. With the bounds
above this error is defensive only.

### Golden tests

R-007 asks a golden test for title length and body length. The tests use
jobs with the longest allowed values and must show a title of at most 100
and a body of at most 2000 characters, with and without truncation.

## Consequences

- Easier: the limits are written once, with sources, and the renderer has
  fixed rules.
- Harder: the summary is the only part that shrinks, so very long stacks
  and company names reduce its room. The golden tests cover this.
- The bounds of "Field bounds" need a spec change (R-001 of
  `specs/003-job-model/spec.md`) and a `Job` change that enforces them,
  tracked by the backlog issue M1-19. This ADR edits no spec.
- Watch: Discord can change a limit. Re-read the sources when the library
  or the API version changes. The unit of "characters" is not defined by the
  documentation; the UTF-16 count is the conservative choice.

## Sources

Read on 2026-12-07.

The old `discord.com/developers/docs/...` addresses redirect to
`docs.discord.com/developers/...`. `curl -sI` on 2026-12-07 shows
`HTTP/2 301` with a `location` header that points to
`https://docs.discord.com/developers/resources/channel`. The links below
are the final addresses, and each anchor was checked on the fetched page on 2026-12-07.

- [S1]: <https://docs.discord.com/developers/resources/channel#modify-channel>
  (`available_tags` limited to 20; `applied_tags` limited to 5, in the
  thread parameters).
- [S2]: <https://docs.discord.com/developers/resources/channel#start-thread-in-forum-or-media-channel>
  (name 1-100, `content` 2000, `embeds` 10 and 6000, 25 MiB).
- [S3]: <https://docs.discord.com/developers/resources/channel#forum-tag-object>
  (tag name 0-20 characters, emoji fields).
- [S4]: <https://docs.discord.com/developers/resources/message#embed-object-embed-limits>
  (embed limits).
- [S5]: <https://docs.discord.com/developers/resources/message#create-message>
  (`IS_COMPONENTS_V2` allows only `components`).
