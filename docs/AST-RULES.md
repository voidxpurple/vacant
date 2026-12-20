# AST rules

This is the catalog of every ast-grep rule under `config/ast-grep/rules/`
(R-028, ER-010). Each entry gives the rule id and the reason it exists. The
`ast-rules-catalog` pipeline step fails when a rule file has no entry here or
when an entry has no rule file.

To propose a rule, see "New AST rules" in `CONTRIBUTING.md`.

## Rules

- `no-client-without-timeout`: An http.Client needs a Timeout (ER-011).
- `no-commented-out-code`: Delete commented-out code. Git keeps the history.
- `no-comments`: No comments in Go code under cmd/ and internal/, tests
  included (R-028). Rename or extract until the code says it. Only a //go:
  directive, an Example output block and a one-line // why: comment of at
  most 100 characters are allowed.
- `no-context-background-in-layers`: No context.Background or context.TODO in
  the domain or app layers. Take the context from the caller.
- `no-coverage-hiding`: No build tags or generated-code markers to hide code
  from coverage (R-025).
- `no-curl-pipe-shell`: Do not pipe a download into a shell. Download, verify
  the checksum, then run.
- `no-default-http-client`: No default HTTP client (ER-011). Build an
  http.Client with a timeout and an identifying User-Agent in an adapter.
- `no-defer-in-loop`: No defer inside a loop: it runs when the function
  returns, not at the end of the iteration. Move the body into a function.
- `no-error-string-compare`: Do not compare error text. Use errors.Is or
  errors.As with a sentinel or a typed error.
- `no-filesystem-or-process-in-layers`: No file system or process access in
  the domain or app layers (R-019). Use a port implemented by an adapter.
- `no-float-money`: No floating point for money (R-003). Store integer minor
  units.
- `no-global-rand-in-layers`: No random numbers in the domain or app layers
  (R-019). Take randomness from an injected port.
- `no-http-client-outside-etiquette`: Build or declare an http.Client, or
  call http.Get, http.Head, http.Post, http.PostForm or http.DefaultClient,
  only in internal/adapters/sources/etiquette, so every source goes through
  the one client with robots.txt, rate limit and limits (R-011). Use
  etiquette.NewClient.
- `no-ignored-error`: Do not discard an error with the blank identifier
  (AGENTS.md design rules). Check it, wrap it with %w or return it.
- `no-ignored-result-in-test`: A test must check the result it gets. Do not
  discard it with the blank identifier.
- `no-ignored-test`: No skipped tests (ER-005). Fix the test or delete it.
- `no-init-func`: No init function (AGENTS.md design rules). Build state in
  the composition root.
- `no-lint-suppression`: No lint suppression (ER-005). Fix the cause.
- `no-naked-goroutine`: Goroutines belong in adapters only, including
  internal/adapters/scheduler. Start them from internal/adapters and give the
  caller a way to stop and wait.
- `no-net-in-layers`: No network in the domain or app layers (R-019). Use a
  port implemented by an adapter.
- `no-os-env-in-layers`: No environment access in the domain or app layers
  (R-019). Pass the value in from the composition root.
- `no-package-level-mutable-state`: No package-level mutable state (AGENTS.md
  design rules). Keep the value in a struct or pass it in. Blank-identifier
  (`_`) interface checks, sentinel errors (`errors.New`), compiled regular
  expressions (`regexp.MustCompile`), `embed.FS` variables, and a
  string-literal `version` variable in `package main` are allowed.
- `no-panic-in-internal`: No panic under internal/. Return an error wrapped
  with %w.
- `no-print-or-global-log-in-layers`: No printing or global logging in the
  domain or app layers. Return the error or use an injected logger port.
- `no-pull-request-target-checkout`: Do not check out pull request code in a
  pull_request_target workflow.
- `no-real-hosts-in-tests`: Tests use local hosts only (R-020, ER-004). Use
  httptest or a loopback address.
- `no-real-sleep`: No real sleep in the domain or app layers or in tests
  (R-019, ER-004). Use an injected clock or a channel.
- `no-request-without-context`: Build requests with http.NewRequestWithContext
  so the caller can cancel them.
- `no-secrets-in-logs`: Do not log secrets (ER-009). Remove the token,
  password or key from the call, or rename the identifier if it is not a
  secret.
- `no-system-clock-in-layers`: No system clock in the domain or app layers
  (R-019). Take the time from the injected clock port.
- `no-third-party-in-domain`: The domain imports only the standard library and
  this repository (ADR-001, R-027). Move the code to an adapter.
- `no-tls-skip-verify`: Never skip TLS verification.
- `no-trivial-assertion`: This assertion cannot fail. Assert on a value the
  code under test produced.
- `no-unbounded-body-read`: Do not read a response body without a limit. Wrap
  it with io.LimitReader.
- `no-weak-crypto`: No weak crypto: md5, sha1, des and rc4 are banned. Use
  sha256 or better.
- `shell-needs-strict-mode`: A shell script must declare set -u (nounset),
  alone or with other flags.
- `test-needs-assertion`: A test needs an assertion: call t.Error, t.Fatal,
  t.Run or a helper that takes t.
- `todo-needs-issue-reference`: Reference an issue in the marker, for example
  TODO(#12).
- `workflow-action-pinned-by-sha`: Pin the action to a full 40-character
  commit SHA, not a tag or branch.
- `workflow-least-privilege-permissions`: Declare a top-level permissions
  block and never grant write-all.
