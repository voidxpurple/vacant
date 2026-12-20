# ADR-004: Discord library or none

Status: accepted
Date: 2026-12-02

Note, 2026-12-19: the bot now speaks `en` until `/vacant setup` records
another locale (R-018 of `specs/004-publish-jobs/spec.md`), and the search
command is `/jobs search` in `en` and `/vagas buscar` in `pt-BR` (R-014 of
`specs/006-search-jobs/spec.md`). The rest of this decision stands.

## Question

Which way of talking to Discord fits this bot: `discordgo`, another Go
library, or the REST and gateway API with the standard library only?

The bot needs nine things:

1. connect to the gateway;
2. receive slash commands;
3. create forum posts with applied tags (R-008 of
   `specs/004-publish-jobs/spec.md`);
4. edit forum tags (R-008);
5. respect rate limits;
6. answer an interaction with an ephemeral flag, a deferred reply and a
   followup message (the results of `/vagas buscar`, R-014 of
   `specs/006-search-jobs/spec.md`, are ephemeral);
7. message components, as a conditional need: `specs/006-search-jobs` does
   not say how result pages are navigated, so buttons are needed only if
   the spec chooses them;
8. read the roles of the member from an interaction (R-015);
9. shut down gracefully and read the connection state (issue M2-05:
   connect, reconnect, shutdown, probe).

Needs 1 to 5 are the first list; needs 6 to 9 come from the specs and the
issues. `/vagas buscar` is a slash command, so it needs (2).

## Context

`specs/002-foundations/spec.md` keeps the Discord client behind a port in
`internal/app` and the adapter in `internal/adapters/discord`. The domain
never sees a library type. ER-003 asks an entry in `docs/DEPENDENCIES.md`
for each new module.

Discord documents the limits that matter here:

- The forum tag and post limits are not decided here: R-008 of
  `specs/004-publish-jobs/spec.md` states them and ADR-005 (issue #49)
  records them.
- "Start Thread in Forum or Media Channel" takes `applied_tags` [S1].
- "Modify Channel" takes `available_tags` [S1].
- The HTTP API allows 50 requests per second per bot, and 429 answers carry
  `Retry-After`, `X-RateLimit-Bucket` and `X-RateLimit-Scope` [S2].
- The gateway allows 120 events per 60 seconds per connection and drops the
  connection above it [S3].
- A dropped gateway connection resumes with Op 6 using the
  `resume_gateway_url` and the last sequence number, or identifies again
  [S3].

### How the evidence was gathered

All observations were made on 2026-12-02, from the source at each release
tag, with `gh api repos/<owner>/<repo>/contents/<path>?ref=<tag>`, the
module proxy for the latest version, and `gh repo view` for license and
archive status. Nothing here comes from memory. The only code run was
the build spikes in "Spike result"; nothing was run against Discord.

### Criterion

The decision order is: needs covered first, then maintenance, then the
number of compiled modules. ADR-003 defines dependency cost for pipeline
tools (binaries, runtimes and pins); this ADR does not apply that
definition, because a library is compiled into the bot and is not a
pipeline tool.

## Options

### Candidates

| | `discordgo` | `disgo` | `arikawa` |
| --- | --- | --- | --- |
| Version | v0.29.0 [S4] | v0.20.0 [S8] | v3.6.0 [S12] |
| Release date | 2025-05-24 | 2026-11-06 | 2025-09-04 |
| Last push | 2026-02-14 | 2026-12-02 | 2026-11-16 |
| License | BSD-3-Clause [S5] | Apache-2.0 [S9] | ISC [S13] |
| Archived | no | no | no |
| Open issues | 234 | 16 | 38 |
| Required modules | 2 [S25] | 9 (8 direct) [S10] | 5 (4 direct) [S14] |

Open issue counts come from `gh api repos/<owner>/<repo>`. They are raw
data and are not comparable across projects of different size, so the
decision does not use them. Required
modules are the lines of `go.mod`; the compiled modules are in "Spike
result".
All three are full releases, not pre-releases.
`disgo` and `discordgo` are v0.x, so their API may break; `arikawa` is v3.
The release notes of `disgo` v0.18.0 [S49] and v0.19.0 [S50] have a
"Breaking Changes" section, and those of v0.20.0 [S8] have none. The
v0.20.0 notes announce a fix for a `GUILD_CREATE` unmarshal crash [S8].

### Coverage of needs 1 to 5

| Need | `discordgo` | `disgo` | `arikawa` |
| --- | --- | --- | --- |
| 1 Gateway | yes [S7] | yes [S11] | yes [S15] |
| 2 Slash commands | yes [S6] | yes [S24] | yes [S16] |
| 3 Forum post with tags | yes [S6] | yes [S17] | no [S18] |
| 4 Edit forum tags | yes [S6] | yes [S19] | yes [S18] |
| 5 Rate limits | yes [S6] | yes [S20] | yes [S21] |

- **`discordgo`.** Need 2: `ApplicationCommandCreate` and
  `ApplicationCommandBulkOverwrite` in `restapi.go`. Need 3:
  `ForumThreadStartComplex(channelID, *ThreadStart, *MessageSend)` posts
  to the channel threads endpoint, and `ThreadStart.AppliedTags` is
  `[]string` with the comment "forum threads only". Need 4:
  `ChannelEditComplex` takes `ChannelEdit.AvailableTags`. Need 1 and the
  reconnect: `Open` sends Identify when the session id and the sequence
  are both empty and Op 6 Resume otherwise [S7]. With
  `ShouldReconnectOnError`, the `reconnect` loop calls `Open` again and
  doubles its wait up to 600 seconds [S7]. `discordgo.New` sets
  `ShouldReconnectOnError` and `ShouldRetryOnRateLimit` to true and
  `MaxRestRetries` to 3 [S26]; the struct zero values are false, so the
  adapter must build the session with `New` and no flag has to be set.
  Need 5: a per-bucket limiter with a global lock fed by the
  `X-RateLimit-*` headers [S22]; on 429 it sleeps `retry_after` and
  retries while `ShouldRetryOnRateLimit` is true, and it returns a
  `RateLimitError` when it is false [S6]. It retries 502 up to
  `MaxRestRetries` [S6].
- **`disgo`.** Need 3: `rest.Threads.CreatePostInThreadChannel` takes
  `discord.ThreadChannelPostCreate`, which has
  `AppliedTags []snowflake.ID` [S17]. Need 4: `ChannelUpdate` for guild
  forum channels has `AvailableTags *[]ChannelTag` [S19]. Need 1: the
  gateway config has `AutoReconnect`, default true, a `ResumeURL`, a
  gateway send rate limiter and an identify rate limiter [S11]. Need 5:
  `rest_rate_limiter.go` keeps buckets and a global limit [S20].
- **`arikawa`.** Need 3 fails at v3.6.0: `api.StartThreadData` has `Name`,
  `AutoArchiveDuration`, `Type` and `Invitable` only, no `applied_tags` and
  no first message [S18]. This does not rest on one file: the whole
  v3.6.0 source tree (the tag tarball, `gh api
  repos/diamondburned/arikawa/tarball/v3.6.0`) was searched for
  `applied_tags`, and the string appears twice. One is the `Channel`
  struct in `discord/channel.go`, which reads the tags of a thread, and the
  other is `ModifyChannelData` in `api/channel.go`, which edits a channel.
  No request type for starting a thread has it. The same search found no
  function with "forum" in its name.
  Need 4: `ModifyChannelData.AvailableTags` exists [S18]. Need 1: the
  gateway resumes when it has a session id and sequence, and its default
  reconnect delay is 4 seconds plus 2 seconds per try [S15]. Need 5:
  `api/rate` keeps per-bucket and global locks and reads `Retry-After`
  [S21]. A raw HTTP call could fill the gap, but then the library does not
  cover the need.

### How each candidate handles a 429

Discord asks the app to rely on `Retry-After` or the `retry_after` field
and to group limits by `X-RateLimit-Bucket` [S2].

- **`disgo`.** `rest_rate_limiter.go` reads `X-RateLimit-Global`,
  `X-RateLimit-Remaining`, `X-RateLimit-Reset` and `Retry-After`. On a 429
  it parses `Retry-After` with `strconv.Atoi`, so a value that is not a
  whole number returns an error. It sets the global limit when the
  response is global or does not come through Discord's proxy, and sets
  the bucket to zero remaining until the reset otherwise [S20]. The
  `MaxRetries` constant is 10. In `rest_client.go`, a 429 response is
  retried until the try count reaches `MaxRetries` and then returns the
  error [S51]. Each try waits on the limiter first [S51]. The documented
  examples of the header are whole numbers [S2].
- **`discordgo`.** It sleeps for `retry_after` from the JSON body and
  retries while `ShouldRetryOnRateLimit` is true, which `New` sets [S6],
  [S26]. The 429 retry passes the same sequence number it received, so
  `MaxRestRetries` (3 by default, [S26]) bounds the 502 retries and not
  the 429 retries [S6]. This is a reading of the source, not a test.
- **`arikawa`.** `api/rate/rate.go` reads `Retry-After` and keeps a global
  limit and per-bucket locks [S21]. The retry count was not checked.

Reconnects are in the coverage bullets above: `discordgo` doubles its wait
up to 600 seconds [S7], `disgo` reconnects by default and keeps the resume
URL [S11], and `arikawa` waits 4 seconds plus 2 per try [S15].

### HTTP interactions instead of the gateway

Discord can send interactions to the bot over HTTP instead of the gateway.
By default an app receives them over the gateway, and it opts in to HTTP by
setting an Interactions Endpoint URL, a public endpoint of the app [S27].
Before Discord accepts the URL, the endpoint must answer `PING` requests
with a `PONG` and validate the `X-Signature-Ed25519` and
`X-Signature-Timestamp` headers on every request, and answer 401 when the
signature fails [S27]. The app must send the first response within 3
seconds, and the interaction token lasts 15 minutes for followups [S28].
Followup messages use the same webhook endpoints whether the interaction
came over the gateway or over HTTP [S28].

What it needs: a public HTTPS endpoint, and signature verification, which
`crypto/ed25519` in the standard library can do. What it removes: the
WebSocket client, the heartbeat, Identify, Resume and the gateway send
limit. Creating forum posts, editing tags and the HTTP rate limits are REST
calls in both modes, so needs 3, 4 and 5 do not change. The interaction
type, the ephemeral flag and the followup calls still apply (need 6). Under
HTTP interactions the bot receives no gateway events, so it has no gateway
connection state to probe.

#### Criterion: can the library receive HTTP interactions?

The criterion is signature validation plus a handler. Each library was
cloned at its release tag and read; nothing was run.

- **`disgo` v0.20.0.** `httpserver.VerifyRequest` reads
  `X-Signature-Ed25519` and `X-Signature-Timestamp` and verifies the
  signature over the timestamp and the body (`httpserver/handler.go`,
  lines 46 to 92), through a `Verifier` whose default uses
  `crypto/ed25519` (`httpserver/ed25519.go`, lines 21 to 23) [S55], [S59].
  `HandleInteraction` is an `http.HandlerFunc` that answers 401 when the
  verification fails and waits up to 3100 ms for the reply (lines 96 to
  101 and 168) [S55]. `httpserver.New` and `Start` build a server with
  `ListenAndServe` or `ListenAndServeTLS` (`httpserver/server.go`, lines 24
  and 48 to 58) [S56]. The `PING` is answered with a `Pong` in
  `bot/handlers/interaction_create_http_handler.go`, lines 18 to 21 [S57].
- **`discordgo` v0.29.0.** `VerifyInteraction(r, key)` checks the two
  headers and the signature with `crypto/ed25519` (`interactions.go`,
  lines 623 to 662) [S37]. The types `InteractionPing` (line 187) and
  `InteractionResponsePong` (line 576) exist [S37]. A search of the whole
  tag for `ListenAndServe`, `ServeHTTP` and `http.Handler` found no
  interactions server or handler; the only `ListenAndServe` is in
  `examples/linked_roles/main.go`, line 132. So the handler (routing, the
  `PING` reply, the 401 and the 3 second deadline) would be ours, on top
  of `net/http`.
- **`arikawa` v3.6.0.** `webhook.NewInteractionServer(pubkey, handler)`
  returns an `http.Handler` (`api/webhook/interactionserver.go`, lines 95
  and 119). It verifies both headers and the signature with
  `crypto/ed25519` (lines 159 to 203) and answers a `PingInteraction` with a
  `Pong` (lines 134 to 139) [S58]. It adds the verification only when the
  decoded public key is not empty (lines 111 and 112), so an empty key
  would serve unsigned requests [S58]; the adapter must reject an empty
  key. This ADR did not test it.

The result: all three can validate the signature. `disgo` and `arikawa`
bring a handler as well, and `discordgo` brings only the verification
function. This does not change the recommendation: `arikawa` still fails
need 3, and `disgo` has the fuller HTTP path. The HTTP path is still not
needed while the gateway is the baseline.

#### Checks before any HTTP decision (ADR-017)

ADR-017 chose Discloud on the Free plan and the gateway for now, and it
left HTTP open [S54]. It lists what must be settled first:

- A Discloud site, which HTTP needs, requires the Platinum plan, and
  Platinum is a possible later step, not a commitment [S54].
- A maintainer must check TLS on a Discloud site, because the Discloud
  page does not state it [S54].
- R-017 readiness mentions the Discord session, so an HTTP-only bot needs
  a spec change first (ER-001) [S54].
- Whether a bot without a gateway connection shows as offline is not
  stated [S54].
- Discord describes no automatic fallback between the two ways, so a
  hybrid is a manual switch of the endpoint plus a restart of the bot
  [S54].

This ADR keeps the gateway as the baseline. A switch to HTTP needs a new
ADR that supersedes this baseline, after the checks above.

### Coverage of needs 6 to 9

| Need | `discordgo` | `disgo` | `arikawa` |
| --- | --- | --- | --- |
| 6 Ephemeral, defer, followup | yes | yes | yes |
| 7 Buttons (conditional) | yes | yes | yes |
| 8 Roles of the member | yes | yes | yes |
| 9 Shutdown | yes | yes | yes |
| 9 Connection state | adapter keeps it | `Status()` | none found |

- **`discordgo`.** Need 6: `MessageFlagsEphemeral` [S38]; a response of
  type `InteractionResponseDeferredChannelMessageWithSource` through
  `InteractionRespond` [S37]; `FollowupMessageCreate` [S6]. Need 7: a
  `Button` component in `components.go` [S39]. Need 8:
  `Interaction.Member` is a `*Member` and `Member.Roles` is `[]string`
  [S37], [S6]. Need 9: `Session.Close()` and `CloseWithCode` [S7]. It has
  no connection status type, but it has the synthetic events `Connect`,
  `Disconnect` and `Resumed` [S52] and the exported field
  `Session.LastHeartbeatAck` [S6], so the adapter can keep its own
  connection state. `Session.DataReady` is commented "may be deprecated
  soon" [S6].
- **`disgo`.** Need 6: `MessageFlagEphemeral` [S32],
  `MessageCreate.WithEphemeral` [S29], `InteractionEvent.DeferCreateMessage`
  with an `ephemeral` argument and `CreateFollowupMessage` [S30]. Need 7:
  `ButtonComponent` [S36] and `ComponentInteraction`. Need 8: the
  interaction `Member()` returns a `*ResolvedMember` [S45] that embeds
  `Member`, which has `RoleIDs []snowflake.ID` [S35], [S34]. Need 9:
  `bot.Client.Close(ctx)` closes the gateway, REST, shard manager and HTTP
  server [S31], and `Gateway.Status()` returns a `Status` with
  `StatusReady` among its values [S33]. The source sets `StatusDisconnected`
  (lines 382 and 471), `StatusResuming` (575) and `StatusReady` (696 and
  702) [S33]. This is a reading of the source, not a test.
- **`arikawa`.** Need 6: `InteractionResponseData.Flags`, the
  `DeferredMessageInteractionWithSource` response type and
  `Client.FollowUpInteraction` [S16]; `EphemeralMessage` is a
  `discord.MessageFlags` value [S44]. Need 7: `ButtonComponent` [S42].
  Need 8: `InteractionEvent.Member` is a `*Member`, and `Member.RoleIDs`
  is `[]RoleID` [S40], [S41]. Need 9: `Session.Close()` closes the
  WebSocket with a closing frame [S43]. `Gateway.State()` returns the
  session identity data and panics while the gateway runs [S15]; no
  connection status accessor was found.

What this ADR did not check: how each library routes a command to a
handler, the option parsing of a command, button and component handlers for
`discordgo` and `arikawa`, modals, autocomplete, and whether the `discordgo`
events `Connect`, `Disconnect` and `Resumed` fire on every reconnect. Only
the names above were read in the source; none was executed.

### Editing tags without losing posts (R-008)

R-008 asks that the bot creates missing tags idempotently and never
deletes a tag that has posts. The Modify Channel documentation lists
`available_tags` as "the set of tags that can be used" in a forum, and the
Forum Tag Structure note says that tag objects in `available_tags` "only
require the `name` field" when a forum is updated [S1]. The documentation
does not say whether the array replaces the whole list or is merged with it,
and this ADR does not infer it. The fake-server test of the adapter must
prove what Discord documents, and the first run of `/vacant setup` against
a real forum is where the behavior is confirmed.

Until that is proved, the safe design is the one that works for both
readings: the adapter reads the current tags and sends the existing tags
with their `id`, plus the missing ones by name. A tag that is left out of a
replacing list would be deleted, which R-008 forbids for a tag with posts.
The tag type of each library carries the id, so this design is possible
with all three:

- `discordgo`: `ForumTag.ID` is a `string` with `omitempty` [S6].
- `disgo`: `ChannelTag.ID` is a `snowflake.ID` with `json:"id"` and no
  `omitempty` [S46]. The `ChannelUpdate` field is `*[]ChannelTag`, so a
  nil pointer leaves the field out [S19].
- `arikawa`: `Tag.ID` is a `TagID` with `omitempty` [S47].

#### Risk for the recommended library

In `snowflake` v2.0.3, `ID.MarshalJSON` writes the id as a quoted decimal
string, so the zero value becomes `"0"` (lines 71 to 73) [S53]. Reading the
two sources together, a new tag built as a `discord.ChannelTag` with only a
name is sent as `"id":"0"`, `"moderated":false`, `"emoji_id":null` and
`"emoji_name":null`, because none of these fields has `omitempty` [S46].
`disgo` encodes JSON with its own `json/v2` module, which this ADR did not
read, so this is a reading of the source, not a test.

The Discord documentation says only that tag objects in `available_tags`
require the `name` field when a forum is updated [S1]. It does not say
whether an id of `"0"` is accepted. If Discord rejects it, the adapter
builds the request body itself instead of using `ChannelUpdate`. This is a
risk for the recommended library, and it does not change the
recommendation. The first run of `/vacant setup` against a real forum
should happen early in M2 (issues M2-07 and M2-09), so the risk shows
before the rest of the work depends on it.

### Standard library only

`net/http` covers the REST side: JSON bodies, headers and 429 handling are
ours to write. The gateway needs a WebSocket client and the standard
library has none. `golang.org/x/net/websocket` states that it lacks
features and points to `gorilla/websocket` and `coder/websocket` [S23], so
a third-party module enters anyway, as long as the gateway is kept. Under
HTTP interactions (see "HTTP interactions instead of the gateway") the
standard-library option would need
no WebSocket module, so this rejection holds only while the gateway stays.
The project would also write and test
the heartbeat, Identify, Resume, close-code rules, per-bucket and global
rate limits, the gateway send limit and the interaction payloads that
Discord documents in [S2] and [S3]. Cost: the most code of all options, for
needs that three libraries already cover, and a bug here shows up as a ban
(the invalid request limit is 10,000 per 10 minutes [S2]).

### Spike result

Each spike is a `main` package outside this repository that imports one
library. The Go toolchain was go1.27.4 on linux/amd64. Each was built with
`CGO_ENABLED=0 GOOS=linux GOARCH=<arch>` for `amd64` and `arm64` (R-034
asks for a static linux build), after `go get <module>@<tag>` and
`go mod tidy`. The compiled modules come from `go list -deps -f
'{{with .Module}}{{.Path}} {{.Version}}{{end}}' .`. Nothing was run against
Discord.

| Spike | Builds on amd64 and arm64 | Modules compiled in, besides it |
| --- | --- | --- |
| `disgo` v0.20.0, `import "github.com/disgoorg/disgo"` | yes | 9 |
| `discordgo` v0.29.0, `discordgo.New("Bot x")` | yes | 2 |
| `arikawa` v3.6.0, `api.NewClient("x")` | yes | 1 |
| `arikawa` v3.6.0, `session.New("Bot x")` | yes | 3 |

- `disgo`: `godave` v0.3.0, `json/v2` v2.0.0, `omit` v1.0.0,
  `snowflake/v2` v2.0.3, `gorilla/websocket` v1.5.3, `klauspost/compress`
  v1.19.0, `go-csync` (v0.0.0-20240107134140-fcbab37b09ad), `x/crypto`
  v0.48.0 and `x/sys` v0.41.0.
- `discordgo`: `gorilla/websocket` v1.4.2 and `x/crypto`
  v0.0.0-20210421170649-83a5a9bb288b.
- `arikawa` with `api`: `gorilla/schema` v1.4.1. With `session`, it adds
  `gorilla/websocket` v1.5.3 and `x/time` v0.10.0. The `api` spike alone
  has no gateway, so the `session` spike is the one to compare.
- `godave` is compiled in because the root `disgo` package imports
  `disgo/bot`, which imports `disgo/voice`, which imports `godave`. No
  package of the build lists cgo files, and no `libdave` package is in the
  dependency list, so the `CGO_ENABLED=0` build holds. The cgo code of
  `godave` is in `godave/libdave` and `godave/golibdave`, which `disgo`
  does not import.

## Decision

Use `disgo` v0.20.0 inside `internal/adapters/discord`, behind ports
declared in `internal/app`.

- `arikawa` is out: it lacks need 3 at v3.6.0 [S18].
- The standard library is out while the gateway stays: it needs a
  WebSocket module anyway [S23] and moves the gateway and rate-limit work
  into the project.
- The gateway stays as the baseline. ADR-017 answered Q5 (where the bot
  runs): Discloud, Free plan, and it chose the gateway for now [S54].
  ADR-017 left HTTP open; this ADR keeps the gateway as the baseline. A
  switch to HTTP needs a new ADR that supersedes the baseline, after the
  checks listed from ADR-017 (see "Checks before any HTTP decision
  (ADR-017)"). HTTP interactions would remove the WebSocket client and
  could reopen the standard-library option.
- `discordgo` covers needs 1 to 9; for the connection state of need 9 the
  adapter keeps its own, from its events [S52]. It has fewer compiled
  modules (2 against 9). Its last release is from 2025-05-24 and its last
  push from 2026-02-14. Its `go.mod` declares `go 1.13`,
  `gorilla/websocket` v1.4.2 and an `x/crypto` from 2021-04 [S25]. The Go
  command picks the highest version that any module requires [S48], so a
  consumer can be newer than these pins; the pins show how old the module
  file is, not what must be compiled.
- `disgo` covers all nine needs and exposes the connection state itself
  (`Gateway.Status()`). Its last release is from 2026-11-06 and
  its last push from 2026-12-02. Its `go.mod` declares `go 1.24.0` and
  `x/crypto` v0.48.0 [S10].
- HTTP interactions: all three libraries can validate the signature, and
  `discordgo` has no handler of its own (see "Criterion: can the library
  receive HTTP interactions?"). This does not change the choice while the
  gateway is the baseline.
- This changes the comparison a little: both libraries cover all nine
  needs, so coverage no longer separates them, except that `arikawa` fails
  need 3. The choice between `disgo` and `discordgo` rests on maintenance
  and on the module count, and the recommendation does not change.
- The maintainer may prefer `discordgo` for the smaller module count.
  Because the adapter stays behind the ports, that swap touches one
  package.

Hosting (ADR-017): Discloud takes a zip with a Dockerfile and
`discloud.config`; the CGO-free linux build of the spike (`CGO_ENABLED=0
GOOS=linux`) still applies; the CPU architecture on Discloud is not
verified [S54].

### Replaceable behind the ports

- The ports are small and use domain types only, for example publish a
  job as a forum post with tag names, ensure the forum tags, and handle a
  command. They sit in `internal/app` and name no library type.
- Only `internal/adapters/discord` imports `disgo`. The architecture test
  of R-027 and `config/architecture/dependencies.yaml` already keep
  `domain` and `app` free of adapters; a new AST rule (ER-010) can ban the
  `disgo` import outside that package.
- Tests use a fake of the port from `internal/testkit` and never the
  network (ER-004). Replacing the library means a new adapter that passes
  the same port tests.
- The composition root in `cmd/vacant` is the only place that builds the
  adapter.

### Entry text for `docs/DEPENDENCIES.md`

```text
## github.com/disgoorg/disgo v0.20.0

- What: Discord REST client, gateway client and interaction types.
- Why not stdlib: the standard library has no WebSocket client; the
  heartbeat, Resume, rate limits and forum calls would be ours to write.
- Used by: internal/adapters/discord only.
- License: Apache-2.0.
- Cost: pre-1.0 API, so bumps may break and need a review. It compiles
  nine other modules into the bot, among them gorilla/websocket and
  godave (voice, compiled without cgo). Watch it with govulncheck on
  each bump.
```

## Consequences

Easier: forum posts with applied tags, tag edits, slash commands, gateway
resume and rate limits come from the library, with no code of ours.

Harder: `disgo` is pre-1.0, so its API may break (two of its last three
minor releases list breaking changes [S49], [S50]), and it compiles
nine other modules into the bot, including a voice module (`godave`) that
the bot never uses. Each bump needs a review and `govulncheck`.

Watch: if a maintainer picks `discordgo` instead, the adapter must build
the session with `discordgo.New`, which sets `ShouldReconnectOnError` and
`ShouldRetryOnRateLimit` to true [S26]; a `Session` literal would have both
false. Confirm with a fake-server test that forum post
creation sends `applied_tags` and that a 429 waits `Retry-After`; this ADR
read the source and did not run it.

Watch, for the recommended `disgo`: a new forum tag is sent with
`"id":"0"` [S53], and the documentation does not say that Discord accepts
it. If it does not, the adapter builds the tag edit body itself instead of
using `ChannelUpdate`. The first `/vacant setup` run against a real forum
should happen early in M2 (issues M2-07 and M2-09). A new ADR should
supersede this one if `disgo` stops releasing.

Watch, memory: ADR-017 gates going live on the bot's RAM use fitting in
100 MB on the Discloud Free plan [S54]. No RAM was measured for any
library, so this ADR does not rank them by RAM. What the source shows
about caches that can matter for memory (a reading, not a test):

- `disgo`: the default cache configuration sets policies but no cache
  flags (`cache/cache_config.go`, lines 9 and 124 to 128), and
  `DefaultCache.Put` returns when the needed flag is missing
  (`cache/cache.go`, lines 65 to 67) [S60], [S61]. `bot.WithCaches` and
  `bot.WithCacheConfigOpts` change the caches (`bot/config.go`, lines 190
  to 200) [S62]. The default gateway intents are `IntentsNone`
  (`gateway/gateway_intents.go`, line 85) [S63].
- `discordgo`: `New` sets `StateEnabled` to true (`discord.go`, line 38)
  [S26] and `NewState` turns on member, presence and channel tracking
  (`state.go`, lines 58 to 75) [S64]. With `StateEnabled` false the ready
  handler keeps only the bare essentials (`state.go`, lines 921 to 925)
  [S64]. The default intents are `IntentsAllWithoutPrivileged` (`discord.go`,
  line 59) [S26]. The default of `MaxMessageCount` was not read.
- `arikawa`: the `session` package has no cache [S43]; the `state`
  package builds on `defaultstore.New()`, and `NewWithStore` can take a
  `store.NoopCabinet` instead (`state/state.go`, lines 115 to 136) [S65],
  [S66]. Whether `session` alone is enough for the bot was not checked.

Not verified: the real memory use of the bot with any of the three, the
size of an empty cache or state, and the Discloud rule beyond what
ADR-017 states.

## Sources

All sources accessed 2026-12-02.

- S1: Discord API docs, Channel resource (forum tags, Start Thread in
  Forum or Media Channel, Modify Channel):
  <https://github.com/discord/discord-api-docs/blob/main/developers/resources/channel.mdx>.
- S2: Discord API docs, Rate Limits:
  <https://github.com/discord/discord-api-docs/blob/main/developers/topics/rate-limits.mdx>.
- S3: Discord API docs, Gateway:
  <https://github.com/discord/discord-api-docs/blob/main/developers/events/gateway.mdx>.
- S4: `discordgo` v0.29.0 release:
  <https://github.com/bwmarrin/discordgo/releases/tag/v0.29.0>.
- S5: `discordgo`, license:
  <https://github.com/bwmarrin/discordgo/blob/v0.29.0/LICENSE>.
- S6: `discordgo` v0.29.0, `restapi.go` and `structs.go`:
  <https://github.com/bwmarrin/discordgo/blob/v0.29.0/restapi.go>
  and
  <https://github.com/bwmarrin/discordgo/blob/v0.29.0/structs.go>.
- S7: `discordgo` v0.29.0, `wsapi.go`:
  <https://github.com/bwmarrin/discordgo/blob/v0.29.0/wsapi.go>.
- S8: `disgo` v0.20.0 release:
  <https://github.com/disgoorg/disgo/releases/tag/v0.20.0>.
- S9: `disgo`, license:
  <https://github.com/disgoorg/disgo/blob/v0.20.0/LICENSE>.
- S10: `disgo` v0.20.0, `go.mod`:
  <https://github.com/disgoorg/disgo/blob/v0.20.0/go.mod>.
- S11: `disgo` v0.20.0, `gateway/gateway_config.go` and
  `gateway/gateway.go`:
  <https://github.com/disgoorg/disgo/blob/v0.20.0/gateway/gateway_config.go>.
- S12: `arikawa` v3.6.0 release:
  <https://github.com/diamondburned/arikawa/releases/tag/v3.6.0>.
- S13: `arikawa`, license:
  <https://github.com/diamondburned/arikawa/blob/v3.6.0/LICENSE>.
- S14: `arikawa` v3.6.0, `go.mod`:
  <https://github.com/diamondburned/arikawa/blob/v3.6.0/go.mod>.
- S15: `arikawa` v3.6.0, `gateway/gateway.go`:
  <https://github.com/diamondburned/arikawa/blob/v3.6.0/gateway/gateway.go>.
- S16: `arikawa` v3.6.0, `api/interaction.go`:
  <https://github.com/diamondburned/arikawa/blob/v3.6.0/api/interaction.go>.
- S17: `disgo` v0.20.0, `rest/threads.go` and `discord/thread.go`:
  <https://github.com/disgoorg/disgo/blob/v0.20.0/rest/threads.go>.
- S18: `arikawa` v3.6.0, `api/channel.go`:
  <https://github.com/diamondburned/arikawa/blob/v3.6.0/api/channel.go>.
- S19: `disgo` v0.20.0, `discord/channel_update.go`:
  <https://github.com/disgoorg/disgo/blob/v0.20.0/discord/channel_update.go>.
- S20: `disgo` v0.20.0, `rest/rest_rate_limiter.go`:
  <https://github.com/disgoorg/disgo/blob/v0.20.0/rest/rest_rate_limiter.go>.
- S21: `arikawa` v3.6.0, `api/rate/rate.go`:
  <https://github.com/diamondburned/arikawa/blob/v3.6.0/api/rate/rate.go>.
- S22: `discordgo` v0.29.0, `ratelimit.go`:
  <https://github.com/bwmarrin/discordgo/blob/v0.29.0/ratelimit.go>.
- S23: `golang.org/x/net/websocket`, package comment:
  <https://github.com/golang/net/blob/master/websocket/websocket.go>.
- S24: `disgo` v0.20.0, example of application commands over the gateway:
  <https://github.com/disgoorg/disgo/blob/v0.20.0/_examples/application_commands/gateway/example.go>.
- S25: `discordgo` v0.29.0, `go.mod`:
  <https://github.com/bwmarrin/discordgo/blob/v0.29.0/go.mod>.
- S26: `discordgo` v0.29.0, `discord.go` (`New`):
  <https://github.com/bwmarrin/discordgo/blob/v0.29.0/discord.go>.
- S27: Discord API docs, Interactions overview (Interactions Endpoint URL,
  `PING`, signature headers):
  <https://github.com/discord/discord-api-docs/blob/main/developers/interactions/overview.mdx>.
- S28: Discord API docs, Receiving and responding to interactions
  (3 seconds, 15 minutes, followup messages):
  <https://github.com/discord/discord-api-docs/blob/main/developers/interactions/receiving-and-responding.mdx>.
- S29: `disgo` v0.20.0, `discord/message_create.go`:
  <https://github.com/disgoorg/disgo/blob/v0.20.0/discord/message_create.go>.
- S30: `disgo` v0.20.0, `handler/interaction.go`:
  <https://github.com/disgoorg/disgo/blob/v0.20.0/handler/interaction.go>.
- S31: `disgo` v0.20.0, `bot/client.go`:
  <https://github.com/disgoorg/disgo/blob/v0.20.0/bot/client.go>.
- S32: `disgo` v0.20.0, `discord/message.go`:
  <https://github.com/disgoorg/disgo/blob/v0.20.0/discord/message.go>.
- S33: `disgo` v0.20.0, `gateway/gateway.go`:
  <https://github.com/disgoorg/disgo/blob/v0.20.0/gateway/gateway.go>.
- S34: `disgo` v0.20.0, `discord/interaction.go`:
  <https://github.com/disgoorg/disgo/blob/v0.20.0/discord/interaction.go>.
- S35: `disgo` v0.20.0, `discord/member.go`:
  <https://github.com/disgoorg/disgo/blob/v0.20.0/discord/member.go>.
- S36: `disgo` v0.20.0, `discord/component.go`:
  <https://github.com/disgoorg/disgo/blob/v0.20.0/discord/component.go>.
- S37: `discordgo` v0.29.0, `interactions.go`:
  <https://github.com/bwmarrin/discordgo/blob/v0.29.0/interactions.go>.
- S38: `discordgo` v0.29.0, `message.go`:
  <https://github.com/bwmarrin/discordgo/blob/v0.29.0/message.go>.
- S39: `discordgo` v0.29.0, `components.go`:
  <https://github.com/bwmarrin/discordgo/blob/v0.29.0/components.go>.
- S40: `arikawa` v3.6.0, `discord/interaction.go`:
  <https://github.com/diamondburned/arikawa/blob/v3.6.0/discord/interaction.go>.
- S41: `arikawa` v3.6.0, `discord/guild.go`:
  <https://github.com/diamondburned/arikawa/blob/v3.6.0/discord/guild.go>.
- S42: `arikawa` v3.6.0, `discord/component.go`:
  <https://github.com/diamondburned/arikawa/blob/v3.6.0/discord/component.go>.
- S43: `arikawa` v3.6.0, `session/session.go`:
  <https://github.com/diamondburned/arikawa/blob/v3.6.0/session/session.go>.
- S44: `arikawa` v3.6.0, `discord/message.go`:
  <https://github.com/diamondburned/arikawa/blob/v3.6.0/discord/message.go>.
- S45: `disgo` v0.20.0, `discord/interaction_base.go`:
  <https://github.com/disgoorg/disgo/blob/v0.20.0/discord/interaction_base.go>.
- S46: `disgo` v0.20.0, `discord/channel.go` (`ChannelTag`):
  <https://github.com/disgoorg/disgo/blob/v0.20.0/discord/channel.go>.
- S47: `arikawa` v3.6.0, `discord/channel.go` (`Tag`):
  <https://github.com/diamondburned/arikawa/blob/v3.6.0/discord/channel.go>.
- S48: Go modules reference, minimal version selection:
  <https://go.dev/ref/mod#minimal-version-selection>.
- S49: `disgo` v0.18.0 release notes:
  <https://github.com/disgoorg/disgo/releases/tag/v0.18.0>.
- S50: `disgo` v0.19.0 release notes:
  <https://github.com/disgoorg/disgo/releases/tag/v0.19.0>.
- S51: `disgo` v0.20.0, `rest/rest_client.go`:
  <https://github.com/disgoorg/disgo/blob/v0.20.0/rest/rest_client.go>.
- S52: `discordgo` v0.29.0, `events.go`:
  <https://github.com/bwmarrin/discordgo/blob/v0.29.0/events.go>.
- S53: `snowflake` v2.0.3, `snowflake.go`:
  <https://github.com/disgoorg/snowflake/blob/v2.0.3/snowflake.go>.
- S54: ADR-017, where the bot runs (accepted):
  <https://github.com/voidxpurple/vacant/blob/main/docs/adr/0017-hosting.md>.
- S55: `disgo` v0.20.0, `httpserver/handler.go`:
  <https://github.com/disgoorg/disgo/blob/v0.20.0/httpserver/handler.go>.
- S56: `disgo` v0.20.0, `httpserver/server.go`:
  <https://github.com/disgoorg/disgo/blob/v0.20.0/httpserver/server.go>.
- S57: `disgo` v0.20.0, `bot/handlers/interaction_create_http_handler.go`:
  <https://github.com/disgoorg/disgo/blob/v0.20.0/bot/handlers/interaction_create_http_handler.go>.
- S58: `arikawa` v3.6.0, `api/webhook/interactionserver.go`:
  <https://github.com/diamondburned/arikawa/blob/v3.6.0/api/webhook/interactionserver.go>.
- S59: `disgo` v0.20.0, `httpserver/ed25519.go`:
  <https://github.com/disgoorg/disgo/blob/v0.20.0/httpserver/ed25519.go>.
- S60: `disgo` v0.20.0, `cache/cache_config.go`:
  <https://github.com/disgoorg/disgo/blob/v0.20.0/cache/cache_config.go>.
- S61: `disgo` v0.20.0, `cache/cache.go`:
  <https://github.com/disgoorg/disgo/blob/v0.20.0/cache/cache.go>.
- S62: `disgo` v0.20.0, `bot/config.go`:
  <https://github.com/disgoorg/disgo/blob/v0.20.0/bot/config.go>.
- S63: `disgo` v0.20.0, `gateway/gateway_intents.go`:
  <https://github.com/disgoorg/disgo/blob/v0.20.0/gateway/gateway_intents.go>.
- S64: `discordgo` v0.29.0, `state.go`:
  <https://github.com/bwmarrin/discordgo/blob/v0.29.0/state.go>.
- S65: `arikawa` v3.6.0, `state/state.go`:
  <https://github.com/diamondburned/arikawa/blob/v3.6.0/state/state.go>.
- S66: `arikawa` v3.6.0, `state/store/store.go`:
  <https://github.com/diamondburned/arikawa/blob/v3.6.0/state/store/store.go>.
