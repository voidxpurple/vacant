# ADR-008: HTTP layer for the health endpoint

Status: accepted
Date: 2026-12-05

## Question

Does a bot that talks to Discord and exposes only `GET /health` (R-017 of
`specs/002-foundations/spec.md`) need a web framework? The candidates are
the standard library `net/http` with the Go 1.22 router, chi, Gin, Fiber
and Echo. The criteria are dependency cost, compatibility with `net/http`
middleware and test helpers, performance in a real service, and fit for a
beginner.

## Context

The bot reaches Discord through the gateway (ADR-004, ADR-017). The HTTP
server serves one permanent route, `GET /health`, declared in
`contracts/openapi.yaml`, answered by a use case through a probe port
(R-017). It lives in `internal/adapters/httpserver`; the domain and the
use cases never see an HTTP type (R-027). The server needs a graceful
shutdown, a read header timeout and a 200 or 503 answer with a JSON body.
It does not need path parameters, groups, binding, validation or
templates today.

### How the evidence was gathered

Observations were made on 2026-12-05. Releases, licenses and `go.mod`
files come from `gh api repos/<owner>/<repo>` and
`gh api repos/<owner>/<repo>/contents/<path>?ref=<tag>` at each release
tag, and from the module proxy (`proxy.golang.org/<module>/@latest`).
Build size, compiled modules and the benchmark were run by the author with
Go 1.27.4 on linux/amd64 (AMD Ryzen 9 9950X3D, 32 threads). Nothing here
comes from memory. The benchmark touched no network at run time.

## Options

### Candidates

| | `net/http` | chi | Gin | Fiber | Echo |
| --- | --- | --- | --- | --- | --- |
| Version | Go 1.27.4 | v5.5.0 [S1] | v1.12.0 [S2] | v3.7.0 [S3] | v5.4.7 [S4] |
| Release date | n/a | 2026-10-14 | 2026-02-28 | 2026-11-09 | 2026-11-20 |
| License | BSD-3-Clause | MIT | MIT | MIT | MIT |
| Archived | no | no | no | no | no |
| Last push | n/a | 2026-11-07 | 2026-11-28 | 2026-12-05 | 2026-11-20 |
| `go` directive | n/a | 1.24 | 1.25.0 | 1.26.0 | 1.25.0 |
| Engine | `net/http` | `net/http` | `net/http` | fasthttp | `net/http` |
| Direct requires in `go.mod` | 0 | 0 | 15 | 14 | 3 |

Release and push dates, license and archive status come from the
GitHub API; direct requires are the `require` lines of each tag's
`go.mod` without the `// indirect` comment [S1] to [S4]. Gin v1.12.0,
Fiber v3.7.0 and Echo v5.4.7 declare a module that needs a newer Go than
chi; this repository builds with Go 1.27.4, so no candidate is blocked.

### Measured cost of a one-route service

The author built the same service with each candidate: one
`GET /health` route that answers `{"status":"ok"}`, in a new module with
the version of the table. Commands: `go build -o app .`, then
`go list -deps -f '{{with .Module}}{{.Path}}{{end}}' .` to count the
compiled modules, not counting the module of the program.

| | `net/http` | chi | Gin | Fiber | Echo |
| --- | --- | --- | --- | --- | --- |
| Third-party modules compiled | 0 | 1 | 19 | 16 | 1 |
| Binary size (MB) | 8.9 | 9.3 | 22.2 | 15.1 | 10.3 |

Gin and Fiber compile an order of magnitude more third-party code than
the others, and every one of those modules is in the supply chain that the
`dependencies` step and ER-003 must cover. Echo v5 needs
`golang.org/x/net` and `golang.org/x/time` in `go.mod` [S4], but only
Echo itself was compiled into the one-route service.

### Measured handler time

The benchmark calls `ServeHTTP` of each router in process with
`httptest.NewRecorder` and a request built once with
`httptest.NewRequest`, with `for b.Loop()` and
`go test -bench . -count=5`. It has no socket, no network and no
middleware, so it measures the router and the response writer only. The
median of five runs is shown.

| | `net/http` | chi | Gin | Echo |
| --- | --- | --- | --- | --- |
| ns/op | 383 | 480 | 866 | 814 |
| B/op | 1024 | 1394 | 1421 | 1388 |
| allocs/op | 10 | 12 | 16 | 14 |

Fiber is left out of this table on purpose: it does not implement
`http.Handler`, so the same benchmark does not apply to it, and a
comparison through its own `app.Test` helper, which goes through a
connection, would not measure the same thing. Fiber states that it is built
on fasthttp and claims "zero memory allocation" [S5]; the author did not
verify that claim.

What the numbers say: every candidate answers in under a microsecond on
this machine. The health endpoint is called by a platform probe, not by
users, so the differences (about 0.1 to 0.5 microseconds) have no effect
on the service. The numbers also show the standard library is not slower
than the libraries for this route. They do not say anything about a real
service with many routes or heavy middleware, and they are one machine,
not a load test.

### Compatibility with `net/http` middleware and test helpers

- **`net/http`.** Middleware is `func(http.Handler) http.Handler`. Tests
  use `httptest.NewRecorder` and `httptest.NewServer`. Go 1.22 added method
  and path patterns, so `mux.HandleFunc("GET /health", h)` matches only
  `GET` and answers 405 with an `Allow` header for other methods [S6].
- **chi.** `chi.Router` is an `http.Handler`, and middleware is the same
  `func(http.Handler) http.Handler`. The tests are the same as the
  standard library [S1].
- **Gin and Echo.** Both implement `http.Handler`, so `httptest` works
  (the benchmark above does it), but their handlers take their own
  context (`*gin.Context`, `*echo.Context` in v5), so handlers and
  middleware are written for the framework (`*gin.Context` and
  `*echo.Context` compiled in the author's one-route service). A plain
  `func(http.Handler) http.Handler` does not fit their handler type
  without an adapter; the author did not test an adapter.
- **Fiber.** The engine is fasthttp, not `net/http`. `fiber.Ctx` replaces
  `http.ResponseWriter` and `*http.Request`. The `adaptor` package and the
  router can run `net/http` handlers, but the Fiber documentation warns
  that adapted handlers have no access to `fiber.Ctx` and carry extra
  overhead [S7]. `httptest.NewRecorder` does not apply; tests use
  `app.Test`.

### Fit for a beginner

The project is open to contributors who may be new to Go. The standard
library router is what the Go documentation and the tour teach, and a
contributor who learns it uses the same code in every Go project. chi adds
nothing to learn beyond the standard types. Gin, Echo and Fiber each add a
context type, a binder and their own error flow that a contributor must
learn before changing a handler. For one route that cost has no return.

### What the route needs

R-017 needs one route, a status code and a JSON body. None of the
features that justify a framework (route groups, binding, validation,
content negotiation) is in the spec. Path parameters are not one of them:
`ServeMux` has had `{name}` wildcards and `Request.PathValue` since
Go 1.22 [S6]. With `ServeMux` the method check, the 405 and the pattern
are already there.
The pieces the server adds by hand are a `Server` with
`ReadHeaderTimeout`, `Shutdown` on a cancelled context, and a JSON
encoder, all of them in the standard library and all needed whichever
router is chosen.

## Decision

Use the standard library only: `net/http` with the Go 1.22 `ServeMux`.
Register `GET /health` with a method pattern, build the `http.Server`
with `ReadHeaderTimeout` in `internal/adapters/httpserver`, and shut it
down with `Server.Shutdown`. No new module is added, so there is no
entry for `docs/DEPENDENCIES.md`.

The decision does not need a benchmark to hold: the standard library has
the fewest modules (0 against 1 to 19), the smallest binary and the
fastest measured handler, but the first two facts and the spec scope are
the reasons, not the speed. Fiber is dropped for a different reason: it
does not use `net/http`, so it cuts the project off from standard
middleware and from `httptest`.

## Consequences

- **Dependencies.** None added. `docs/DEPENDENCIES.md` is unchanged and
  the `dependencies` step has nothing new to check.
- **Tests.** The adapter tests use `httptest.NewRecorder` for the handler
  and `httptest.NewServer` for the server and shutdown, with no real
  network or clock (R-020). A test sets the probe fakes from
  `internal/testkit` and checks the 200 and the 503 that names the
  dependency (R-017). A request with another method answers 405, which
  `ServeMux` gives without code.
- **Middleware.** Any middleware is `func(http.Handler) http.Handler`
  written in the repository (logging, request id, recovery) and works
  with any future router, because chi, Gin and Echo all serve
  `http.Handler`.
- **What gets harder.** The code writes the JSON answer and the error
  mapping by hand. If the HTTP surface grows (groups, many middleware,
  binding), revisit this ADR with a new one. chi is the likely
  next step: it is one module with no dependencies, it implements
  `http.Handler` and it keeps the same middleware, so the move would not
  change handlers or tests. The trigger to watch is a second route that
  needs groups or another feature that `ServeMux` lacks.
- **Spec.** `specs/002-foundations/spec.md` lists ADR-008 as a planned
  decision and needs no change. This ADR proposes no edit to a protected
  file.

## Sources

Accessed 2026-12-05.

- S1: chi v5.5.0, `go.mod` and release:
  <https://github.com/go-chi/chi/releases/tag/v5.5.0>
- S2: Gin v1.12.0, `go.mod` and release:
  <https://github.com/gin-gonic/gin/releases/tag/v1.12.0>
- S3: Fiber v3.7.0, `go.mod` and release:
  <https://github.com/gofiber/fiber/releases/tag/v3.7.0>
- S4: Echo v5.4.7, `go.mod` and release:
  <https://github.com/labstack/echo/releases/tag/v5.4.7>
- S5: Fiber README, v3.7.0 (fasthttp and zero allocation claim):
  <https://github.com/gofiber/fiber/blob/v3.7.0/README.md>
- S6: Go 1.22 release notes, enhanced `ServeMux` patterns:
  <https://go.dev/doc/go1.22#enhanced_routing>
- S7: Fiber adaptor documentation, v3.7.0:
  <https://github.com/gofiber/fiber/blob/v3.7.0/docs/middleware/adaptor.md>
