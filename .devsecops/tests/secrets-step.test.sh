#!/usr/bin/env bash
# inputs: .devsecops/steps/secrets.sh .devsecops/tools.lock
# Self-tests of the secret scan step (R-021, ER-009). Fixture repositories
# only. The fake token is assembled at run time, so no secret-like text is
# stored in the repository.
set -u
LC_ALL=C
export LC_ALL

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd) || exit 1
step=$root/.devsecops/steps/secrets.sh
runner=$root/.devsecops/runner.sh
tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-secrets-test.XXXXXX") || exit 1
trap 'rm -rf "$tmp"' EXIT HUP INT TERM
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.test
export GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@example.test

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

fake_token() {
  printf 'token = "%s%s"\n' 'ghp_' 'aB3dE5gH7jK9mN1pQ3sT5vW7yZ9bD1fH3jK5'
}

# The inline ignore marker is assembled at run time, so this file never
# contains it and needs no exclusion from the step.
inline_ignore() {
  printf '%s # gitleaks:%s\n' "$(fake_token | tr -d '\n')" 'allow'
}

# repo <name>: an initialised repository with one clean commit.
repo() {
  local dir=$tmp/$1
  mkdir -p "$dir"
  git -C "$dir" init -q -b main
  printf 'clean\n' >"$dir/README.txt"
  git -C "$dir" add README.txt
  git -C "$dir" commit -q -m init
}

run_step() {
  local name=$1 mode=$2
  SECRETS_ROOT=$tmp/$name PROJECT_ROOT=$tmp/$name RUNNER_MODE=$mode \
    bash "$step" 2>&1
}

test_staged_token_fails_pre_commit() {
  repo dirty
  fake_token >"$tmp/dirty/config.txt"
  git -C "$tmp/dirty" add config.txt
  local out rc
  out=$(run_step dirty pre-commit)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'github-pat'
}

test_unstaged_token_is_ignored_in_pre_commit() {
  repo unstaged
  printf 'ok\n' >"$tmp/unstaged/a.txt"
  git -C "$tmp/unstaged" add a.txt
  fake_token >"$tmp/unstaged/config.txt"
  local out rc
  out=$(run_step unstaged pre-commit)
  rc=$?
  assert_status 0 "$rc"
}

test_clean_staged_file_passes() {
  repo clean
  printf 'hello\n' >"$tmp/clean/a.txt"
  git -C "$tmp/clean" add a.txt
  local out rc
  out=$(run_step clean pre-commit)
  rc=$?
  assert_status 0 "$rc"
}

test_nothing_staged_skips() {
  repo nostage
  local out rc
  out=$(run_step nostage pre-commit)
  rc=$?
  assert_status 10 "$rc"
}

test_allowlist_file_fails() {
  repo allow
  printf 'a\n' >"$tmp/allow/a.txt"
  printf '[allowlist]\npaths = ["a.txt"]\n' >"$tmp/allow/.gitleaks.toml"
  git -C "$tmp/allow" add a.txt .gitleaks.toml
  local out rc
  out=$(run_step allow pre-commit)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'allowlist file found'
}

test_inline_ignore_fails() {
  repo inline
  inline_ignore >"$tmp/inline/c.txt"
  git -C "$tmp/inline" add c.txt
  local out rc
  out=$(run_step inline pre-commit)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'inline ignore'
}

test_inline_ignore_in_a_test_file_fails() {
  repo inlinetest
  inline_ignore >"$tmp/inlinetest/c.test.sh"
  git -C "$tmp/inlinetest" add c.test.sh
  local out rc
  out=$(run_step inlinetest pre-commit)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'inline ignore'
}

test_ci_scans_pull_request_history() {
  repo hist
  git -C "$tmp/hist" branch base
  fake_token >"$tmp/hist/config.txt"
  git -C "$tmp/hist" add config.txt
  git -C "$tmp/hist" commit -q -m leak
  git -C "$tmp/hist" rm -q config.txt
  git -C "$tmp/hist" commit -q -m remove
  local out rc
  out=$(SECRETS_BASE=base run_step hist ci)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'github-pat'
}

test_ci_ignores_history_before_base() {
  repo old
  fake_token >"$tmp/old/config.txt"
  git -C "$tmp/old" add config.txt
  git -C "$tmp/old" commit -q -m leak
  git -C "$tmp/old" branch base
  printf 'x\n' >"$tmp/old/b.txt"
  git -C "$tmp/old" add b.txt
  git -C "$tmp/old" commit -q -m more
  git -C "$tmp/old" rm -q config.txt
  git -C "$tmp/old" commit -q -m remove
  local out rc
  out=$(SECRETS_BASE=base run_step old ci)
  rc=$?
  assert_status 0 "$rc"
}

test_missing_tool_fails() {
  repo notool
  local out rc
  out=$(GITLEAKS=/nonexistent/gitleaks run_step notool ci)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'gitleaks is not installed'
}

test_missing_project_root_fails() {
  local out rc
  out=$(env -u PROJECT_ROOT -u SECRETS_ROOT bash "$step" 2>&1)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'PROJECT_ROOT is not set'
}

test_runner_registers_the_step() {
  grep -qE '^register_step "pre-commit ci" secrets ' "$runner"
}

run_case test_staged_token_fails_pre_commit
run_case test_unstaged_token_is_ignored_in_pre_commit
run_case test_clean_staged_file_passes
run_case test_nothing_staged_skips
run_case test_allowlist_file_fails
run_case test_inline_ignore_fails
run_case test_inline_ignore_in_a_test_file_fails
run_case test_ci_scans_pull_request_history
run_case test_ci_ignores_history_before_base
run_case test_missing_tool_fails
run_case test_missing_project_root_fails
run_case test_runner_registers_the_step

printf '%d test(s), %d failure(s)\n' "$total" "$failures"
exit $((failures > 0))
