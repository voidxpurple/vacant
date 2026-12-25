# Storage backup and restore

Runbook for the backup of the Vacant database (R-013 in
`specs/005-collect-jobs/spec.md`). ADR-006 asks for a scheduled
`VACUUM INTO` and a copy outside the host, ADR-017 asks for the same on
Discloud because its backup sources disagree, ADR-022 chooses the off-host
destination and ADR-024 gives the key and the bucket settings that let the
bot restore. It does not cover the choice of host or the content of the
database.

Never commit a snapshot, never paste its content, a real bucket name, a key
id or a user id into an issue, a pull request or a log, and never put a
credential in the repository (ER-009). This runbook writes `<bucket>` for
the bucket name. Snapshots hold job data and Discord user ids, so keep them
out of the working tree.

## What is decided and what is not

Decided:

- The snapshot is made with `VACUUM INTO` by `storage.Backup` in
  `internal/adapters/storage/backup.go`. SQLite writes a consistent copy of
  the live database to a new file [S1].
- The file name is `vacant-<UTC time>.db`, for example
  `vacant-20261202T083015Z.db`. The time comes from the injected clock, not
  from the system clock.
- A snapshot is never overwritten. SQLite needs the target to be a file
  that does not exist or is empty [S1], and `Backup` returns
  `ErrBackupTargetExists` when the file is not empty.
- A database with no setup record and no job gives no snapshot and no
  upload, so an empty database never becomes the newest copy.
- A copy of each snapshot is uploaded outside the host over the Backblaze B2
  Native API when `B2_KEY_ID`, `B2_APPLICATION_KEY` and `B2_BUCKET` are set
  (ADR-006, ADR-017, ADR-022).
- Destination: a private Backblaze B2 bucket `<bucket>` on the free tier
  (10 GB), with no payment method on the account (ADR-022).
- Access: the key of the bot lists, reads and writes `<bucket>`, and one
  maintainer manages it (ADR-024). Credentials and the real bucket name stay
  outside the repository (ER-009).
- Retention: a copy is hidden 30 days after its upload and deleted 30 days
  after it is hidden (ADR-024). The bot never deletes objects in `<bucket>`.
- At start, the bot restores the newest copy that qualifies when the
  database file is missing or empty.

Not observed yet:

- Whether Discloud keeps run-time files under `/home/discloud` across a
  restart, a new upload and a change of host on Platinum: not observed. The
  first-deploy checklist in [discloud-deploy.md](discloud-deploy.md) holds
  the steps to observe each one.
- Whether a deploy on Discloud keeps the data through the restore at start:
  not observed. The test is in [discloud-deploy.md](discloud-deploy.md).

## When the bot takes a snapshot

The bot takes a snapshot:

- at start;
- every 24 hours after the start;
- after a collection run that stored or published a job;
- after a setup record is saved;
- after a member filter is saved or removed;
- after a delivery that sent at least one direct message;
- when it is told to stop.

Two uploads of one process are at least 5 minutes apart, counted from the
start of the last attempt, whether it succeeded or failed. A trigger inside
that time is held until it ends, and several held triggers give one
snapshot. The same gap holds between snapshots when nothing is uploaded.

The signal to stop is not held. Its snapshot and upload have 8 seconds in
total, and past that the bot logs `"msg":"backup on stop abandoned"`.

## Where the snapshots are

The bot writes them to the folder `backups/` in the directory of the
database, and creates that folder with the mode 0700. On Discloud that is
`/home/discloud/backups/`.

1. Each snapshot gives the log line `"msg":"backup written"` with the file
   name. A failure gives `"msg":"backup failed"`. After a failure, the
   folder may hold a partial file with the name of that snapshot. Delete it
   before it is copied or trusted.
2. After each snapshot the bot removes all but the newest seven. A failure
   there gives `"msg":"backup pruning failed"`. A file with another name is
   never removed.
3. If the snapshot loop itself stops with an error, the bot logs
   `"msg":"backups stopped"`.
4. Check that a snapshot is not empty and that its size is of the same order
   as the database. Do not print its content.

The seven snapshots are on the same volume as the database, so they do not
survive the loss of that volume.

## The bucket and the key

A maintainer sets these up, as ADR-024 states them.

The bucket:

- a Backblaze B2 account with no payment method;
- type private (`allPrivate`);
- default encryption SSE-B2, on at creation;
- Object Lock off;
- one lifecycle rule on the prefix `vacant-`, with
  `daysFromUploadingToHiding` 30 and `daysFromHidingToDeleting` 30.

The rule works by the age of each copy, not by a count. A copy is listed for
30 days, then hidden, and deleted 30 days later. It also hides the newest
copy: a bot that uploads nothing for more than 30 days finds no copy to
restore, and a maintainer has 30 more days to recover one by hand.

The key is a standard application key, limited to `<bucket>`, with exactly
these capabilities:

| Capability   | Why the bot needs it        |
| ------------ | --------------------------- |
| `listFiles`  | find the newest copy        |
| `readFiles`  | download it                 |
| `writeFiles` | upload a copy               |

It has no `deleteFiles` and no `listBuckets`, no name prefix limit and no
expiry. Create it with the B2 command line tool, authorized with a
maintainer credential that never goes to the host:

```sh
b2 key create --bucket <bucket> <key-name> listFiles,readFiles,writeFiles
```

A new bucket starts empty. When it replaces an older bucket, upload the
newest copy of the older one before the first deploy that relies on the
restore, then delete the old write-only key.

A leaked key reads every copy and can upload a forged one. On any doubt,
delete the key, create a new one and follow "What a leaked key exposes" in
[ADR-024](../adr/0024-backup-restore-key.md) before the next deploy.

## Copy the snapshot outside the host

1. Set `B2_KEY_ID`, `B2_APPLICATION_KEY` and `B2_BUCKET` in the host
   environment variables (see [discloud-deploy.md](discloud-deploy.md)).
   Never put them in the repository, in a snapshot or in a log (ER-009).
   - If all three are unset, the bot logs
     `"msg":"off-host backups disabled; B2 variables are not set"`, writes
     local snapshots only and restores nothing.
   - If only one or two are set, the bot fails to start and names the
     missing variables without printing any value.
2. After each local snapshot, the bot uploads the file `vacant-<UTC time>.db`
   to the root of `<bucket>` under its local name over the B2 Native API
   over HTTPS (`X-Bz-Content-Sha1: do_not_verify`). A success gives
   `"msg":"backup uploaded"` with the file name.
3. A failure gives `"msg":"backup upload failed"` without credentials, user
   ids or job data. The local snapshot stays and the bot keeps running.
4. Record who can read `<bucket>` and where the credentials live outside the
   host account, so that the loss of one owner does not lose the data.

## Restore at start

The bot restores when the three B2 variables are set and the database file
does not exist or is empty. It does so before it opens the database and runs
the migrations, which bring an older copy up to date. A database file with
content is never replaced, and then there is no log line about a restore.

It lists every copy with the prefix `vacant-` and tries them from the newest
name to the oldest. It takes the first that SQLite opens, whose
`PRAGMA integrity_check` answers `ok` and that holds a setup record or a
job. A hidden copy is not listed. Each request to B2 has 30 seconds.

A copy that does not qualify has one of two outcomes:

- It is proven bad: SQLite reports that it is not a database or is corrupt,
  `PRAGMA integrity_check` answers other than `ok`, or it holds no setup
  record and no job. The bot logs a warning with its name and tries the next
  older copy.
- It cannot be checked: the check gives any other error, such as a read
  error. The restore fails and the bot tries no older copy, because this one
  may be good.

A failed listing or download also fails the restore.

The log has these lines, written before `"msg":"bot starting"`. There is one
warning for each skipped copy and then one line with the result:

| Level | `msg`                                                 |
| ----- | ----------------------------------------------------- |
| warn  | `copy skipped; it does not qualify`, with `file`      |
| info  | `database restored`, with the copy name in `file`     |
| error | `no copy to restore; starting with an empty database` |
| error | `restore failed; starting with an empty database`     |

The last line gives the cause in `error`. In the last two cases the bot
starts with an empty database and keeps running. Only a failed restore
creates the upload block. A start that finds no copy to restore creates no
block and does not delete an existing one.

## Blocked uploads

After a failed restore the bot creates a file beside the database, named as
the database file plus `.upload-block`. On Discloud that is
`/home/discloud/vacant.db.upload-block`. While it exists the bot uploads
nothing, so that an almost empty copy never becomes the newest one. Local
snapshots go on. The block survives a restart and a new setup.

To see it, read the start of the log. Each start with the block gives the
warning
`"msg":"backup uploads are blocked until this file is deleted"`, with the
path in `file`. Two related errors:

- `"msg":"cannot create the upload block; no upload until the bot stops"`:
  there is no file, and the bot uploads nothing until it stops.
- `"msg":"cannot delete the upload block"`: a restore worked, but the file
  stayed, so uploads are still blocked. Delete it by hand.

To release it:

1. Read the `error` field of the restore line and fix the cause, such as a
   wrong variable, a missing right of the key or a daily cap of the account.
   An `error` that starts with `restore: check` names a copy that could not
   be checked. If a new restore gives it again, use
   [Manual restore](#manual-restore).
2. Decide which data to keep. The bot has run on an empty database since the
   failure, and this database has content now, so a plain restart restores
   nothing.
   - To get the copy back, stop the bot, remove the database file and start
     it. A restore that works also deletes the block. What was saved since
     the failure is lost.
   - To keep the current database, delete the block file and restart the
     bot. Its next snapshot, if it has a setup record or a job, becomes the
     newest copy, which a later restore takes.
3. Check the log: the block warning is gone and, after a snapshot, there is a
   `"msg":"backup uploaded"` line.

How to delete a file of the app on Discloud was not verified.

## Manual restore

Use this when the restore at start fails or takes the wrong copy. Do it on a
throwaway volume first. A maintainer tests one restore and records the
result in the pull request. How to put a file on the Discloud volume was not
verified.

1. Stop the bot, so that nothing writes to the old database.
2. Download the chosen snapshot `vacant-<UTC time>.db` from `<bucket>`
   (using maintainer read credentials in the Backblaze B2 console or CLI)
   to the new volume. Unhide it first if the lifecycle rule hid it. Do not
   open it with a tool that prints rows.
3. Save the current database file, if there is one, under another name. Do
   not delete it until the restore is checked. Move away any file with the
   database name plus `-journal`, `-wal` or `-shm`.
4. Rename the snapshot to the file name that the bot opens as its
   database. The snapshot is a normal database file, so no import step is
   needed.
5. Check the file with `sqlite3 <file> "PRAGMA integrity_check;"`. The
   answer must be `ok`.
6. Check that the schema is current with
   `sqlite3 <file> "PRAGMA user_version;"` and compare it with the highest
   number in `internal/adapters/storage/migrations/`. The bot applies any
   missing migration when it starts.
7. Check the count of jobs with
   `sqlite3 <file> "SELECT COUNT(*) FROM job;"` and compare it with the
   count noted when the snapshot was taken.
8. Delete the `.upload-block` file, if there is one. The bot restores nothing
   over a file with content, so it does not delete the block itself.
9. Start the bot and read the log. It must open the database, apply no
   unexpected migration and not publish a job that the snapshot already
   marks as published (R-013).

A snapshot made before a job was published is older than the forum. After
a restore the bot can publish that job again, so tell the maintainers when
the snapshot is not the latest.

## Restore test record

Fill this in the pull request, not in the repository:

- Date of the test and the maintainer who ran it.
- The snapshot name and where it was copied from.
- The result of the integrity check, the schema number and the job count.
- Anything in this runbook that was wrong or unclear.

## Sources

Accessed 2026-12-19. ADR-022 and ADR-024 list the Backblaze sources.

- [S1] SQLite, the `VACUUM` command and `VACUUM INTO`:
  <https://www.sqlite.org/lang_vacuum.html>
