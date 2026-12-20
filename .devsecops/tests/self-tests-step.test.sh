#!/usr/bin/env bash
# inputs: .devsecops/steps/self-tests.sh
# Self-tests for the self-tests step: it runs every *.test.sh under
# hooks/tests, .devsecops/tests and tests, fails on a failing test and
# fails (never skips) when no test file exists. Fixtures only.
set -u
LC_ALL=C
export LC_ALL
unset GITHUB_STEP_SUMMARY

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

assert_not_contains() {
  case $1 in
    *"$2"*)
      printf '  unexpected: %s\n' "$2" >&2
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

test_summary_table_lists_every_file_and_the_total() {
  fixture summary tests:a.test.sh:0 tests:b.test.sh:1 hooks/tests:c.test.sh:0
  printf '#!/usr/bin/env bash\nsleep 0.3\n' >"$tmp/summary/tests/a.test.sh"
  local file=$tmp/summary.md rc
  GITHUB_STEP_SUMMARY=$file run_step summary >/dev/null
  rc=$?
  assert_status 1 "$rc"
  local text
  text=$(<"$file")
  assert_matches "$text" \
    $'\\| tests/a.test.sh \\| [0-9]+\\.[0-9] \\| passed \\|'
  assert_matches "$text" \
    $'\\| tests/b.test.sh \\| [0-9]+\\.[0-9] \\| failed \\|'
  assert_matches "$text" \
    $'\\| hooks/tests/c.test.sh \\| [0-9]+\\.[0-9] \\| passed \\|'
  assert_matches "$text" $'\\| Total \\| [0-9]+\\.[0-9] \\| failed \\|'
  local first
  first=$(grep -m1 -E '^\| (tests|hooks)/' "$file")
  assert_contains "$first" 'tests/a.test.sh'
}

test_summary_table_is_appended_not_replaced() {
  fixture append tests:a.test.sh:0
  local file=$tmp/append.md
  printf 'earlier line\n' >"$file"
  GITHUB_STEP_SUMMARY=$file run_step append >/dev/null
  assert_contains "$(<"$file")" 'earlier line'
  assert_contains "$(<"$file")" '| tests/a.test.sh |'
}

test_nothing_is_written_without_the_summary_variable() {
  fixture nosummary tests:a.test.sh:0
  mkdir -p "$tmp/nosummary-cwd"
  local out rc
  out=$(cd "$tmp/nosummary-cwd" && run_step nosummary)
  rc=$?
  assert_status 0 "$rc"
  assert_contains "$out" '1 test file(s) passed'
  [[ -z $(ls -A "$tmp/nosummary-cwd") ]] || return 1
  [[ $(find "$tmp/nosummary" -type f | wc -l) -eq 1 ]] || return 1
}

# partner_fixture <name>: two files that each wait for the marker of the
# other, so they pass only when they run together.
partner_fixture() {
  local name=$1 me other
  mkdir -p "$tmp/$name/tests"
  for me in a b; do
    other=b
    [[ $me == b ]] && other=a
    printf '#!/usr/bin/env bash\n: >"%s/%s.%s"\nfor _ in {1..50}; do\n' \
      "$tmp/$name" "$name" "$me" >"$tmp/$name/tests/$me.test.sh"
    printf '  [ -e "%s/%s.%s" ] && exit 0\n  sleep 0.1\ndone\nexit 1\n' \
      "$tmp/$name" "$name" "$other" >>"$tmp/$name/tests/$me.test.sh"
  done
}

test_two_jobs_run_two_files_together() {
  partner_fixture pair2
  local rc
  SELF_TESTS_JOBS=2 run_step pair2 >/dev/null
  rc=$?
  assert_status 0 "$rc"
}

# log_fixture <name>: two files that log start and end with a pause between.
log_fixture() {
  local name=$1 me
  mkdir -p "$tmp/$name/tests"
  for me in a b; do
    printf '#!/usr/bin/env bash\necho "start %s" >>"%s/log"\nsleep 0.2\n' \
      "$me" "$tmp/$name" >"$tmp/$name/tests/$me.test.sh"
    printf 'echo "end %s" >>"%s/log"\n' \
      "$me" "$tmp/$name" >>"$tmp/$name/tests/$me.test.sh"
  done
}

assert_one_at_a_time() {
  local want=$'start a\nend a\nstart b\nend b'
  [[ $(<"$tmp/$1/log") == "$want" ]] || {
    printf '  files overlapped:\n' >&2
    sed 's/^/    /' "$tmp/$1/log" >&2
    return 1
  }
}

test_one_job_runs_the_files_one_at_a_time() {
  log_fixture serial1
  SELF_TESTS_JOBS=1 run_step serial1 >/dev/null
  assert_one_at_a_time serial1
}

test_a_job_count_below_one_is_taken_as_one() {
  log_fixture serial0
  SELF_TESTS_JOBS=0 run_step serial0 >/dev/null
  assert_one_at_a_time serial0 || return 1
  log_fixture serialx
  SELF_TESTS_JOBS=abc run_step serialx >/dev/null
  assert_one_at_a_time serialx
}

test_parallel_output_is_whole_and_in_sorted_order() {
  mkdir -p "$tmp/whole/tests"
  local name
  for name in a b c d; do
    printf '#!/usr/bin/env bash\nprintf "%s line 1\\n"\nsleep 0.1\n' \
      "$name" >"$tmp/whole/tests/$name.test.sh"
    printf 'printf "%s line 2\\n"\nsleep 0.1\nprintf "%s line 3\\n"\n' \
      "$name" "$name" >>"$tmp/whole/tests/$name.test.sh"
  done
  local out rc
  out=$(SELF_TESTS_JOBS=4 run_step whole)
  rc=$?
  assert_status 0 "$rc"
  local want got
  want=$(for name in a b c d; do
    printf '%s line 1\n%s line 2\n%s line 3\n' "$name" "$name" "$name"
  done)
  got=$(grep -E '^[a-d] line' <<<"$out")
  [[ $got == "$want" ]] || {
    printf '  output mixed or out of order:\n%s\n' "$got" >&2
    return 1
  }
  local order
  order=$(grep -oE 'running tests/[a-d]' <<<"$out" | tr '\n' ' ')
  local sorted='running tests/a running tests/b '
  sorted+='running tests/c running tests/d '
  [[ $order == "$sorted" ]] || {
    printf '  running lines out of order: %s\n' "$order" >&2
    return 1
  }
}

test_a_failing_file_does_not_stop_the_others_in_parallel() {
  fixture pfail tests:a.test.sh:1 tests:b.test.sh:0 tests:c.test.sh:0
  local out rc
  out=$(SELF_TESTS_JOBS=3 run_step pfail)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'ran b.test.sh'
  assert_contains "$out" 'ran c.test.sh'
  assert_contains "$out" '1 test file(s) failed'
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

# input_fixture <name> <inputs>: tests/a.test.sh declares the inputs; the
# optional third argument is the line number of the declaration.
input_fixture() {
  local name=$1 inputs=$2 line=${3:-2} i
  mkdir -p "$tmp/$name/tests"
  {
    printf '#!/usr/bin/env bash\n'
    for ((i = 2; i < line; i++)); do
      printf '# filler\n'
    done
    printf '# inputs: %s\nprintf "ran a\\n"\n' "$inputs"
  } >"$tmp/$name/tests/a.test.sh"
  printf '#!/usr/bin/env bash\nprintf "ran b\\n"\n' \
    >"$tmp/$name/tests/b.test.sh"
}

run_changed_step() {
  local name=$1 changed=$2
  printf '%s' "$changed" >"$tmp/$name.changed"
  PIPELINE_CHANGED_FILE=$tmp/$name.changed run_step "$name"
}

test_a_file_with_no_changed_input_is_skipped() {
  input_fixture skip 'internal/ docs/*.md'
  local out rc
  out=$(run_changed_step skip $'README.md\n')
  rc=$?
  assert_status 0 "$rc"
  assert_contains "$out" 'tests/a.test.sh skipped: no input changed'
  assert_not_contains "$out" 'ran a'
  assert_contains "$out" 'ran b'
  assert_contains "$out" '1 test file(s) passed'
}

test_a_changed_input_runs_the_file() {
  input_fixture match 'internal/ docs/*.md'
  local out
  out=$(run_changed_step match $'internal/domain/job.go\n')
  assert_contains "$out" 'ran a'
  out=$(run_changed_step match $'docs/a.md\n')
  assert_contains "$out" 'ran a'
}

test_the_file_and_the_implicit_inputs_run_the_file() {
  input_fixture implicit 'internal/'
  local out path
  for path in tests/a.test.sh .devsecops/runner.sh .devsecops/engine.sh \
    .devsecops/logging.sh .devsecops/lib/go.sh \
    .devsecops/steps/self-tests.sh; do
    out=$(run_changed_step implicit "$path"$'\n')
    assert_contains "$out" 'ran a'
  done
}

test_a_file_without_inputs_always_runs() {
  fixture noinputs tests:a.test.sh:0
  local out
  out=$(run_changed_step noinputs $'README.md\n')
  assert_contains "$out" 'ran a.test.sh'
}

test_a_declaration_after_line_20_is_ignored() {
  input_fixture late 'internal/' 21
  local out
  out=$(run_changed_step late $'README.md\n')
  assert_contains "$out" 'ran a'
  input_fixture early 'internal/' 20
  out=$(run_changed_step early $'README.md\n')
  assert_contains "$out" 'skipped: no input changed'
}

test_unknown_changed_paths_run_every_file() {
  input_fixture unknown 'internal/'
  local out
  out=$(run_step unknown)
  assert_contains "$out" 'ran a'
  assert_not_contains "$out" 'skipped'
  out=$(PIPELINE_CHANGED_FILE=$tmp/missing run_step unknown)
  assert_contains "$out" 'ran a'
}

test_every_file_skipped_still_passes() {
  input_fixture allskip 'internal/'
  printf '#!/usr/bin/env bash\n# inputs: docs/\nexit 1\n' \
    >"$tmp/allskip/tests/b.test.sh"
  local out rc
  out=$(run_changed_step allskip $'README.md\n')
  rc=$?
  assert_status 0 "$rc"
  assert_contains "$out" '0 test file(s) passed, 2 skipped'
}

test_the_table_lists_a_skipped_file() {
  input_fixture table 'internal/'
  local file=$tmp/table.md rc
  printf 'README.md\n' >"$tmp/table.changed"
  PIPELINE_CHANGED_FILE=$tmp/table.changed GITHUB_STEP_SUMMARY=$file \
    run_step table >/dev/null
  rc=$?
  assert_status 0 "$rc"
  assert_matches "$(<"$file")" $'\\| tests/a.test.sh \\| 0\\.0 \\| skipped \\|'
  assert_matches "$(<"$file")" $'\\| tests/b.test.sh \\| [0-9]+\\.[0-9] \\| passed \\|'
  assert_matches "$(<"$file")" $'\\| Total \\| [0-9]+\\.[0-9] \\| passed \\|'
}

test_a_skipped_file_is_not_a_slowest_file() {
  input_fixture slow 'internal/'
  local out tail
  out=$(run_changed_step slow $'README.md\n')
  tail=${out##*self-tests: slowest files}
  assert_not_contains "$tail" 'a.test.sh'
}

test_progress_lines_mark_the_start_and_the_end_of_each_file() {
  fixture progress tests:a.test.sh:0 tests:b.test.sh:1
  local out
  out=$(PIPELINE_ENGINE=1 SELF_TESTS_JOBS=1 run_step progress)
  assert_matches "$out" $'@progress starting tests/a.test.sh\n'
  assert_matches "$out" \
    $'@progress ended tests/a.test.sh in [0-9]+\\.[0-9]s\n'
  assert_matches "$out" $'@progress starting tests/b.test.sh\n'
  assert_matches "$out" \
    $'@progress ended tests/b.test.sh in [0-9]+\\.[0-9]s\n'
  assert_not_contains "$out" '@progress self-tests:'
}

test_progress_lines_are_plain_outside_the_engine() {
  fixture plain-progress tests:a.test.sh:0
  local out
  out=$(
    unset PIPELINE_ENGINE
    SELF_TESTS_JOBS=1 run_step plain-progress
  )
  assert_matches "$out" $'starting tests/a.test.sh\n'
  assert_matches "$out" $'ended tests/a.test.sh in [0-9]+\\.[0-9]s\n'
  assert_not_contains "$out" '@progress'
}

test_the_start_line_comes_before_the_file_ends() {
  mkdir -p "$tmp/live/tests"
  printf '#!/usr/bin/env bash\nfor _ in $(seq 1 100); do\n' \
    >"$tmp/live/tests/a.test.sh"
  printf '  [ -e "%s/live/go" ] && exit 0\n  sleep 0.05\ndone\nexit 1\n' \
    "$tmp" >>"$tmp/live/tests/a.test.sh"
  local log=$tmp/live.log seen=0 i rc
  PIPELINE_ENGINE=1 run_step live >"$log" 2>&1 &
  local pid=$!
  for i in $(seq 1 100); do
    if grep -qF 'starting tests/a.test.sh' "$log"; then
      seen=1
      break
    fi
    sleep 0.05
  done
  : >"$tmp/live/go"
  wait "$pid"
  rc=$?
  assert_status 0 "$rc"
  [ "$seen" -eq 1 ] || return 1
}

test_the_files_start_in_the_priority_order() {
  local name
  mkdir -p "$tmp/order/tests"
  for name in zeta alpha go-coverage-step install-tools go-steps \
    agents-parity-cases self-tests-step go-test-step; do
    printf '#!/usr/bin/env bash\nexit 0\n' >"$tmp/order/tests/$name.test.sh"
  done
  local out got want
  out=$(PIPELINE_ENGINE=1 SELF_TESTS_JOBS=1 run_step order)
  got=$(grep -oE 'starting tests/[a-z-]+' <<<"$out" | sed 's/.*tests\///' |
    tr '\n' ' ')
  want='install-tools go-steps go-test-step self-tests-step '
  want+='agents-parity-cases alpha go-coverage-step zeta '
  [[ $got == "$want" ]] || {
    printf '  start order: %s\n' "$got" >&2
    return 1
  }
}

test_a_priority_name_with_no_file_is_ignored() {
  fixture noprio tests:b.test.sh:0 tests:a.test.sh:0
  local out rc got
  out=$(
    unset PIPELINE_ENGINE
    SELF_TESTS_JOBS=1 run_step noprio
  )
  rc=$?
  assert_status 0 "$rc"
  got=$(grep -oE 'starting tests/[a-z]' <<<"$out" | tr '\n' ' ')
  [[ $got == 'starting tests/a starting tests/b ' ]] || return 1
}

run_case test_progress_lines_mark_the_start_and_the_end_of_each_file
run_case test_progress_lines_are_plain_outside_the_engine
run_case test_the_start_line_comes_before_the_file_ends
run_case test_the_files_start_in_the_priority_order
run_case test_a_priority_name_with_no_file_is_ignored
run_case test_runs_every_test_file_in_all_three_directories
run_case test_ignores_files_without_the_test_suffix
run_case test_failing_test_fails_and_the_others_still_run
run_case test_prints_the_time_of_a_passing_file
run_case test_prints_the_time_of_a_failing_file_and_goes_on
run_case test_prints_the_total_and_the_five_slowest_files
run_case test_slowest_files_are_listed_slowest_first
run_case test_summary_table_lists_every_file_and_the_total
run_case test_summary_table_is_appended_not_replaced
run_case test_nothing_is_written_without_the_summary_variable
run_case test_two_jobs_run_two_files_together
run_case test_one_job_runs_the_files_one_at_a_time
run_case test_a_job_count_below_one_is_taken_as_one
run_case test_parallel_output_is_whole_and_in_sorted_order
run_case test_a_failing_file_does_not_stop_the_others_in_parallel
run_case test_empty_directory_fails
run_case test_missing_project_root_fails
run_case test_runner_labels_a_failing_self_test_fail
run_case test_runner_labels_a_passing_self_test_ok_in_ci
run_case test_runner_does_not_run_the_step_in_pre_commit
run_case test_a_file_with_no_changed_input_is_skipped
run_case test_a_changed_input_runs_the_file
run_case test_the_file_and_the_implicit_inputs_run_the_file
run_case test_a_file_without_inputs_always_runs
run_case test_a_declaration_after_line_20_is_ignored
run_case test_unknown_changed_paths_run_every_file
run_case test_every_file_skipped_still_passes
run_case test_the_table_lists_a_skipped_file
run_case test_a_skipped_file_is_not_a_slowest_file
printf '\n%d test(s), %d failure(s)\n' "$total" "$failures"
[ "$failures" -eq 0 ]
