# ADR-017: Where the bot runs

Status: proposed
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
on 2026-12-02. The Oracle sign-up flow was observed by a maintainer on
the same day, in the form itself; it has no URL. Nothing else in the
sign-up flows of the other options was observed, because a sign-up
form is visible only inside the flow. Prices are in USD unless said
otherwise, except Discloud, whose prices are in BRL. The exchange rate
and the card fees that a payer in Brazil faces were not evaluated, so
no cost here is the amount a Brazilian card will be billed. The
Discloud prices come from the plans page, observed by a maintainer
(option C); nothing is filled from memory.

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
GitHub integration are locked on the Free plan.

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
- **Free plan:** it can be used at no cost to test the zip, but a test
  on the Free plan does not prove the volume for Platinum. This ADR
  does not recommend it for production, because the pages do not say
  that it keeps the process always on.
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
  verified. Card: not needed for the one-time $1 credit, which expires
  after 7 days; needed for the monthly $5 of usage [S18].
- **Cost:** one shared-cpu-1x Machine with 256 MB running all month
  costs $2.19, plus $0.02 per GB of outbound data; Fly.io's own
  example "A Discord bot or background worker running 24/7" totals
  $2.21 [S11]. A volume costs $0.15 per GB a month [S11]. With a 1 GB
  volume, my sum is $2.36 a month. Whether 256 MB is enough for the bot
  is not verified.
- **Surprise charge:** a card on the Free plan does not move the
  organization to Pay As You Go. If usage goes over $5, the organization
  moves to Pay As You Go and the whole month is billed at standard
  rates [S18]. Prevention: keep one small Machine and one small volume,
  and watch the Billing page.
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
- **Free plan limits:** one member, up to 3 Machines, volumes up to
  5 GB each [S18].
- **Secrets:** Fly.io has a secrets feature [S19]; how it stores them
  was not read.
- **Backups:** daily volume snapshots [S15], plus a scheduled copy of
  the data file to storage outside Fly.io.
- **Operations effort:** medium.

## Cost in one currency

Discloud prices are in BRL and Fly.io prices are in USD, so they cannot
be ranked without an exchange rate. Fly.io costs about USD 2.36 a month
(my sum in option D). Discloud Platinum costs BRL 10.99 a month. The
break-even is 10.99 / 2.36, about 4.66 BRL per USD. Below that rate
Fly.io is cheaper; above it Discloud Platinum is cheaper, because the
same USD price turns into more BRL.

Observed rate: dolarhoje.com showed USD 1.00 = BRL 5.59 on 2026-12-02
[S37]. It is a rate aggregator, not an official source. At that rate
Fly.io is about BRL 13.19 a month (2.36 x 5.59) against BRL 10.99 for
Discloud Platinum, so Platinum is cheaper, before card fees and taxes
on a USD charge. Those fees and taxes for a Brazilian payer were NOT
evaluated. The maintainers must check the rate again on the decision
day, because the result flips below about 4.66.

## Decision

This ADR gives a decision rule, not a verdict. Maintainers fill in the
missing observations and then apply the rule. The shortlist is Fly.io
(option D) and Discloud Platinum (option C). Render paid (option B)
stays as a documented alternative. Oracle (option A) is rejected.

Observations that decide the choice. "Not verified" means that nobody
has observed it, and no need is claimed as met on that evidence.

| Condition                  | Fly.io          | Discloud Platinum |
| -------------------------- | --------------- | ----------------- |
| Sign-up, individual in BR  | not verified    | partly observed   |
| Run-time files survive     | yes, volume     | see note below    |
| Health reachable (desired) | not tested      | yes, site [S8]    |
| Gateway connection held    | not tested      | not tested        |
| Cost per month             | USD 2.36        | BRL 10.99         |

Note on Discloud run-time files: the volume is documented for the
Dockerfile flow [S22]. Which plans have the `/home/discloud` volume is
not stated. A test on the Free plan does not prove it for Platinum.

"Sign-up, individual in BR" means that the sign-up accepts an
individual in Brazil without a CNPJ. For Discloud, account creation
through GitHub asked for no tax ID, company name or card; the payment
step was not observed. For Fly.io the volume is in [S15]
and the health endpoint depends on `auto_stop_machines` [S21].

The rule:

1. Drop any shortlist option whose sign-up does not accept an
   individual in Brazil without a CNPJ, or whose run-time files do not
   survive.
2. Reachability of the health endpoint from outside is desirable, not
   a reason to drop an option, because R-017 does not ask for it. The
   maintainers weigh it as a preference. R-017 itself stays.
3. If both remain, pick the cheaper one at the exchange rate of the
   decision day (see "Cost in one currency"): Fly.io below about 4.66
   BRL per USD, Discloud Platinum above it.
4. If one remains, pick it. If none remains, use Render paid as a web
   service with a persistent disk, after its own unverified points
   (sign-up, gateway on a web service, minimum disk size) are observed.

Parts of the decision that do not depend on the host:

- **Delivery of interactions (answer for ADR-004):** gateway connection
  for now. It is the Discord default [S1] and needs no public HTTPS
  endpoint for commands. Every shortlist option can keep a gateway
  connection in principle; none was tested. What [S1] says about HTTP:
  - Interactions arrive in two mutually exclusive ways, by the gateway
    or by HTTP. Adding an Interactions Endpoint URL to the app settings
    opts in to HTTP.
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
- **Storage constraint (input for ADR-006, not an engine decision):** a
  local file requires a host that keeps files across deploys and
  restarts. Fly.io keeps them on a Fly Volume and not on the root file
  system [S15].
- **Secrets:** the host's own secret or variable store, never the
  image, the logs or the repository (R-016, ER-009).
- **Backups:** the host's snapshots where they exist (Fly.io volume
  snapshots [S15]; the Discloud sources disagree, see option C) plus a
  scheduled copy of the data file to storage outside the host. A
  maintainer tests one restore before accepting this ADR.

Why not the others, on the criteria that differ:

- Render paid costs more than Fly.io, about USD 7.25 against USD 2.36
  by my sums. A worker's health endpoint is not reachable from outside
  [S20], which is desirable and not required.
- Oracle: the sign-up could not be finished without a CNPJ.

## Consequences

- Easier: both shortlist options are cheap.
- Account: the account of the chosen host will be in the name of the
  maintainer who signs up. This ADR does not choose who. The Fly.io
  Free plan allows one member and cannot invite others [S18]. On
  Discloud, a maintainer observed on 2026-12-02 that the account owner
  is the only person who uses the account and the one who pays, and the
  maintainers accept this. The plan table shows shared access only on
  Diamond and above [S6]. If that owner leaves, the others may lose
  access to the app, its secrets and its data. Record the secrets and
  the restore steps outside the account.
- ADR-004 (PR #117) depends on this decision, gateway or HTTP, and will
  need an update once ADR-017 is accepted.
- Harder: a Fly Volume is on one server and not replicated, so a drive
  failure loses the data until the backup is restored.
- Open for a maintainer, each one not verified:
  - the sign-up for a Brazilian individual on Fly.io (tax ID, company
    name, card), and the Discloud payment step (tax ID, card, accepted
    payment method);
  - a long-lived gateway connection on a Fly Machine and on Discloud,
    and 256 MB being enough on Fly.io;
  - the health endpoint on Fly.io with `auto_stop_machines` unset;
  - ask Discloud support whether the Platinum plan has the
    `/home/discloud` volume;
  - the exchange rate on the decision day, and card fees;
  - the Render minimum disk size, a gateway on a Render web service and
    the Render sign-up requirements;
  - whether Render allows keep-alive requests on a Free web service,
    and the size of its outbound bandwidth allowance (variant B2).
- Follow-ups for issues, not for this ADR: a Dockerfile (Q5 in
  `specs/002-foundations/spec.md`) and a runbook under
  `docs/runbooks/`.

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
- [S36] Discloud, VPS plans (observed by a maintainer):
  <https://discloud.com/vps>
- [S37] dolarhoje.com, dollar rate (aggregator, not an official source):
  <https://dolarhoje.com/>
