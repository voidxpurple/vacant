#!/bin/sh
# inputs: hooks/commit-msg config/commit-scopes.txt
# Self-tests for hooks/commit-msg.
set -u
LC_ALL=C
export LC_ALL

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd) || exit 1
hook=$root/hooks/commit-msg
cd "$root" || exit 1
tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-commit-msg.XXXXXX") || exit 1
trap 'rm -rf "$tmp"' EXIT HUP INT TERM

failures=0
total=0

check() {
  expected=$1
  name=$2
  message=$3
  total=$((total + 1))
  printf '%s\n' "$message" > "$tmp/message"
  if "$hook" "$tmp/message" >/dev/null 2>&1; then
    actual=accept
  else
    actual=reject
  fi
  if [ "$actual" = "$expected" ]; then
    printf '[ OK ] %s\n' "$name"
  else
    printf '[FAIL] %s: expected %s, got %s\n' "$name" "$expected" "$actual"
    failures=$((failures + 1))
  fi
}

repeat() {
  awk -v count="$1" -v char="$2" 'BEGIN {
    for (i = 0; i < count; i++) printf "%s", char
  }'
}

# "feat(domain): " is 14 characters, so 58 more reach the 72 limit.
check accept "accepts a valid summary" "feat(domain): add salary type"
check reject "rejects a body" "feat(domain): add salary type

Explain the change."
check reject "rejects a Co-Authored-By trailer" "feat(domain): add salary type

Co-Authored-By: Someone <someone@example.com>"
check reject "rejects a Claude-Session trailer" "feat(domain): add salary type

Claude-Session: abc123"
check reject "rejects a summary over 72 characters" \
  "feat(domain): $(repeat 59 a)"
check accept "accepts a summary of exactly 72 characters" \
  "feat(domain): $(repeat 58 a)"
check reject "rejects an unknown type" "wip(domain): add salary type"
check reject "rejects a scope missing from the scope list" \
  "feat(unknown): add salary type"

printf '\n%d test(s), %d failure(s)\n' "$total" "$failures"
[ "$failures" -eq 0 ]
