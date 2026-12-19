# Discord setup

Runbook to create the Discord application, the bot, the forum channel that
Vacant needs, to configure it and to start it on a test
server (R-016 in `specs/002-foundations/spec.md`; R-008, R-015 and R-040 in
`specs/004-publish-jobs/spec.md`), and what the bot needs to manage and
mention the notification roles (R-037, section 8). It does not cover
hosting (ADR-017).

Panel and menu names are checked against the official documentation. Each
name that could not be checked is marked "not verified" and listed in the
section "Names checked against the documentation".

Do the steps in a throwaway server first, then repeat them in the real one.
Never paste a real token, a client secret or a real id into the repository,
an issue, a pull request or a log (ER-009). Examples below use placeholders
in angle brackets.

## What you need

- A Discord account with two-factor authentication on.
- A Discord server (guild) where you have the Manage Server permission.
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

The General Information page of the application shows the Application ID,
which the bot needs as `DISCORD_APPLICATION_ID` (section 6). It is not a
secret. The page also shows a Public Key, which the bot does not use.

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
- **Manage Channels.** Editing a channel is the only way to change its
  tags, and `/vacant setup` creates the 20 missing tags that way
  (R-008, [modify channel][modchan]).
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

To limit where the bot acts, uncheck the permissions above in the invite and
grant them again only in the permission list of the forum channel (step 4).

## 4. Create the forum channel

1. Create a channel of type Forum, for example `jobs`.
2. In its permissions, give the bot role the permissions of step 3 that
   apply to a channel (all but Manage Roles), and allow Mention Everyone
   there, because the mentions are posted in the forum.
   Let the everyone role view the forum but not create posts (Send Messages
   off), because only the bot publishes jobs.
3. Leave the tag list empty. The bot creates the 20 tags (14 areas, 3 work
   models and 3 contract types) when a maintainer runs `/vacant setup`
   (R-008). Running it twice must still leave exactly 20 tags.
4. Do not turn on Require Tag for the forum. A post carries at most 4 tags
   (R-008), and the level lives in the title.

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

## 6. Configure and start the bot

The bot reads its configuration from environment variables when it starts
and stops with an error if one is missing or invalid (R-016). Nothing is
read from a file, so keep the values out of the repository: set them in your
shell or in the secret store of the host. The values below are placeholders.

### The keys

- `DISCORD_TOKEN`. Required. A secret: it is never printed, and an error
  message never repeats a value. Source: the token of step 1, shown once
  after Reset Token on the Bot page.
- `DISCORD_FORUM_CHANNEL_ID`. Required. Not a secret. A positive integer.
  Source: the id of the forum channel of step 4. Turn on Developer Mode
  (User Settings, Advanced), then right-click the channel and choose Copy
  Channel ID.
- `DISCORD_APPLICATION_ID`. Required. Not a secret. A positive integer.
  Source: the Application ID on the General Information page of the
  application in the Developer Portal.
- `DATABASE_PATH`. Optional. Not a secret. The path of the SQLite file.
  Default: `vacant.db` in the working directory.

The bot no longer reads `MESSAGE_LOCALE`. It speaks the locale of the setup
record and `en` while there is no record. It registers its commands in that
locale at every start, as global commands without a record and for the
recorded guild with one (R-018).

### What the bot prints when a key is wrong

The bot checks the keys in the order of the list above, prints one line of
JSON on standard output for the first problem and exits with status 1. The
line has `"msg":"invalid config"` and an `error` field, plus a `time` and a
`level`. The `error` field is one of these, with the name of the key:

- A key that is missing or empty:
  `config: variable DISCORD_TOKEN is required but missing`. The same line
  exists for `DISCORD_FORUM_CHANNEL_ID` and `DISCORD_APPLICATION_ID`.
- An id that is not a positive integer, for example `abc` or `0`:
  `config: variable DISCORD_FORUM_CHANNEL_ID must be a Discord id, a positive
  integer`. The same line exists for `DISCORD_APPLICATION_ID`.

### Run the bot locally

On a clean machine:

1. Install Go. The version is the `go` line of `go.mod`.

2. Install `make`.

3. Clone the repository and enter it:

   ```bash
   git clone https://github.com/voidxpurple/vacant.git
   cd vacant
   ```

4. Set the forum channel and application IDs in your shell.
   `make run` prompts for the token without echo when it is not set, and
   keeps it out of the shell history:

   ```bash
   export DISCORD_FORUM_CHANNEL_ID=<forum-channel-id>
   export DISCORD_APPLICATION_ID=<application-id>
   ```

5. Start the bot:

   ```bash
   make run
   ```

The first log line is `"msg":"bot starting"`. `Ctrl+C` (or SIGTERM) stops it
cleanly with `"msg":"bot stopped"`. Without a setup record the bot speaks
`en`, so the replies match the quoted text of the checks below.

## 7. Check the result

Run this checklist in the throwaway server and tell a maintainer about any
gap. The first four items need no running bot; the rest need the bot started
as in section 6.

- [ ] The bot appears in the member list and is offline until it runs.
- [ ] The bot role has exactly the eight permissions of step 3 and no
  others.
- [ ] The forum channel exists and everyone else cannot create posts.
- [ ] `git grep` finds no token, no client secret and no real id in the
  repository.
- [ ] With one key removed, the bot exits with status 1 and prints the
  `invalid config` line of section 6 that names the key.
- [ ] After the bot starts, an administrator runs
  `/vacant setup` on an empty forum and the reply is `Forum ready: 20 tags
  created, 20 in place.`; a second run replies `Forum ready: 0 tags created,
  20 in place.`, so the forum has exactly 20 tags.
- [ ] After `/vacant setup`, each of the 20 tags shows its emoji in the forum
  tag list. A tag that already had an emoji keeps it (R-008).
- [ ] With the forum already holding tags named `CLT` and `PJ`,
  `/vacant setup` replies `The forum would pass 20 tags. Nothing was changed.
  Remove these tags by hand and run the command again: CLT, PJ.` and
  changes nothing (R-008). After a maintainer deletes both tags, setup
  succeeds and the forum has 20 tags.
- [ ] A member without the Administrator permission runs `/vacant setup` and
  the reply is `Only administrators can use this command.`; nothing changes.
- [ ] With a permission of step 3 removed from the forum, `/vacant setup`
  replies `The bot is missing these permissions in the forum: <names>.
  Nothing was changed.` The current build checks the first five
  permissions of step 3; the check for Manage Threads that R-040 asks for is
  not in the build yet, so check that permission by hand.
- [ ] `/vacant preview` shows a sample post and publishes nothing.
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
- Developer Mode under User Settings, Advanced, and the menu items Copy
  Channel ID and Copy Server ID (Discord support article).
- The permission `MANAGE_THREADS`, and the rules that setting a post
  archived or locked, unarchiving a locked post and deleting a thread need
  it (channel resource and permissions pages).
- The privileged intent Message Content (gateway page).

Verified on 2026-12-19: the permission hierarchy rules for a bot (edit and
give only roles below its highest role) and the error codes 30005 and 10011
(permissions and status codes pages).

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
  Threads): the documentation gives the constants, such as `VIEW_CHANNEL`
  and `MANAGE_THREADS`, not the labels of the screen.
- Copy Role ID in the role menu (step 6).
- The Create button of step 1 and the Reset Token confirmation.

## Sources

Accessed 2026-12-10, and 2026-12-13 for the pages added with the names
above.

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
- Application resource:
  <https://docs.discord.com/developers/resources/application>
- Where to find an ID, Developer Mode (Discord support):
  <https://support.discord.com/hc/en-us/articles/206346498>

[portal]: https://discord.com/developers/applications
[intents]: https://docs.discord.com/developers/events/gateway#privileged-intents
[oauth]: https://docs.discord.com/developers/platform/oauth2-and-permissions
[perms]: https://docs.discord.com/developers/topics/permissions
[forum]: https://docs.discord.com/developers/resources/channel#start-thread-in-forum-or-media-channel
[modchan]: https://docs.discord.com/developers/resources/channel#modify-channel
[delchan]: https://docs.discord.com/developers/resources/channel
[roles]: https://docs.discord.com/developers/resources/guild#create-guild-role
[hierarchy]: https://docs.discord.com/developers/topics/permissions#permission-hierarchy
[mentions]: https://docs.discord.com/developers/resources/message#allowed-mentions-object
[codes]: https://docs.discord.com/developers/topics/opcodes-and-status-codes#json-json-error-codes
