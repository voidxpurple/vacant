# Discord setup

Runbook to create the Discord application, the bot, the forum channel that
Vacant needs, to configure it and to start it on a test
server (R-016 in `specs/002-foundations/spec.md`; R-008, R-015, R-018 and
R-040 in `specs/004-publish-jobs/spec.md`), and what the bot needs to manage
and mention the notification roles (R-037, section 8). It does not cover
hosting (ADR-017).

Panel and menu names are checked against the official documentation. Each
name that could not be checked is marked "not verified" and listed in the
section "Names checked against the documentation".

Do the steps in a throwaway server first, then repeat them in the real one.
Never paste a real token, a client secret or a real id into the repository,
an issue, a pull request or a log (ER-009).

## What you need

- A Discord account with two-factor authentication on.
- A Discord server (guild) where you have the Administrator permission (the
  server owner counts as an administrator).
- The Community feature on that server, because forum channels exist only in
  community servers. Turn it on in Server Settings, Enable Community.

## 1. Create the application and the bot

1. Open the [Developer Portal][portal] and choose Create, at the top
   right next to your avatar. Name it
   `Vacant` (or `Vacant Dev` for the throwaway server) and accept the terms.
2. Open the Bot page. The bot user is created with the application.
3. Choose Reset Token and copy the token once. Store it only in the secret
   store of the host or in your local, untracked environment as
   `DISCORD_TOKEN` (R-016). Discord shows it only once; if you lose it, reset
   it again.
4. Keep Public Bot off unless a maintainer decides otherwise, so that nobody
   else can add the bot to another server.
5. If the token ever appears in a commit, a log or a chat, reset it at once
   in the same page. The old token stops working.

The bot reads its Application ID from Discord when it starts
(`GET /applications/@me`, [get current application][getapp]), so there is no
Application ID to copy or set in the environment (R-016). The General
Information page also shows a Public Key, which the bot does not use.

## 2. Gateway intents

Leave all three privileged intents off: Presence, Server Members and Message
Content. Vacant publishes posts and answers slash commands. Slash commands
arrive as interactions, which need no intent, and the bot never reads
messages or member lists. A privileged intent that the bot passes without
being enabled in the portal closes the connection. Discord says to enable a
privileged intent only if the app requires it to function, and the bot does
not ([gateway intents][intents]).

Non-privileged intents have no switch in the portal.

## 3. Invite the bot with the right scopes and permissions

Open OAuth2, then URL Generator. Select the scopes `bot` and
`applications.commands`. The second one lets the bot register slash commands
([OAuth2 scopes][oauth]).

Select only these bot permissions ([permissions][perms]):

- **View Channel.** The bot must see the forum channel to post in it.
- **Send Messages.** Discord requires it to create a post in a forum, and
  `Create Public Threads` is ignored for that call
  ([start thread in forum][forum]).
- **Send Messages in Threads.** Send Messages is not inherited by threads,
  so the bot needs this one to write inside a post it created.
- **Embed Links.** The post body carries the apply link and the source
  link, and members read them as link previews.
- **Manage Channels.** The bot needs it in the server to create the forum
  channel when `/vacant setup` runs without the `forum` option, and in the
  forum to create or rename the 20 tags (R-008,
  [create guild channel][createchan], [modify channel][modchan]).
- **Manage Threads.** The bot edits, closes, locks and deletes the posts of
  jobs that are gone (R-040). Discord requires it to set a post archived or
  locked and to delete a post, and only holders of it can unarchive a locked
  post, so without it the bot cannot edit a post it has already locked
  ([modify channel][modchan], [delete or close channel][delchan]). A job
  that is not gone never has its post touched.
- **Manage Roles.** Creating, editing and deleting a role all require it
  (R-037, [Create Guild Role][roles]). See section 8 for the role position
  that goes with it.
- **Mention Everyone.** A post mentions the role of its area and the role
  of its level, and the roles are not mentionable, so the bot needs this
  permission for the mention to notify the members (R-037, section 8).

Do not select Administrator, Manage Server or Manage Messages. The bot
needs none of them.

Open the generated URL, choose the server and confirm. Manage Channels is a
permission that Discord guards with two-factor authentication when the
server requires it, so the account that owns the application must have it
on.

When `/vacant setup` creates the forum (step 4), keep all permissions above
on the bot in the server so Discord allows the channel overwrites (R-008).
If you create the forum by hand and pass it to `forum`, you may instead
grant the six forum permissions and Mention Everyone only in that channel,
while keeping Manage Roles in the server.

## 4. Set up the forum channel and the language

After the bot starts (section 6), an administrator runs `/vacant setup` in
the server (R-008). Before that first setup, there is no setup record: the
bot speaks `en`, collects and publishes nothing, and any other command
answers that the bot is not set up yet.

`/vacant setup` takes two optional options:

1. `forum`: an existing channel of type Forum. When omitted and no forum is
   recorded yet, the bot creates a Forum channel named `vacant-jobs` in
   `en` (`vagas-vacant` in `pt-BR`). It sets overwrites so `@everyone` can
   view the channel without creating posts or replying in threads, and the
   bot role gets the seven permissions of step 3 that apply to a channel
   (all except Manage Roles). Creating the forum requires the Community
   feature on the server ([guild features][features]) and Manage Channels
   (plus the other six overwrites) in the server; if Community is off,
   Discord refuses and setup changes nothing.
2. `locale` (`idioma` in `pt-BR`): `English` (`en`) or
   `Brazilian Portuguese` (`pt-BR`). When omitted, setup keeps the recorded
   locale, or uses `en` on the first run.

Setup checks the six forum permissions of step 3 (View Channel, Send
Messages, Send Messages in Threads, Embed Links, Manage Channels and
Manage Threads), creates the 20 missing tags (14 areas, 3 work models and
3 contract types) with their emojis without touching extra tags or
existing emojis, saves one record (server, forum and locale), and registers
the commands for that server in the chosen locale. Running setup again keeps
exactly 20 tags.

If you prefer to create the forum by hand first:

1. Create a channel of type Forum, for example `jobs`.
2. In its permissions, give the bot role the seven permissions of step 3
   that apply to a channel (all but Manage Roles), and let `@everyone` view
   the forum with Send Messages and Send Messages in Threads off, so only
   the bot publishes jobs.
3. Leave the tag list empty and leave Require Tag off. A post carries at
   most 4 tags (R-008), and the level lives in the title.
4. Pass that channel to `/vacant setup` with the `forum` option.

To change the server language later, run `/vacant setup` with `locale` set
to `Brazilian Portuguese` (`pt-BR`), or `/vacant configurar` with `idioma`
set to `English` (`en`) when the bot is already in `pt-BR`. That renames
the 20 forum tags (keeping their ids, emojis and applied posts), renames
any recorded notification roles, and registers the commands in the new
locale while deleting the old-locale commands (R-008, R-018). Posts
already published keep their text.

The limits that shape the forum (20 tags per forum, 5 per post) are recorded
in ADR-005, with their sources.

## 5. Who can run the commands

Administrative commands (`/vacant ...`) are limited to the members who have
the Administrator permission in the server. The owner counts as an
administrator (R-015).

1. Create no role and set no id: the bot needs no configuration for this.
2. Discord offers `/vacant` only to administrators by default.
3. The bot checks the permission on every interaction. A member without the
   Administrator permission gets a refusal, and nothing changes, even when
   the settings of the server let that member see the command.

Command names follow the language of the server (`en` before the first
setup or when `en` is recorded, `pt-BR` when `pt-BR` is recorded, R-018);
only the root `vacant` keeps its name in every locale:

- Administrative commands (`en`): `/vacant setup`, `/vacant preview`,
  `/vacant roles setup`, `/vacant roles delete`.
- Administrative commands (`pt-BR`): `/vacant configurar`, `/vacant previa`,
  `/vacant cargos configurar`, `/vacant cargos apagar`.
- Member command (any member can run): `/notify add` and `/notify remove`
  (`en`), or `/notificar adicionar` and `/notificar remover` (`pt-BR`).

## 6. Configure and start the bot

The bot reads its configuration from environment variables when it starts
and stops with an error if a value is missing or invalid (R-016). Nothing is
read from a file, so keep secrets out of the repository: pass them in your
shell or in the secret store of the host.

### The keys

- `DISCORD_TOKEN`. Required. A secret: it is never printed, and an error
  message never repeats a value. Source: the token of step 1, shown once
  after Reset Token on the Bot page. This is the only Discord variable in
  the environment; there is no application id, forum id, locale or role id
  to set.
- `DATABASE_PATH`. Optional. Not a secret. The path of the SQLite file.
  Default: `vacant.db` in the working directory.
- `GONE_AFTER_MISSED_RUNS`. Optional. Not a secret. Positive integer (at
  least 1): consecutive successful runs of a source that miss a job before
  it is marked gone. Default: `3`.

The variables `DISCORD_APPLICATION_ID`, `DISCORD_FORUM_CHANNEL_ID`,
`MESSAGE_LOCALE` and `DISCORD_NOTIFY_ROLES` are no longer read. When any
of them is set, the bot starts and logs one `WARN` line
(`"msg":"removed variables are set and not used"`) naming the variables
without their values (R-016).

While there is no setup record, the bot speaks `en` and registers its
commands globally in `en`. With a setup record, it speaks the recorded
locale, registers its commands for that server at every start, and clears
any global commands (R-018).

There is no environment variable for job sources: a maintainer turns a source
on or off by changing its `Enabled` flag in `approvedSources` in
`cmd/vacant/collect.go`.

### What the bot prints when a key is wrong

The bot checks the configuration on startup, prints one line of JSON on
standard output for the first problem and exits with status 1:

- `DISCORD_TOKEN` missing or empty: `"msg":"invalid config"` with `"error"`
  equal to `config: variable DISCORD_TOKEN is required but missing`.
- `GONE_AFTER_MISSED_RUNS` not an integer of at least 1 (for example `0`,
  `-1` or `abc`): `"msg":"invalid config"` with `"error"` equal to
  `config: variable GONE_AFTER_MISSED_RUNS must be an integer of at least 1`.
- `DATABASE_PATH` cannot be opened or written:
  `"msg":"cannot open the database"` with `"variable":"DATABASE_PATH"` and an
  `error` field.
- `GET /applications/@me` fails at start with an invalid token or another
  4xx: `"msg":"bot failed"` with an `error` field naming
  `GET /applications/@me failed` and never the token.

A 429, a 5xx or a network error at start does not stop the bot. It logs
`"msg":"discord start step failed, waiting to try again"` with the `step` and
the `wait`, stays up, and tries again. `GET /health` answers 503 meanwhile.

### Run the bot locally

On a clean machine:

1. Install Go. The version is the `go` line of `go.mod`.

2. Install `make`.

3. Clone the repository and enter it:

   ```bash
   git clone https://github.com/voidxpurple/vacant.git
   cd vacant
   ```

4. Start the bot with `make run`. When `DISCORD_TOKEN` is not set in your
   environment, `make run` prompts for the token without echo and keeps it
   out of the shell history:

   ```bash
   make run
   ```

To run the bot in a container instead, install Docker with Compose and use
`make docker-run`. It builds the image, asks for the token the same way and
runs the bot in the foreground; `Ctrl+C` stops it and it does not restart.
The image holds the run-time files that the bot reads from its working
directory (`/app`): `config/lever-companies.yaml`,
`specs/003-job-model/contracts/aliases.yaml` and
`specs/003-job-model/contracts/language-policy.yaml`.

```bash
make docker-run
make docker-logs
make docker-down
```

`make docker-down` stops the container and keeps the data volume, so the
database survives. To delete the volume as well, run this by hand:

```bash
docker compose -f infra/compose.yaml -f infra/compose.local.yaml down -v
```

The first log line is `"msg":"bot starting"`, followed by
`"msg":"discord commands registered"`. `Ctrl+C` (or SIGTERM) stops it
cleanly with `"msg":"bot stopped"`. Without a setup record the bot speaks
`en`, so the replies match the quoted text of the checks below.

## 7. Check the result

Run this checklist in the throwaway server and tell a maintainer about any
gap. The first three items need no running bot; the rest need the bot
started as in section 6.

- [ ] The bot appears in the member list and is offline until it runs.
- [ ] The bot role has the permissions of step 3 and no others.
- [ ] `git grep` finds no token, no client secret and no real id in the
  repository.
- [ ] With `DISCORD_TOKEN` missing, the bot exits with status 1 and prints
  the `invalid config` line of section 6 that names `DISCORD_TOKEN`.
- [ ] With a removed variable such as `DISCORD_APPLICATION_ID` or
  `MESSAGE_LOCALE` set, the bot starts and logs
  `"msg":"removed variables are set and not used"` at `WARN` without its
  value.
- [ ] Before the first `/vacant setup`, running `/vacant preview` (or
  `/vacant roles setup` or `/notify add`) replies `The bot is not set up
  yet. An administrator must run the setup command first.` and changes
  nothing.
- [ ] After the bot starts, an administrator runs `/vacant setup` with no
  `forum` option in a Community server. The bot creates `vacant-jobs` where
  `@everyone` can view it and cannot create posts or reply in threads, and
  replies `Forum ready: 20 tags created, 20 in place.`; a second run
  creates no new forum and replies `Forum ready: 0 tags created, 20 in
  place.`, so the forum has exactly 20 tags.
- [ ] After `/vacant setup`, each of the 20 tags shows its emoji in the forum
  tag list. A tag that already had an emoji keeps it (R-008).
- [ ] With the forum already holding tags named `CLT` and `PJ`,
  `/vacant setup` replies `The forum would pass 20 tags. Nothing was changed.
  Remove these tags by hand and run the command again: CLT, PJ.` and
  changes nothing (R-008). After a maintainer deletes both tags, setup
  succeeds and the forum has 20 tags.
- [ ] A member without the Administrator permission runs `/vacant setup` and
  the reply is `Only administrators can use this command.`; nothing changes.
- [ ] With any of the six forum permissions of step 3 (`ViewChannel`,
  `SendMessages`, `SendMessagesInThreads`, `EmbedLinks`, `ManageChannels`,
  `ManageThreads`) removed from the forum, `/vacant setup` replies
  `The bot is missing these permissions in the forum: <names>. Nothing was
  changed.`
- [ ] `/vacant preview` shows a sample post in `en` and publishes nothing.
- [ ] An administrator runs `/vacant setup` with `locale` set to
  `Brazilian Portuguese` (`pt-BR`). The 20 forum tags are renamed to
  `pt-BR` and keep their emojis, any recorded notification roles are
  renamed to `pt-BR`, and the server commands become `/vacant configurar`,
  `/vacant previa`, `/vacant cargos configurar`, `/vacant cargos apagar`,
  `/notificar adicionar` and `/notificar remover` while `/notify` is gone.
  `/vacant previa` shows a sample post in Portuguese, and running
  `/vacant configurar` with `idioma` set to `English` (`en`) restores the
  `en` tags, roles and commands.
- [ ] With the role of the bot above where the new roles go,
  `/vacant roles setup` replies `Roles ready: 20 created, 0 renamed, 0
  dropped from the record, 20 in place.`; a second run creates and renames
  nothing. The 20 roles have no permission, are not shown apart and are not
  mentionable.
- [ ] With the role of the bot below a recorded role, `/vacant roles setup`
  names that role with `These roles are not below the highest role of the
  bot` and changes nothing.
- [ ] A role with the name of a notification role that the bot did not
  create is never changed or deleted by `/vacant roles setup` or
  `/vacant roles delete`.
- [ ] `/vacant roles delete` deletes the 20 recorded roles and no other
  role. After a role is deleted by hand, `/vacant roles setup` creates it
  again.

## 8. Notification roles

R-037 gives the guild up to 20 notification roles: one for each of the 14
areas and one for each of the 6 levels. The bot creates, renames and deletes
them, and only them: it never touches a role it did not create and record,
even one with the same name. Two commands, for administrators only:

- `/vacant roles setup` creates each missing role, records it and sets the
  name of each recorded role to its name in the recorded locale. It is
  idempotent. A recorded role that Discord no longer has is dropped from
  the record and created again. `pt-BR`: `/vacant cargos configurar`.
- `/vacant roles delete` deletes every recorded role and empties the
  record. `pt-BR`: `/vacant cargos apagar`.

Run `/vacant setup` first: both commands answer that the bot is not set up
before that.

The roles are created with no permission, not shown apart in the member
list and not mentionable, so they grant nothing and members cannot ping
them.

### What the bot needs

- **Manage Roles** in the server. Discord requires it to create, edit and
  delete a role ([Create Guild Role][roles]).
- **Mention Everyone** in the forum. The roles are not mentionable, and a
  role that is not mentionable notifies its members only when the bot has
  this permission (R-037, [allowed mentions][mentions]). The bot cannot
  ping `@everyone` or `@here` with it, because it never allows them.
- **A role above the 20 roles.** A bot can edit and give only roles below
  its own highest role ([permission hierarchy][hierarchy]), and Manage
  Roles does not change that. In Server Settings, Roles, drag the role of
  the bot above the notification roles and below the roles of the
  administrators. An administrator places it: the bot never moves a role.
  Because the 20 roles are created by the bot, create them first and then
  move the role of the bot if the command names roles that are too high.

### What the commands answer

- A missing permission: `/vacant roles setup` names Manage Roles or Mention
  Everyone like `/vacant setup` does and changes nothing.
- A recorded role not below the highest role of the bot: the reply names
  each such role and changes nothing. Move the role of the bot up and run
  the command again.
- The limit of 250 roles in a server: Discord refuses the new role with the
  error 30005 ([error codes][codes]). The reply says so, the roles already
  created stay recorded, and a second run goes on after roles are deleted
  by hand.
- A role deleted by hand: `/vacant roles delete` skips it and drops its
  record, and `/vacant roles setup` creates it again.

## Names checked against the documentation

Checked on 2026-12-13 against the pages in "Sources". The Developer Portal
and the Discord client are not public pages, so only what the documentation
names can be checked.

Verified:

- The Bot page and its Reset Token button, and the Application ID on the
  General Information page (getting started guide).
- The Installation page, Install Link, Default Install Settings and Guild
  Install, where the scopes `bot` and `applications.commands` are added and a
  Permissions menu appears for the bot scope (getting started guide).
- The permission `MANAGE_THREADS`, and the rules that setting a post
  archived or locked, unarchiving a locked post and deleting a thread need
  it (channel resource and permissions pages).
- The privileged intent Message Content (gateway page).

Verified on 2026-12-19: the permission hierarchy rules for a bot (edit and
give only roles below its highest role), the error codes 30005 and 10011
(permissions and status codes pages), and Server Settings, Enable Community
(Discord support).

Not verified:

- That Manage Roles is the permission that Create, Modify and Delete Guild
  Role require, and the rule that a role that is not mentionable notifies
  its members when the bot has Mention Everyone: the guild and message pages
  were read only in summary. The spec (R-037) states both.
- Where Discord places a role the bot creates: no page read says. Section 8
  does not depend on it, because the command checks the position.
- The OAuth2 page and its URL Generator, used in step 3: the documentation
  read describes the Installation page instead. Use whichever builds an
  invite link with the same scopes and permissions.
- The Public Bot switch of step 1: the documentation read names the
  application field `bot_public` ("when false, only the app owner can add the
  app to guilds"), not the label of the switch.
- The labels Presence, Server Members and Message Content of the intent
  switches in step 2: the documentation names the intents, not the labels.
- The labels of the permissions in the invite screen (View Channel, Send
  Messages, Send Messages in Threads, Embed Links, Manage Channels, Manage
  Threads, Manage Roles, Mention Everyone): the documentation gives the
  constants, such as `VIEW_CHANNEL` and `MANAGE_THREADS`, not the labels of
  the screen.
- The Create button of step 1, the Reset Token confirmation, and Roles under
  Server Settings (section 8).

## Sources

Accessed 2026-12-10, 2026-12-13, and 2026-12-19 for the pages added or
checked later.

- Discord developer documentation, Gateway and intents:
  <https://docs.discord.com/developers/events/gateway>
- OAuth2 and permissions:
  <https://docs.discord.com/developers/platform/oauth2-and-permissions>
- Permissions:
  <https://docs.discord.com/developers/topics/permissions>
- Channel resource (forum, tags, start thread, modify channel):
  <https://docs.discord.com/developers/resources/channel>
- Getting started guide:
  <https://docs.discord.com/developers/quick-start/getting-started>
- Application resource (`GET /applications/@me`):
  <https://docs.discord.com/developers/resources/application#get-current-application>
- Guild resource (create channel, create role, features):
  <https://docs.discord.com/developers/resources/guild>

[portal]: https://discord.com/developers/applications
[getapp]: https://docs.discord.com/developers/resources/application#get-current-application
[intents]: https://docs.discord.com/developers/events/gateway#privileged-intents
[oauth]: https://docs.discord.com/developers/platform/oauth2-and-permissions
[perms]: https://docs.discord.com/developers/topics/permissions
[forum]: https://docs.discord.com/developers/resources/channel#start-thread-in-forum-or-media-channel
[createchan]: https://docs.discord.com/developers/resources/guild#create-guild-channel
[modchan]: https://docs.discord.com/developers/resources/channel#modify-channel
[delchan]: https://docs.discord.com/developers/resources/channel
[features]: https://docs.discord.com/developers/resources/guild#guild-object-guild-features
[roles]: https://docs.discord.com/developers/resources/guild#create-guild-role
[hierarchy]: https://docs.discord.com/developers/topics/permissions#permission-hierarchy
[mentions]: https://docs.discord.com/developers/resources/message#allowed-mentions-object
[codes]: https://docs.discord.com/developers/topics/opcodes-and-status-codes#json-json-error-codes
