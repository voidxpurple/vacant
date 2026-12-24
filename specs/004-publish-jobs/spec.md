# 004: Publish jobs to the Discord forum

> Status: v0 (approved by the maintainers) | Date: 2026-11-30
> Protected file: changes only in a commit signed by a maintainer.
> Paths that start with `contracts/` are relative to this folder.

## 1. Why

Every accepted job reaches the community as one forum post with the same
template and a small, stable set of tags. Milestone: M2.

## 2. Requirements

### R-007 — Post template

- **Requirement:** Every post follows one template. The title is
  `[<language> · <scope>] <level> · <area> · <languages> | <company>` and
  is at most 100 UTF-16 code units. A part that the job does not have is
  omitted with its separator: with no stack, `<languages>` and its preceding
  ` · `; with no level, `<level>` and its following ` · `; with no location,
  `<scope>` and its preceding ` · `, so the prefix is `[<language>]`. Level
  and area use their bundle display names (R-018), not the catalog values.
  The first message of the post is a Components V2 message, with the flag
  `IS_COMPONENTS_V2` and its text in Text Display components, with no
  `content` and no `embeds`
  ([Discord, Components Reference](https://docs.discord.com/developers/components/reference);
  [Discord, Forum Thread Message Params](https://docs.discord.com/developers/resources/channel#start-thread-in-forum-or-media-channel-forum-and-media-thread-message-params-object)).
  The body, the text of those components, is at most 4000 UTF-16 code units
  in all, in at most 40 components. The body has five blocks separated by a
  blank line:
  1. Role (the job title) and company.
  2. Level, area, contract, work model and salary.
  3. Location, posting language, stack and publication date. An onsite or
     hybrid job whose country is not `BR` shows the warning line from the
     bundle key `post.warning.abroad` right after the location line,
     whether or not the posting mentions a visa; a remote job never gets
     it. A job with a `language-warning` (R-005) shows the warning line
     from the bundle right after the stack field.
  4. Short summary.
  5. Links: an apply link and a source link.
  The field labels and the catalog values (level, area, contract, work
  model, salary period, location and posting language) come from the
  locale bundle of the bot (R-018); the job title, company, stack,
  summary and URLs come from the job. The length of each field is bounded
  by R-001 of `specs/003-job-model/spec.md`.
- **Fields not informed:** the level, contract, work model and location lines
  of a job that does not have the field show the text of the bundle key
  `post.unknown` (`Not informed` in `en`). Every line stays, so the block
  layout never changes.
- **Older posts:** a post created before the Components V2 rule stays a
  classic message, because a message is edited in the form it has here: its
  body is `content` of at most 2000 UTF-16 code units, and R-040 closes or
  deletes it as before.
- **Preview:** `/vacant preview` shows the post in the same form as the
  forum.
- **Title prefix:** `<language>` is the primary tag of the posting language
  in upper case (`EN`, `PT`). `<scope>` tells where the candidate may live:
  - an onsite or hybrid job shows its country code (`BR`);
  - a remote job open to the world shows the word from the bundle key
    `post.title.worldwide` (`Worldwide` in `en`, `Mundo` in `pt-BR`);
  - a remote job for a region shows the region name in upper case
    (`LATAM`);
  - a remote job for a list of countries shows up to three codes joined by
    `/` in the order of the job (`BR/AR/PT`), and when the list has more,
    the first three followed by `+<n>` with the number left over
    (`BR/AR/PT+2`).
  The scope is at most 12 UTF-16 code units. The prefix, the level and the
  area are never cut: only the company and then the languages are
  truncated, as ADR-005 says.
- **Translated values and dates:** The catalog values in the body are
  translated to the recorded locale of the bot: level, area, contract,
  work model, salary period, location and posting language. Location and
  posting language are two separate lines with their translated names, not
  `<scope> / <language>`. In `pt-BR`, the contract labels are `CLT/Efetivo`
  for `employee` and `PJ/Freelancer` for `contractor`. The publication date
  is formatted as `dd/mm/yyyy` in `pt-BR` and `mm/dd/yyyy` in `en`.
- **Salary line:** a `fixed` salary shows the currency, the amount and the
  translated period (`USD 50.00 / hour` in `en`); a `range` shows the
  currency, the minimum, a hyphen, the maximum and the translated period
  (`BRL 9000.00 - 12000.00 / month` in `en`); a salary of kind `none` shows
  the text of the bundle key `post.salary.none` (`Not informed` in `en`;
  the `pt-BR` text lives only in its bundle, ER-002). The line is always
  present, so the block layout never changes.
- **Summary and body truncation:** The short summary keeps its line breaks
  and list items, with no leftover Markdown marks, inside the bound of
  R-001, and is shown whole when the body fits its limit. When the body
  exceeds that limit, only the short summary is truncated first, at a
  word boundary, ending with `…`. If the body is still too long without the
  summary, the stack list is truncated, keeping whole items. The earlier
  fields, the warning lines and the links block are never truncated.
- **Links and previews:** The links block holds an apply link and a source
  link with short labels from the bundle. The source link keeps the name
  of the source, which some terms require (ADR-014). When the job has no
  apply link, the apply link shows the source URL. Every post shows no
  link preview. Posts already published keep their text.
- **Acceptance:**
  - Given any accepted job, then a golden test shows the same structure, a
    title of at most 100 UTF-16 code units, a body of at most 4000 UTF-16
    code units in Components V2, with no `content` and no `embeds`, and no
    link preview on the post.
  - Given a `backend` job in English with no level, no location and company
    `Acme`, then the title is `[EN] Backend | Acme`. Given a job with no
    contract, level, work model or location, then those four lines show
    `post.unknown` and no line is missing.
  - Given a post created as a classic message before this rule, when its job
    is gone, then it is closed with a body of at most 2000.
  - Given an onsite job in Brazil written in Portuguese with level `mid`,
    area `devops`, stack `Python` and company `Proativa RH`, then the
    title in `pt-BR` is `[PT · BR] Pleno · DevOps · Python | Proativa RH`.
  - Given a remote job open to the world written in English with level
    `senior`, area `frontend`, no stack and company `Globex`, then the
    title is `[EN · Worldwide] Senior · Frontend | Globex`.
  - Given a remote job for Brazil, Argentina, Portugal, Chile and Peru, then
    the prefix is `[ES · BR/AR/PT+2]`, when the posting is in Spanish.
  - Given a company name that makes the title pass 100 UTF-16 code units,
    then the prefix, the level and the area stay whole.
  - Given any accepted job, then the body holds five blocks separated by a
    blank line: role and company; level, area, contract, work model and
    salary; location, posting language, stack and publication date; summary;
    apply link and source link.
  - Given a job in `en` with location `BR`, posting language `pt`, date
    `2026-12-01` and a `fixed` salary of `USD 50.00` per `hour`, then the
    body has separate location and posting language lines with their
    English names, date `12/01/2026` and `Salary: USD 50.00 / hour`.
  - Given a job in `pt-BR` with date `2026-12-01`, then the date is
    `01/12/2026`, the salary period is translated and `employee` and
    `contractor` use `CLT/Efetivo` and `PJ/Freelancer`.
  - Given a `range` salary in `en`, then the golden body has the line
    `Salary: BRL 9000.00 - 12000.00 / month`. Given a salary of kind `none`
    with `en`, then it has `Salary: Not informed`, and with `pt-BR` it has
    the salary label and the text of `post.salary.none` of that bundle.
  - Given a summary with line breaks, list items and Markdown marks, then
    the rendered summary keeps the line breaks and list items without
    leftover Markdown marks, inside the bound of R-001.
  - Given an onsite or hybrid job whose country is not `BR`, then the post
    shows the line from `post.warning.abroad` right after the location
    line, in `en` and in `pt-BR`. Given an onsite or hybrid job in `BR`,
    or a remote job of any scope, then the post has no such line.
  - Given a job with both `post.warning.abroad` and `language-warning`,
    then both warning lines appear, each in its place.
  - Given a job with every field and a summary of 1500 units, all at their
    bounds, then the post holds the whole summary and every other field, and
    the body is at most 4000.

### R-008 — Forum tags

- **Requirement:** A forum channel allows at most 20 tags and a post at most
  5. Vacant uses 20: 14 area tags, 3 work models and 3 contract types
  (`employee`, `contractor`, `internship`), so no slot is free. The level
  lives in the title. A post has no work model or contract tag when the job
  does not have the field, and none is made up for it. The bot creates
  missing tags idempotently and never deletes a tag that has posts. The sync
  never deletes any tag: it keeps and reports every tag outside the 20, and
  when the 20 plus the kept tags would pass 20 it fails before changing
  anything and names the extra tags.
- **Area tags:** the 17 areas share 14 tags. `devops`, `cloud` and
  `infra-sre` use one tag, named by the bundle key
  `post.tag.shared.operations` (`DevOps / Cloud / SRE`). `dba` uses the tag
  of `data`. Every other area has its own tag. The display name of an area in
  a title, a body, a log entry and a choice stays `post.tag.area.<value>`.
- **Operations tag:** a forum set up earlier holds the tags of `devops`,
  `cloud` and `infra-sre`. When the bot starts, before the first collection,
  and during `/vacant setup`, the bot renames the `devops` tag to the shared
  name in place, keeping its id, its emoji and the posts that hold it. The
  `cloud` and `infra-sre` tags are then extra tags like any other: the sync
  keeps them and never deletes them, and setup fails and names them because
  they take the two slots of `data` and `ai`. A maintainer removes them by
  hand, which takes them off the old posts, and runs setup again. Those
  posts stay as they are and R-040 still acts on them.
- **A tag that is missing:** a post is published without an area tag that
  the forum does not have, and the log names the tag at level warn. So jobs
  of `data`, `ai` and `dba` are not held back before setup runs again.
- **Old contract tags:** A forum set up before the contract types changed
  can hold tags named `CLT` and `PJ`. They are extra tags like any other:
  the sync keeps them, never applies them to a post and never deletes them.
  Because they take two slots, setup fails and names them, and a maintainer
  removes them by hand before running setup again.
- **Renamed contract tags:** In `pt-BR`, `Empregado` is renamed to
  `CLT/Efetivo` and `Contratado` to `PJ/Freelancer`; the tag of
  `post.tag.contract.internship` keeps its name. A forum set up earlier
  can hold tags under those old contract names. When the bot starts,
  before the first collection, and during `/vacant setup`, the bot renames
  `Empregado` to `CLT/Efetivo` and `Contratado` to `PJ/Freelancer` in
  place, keeping their ids, their emojis and the tags already applied to
  posts. This rule does not touch the extra tags `CLT` and `PJ` of "Old
  contract tags". If a rename fails, the log names the tag and the error,
  no tag is created or deleted, and the next start tries again.
- **Tag emoji:** Each of the 20 tags has one standard Unicode emoji that
  suggests its meaning, and no two tags share one. A tag never gets a
  custom emoji of a guild. A forum tag holds an emoji in two fields,
  `emoji_id` (the id of a custom emoji of the guild) and `emoji_name` (the
  Unicode character of the emoji), and at most one of them may be non-null
  ([Discord, Forum Tag Object](https://docs.discord.com/developers/resources/channel#forum-tag-object)).
  The bot sets `emoji_name` to the character and leaves `emoji_id` null.
  Every emoji is one code point that is an emoji by default, with no
  variation selector and no joiner. The table, by tag:
  - `backend`: `U+1F529` nut and bolt, the machinery behind the screen.
  - `frontend`: `U+1F3A8` artist palette, the visual interface.
  - `fullstack`: `U+1F95E` pancakes, a full stack.
  - `gamedev`: `U+1F3AE` video game.
  - `mobile`: `U+1F4F1` mobile phone.
  - the shared operations tag: `U+1F680` rocket, shipping and deploying.
  - `data`: `U+1F4CA` bar chart.
  - `ai`: `U+1F916` robot face.
  - `security`: `U+1F512` lock.
  - `qa`: `U+1F41B` bug, what testing finds.
  - `low-level`: `U+1F50C` electric plug, close to the hardware.
  - `crypto-web3`: `U+1F517` link symbol, the chain of blocks.
  - `architect`: `U+1F4D0` triangular ruler, drawing the design.
  - `software-engineer`: `U+1F4BB` personal computer.
  - `remote`: `U+1F3E0` house building, work from home.
  - `hybrid`: `U+1F504` anticlockwise downwards and upwards open circle
    arrows, back and forth between home and office.
  - `onsite`: `U+1F3E2` office building.
  - `employee`: `U+1F4BC` briefcase.
  - `contractor`: `U+1F91D` handshake, an agreement between parties.
  - `internship`: `U+1F393` graduation cap.
- **Where the emoji is kept:** The emoji does not depend on the locale:
  the name of a tag comes from the bundle (R-018), and its emoji is the
  same in every locale. The table is kept in one place, the contract
  `contracts/tag-emoji.yaml`, next to the bundles that name the tags. It
  maps the bundle key of each tag (`post.tag.area.backend`) to its code
  point written in ASCII (`U+1F529`). The character itself is in no file
  of the repository (ER-002): the bot builds it from the code point when it
  sends the tag, and a Go test writes it as an escape (`\U0001F529`).
- **Existing tags:** Setup sets the emoji of a tag of the 20 only when it
  creates the tag, or when it finds the tag by its name with both emoji
  fields null. It never replaces an emoji that is already set, standard or
  custom, because a maintainer chose it: such a tag is kept as it is. Setup
  never sets or changes the emoji of an extra tag. When setup fails before
  changing anything, it sets no emoji either.
- **Setup command:** `/vacant setup` takes two options, both optional:
  - `forum`: a channel option whose `channel_types` holds only
    `GUILD_FORUM` (15), so Discord shows only forums
    ([Discord, Application Command Option Structure](https://docs.discord.com/developers/interactions/application-commands#application-command-object-application-command-option-structure);
    [Discord, Channel Types](https://docs.discord.com/developers/resources/channel#channel-object-channel-types)).
    With it, setup uses that existing forum. Without it, setup uses the
    recorded forum; with no recorded forum, the bot creates a forum in the
    guild named by the bundle key `forum.name` of the chosen locale, which
    needs the Manage Channels permission in the guild
    ([Discord, Create Guild Channel](https://docs.discord.com/developers/resources/guild#create-guild-channel)).
  - **The forum the bot creates:** only the bot publishes in it. The bot
    creates it with two permission overwrites
    ([Discord, Overwrite Object](https://docs.discord.com/developers/resources/channel#overwrite-object)):
    - the everyone role, whose id is the guild id
      ([Discord, Role Object](https://docs.discord.com/developers/topics/permissions#role-object)):
      View Channel allowed; Send Messages, which creates a post in a forum,
      and Send Messages in Threads denied
      ([Discord, Bitwise Permission Flags](https://docs.discord.com/developers/topics/permissions#permissions-bitwise-permission-flags));
    - the role of the bot, the role whose `tags.bot_id` is the id of the
      bot: View Channel, Send Messages, Send Messages in Threads and Embed
      Links to publish, Manage Channels for the tags (R-008) and Manage
      Threads for the posts of gone jobs (R-040) allowed.
    An overwrite can allow or deny only the permissions the bot has in the
    guild (Create Guild Channel), so setup checks that the bot has all of
    them in the guild before it creates the forum, and reports any missing
    one with `command.setup.missing`.
  - **When Discord refuses the forum:** when Discord refuses to create the
    forum, setup answers with the text of `command.setup.forum_refused`,
    which names the reason, and creates and records nothing. When the
    guild does not have the `COMMUNITY` feature
    ([Discord, Guild Features](https://docs.discord.com/developers/resources/guild#guild-object-guild-features)),
    the reason named is that the guild is not a Community guild; otherwise
    it is the Discord error code and message.
  - `locale`: a string option with exactly the choices `pt-BR` and `en`
    (R-018). Without it, setup keeps the recorded locale; with no recorded
    locale, it uses `en`.
  Setup checks the permissions first, then the tags (the rules above), and
  only then creates the forum, writes the tags and records the choice. A
  check that fails changes nothing and records nothing. Setup also creates
  the log forum of R-041, whose failure does not fail setup. When setup
  ends well, the bot records the guild id, the forum id and the locale, and
  then registers the commands for that guild in the recorded locale
  ("Registration" of R-018). When that registration fails, setup answers
  with the text of `command.setup.commands_failed`, which names the
  Discord error, and keeps the record; the next start or the next setup
  registers the commands again.
- **Where the choice is kept:** the record of setup is kept in the storage
  of R-013 of `specs/005-collect-jobs/spec.md`, next to the jobs, so it
  survives a restart, like the published jobs. The engine of that storage
  is not decided: ADR-006 decides it, and ADR-006 must cover this record
  and the notification filter records of R-037. Until ADR-006 is accepted,
  this rule is not built.
- **One guild:** the bot keeps one record of setup. Setup in another guild
  than the recorded one answers with the text of `command.setup.other_guild`
  and changes nothing.
- **Before the first setup:** there is no record, and the bot speaks `en`
  (R-018). The bot collects and publishes nothing. Every command other than
  `/vacant setup` answers, only to the member who ran it, with the text of
  `command.setup.needed` and changes nothing.
- **Change of locale:** setup with a `locale` other than the recorded one
  renames, in the forum, each tag of the 20 that it finds by its name in
  the recorded locale to its name in the new locale. A rename keeps the id,
  the emoji and the tags already applied to posts, and deletes no tag. A
  tag that already has its name in the new locale is kept as it is. A tag
  of the 20 found under neither name is created. When the rename would
  give two tags the same name, setup fails before changing anything and
  names the tags. Posts already published keep their text; only new posts
  and the edits of R-040 use the new locale. The names and the descriptions
  of the commands follow the locale in the same way, and setup registers
  them again (R-018).
- **Acceptance:**
  - Given an empty forum, when `/vacant setup` runs twice, then the forum
    has exactly 20 tags. Given a job, then its post has at most 4 tags.
  - Given a forum with the 19 tags of the old catalog, when setup runs,
    then it creates and deletes nothing and names the tags `CLT`, `PJ`,
    `Cloud` and `Infra / SRE`. Given the same forum after a maintainer
    removed those four, when setup runs, then the forum has exactly 20 tags.
  - Given a forum with the 20 tags of v0.1.0 and posts tagged `DevOps`, when
    the bot starts, then that tag keeps its id and posts and has the shared
    name, and a `cloud` job is published with it. When setup runs, then it
    names `Cloud` and `Infra / SRE`; after their removal, setup creates the
    `data` and `ai` tags and the forum has exactly 20.
  - Given that forum before the removal, when a `data` job is published, then
    its post has no area tag and the log names the missing tag.
  - Given a `dba` job, then its post has the tag of `data`, and its title and
    body show the display name of `dba`.
  - Given `contracts/tag-emoji.yaml`, then it has one entry for each of the
    20 tag keys and no other, each value is one code point of the table
    above, written as `U+` and hex digits, and no value is repeated.
  - Given an empty forum, when `/vacant setup` runs, then every tag is
    created with `emoji_name` set to the character of its code point and
    `emoji_id` null.
  - Given an empty forum, when setup runs once with `en` and once with
    `pt-BR` on another empty forum, then each tag has the same emoji in
    both, and only its name differs.
  - Given a tag of the 20 that exists by name with no emoji, when setup
    runs, then the tag gets the emoji of the table and keeps its id.
  - Given a tag of the 20 that exists by name with another standard emoji
    or with a custom emoji, when setup runs, then its emoji is unchanged.
  - Given the forum after setup, when setup runs again, then no tag
    changes.
  - Given an extra tag, with or without an emoji, when setup runs, then its
    emoji is unchanged.
  - Given the registration of `/vacant setup`, then its option `forum`
    has `channel_types` `[15]` and its option `locale` has exactly the
    choice values `pt-BR` and `en`, and neither option is required.
  - Given no record and the option `forum` set to an existing forum, when
    setup ends well, then the storage holds the guild id, that forum id
    and the locale `en`, and no channel is created.
  - Given no record and no option `forum`, when setup runs with Manage
    Channels, then the bot creates one forum named by `forum.name` of the
    locale and records it. Given the same and no Manage Channels, then
    setup names the permission as missing, creates nothing and records
    nothing.
  - Given no record and no option `forum`, when setup creates the forum,
    then the request has an overwrite for the everyone role (id equal to
    the guild id) that allows View Channel and denies Send Messages and
    Send Messages in Threads, and an overwrite for the role of the bot that
    allows View Channel, Send Messages, Send Messages in Threads, Embed
    Links, Manage Channels and Manage Threads.
  - Given no record, no option `forum` and a guild without the `COMMUNITY`
    feature, when Discord refuses to create the forum, then setup answers
    with the text of `command.setup.forum_refused` naming the Community
    reason, and no channel, tag or record is created.
  - Given a record, when setup runs with no option, then it uses the
    recorded forum and locale and creates no forum.
  - Given a record and a restart, then the bot publishes to the recorded
    forum in the recorded locale with no new setup.
  - Given a check of setup that fails, then the record is unchanged.
  - Given a record for one guild, when setup runs in another guild, then
    it answers with `command.setup.other_guild` and changes nothing.
  - Given no record, when a member runs `/vacant preview` or `/notify`,
    then the answer is the text of `command.setup.needed`, seen only by that
    member, and nothing changes. Given no record, when a collection would
    run, then nothing is collected or published.
  - Given a forum set up in `pt-BR`, when setup runs with `locale` `en`,
    then each of the 20 tags keeps its id and emoji and has its `en` name,
    the forum still has exactly 20 tags, the posts already published are
    unchanged and the record holds `en`.
  - Given a record in `en`, when setup runs with `locale` `pt-BR`, then
    the commands of the guild are `/vacant`, `/notificar` and `/vagas`, and
    the guild has no command `/notify` or `/jobs`.
  - Given setup that records the choice and a Discord error on the
    registration of the commands, then the answer is the text of
    `command.setup.commands_failed`, the record holds the new choice, and
    the next start registers the commands in the recorded locale.
  - Given a forum set up in `pt-BR` that holds one of the 20 tags under
    both its `pt-BR` name and its `en` name, when setup runs with `en`,
    then it changes nothing, records nothing and names both tags.
  - Given a `pt-BR` forum that holds tags named `Empregado` and
    `Contratado` (and optionally `CLT` and `PJ`), when the bot starts
    before the first collection or when `/vacant setup` runs, then the bot
    renames `Empregado` to `CLT/Efetivo` and `Contratado` to
    `PJ/Freelancer` in place, keeping their ids, emojis and applied post
    tags; `post.tag.contract.internship` keeps its name, and `CLT` and
    `PJ` are not touched.
  - Given a rename of `Empregado` or `Contratado` that fails on start,
    then the log names the tag and the error, no tag is created or
    deleted, and the next start tries again.

### R-037 — Personal notification filters by direct message

- **Requirement:** Members receive job notifications by direct message
  instead of guild role mentions. Each member sets personal filters across
  six dimensions: `stacks` (stack languages), `areas` (the 17 areas of
  `catalogs.yaml`), `levels` (the 6 levels), `work models` (the 3 work
  models), `contract types` (the 3 contract types) and `locations`
  (`brazil` and `international`). Apart from the filters, a member can mute
  sources (see Muted sources) and choose whether to receive jobs with
  missing data (R-045). The `stacks` options are the language
  catalog of `specs/003-job-model/spec.md` (`contracts/aliases.yaml`)
  without the languages banned everywhere by
  `specs/003-job-model/contracts/language-policy.yaml` (13 languages).
- **Job location class:** A job is `brazil` when it is `onsite` or
  `hybrid` with country `BR`, or `remote` with a scope that is the
  country list with only `BR`. A job whose location is not informed has no
  class, and R-045 says whether it passes a `locations` filter. When the
  work model is not informed, a job in `BR` is `brazil`. Every other job is
  `international`: `onsite` or `hybrid` abroad, and `remote` with scope
  `worldwide`, a region, or a country list with any country besides `BR`.
  The class is derived from the location already stored, with no new job
  field and no reading of the posting text.
- **Matching rule:**
  - Inside one filter, any saved value matches (logical OR, for example
    `Java` or `Go`).
  - Between filters, all non-empty filters must match (logical AND, for
    example `(Java or Go) and backend`).
  - An empty filter accepts any value in that dimension.
  - A member who has saved nothing (all six filters empty, or no stored
    record) receives nothing.
  - **Jobs with no stack:** A job with no detected stack reaches members
    who filter by `stacks` only if they keep the `include_no_stack` option
    on. That option is on by default. When a member's `stacks` filter is
    empty, any job matches on stack regardless of whether it has a stack.
  - **SQL in `stacks`:** SQL is a complement (R-005). When a job names
    SQL and another language, its area is not `data`, `ai` or `dba`, and
    it is not a SQL job by the title exception of R-005, a saved `SQL`
    does not match it: only another saved language of the job does. A job
    whose only language is SQL, or that names SQL and is a SQL job by that
    exception, matches a saved `SQL` in any area.
  - **Examples:**
    - A member saves `stacks: [Java, Go]`, `areas: [backend]`, other
      filters empty, `include_no_stack: true`:
      - Passes: a `backend` `mid` job with stack `[Go, SQL]`.
      - Passes: a `backend` `senior` job with no stack (`include_no_stack`
        is on).
      - Fails: a `frontend` `mid` job with stack `[Go]` (area does not
        match).
      - Fails: a `backend` `mid` job with stack `[Rust]` (stack does not
        match).
    - A member saves `stacks: [Java]`, `include_no_stack: false`:
      - Fails: a `backend` `senior` job with no stack (`include_no_stack`
        is off).
    - A member saves no filters (all empty or cleared):
      - Fails: any job (receives nothing).
- **Muted sources:** a source is an entry of the source list of the bot, the
  value of the source name of a job (R-001). Lever is one source, whatever
  the company. A job found in more than one source counts as the source
  whose job was stored. The bot stores the sources that a member muted, not
  the wanted ones, so a member who muted nothing gets every source, a source
  added later included. A job from a muted source queues no direct message
  for that member, even when it matches every filter. Muting subscribes
  nobody: a member with no saved filter receives nothing. Mutes apply to
  direct messages only, not to the forum and not to `/jobs search`. The
  members saved before this rule have no muted source. The menus and
  `/notify show` name each source by a name a member understands, which is a
  proper name and is the same in both locales. There are at most 25 sources,
  the limit of a select menu.
- **Direct message delivery:** When a job is published to the forum, or
  stored as `listed` (R-045), the bot matches it against all stored member
  filter records and queues one direct message per matching member and job
  in the same storage operation that records the post thread id or lists the
  job, so a job queues DMs only once. Queuing never delays forum
  publication. Each DM carries the job title, the matched filters and the
  link to the forum post, or, for a `listed` job, the source link labelled
  with the name of the source. The waiting messages are sent in the order of
  the count of missing fields of their jobs (R-001), then in the order they
  were queued.
  - **Matched filters:** The DM shows one line for each filter in which the
    member saved a value, in the order `stacks`, `areas`, `levels`, `work
    models`, `contract types`, `locations`. The line has the field label of
    the post (R-007) and the job value that matched. For `stacks` these are
    all the languages of the job that match a saved one (see SQL in
    `stacks`), in the order of the job, and no other language of the job.
    For `locations` it is the job location class. A language keeps its
    catalog name, and every other value uses its bundle display name (R-018).
    An empty filter, a muted source and an option have no line.
  - **Matched with no value:** When the job passed a saved filter because it
    has no stack (`include_no_stack`) or because the field is not informed
    (R-045), the line of that filter stays and shows the text of the bundle
    key `post.unknown` in place of a value.
  - **Filters changed later:** The DM shows the match as it was when the
    message was queued. The bot records it with the queue entry, so a later
    change in `/notify set` neither changes nor removes a waiting message. An
    entry queued before this rule has no recorded match: it is still sent,
    with no filter line.
  - **Separate messages:** Discord groups messages in a row from one author
    and trims leading blank lines, so each DM about a job is a Components V2
    message with all its text inside one Container
    ([Discord, Container](https://docs.discord.com/developers/components/reference#container)).
    The box of the Container shows where each message starts and ends. A forum
    post and a `listed` job use the same form; only the link differs.
  - **Queue durability and removal:** The DM queue survives a restart. An
    entry is removed from the queue when sent, when Discord returns `403`
    with `50007`, when the member runs `/notify clear`, or after 24 hours
    unsent. On `429 Too Many Requests` or another transient failure, the
    entry stays queued for retry. Delivery is at least once: a stop
    between sending a DM and removing its queue entry may repeat one DM.
  - **Opening and sending a DM:** The bot opens (or retrieves) the DM
    channel via `POST /users/@me/channels` (`Create DM`) with
    `recipient_id` set to the member's Discord user id
    ([Discord, Create DM](https://docs.discord.com/developers/resources/user#create-dm)),
    and sends the message via `POST /channels/{channel.id}/messages`
    ([Discord, Create Message](https://docs.discord.com/developers/resources/message#create-message)).
  - **Rate limits and anti-spam:** Discord enforces per-route rate limits
    (`429 Too Many Requests` with `retry_after`), a global rate limit of
    50 requests per second, and an invalid-request limit of 10,000 `401`,
    `403` or `429` responses in 10 minutes
    ([Discord, Rate Limits](https://docs.discord.com/developers/topics/rate-limits)).
    Opening DMs too quickly returns JSON error code `40003` ("You are
    opening direct messages too fast")
    ([Discord, JSON Error Codes, 40003](https://docs.discord.com/developers/topics/opcodes-and-status-codes#json-json-error-codes)),
    and `Create DM` warns against bulk unsolicited messaging, which can
    flag or quarantine the bot. To respect these rules:
    - DMs are sent only to members who opted in by saving filters.
    - The bot caches the opened DM channel id in memory during a session
      so it does not call `Create DM` before every message.
    - The bot honors `retry_after` and paces DM sends, never failing
      forum publication or collection if a DM is rate-limited.
- **When a member cannot receive DMs:** Discord answers with HTTP
  `403 Forbidden` and JSON error code `50007` ("Cannot send messages to
  this user") when the member disabled direct messages from server
  members, blocked the bot, or shares no mutual server with the bot
  ([Discord, JSON Error Codes, 50007](https://docs.discord.com/developers/topics/opcodes-and-status-codes#json-json-error-codes)).
  - **What the bot does:** The bot treats `403` / `50007` as a non-fatal
    delivery skip for that job, does not retry that DM in the same run,
    continues notifying other members, and logs the skip at level warn
    without the Discord user id.
  - **How the member learns it:** On the first save of `/notify set`
    that gives the member a filter value (none was stored before), the bot
    sends one confirmation DM; a save that only mutes a source or changes an
    option sends none. If that DM fails with `50007`, the message of
    `/notify set` shows the text of `command.notify.dm_blocked`, which says
    that DMs are blocked. The text of every save (`command.notify.saved`)
    also reminds the member to keep direct messages from server members
    enabled in server privacy settings.
- **Discord option and select-menu limits:** A slash command option
  (`STRING`, `INTEGER`, `NUMBER`) accepts at most 25 `choices`
  ([Discord, Application Command Option Structure](https://docs.discord.com/developers/interactions/application-commands#application-command-object-application-command-option-structure)),
  and a String Select menu (`type: 3`) accepts at most 25 `options` per
  menu
  ([Discord, String Select](https://docs.discord.com/developers/components/reference#string-select)).
  The catalogs `areas` (17), `levels` (6), `work_models` (3),
  `contract_types` (3) and the allowed `stacks` (13) each fit within 25.
- **Commands:** Any guild member can run `/notify` (`pt-BR`: `/notificar`);
  registration sets no `default_member_permissions`, and every reply is
  ephemeral (seen only by that member):
  - `/notify set` (`pt-BR`: `/notificar definir`): takes no command option.
    Every setting is a menu of its reply, one ephemeral Components V2 message
    ([Discord, Components Reference](https://docs.discord.com/developers/components/reference))
    that holds nine String Select menus (`type: 3`). Seven are multi-select:
    `stacks`, `areas`, `levels`, `work_models`, `contract_types`, `locations`
    (`brazil` and `international`) and the muted sources. Each accepts zero
    selections (`min_values: 0`), so it can be cleared. Two take exactly one
    of yes or no: `include_no_stack` and `include_missing_data` (R-045), each
    yes until the member changes it. Its text is in Text Display components.
    Each menu opens with the member's stored values selected. Each selection
    replaces only that setting and is saved at once. The same message then
    keeps the nine menus, and its text says that the choice was saved.
  - `/notify show` (`pt-BR`: `/notificar ver`): displays the member's
    stored filters (including `locations`), muted sources and options, or
    `command.notify.empty` when no filter and no mute is stored. When the
    member muted a source and saved no filter (all six empty), the reply
    also shows the text of `command.notify.muted_only`, which says that
    they receive nothing until they save a filter.
  - `/notify clear` (`pt-BR`: `/notificar limpar`): deletes the member's
    stored filters (all six dimensions), muted sources, options and pending
    DM deliveries, and replies with `command.notify.cleared`.
- **Storage and privacy:** The stored data is the Discord user id, the
  member's filters (`stacks`, `areas`, `levels`, `work_models`,
  `contract_types`, `locations`, `include_no_stack`), the muted sources,
  `include_missing_data` and the pending DM deliveries, each with its matched
  filters, in the storage of R-013 / ADR-006. No other personal data
  (such as username or display name) is stored, and **no log carries the
  Discord user id**. Deleting filters via `/notify clear` removes the
  member's filter record and pending deliveries from storage. Members with
  saved filters before the addition of `locations` keep their stored
  filters and pending deliveries with `locations` empty, so what they
  receive does not change.
- **Transition from notification roles:** Because the bot runs in
  production on every merge to `main`, the switch from roles to DM filters
  follows an order that leaves no period without notifications and no
  orphan role:
  1. Deploy DM filter support (replacing `/notify add` and `/notify remove`
     with `/notify set`, `/notify show` and `/notify clear`, filter
     storage, DM queue and DM delivery on publish) while existing
     notification roles remain active, so members can save their filters
     before role pings stop.
  2. Remove role mentions from newly published forum posts and remove the
     `/vacant roles` commands.
  3. On startup (idempotent migration), read any recorded notification
     roles from storage, delete each recorded role from the Discord guild
     (ignoring missing/404 roles and touching only roles the bot created
     and recorded), and delete the role records from storage. A failed
     role deletion keeps its record, the next start tries again, and the
     bot keeps running.
  4. Existing forum posts keep their published text untouched (R-007).
- **Acceptance:**
  - Given a member with `stacks: [Java, Go]`, `areas: [backend]`, other
    filters empty and `include_no_stack: true`, when a `backend` job with
    `[Go, SQL]` is published, then the member receives one DM with the
    job title and forum post link; when a `backend` job with no stack is
    published, then the member receives one DM; when a `frontend` job with
    `[Go]` or a `backend` job with `[Rust]` is published, then the member
    receives no DM.
  - Given a member with `stacks: [Java]` and `include_no_stack: false`,
    when a `backend` job with no stack is published, then the member
    receives no DM.
  - Given a `backend` job titled "Software Engineer" with `[C#, SQL]`,
    then a member with `stacks: [C#]` is notified, and a member with
    `stacks: [SQL]` or `stacks: [Java, SQL]` is not. Given a `data`, `ai`
    or `dba` job with `[C#, SQL]`, or a job in any area with only `[SQL]`,
    then a member with `stacks: [SQL]` is notified.
  - Given a `backend` job titled "SQL Developer" with `[C#, SQL]`, then a
    member with `stacks: [SQL]` is notified.
  - Given a member with no saved filters (all empty or cleared), when any
    job is published, then the member receives no DM.
  - Given the registration of `/notify set`, then it has no option.
  - Given `/notify set`, then one ephemeral message holds nine menus: the
    `stacks` menu holds the 13 languages from `contracts/aliases.yaml`
    without `PHP` and `Ruby`; the `areas`, `levels`, `work_models` and
    `contract_types` menus hold their catalog values; the `locations` menu
    holds `brazil` and `international`; one holds the sources; the
    `include_no_stack` and `include_missing_data` menus hold yes and no.
  - Given a member who opens `/notify set`, then all nine menus show the
    member's stored values selected; when the member submits the `areas`
    String Select menu, then only `areas` is replaced, every other setting
    keeps its value, the same message keeps the nine menus and its text says
    the choice was saved, in `en` and `pt-BR`; when the member clears a
    filter menu, then it becomes empty.
  - Given blocked direct messages on the first filter save, then the message
    of `/notify set` says so.
  - Given a member who muted `lever`, when a Lever job matches all their
    filters, then no direct message is queued for them, and other matching
    members still receive it. Given a member who muted nothing, then
    delivery is as before. Given a member who only muted sources, then they
    receive nothing and no confirmation DM.
  - Given `/notify show`, then it lists the muted sources; given `/notify
    clear`, then the mutes are deleted with the filters.
  - Given a member with muted sources and no saved filter, when they run
    `/notify show`, then the reply lists the muted sources and says that
    they receive nothing until they save a filter, in `en` and `pt-BR`.
    Given a member with at least one saved filter, then the reply has no
    such notice. Given a member with no filter and no mute, then the reply
    is `command.notify.empty`.
  - Given an existing database, then the migration keeps every stored filter
    and pending delivery, with no muted source.
  - Given a `listed` job that matches a member, then the DM holds its title,
    the matched filters and its source link labelled with the source name.
  - Given a member with `stacks: [SQL, Java]` and `areas: [data]`, when a
    `data` `senior` job with `[C#, SQL]` matches, then the DM has a stack
    line with only `SQL` and an area line with the display name of `data`,
    and no line for the level or any other empty filter.
  - Given a member with `stacks: [C#, SQL]`, when a `backend` job titled
    "Software Engineer" with `[C#, SQL]` matches, then the stack line shows
    only `C#`.
  - Given a member with `stacks: [Java]` and `levels: [senior]` and both
    options on, when a job with no stack and no level matches, then the stack
    line and the level line both show the text of `post.unknown`.
  - Given a DM queued by the filter `stacks: [SQL]`, when the member changes
    `stacks` to `[Java]` before it is sent, then the DM is sent and its stack
    line shows `SQL`.
  - Given an existing database, then the migration keeps every pending
    delivery, and one queued before the matched filters were recorded is sent
    with its title and link and no filter line.
  - Given two DMs in a row, one for a forum post and one for a `listed` job,
    then each is a Components V2 message with all its text in its own
    Container.
  - Given a member with `locations: [brazil]`, then an onsite, hybrid or
    remote job classed as `brazil` notifies them and an `international`
    one does not. Given `locations: [international]`, then the opposite
    holds. Given both values or none, then `locations` does not restrict
    the match.
  - Given an onsite or hybrid job in `BR`, an onsite or hybrid job outside
    `BR`, a remote job with only `BR`, a remote job with `BR` and another
    country, a remote job for a region, and a remote job worldwide, then
    each gets the expected `brazil` or `international` class.
  - Given `locations: [international]` and `work_models: [onsite]`, then
    only onsite jobs abroad match.
  - Given only `locations` saved, then the member counts as having
    filters and receives matching jobs.
  - Given an existing database with saved filters and pending deliveries,
    then the migration keeps every stored filter and pending delivery,
    with `locations` empty.
  - Given a member saving filters for the first time via `/notify set`,
    then the bot stores only the Discord user id, the filters and any
    queued deliveries, sends one confirmation DM, and no log contains the
    user id; if that confirmation DM fails with `50007`, then the
    ephemeral reply states that DMs are blocked.
  - Given a member with stored filters, when the member runs
    `/notify show`, then the ephemeral reply shows the saved filters; when
    the member runs `/notify clear`, then the filter record and pending
    deliveries are deleted from storage and later jobs send no DM.
  - Given a matching job published to the forum, then one DM delivery per
    matching member is queued in the same storage operation that records
    the post thread id, without delaying forum publication, survives a
    restart, and is removed when sent, on `50007`, on `/notify clear`, or
    after 24 hours unsent; on `429` or another transient error, the entry
    stays queued; if the bot stops between sending and removing, that DM
    may be sent again after the restart.
  - Given a job whose post thread id is recorded in storage, then no
    second DM delivery is queued for that job.
  - Given a member whose queued DM fails with HTTP `403` and JSON error
    `50007`, then the bot removes that queue entry, skips without
    stopping other members, logs a warning without the user id, and does
    not fail the publication.
  - Given a published job matching a member, when the bot sends a DM after
    opening the channel once, then subsequent DMs in the same session
    reuse the cached DM channel id without calling `Create DM` again.
  - Given a guild with recorded notification roles in storage from before
    the change, when the bot starts after role removal, then it deletes
    every recorded role from the guild, clears the role records from
    storage, leaves non-recorded guild roles untouched, and leaves no
    orphan role; if a role deletion fails, then its record stays, the bot
    keeps running, and the next start tries again.

### R-038 — Publication order of a run

- **Requirement:** When a collection run yields several new jobs, they are
  published by the count of missing fields (R-001 of
  `specs/003-job-model/spec.md`), the lowest first. Jobs with the same count
  are published by salary kind: every `fixed` salary first, then every
  `range`, then every salary of kind `none`. Inside a kind, jobs keep the
  order in which the run yielded them. The run yields first the jobs the source
  returned, in the order of the source, then the `pending` jobs it took from
  the repository, newest published date first and, on a tie, the lower
  fingerprint first.
- **Cap:** This order applies only to the jobs chosen by the cap of R-010 of
  `specs/005-collect-jobs/spec.md`: at most 15 per run and per source, the
  newest chosen first. The choice happens before this order, and this order
  never changes which jobs are chosen. A job that is not chosen stays
  `pending` and is published by a later run.
- **Acceptance:** Given a run that yields, in this order, a job with no
  salary, a range, a fixed salary, a second fixed salary and a second range,
  then the posts are created in this order: the first fixed, the second
  fixed, the first range, the second range, the job with no salary.
  Given a source that returns 20 new jobs, then only the 15 newest are
  chosen, and they are posted in the order above. Given a `pending` job from
  the repository and a job the source returned, both `fixed`, then the job
  of the source is posted first. Given a job with a `fixed` salary and no
  level and no contract type, and a job with no salary and every other
  field, then the second is posted first. Given a job with a `fixed` salary
  and no level, and a job with no salary and every other field, then the
  `fixed` one is posted first.

### R-040 — The post of a job that is gone

- **Requirement:** When a job becomes gone (R-039 of
  `specs/005-collect-jobs/spec.md`) and has a post, the bot does the one
  action its source declared. A post of a job that is not gone is never
  touched, and an action never pings: every edit sets `allowed_mentions` to
  none.
- **Action close:** in this order, (1) edit the title, (2) edit the body,
  (3) close and lock the post.
  - The title is the title of R-007 with the bundle marker and a space in
    front of it. The marker is the key `post.title.closed`: `[Closed]` in
    `en` and `[Encerrada]` in `pt-BR`. The marker is at most 12 UTF-16 code
    units, so the marker and its space take at most 13 of the 100 units of
    the title, and the rest of the template gets 87. When the title does not
    fit, the end is cut by the rule of ADR-005: first the company, then the
    languages. The marker, the prefix, the level and the area are never cut.
  - The body is rendered again from the stored job, with one line at its
    start from the key `post.notice.gone` that says the job is no longer
    available (`This job is no longer available.` in `en`; the `pt-BR` text
    lives only in its bundle, ER-002). The notice is at most 100 units. The
    rest of the body, its limit, its link-preview suppression and its
    truncation rules are those of R-007, and the apply link and source link
    are never cut.
  - The order in the body of a closed post is: the notice line, then the
    first block of R-007.
  - Close and lock is one request that sets the post archived and locked.
- **Action delete:** the post is deleted.
- **After the action:** in both actions the job stays stored as gone (R-039
  of `specs/005-collect-jobs/spec.md`) and is never published again. The
  job stores the state of its action: `pending`, `done` or `given-up`, and
  the number of attempts.
- **Permission:** every step of both actions needs the Manage Threads
  permission of the forum: editing a post that is already closed and locked,
  closing and locking it, and deleting it. `/vacant setup` reports Manage
  Threads as missing, like every other missing permission, and changes
  nothing (see `command.setup.missing` of the bundles).
- **Failure:** a missing permission or a Discord error does not stop the
  run, and no other job or source stops. The job stays gone and its action
  stays `pending`. Each later run of the source of the job tries the pending
  action again, once per run, until the action has failed 5 times in all
  (the first try included); then the state is `given-up`, the job stays gone
  and the bot tries no more. A step that already finished is not repeated:
  after a failure at step 3 the retry does not edit again. A Discord answer
  that says the post no longer exists makes the action `done`. Every failure
  is logged at level warn (level error for the last one) with the
  fingerprint, the source name, the thread id, the step and the Discord
  status and error code; the log holds no token, no text of the posting and
  no data of a person. A failed action is counted apart from the failures of
  the source and never triggers its backoff.
- **Acceptance:**
  - Given a gone job with a post and the action close, when the run
    handles it, then the post is edited (title, then body), then closed and
    locked, and the job is stored as gone with the action `done`.
  - Given the title `[EN · Worldwide] Senior · Frontend · TypeScript | Globex`
    in `en`, then the new title is `[Closed] [EN · Worldwide] Senior ·
    Frontend · TypeScript | Globex`. Given the title `[PT · BR] Pleno ·
    Backend · Go, Python | Acme` in `pt-BR`, then it is `[Encerrada] [PT ·
    BR] Pleno · Backend · Go, Python | Acme`.
  - Given a company of 59 characters, `Global Exchange of Industrial
    Software Engineering Partners`, in the first job above, in `en`, then
    the new title is `[Closed] [EN · Worldwide] Senior · Frontend ·
    TypeScript | Global Exchange of Industrial Software E…`, exactly 100
    units, with the marker, the prefix, the level, the area and the
    languages whole.
  - Given any gone job with the action close, then the body starts with the
    notice line, the golden body is at most 4000 units, or 2000 for a
    classic message, it has no link preview and its apply link and source
    link are whole.
  - Given any gone job with the action close, then the body starts with the
    notice line, the first block comes second, and nobody is pinged.
  - Given any edit of a post, then the request sets `allowed_mentions` to
    none, with or without recorded roles.
  - Given a gone job with the action delete, then the post is deleted, and
    the job is stored as gone and is not published again.
  - Given a job that is not gone, then no request edits, closes, locks or
    deletes its post.
  - Given a bot without Manage Threads, then `/vacant setup` names the
    permission as missing and changes nothing. Given the same bot at run
    time, when a job is gone, then the run goes on, the job stays gone, the
    action stays `pending` and the log names the failure.
  - Given a Discord error at step 3 of close, then the run continues, the
    next run does not edit again and tries step 3, and the log has no
    token and no text of the posting.
  - Given an action that failed 5 times, then its state is `given-up`, the
    sixth run makes no request, and the job is still gone.

### R-041 — Log forum of job results

- **Requirement:** The bot records in one Discord forum why each job was
  published, listed or rejected. Only administrators see the forum, and
  nothing sent there notifies anyone. The log is an aid: no failure of it
  stops or delays collection or publication.
- **The forum:** a forum channel, `GUILD_FORUM` (15)
  ([Discord, Channel Types](https://docs.discord.com/developers/resources/channel#channel-object-channel-types)),
  that `/vacant setup` (R-008) creates in the recorded guild, named by the
  bundle key `log.forum.name` of the chosen locale: `U+1F9FE`, `U+FF5C`,
  then `logs-vagas` in `pt-BR` or `logs-jobs` in `en`. The bundles write the
  first two as escapes (ER-002). Discord may lowercase a channel name. Setup
  takes no option for it. The bot creates it with two permission overwrites
  ([Discord, Overwrite Object](https://docs.discord.com/developers/resources/channel#overwrite-object)):
  - the everyone role: View Channel denied, which also denies every other
    permission in the channel
    ([Discord, Permission Overwrites](https://docs.discord.com/developers/topics/permissions#permission-overwrites));
  - the role of the bot (R-008): View Channel, Send Messages, which creates
    a post, and Send Messages in Threads allowed
    ([Discord, Bitwise Permission Flags](https://docs.discord.com/developers/topics/permissions#permissions-bitwise-permission-flags)).
- **One post for each source:** the forum holds one post for each source
  (R-037, Muted sources), titled with the source name. Its first message is
  the bundle key `log.post.intro` with that name. Each result of the source
  is one message in that post. The bot creates the post at the first result
  of the source and records its thread id, so it is used again after a
  restart. A message to an archived post reopens it. When Discord answers
  that the post does not exist (JSON error code `10003`), the bot creates it
  again for that result and records the new id.
- **Who sees it:** the administrators of the guild and its owner, because
  Administrator bypasses the overwrites of a channel
  ([Discord, Bitwise Permission Flags](https://docs.discord.com/developers/topics/permissions#permissions-bitwise-permission-flags)),
  and the bot. The bot sets the overwrites only when it creates the
  forum; it never changes what an administrator changes later.
- **Permission to create it:** creating the forum needs Manage Channels in
  the guild, and an overwrite can allow or deny only permissions the bot
  has there
  ([Discord, Create Guild Channel](https://docs.discord.com/developers/resources/guild#create-guild-channel)),
  so the bot needs View Channel, Send Messages, Send Messages in Threads and
  Manage Channels in the guild.
- **When setup creates it:** after the checks and the forum work of R-008,
  when no log forum is recorded, or when Discord answers that the recorded
  one does not exist (JSON error code `10003`,
  [Discord, JSON Error Codes](https://docs.discord.com/developers/topics/opcodes-and-status-codes#json-json-error-codes)).
  A recorded forum that exists is kept, with no rename, also on a change of
  locale. The forum id is kept with the record of setup.
- **When setup cannot create it:** setup still ends well and records the
  forum and the locale. Its answer adds the text of
  `command.setup.log_missing`, which names the missing permissions, or of
  `command.setup.log_refused`, which names the Discord error. The first
  applies to a bot that passes the permission check of R-008 on the forum,
  which stops setup when Manage Channels is missing there, but lacks one of
  the four permissions above in the guild. The second also covers a
  recorded forum that the bot cannot read for another reason; that record
  is kept.
- **A server already configured:** its record has no log forum. The bot
  creates none at start: it collects and publishes as before and logs
  nothing until an administrator runs `/vacant setup` again. Setup with no
  option is enough, and no restart is needed. A log text channel recorded by
  an earlier version is no longer written to; the bot does not delete it.
  The stored jobs, rejections, forum and posts stay as they are. Jobs
  published and rejections stored before the forum existed are never
  logged.
- **Which results are logged:**
  - *Published:* one entry when the post of a job is created, in the run
    that creates it, also when recording the thread id fails. A later retry
    of the recording (R-010 of `specs/005-collect-jobs/spec.md`) gives no
    entry.
  - *Listed:* one entry when the job is stored as `listed` (R-045).
  - *Rejected:* one entry when the rejection is stored as a new row. A
    rejection already stored with the same source name, source link and
    reason code only updates its time and gives no entry, so a rejection
    that repeats in later runs is logged once.
  - A duplicate, a gone job, a job that stays `pending` over the cap, a
    failed publish and a failed source give no entry.
- **Layout of an entry:** one entry is one message, laid out like a post
  (R-007). It starts with the title of R-007 of the job in bold, built from
  the fields the job has, with `log.unknown` for a company that is not
  known. Then come these blocks, separated by a blank line, one field per
  line, each with a label from the bundle:
  1. Role (the job title) and company.
  2. Level, area, contract, work model and salary (the salary line of
     R-007).
  3. Country (the scope of the title prefix of R-007) and posting language.
  4. Result, reason and, for a published or listed job, the number of
     members queued for a direct message. It is a count, with no user id,
     and shows `log.unknown` when the messages were not queued.
  5. Job link (the source URL) and apply link.
- **Result and reason:** the result is published, listed or rejected. The
  reason is a translated sentence from the bundle key `log.reason.<code>`,
  followed by the stable reason code in parentheses, the same in every
  locale. A published or listed job has the code `language-warning` when it
  carries that warning (R-005), and `accepted` otherwise. The values of
  result and reason start with a capital letter in every locale.
- **Values:** level, area, contract, work model, salary period, country
  words and posting language are shown as in a post (R-007), in the
  recorded locale. A value the bot does not know, including a salary of
  kind `none` and a job with no apply link, shows the text of the bundle key
  `log.unknown`. A link is shown as unknown when it is not an `http` or
  `https` URL or is longer than its bound in R-001; it is never cut. A role
  or a company over its bound is cut to it, ending with `…`. Both are shown
  as one line of plain text, with their Markdown marks escaped. An entry
  holds no other text of the posting and no data of a member.
- **Silence:** every message of the log sets `allowed_mentions` to
  `{"parse": []}`, so nothing is mentioned
  ([Discord, Allowed Mentions Object](https://docs.discord.com/developers/resources/message#allowed-mentions-object)),
  and the flags `SUPPRESS_EMBEDS` (`1 << 2`), so no link has a preview, and
  `SUPPRESS_NOTIFICATIONS` (`1 << 12`), so there is no push or desktop
  notification
  ([Discord, Message Flags](https://docs.discord.com/developers/resources/message#message-object-message-flags)).
  Discord may still show a badge on the channel to those who see it.
- **Sending:** the entries of one run of one source are sent when the run
  ends, in the order of their results, one message for each. A message is at
  most 2000 UTF-16 code units of content
  ([Discord, Create Message](https://docs.discord.com/developers/resources/message#create-message)),
  and no embed is used. A run with no entry sends nothing.
- **Rate limits:** the messages are sent apart from the run, one at a time,
  in order, so collection and publication never wait for them. The bot
  follows the rate limit headers of each answer and, on
  `429 Too Many Requests`, waits `retry_after` and sends the same message
  again; it assumes no fixed number for the route. The messages count
  toward the global limit of 50 requests per second, and `401`, `403` and
  `429` answers count toward the limit of 10,000 invalid requests in 10
  minutes
  ([Discord, Rate Limits](https://docs.discord.com/developers/topics/rate-limits)).
- **Failure:** with no recorded forum, the entries are discarded. When
  Discord answers `403` or `404`, other than the missing post above, the bot
  drops that message and the rest of the same run, so a lost forum or
  permission is not hammered. On another error that is not `429`, it drops
  that message only. Each drop is logged
  at level warn with the Discord status and error code, no token and no
  text of an entry. Waiting messages are kept in memory only: a restart
  loses them. A lost entry is not sent again.
- **Acceptance:**
  - Given no record of a log forum and a bot with the four permissions,
    when `/vacant setup` ends well, then one `GUILD_FORUM` channel is created
    with the name of the locale and its id is recorded, with an overwrite
    that denies View Channel to the everyone role and one that allows View
    Channel, Send Messages and Send Messages in Threads to the role of the
    bot.
  - Given that forum, when a member without Administrator looks for it,
    then Discord does not show it; an administrator sees it.
  - Given a recorded log forum that exists, when setup runs again, even
    with another locale, then no channel is created or renamed. Given one
    that Discord no longer has, then setup creates a new one and records it.
  - Given a server with a recorded log text channel, when setup runs, then
    the forum is created, nothing more is written to the old channel and it
    is not deleted.
  - Given the first result of a source, then its post is created; given
    later results, also after a restart, then they are messages in it. Given
    a deleted post, then the next result of its source creates it again.
  - Given an existing forum where the bot has the permissions that R-008
    checks, Manage Channels among them, and no Manage Channels in the guild,
    when setup runs, then the forum and the locale are recorded, the answer
    adds `command.setup.log_missing` naming that permission and no channel
    is created. Given Discord refuses the channel, then the answer names the
    error and the record holds the forum and the locale.
  - Given a configured server with stored jobs and rejections, when the bot
    starts with this rule, then it creates no channel, sends no log message,
    changes no post and publishes as before; after `/vacant setup`, only
    results from then on are logged.
  - Given a run with three results, then three messages are sent.
  - Given a published job matched by two members, then its entry has the
    title in bold, the five blocks, the result "Published", the sentence of
    `accepted` or `language-warning` with its code, and 2 members queued.
    Given a rejected job, then it shows no count.
  - Given a rejected posting with no level and no apply link, then its entry
    has the result rejected and its reason code, and shows level and apply
    link as unknown.
  - Given the same rejection in two runs, then one entry is sent. Given
    another reason for the same posting, then a second entry is sent.
  - Given a company named `@everyone **x**`, then nobody is mentioned and
    the name shows as written. Given any log message, then it sets
    `allowed_mentions` to `{"parse": []}` and the two flags.
  - Given a role and a company at their bounds and the longest links, then
    the message is at most 2000 UTF-16 code units.
  - Given `429` with `retry_after`, then the same message is sent after that
    time, and the next run of a source does not wait for it.
  - Given no log forum, or a forum that answers `403`, or a write that
    fails, when a run happens, then collection and publication go on and
    give the same jobs, posts and counts as with a working log.
  - Given an administrator who changed the overwrites of the log forum,
    when setup runs again or an entry is sent, then the bot leaves them as
    they are.
  - Given a recorded log forum that the bot cannot read for a reason other
    than `10003`, when setup runs, then the answer is that of
    `command.setup.log_refused`, no channel is created and the record of the
    forum stays.
  - Given a post that is created and a thread id that fails to be recorded,
    then one entry is sent, and the later retry of the recording sends none.
  - Given a duplicate, a gone job, a job left `pending` over the cap, a
    failed publish or a failed source, then no entry is sent for it, and a
    run with no entry sends no message.
  - Given a record in `pt-BR`, then the labels, result words, reason
    sentences and catalog values of an entry are in `pt-BR` and the reason
    code is unchanged.
  - Given a `mailto` apply link or one over its bound, then the apply link is
    shown as unknown. Given a company over its bound, then it is cut to the
    bound and ends with `…`.
  - Given a send that fails with an error that is not `403`, `404` or `429`,
    then only that message is dropped, the next one is sent and the log line
    holds no token and no text of an entry.
  - Given messages waiting to be sent, when the bot restarts, then they are
    not sent and their results are not logged again.

### R-015 — Command permissions

- **Requirement:** Administrative commands (`/vacant ...`) are limited to the
  members who have the Administrator permission in the guild. The owner of
  the guild counts as an administrator. Any administrator can run
  `/vacant setup`. The limit needs no configured role id and no gateway
  intent. The administrative commands are `/vacant setup` and
  `/vacant preview`.
- **Names by locale:** the names of the administrative commands follow the
  recorded locale like every command (R-018). The root `vacant` is the
  name of the product and is the same in both locales; its subcommands and
  options are translated:
  - `en` `/vacant setup` with the options `forum` and `locale`; `pt-BR`
    `/vacant configurar` with the options `forum` and `idioma`.
  - `en` `/vacant preview`; `pt-BR` `/vacant previa`.
  The rest of this spec names the commands by their `en` names.
- **Member command:** `/notify` (R-037) is not administrative: any member
  of the guild can run it, and the bot does not check the Administrator
  bit for it. It changes only the notification filters of the member who
  runs it.
- **Registration:** The bot registers `/vacant` with
  `default_member_permissions` set to the Administrator bit (`"8"`), so by
  default Discord offers the command only to administrators. The
  administrators of a guild can change who sees a command in the settings
  of the guild, so the registration is not what guards the command.
  Discord deletes those settings of a command that is deleted or renamed
  ([Discord, Application Command Permissions](https://docs.discord.com/developers/interactions/application-commands#permissions)),
  so a change of locale drops them for `/notify` and `/jobs`, and
  administrators set them again.
- **Check in the bot:** The check in the bot guards the command. Each
  interaction of a command in a guild carries the permissions of the
  invoking member in `member.permissions`, computed by Discord with the
  overwrites of the channel; Discord gives the owner and every member with
  Administrator all permissions. The bot runs the command only when that
  set holds the Administrator bit. Otherwise, and when the interaction has
  no member, it answers with the text of the bundle key `command.refused`
  (R-018) and changes nothing.
- **Acceptance:**
  - Given the registration of `/vacant`, then its
    `default_member_permissions` is `"8"`.
  - Given a record in `pt-BR`, then the root is `vacant` and its
    subcommands are `configurar` and `previa`, and `configurar` has the
    options `forum` and `idioma`. Given a record in `en` or no record, then
    they are `setup` and `preview`, and `setup` has the options `forum`
    and `locale`.
  - Given a member whose permissions hold the Administrator bit, when the
    member runs `/vacant setup`, then the command runs.
  - Given the owner of the guild, when the owner runs `/vacant setup`, then
    the command runs.
  - Given a member without the Administrator permission, then the command
    answers with the text of `command.refused` and changes nothing, even
    when the settings of the guild let that member see the command.
  - Given an interaction with no member, then the command answers with the
    text of `command.refused` and changes nothing.
  - Given a bot that identifies with no gateway intent and a configuration
    with no role id, when an administrator runs `/vacant setup`, then the
    command runs, and when another member runs it, then it is refused.
  - Given a member without the Administrator permission, when the member
    runs `/vacant setup` or `/vacant preview`, then the answer is the text
    of `command.refused`. When the same member runs `/notify`, then the
    command runs for that member only.

### R-018 — Messages and locales

- **Requirement:** User-facing text lives in bundles under
  `contracts/messages/` (`en` default, `pt-BR`). Repository text stays
  English (ER-002).
- **One locale per bot:** the bot speaks the locale recorded by
  `/vacant setup` (R-008), and `en` while there is no record. Every text
  follows it: the replies, the posts, the tag names, the role names, and
  the names and descriptions of every command, subcommand and option,
  the search command (R-014 of `specs/006-search-jobs/spec.md`),
  `/notify` (R-037) and `/vacant` (R-015) alike. Nothing follows the
  language of the Discord client of a member or the `locale` of an
  interaction.
- **Names of the commands:** the bundles hold the name and the
  description of each command, subcommand and option. Each name is 1 to
  32 characters, holds only letters, digits, `-`, `_`, the modifier letter
  apostrophe `U+02BC` and Devanagari or Thai characters, with no space, and
  uses the lowercase variant of every letter that has one; each
  description is 1 to 100 characters
  ([Discord, Application Command Naming](https://docs.discord.com/developers/interactions/application-commands#application-command-object-application-command-naming)).
  The names of the options of one command or subcommand differ from each
  other, and the names of the commands of one locale differ from each other
  ([Discord, Registering a Command](https://docs.discord.com/developers/interactions/application-commands#registering-a-command)).
  These names have no accented letter in the `pt-BR` bundle, so a member
  types them on any keyboard and this spec can write them (ER-002); the
  descriptions may have accents.
- **Choices of the options:** a choice has a name, which the member sees,
  and a value, which the interaction carries. The bundles hold the name of
  each choice: the 17 areas, the 6 levels, the work models and the
  contract types of `/notify` (R-037) and of the search command, and the
  choices of the option `locale` of `/vacant setup` (R-008). The value is
  the stable key (the catalog value, or `en` and `pt-BR` for `locale`) and
  is never translated, so the bot reads the same value in every locale. A
  choice name is 1 to 100 characters; the naming rule above covers command
  and option names only, so unlike them a choice name may hold spaces,
  upper case and accents. A string value is at most 100 characters
  ([Discord, Application Command Option Choice Structure](https://docs.discord.com/developers/interactions/application-commands#application-command-object-application-command-option-choice-structure)).
- **Registration:** the bot registers its commands with the names and the
  descriptions of one locale. The registration sets no
  `name_localizations` and no `description_localizations`, so Discord
  shows the same names to every member.
  - With a record, the bot registers the commands for the recorded guild
    with Bulk Overwrite Guild Application Commands
    (`PUT /applications/{application.id}/guilds/{guild.id}/commands`), which
    replaces the list of commands of the bot in that guild and takes effect
    at once
    ([Discord, Bulk Overwrite Guild Application Commands](https://docs.discord.com/developers/interactions/application-commands#bulk-overwrite-guild-application-commands)).
    It then overwrites the list of global commands with an empty list
    (`PUT /applications/{application.id}/commands`), so no global command
    is left.
  - Without a record there is no guild to register for, so the bot
    registers the commands in `en` as global commands, available in every
    guild that has the bot (Registering a Command).
  - The bot registers at every start and at the end of every
    `/vacant setup` that ends well (R-008). A change of locale is a new
    registration with the names of the new locale.
- **The names of the old locale:** the overwrite sends only the commands of
  the recorded locale. The bot compares the list that Discord returns with
  the list it sent and deletes, by its id, each command of the guild that
  is not in the list it sent, so no command of the old locale is left. A
  command whose name does not change (the root `vacant`) is updated and
  keeps its settings in the guild; a command whose name changes is a new
  command for Discord, which deletes the settings of the old one (R-015).
  A member whose client still shows an old name and runs it gets the text
  of `command.unknown`, and nothing changes.
- **Limits:** a guild holds at most 100 `CHAT_INPUT` commands of one bot,
  and Discord allows 200 creates of application commands per day per guild
  (Registering a Command). The bot has three, and a change of locale creates
  at most two (the root `vacant` keeps its name). A command and its options
  hold at most 8000 characters of names, descriptions and values together
  ([Discord, Slash Commands](https://docs.discord.com/developers/interactions/application-commands#slash-commands)).
- **How the bot recognizes a command:** an interaction carries the names
  as registered. The bot recognizes a command, a subcommand and an option
  by their names in the recorded locale, `en` without a record.
- **Acceptance:**
  - Given the bundles, then a parity test fails when a key is missing in
    one locale. A scan for accented letters finds hits only in the
    bundles. Given the keys `post.title.closed` and `post.notice.gone`,
    then the parity test fails when the marker has more than 12 UTF-16
    code units or the notice has more than 100.
  - Given a bundle without the name or the description of a command, a
    subcommand or an option, then the parity test fails and names the key
    and the locale.
  - Given a command, subcommand or option name in a bundle with an upper
    case letter, a space, an accented letter in `pt-BR`, or more than 32
    characters, then the parity test fails. Given a description that is
    empty or has more than 100 characters, then it fails. Given two options
    of one command with the same name in one locale, or two commands with
    the same name in one locale, then it fails.
  - Given a bundle without the name of a choice, then the parity test
    fails and names the key and the locale. Given a choice name that is
    empty or has more than 100 characters, then it fails.
  - Given a record in `pt-BR`, then the choice with the value `backend` of
    the option `area` is registered with its name from the `pt-BR` bundle
    and the value `backend`, and every other choice is registered with its
    `pt-BR` name and the same value as in `en`.
  - Given no record, then the bot replies, publishes and names tags in
    `en`, and its commands are global with the `en` names.
  - Given a record in `pt-BR`, then the commands of the guild have the
    `pt-BR` names, the list of global commands is empty, and no command has
    `name_localizations` or `description_localizations`.
  - Given a record in `pt-BR` and an interaction whose `locale` is `en-US`,
    then the reply comes from the `pt-BR` bundle. Given a record in `en` and
    an interaction whose `locale` is `pt-BR`, then it comes from the `en`
    bundle.
  - Given a record that changes from `pt-BR` to `en`, then the guild has
    only the `en` commands, the root `vacant` keeps its id, and an
    interaction of `/notificar` is answered with `command.unknown`.
  - Given Discord returns, after the overwrite, a command that the bot did
    not send, then the bot deletes it by its id.

### R-042 — Pinned guide post

- **Requirement:** The configured forum holds one guide post that explains
  how Vacant works. The bot writes it, pins it and keeps its text. A post
  of a forum is a thread, and its first message has the id of the thread
  ([Discord, Threads](https://docs.discord.com/developers/topics/threads)).
- **Content:** the title is the bundle key `guide.title`, at most 100 UTF-16
  code units, and the body is the key `guide.body`, at most 2000, in the
  recorded locale (R-018). The body explains, in this order:
  1. How jobs are collected and posted: the bot reads its sources on a
     schedule, keeps the jobs that pass the community policy and publishes
     each one once.
  2. The title of a post: posting language and scope, level, area, stack
     languages and company (R-007).
  3. The tags: area, work model and contract type (R-008).
  4. The notification filters: the six filters (including `locations` and
     what `brazil` and `international` mean), how they match, the muted
     sources, the choice about jobs with missing data and that a job with
     little data has no post and arrives with its source link (R-045), that
     the alert is a direct message, that nothing is sent until a filter is
     saved, and how to see and delete what is stored (R-037).
  5. The commands of members: `/notify set`, `/notify show`,
     `/notify clear` and `/jobs search`, each by its name in the recorded
     locale. Administrative commands are not listed.
- **Creation:** when the bot starts with a record of setup, after the tag
  renames of R-008 and before the first collection, and at the end of every
  `/vacant setup` that ends well. With no guide recorded for the configured
  forum, the bot creates one with Start Thread in Forum or Media Channel
  ([Discord](https://docs.discord.com/developers/resources/channel#start-thread-in-forum-or-media-channel))
  and records its thread id with the record of setup. A forum set up before
  this rule gets the guide at the first start, with no new setup. A stop
  between the creation and the record may leave one extra post, which a
  maintainer deletes.
- **Silence:** the guide sets `allowed_mentions` to `{"parse": []}` and the
  flags `SUPPRESS_EMBEDS` and `SUPPRESS_NOTIFICATIONS`
  ([Discord, Forum Thread Message Params](https://docs.discord.com/developers/resources/channel#start-thread-in-forum-or-media-channel-forum-and-media-thread-message-params-object)).
  An edit sets `allowed_mentions` to the same value.
- **Pin:** the bot sets the `PINNED` flag (`1 << 1`) of the guide
  ([Discord, Channel Flags](https://docs.discord.com/developers/resources/channel#channel-object-channel-flags)),
  with the Manage Threads permission that R-040 already requires. At the
  moments of "Creation", a recorded guide that is not pinned is pinned
  again.
- **Another pinned post:** the bot never unpins or changes a post that is
  not its guide. When Discord refuses the pin with JSON error code `30047`
  ([Discord, JSON Error Codes](https://docs.discord.com/developers/topics/opcodes-and-status-codes#json)),
  the guide stays published and unpinned, the log says so at level warn,
  and each later start or setup tries to pin it again. A maintainer frees
  the pin by hand.
- **Update:** the comparison does not read the message of the guide. After
  the bot creates or edits the guide, it records a hash of the title and
  body it sent with the record of setup. At the moments of "Creation", when
  the hash of the title and body
  of the bundle in the recorded locale differs from the recorded one, the
  bot edits the post. A new text and a change of locale are both covered.
  When the hashes are equal, nothing is edited. An archived guide is
  unarchived before it is edited or pinned
  ([Discord, Threads](https://docs.discord.com/developers/topics/threads)).
- **Deleted guide or new forum:** when Discord answers that the recorded
  guide does not exist (JSON error code `10003`), or setup chose another
  forum, the bot creates a guide in the configured forum and records it. A
  guide left in the former forum is not touched.
- **Deleted starter message:** when an edit answers JSON error code `10008`
  ([Discord, JSON Error Codes](https://docs.discord.com/developers/topics/opcodes-and-status-codes#json)),
  the thread exists and its first message was deleted. The bot creates a
  new guide.
- **Optional read:** Read Message History is optional: setup does not
  require it or report it as missing. When the bot has it on the forum, at
  the moments of "Creation" it reads the message of the recorded guide with
  Get Channel Message
  ([Discord](https://docs.discord.com/developers/resources/message#get-channel-message)),
  and when the answer is `10008`, it creates a new guide, also when the
  hashes are equal. The read serves no other purpose: the hash still decides
  the edits. Without the permission, the bot does not read the message,
  nothing fails, and a deleted message is noticed only when an edit answers
  `10008`.
- **Former guide in the same forum:** before the bot replaces its own guide
  in the same forum, it unpins the former one. When the unpin fails, the bot
  creates no new guide, keeps the record and tries again at the next start
  or setup.
- **Not a job:** the guide has no tag and is not stored as a job. It queues
  no direct message (R-037), gives no log entry (R-041), is not returned by
  `/jobs search` and is never closed or deleted by R-040.
- **Failure:** no failure of the guide stops the start, fails setup or
  delays collection or publication. It is logged at level warn with the
  Discord status and error code and no token, and the next start or setup
  tries again. A forum that requires a tag on every post refuses the guide
  with JSON error code `40067`; the bot does not change that setting.
- **Acceptance:**
  - Given a configured forum with no guide, when the bot starts, then it
    creates one post with the title and body of the bundle, pins it and
    records its thread id and the hash of its text.
  - Given each locale, then the body explains the five subjects of
    "Content" in order, names the member commands of that locale and no
    administrative command, and both texts are inside their limits.
  - Given no record of setup, then no guide is created. Given a setup that
    ends well, then the guide exists when it returns, with no restart.
  - Given a recorded guide whose message exists and whose hash matches the
    bundle, when the bot restarts or setup runs again, then no post is
    created or edited.
  - Given a changed text or locale, then the same post is edited, keeps its
    thread id and the new hash is recorded.
  - Given the creation or the edit of the guide, then nobody is mentioned
    or notified and no link has a preview.
  - Given a forum with another pinned post, then that post keeps its pin,
    the guide is published unpinned and the log names `30047`. Given that
    the pin is later free, when the bot starts, then the guide is pinned.
  - Given an archived guide with an outdated text, then it is unarchived,
    edited and pinned.
  - Given a recorded guide that was deleted, or a setup with another forum,
    then one new guide is created in the configured forum and recorded.
  - Given a changed text and a recorded guide whose starter message was
    deleted, when the edit answers `10008`, then one new guide is created,
    pinned and recorded.
  - Given a bot with Read Message History on the forum and a recorded guide
    whose message was deleted, with the text unchanged, when the bot starts
    or setup runs, then the former guide is unpinned and one new guide is
    created, pinned and recorded.
  - Given a bot without Read Message History on the forum and the same
    guide, when the bot starts or setup runs, then no message is read, no
    post is created or edited, nothing fails and setup does not name the
    permission as missing.
  - Given a pinned guide that the bot replaces in the same forum, then the
    former one is unpinned before the new one is created, and the new one is
    pinned. Given that the unpin fails, then no new guide is created, the
    record is unchanged and the next start tries again.
  - Given the guide, then it has no tag, queues no direct message, gives no
    log entry, is in no search result and no action of R-040 touches it.
  - Given a Discord error on the guide, or a forum that requires a tag,
    then setup still ends well, jobs are collected and published as before
    and the next start tries again.

### R-045 — Jobs with missing data

- **Requirement:** A job has missing data when its contract type, level,
  work model or location is not informed (R-001 of
  `specs/003-job-model/spec.md`). A salary of kind `none` alone is not
  missing data here; it counts only in the order of the jobs.
- **Member choice:** the menu `include_missing_data` of `/notify set`
  (R-037) says whether the member receives jobs with missing data. It is on
  by default, also for the members saved before this rule. When it is on, a
  field that is not informed passes the filter of that field, as
  `include_no_stack` does for stacks, so a member who filters by level
  `senior` also receives a job with no level. When it is off, the member
  receives no job with missing data. `/jobs search` has the same option with
  the same meaning, for that search only (R-014 of
  `specs/006-search-jobs/spec.md`).
- **Forum minimum:** the forum is shared and cannot be filtered per member,
  so a job is posted only when it has title, company, link and at least two
  of contract type, level, work model and location.
- **Below the minimum:** the job is stored as `listed` (R-009 of
  `specs/003-job-model/spec.md`) and no post is created. Notifications and
  search offer it with its source link. It uses a place of the cap per run
  (R-010 of `specs/005-collect-jobs/spec.md`), so it is `listed` only when a
  run chooses it, and until then it is `pending`. When it is gone no post
  action runs.
- **Existing data:** the migration keeps every stored job and filter, and
  no job already stored changes its state.
- **Acceptance:**
  - Given a job with title, company, link, a level and a work model, then
    it is posted to the forum.
  - Given a job with only a level of the four, then no post is created, it
    is `listed`, a matching member gets a direct message with its source
    link and a search returns it with that link.
  - Given a member who filters by level `senior` with the option on, then a
    job with no level that matches the other filters reaches them; with the
    option off, then no job with missing data does.
  - Given a member saved before this rule, then the option is on.
  - Given an existing database, then the migration keeps every stored job
    and filter.

### R-046 — Notification counts

- **Requirement:** The bot records, for each day, how many members have at
  least one saved filter value and how many notifications were queued,
  delivered and refused because direct messages are closed (`50007`). A day
  is a UTC calendar day of the injected clock. A notification is a direct
  message about a job; the confirmation message of `/notify set` is not
  counted. Each notification count is added when its event happens. The
  member count is taken when the day is closed.
- **Summary:** when a day has ended, the log forum of R-041 gets one
  summary of its four counts, as a message in one post titled with the
  bundle key `log.summary.title`, with the silence rules of R-041. A day that
  ended while the bot was stopped, and that has recorded counts, gets its
  summary at the next start. A summary that cannot be sent is not sent
  again, and its counts stay stored.
- **Privacy:** the stored counts and the summary hold no user id and no
  other data of a member.
- **Existing data:** the migration keeps every stored job and filter.
- **Acceptance:**
  - Given a day with two members with filters, three notifications queued,
    two delivered and one refused, when the day ends, then one summary shows
    2, 3, 2 and 1.
  - Given a member who only muted sources, then they are not in the member
    count.
  - Given a restart after a summary was sent, then it is not sent again.
  - Given no log forum, then the counts are still recorded and nothing else
    fails.
  - Given the stored counts and the summary, then they hold no user id.

## 3. Decisions

- Q4 (2026-11-30, changed 2026-12-15): repository text is English; the
  bot speaks the locale recorded by `/vacant setup`, English until then,
  and the bundles are ready for Spanish (R-018).
- Decided by the maintainer (2026-12-15): every command, with its
  subcommands, options and descriptions, follows the recorded locale and
  never the language of the Discord client; the bot registers its commands
  for the guild and registers them again on a change of locale; the search
  command is `/jobs search` in `en` and `/vagas buscar` in `pt-BR`, and the
  notification command is `/notify` in `en` and `/notificar` in `pt-BR`
  (R-018, R-037, R-014 of `specs/006-search-jobs/spec.md`); the root
  `vacant` keeps its name in every locale, as the name of the product, and
  only its subcommands and options are translated, with the `pt-BR` names
  of R-015; the `pt-BR` names of the subcommands and options of
  `/notificar` (R-037); names without accented letters (R-018); global
  commands in `en` before the first setup, replaced by guild commands when
  setup ends well (R-018).
- Decided by the maintainer: the emoji table of R-008, and the rule that
  setup sets an emoji only on a tag it creates or finds without one and
  never replaces an emoji already set.
- Decided by the maintainer: the forum and the locale are chosen by
  `/vacant setup` and kept in storage, and the environment holds only the
  token (R-008, R-016 of `specs/002-foundations/spec.md`); notification
  roles are replaced by personal notification filters sent by direct
  message, with filters for stacks, areas, levels, work models, contract
  types and locations (`brazil` and `international`, derived from the
  stored job location), OR inside a filter, AND between filters, empty
  filters matching anything, no saved filter receiving nothing,
  `include_no_stack` on by default, one DM per matching job with the
  forum post link, member view/delete, `/notify` subcommands (`set`,
  `show`, `clear` in `en`; `definir`, `ver`, `limpar` in `pt-BR`) with
  multi-select String Select menus (in one message since v0.2.0, below)
  and optional `include_no_stack`, confirmation DM on first save, durable
  DM queue in storage, only Discord user id, filters and pending deliveries
  stored, no user id in logs, removal of
  role mentions, `/vacant roles` and recorded roles, and existing members
  keeping saved filters with `locations` empty (R-037).
- Decided by the maintainer: one guild per bot; no collection before
  the first setup; the rename of tags on a change of locale; the forum
  the bot creates is closed to posts by everyone but the bot.
- Decided by the maintainer: a Discord channel records why each job was
  published or rejected; only administrators see it; it notifies nobody,
  with no mention, notification or link preview; each entry has the job
  link, the apply link, the result and its reason, company, level, area,
  contract, work model, salary, country and posting language, with unknown
  values shown as unknown; a rejection that repeats in later runs is logged
  once; `/vacant setup` creates the log channel and a configured server runs
  it again; setup ends well when the channel cannot be created; waiting and
  failed entries are not stored or sent again (R-041).
- Changed for v0.2.0: `/notify set` is one Components V2 message (R-037);
  posts are Components V2 messages whose summary uses the room left (R-007);
  the log is a forum with one post per source and one message per job
  (R-041); members can mute sources (R-037); a direct message shows the
  filters that matched when it was queued and is one Container, which
  separates it from the next (R-037); jobs with missing data have a
  member choice and a forum minimum (R-045); notifications are counted per
  day (R-046); the data, ai and dba areas share the 20 tags (R-008).
- Decided by the maintainer (2026-12-22): the pinned guide post; a post
  pinned by someone else is never unpinned, and the guide stays unpinned
  until the pin is free; a deleted or unpinned guide is restored at the next
  start or setup; a forum that requires a tag gets no guide; a forum already
  in production gets the guide at the first start (R-042).

## 4. Decisions as ADRs

- ADR-004: Discord library or none.
- ADR-006: storage. It must hold the record of setup, the member
  notification filter records and the pending DM deliveries (R-008,
  R-037).
- ADR-005: forum tags and post limits (verified against Discord's
  documentation).

## 5. Contracts

- `contracts/messages/`: the locale bundles (`en` default, `pt-BR`; room
  for `es`). Accented text lives only here. R-008, R-018 and R-037 add the
  keys `forum.name`, `command.setup.needed`, `command.setup.other_guild`,
  `command.setup.forum_refused`, `command.setup.commands_failed`,
  `command.notify.saved`, `command.notify.cleared`,
  `command.notify.empty`, `command.notify.show`,
  `command.notify.dm_blocked`, `command.notify.confirm_dm`,
  `command.notify.menu.locations`, `command.notify.locations_prompt`,
  `command.notify.location.brazil`, `command.notify.location.international`
  and `dm.job_alert`, while `role.level.<value>` stays in the bundles as
  the level display names used by post titles and bodies after roles go,
  with the names and the descriptions of every command, subcommand and
  option, and the name of every choice, keyed by its value; they enter the
  bundles with the code that uses them. R-041 adds `log.forum.name`,
  `log.post.intro`, `log.reason.<code>`, `log.unknown`,
  `command.setup.log_missing`, `command.setup.log_refused` and the labels
  and result words of an entry under `log.`. R-042 adds `guide.title` and
  `guide.body`. For v0.2.0, R-007 adds `post.unknown`, R-008 adds
  `post.tag.shared.operations`, `post.tag.area.data`, `post.tag.area.ai` and
  `post.tag.area.dba`, R-037 adds the texts of the muted sources menu and
  `command.notify.muted_only`, and
  R-046 adds `log.summary.title` and the labels of the summary. They enter
  the bundles with the code that uses them.
- `contracts/tag-emoji.yaml`: the emoji of each forum tag, by bundle key, as
  an ASCII code point (R-008). It does not depend on the locale.
