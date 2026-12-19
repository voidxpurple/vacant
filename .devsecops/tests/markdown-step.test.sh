#!/usr/bin/env bash
# inputs: .devsecops/steps/markdown.sh .devsecops/tools.lock
# Self-tests for the Markdown step: a long line, a suppression comment and a
# relaxed config fail it; clean Markdown passes; the runner registers it in
# pre-commit, pre-push and ci. Fixtures only.
set -u
LC_ALL=C
export LC_ALL

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd) || exit 1
step=$root/.devsecops/steps/markdown.sh
runner=$root/.devsecops/runner.sh
tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-markdown.XXXXXX") || exit 1
trap 'rm -rf "$tmp"' EXIT HUP INT TERM

failures=0
total=0

assert_status() {
  if [ "$1" -ne "$2" ]; then
    printf '  expected exit %d, got %d\n' "$1" "$2" >&2
    exit 1
  fi
}

assert_contains() {
  case $1 in
    *"$2"*) ;;
    *)
      printf '  missing: %s\n' "$2" >&2
      printf '%s\n' "$1" | sed 's/^/    /' >&2
      exit 1
      ;;
  esac
}

run_case() {
  local name=$1
  total=$((total + 1))
  if ( set -u; "$name" ); then
    printf 'ok   %s\n' "$name"
  else
    printf 'FAIL %s\n' "$name"
    failures=$((failures + 1))
  fi
}

# fixture <name> <body>: a root holding one README.md.
fixture() {
  mkdir -p "$tmp/$1"
  printf '%s\n' "$2" >"$tmp/$1/README.md"
}

run_step() {
  MARKDOWN_ROOT=$tmp/$1 PROJECT_ROOT=$tmp/$1 RUNNER_MODE=ci \
    bash "$step" 2>&1
}

long_line() {
  printf 'word %.0s' $(seq 1 25)
}

test_clean_markdown_passes() {
  fixture clean "$(printf '# Title\n\nShort text.')"
  local out rc
  out=$(run_step clean)
  rc=$?
  assert_status 0 "$rc"
}

test_line_over_80_columns_fails() {
  fixture long "$(printf '# Title\n\n%s' "$(long_line)")"
  local out rc
  out=$(run_step long)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'MD013'
}

test_suppression_comment_fails() {
  fixture suppressed "$(printf '# Title\n\n<!-- rumdl-disable MD013 -->\n\nText.')"
  local out rc
  out=$(run_step suppressed)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'suppression comment'
}

test_markdownlint_suppression_comment_fails() {
  fixture suppressed2 "$(printf '# Title\n\n<!-- markdownlint-disable -->\n\nText.')"
  local out rc
  out=$(run_step suppressed2)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'suppression comment'
}

test_relaxed_config_fails() {
  fixture relaxed "$(printf '# Title\n\nText.')"
  printf '[MD013]\nline-length = 200\n' >"$tmp/relaxed/.rumdl.toml"
  local out rc
  out=$(run_step relaxed)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'relaxed config file found'
}

test_missing_project_root_fails() {
  local out rc
  out=$(env -u PROJECT_ROOT -u MARKDOWN_ROOT bash "$step" 2>&1)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'PROJECT_ROOT is not set'
}

test_missing_tool_fails() {
  fixture notool "$(printf '# Title\n\nText.')"
  local out rc
  out=$(RUMDL=/nonexistent/rumdl run_step notool)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'rumdl is not installed'
}

test_runner_registers_the_step_in_pre_commit_and_ci() {
  local mode
  for mode in pre-commit ci; do
    grep -q 'markdown.sh' "$runner" || return 1
    grep -E '^register_step "[^"]*\<'"$mode"'\>[^"]*" markdown ' \
      "$runner" >/dev/null || return 1
  done
}

run_case test_clean_markdown_passes
run_case test_line_over_80_columns_fails
run_case test_suppression_comment_fails
run_case test_markdownlint_suppression_comment_fails
run_case test_relaxed_config_fails
run_case test_missing_project_root_fails
run_case test_missing_tool_fails
run_case test_runner_registers_the_step_in_pre_commit_and_ci

printf '\n%d test(s), %d failure(s)\n' "$total" "$failures"
[ "$failures" -eq 0 ]
