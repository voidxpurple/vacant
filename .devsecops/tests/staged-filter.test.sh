#!/usr/bin/env bash
# inputs: .devsecops/lib/staged.sh
# Self-tests for the staged-file filter of pre-commit (lib/staged.sh).
set -u
LC_ALL=C
export LC_ALL

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd) || exit 1
tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-staged.XXXXXX") || exit 1
trap 'rm -rf "$tmp"' EXIT HUP INT TERM

failures=0
total=0

check() {
  local name=$1 actual=$2 expected=$3
  total=$((total + 1))
  if [[ $actual == "$expected" ]]; then
    printf '[ OK ] %s\n' "$name"
  else
    printf '[FAIL] %s: expected "%s", got "%s"\n' "$name" "$expected" "$actual"
    failures=$((failures + 1))
  fi
}

new_repo() {
  local dir=$tmp/$1
  mkdir -p "$dir" || exit 1
  (
    cd "$dir" || exit 1
    git init -q . || exit 1
    git config user.email test@example.com
    git config user.name test
    git config commit.gpgsign false
    printf 'base\n' > base.txt
    git add base.txt
    git commit -q -m init
  ) || exit 1
  printf '%s' "$dir"
}

# helper <repo> <mode> <regex>...: prints "<exit code>|<output>".
helper() {
  local repo=$1 mode=$2 out rc
  shift 2
  out=$(
    cd "$repo" || exit 1
    if [[ $mode == none ]]; then unset RUNNER_MODE; else RUNNER_MODE=$mode; fi
    export RUNNER_MODE
    # shellcheck source=../lib/staged.sh
    source "$root/.devsecops/lib/staged.sh"
    staged_skip_unless 'Go files' "$@"
    printf 'reached\n'
  ) 2>&1
  rc=$?
  printf '%s|%s' "$rc" "$out"
}

repo=$(new_repo helper)
(cd "$repo" && printf '# t\n' > notes.md && git add notes.md)
check 'pre-commit skips when only Markdown is staged' \
  "$(helper "$repo" pre-commit '\.go$')" '10|no staged Go files'
check 'pre-push never skips for lack of staged files' \
  "$(helper "$repo" pre-push '\.go$')" '0|reached'
check 'ci never skips for lack of staged files' \
  "$(helper "$repo" ci '\.go$')" '0|reached'
check 'outside the runner a step runs whole' \
  "$(helper "$repo" none '\.go$')" '0|reached'

(cd "$repo" && mkdir -p internal/x && printf 'package x\n' > internal/x/a.go &&
  git add internal)
check 'a nested Go file runs the step' \
  "$(helper "$repo" pre-commit '\.go$')" '0|reached'

repo=$(new_repo deleted)
(cd "$repo" && git rm -q base.txt)
check 'a deleted file does not count as staged' \
  "$(helper "$repo" pre-commit '.*')" '10|no staged Go files'

repo=$(new_repo empty)
check 'nothing staged skips in pre-commit' \
  "$(helper "$repo" pre-commit '.*')" '10|no staged Go files'

mkdir -p "$tmp/not-a-repo"
check 'when git cannot list the files the step runs' \
  "$(GIT_CEILING_DIRECTORIES=$tmp helper "$tmp/not-a-repo" pre-commit '\.go$')" \
  '0|reached'

repo=$(new_repo invalid-pattern)
(cd "$repo" && printf '# t\n' > notes.md && git add notes.md)
invalid=$(helper "$repo" pre-commit '(')
check 'an invalid pattern runs the step' "${invalid%%|*}" '0'

printf '\n%d test(s), %d failure(s)\n' "$total" "$failures"
[ "$failures" -eq 0 ]
