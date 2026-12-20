#!/usr/bin/env bash
# Pipeline step: golangci-lint with the strict .golangci.yml of the project
# root (ER-005). Suppression comments and relaxed configuration files fail
# the step. GOLANGCI_LINT overrides the binary and GOLANGCI_CONFIG the
# configuration, so the self-tests can use fixtures.
set -u -o pipefail
# shellcheck source=../lib/go.sh
source "$(dirname "${BASH_SOURCE[0]}")/../lib/go.sh"
go_setup go-lint

fail() {
  printf 'go-lint: %s\n' "$1" >&2
  exit 1
}

config=${GOLANGCI_CONFIG:-$GO_TREE/.golangci.yml}
bad=0
while IFS= read -r file; do
  printf 'go-lint: relaxed config file found: %s\n' "$file" >&2
  bad=1
done < <(find . -name .git -prune -o \
  -type f \( -name '.golangci.*' -o -name 'golangci.*' \) \
  ! -path ./.golangci.yml -print | LC_ALL=C sort)
while IFS= read -r hit; do
  printf 'go-lint: suppression comment at %s\n' "$hit" >&2
  bad=1
done < <(find . -name .git -prune -o \
  -type f -name '*.go' -print0 |
  xargs -0 grep -nE '//[[:space:]]*nolint' 2>/dev/null || true)
((bad == 0)) || fail 'relaxed config and suppression are not allowed'

[[ -f $config ]] || fail "configuration not found: $config"
tool=${GOLANGCI_LINT:-golangci-lint}
command -v "$tool" >/dev/null 2>&1 || fail 'golangci-lint is not installed'
"$tool" run --allow-parallel-runners --config "$config" --color never ./...
