#!/usr/bin/env bash
# Pipeline step: go test with the race detector and shuffled order (R-026).
# A module with no tests fails, and so does a skipped test: the step never
# passes -short, -skip or -run, rejects them in GOFLAGS, rejects skip calls
# in test files, and fails on any test that reports SKIP at run time.
set -u -o pipefail
# shellcheck source=../lib/go.sh
source "$(dirname "${BASH_SOURCE[0]}")/../lib/go.sh"
go_setup go-test

case ${GOFLAGS:-} in
  *-short* | *-skip* | *-run* | *-test.*)
    printf 'go-test: GOFLAGS must not narrow the tests: %s\n' "$GOFLAGS" >&2
    exit 1
    ;;
esac

bad=0
while IFS= read -r hit; do
  printf 'go-test: skipped test at %s\n' "$hit" >&2
  bad=1
done < <(find . -type f -name '*_test.go' -print0 |
  xargs -0 -r grep -HnE '\.Skip(Now|f)?\(' 2>/dev/null || true)
((bad == 0)) || {
  printf 'go-test: skipped tests are not allowed\n' >&2
  exit 1
}

out=$(go test -v -race -shuffle=on -count=1 ./... 2>&1)
rc=$?
if ((rc != 0)); then
  printf '%s\n' "$out"
  exit 1
fi
if printf '%s\n' "$out" | grep -qE '^[[:space:]]*--- SKIP'; then
  printf '%s\n' "$out" | grep -E -- '--- SKIP' >&2
  printf 'go-test: a test was skipped at run time\n' >&2
  exit 1
fi
printf '%s\n' "$out" | grep -E '^(ok|\?)[[:space:]]'
if ! printf '%s\n' "$out" | grep -E '^ok[[:space:]]' |
  grep -qv 'no tests to run'; then
  printf 'go-test: the module has no tests\n' >&2
  exit 1
fi
