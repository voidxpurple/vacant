# Deploy on Discloud

Runbook to put Vacant on Discloud and keep it running, as ADR-017 decides: a
zip upload and the gateway for Discord interactions. The plan in force is
Platinum, since 2026-12-21 (ADR-017, note of that date). It covers the first
upload by hand, the variables of the app, the secret and the variable that
turn on the automatic deploy, the first-deploy checklist, the monthly check
and what the account owner records outside Discloud.

It does not cover the Discord setup (see [discord-setup.md][discord]), the
backup copy (see [storage-backup.md][backup]), a rollback or the result of
the checklist. The maintainer records that result after the first real run.

Never paste a real token, app id or secret into the repository, an issue, a
pull request or a log (ER-009). This runbook writes `<token>`, `<app id>`
and similar placeholders for every such value.

Where a source does not state a fact, the text says "not verified" and does
not guess, as ADR-017 does.

## Who does what

The Discloud account has one owner (ADR-017, Consequences). The plan table
shows shared access only on Diamond and above, so on Platinum a step marked
**owner only** needs the owner's login. Everyone else prepares the zip and
reads this runbook.

| Step                               | Who                            |
| ---------------------------------- | ------------------------------ |
| Build the zip                      | any maintainer                 |
| Upload the zip, read the app id    | owner only                     |
| Set the variables in the dashboard | owner only                     |
| Create the Discloud API token      | owner only                     |
| Set the GitHub secret and variable | a repository admin             |
| Run the first-deploy checklist     | owner only (needs the app)     |
| Monthly check                      | owner only (needs the account) |
| Record secrets and restore steps   | owner only                     |

## 1. Build the zip

Why: Discloud takes a `.zip` and builds the image from the `Dockerfile`
inside it (ADR-017, option C). The project image in `infra/` is not pulled
from a registry, so the zip is the artifact.

From a clean checkout of `main`:

```bash
scripts/package-discloud.sh dist/vacant.zip
```

The script needs `zip` and writes the `Dockerfile`, `discloud.config`,
`go.mod`, `go.sum` and the Go sources of `cmd/` and `internal/`, without
tests. It also writes the three files that the bot reads at run time, at the
paths the bot opens from its working directory `/app`:
`config/lever-companies.yaml`,
`specs/003-job-model/contracts/aliases.yaml` and
`specs/003-job-model/contracts/language-policy.yaml`. It points
`DATABASE_PATH` at `/home/discloud/vacant.db`, the volume that ADR-017 cites
from the Discloud Dockerfile page. Do not edit the zip by hand. Keep `dist/`
out of the commit.

## 2. First upload by hand (owner only)

Why: the automatic deploy updates an app that exists. It cannot create one,
and it needs the app id that the first upload gives. The upload by hand also
lets you read the logs of the first start.

1. Sign in to the Discloud dashboard with the owner account. The plan must
   be Platinum or above: on 2026-12-21 Free refused the app (ADR-017).
2. Add a new app and upload `dist/vacant.zip`. `discloud.config` in the zip
   names the app `vacant`, type `bot`, `MAIN=Dockerfile` and `RAM=100`.
3. The upload starts the app at once, before any variable can be set, so the
   first start exits because `DISCORD_TOKEN` is missing. That is expected.
4. Set the variables of section 3, then rebuild the app.
5. Read the logs. The first lines of the new start must show the process
   started and no error about a variable.
6. Read the app id in the dashboard and keep it as `<app id>`. You need it
   in section 4.

The exact names of the dashboard buttons and menus were not checked for this
runbook: not verified. Use the Discloud documentation on bots [S7] and on
how to commit [S27].

## 3. Variables of the app (owner only)

Why: ADR-017 puts secrets in the Discloud environment variables, never in
the image, the logs or the repository (R-016, ER-009). The keys below come
from `internal/adapters/config/config.go`. Do not invent others.

| Key                      | Set it?  | Value                               |
| ------------------------ | -------- | ----------------------------------- |
| `DISCORD_TOKEN`          | yes      | `<token>` of the bot                |
| `GONE_AFTER_MISSED_RUNS` | no       | integer of at least 1, def. 3       |
| `DATABASE_PATH`          | no       | set by the packaging script         |
| `B2_KEY_ID`              | optional | `<key id>` for Backblaze B2         |
| `B2_APPLICATION_KEY`     | optional | `<application key>` for B2          |
| `B2_BUCKET`              | optional | `<bucket>` name (all 3 or none set) |

- `DISCORD_TOKEN` is required. The process fails to start without it. Get
  the token as [discord-setup.md][discord] says. Reset it there if it ever
  leaks.
- `DATABASE_PATH` is set in the `Dockerfile` of the zip. Do not set it in
  the dashboard unless the path stays under `/home/discloud`; anything else
  is lost on a rebuild (ADR-017).
- `B2_KEY_ID`, `B2_APPLICATION_KEY` and `B2_BUCKET` are optional together and
  enable off-host backup uploads to Backblaze B2 and the restore at start
  (see [storage-backup.md][backup], which gives the rights the key needs).
  Set all three or leave all three unset; setting only one or two stops the
  bot at start.
- `DISCORD_APPLICATION_ID`, `DISCORD_FORUM_CHANNEL_ID`,
  `DISCORD_NOTIFY_ROLES` and `MESSAGE_LOCALE` are removed variables. The
  configuration code reports them when they are set, so leave them out.

Editing variables in the dashboard needs a paid plan (ADR-017, Deploy
automation, citing [S33]). After a change, such as a new token, rebuild the
app. Never put a `.env` file in the zip.

## 4. Run the checklist, then turn on the automatic deploy

Why: `.github/workflows/deploy.yml` runs after the `ci` workflow succeeds on
a push to `main`. `scripts/deploy-discloud.sh` skips with a notice while the
secret or the variable is missing, and uploads as soon as both exist. So
setting them is what turns the automatic deploy on, and the order matters:

1. Run the first-deploy checklist of section 5 on the app of section 2.
   Item 1 includes a new upload, which you do by hand.
2. Only when the three items pass, create the Discloud API token in the
   owner account (owner only). Keep it as `<api token>`. Where the dashboard
   offers it is not verified; the API takes it in the `api-token` header
   [S35].
3. Create the GitHub environment if it does not exist: in the repository
   Settings, Environments, New environment (menu names not verified). Name
   it exactly `discloud`, as `.github/workflows/deploy.yml` says, and add no
   protection rules. Then open it and add the secret `DISCLOUD_TOKEN` with
   `<api token>` (a repository admin).
4. In the repository variables, add the variable `DISCLOUD_APP_ID` with
   `<app id>` (a repository admin). The workflow reads it as
   `vars.DISCLOUD_APP_ID`. The script accepts only letters, digits, `_` and
   `-` in it.
5. Push to `main` or re-run the last `deploy` run. The job packages the zip,
   sends it with the commit call of the Discloud API, restarts the app and
   polls its status and app logs (`GET /app/<app id>/logs`) for about five
   minutes. Once the container runs, it looks after the last `bot starting`
   line for `discord commands registered`, so a deploy passes only after the
   bot connects to Discord.

If the deploy fails, open the `deploy` workflow run on GitHub Actions and
read the log of the `Upload the zip and check the app` step. When Discloud
refuses the upload, restart, status or logs call, the script prints the HTTP
status, the `message` field and the last lines of `logs`, with the token
redacted. When the app runs without connecting within the poll limit, the
script fails without printing the raw app logs; if the last start logged
`discord start step failed, waiting to try again`, the failure says that
the bot keeps trying on its own and that another deploy does not help. In
that case, or when the app stayed offline, read the app logs in the
Discloud dashboard.

A push to `main` goes live only after `ci` passes, but nothing else gates it
(ADR-017). To turn the automatic deploy off, delete the secret or the
variable; the job then skips with a notice.

## 5. First-deploy checklist

Why: ADR-017 sets this gate before the bot publishes to the real forum for
the first time. It was written for the Free plan; on Platinum the run-time
files and the 24 hour run are still to be checked (ADR-017, note of
2026-12-21). Run it on the app of section 2, with the test server of
[discord-setup.md][discord] and not the real forum. The maintainer records
each result after the run, outside this runbook.

### 5.1 What survives a restart, an upload and a change of host

Why: R-013 (never publish a job twice) depends on `/home/discloud/vacant.db`
staying across restarts, uploads and host changes. On 2026-12-22 the bot
started with an empty database after a deploy; whether that loss came from
an upload or a change of host was not observed.

Observed status on Discloud Platinum:

- **Restart:** not observed.
- **Upload (new zip or API commit):** not observed.
- **Change of host (container moved or rebuilt on another node):** not
  observed.

The evidence is the setup record. The `/vacant setup` command stores the
forum in the database, and at start the bot reads that record (`ReadSetup`
in `internal/adapters/discord/bot.go`).

With the three B2 variables set, a lost database is restored at start, so a
setup record that is still there does not prove that the file stayed. Before
you record "survived", check that the log of that start has no
`"msg":"database restored"` line. That line means the file was lost.

Check (in a server set to Portuguese, the commands are `/vacant configurar`
and `/vacant previa`):

1. Let the bot run, then run `/vacant setup` on the test server with a forum
   channel. The bot answers that the setup is done. The text of the answer
   is in `specs/004-publish-jobs/contracts/messages/en.yaml`. The way to see
   the database file from the dashboard is not verified, so the record is
   the evidence.
2. Run `/vacant preview`. The code wraps it, with the other commands that
   need the record, in `RequireSetup`. With a stored setup it must not
   answer "The bot is not set up yet. An administrator must run the setup
   command first."
3. **Observe a restart:** restart the app in the dashboard. Without running
   `/vacant setup` again, run `/vacant preview` and record whether the setup
   record survived.
4. **Observe an upload:** upload the same zip again by hand (or push a
   commit with automatic deploy). Again without `/vacant setup`, run
   `/vacant preview` and record whether the setup record survived.
5. **Observe a change of host:** when Discloud moves, recreates or assigns
   the app to another host or node (for example shown in dashboard status,
   deploy logs or platform notice), run `/vacant preview` without
   `/vacant setup` and record whether the setup record survived.
6. Update the three status lines above with the observed facts, and never
   guess.

Pass: after a restart and an upload, the commands that need the setup
still work without a new `/vacant setup`. A change of host is recorded
when it happens.

If the "not set up" message comes back on any check, record which event
lost `/home/discloud` and follow "If the setup is asked for again" below.

Second proof: note a job that the bot published on the test server, repeat
the restart and upload checks, and confirm that the next collection does not
publish that job twice.

If `/home/discloud` is ephemeral across deploys or host changes, off-host
backups in `<bucket>` (ADR-022) are required before going live, or ADR-017
must be revisited (Render paid or Fly.io). Tell a maintainer in the session
or on the issue.

#### Test that a deploy keeps the data

Result: **Not observed yet.** Change this only when the maintainer has run
the test and said the result.

Before the test, the three B2 variables are set, the key and the bucket are
as [storage-backup.md][backup] says, and the log has no
`"msg":"backup uploads are blocked until this file is deleted"` line.

1. **Note that the bot is set up.** `/vacant preview` answers with a sample
   post. Check that the log has a `"msg":"backup uploaded"` line later than
   the setup, and write down its `file`. After a setup, the upload can take
   up to 5 minutes.
2. **Deploy.** Upload a new zip by hand, or let the automatic deploy run.
3. **Check the log.** Before the last `"msg":"bot starting"` line there must
   be `"msg":"database restored"`, with a `file` at least as new as the one
   you wrote down.
4. **Check the setup.** `/vacant preview` answers with the sample post, and
   nobody is asked to run `/vacant setup` (`/vacant configurar`) again.

Pass: both checks of steps 3 and 4. If the setup is there but the log has no
restore line, the database file survived the deploy. The data was kept, but
the restore was not tested: record that, and do not count it as a pass of the
restore.

#### If the setup is asked for again

Do not run `/vacant setup` yet: a new setup on an empty database can upload
a copy that becomes the newest one. Save the log, then read the lines before
the last `"msg":"bot starting"`:

| Log line                             | What to do                        |
| ------------------------------------ | --------------------------------- |
| `restore failed; ...`                | Fix the cause in `error`          |
| `no copy to restore; ...`            | Check `B2_BUCKET` and the copies  |
| `off-host backups disabled; ...`     | Set the three variables           |
| `database restored`                  | Check which copy `file` names     |
| none of these                        | The file was not missing or empty |

- After a failed restore, follow "Blocked uploads" in
  [storage-backup.md][backup].
- For copies hidden by age or a restored copy without the setup, follow
  "Manual restore" there.
- The restore runs again only when the database file is missing or empty. An
  earlier start may have created it, so a restart alone may not be enough.

Tell a maintainer which line you found, without any key, bucket name or
snapshot content.

### 5.2 The gateway connection stays up for 24 hours

Why: the search command uses the gateway (ADR-017). Whether the app is
always on is not verified, and no 24 hour run was observed.

Check: start the app, note the time, and read the logs and the status in
the dashboard after 24 hours with no manual restart. The bot must show
online in the test server the whole time, and the logs must show no
reconnect loop or exit.

Pass: no restart and no disconnect for 24 hours.

If it fails: record when and why it stopped, and tell a maintainer.
`discloud.config` does not set `AUTORESTART` [S26], and whether the app
restarts by itself without it is not verified.

### 5.3 The RAM fits in 100 MB

Why: `discloud.config` sets `RAM=100`, the limit of the app.

Check: read the RAM figure of the app in the dashboard after a collection
run and again near the end of the 24 hours. Take the highest value. How the
dashboard shows RAM is not verified.

Pass: the highest value is under 100 MB and the app is never killed for
memory.

If it fails: Platinum allows more RAM than 100 MB (ADR-017). A maintainer
decides whether to raise `RAM` in `discloud.config`.

## 6. Monthly check (owner only)

Why: an app that stays down publishes nothing. If the paid plan expires, one
app stays online with 100 MB, as on Free, and a free app that stays offline
is deleted after 30 days [S29] with its database. Whether that rule then
applies to the kept app is not verified.

Once a month:

1. Confirm that the subscription is paid and will renew [S9].
2. Open the dashboard and confirm that the app is online, not stopped.
3. Read the logs for crashes since the last check. If it is offline, start it
   and find the cause.
4. Confirm that the last automatic deploy, if turned on, succeeded in the
   `deploy` workflow.
5. Confirm that the backup copy exists, as [storage-backup.md][backup] says.

Put the date of the check in the place of section 7. Whether Discloud warns
the owner before it deletes an app is not verified, so do not wait for a
warning.

## 7. What the owner records outside Discloud

Why: the account is in the name of its owner, who is the only person using
it. If the owner leaves, the others may lose the app, its secrets and its
data (ADR-017, Consequences). So the owner records, in a place that the
maintainers can read and that is not the Discloud account:

- where each secret lives: the Discord bot token, the Discloud API token and
  the GitHub environment secret. Write the place, never the value;
- the app id. No file of the repository holds the real value (ER-009). Only
  the GitHub variable `DISCLOUD_APP_ID` and the private place of the owner
  hold it;
- the restore steps: create a Discloud account, build the zip (section 1),
  upload it (section 2), set all the variables at once, including the three
  B2 ones (section 3), so that the first start restores the newest copy, check
  the log as [storage-backup.md][backup] says, and run the checklist again;
- the backup destination is a private Backblaze B2 bucket `<bucket>` that one
  maintainer manages, where a copy is hidden after 30 days and deleted 30
  days later ([storage-backup.md][backup], ADR-022, ADR-024);
- the date of the last monthly check.

This runbook does not name the private place or `<bucket>`. The maintainers
choose and keep them outside the repository.

## Not verified

- The exact names of the Discloud dashboard buttons and menus.
- Where the dashboard shows the files, the RAM and the API token.
- Whether the app is always on, and what auto restart covers.
- Whether Discloud warns the owner before it deletes an app.
- Whether `/home/discloud` on Platinum survives a restart, an upload or a
  change of host (not observed).

## Sources

ADR-017 holds the full list. This runbook uses:

- [S7] Discloud, bots:
  <https://docs.discloud.com/en/getting-started/bots>
- [S9] Discloud, subscription management:
  <https://docs.discloud.com/en/faq/general-questions/subscription-management>
- [S26] Discloud, discloud.config:
  <https://docs.discloud.com/en/configurations/discloud.config>
- [S27] Discloud, how to commit:
  <https://docs.discloud.com/en/faq/general-questions/how-to-commit>
- [S29] Discloud, diagnosing offline applications:
  <https://docs.discloud.com/en/faq/troubleshooting-solutions/diagnosing-offline-applications>
- [S33] Discloud, GitHub integration:
  <https://docs.discloud.com/en/deployment-methods/github-integration>
- [S35] Discloud, API overview:
  <https://docs.discloud.com/en/api-and-sdks/api-overview>

[discord]: discord-setup.md
[backup]: storage-backup.md
