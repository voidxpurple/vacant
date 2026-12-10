# Discord setup

Runbook to create the Discord application, the bot, the forum channel and the
maintainer role that Vacant needs (R-016 in `specs/002-foundations/spec.md`;
R-008 and R-015 in `specs/004-publish-jobs/spec.md`). It does not cover
hosting (ADR-017).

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

The application page also shows an Application ID and a Public Key. They are
not secrets, but this runbook does not need them, so do not copy them into
the repository.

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
  tags, and `/vacant setup` creates the 19 missing tags that way
  (R-008, [modify channel][modchan]).

Do not select Administrator, Manage Server, Manage Roles, Manage Threads or
Manage Messages. The bot needs none of them. If a maintainer later marks a
tag as moderated, Manage Threads becomes necessary to apply it; keep the
tags unmoderated to avoid that.

Open the generated URL, choose the server and confirm. Manage Channels is a
permission that Discord guards with two-factor authentication when the
server requires it, so the account that owns the application must have it
on.

To limit where the bot acts, uncheck the permissions above in the invite and
grant them again only in the permission list of the forum channel (step 4).

## 4. Create the forum channel

1. Create a channel of type Forum, for example `jobs`.
2. In its permissions, give the bot role the five permissions of step 3.
   Let the everyone role view the forum but not create posts (Send Messages
   off), because only the bot publishes jobs.
3. Leave the tag list empty. The bot creates the 19 tags (14 areas, 3 work
   models and 2 contract types) when a maintainer runs `/vacant setup`
   (R-008). Running it twice must still leave exactly 19 tags.
4. Do not turn on Require Tag for the forum. A post carries at most 4 tags
   (R-008), and the level lives in the title.

The limits that shape the forum (20 tags per forum, 5 per post) are recorded
in ADR-005, with their sources.

## 5. Create the maintainer role

Administrative commands (`/vacant ...`) are limited to the maintainer role
configured for the guild (R-015).

1. In Server Settings, Roles, create a role named `Vacant Maintainer`.
2. Give it no permission. The role is only a marker that the command checks.
3. Assign it to the people who may run `/vacant setup`.
4. A member without the role gets a refusal, and nothing changes.

How the bot learns which role is the maintainer role is defined by R-015 and
its implementing issue. Do not write a role id in the repository; pass it
through the configuration that issue defines.

## 6. Check the result

Run this checklist in the throwaway server and tell a maintainer about
any gap. The last two items can only be checked once the `/vacant setup`
command exists; the first four are checked now.

- [ ] The bot appears in the member list and is offline until it runs.
- [ ] The bot role has exactly the five permissions above and no others.
- [ ] The forum channel exists and everyone else cannot create posts.
- [ ] `git grep` finds no token, no client secret and no real id in the
  repository.
- [ ] After the bot starts, `/vacant setup` creates 19 tags; a second run
  creates none.
- [ ] A member without the maintainer role is refused by `/vacant setup`.

## Sources

Accessed 2026-12-10.

- Discord developer documentation, Gateway and intents:
  <https://docs.discord.com/developers/events/gateway>
- OAuth2 and permissions:
  <https://docs.discord.com/developers/platform/oauth2-and-permissions>
- Permissions:
  <https://docs.discord.com/developers/topics/permissions>
- Channel resource (forum, tags, start thread, modify channel):
  <https://docs.discord.com/developers/resources/channel>

[portal]: https://discord.com/developers/applications
[intents]: https://docs.discord.com/developers/events/gateway#privileged-intents
[oauth]: https://docs.discord.com/developers/platform/oauth2-and-permissions
[perms]: https://docs.discord.com/developers/topics/permissions
[forum]: https://docs.discord.com/developers/resources/channel#start-thread-in-forum-or-media-channel
[modchan]: https://docs.discord.com/developers/resources/channel#modify-channel
