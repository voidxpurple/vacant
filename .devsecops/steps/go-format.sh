#!/usr/bin/env bash
# Pipeline step: every Go file must be formatted by gofmt (ADR-003).
set -u -o pipefail
# shellcheck source=../lib/go.sh
source "$(dirname "${BASH_SOURCE[0]}")/../lib/go.sh"
go_setup go-format
command -v gofmt >/dev/null 2>&1 || {
  printf 'go-format: gofmt is not installed\n' >&2
  exit 1
}
out=$(gofmt -l .) || exit 1
if [[ -n $out ]]; then
  printf 'go-format: unformatted files:\n%s\n' "$out" >&2
  exit 1
fi
