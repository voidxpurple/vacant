# ADR-017: Where the bot runs

Status: accepted
Date: 2026-12-02

## Question

Where does the bot run for the MVP, and what does it cost and require?
The answer must also settle two inputs of other ADRs: whether the bot
receives Discord interactions through a gateway connection or through
HTTP (ADR-004), and what the host must offer so that ADR-006 can pick
its storage. This ADR states a constraint for ADR-006. It does not
choose the storage engine.

## Context

`specs/002-foundations/spec.md` question Q5 leaves hosting open. The
README lists hosting as out of scope for v1: a container image is
delivered, not a deployment. This ADR picks the first place to run it.

What the bot needs, from the specs:

- A long-running process that collects on a schedule (R-035) and
  publishes to a forum channel through the Discord REST API.
- Persistence across restarts so that a job is never published twice
  (R-013).
- A health endpoint (R-017). The requirement asks for `GET /health` to
  be declared and to report liveness and readiness. It does not ask for
  reachability from outside the host.
- A search command. Discord delivers it either by a gateway connection
  (the default) or by HTTP to a public endpoint, and the two ways are
  mutually exclusive [S1].

Publishing needs only REST calls with the bot token. Only the search
command makes the delivery choice matter.

How the facts were observed: vendor pages and documentation were read
on 2026-12-02. A maintainer observed the Oracle sign-up flow, which has
no URL, and the Discloud account creation, plan table and VPS page.
The Discloud pages show prices only after a script runs. The rate BRL
5.59 per USD was read on dolarhoje.com. Card fees and taxes on a USD
charge were not evaluated. Prices are in USD, except Discloud prices,
which are in BRL.

## Options

### A. Oracle Cloud Always Free VM (rejected)

Rejected because a maintainer could not finish the sign-up (see
"Sign-up requirements" below). The rest of the evidence is kept so that
the option can be reopened if that changes.

- **Sign-up requirements:** observed by a maintainer on 2026-12-02, with
  billing country Brazil and a personal account. An earlier step asked
  for a Legal Company Name. The form then asked for a CNPJ, with no
  "Optional" mark and a placeholder in the CNPJ format
  (xxxxxxxx/xxxx-xx). The maintainer has no CNPJ and could not continue.
  Card: required, credit-like cards only [S3]. Country: Free Tier is
  offered in regions where Oracle Cloud Infrastructure is available
  [S12].
  - Source conflict: the docs.oracle.com sign-up page says to enter a
    CPF for Brazil [S13], the form asked for a CNPJ, and the FAQs say
    one account per legal entity [S12] or per person [S3].
- **Cost:** $0. Always Free gives 1,500 OCPU hours and 9,000 GB hours
  a month of Ampere A1, equal to 2 OCPUs and 12 GB. It also gives a
  total of 200 GB of block volume for boot volumes and block volumes
  combined, plus five volume backups [S2].
- **Uptime:** the page read states no SLA for Always Free. S2 says
  idle Always Free instances "may be reclaimed by Oracle". It deems an
  instance idle if, during 7 days, the 95th percentile of CPU and the
  network use are under 20%, and on A1 shapes the memory use is under
  20% too [S2]. A bot that mostly sleeps between collections can look
  idle.
- **Card:** required for sign-up. Oracle says verification holds are
  removed by the bank and are not actual charges, and it accepts only
  credit-like cards, no prepaid or single-use cards [S3]. It charges
  only for services above Always Free after an upgrade to Pay As You Go
  [S3]. A surprise charge needs an explicit upgrade.
- **Gateway and HTTP:** both. It is a plain VM that can have a public
  IP address [S2], so it can keep a gateway connection and can serve
  HTTPS. TLS is the operator's job.
- **Files survive deploys and restarts:** yes. The boot volume is
  persistent block storage [S2].
- **Health endpoint (R-017):** reachable on the public IP address, if
  the VM opens the port [S2]. Not tested, and the option is rejected.
- **Secrets:** an environment file readable only by the service user.
- **Backups:** the operator's job, plus up to five volume backups [S2].
- **Operations effort:** highest. The operator patches the OS and runs
  the service manager, TLS and the backup.

### B. Render, paid background worker

- **Sign-up requirements:** tax ID, company name and country: not
  verified. Card: optional on the Free plan [S5]; a paid service needs
  a payment method (not verified in the sign-up flow).
- **Cost:** a 512 MB instance costs $7 a month, a persistent disk
  costs $0.25 per GB a month, and the Hobby workspace costs $0 plus
  compute [S4]. With a 1 GB disk, my sum is $7.25 a month; the smallest
  disk size is not verified.
- **Free plan:** a free web service spins down after 15 minutes
  without inbound traffic and loses its local files [S5]. It is not
  an option: R-013 needs files that survive restarts.
- **Gateway and HTTP:** Render lists background workers as a service
  type for asynchronous jobs [S4]. A gateway connection is opened by
  the bot, so a worker should fit, but that is not verified. A paid web
  service could also receive HTTP.
- **Files survive deploys and restarts:** yes, only for the disk mount
  path, and only on a paid service [S5], [S14]. A disk allows one
  instance and removes zero-downtime deploys [S14].
- **Health endpoint (R-017):** a background worker does not expose a
  URL or an internal hostname [S20]. If the bot runs as a worker, the
  endpoint is not reachable. A web service would be needed. Render
  prices services and workers together [S4], and a disk attaches to a
  web service too [S20]. A paid web service is not spun down; that the
  gateway connection then stays up is not verified.
- **Secrets:** environment variables in the dashboard.
- **Backups:** automatic daily disk snapshots, kept for seven days
  [S14].
- **Operations effort:** low.

#### Variant B2: Render Free kept awake by external requests

A community member suggested keeping a free Render web service awake
with a request every few seconds, and the maintainer prefers HTTP
interactions. That is the only reason this variant was examined. It is
a variant of option B, not a new option.

- **Cost:** $0.
- **Limits [S5]:** a free web service spins down after 15 minutes
  without inbound traffic. Each workspace gets 750 free instance hours a
  month, and a spun-down service uses none. One always-on service uses
  744 hours in a 31-day month, so the hours cover one service. The
  included outbound bandwidth is limited, and replies to keep-alive
  requests count against it; its size was not read.
- **Gateway:** does not work. The bot opens the gateway connection
  itself, and only inbound traffic keeps the service awake [S5]. The
  variant means HTTP interactions.
- **Files:** local files are lost on redeploy, restart and spin down
  [S5]. R-013 would need a managed database, which ADR-006 chooses, not
  this ADR. Render's own free Postgres expires 30 days after creation
  [S5].
- **Terms:** the Render terms [S30] and the acceptable use policy [S31]
  were read. I found no sentence that names keep-alive requests. The
  policy forbids bypassing usage restrictions and imposing an
  unreasonable load [S31], and the Free page says not to use Free
  instances for production [S5]. Whether keep-alive requests are
  allowed is not verified.
- **Deadline:** Discord requires an initial response within 3 seconds
  of receiving the interaction, or the token is invalidated [S32]. A
  cold start after a missed request takes about one minute [S5], about
  20 times longer. The first interaction after any spin-down would
  fail, so the keep-alive must never leave a gap of 15 minutes.
- **Health endpoint (R-017):** a web service has a public URL, so it is
  reachable.

### C. Discloud

Note, 2026-12-20: on `docs.discloud.com/en/configurations/dockerfile` [S22],
the Dockerfile flow requires UID `1000:1000` (`USER 1000`), `/home/discloud`
and the application directory owned by `1000:1000`, `CMD` or `ENTRYPOINT`
pointing to the code in the image, and `/home/discloud` used as the persistent
volume for data written at run time (build-time writes there do not stick).
The documentation does not state whether Discloud runs a shell wrapper inside
the container, requires an `/etc/passwd` entry for UID `1000`, honors
`HEALTHCHECK`, or sets or preserves permissions on `/home/discloud` at the
first mount.

Plans per month, observed by a maintainer on 2026-12-02 on the plans
page [S6]:

| Plan     | BRL   | RAM    | vCPU      | Bots | Sites | Restart | Shared |
| -------- | ----- | ------ | --------- | ---- | ----- | ------- | ------ |
| Free     | 0     | 100 MB | not given | 1    | 0     | no      | no     |
| Gold     | 5.99  | 1 GB   | 1         | 10   | 0     | no      | no     |
| Platinum | 10.99 | 2 GB   | 2         | 20   | 4     | yes     | no     |
| Diamond  | 24.00 | 4 GB   | 4         | 40   | 8     | yes     | yes    |
| Ruby     | 48.00 | 8 GB   | 8         | 81   | 16    | yes     | yes    |

"Restart" is auto restart and "Shared" is shared access. Auto restart
is also yes on the Krypton and Sapphire plans, which the table above
leaves out, and shared access is yes only on Diamond and above.

The table also shows, for Platinum: "Sites e APIs" yes, DDoS
protection yes, database no, automatic backups no. For Gold: no
"Sites e APIs". For Diamond: database yes, snapshots no, automatic
backups no. For Ruby: snapshots and automatic backups yes.
Database and custom domain are yes only on Diamond and above. Team and
GitHub integration are locked on the Free plan, as a maintainer saw in
the dashboard.

- **Sign-up requirements:** observed by a maintainer on 2026-12-02: the
  maintainer connected through GitHub, and no tax ID, company name or
  card was asked. The payment step was not observed, so what a paid
  plan asks for (tax ID, card, accepted payment method) is not
  verified. Country: not verified. Paid plans are billed through
  Stripe subscriptions [S9].
- **Cost:** per month, in BRL, in the table above. Observed by a
  maintainer on 2026-12-02 on the plans page [S6].
- **Smallest plan that fits the needs:** an always-on process with auto
  restart and a site for `GET /health` is Platinum, BRL 10.99 a month.
  Gold has no site and no auto restart [S6].
- **Payment methods:** the footer of the plans page shows card, Pix,
  Stripe and PayPal icons. Which of them applies to a subscription is
  not verified.
- **Gateway and HTTP:** gateway on a bot, which is an application that
  runs continuously and needs no external port [S7]. Hosting an HTTP
  endpoint needs the Platinum plan or higher and a site that listens
  on port 8080 [S8].
- **Health endpoint (R-017):** needs a site, which needs Platinum or
  higher and port 8080 [S8]. On Gold the endpoint exists in the process
  but is not reachable from outside.
- **Surprise charge:** paid plans renew automatically, and canceling
  stops the renewal [S9]. Cancel before the renewal date to avoid it.
  Canceling early gives no partial refund, unless local consumer law
  requires one, and the resources stay active until the end of the
  paid period [S9]. The page does not state the upgrade and downgrade
  steps, the billing cadence, or what happens to apps on a smaller
  plan after a downgrade.
- **Deploy model:** the README says the project delivers a container
  image, but Discloud takes a `.zip` [S7]. What the pages say, each
  item only if a page says it:
  - Go runs. A Go page and a `go.mod` page exist; Discloud uses
    `go.mod` and `go.sum` "to download and verify modules before
    building your application", and `go` must be `major.minor` [S23],
    [S24]. The versions page lists `latest` and old versions; whether
    `latest` covers the project's Go version is not verified [S25].
  - Build on the server or prebuilt binary: the Go page tells to leave
    `bin/` and `*.exe` out of the zip [S23], and `discloud.config` has
    `BUILD` and `START` options [S26]. Whether a prebuilt Go binary can
    be started is not verified. Only Java is said to need a local build
    [S7].
  - Container image: a Dockerfile flow exists with `MAIN=Dockerfile` in
    `discloud.config`. Discloud builds the image from the Dockerfile in
    the zip and starts it as user 1000. A pull of a registry image is
    not described [S22]. So the README's container image is not used
    as it is.
  - Architecture: not verified.
  - Run-time files: in the Dockerfile flow, `/home/discloud` is a
    volume that survives restart and rebuild; other paths are lost on
    rebuild [S22]. For the plain Go flow the pages do not say whether a
    new upload keeps run-time files or replaces the app directory; a
    "commit" replaces files that exist at the same path [S27]. Which
    plans have the volume is not stated on the Dockerfile page.
  - Free plan always on: not verified. The pages say that the free plan
    does not expire [S28] and that a free app that stays offline is
    deleted after 30 days [S29].
  - Auto restart: `AUTORESTART=true` "ensures that the application
    restarts automatically in case of failure", for Platinum or higher
    [S26]. Whether it covers a crash of the process or only a manual
    restart is not stated in those words; not verified.
- **Artifact needed:** a zip with a `Dockerfile`, `discloud.config` and
  the program, where the Dockerfile uses a CGO-free linux binary
  (`CGO_ENABLED=0 GOOS=linux`, see ADR-004). This is a follow-up for an
  issue, not part of this ADR.
- **Gold:** no site and no automatic restart in the plan table [S6];
  gateway only; `GET /health` exists in the process but is not
  reachable from outside [S8].
- **Free plan:** Free is the decided plan (see Decision), deployed by
  zip upload. Its risks are listed under "Accepted risks" in
  Consequences. A test on Free does not prove the volume for Platinum.
- **Deploy automation:** what the pages say, and no more.
  - GitHub integration: an OAuth flow connects a GitHub account. At the
    first upload one chooses the repository and the branch. Discloud
    redeploys whenever new commits are pushed to that branch. It reads
    `discloud.config` at the repository root. The page states no plan
    requirement [S33]. It says to set production secrets at upload and
    never commit `.env`; editing variables later in the dashboard needs
    a paid plan, otherwise a `.env` file must be committed by hand
    [S33].
  - CLI: `discloud app commit <ID>` updates the files and
    `discloud app restart <ID>` restarts the app. Login takes a
    Discloud API token. Use in CI is not documented [S34].
  - API: every request needs the `api-token` header. The overview does
    not state upload or restart [S35].
  - A deploy by push has no pipeline gate: a push to the branch goes
    live without the repository checks. A GitHub Actions job could use
    the CLI instead, untested. CI files are protected paths, so this is
    a follow-up for an issue, not part of this ADR.
- **Backups:** the two sources disagree and this ADR picks neither.
  The backups page says automatic daily backups, kept about 7 days,
  need the Diamond plan or higher [S10]. The plans table shows
  automatic backups only on Ruby [S6]. Manual backups exist on every
  plan [S10].
- **Secrets:** environment variables [S7].
- **Operations effort:** low.

#### Discloud VPS (rejected)

Observed by a maintainer on 2026-12-02 on the VPS page [S36]. RAM costs
BRL 22.96 a month for 4 GB (minimum 4 GB, in steps of 4). An NVMe SSD
costs BRL 22.00 a month for 50 GB (minimum 50 GB, in steps of 50). The
minimum total is BRL 44.96 a month. The machine runs Linux (Ubuntu or
Debian) with root, IPv4 and IPv6 and unlimited traffic. It does not
depend on the bot and site plan. Windows is not available.

Rejected: the minimum is about four times Platinum (BRL 10.99) for root
access that nobody needs now.

### D. Fly.io

- **Sign-up requirements:** tax ID, company name and country: not
  verified. The sign-up was not observed.
- **Plan terms.** Two versions of the Fly.io free page [S18] are known,
  and which one applies is not verified.
  - Version fetched with curl on 2026-12-02, which also matches the
    pricing page [S11]. Quoted lines: "Every new Fly.io account starts
    on the Free plan. You get $1 of credit with no credit card, and $5
    of usage every month once you add a card."; "Members: 1. You can't
    invite other members."; "Machines: up to 3, with no performance
    Machines."; "Volumes: up to 5GB each."; "When you use up the $5,
    your organization moves to Pay As You Go automatically"; "the whole
    month's usage is billed at standard rates from the first cent, not
    just the usage above $5."
  - Version seen by a reader of the same URL: a trial of 2 VM hours or
    7 days, 10 machines, 20 GB of volume storage and 4 GB of memory per
    machine, where adding a credit card ends the trial. I could not
    reproduce it: two requests with different language headers returned
    the Free plan text above.
- **Cost:** one shared-cpu-1x Machine with 256 MB running all month
  costs $2.19, plus $0.02 per GB of outbound data; Fly.io's own
  example "A Discord bot or background worker running 24/7" totals
  $2.21 [S11]. A volume costs $0.15 per GB a month [S11]. With a 1 GB
  volume, my sum is $2.36 a month. Whether 256 MB is enough for the bot
  is not verified.
- **Surprise charge:** in the Free plan version above, going over $5
  moves the organization to Pay As You Go and bills the whole month at
  standard rates [S18]. In the trial version, adding a card ends the
  trial. Which one applies is not verified.
- **Gateway and HTTP:** both are possible. The Machine runs while its
  process runs. The restart policy `always` is recommended for
  always-on apps [S16]. Autostop works through Fly Proxy on services
  with an HTTP service, and a process group without one is never
  touched [S17]. A long-lived gateway connection on a Machine was not
  tested; Fly.io's own bot example [S11] is the only evidence.
- **Health endpoint (R-017):** exposing it as an HTTP service makes the
  Machine subject to autostop through Fly Proxy [S17]. Without
  `auto_stop_machines` in `fly.toml`, Machines stay running unless they
  exit or are stopped during a deploy or scaling [S21]. So the setting
  that keeps the Machine running is to leave `auto_stop_machines`
  unset. Fly.io's own advice is to set it to "stop" or "suspend" [S21],
  which this bot must not follow. Not tested.
- **Files survive deploys and restarts:** yes on a Fly Volume, no on
  the root file system, which is ephemeral [S15]. A volume lives on one
  server, attaches to one Machine and is not replicated; if the drive
  fails, the data is lost. Daily snapshots are kept 5 days by default
  and are not meant as the main backup [S15].
- **Secrets:** Fly.io has a secrets feature [S19]; how it stores them
  was not read.
- **Backups:** daily volume snapshots [S15], plus a scheduled copy of
  the data file to storage outside Fly.io.
- **Operations effort:** medium.

## Cost in one currency

Discloud prices are in BRL and Fly.io prices are in USD, so they cannot
be ranked without an exchange rate. Fly.io costs about USD 2.36 a month
(my sum in option D). Discloud Platinum costs BRL 10.99 a month. The
break-even of the list prices is 10.99 / 2.36, about 4.66 BRL per USD.
Below that rate Fly.io has the lower list price; above it Discloud
Platinum has, because the same USD price turns into more BRL.

Observed rate: dolarhoje.com showed USD 1.00 = BRL 5.59 on 2026-12-02
[S37]. It is a rate aggregator, not an official source. This compares
list prices: Fly.io is about BRL 13.19 a month (2.36 x 5.59) against
BRL 10.99 for Discloud Platinum. It holds only if Fly.io's list price is
billed in full, which was not verified (see option D). It is before card
fees and taxes on a USD charge, which were NOT evaluated. The result
flips below about 4.66.

## Decision

Run the bot on **Discloud** (option C) on the **Free plan**, deployed by
zip upload. A maintainer saw the GitHub integration locked on Free in
the dashboard, shown by a lock icon; the integration page [S33] states
no plan requirement.
Platinum (BRL 10.99 a month) is a possible later step, not a commitment.

**Why Discloud.** Free costs BRL 0. At account creation, a maintainer
observed on 2026-12-02 that no card, tax ID or company name was asked.
Discloud prices are listed in BRL; the billing currency was not
verified. Comparing list prices at the observed rate, Platinum is BRL
10.99 against BRL 13.19 for Fly.io (see "Cost in one currency").

**Not chosen.**

- Fly.io: its sign-up was not observed, and two versions of its free
  page conflict (a Free plan with a monthly allowance, or a trial that
  ends when a card is added), so its terms are not verified [S18].
- Render paid stays a documented alternative (option B).
- Oracle is rejected: its sign-up asks for a CNPJ (option A).
- The Discloud VPS is rejected: its cost and root access are not needed
  now.

**When to move to Platinum.** Only if one of these happens:

- The first-deploy checklist or real use shows that Free is not enough:
  RAM above 100 MB, crashes that need auto restart, or a process that
  does not stay always on.
- HTTP interactions are decided in ADR-004, because a site needs
  Platinum [S8].
- A maintainer decides to pay.

**Gate before going live.** The first-deploy checklist runs on Free
before the bot publishes to the real forum for the first time:

1. A file written at run time survives a restart and a new upload. R-013
   depends on it.
2. The gateway connection stays up for 24 hours.
3. The bot's RAM use fits in 100 MB.

If the file does not survive, the bot does not go live on Free and this
ADR is revisited (Platinum, Render paid or Fly.io).

**Delivery of interactions (answer for ADR-004):** gateway for now. HTTP
is a later decision in ADR-004. Before that decision, a maintainer must
check TLS on a Discloud site, because the page does not state it. What
[S1] says about HTTP:

- Interactions arrive in two mutually exclusive ways, by the gateway or
  by HTTP. Adding an Interactions Endpoint URL to the app settings opts
  in to HTTP.
- The endpoint must acknowledge `PING` and validate the
  `X-Signature-Ed25519` and `X-Signature-Timestamp` headers on every
  request. Discord also runs routine checks, including invalid
  signatures on purpose. If validation fails, Discord removes the URL
  and alerts by email and System DM.
- Whether a bot without a gateway connection shows as offline is not
  stated.
- No automatic fallback is described. Since the two ways are mutually
  exclusive, a hybrid would be a manual switch of the endpoint plus a
  restart of the bot.
- R-017 readiness mentions the Discord session, so an HTTP-only bot
  needs a spec change first (ER-001).

**Storage constraint (input for ADR-006, not an engine decision):** the
host must keep files across deploys and restarts. Discloud documents the
`/home/discloud` volume in the Dockerfile flow [S22]. Which plans have
it is not stated.

**Secrets:** Discloud environment variables, never the image, the logs
or the repository (R-016, ER-009).

**Backups:** the two Discloud sources disagree (see option C), so a
scheduled copy of the data file is kept outside the host. A maintainer
tests one restore.

## Consequences

- Easier: Free costs BRL 0 and asked for no card, tax ID or company name
  at account creation.
- Account: the Discloud account is in the name of its owner. A
  maintainer observed on 2026-12-02 that the owner is the only person
  who uses the account and the one who pays, and the maintainers accept
  this. The plan table shows shared access only on Diamond and above
  [S6]. If that owner leaves, the others may lose access to the app,
  its secrets and its data. Record the secrets and the restore steps
  outside the account.
- ADR-004 (PR #117) depends on this decision, gateway or HTTP, and will
  need an update once ADR-017 is accepted.
- Harder: each deploy is a manual zip upload, because a maintainer saw
  the GitHub integration locked on Free in the dashboard, and nothing
  gates it on the pipeline.

Accepted risks:

- No automatic restart on Free. The maintainers accept downtime of a
  non-critical bot.
- Always-on on Free is not verified.
- A free app that stays offline for 30 days is deleted [S29], so the
  runbook checks it monthly.
- 100 MB of RAM may not be enough.
- Run-time files on Platinum are not verified, and Discloud support was
  not contacted. A later move to Platinum needs the volume checked then.
- The gateway connection was not tested on any host.
- The payment step was not observed.
- What auto restart covers is not verified.

Follow-ups for issues:

- The first-deploy checklist in the Decision.
- A Dockerfile and `discloud.config` (Q5 in
  `specs/002-foundations/spec.md`).
- A runbook under `docs/runbooks/`.
- Deploy automation by GitHub Actions and the CLI.
- Evaluating a restart supervisor inside the container (not evaluated
  here).

## Note, 2026-12-21: the Free plan refuses the first app of the bot

This note records evidence for issue #419. It does not edit the Decision
text. That text still names the Free plan, and it is out of date on that
point: see "Plan in force" below.

### Plan in force

On 2026-12-21 the maintainer moved the project to the Platinum plan. From
that date the plan in force is Platinum. The platform (Discloud), the zip
upload and the gateway for Discord interactions stand; only the plan
changes. The Decision and Consequences text that names the Free plan is
not edited by this note.

### What was observed

All of this was observed by a maintainer on 2026-12-21. The times are
UTC-3. None of it has a screenshot in this repository. Up to the move to
Platinum the plan was Free.

- Creating a new app on Free was refused repeatedly, by the dashboard, by
  the Discord bot of Discloud and by the CLI. The CLI got HTTP 503 on the
  upload.
- One upload without a Dockerfile, a Go app with `go.mod` and `go.sum`,
  was accepted once on Free. Later attempts were refused again.
- The CLI answered that hosting a Dockerfile app needs at least the
  Platinum plan.

Detail of the tries on Free:

- Dashboard: the first upload of the bot was refused. The page of the new
  app said that the platform was handling a high demand of bots on the
  free plan, and that the user should buy a premium plan or try again
  later. The time of this try was not recorded.
- Discord bot of Discloud, two tries with two different accounts, at
  14:11 and 14:25: both answers said the same, a high demand on the free
  plan.
- CLI, version 2.11.2 of the npm package `discloud-cli`, logged in with a
  valid API token. `discloud app up` of the package of this repository,
  which has a Dockerfile, gave two answers:
  - About a minute before 14:43: HTTP 503 with a message key for an
    upload process error (`routes.upload.erro.process`).
  - At 14:43: `Discloud API: 401`, with a message in Portuguese that says,
    in substance, that hosting a Dockerfile requires at least the
    Platinum plan.

Observed on Platinum, after the move:

- The upload of the Dockerfile package was accepted and the app started.
- The first start exited because `DISCORD_TOKEN` was missing. An upload
  starts the app at once, before any variable can be set.
- After the variable was set in the dashboard and the app was rebuilt, the
  bot connected to Discord.

Reading, with its limits:

- The cause of the refusal on Free is not established. Two facts point to
  different causes. The CLI answer names Platinum for a Dockerfile app, a
  plan requirement. The high demand answer of the dashboard and of the
  Discord bot, repeated, and the acceptance of one upload without a
  Dockerfile followed by new refusals, do not fit a rule that depends on
  the Dockerfile alone. Whether the two answers have the same cause: not
  verified.
- The Platinum requirement for a Dockerfile app is the API answer of the
  CLI. It is not a documented rule. The documentation pages read state
  Platinum only for sites and APIs [S8], [S23], [S26], and the Dockerfile
  page states no plan [S22].
- The acceptance on Platinum shows that the Dockerfile package is
  accepted there.
- The 503 answers are not explained. Whether they were a passing error of
  the platform: not verified.
- The upload without a Dockerfile that was accepted once: what else it
  contained beyond `go.mod` and `go.sum`, and whether it ran, were not
  recorded.
- The bot connected to Discord once. How long it stayed up was not
  observed, so the 24 hour gateway check is still open.
- The runbook (section 3) tells to set the variables at the first upload,
  and the observation above shows that the app starts before they can be
  set. The runbook is not edited by this note.

On 2026-12-02 the same maintainer created the account without a refusal.
That step is the account, not an app, so the two are not comparable.

### How common is it, and when (question 1)

Result: no public report found. How common, how long it lasts, whether it
follows a time of the day and whether it stops: not verified. The tries of
the maintainer on one day show that the refusal was repeated, and that one
upload was accepted once between refusals. Their times were not recorded
except for the two Discord bot tries and the CLI tries above.

Read on 2026-12-21, each with what it states:

- [S38] Documentation index and full text of the Discloud docs. No page
  is titled for demand, queues, waiting lists or free plan capacity. The
  only mention of demand in the full text is about the domain given to a
  new subdomain. The pages show no update date.
- [S7] Bots page. Bots can run on any plan, the Free plan included, with
  limitations. It names no capacity limit.
- [S29] Offline applications page. Names the 30 day deletion of an
  offline free app. It names no refusal to create one.
- [S28] RAM page. States that the free plan does not expire. It names no
  refusal.
- [S45] Donations page. Compares Free with paid plans and says that
  inactivity limits may apply to Free. It names no capacity limit.
- [S42] Article by Discloud on host alternatives, shown dated 2026-12-20.
  Describes Free as enough to test a small bot. It names no refusal. It
  is a vendor article, so it is not independent.
- [S43] Discloud blog, newest posts dated 2026-11-17 to 2026-11-27. None
  is about demand, outages or the free plan.
- [S44] Discloud home page. Offers hosting that is free for ever and
  shows no notice about availability.
- [S6] Plans page. Shows no notice about the availability of Free.
- [S46] GitHub issue search for the Portuguese and English wording of the
  refusal, and the list of open issues of the CLI repository. Zero
  results and zero open issues. An unauthenticated search is not
  exhaustive, and closed issues of the CLI repository were not read.
- No status page of Discloud was found on the home page, the docs or
  GitHub (the repository path tried returned not found).

Not read, so the absence of a report proves nothing:

- Reddit and Stack Overflow: the fetch tool refused both.
- Reclame Aqui: access denied (HTTP 403).
- X, Trustpilot, forums and blogs outside Discloud: not searched.
- The Discloud Discord server, which the docs name as the support channel:
  needs an account, not read. This is where a report is most likely to be.

### Is there a documented way around it (question 2)

Result: no way is documented. Every page below was read on 2026-12-21 and
none states the refusal, a queue or a rule that differs by plan. The
tries of the maintainer show that the dashboard, the Discord bot and the
CLI all refused the creation of an app on Free on 2026-12-21. The one
upload that was accepted on Free was a Go app without a Dockerfile, and
it was accepted once only. No repeatable way around the refusal was
found on Free. The move to Platinum on the same day ended the need.

- [S39] Dashboard upload: refused on 2026-12-21.
- [S34] CLI: `discloud app up` compresses and uploads the folder, after a
  login with an API token. The page states no plan rule. Refused with
  HTTP 503 on the upload, and once with a 401 for the package with a
  Dockerfile, on 2026-12-21.
- [S40] API: the upload call takes a zip and an optional project, and a
  WebSocket upload also exists. It states no plan rule for the upload.
  Its errors for a plan limit are described only for other calls. The
  CLI answer names the API, so the CLI is probably not a separate path.
- [S41] Discord bot upload: needs a verified account in the Discloud
  Discord server, then a slash command. The page states no plan rule.
  Refused with the high demand answer on 2026-12-21, by two accounts.
- A Go app without a Dockerfile: accepted once on Free, with `go.mod` and
  `go.sum`, and refused again later. The pages that were read state no
  plan requirement for it. [S26] says the options `BUILD`
  and `START` set the build command and the start command by language,
  and that only `AUTORESTART` and a site need a plan. [S23] says Platinum
  is needed only for websites and APIs, and a bot runs on any plan [S7].
  A package for this flow would drop `MAIN=Dockerfile` and set `MAIN`,
  `BUILD` and `START` in `discloud.config`. What the docs do not say:
  - Go version: the versions page [S25] lists `latest`, 1.26 and 1.25 on
    2026-12-21. The `go.mod` of this repository says 1.27.5, and the Go
    pages say the `go` line is `major.minor` [S24]. Whether `latest`
    covers 1.27.5, and whether a three part version is accepted: not
    verified.
  - Build: [S24] says Discloud uses `go.mod` and `go.sum` to download and
    verify modules before building. Whether the build command can run
    `go build` for `./cmd/vacant`, whether the server has the network and
    the toolchain, whether `CGO_ENABLED=0` is honored, and where the
    binary must land for `START`: not verified. [S23] says to leave
    `bin/` out of the zip, which a build output may need.
  - Embedded files: the repository embeds YAML and SQL files with
    `//go:embed` (`internal/adapters/locale`, `internal/adapters/storage`).
    They are read at build time, so they work only if the build runs on
    the server with the sources present. The docs say nothing about
    it. Not verified.
  - Run-time files: the volume `/home/discloud` is documented only for
    the Dockerfile flow [S22]. For this flow, whether a file written at
    run time survives a restart and a new upload, which R-013 needs, is
    not verified.
  - Plan limit of this flow on Free (RAM, always on, build time): not
    verified.
- [S33] GitHub integration: the page states no plan requirement, but a
  maintainer saw it locked on Free, and [S45] says Git integration is
  limited or absent on Free. It would not avoid a creation refusal that
  is checked on the platform side. Not verified.
- Another type of app: a site needs Platinum or higher [S8], so it is no
  way around the refusal on Free.
- A new upload to an app that already exists is a commit, and the deploy
  script of the repository uses it [S27]. Whether the refusal applies to
  it: not verified.
- Whether a paid plan skips the refusal is implied by the answers the
  maintainer read, and no documentation states it. The CLI answer names
  Platinum for a Dockerfile app.

Tries that only the maintainer can make are in the session report of
issue #419, because each one needs the Discloud account.

### Plans (question 3)

Prices are the ones a maintainer read on 2026-12-02 on the plans page
[S6]. The page of 2026-12-21 loads its prices by script, and the fetch
did not run it, so the BRL prices were not read again on 2026-12-21.
The columns RAM, bots and sites were read again on 2026-12-21 and match
the table of option C. The vCPU, auto restart and shared columns could not
be read again, because their marks did not survive the fetch.

| Plan     | BRL   | Date read  | RAM    | Bots | Sites |
| -------- | ----- | ---------- | ------ | ---- | ----- |
| Free     | 0     | 2026-12-02 | 100 MB | 1    | 0     |
| Gold     | 5.99  | 2026-12-02 | 1 GB   | 10   | 0     |
| Platinum | 10.99 | 2026-12-02 | 2 GB   | 20   | 4     |

Which apps each plan accepted, from the tries of 2026-12-21. The Gold
cell is the CLI answer, not a documented rule and not a try on Gold:

| App                             | Free               | Gold      | Platinum  |
| ------------------------------- | ------------------ | --------- | --------- |
| Dockerfile package (current)    | refused            | not tried | accepted  |
| Go package without a Dockerfile | once, then refused | not tried | not tried |

On Gold the CLI answer says that a Dockerfile app needs at least
Platinum, so Gold is below the plan that the answer names. Gold itself
was not tried.

Which accepted risk of Consequences each plan removes, and which stays.
Except for the gateway row, this reads the plan table and the pages, and
none of it was tested on Gold or Platinum:

| Accepted risk                     | Free  | Gold      | Platinum  |
| --------------------------------- | ----- | --------- | --------- |
| No automatic restart              | stays | stays     | removed   |
| Always-on not verified            | stays | stays     | stays     |
| Offline app deleted after 30 days | stays | see below | see below |
| 100 MB of RAM may not be enough   | stays | removed   | removed   |
| Run-time files on the plan        | stays | stays     | stays     |
| Gateway not tested on any host    | stays | stays     | once      |
| Payment step not observed         | n/a   | stays     | done      |
| What auto restart covers          | n/a   | n/a       | stays     |

The gateway cell for Platinum means that the bot connected to Discord
once, and no 24 hour run was observed. The payment cell means that the
maintainer made the payment; what the step asked was not recorded here.

Reading of the table:

- Auto restart is a Platinum feature in the plan table [S6], and the
  config option that turns it on is for Platinum or higher [S26].
- Offline deletion: the rule is stated for free apps [S29]. The same page
  says that when a paid plan expires, one app stays online with 100 MB,
  as on Free. Whether the 30 day rule then applies to the kept app is not
  verified, so a paid plan removes the risk only while it is paid.
- Run-time files: the Dockerfile page does not say which plans have the
  volume [S22], so no plan removes this risk until a test shows it.
- New risk that ADR-017 does not list: the refusal itself. It was seen on
  Free, repeatedly, and it can block the first deploy and the recreation
  of the app after a loss (section 7 of the runbook). The pages read did
  not warn of it. ADR-017 lists Platinum as a later step; since
  2026-12-21 it is the plan in force.
- For a package without a Dockerfile, the plan table gives Gold only the
  RAM risk removed, and keeps the others. That was not tried on Gold.
- Automatic backups need Diamond or higher [S10]. The backups page of
  2026-12-21 still says so, which agrees with the backups page and not
  with the plan table that shows Ruby only. Neither Gold nor Platinum
  changes the need for the scheduled copy outside the host.
- A site, which HTTP interactions and a reachable `GET /health` need,
  exists only from Platinum [S8]. Gold changes neither.
- Billing: paid plans renew by subscription and can be canceled before
  the renewal [S9]. What the payment step asked and the accepted payment
  methods are not recorded in this note.

Is the plan table of option C still correct? The RAM, bots and sites
columns are confirmed on 2026-12-21. The BRL prices and the other columns
were not read again and stay as observed on 2026-12-02. The plans page now
also lists Sapphire and Krypton, which the table leaves out and which are
above the plans that matter here. The table has no row for the plan
needed by a Dockerfile app. The Free row is correct as far as it goes, but
creating an app on Free was refused repeatedly on 2026-12-21, and the CLI
answer names Platinum for a Dockerfile app. The documentation pages do
not state that rule, so the table cannot show it until a source does.

### Decisions that depend on the limits of Free

None of these was changed by this note.

- `docs/adr/0017-hosting.md`, Decision: the plan, "When to move to
  Platinum", and "Gate before going live".
- `docs/adr/0017-hosting.md`, Consequences: "Accepted risks" and
  "Harder" (manual zip upload).
- `docs/adr/0006-storage.md`, Context ("The bot runs as one process on
  Discloud Free") and Consequences (the 100 MB watch, the volume watch).
- `docs/adr/0004-discord-library.md`, "Checks before any HTTP decision
  (ADR-017)": a site needs Platinum.
- `docs/adr/0015-scheduler.md`, the option that uses a platform cron:
  the chosen host has no cron feature on record.
- `docs/runbooks/discloud-deploy.md`: section 2 (first upload by hand),
  section 3 (variables cannot be edited on Free), section 4 (automatic
  deploy), section 5 (the checklist, 5.2 always-on, 5.3 RAM 100 MB),
  section 6 (monthly check, no auto restart) and section 7 (single owner).
- `docs/adr/0017-hosting.md`, option C ("Deploy model", "Artifact
  needed") and Decision ("Storage constraint"): the zip with a Dockerfile
  and the volume `/home/discloud`.
- `infra/Dockerfile`, `scripts/package-discloud.sh` and
  `docs/runbooks/discloud-deploy.md` section 1 (build the zip): the
  Dockerfile package that was refused.
- `discloud.config`: `RAM=100`, the Free limit, and `MAIN=Dockerfile`.
- `scripts/deploy-discloud.sh` and `.github/workflows/deploy.yml`: the
  automatic deploy commits to an existing app, so the first app must
  exist before they work.
- `specs/002-foundations/spec.md`, the line that answers Q5 with the
  Free plan.

## Sources

Accessed 2026-12-02.

- [S1] Discord, Interactions overview:
  <https://docs.discord.com/developers/interactions/overview>
- [S2] Oracle, Always Free resources:
  <https://docs.oracle.com/en-us/iaas/Content/FreeTier/freetier_topic-Always_Free_Resources.htm>
- [S3] Oracle, Cloud Free Tier FAQ:
  <https://www.oracle.com/cloud/free/>
- [S4] Render, pricing: <https://render.com/pricing>
- [S5] Render, Deploy for Free: <https://docs.render.com/free>
- [S6] Discloud, plans: <https://discloud.com/plans>
- [S7] Discloud, bots:
  <https://docs.discloud.com/en/getting-started/bots>
- [S8] Discloud, websites and APIs:
  <https://docs.discloud.com/en/getting-started/websites-and-apis>
- [S9] Discloud, subscription management:
  <https://docs.discloud.com/en/faq/general-questions/subscription-management>
- [S10] Discloud, backups:
  <https://docs.discloud.com/en/platform-features/backups>
- [S11] Fly.io, resource pricing:
  <https://fly.io/docs/about/pricing/>
- [S12] Oracle, Free Tier FAQ in Portuguese:
  <https://www.oracle.com/br/cloud/free/faq/>
- [S13] Oracle, Sign Up for the Free Oracle Cloud Promotion:
  <https://docs.oracle.com/en-us/iaas/Content/GSG/Tasks/signingup_topic-Sign_Up_for_Free_Oracle_Cloud_Promotion.htm>
- [S14] Render, persistent disks: <https://render.com/docs/disks>
- [S15] Fly.io, Fly Volumes overview:
  <https://fly.io/docs/volumes/overview/>
- [S16] Fly.io, Machine restart policy:
  <https://fly.io/docs/machines/guides-examples/machine-restart-policy/>
- [S17] Fly.io, long-running tasks and machine lifecycle:
  <https://fly.io/docs/blueprints/long-running-tasks/>
- [S18] Fly.io, Free plan: <https://fly.io/docs/about/free-trial/>
- [S19] Fly.io, secrets: <https://fly.io/docs/apps/secrets/>
- [S20] Render, service types:
  <https://render.com/docs/service-types>
- [S21] Fly.io, Fly Proxy autostop/autostart:
  <https://fly.io/docs/reference/fly-proxy-autostop-autostart/>
- [S22] Discloud, Dockerfile:
  <https://docs.discloud.com/en/configurations/dockerfile>
- [S23] Discloud, Go:
  <https://docs.discloud.com/en/development-environment/supported-languages/go>
- [S24] Discloud, Go go.mod:
  <https://docs.discloud.com/en/development-environment/supported-languages/go/go.mod>
- [S25] Discloud, language versions:
  <https://docs.discloud.com/en/configurations/discloud.config/versions>
- [S26] Discloud, discloud.config:
  <https://docs.discloud.com/en/configurations/discloud.config>
- [S27] Discloud, how to commit:
  <https://docs.discloud.com/en/faq/general-questions/how-to-commit>
- [S28] Discloud, how does RAM work:
  <https://docs.discloud.com/en/faq/general-questions/how-does-ram-work>
- [S29] Discloud, diagnosing offline applications:
  <https://docs.discloud.com/en/faq/troubleshooting-solutions/diagnosing-offline-applications>
- [S30] Render, terms of service: <https://render.com/terms>
- [S31] Render, acceptable use policy:
  <https://render.com/acceptable-use>
- [S32] Discord, receiving and responding to interactions:
  <https://docs.discord.com/developers/interactions/receiving-and-responding>
- [S33] Discloud, GitHub integration:
  <https://docs.discloud.com/en/deployment-methods/github-integration>
- [S34] Discloud, CLI: <https://docs.discloud.com/en/deployment-methods/cli>
- [S35] Discloud, API overview:
  <https://docs.discloud.com/en/api-and-sdks/api-overview>
- [S36] Discloud, VPS plans (observed by a maintainer, who saw the same
  information without a login): <https://discloud.com/vps>
- [S37] dolarhoje.com, dollar rate (aggregator, not an official source):
  <https://dolarhoje.com/>

Added by the note of 2026-12-21, accessed 2026-12-21. The pages show no
update date unless stated.

- [S38] Discloud, documentation index and full text:
  <https://docs.discloud.com/llms.txt> and
  <https://docs.discloud.com/llms-full.txt>
- [S39] Discloud, dashboard upload:
  <https://docs.discloud.com/en/deployment-methods/dashboard>
- [S40] Discloud, API applications reference:
  <https://docs.discloud.com/en/api-and-integrations/api-overview/applications>
- [S41] Discloud, upload by the Discord bot:
  <https://docs.discloud.com/deployment-methods/discord-bot>
- [S42] Discloud on DEV Community, host alternatives, dated 2026-12-20
  (vendor article, not independent):
  <https://dev.to/discloud/discord-bot-hosting-alternatives-heroku-vs-railway-render-vps-discloud-2026-oon>
- [S43] Discloud, blog: <https://blog.discloud.com/>
- [S44] Discloud, home page: <https://discloud.com/>
- [S45] Discloud, donations and plan comparison:
  <https://docs.discloud.com/en/about/donations>
- [S46] GitHub, issue search for the refusal wording and the issues of
  the Discloud CLI repository:
  <https://github.com/search?q=%22alta+demanda%22+discloud&type=issues>
  and <https://github.com/discloud/cli/issues>
