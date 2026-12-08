# ADR-005: Forum tags and post limits

Status: proposed
Date: 2026-12-07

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

The worst case of the template, with its labels, therefore cannot be
proven to fit in 2000 characters: at least the company, the source URL and
the apply link have no bound, and the labels are not written yet (R-018).
The bounded fields alone use far less than 2000 characters, so the room is
decided by the unbounded ones.

### Failure

"The renderer fails" means this: the renderer returns a typed error, the
job is not posted, and the use case records a rejection with a reason
code. As a proposal only, the code is `post-too-long`. The `RejectionReason`
type is built later (M1-07); this ADR writes no code.

### Golden tests

R-007 asks a golden test for title length and body length. The tests use
jobs with the longest allowed values and must show a title of at most 100
and a body of at most 2000 characters, with and without truncation.

## Consequences

- Easier: the limits are written once, with sources, and the renderer has
  fixed rules.
- Harder: the summary is the only part that shrinks, so very long stacks
  and company names reduce its room. The golden tests cover this.
- Gap: the company, the source URL and the apply link have no length bound
  in the specs, so a very long value can make a post fail with
  `post-too-long`. A spec change is needed: R-001 of
  `specs/003-job-model/spec.md` or R-007 of
  `specs/004-publish-jobs/spec.md` must state a maximum length for these
  fields. This ADR does not edit a spec; a maintainer decides.
- Watch: Discord can change a limit. Re-read the sources when the library
  or the API version changes. The unit of "characters" is not defined by the
  documentation; the UTF-16 count is the conservative choice.
- The maintainer sets the status to `accepted` in the pull request.

## Sources

Read on 2026-12-07.

The old `discord.com/developers/docs/...` addresses redirect (301) to
`docs.discord.com/developers/...`. The links below are the final addresses,
and each anchor was checked on the fetched page on 2026-12-07.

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
