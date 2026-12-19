#!/usr/bin/env bash
# inputs: .devsecops/engine.sh
# Self-tests for the parallel scheduler of the engine: PIPELINE_JOBS slots,
# dependencies, a failing step, the order of the result lines and the progress
# lines. Fixture steps only; no assertion is on seconds.
set -u
LC_ALL=C
export LC_ALL

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd) || exit 1
logging=$root/.devsecops/logging.sh
engine=$root/.devsecops/engine.sh
tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-engine-parallel.XXXXXX") || exit 1
trap 'rm -rf "$tmp"' EXIT HUP INT TERM

failures=0
total=0

fail() {
  printf '  %s\n' "$*" >&2
  exit 1
}

assert_status() {
  [ "$1" -eq "$2" ] || fail "expected exit $1, got $2"
}

assert_contains() {
  case $1 in
    *"$2"*) ;;
    *)
      printf '%s\n' "$1" | sed 's/^/    /' >&2
      fail "missing: $2"
      ;;
  esac
}

assert_not_contains() {
  case $1 in
    *"$2"*)
      printf '%s\n' "$1" | sed 's/^/    /' >&2
      fail "unexpected: $2"
      ;;
  esac
}

assert_file_present() {
  [ -f "$1" ] || fail "missing file: $1"
}

assert_file_absent() {
  [ ! -e "$1" ] || fail "unexpected file: $1"
}

line_of() {
  printf '%s\n' "$1" | grep -nF -- "$2" | head -n 1 | cut -d: -f1
}

assert_before() {
  local a b
  a=$(line_of "$1" "$2")
  b=$(line_of "$1" "$3")
  [ -n "$a" ] || fail "missing: $2"
  [ -n "$b" ] || fail "missing: $3"
  [ "$a" -lt "$b" ] || fail "'$2' is not before '$3'"
}

mkdir -p "$tmp/steps"

write_step() {
  printf '#!/usr/bin/env bash\n%s\n' "$2" >"$tmp/steps/$1.sh"
}

write_step pass 'printf "quiet output\n"'
write_step fail 'printf "boom\n"; exit 1'

write_step wait-a ': >"$TMARK/a"
for _ in $(seq 1 "$TICKS"); do [ -e "$TMARK/b" ] && exit 0; sleep 0.05; done
exit 1'
write_step wait-b ': >"$TMARK/b"
for _ in $(seq 1 "$TICKS"); do [ -e "$TMARK/a" ] && exit 0; sleep 0.05; done
exit 1'

write_step parent ': >"$TMARK/parent-done"'
write_step child '[ -e "$TMARK/parent-done" ] && : >"$TMARK/child-saw-parent"
: >"$TMARK/child-ran"'

write_step bad 'exit 1'
write_step long 'for _ in $(seq 1 100); do [ -e "$TMARK/release-long" ] && break; sleep 0.05; done
[ -e "$TMARK/release-long" ] || exit 1
: >"$TMARK/long-finished"'
write_step after-bad ': >"$TMARK/after-bad-ran"'

write_step slow-one 'for _ in $(seq 1 100); do [ -e "$TMARK/release-slow" ] && break; sleep 0.05; done
[ -e "$TMARK/release-slow" ] || exit 1'
write_step quick-two ': >"$TMARK/quick-done"'
write_step third 'true'

write_step progress 'printf "@progress half way\n"
printf "secret detail\n"
for _ in $(seq 1 100); do [ -e "$TMARK/seen" ] && break; sleep 0.05; done
printf "more secret detail\n"'
write_step progress-fail 'printf "@progress warming up\n"; printf "kaput\n"; exit 1'

graph() {
  export RUNNER_COLOR=never
  export PROJECT_ROOT=$root
  export RUNNER_MODE=ci
  export TMARK=$tmp/marks
  unset PIPELINE_CHANGED_FILE
  # shellcheck source=../logging.sh
  source "$logging"
  # shellcheck source=../engine.sh
  source "$engine"
  case $1 in
    partners)
      engine_add_step a "Step A" "" "$tmp/steps/wait-a.sh"
      engine_add_step b "Step B" "" "$tmp/steps/wait-b.sh"
      ;;
    chain)
      engine_add_step parent "Parent" "" "$tmp/steps/parent.sh"
      engine_add_step child "Child" "parent" "$tmp/steps/child.sh"
      ;;
    blocking)
      engine_add_step bad "Bad" "" "$tmp/steps/bad.sh"
      engine_add_step long "Long" "" "$tmp/steps/long.sh"
      engine_add_step after-bad "After bad" "bad" "$tmp/steps/after-bad.sh"
      ;;
    order)
      engine_add_step slow "Slow one" "" "$tmp/steps/slow-one.sh"
      engine_add_step quick "Quick two" "" "$tmp/steps/quick-two.sh"
      engine_add_step third "Third" "" "$tmp/steps/third.sh"
      ;;
    progress)
      engine_add_step progress "Progress step" "" "$tmp/steps/progress.sh"
      engine_add_step passing "Passing step" "" "$tmp/steps/pass.sh"
      ;;
    progress-fail)
      engine_add_step progress-fail "Failing progress" "" \
        "$tmp/steps/progress-fail.sh"
      ;;
  esac
  engine_run
}

fresh_marks() {
  rm -rf "$tmp/marks"
  mkdir -p "$tmp/marks"
}

test_two_slots_run_two_steps_together() {
  local out status
  fresh_marks
  out=$(PIPELINE_JOBS=2 TICKS=100 graph partners)
  status=$?
  assert_status 0 "$status"
  assert_contains "$out" '[ OK ] Step A ('
  assert_contains "$out" '[ OK ] Step B ('
}

test_one_slot_runs_one_step_at_a_time() {
  local out status
  fresh_marks
  out=$(PIPELINE_JOBS=1 TICKS=20 graph partners)
  status=$?
  assert_status 1 "$status"
  assert_contains "$out" '[FAIL] Step A: exit 1'
}

test_a_job_count_below_one_is_taken_as_one() {
  local out status
  fresh_marks
  out=$(PIPELINE_JOBS=0 TICKS=20 graph partners)
  status=$?
  assert_status 1 "$status"
  assert_contains "$out" '[FAIL] Step A: exit 1'
}

test_a_dependent_starts_after_its_dependency_ends() {
  local out status
  fresh_marks
  out=$(PIPELINE_JOBS=4 graph chain)
  status=$?
  assert_status 0 "$status"
  assert_file_present "$tmp/marks/child-saw-parent"
  assert_before "$out" '[ OK ] Parent (' '[STEP 2/2] Child - Running'
}

run_until_seen() {
  local scenario=$1 jobs=$2 text=$3 marker=$4 log=$tmp/$1.log pid i
  run_seen=0
  : >"$log"
  PIPELINE_JOBS=$jobs graph "$scenario" >"$log" 2>&1 &
  pid=$!
  for i in $(seq 1 100); do
    if grep -qF -- "$text" "$log"; then
      run_seen=1
      break
    fi
    sleep 0.05
  done
  : >"$tmp/marks/$marker"
  wait "$pid"
  run_status=$?
  run_out=$(<"$log")
}

test_a_failure_blocks_dependents_and_stops_nobody() {
  local out status
  fresh_marks
  run_until_seen blocking 4 '[FAIL] Bad: exit 1' release-long
  [ "$run_seen" -eq 1 ] || fail "the failure of Bad did not show"
  out=$run_out
  status=$run_status
  assert_status 1 "$status"
  assert_file_present "$tmp/marks/long-finished"
  assert_file_absent "$tmp/marks/after-bad-ran"
  assert_contains "$out" '[FAIL] Bad: exit 1'
  assert_contains "$out" '[ OK ] Long ('
  assert_contains "$out" "[BLOCKED] After bad: dependency 'bad' did not pass"
  assert_before "$out" '[FAIL] Bad: exit 1' '[ OK ] Long ('
}

test_result_lines_follow_the_end_and_the_summary_follows_registration() {
  local out status
  fresh_marks
  run_until_seen order 3 '[ OK ] Quick two (' release-slow
  [ "$run_seen" -eq 1 ] || fail "the result of Quick two did not show"
  out=$run_out
  status=$run_status
  assert_status 0 "$status"
  assert_before "$out" '[ OK ] Quick two (' '[ OK ] Slow one ('
  assert_before "$out" '[STEP 1/3] Slow one - Running' '[ OK ] Quick two ('
  assert_before "$out" ' slow ' ' quick '
  assert_before "$out" ' quick ' ' third '
}

test_a_progress_line_shows_before_the_step_ends() {
  local log pid i seen=0 out status
  fresh_marks
  log=$tmp/progress.log
  : >"$log"
  PIPELINE_JOBS=2 graph progress >"$log" 2>&1 &
  pid=$!
  for i in $(seq 1 100); do
    if grep -qF 'Progress step: half way' "$log"; then
      seen=1
      break
    fi
    sleep 0.05
  done
  : >"$tmp/marks/seen"
  wait "$pid"
  status=$?
  out=$(<"$log")
  [ "$seen" -eq 1 ] || fail "the progress line did not show while running"
  assert_status 0 "$status"
  assert_contains "$out" 'Progress step: half way'
  assert_not_contains "$out" 'secret detail'
  assert_not_contains "$out" 'quiet output'
  assert_not_contains "$out" '@progress'
}

test_a_failing_step_keeps_its_output_in_the_summary() {
  local out status
  fresh_marks
  out=$(PIPELINE_JOBS=2 graph progress-fail)
  status=$?
  assert_status 1 "$status"
  assert_contains "$out" 'Failing progress: warming up'
  assert_contains "$out" '--- Failing progress (last 25 lines of output) ---'
  assert_contains "$out" 'kaput'
}

run_test() {
  local name=$1 fn=$2
  total=$((total + 1))
  if ("$fn"); then
    printf '[ OK ] %s\n' "$name"
  else
    printf '[FAIL] %s\n' "$name" >&2
    failures=$((failures + 1))
  fi
}

run_test "two slots run two steps together" \
  test_two_slots_run_two_steps_together
run_test "one slot runs one step at a time" \
  test_one_slot_runs_one_step_at_a_time
run_test "a job count below one is taken as one" \
  test_a_job_count_below_one_is_taken_as_one
run_test "a dependent starts after its dependency ends" \
  test_a_dependent_starts_after_its_dependency_ends
run_test "a failure blocks dependents and stops nobody" \
  test_a_failure_blocks_dependents_and_stops_nobody
run_test "result lines follow the end, the summary the registration" \
  test_result_lines_follow_the_end_and_the_summary_follows_registration
run_test "a progress line shows before the step ends" \
  test_a_progress_line_shows_before_the_step_ends
run_test "a failing step keeps its output in the summary" \
  test_a_failing_step_keeps_its_output_in_the_summary

printf '\n%d test(s), %d failure(s)\n' "$total" "$failures"
[ "$failures" -eq 0 ]
