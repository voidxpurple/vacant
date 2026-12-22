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
  is at most 100 UTF-16 code units. When the job has no stack, `<languages>`
  and its preceding ` · ` are omitted:
  `[<language> · <scope>] <level> · <area> | <company>`. Level and area
  use their bundle display names (R-018), not the catalog values. When the
  post has recorded notification roles (R-037), the role mention line is
  the first line of the body, before the first block. The body has five
  blocks separated by a blank line:
  1. Role (the job title) and company.
  2. Level, area, contract, work model and salary.
  3. Location, posting language, stack and publication date. A job with a
     `language-warning` (R-005) shows the warning line from the bundle
     right after the stack field.
  4. Short summary.
  5. Links: an apply link and a source link.
  The field labels and the catalog values (level, area, contract, work
  model, salary period, location and posting language) come from the
  locale bundle of the bot (R-018); the job title, company, stack,
  summary and URLs come from the job. The length of each field is bounded
  by R-001 of `specs/003-job-model/spec.md`.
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
  R-001. When the body exceeds 2000 UTF-16 code units, only the short
  summary is truncated first, ending with `…`. If the body is still too
  long without the summary, the stack list is truncated, keeping whole
  items. The role mention line, earlier fields and the links block are
  never truncated.
- **Links and previews:** The links block holds an apply link and a source
  link with short labels from the bundle. The source link keeps the name
  of the source, which some terms require (ADR-014). When the job has no
  apply link, the apply link shows the source URL. Every post shows no
  link preview. Posts already published keep their text.
- **Acceptance:**
  - Given any accepted job, then a golden test shows the same structure, a
    title of at most 100 UTF-16 code units, a body inside the 2000 UTF-16
    code unit limit that ADR-005 records for Discord, and no link preview on
    the post.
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
  - Given any accepted job, then the body holds the role mention line first
    when recorded, then five blocks separated by a blank line: role and
    company; level, area, contract, work model and salary; location,
    posting language, stack and publication date; summary; apply link and
    source link.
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
  - Given a job whose body passes 2000 UTF-16 code units, then the summary
    is truncated with `…` first, then stack items if needed, and the apply
    link and source link stay whole.

### R-008 — Forum tags

- **Requirement:** A forum channel allows at most 20 tags and a post at most
  5. Vacant uses 20: 14 areas, 3 work models and 3 contract types
  (`employee`, `contractor`, `internship`), so no slot is free. The level
  lives in the title. The bot creates missing tags idempotently and never
  deletes a tag that has posts. The sync never deletes any tag: it keeps and
  reports every tag outside the 20, and when the 20 plus the kept tags would
  pass 20 it fails before changing anything and names the extra tags.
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
  - `devops`: `U+1F680` rocket, shipping and deploying.
  - `cloud`: `U+26C5` sun behind cloud.
  - `infra-sre`: `U+1F9F1` brick, the base everything runs on.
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
      Links to publish, Manage Channels for the tags (R-008), Manage
      Threads for the posts of gone jobs (R-040) and Mention Everyone for
      the role mentions (R-037) allowed.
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
  check that fails changes nothing and records nothing. When setup ends
  well, the bot records the guild id, the forum id and the locale, and
  then registers the commands for that guild in the recorded locale
  ("Registration" of R-018). When that registration fails, setup answers
  with the text of `command.setup.commands_failed`, which names the
  Discord error, and keeps the record; the next start or the next setup
  registers the commands again.
- **Where the choice is kept:** the record of setup is kept in the storage
  of R-013 of `specs/005-collect-jobs/spec.md`, next to the jobs, so it
  survives a restart, like the published jobs. The engine of that storage
  is not decided: ADR-006 decides it, and ADR-006 must cover this record
  and the role records of R-037. Until ADR-006 is accepted, this rule is
  not built.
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
  and the edits of R-040 use the new locale. The names of the roles of
  R-037 follow the locale in the same way, and so do the names and the
  descriptions of the commands, which setup registers again (R-018).
- **Acceptance:**
  - Given an empty forum, when `/vacant setup` runs twice, then the forum
    has exactly 20 tags. Given a job, then its post has at most 4 tags.
  - Given a forum with the 19 tags of the old catalog, when setup runs,
    then it changes nothing and names the tags `CLT` and `PJ`. Given the
    same forum after a maintainer removed those two, when setup runs, then
    the forum has exactly 20 tags.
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
    Links, Manage Channels, Manage Threads and Mention Everyone.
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
  - Given no record, when a member runs `/vacant preview`, `/vacant roles`
    or `/notify`, then the answer is the text of `command.setup.needed`,
    seen only by that member, and nothing changes. Given no record, when
    a collection would run, then nothing is collected or published.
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

### R-037 — Notification roles

- **Requirement:** The guild may have one notification role per area (14)
  and one per level (6), 20 roles at most. The bot creates, renames and
  deletes these roles; no setting holds a role id (R-016 of
  `specs/002-foundations/spec.md`). Each role the bot creates is recorded
  in the storage of R-008 ("Where the choice is kept") with its kind
  (`area` or `level`), its catalog value and its id. A value with no
  recorded role has no role for the bot.
- **Only its own roles:** the bot renames, deletes, gives or takes away
  only a role that it created and recorded. It never changes another role
  of the guild, even one with the same name as a notification role. A
  recorded role that Discord no longer has is dropped from the record.
- **Commands:**
  - `/vacant roles setup` creates each missing role of the 20 and records
    it, and sets the name of each recorded role to its bundle name in the
    recorded locale (keys `role.area.<value>` and `role.level.<value>`).
    It is idempotent: a second run changes nothing. It creates each role
    with `permissions` `"0"`, `hoist` false and `mentionable` false, so
    the role grants nothing and members cannot ping it.
  - `/vacant roles delete` deletes every recorded role and drops it from
    the record. Posts published later mention no role.
  - Both are administrative commands (R-015). A change of locale by
    `/vacant setup` renames the recorded roles in the same way (R-008).
- **Mentions:** a post mentions the recorded role of its area and the
  recorded role of its level, in one line at the start of the body, before
  the first field. The message sets `allowed_mentions` to exactly the roles
  it mentions and sets the other parse kinds (users, `@everyone`, `@here`)
  to none, and the bot never parses a mention from the text of a source.
  A post with no recorded role has no mention line and an empty
  `allowed_mentions`. A role that is not mentionable notifies its members
  only when the bot has the Mention Everyone permission
  ([Discord, Allowed Mentions Object](https://docs.discord.com/developers/resources/message#allowed-mentions-object)),
  so the bot needs Mention Everyone in the forum. It cannot ping
  `@everyone` or `@here` with it, because `allowed_mentions` never allows
  them.
- **How a member gets a role:** both ways are allowed.
  - The community features of Discord: an administrator sets them up in
    the server settings, for example an onboarding question whose options
    give roles to the member who picks them
    ([Discord, Guild Onboarding, Prompt Option Structure](https://docs.discord.com/developers/resources/guild#guild-onboarding-object-prompt-option-structure)).
    The bot takes no part; it only provides ordinary roles.
  - The member command `/notify`, with the subcommands `add` and `remove`,
    each with two optional string options: `area`, with the 14 areas as
    choices, and `level`, with the 6 levels as choices. At least one is
    given. Its names follow the recorded locale (R-018): in `en`
    `/notify add` and `/notify remove`, with the options `area` and
    `level`; in `pt-BR` `/notificar adicionar` and `/notificar remover`,
    with the options `area` and `nivel`. `add` gives the member the
    recorded roles of the chosen values and `remove` takes them away. Any
    member can run it: it is not under `/vacant` and its registration sets
    no `default_member_permissions`.
    The answer is seen only by that member, with the text of
    `command.notify.done`, or of `command.notify.missing` when a chosen
    value has no recorded role, in which case nothing changes.
- **Permissions and position:** the bot needs the Manage Roles permission
  in the guild, which creating, editing and deleting a role and giving or
  taking a role from a member all require
  ([Discord, Create Guild Role](https://docs.discord.com/developers/resources/guild#create-guild-role);
  [Discord, Add Guild Member Role](https://docs.discord.com/developers/resources/guild#add-guild-member-role)).
  A bot can only edit and give roles below its own highest role
  ([Discord, Permission Hierarchy](https://docs.discord.com/developers/topics/permissions#permission-hierarchy)),
  so the role of the bot sits above the 20 roles it manages and below the
  roles of the administrators; an administrator places it, the bot never
  moves a role. `/vacant setup` and `/vacant roles setup` report Manage
  Roles and Mention Everyone as missing like every other permission
  (`command.setup.missing`) and change nothing. `/vacant roles setup` also
  names, with the text of `command.roles.too_high`, each recorded role that
  is not below the highest role of the bot, and changes nothing. A guild
  holds at most 250 roles
  ([Discord, JSON Error Codes, 30005](https://docs.discord.com/developers/topics/opcodes-and-status-codes#json-json-error-codes)):
  when Discord refuses a role for that limit, the command names the error,
  keeps the roles already created and recorded, and a second run goes on.
- **Acceptance:**
  - Given recorded roles of `backend` and `senior`, when a backend senior
    job is published, then the body starts with the mention of both roles
    and `allowed_mentions` lists exactly those two role ids.
  - Given only the recorded role of `backend`, then the post mentions that
    role and `allowed_mentions` lists exactly it.
  - Given no recorded role, then the post has no mention line and
    `allowed_mentions` is empty.
  - Given a company name or a summary that holds `@everyone` or a role
    mention, then nobody is pinged, because `allowed_mentions` lists only
    the recorded roles of the job.
  - Given a guild with no notification role, when `/vacant roles setup`
    runs twice, then the guild has exactly 20 new roles, each recorded,
    each with `permissions` `"0"`, `hoist` false and `mentionable` false,
    and the second run makes no request that creates or edits a role.
  - Given a guild with a role named `backend` that the bot did not create,
    when `/vacant roles setup` runs, then that role is unchanged and the
    bot creates and records its own role for `backend`.
  - Given recorded roles, when `/vacant roles delete` runs, then every
    recorded role is deleted, the record holds no role and no other role
    of the guild is touched.
  - Given a recorded role deleted by hand, when `/vacant roles setup` runs,
    then the bot drops it from the record, creates a new one and records
    it.
  - Given recorded roles in `pt-BR`, when `/vacant setup` runs with `en`,
    then each recorded role keeps its id and has its `en` name.
  - Given a bot without Manage Roles or without Mention Everyone, then
    `/vacant setup` and `/vacant roles setup` name the permission as
    missing and change nothing.
  - Given a recorded role at or above the highest role of the bot, then
    `/vacant roles setup` names it with `command.roles.too_high` and changes
    nothing.
  - Given a member who runs `/notify add` with `area` `backend` and
    `level` `senior`, then the member has both recorded roles and the
    answer is seen only by that member. Given `/notify remove` with the
    same options, then the member has neither.
  - Given `/notify add` with a value that has no recorded role, then the
    answer is the text of `command.notify.missing` and the member's roles
    are unchanged.
  - Given the registration of `/notify`, then it has no
    `default_member_permissions`, its options `area` and `level` are string
    options whose choice values are exactly the 14 area values and the 6
    level values of the catalogs, it has no
    role option, and a member without Administrator can run it.
  - Given a record in `pt-BR`, then the command is registered as
    `/notificar` with the subcommands `adicionar` and `remover`, each with
    the options `area` and `nivel`. Given a record in `en`, then it is
    `/notify` with `add` and `remove`, each with `area` and `level`.

### R-038 — Publication order of a run

- **Requirement:** When a collection run yields several new jobs, they are
  published by salary kind: every `fixed` salary first, then every `range`,
  then every salary of kind `none`. Inside a kind, jobs keep the order in
  which the run yielded them. The run yields first the jobs the source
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
  of the source is posted first.

### R-040 — The post of a job that is gone

- **Requirement:** When a job becomes gone (R-039 of
  `specs/005-collect-jobs/spec.md`) and has a post, the bot does the one
  action its source declared. A post of a job that is not gone is never
  touched, and an action never pings: every edit sets `allowed_mentions` to
  none, whatever roles are recorded (R-037).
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
    rest of the body, its limit of 2000, its link-preview suppression and
    its truncation rules are those of R-007 and ADR-005, and the apply link
    and source link are never cut.
  - The order in the body of a closed post is: the notice line, then the
    role mention line of R-037 when the job has one, then the first block of
    R-007.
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
    notice line, the golden body is at most 2000 units, it has no link
    preview and its apply link and source link are whole.
  - Given a gone job with the action close whose post had a role mention
    line, then the body starts with the notice line, the mention line comes
    second and the first block comes third, and nobody is pinged.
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

### R-015 — Command permissions

- **Requirement:** Administrative commands (`/vacant ...`) are limited to the
  members who have the Administrator permission in the guild. The owner of
  the guild counts as an administrator. Any administrator can run
  `/vacant setup`. The limit needs no configured role id and no gateway
  intent. The administrative commands are `/vacant setup`,
  `/vacant preview`, `/vacant roles setup` and `/vacant roles delete`.
- **Names by locale:** the names of the administrative commands follow the
  recorded locale like every command (R-018). The root `vacant` is the
  name of the product and is the same in both locales; its subcommands and
  options are translated:
  - `en` `/vacant setup` with the options `forum` and `locale`; `pt-BR`
    `/vacant configurar` with the options `forum` and `idioma`.
  - `en` `/vacant preview`; `pt-BR` `/vacant previa`.
  - `en` `/vacant roles setup`; `pt-BR` `/vacant cargos configurar`.
  - `en` `/vacant roles delete`; `pt-BR` `/vacant cargos apagar`.
  The rest of this spec names the commands by their `en` names.
- **Member command:** `/notify` (R-037) is not administrative: any member
  of the guild can run it, and the bot does not check the Administrator
  bit for it. It changes only the notification roles of the member who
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
    subcommands are `configurar`, `previa` and the group `cargos` with
    `configurar` and `apagar`, and `configurar` has the options `forum` and
    `idioma`. Given a record in `en` or no record, then they are `setup`,
    `preview` and the group `roles` with `setup` and `delete`, and `setup`
    has the options `forum` and `locale`.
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
    runs `/vacant roles setup` or `/vacant roles delete`, then the answer
    is the text of `command.refused` and no role changes. When the same
    member runs `/notify add`, then the command runs for that member only.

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
  each choice: the 14 areas, the 6 levels, the work models and the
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
  - Given no record, then the bot replies, publishes and names tags and
    roles in `en`, and its commands are global with the `en` names.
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
- Pending maintainer approval: the emoji table of R-008, and the rule that
  setup sets an emoji only on a tag it creates or finds without one and
  never replaces an emoji already set.
- Decided by the maintainer: the forum and the locale are chosen by
  `/vacant setup` and kept in storage, and the environment holds only the
  token (R-008, R-016 of `specs/002-foundations/spec.md`); the bot
  creates, renames and deletes the notification roles; a member gets a
  role by the community features of Discord or by a command of the bot
  (R-037).
- Pending maintainer approval: the names `/vacant roles setup` and
  `/vacant roles delete`; the rule that the bot changes only
  a role it created and recorded; roles created not mentionable, with
  Mention Everyone for the bot; one guild per bot; no collection before
  the first setup; the rename of tags and roles on a change of locale; the
  forum the bot creates is closed to posts by everyone but the bot.

## 4. Decisions as ADRs

- ADR-004: Discord library or none.
- ADR-006: storage. It must hold the record of setup and the role records
  (R-008, R-037).
- ADR-005: forum tags and post limits (verified against Discord's
  documentation).

## 5. Contracts

- `contracts/messages/`: the locale bundles (`en` default, `pt-BR`; room
  for `es`). Accented text lives only here. R-008, R-018 and R-037 add the
  keys `forum.name`, `command.setup.needed`, `command.setup.other_guild`,
  `command.setup.forum_refused`, `command.setup.commands_failed`,
  `command.roles.too_high`,
  `command.notify.done`, `command.notify.missing`, `role.area.<value>` and
  `role.level.<value>`,
  with the names and the descriptions of every command, subcommand and
  option, and the name of every choice, keyed by its value; they enter the
  bundles with the code that uses them.
- `contracts/tag-emoji.yaml`: the emoji of each forum tag, by bundle key, as
  an ASCII code point (R-008). It does not depend on the locale.
