# ADR-022: Off-host backup destination

Status: accepted
Date: 2026-12-23

Note (2026-12-25): ADR-024 replaces the write-only part of this decision.
The key of the bot can list, read and write one bucket, and cannot delete.
The rest of this ADR stays.

## Question

Where does Vacant store the off-host copy of the SQLite snapshots required by
R-013, ADR-006 and ADR-017, who can read it, how long are copies kept, and
how does the bot upload them?

## Context

On 2026-12-22 the bot started on Discloud with an empty database after a
deploy, losing the setup record, member notification filters and publication
history. The seven local `VACUUM INTO` snapshots live in `backups/` next to
the database file, so they are lost with the host volume. Discloud
automatic backups need Diamond or Ruby (ADR-017).

Because the database holds Discord user ids in member filters, the
destination must be private, and no log line, error or repository file may
hold a user id or a credential (ER-009).

Constraints from existing decisions and rules:

- Zero paid storage until the bot pays for its hosting and storage.
- No new direct Go module unless the standard library is not enough
  (ER-003).
- Tests use local test servers and never the network (R-020, ER-004).
- Snapshot timing: `cmd/vacant/backup.go` previously waited 24 hours after
  start before the first snapshot, so deploys more frequent than once a day
  wrote none.

## Options

### A. Backblaze B2 private bucket on the free tier, B2 Native API with stdlib

- **Cost:** Backblaze B2 gives the first 10 GB of storage free with no
  credit card required [S1]. Ingress uploads and standard Class A/B/C API
  calls are free; downloads are free up to 3x average monthly stored data
  [S1].
- **Access and privacy:** a private bucket accessed by a standard
  application key restricted to that bucket [S2]. Only one maintainer can
  read the bucket for now; credentials stay outside the repository
  (ER-009).
- **Retention:** a bucket lifecycle rule covering the prefix `vacant-`
  hides and deletes copies older than 30 days [S3]. The bot does not delete
  objects from the bucket.
- **Upload protocol:** the B2 Native API uses HTTPS and JSON with HTTP
  Basic auth on `b2_authorize_account` [S4], taking `apiInfo.storageApi.apiUrl`
  and the bucket id directly from the `b2_authorize_account` response
  (because the key is write-only, so it does not call `b2_list_buckets`),
  followed by `b2_get_upload_url` [S5] and `b2_upload_file` [S6] with
  `X-Bz-File-Name` set to the snapshot's local file name
  (`vacant-<UTC time>.db` at the bucket root), `Content-Length` and
  `X-Bz-Content-Sha1` set to `do_not_verify` (the repository `no-weak-crypto`
  rule bans `crypto/sha1`, and HTTPS protects transport integrity [S6]).
  Go's standard library (`net/http`, `encoding/json`) covers every step with
  no new dependency.
- **Testability:** tested offline against `httptest.Server` (R-020).

### B. Backblaze B2 via the S3-compatible API or an external SDK

Rejected: AWS SigV4 signing or a third-party SDK adds signing code or a new
Go module in `go.mod` and `docs/DEPENDENCIES.md` (ER-003), while the B2
Native API needs only standard HTTPS requests.

### C. Discloud automatic backups (Diamond or Ruby plan)

Rejected: costs BRL 24.00 to 48.00 per month (ADR-017) and stays inside the
same hosting account rather than copying outside the host.

## Decision

Store off-host backup copies in a **private Backblaze B2 bucket** on the
free tier (10 GB) with no payment method on the account, using the **B2
Native API** implemented with the Go standard library only (option A).

- **Who can read it:** only one maintainer for now, using credentials held
  outside the repository (ER-009).
- **Retention:** keep the last 30 daily copies through a Backblaze B2
  bucket lifecycle rule on the prefix `vacant-`; the bot never deletes
  objects in the bucket.
- **Schedule and object key:** write a local snapshot at startup and then
  every 24 hours, keeping the newest seven locally, and upload each new
  snapshot to the root of the bucket under its local name
  (`vacant-<UTC time>.db`).
- **Configuration (R-016):** `B2_KEY_ID`, `B2_APPLICATION_KEY` and
  `B2_BUCKET`. When all three are unset, the bot writes local snapshots only
  and logs one warning at start. When one or two are set, startup fails and
  names the missing variables without printing any value.
- **Error handling:** an upload failure is logged without credentials,
  Discord user ids or job data, leaves the local snapshot intact and does
  not stop the bot.

## Consequences

- Easier: BRL 0 storage cost, no new Go dependency, and offline unit tests
  with `httptest.Server`.
- Harder: if the database ever grows enough that 30 daily copies exceed
  10 GB, retention or compression must be revisited before adding a payment
  method.
- Watch: lifecycle rules run as a daily background process, so permanent
  deletion can trail the 30 day mark by 24 to 48 hours [S3].
- Watch: whether Discloud keeps `/home/discloud` across a restart, an
  upload and a change of host is still not observed and must be recorded in
  `docs/runbooks/discloud-deploy.md`.

Accepted risks:

- A key with `writeFiles` can hide a file (`b2_hide_file` [S7]), and the
  lifecycle rule on the prefix `vacant-` then deletes the hidden file [S3].

## Sources

Accessed 2026-12-23, plus ADR-006 and ADR-017.

- [S1] Backblaze, B2 Cloud Storage pricing:
  <https://www.backblaze.com/cloud-storage/pricing>
- [S2] Backblaze, Application Keys:
  <https://www.backblaze.com/docs/cloud-storage-application-keys>
- [S3] Backblaze, Lifecycle Rules:
  <https://www.backblaze.com/docs/cloud-storage-lifecycle-rules>
- [S4] Backblaze, `b2_authorize_account`:
  <https://www.backblaze.com/apidocs/b2-authorize-account>
- [S5] Backblaze, `b2_get_upload_url`:
  <https://www.backblaze.com/apidocs/b2-get-upload-url>
- [S6] Backblaze, `b2_upload_file`:
  <https://www.backblaze.com/apidocs/b2-upload-file>
- [S7] Backblaze, `b2_hide_file`:
  <https://www.backblaze.com/apidocs/b2-hide-file>
