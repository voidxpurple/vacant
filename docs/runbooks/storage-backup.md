# Storage backup and restore

Runbook for the backup of the Vacant database (R-013 in
`specs/005-collect-jobs/spec.md`). ADR-006 asks for a scheduled
`VACUUM INTO` and a copy outside the host, ADR-017 asks for the same on
Discloud because its backup sources disagree, and ADR-022 chooses the
off-host destination. It does not cover the choice of host or the content
of the database.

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
- The bot takes a snapshot at startup, every 24 hours, after each event that
  changes data and when it is told to stop (Snapshot triggers of R-013), and
  keeps the newest seven (`cmd/vacant/backup.go`).
- A copy of each snapshot is uploaded outside the host over the Backblaze B2
  Native API when `B2_KEY_ID`, `B2_APPLICATION_KEY` and `B2_BUCKET` are set
  (ADR-006, ADR-017, ADR-022).
- Destination: a private Backblaze B2 bucket `<bucket>` on the free tier
  (10 GB), with no payment method on the account (ADR-022).
- Access: only one maintainer can read `<bucket>` for now. Credentials and
  the real bucket name stay outside the repository (ER-009).
- Retention: a lifecycle rule on `<bucket>` covering the prefix `vacant-`
  keeps the last 30 daily copies and deletes older ones. The bot never
  deletes objects in `<bucket>`.

Not observed yet:

- Whether Discloud keeps run-time files under `/home/discloud` across a
  restart, a new upload and a change of host on Platinum: not observed. The
  first-deploy checklist in [discloud-deploy.md](discloud-deploy.md) holds
  the steps to observe each one.

## Where the snapshots are

The bot writes them to the folder `backups/` in the directory of the
database, and creates that folder with the mode 0700. On Discloud that is
`/home/discloud/backups/`.

1. The bot takes the first snapshot at startup, and then one every 24 hours.
   A restart triggers a fresh snapshot at start and resets the 24 hour timer.
   It also takes one after a collection run that stored or published a job,
   after a setup record is saved, after a member filter is saved or removed,
   and after a delivery that sent a direct message. Two snapshots are at
   least 5 minutes apart, so an event inside that time is held until it ends.
   The signal to stop is not held: its snapshot and upload have 8 seconds,
   and past that the bot logs `"msg":"backup on stop abandoned"`.
2. Each snapshot gives the log line `"msg":"backup written"` with the file
   name. A failure gives `"msg":"backup failed"`. After a failure, the
   folder may hold a partial file with the name of that snapshot. Delete it
   before it is copied or trusted.
3. After each snapshot the bot removes all but the newest seven. A failure
   there gives `"msg":"backup pruning failed"`. A file with another name is
   never removed.
4. Check that a snapshot is not empty and that its size is of the same order
   as the database. Do not print its content.

The seven snapshots are on the same volume as the database, so they do not
survive the loss of that volume.

## Copy the snapshot outside the host

1. A maintainer creates the Backblaze B2 account with no payment method, the
   private bucket `<bucket>`, a lifecycle rule on the prefix `vacant-`
   removing objects older than 30 days, and a standard application key
   limited to `<bucket>` (with write access for the bot; only one maintainer
   reads `<bucket>` for now).
2. Set `B2_KEY_ID`, `B2_APPLICATION_KEY` and `B2_BUCKET` in the host
   environment variables (see [discloud-deploy.md](discloud-deploy.md)).
   Never put them in the repository, in a snapshot or in a log (ER-009).
   - If all three are unset, the bot logs a warning at start and writes local
     snapshots only.
   - If only one or two are set, the bot fails to start and names the
     missing variables without printing any value.
3. After each local snapshot, the bot uploads the file `vacant-<UTC time>.db`
   to the root of `<bucket>` under its local name over the B2 Native API
   over HTTPS (`X-Bz-Content-Sha1: do_not_verify`).
4. On failure, the bot logs an error without credentials, user ids or job
   data, leaves the local snapshot in place and keeps running.
5. Leave the local snapshot in place. The bot removes it when seven newer
   ones exist, and the lifecycle rule on the prefix `vacant-` deletes
   remote copies after 30 days.
6. Record who can read `<bucket>` (only one maintainer for now) and where
   the credentials live outside the host account, so that the loss of one
   owner does not lose the data.

## Restore a snapshot into a new volume

Do this on a throwaway volume first. A maintainer tests one restore and
records the result in the pull request.

1. Stop the bot, so that nothing writes to the old database.
2. Download the chosen snapshot `vacant-<UTC time>.db` from `<bucket>`
   (using maintainer read credentials in the Backblaze B2 console or CLI)
   to the new volume. Do not open it with a tool that prints rows.
3. Save the current database file, if there is one, under another name. Do
   not delete it until the restore is checked.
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
8. Start the bot and read the log. It must open the database, apply no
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

Accessed 2026-12-19.

- [S1] SQLite, the `VACUUM` command and `VACUUM INTO`:
  <https://www.sqlite.org/lang_vacuum.html>
