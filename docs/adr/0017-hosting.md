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
- A health endpoint (R-017).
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
otherwise. Discloud shows its prices only after a script runs in the
browser, so no price of its paid plans could be read; that gap is
stated below and not filled from memory.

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
  - Source conflict. The page "Sign Up for the Free Oracle Cloud
    Promotion" on docs.oracle.com says: "For Brazil, enter your CPF
    number for tax purposes in the format xxxxxxxxx-xx." [S13]. The
    maintainer's form asked for a CNPJ. The date 2024-02-13 given for
    that page comes from the maintainer; the text I fetched shows only
    a 2026 copyright line.
  - The eligibility sentence of the Brazilian FAQ [S12] reads, exactly:
    "Uma conta Oracle Cloud Free Trial ou Always Free por pessoa
    jurídica." The English FAQ [S3] reads: "One Oracle Cloud Free Trial
    or Always Free account is permitted per person." Two readings
    appeared, "per person" and "per legal entity". I read the
    Portuguese page as "per legal entity", since "pessoa jurídica" is
    the legal term for a company, and that agrees with the CNPJ in the
    form. The English page says "person".
  - Which reading Oracle applies to a personal account in Brazil is not
    verified.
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
- **Secrets:** an environment file readable only by the service user.
- **Backups:** the operator's job, plus up to five volume backups [S2].
- **Operations effort:** highest. The operator patches the OS and runs
  the service manager, TLS and the backup.

### B. Render

- **Cost:** web services have a Free plan. A paid instance with 512 MB
  RAM costs $7 a month and a Hobby workspace costs $0 plus compute
  [S4]. Persistent disks cost $0.25 per GB a month [S4].
- **Sign-up requirements:** tax ID, company name and country: not
  verified. Card: optional on the Free plan [S5].
- **Free plan limits:** a free web service spins down after 15 minutes
  without inbound traffic and takes about one minute to start again.
  Free instance hours are 750 a month [S5].
- **Card:** a card is optional. If the outbound bandwidth runs out
  and no payment method exists, Render suspends the free services for
  the rest of the month instead of charging. With a card it bills the
  extra, and a spend limit applies to build minutes [S5]. To avoid a
  surprise charge, add no card while on Free, or set the spend limit
  once a card exists.
- **Gateway and HTTP:** a free web service can receive HTTP, but it
  sleeps after 15 minutes and a cold start of about one minute [S5]
  is far longer than a slash command reply can wait (Discord's reply
  window was not read for this ADR). A gateway connection is opened by
  the bot, not received, and the page counts only inbound HTTP and
  WebSocket traffic as activity [S5], so the service would spin down
  and drop it. Always-on needs a paid instance.
- **Files survive deploys and restarts:** no on Free. Local files,
  including SQLite, are lost on redeploy, restart and spin down. Only
  paid services can attach a persistent disk [S5].
- **Secrets:** environment variables in the dashboard.
- **Backups:** none on the free tier of the pieces that matter.
- **Operations effort:** low.

### C. Discloud

- **Cost:** the pricing page lists a Free plan with 100 MB RAM, 1 bot
  and 0 sites, and paid plans named Gold (1 GB RAM, 1 vCPU), Platinum,
  Diamond and above [S6]. The prices did not load without a browser
  and are not stated here. A maintainer must read them before
  accepting this option.
- **Sign-up requirements:** tax ID, company name, card and country:
  not verified. Paid plans are billed through Stripe [S9].
- **Gateway and HTTP:** gateway only on Free. A bot is an application
  that runs continuously and needs no external port [S7]. Hosting an
  HTTP endpoint needs the Platinum plan or higher and a site that
  listens on port 8080 [S8].
- **Card:** paid plans are billed through Stripe subscriptions that
  renew automatically, and canceling stops the renewal [S9]. The
  surprise charge is the renewal, so cancel before the date to stop it.
- **Files survive deploys and restarts:** not stated in the pages
  read. The docs describe manual backups on every plan and automatic
  daily backups, kept about 7 days, from Diamond [S10]. A run-time
  file must be treated as at risk until a maintainer tests it.
- **Secrets:** environment variables [S7].
- **Operations effort:** low.

### D. Fly.io

- **Cost:** the smallest always-on Machine costs $2.19 per 30 days
  plus outbound transfer at $0.02 per GB. New accounts start on a
  Free plan with $1 of credit and no card; $5 of usage a month once a
  card is added [S11].
- **Sign-up requirements:** tax ID, company name and country: not
  verified. Card: not needed for the $1 starting credit, needed for
  the monthly $5 [S11].
- **Gateway and HTTP:** not verified. The pages read do not say. A
  maintainer must confirm it before choosing this option.
- **Files survive deploys and restarts:** not verified. The Volumes
  page was not read. The pricing page lists volumes as a billed
  resource [S11].
- **Operations effort:** medium.

## Decision

Run the bot on one **Oracle Cloud Always Free VM** (option A), as one
container or binary, with its data file on the boot volume.

- **Delivery of interactions:** **gateway connection** (answer for
  ADR-004). It is the Discord default [S1], needs no public HTTPS
  endpoint, no certificate and no signature check, and works on the
  VM. HTTP interactions stay possible later because the VM has a
  public address, so the choice does not lock the project in.
- **Storage constraint (input for ADR-006, not an engine decision):** a
  local file requires a host that keeps files across deploys and
  restarts. Each option below states whether it does. If the chosen host
  does not, ADR-006 cannot use a local file.
- **Cost:** $0 a month.
- **Secrets:** an environment file outside the repository, mode 0600,
  owned by the service user. The bot token and any API key never enter
  the image, the logs or the repository (R-016, ER-009).
- **Backups:** a scheduled job copies the SQLite file (using the
  database's own backup command, not a raw copy of a live file) to
  storage outside the VM. A maintainer tests one restore before
  accepting this ADR.
- **Card and surprise charge:** the card is only for identity
  verification [S3]. Do not upgrade the account to Pay As You Go; the
  account then cannot bill for anything above Always Free. Keep the
  VM within the Always Free shapes and check the cost report after
  creation.

Why not the others: Render Free loses its files and sleeps, so it
fails R-013 and the gateway. Discloud's prices were unreadable and its
Free plan cannot host the health endpoint as a site, and the run-time
file question is open. Fly.io needs a card, is not free, and two of
its facts are unverified.

## Consequences

- Easier: no cost, a persistent file, both delivery modes available.
- Harder: the operator patches the OS, sets up the service manager,
  runs the backup and watches the idle reclamation rule. The bot
  should keep the CPU busy enough, or a maintainer should accept that
  Oracle may reclaim it and restore from the backup.
- Watch: Oracle can change Always Free terms. Re-read [S2] and [S3]
  before relying on them.
- Follow-ups for issues, not for this ADR: a Dockerfile (Q5 in
  `specs/002-foundations/spec.md`), a runbook under `docs/runbooks/`
  for the VM, secrets and the restore test.
- Open for a maintainer: the paid prices of Discloud and the Fly.io
  interaction and file facts were not verified.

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
