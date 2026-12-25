# ADR-024: Backup key that can restore

Status: proposed
Date: 2026-12-25

## Question

Which rights does the Backblaze B2 key of the bot need so that the bot can
restore the newest copy at start, how is the key limited, what does a leaked
key expose, and how is the new bucket configured, at no cost?

## Context

ADR-022 chose a key that can only write, so that a compromised host can
neither read nor delete the copies. A deploy on the host now removes the
database file and the local copies, so the bot must list the copies and
download one (issues #601 and #603).

Copies also become more frequent (issues #601 and #604): at start, every 24
hours, after a collection run that stored or published a job, after a setup
record or a member filter is saved, and at the signal to stop, with at least
5 minutes between two uploads except at the signal. Those triggers and that
gap are proposals until R-013 states them.

A snapshot holds job data, the setup record and Discord user ids.

## Options

All options cost nothing on the free tier.

- **A. One key with list, read and write.** The bot can upload and restore.
  A leaked key can read every copy and add new ones.
- **B. Keep the write-only key.** A leaked key reads nothing, but the bot
  cannot restore, so each deploy loses the data until a maintainer restores
  by hand.
- **C. Add a delete right.** The bot has no use for it: a lifecycle rule
  removes old copies. A leaked key could then erase every copy for good.
- **D. Two keys, one to write and one to read.** Both sit in the same host
  environment and would leak together. It adds variables and gains nothing.

Encrypting each snapshot with a second secret would keep a leaked B2 key
from reading the data. It needs a new variable and new code, a host that
leaks the B2 key leaks that secret too, and losing the secret loses every
copy. It is not part of this decision.

## Decision

Option A: one standard application key, limited to one new private bucket,
with exactly these capabilities [S1] [S2].

| Capability | Why the bot needs it |
| --- | --- |
| `listFiles` | find the newest copy by name (`b2_list_file_names`) |
| `readFiles` | download it (`b2_download_file_by_name`) |
| `writeFiles` | upload a copy (`b2_get_upload_url`, `b2_upload_file`) |

`deleteFiles` is not given. The bot never deletes objects (R-013), the
lifecycle rule removes old copies, and without this right the holder of the
key cannot delete a file version [S2]. `listBuckets` is not needed:
`b2_authorize_account` returns the id and name of the bucket of a restricted
key [S3].

### Limit to one bucket

The maintainer creates the key with the B2 command line tool, naming the
bucket and the three capabilities [S4]:

```sh
b2 key create --bucket <bucket> <key-name> listFiles,readFiles,writeFiles
```

The web console offers access types (Read and Write, Read Only, Write Only),
and the pages read do not say which capabilities each one grants [S5], so
the command line is used. The tool is authorized with a maintainer
credential that never goes to the host. The key has no name prefix limit,
because the bucket holds only copies of this bot, and no expiry, because an
expired key would stop backup and restore without anyone asking for it.

### New bucket

- **Type:** private (`allPrivate`) [S6].
- **Default encryption:** SSE-B2, on at creation, at no extra cost [S7]. It
  protects the stored data, not against someone who holds the key.
- **Object Lock:** off. It cannot be turned off once on [S8], and the bot
  has no delete right for it to restrain.
- **Lifecycle rule:** prefix `vacant-`,
  `daysFromUploadingToHiding` 30 and `daysFromHidingToDeleting` 30 [S9].

The rule works by the age of each copy, not by a count, so it holds however
many copies a day brings. A copy is listed for 30 days, then hidden, and
deleted 30 days later, so it is stored for about 60 days. The second 30 days
give a maintainer time to recover copies that a leaked key has hidden. Rules
run once a day [S9].

The rule also hides the newest copy. A bot that uploads nothing for more
than 30 days finds no copy to restore, and a maintainer has 30 more days to
recover one by hand.

### Copies per day

Expect up to about 50 copies per day. This is an estimate, not an
observation: collection runs at most once an hour for each of the 7 enabled
sources, only runs that change data count, and runs close together share one
upload. The 5 minute gap bounds the timed and event copies at 288 per day;
copies at the signal to stop come on top.

With 60 days stored, 50 copies a day is about 3000 copies, which fits in
10 GB while a copy averages under 3.3 MB. At 288 a day the average must stay
under 0.57 MB.

### Cost

BRL 0, with no payment method on the account:

- the first 10 GB of storage is free [S10];
- downloads are free up to 3 times the average stored data each month [S10],
  and a restore downloads very little of it;
- the calls used here are Class A, B or C, listed as free [S11];
- accounts that do not pay still have daily transaction caps, and a call
  over a cap fails with `transaction_cap_exceeded` [S11].

## What a leaked key exposes

Someone who holds the key can, in this one bucket:

- **read every copy**, including hidden ones, which means job data, the
  setup record and the Discord user ids of members with filters or pending
  messages, for as long as each copy is stored, about 60 days;
- **upload a forged copy** with a newer name, which the next restore would
  take, so the forger chooses the setup record, the member filters and the
  publication history of the bot;
- **send direct messages through the bot**: a forged copy can fill
  `pending_dm`, so after a restore the bot sends direct messages with an
  attacker-chosen title and link to member ids. The forger marks the job
  `listed`, so that the link is the one in the copy, and dates the rows so
  that they are not older than the 24 hours after which the bot drops them;
- **hide the copies**, so that a restore finds none until a maintainer
  recovers them, within the 30 days above [S12];
- **fill the free storage or use up the daily caps**, so that uploads and
  restores fail.

The holder cannot delete a file version, reach another bucket, change the
bucket settings or create keys [S2].

The maintainer accepts that a leaked key reads the copies and can forge one:
a restore needs the read right, and the write right existed before. The
maintainer does this:

- keeps the key only in the environment variables of the host, never in the
  repository or a log (ER-009);
- on any doubt, deletes the key, which cannot be undone, and creates a new
  one [S5];
- then removes the copies the bot did not write and unhides the good ones,
  with a maintainer credential, before the next deploy, telling them apart
  as below;
- treats the user ids in the copies as exposed.

### Telling forged copies apart

The maintainer lists the file versions of the bucket, which gives each
version its name, id, action and upload time in UTC [S13], and compares them
with the `backup uploaded` lines of the bot log. Each line has its own time
and names the file in `file`.

- A genuine copy has a line with its name, and an upload time close to the
  time of that line.
- A version whose name has no line is suspect.
- A second version under a logged name is suspect unless its upload time
  matches the line. A forger can reuse a real name, so a matching name alone
  proves nothing.
- A hide marker on a copy younger than 30 days was not made by the lifecycle
  rule.

A missing line is not proof of forgery: an upload that reached the bucket but
whose answer was lost is logged as `backup upload failed`. A copy older than
the log that is left cannot be checked this way, so save the log before a
deploy that may discard it. A host that is itself compromised can also write
false log lines. Before the next deploy, no copy that cannot be confirmed
stays where a restore would take it.

## Consequences

- Easier: the bot restores itself after a deploy.
- Harder: the host now holds a key that reads every copy, and a restore
  trusts what is in the bucket.
- Watch: the size of a snapshot against the limits under "Copies per day".
  Lower the two 30 day values if it grows.
- Watch: the new bucket starts empty. The maintainer uploads the newest copy
  from the old bucket before the first deploy that relies on the restore,
  then deletes the old write-only key.

## Relation to ADR-022

This ADR replaces only the write-only part of ADR-022: who can read the
bucket, and the rights of the key. The destination, the free tier, the
Native API with the standard library, the upload and the variables of R-016
stay. The new bucket, its retention of copies by age and the number of
copies follow from the change to R-013 in issue #601.

An accepted ADR is not edited by an agent. This is the dated note for a
maintainer to add under the header of ADR-022:

```markdown
Note (2026-12-25): ADR-024 replaces the write-only part of this decision.
The key of the bot can list, read and write one bucket, and cannot delete.
The rest of this ADR stays.
```

## Sources

Accessed 2026-12-25.

- [S1] Backblaze, Application Keys:
  <https://www.backblaze.com/docs/cloud-storage-application-keys>
- [S2] Backblaze, Application Key Capabilities:
  <https://www.backblaze.com/docs/cloud-storage-application-key-capabilities>
- [S3] Backblaze, `b2_authorize_account`:
  <https://www.backblaze.com/apidocs/b2-authorize-account>
- [S4] Backblaze, B2 command line tool, `key create`:
  <https://b2-command-line-tool.readthedocs.io/en/master/subcommands/key_create.html>
- [S5] Backblaze, Create and Manage App Keys:
  <https://www.backblaze.com/docs/cloud-storage-create-and-manage-app-keys>
- [S6] Backblaze, Buckets:
  <https://www.backblaze.com/docs/cloud-storage-buckets>
- [S7] Backblaze, Server-Side Encryption:
  <https://www.backblaze.com/docs/cloud-storage-server-side-encryption>
- [S8] Backblaze, Object Lock:
  <https://www.backblaze.com/docs/cloud-storage-object-lock>
- [S9] Backblaze, Lifecycle Rules:
  <https://www.backblaze.com/docs/cloud-storage-lifecycle-rules>
- [S10] Backblaze, B2 Cloud Storage pricing:
  <https://www.backblaze.com/cloud-storage/pricing>
- [S11] Backblaze, transaction pricing:
  <https://www.backblaze.com/cloud-storage/transaction-pricing>
- [S12] Backblaze, `b2_hide_file`:
  <https://www.backblaze.com/apidocs/b2-hide-file>
- [S13] Backblaze, `b2_list_file_versions`:
  <https://www.backblaze.com/apidocs/b2-list-file-versions>
