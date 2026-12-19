#!/usr/bin/env bash
# Self-tests for the self-tests step: it runs every *.test.sh under
# hooks/tests, .devsecops/tests and tests, fails on a failing test and
# fails (never skips) when no test file exists. Fixtures only.
set -u
LC_ALL=C
export LC_ALL

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd) || exit 1
step=$root/.devsecops/steps/self-tests.sh
tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-self-tests.XXXXXX") || exit 1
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

# fixture <name> <dir>:<file>:<exit code>...: builds a fixture root.
fixture() {
  local name=$1 spec dir file code
  shift
  mkdir -p "$tmp/$name"
  for spec in "$@"; do
    IFS=: read -r dir file code <<<"$spec"
    mkdir -p "$tmp/$name/$dir"
    printf '#!/usr/bin/env bash\nprintf "ran %s\\n"\nexit %s\n' \
      "$file" "$code" >"$tmp/$name/$dir/$file"
  done
}

run_case() {
  local name=$1
  total=$((total + 1))
  if (
    set -u
    "$name"
  ); then
    printf 'ok   %s\n' "$name"
  else
    printf 'FAIL %s\n' "$name"
    failures=$((failures + 1))
  fi
}

stub_runner() {
  local copy=$tmp/$1 name
  mkdir -p "$copy/.devsecops/steps"
  cp "$root/.devsecops/runner.sh" "$root/.devsecops/engine.sh" \
    "$root/.devsecops/logging.sh" "$copy/.devsecops/"
  for name in "$root"/.devsecops/steps/*.sh; do
    printf '#!/usr/bin/env bash\nexit 0\n' \
      >"$copy/.devsecops/steps/$(basename "$name")"
  done
  cp "$step" "$copy/.devsecops/steps/self-tests.sh"
}

run_step() {
  SELF_TESTS_ROOT=$tmp/$1 PROJECT_ROOT=$tmp/$1 bash "$step" 2>&1
}

test_runs_every_test_file_in_all_three_directories() {
  fixture pass hooks/tests:a.test.sh:0 .devsecops/tests:b.test.sh:0 \
    tests:c.test.sh:0
  local out rc
  out=$(run_step pass)
  rc=$?
  assert_status 0 "$rc"
  assert_contains "$out" 'hooks/tests/a.test.sh'
  assert_contains "$out" '.devsecops/tests/b.test.sh'
  assert_contains "$out" 'tests/c.test.sh'
  assert_contains "$out" '3 test file(s) passed'
}

test_ignores_files_without_the_test_suffix() {
  fixture suffix tests:a.test.sh:0 tests:helper.sh:1
  local out rc
  out=$(run_step suffix)
  rc=$?
  assert_status 0 "$rc"
  assert_contains "$out" '1 test file(s) passed'
}

test_failing_test_fails_and_the_others_still_run() {
  fixture failing tests:a.test.sh:1 tests:b.test.sh:0
  local out rc
  out=$(run_step failing)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'ran b.test.sh'
  assert_contains "$out" '1 test file(s) failed'
}

assert_matches() {
  if [[ ! $1 =~ $2 ]]; then
    printf '  no match: %s\n' "$2" >&2
    printf '%s\n' "$1" | sed 's/^/    /' >&2
    exit 1
  fi
}

test_prints_the_time_of_a_passing_file() {
  fixture time-pass tests:a.test.sh:0
  local out rc
  out=$(run_step time-pass)
  rc=$?
  assert_status 0 "$rc"
  assert_matches "$out" \
    $'self-tests: tests/a.test.sh passed in [0-9]+\\.[0-9]s\n'
}

test_prints_the_time_of_a_failing_file_and_goes_on() {
  fixture time-fail tests:a.test.sh:1 tests:b.test.sh:0
  local out rc
  out=$(run_step time-fail)
  rc=$?
  assert_status 1 "$rc"
  assert_matches "$out" \
    $'self-tests: tests/a.test.sh failed in [0-9]+\\.[0-9]s\n'
  assert_matches "$out" \
    $'self-tests: tests/b.test.sh passed in [0-9]+\\.[0-9]s\n'
}

test_prints_the_total_and_the_five_slowest_files() {
  fixture slowest tests:a.test.sh:0 tests:b.test.sh:0 tests:c.test.sh:0 \
    tests:d.test.sh:0 tests:e.test.sh:0 tests:f.test.sh:0 tests:g.test.sh:1
  local out rc
  out=$(run_step slowest)
  rc=$?
  assert_status 1 "$rc"
  assert_matches "$out" $'self-tests: total [0-9]+\\.[0-9]s\n'
  assert_matches "$out" 'self-tests: slowest files'
  local tail=${out##*self-tests: slowest files}
  local lines
  lines=$(printf '%s\n' "$tail" | grep -c -E '^self-tests:   [0-9]+\.[0-9]s ')
  assert_status 5 "$lines"
}

test_slowest_files_are_listed_slowest_first() {
  fixture order tests:a.test.sh:0 tests:b.test.sh:0
  printf '#!/usr/bin/env bash\nsleep 0.3\n' >"$tmp/order/tests/b.test.sh"
  local out
  out=$(run_step order)
  local tail=${out##*self-tests: slowest files}
  local first
  first=$(printf '%s\n' "$tail" | grep -m1 -E '^self-tests:   [0-9]')
  assert_contains "$first" 'tests/b.test.sh'
}

test_empty_directory_fails() {
  mkdir -p "$tmp/empty/tests"
  local out rc
  out=$(run_step empty)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'no *.test.sh files found'
}

test_missing_project_root_fails() {
  local out rc
  out=$(env -u PROJECT_ROOT -u SELF_TESTS_ROOT bash "$step" 2>&1)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'PROJECT_ROOT is not set'
}

# The runner shows [FAIL] for a failing self-test, a non-zero exit code, and
# the step is registered for pre-push and ci, not for pre-commit.
test_runner_labels_a_failing_self_test_fail() {
  fixture runner-fail tests:a.test.sh:1
  stub_runner stub-fail
  local out rc
  out=$(RUNNER_COLOR=never SELF_TESTS_ROOT=$tmp/runner-fail \
    bash "$tmp/stub-fail/.devsecops/runner.sh" pre-push 2>&1)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" '[FAIL] Self-tests'
}

test_runner_labels_a_passing_self_test_ok_in_ci() {
  fixture runner-ok tests:a.test.sh:0
  stub_runner stub-ok
  local out
  out=$(RUNNER_COLOR=never SELF_TESTS_ROOT=$tmp/runner-ok \
    bash "$tmp/stub-ok/.devsecops/runner.sh" ci 2>&1)
  assert_contains "$out" '[ OK ] Self-tests'
}

test_runner_does_not_run_the_step_in_pre_commit() {
  stub_runner stub-pre-commit
  local out
  out=$(RUNNER_COLOR=never \
    bash "$tmp/stub-pre-commit/.devsecops/runner.sh" pre-commit 2>&1)
  case $out in
    *'Self-tests'*)
      printf '  step must not run in pre-commit\n' >&2
      return 1
      ;;
  esac
}

run_case test_runs_every_test_file_in_all_three_directories
run_case test_ignores_files_without_the_test_suffix
run_case test_failing_test_fails_and_the_others_still_run
run_case test_prints_the_time_of_a_passing_file
run_case test_prints_the_time_of_a_failing_file_and_goes_on
run_case test_prints_the_total_and_the_five_slowest_files
run_case test_slowest_files_are_listed_slowest_first
run_case test_empty_directory_fails
run_case test_missing_project_root_fails
run_case test_runner_labels_a_failing_self_test_fail
run_case test_runner_labels_a_passing_self_test_ok_in_ci
run_case test_runner_does_not_run_the_step_in_pre_commit

printf '\n%d test(s), %d failure(s)\n' "$total" "$failures"
[ "$failures" -eq 0 ]
