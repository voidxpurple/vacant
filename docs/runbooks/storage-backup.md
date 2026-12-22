# Storage backup and restore

Runbook for the backup of the Vacant database (R-013 in
`specs/005-collect-jobs/spec.md`). ADR-006 asks for a scheduled
`VACUUM INTO` and a copy outside the host, and ADR-017 asks for the same on
Discloud, because its backup sources disagree. It does not cover the choice
of host or the content of the database.

Never commit a snapshot, never paste its content into an issue, a pull
request or a log, and never put a credential in the repository (ER-009).
Snapshots hold job data, so keep them out of the working tree.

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
- The bot takes a snapshot every 24 hours while it runs and keeps the
  newest seven (`cmd/vacant/backup.go`).
- A copy of each snapshot is kept outside the host (ADR-006, ADR-017).

Not decided yet, and left to a follow-up issue:

- The destination of the copy. ADR-017 does not name one, and this
  runbook does not invent it.
- Whether Discloud keeps run-time files across a restart and a new upload
  on the plan in force. The first-deploy checklist in ADR-017 tests it, and
  the backup depends on its result.

## Where the snapshots are

The bot writes them to the folder `backups/` in the directory of the
database, and creates that folder with the mode 0700. On Discloud that is
`/home/discloud/backups/`.

1. The first snapshot is taken 24 hours after the start, not at the start. A
   restart begins the 24 hours again, so a bot that restarts more often than
   that takes no snapshot.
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

1. Copy the new file to the destination, once it is decided. Use a tool
   that can fail loudly, and check its exit status.
2. The credential for the destination lives only in the environment or in
   the secret store of the host (ER-009). It is never in the repository,
   in a snapshot, in a log or in a command line that a log keeps.
3. Compare the size of the copy with the size of the snapshot.
4. Leave the local snapshot in place. The bot removes it when seven newer
   ones exist.
5. Record the people who can read the destination outside the host
   account, as ADR-017 asks, so that the loss of one owner does not lose
   the data.

## Restore a snapshot into a new volume

Do this on a throwaway volume first. A maintainer tests one restore and
records the result in the pull request that adds this runbook.

1. Stop the bot, so that nothing writes to the old database.
2. Copy the chosen snapshot from the destination to the new volume. Do not
   open it with a tool that prints rows.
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
