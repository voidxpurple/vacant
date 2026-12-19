#!/usr/bin/env bash
# inputs: .devsecops/engine.sh
# Self-tests for the pipeline runner: DAG blocking, the four labels and
# their colors, the three modes, the exit code and graph validation.
set -u
LC_ALL=C
export LC_ALL

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd) || exit 1
runner=$root/.devsecops/runner.sh
logging=$root/.devsecops/logging.sh
engine=$root/.devsecops/engine.sh
tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-runner.XXXXXX") || exit 1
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
      printf '%s\n' "$1" | sed 's/^/    /' >&2
      exit 1
      ;;
  esac
}

assert_line_count() {
  local actual
  actual=$(printf '%s\n' "$1" | grep -Fc -- "$2" || true)
  if [ "$actual" -ne "$3" ]; then
    printf '  expected %d line(s) with "%s", got %d\n' "$3" "$2" "$actual" >&2
    printf '%s\n' "$1" | sed 's/^/    /' >&2
    exit 1
  fi
}

assert_label_count() {
  local actual
  actual=$(printf '%s\n' "$1" |
    grep -Ec '^\[( OK |FAIL|SKIP|BLOCKED)\]' || true)
  if [ "$actual" -ne "$2" ]; then
    printf '  expected %d runner label line(s), got %d\n' "$2" "$actual" >&2
    printf '%s\n' "$1" | sed 's/^/    /' >&2
    exit 1
  fi
}

assert_file_present() {
  [ -f "$1" ] || {
    printf '  missing file: %s\n' "$1" >&2
    exit 1
  }
}

assert_file_absent() {
  [ ! -e "$1" ] || {
    printf '  unexpected file: %s\n' "$1" >&2
    exit 1
  }
}

mkdir -p "$tmp/steps"

cat > "$tmp/steps/pass.sh" <<'STEP'
#!/usr/bin/env bash
printf 'pass output\n'
exit 0
STEP

cat > "$tmp/steps/skip.sh" <<'STEP'
#!/usr/bin/env bash
printf 'no changes\n'
exit 10
STEP

cat > "$tmp/steps/fail.sh" <<'STEP'
#!/usr/bin/env bash
printf 'boom\n'
printf '[FAIL] this is step output, not a runner label\n' >&2
exit 1
STEP

cat > "$tmp/steps/mark-pass.sh" <<'STEP'
#!/usr/bin/env bash
printf 'ran\n' > "$MARKER_PASS"
exit 0
STEP

cat > "$tmp/steps/mark-skip.sh" <<'STEP'
#!/usr/bin/env bash
printf 'ran\n' > "$MARKER_SKIP"
exit 0
STEP

cat > "$tmp/steps/mark-both.sh" <<'STEP'
#!/usr/bin/env bash
printf 'ran\n' > "$MARKER_BOTH"
exit 0
STEP

cat > "$tmp/steps/mark-blocked.sh" <<'STEP'
#!/usr/bin/env bash
printf 'ran\n' > "$MARKER_BLOCKED"
exit 0
STEP

cat > "$tmp/steps/mark-after-blocked.sh" <<'STEP'
#!/usr/bin/env bash
printf 'ran\n' > "$MARKER_AFTER_BLOCKED"
exit 0
STEP

cat > "$tmp/steps/mark-blocked-both.sh" <<'STEP'
#!/usr/bin/env bash
printf 'ran\n' > "$MARKER_BLOCKED_BOTH"
exit 0
STEP

mkdir -p "$tmp/proj/.devsecops/steps"

cat > "$tmp/proj/.devsecops/steps/guarded.sh" <<'STEP'
#!/usr/bin/env bash
printf 'ran\n' > "$MARKER_GUARDED"
exit 0
STEP

cat > "$tmp/proj/.devsecops/steps/plain.sh" <<'STEP'
#!/usr/bin/env bash
printf 'ran\n' > "$MARKER_PLAIN"
exit 0
STEP

cat > "$tmp/proj/.devsecops/steps/after.sh" <<'STEP'
#!/usr/bin/env bash
printf 'ran\n' > "$MARKER_AFTER"
exit 0
STEP

# inputs_graph <changed paths, one per line, or unknown>: a graph with a
# step that declares inputs, a step that declares none and a dependent.
# missing points the variable at a file that does not exist.
inputs_graph() {
  local changed=$1
  export RUNNER_COLOR=never
  export PROJECT_ROOT=$tmp/proj
  export RUNNER_MODE=ci
  export MARKER_GUARDED="$tmp/marker-guarded"
  export MARKER_PLAIN="$tmp/marker-plain"
  export MARKER_AFTER="$tmp/marker-after"
  unset PIPELINE_CHANGED_FILE
  if [ "$changed" = missing ]; then
    export PIPELINE_CHANGED_FILE=$tmp/missing
  elif [ "$changed" != unknown ]; then
    printf '%s' "$changed" > "$tmp/changed"
    export PIPELINE_CHANGED_FILE=$tmp/changed
  fi
  # shellcheck source=../logging.sh
  source "$logging"
  # shellcheck source=../engine.sh
  source "$engine"
  engine_add_step guarded "Guarded step" "" \
    "$tmp/proj/.devsecops/steps/guarded.sh" "internal/ docs/*.md"
  engine_add_step plain "Plain step" "" "$tmp/proj/.devsecops/steps/plain.sh"
  engine_add_step after "After guarded" "guarded" \
    "$tmp/proj/.devsecops/steps/after.sh" "internal/"
  engine_run
}

run_graph() {
  local color=${1:-never}
  export RUNNER_COLOR=$color
  export PROJECT_ROOT=$root
  export RUNNER_MODE=pre-commit
  export MARKER_PASS="$tmp/marker-pass"
  export MARKER_SKIP="$tmp/marker-skip"
  export MARKER_BOTH="$tmp/marker-both"
  export MARKER_BLOCKED="$tmp/marker-blocked"
  export MARKER_AFTER_BLOCKED="$tmp/marker-after-blocked"
  export MARKER_BLOCKED_BOTH="$tmp/marker-blocked-both"
  # shellcheck source=../logging.sh
  source "$logging"
  # shellcheck source=../engine.sh
  source "$engine"
  engine_add_step pass "Pass step" "" "$tmp/steps/pass.sh"
  engine_add_step skip "Skip step" "" "$tmp/steps/skip.sh"
  engine_add_step fail "Fail step" "" "$tmp/steps/fail.sh"
  engine_add_step after-pass "After pass" "pass" "$tmp/steps/mark-pass.sh"
  engine_add_step after-skip "After skip" "skip" "$tmp/steps/mark-skip.sh"
  engine_add_step after-both "After pass and skip" "pass,skip" \
    "$tmp/steps/mark-both.sh"
  engine_add_step blocked "Blocked child" "fail" "$tmp/steps/mark-blocked.sh"
  engine_add_step after-blocked "After blocked" "blocked" \
    "$tmp/steps/mark-after-blocked.sh"
  engine_add_step blocked-both "Blocked by one of two" "pass,fail" \
    "$tmp/steps/mark-blocked-both.sh"
  engine_run
}

bad_graph() {
  local scenario=$1
  export RUNNER_COLOR=never
  export PROJECT_ROOT=$root
  export RUNNER_MODE=pre-commit
  source "$logging"
  source "$engine"
  case $scenario in
    late-dep)
      engine_add_step late "Late" "early" "$tmp/steps/pass.sh"
      engine_add_step early "Early" "" "$tmp/steps/pass.sh"
      ;;
    duplicate)
      engine_add_step dup "Dup" "" "$tmp/steps/pass.sh"
      engine_add_step dup "Dup again" "" "$tmp/steps/pass.sh"
      ;;
    invalid-id)
      engine_add_step "Bad" "Bad" "" "$tmp/steps/pass.sh"
      ;;
    missing-script)
      engine_add_step missing "Missing" "" "$tmp/does-not-exist.sh"
      ;;
    *)
      printf 'unknown scenario: %s\n' "$scenario" >&2
      exit 1
      ;;
  esac
  engine_run
}

test_dag() {
  local output status
  rm -f "$tmp"/marker-*
  output=$(run_graph never)
  status=$?
  assert_status 1 "$status"
  assert_line_count "$output" '[ OK ] Pass step (' 1
  assert_line_count "$output" '[ OK ] After pass (' 1
  assert_line_count "$output" '[ OK ] After skip (' 1
  assert_line_count "$output" '[ OK ] After pass and skip (' 1
  assert_line_count "$output" '[SKIP] Skip step: no changes' 1
  assert_line_count "$output" '[FAIL] Fail step: exit 1' 1
  assert_line_count "$output" \
    "[BLOCKED] Blocked child: dependency 'fail' did not pass" 1
  assert_line_count "$output" \
    "[BLOCKED] After blocked: dependency 'blocked' did not pass" 1
  assert_line_count "$output" \
    "[BLOCKED] Blocked by one of two: dependency 'fail' did not pass" 1
  assert_label_count "$output" 9
  assert_file_present "$tmp/marker-pass"
  assert_file_present "$tmp/marker-skip"
  assert_file_present "$tmp/marker-both"
  assert_file_absent "$tmp/marker-blocked"
  assert_file_absent "$tmp/marker-after-blocked"
  assert_file_absent "$tmp/marker-blocked-both"
}

test_colors() {
  local output status esc reset green red yellow purple cyan
  output=$(run_graph always)
  status=$?
  assert_status 1 "$status"
  esc=$(printf '\033')
  reset="${esc}[0m"
  green="${esc}[32m"
  red="${esc}[31m"
  yellow="${esc}[33m"
  purple="${esc}[35m"
  cyan="${esc}[1;36m"
  assert_contains "$output" "${green}[ OK ]${reset}"
  assert_contains "$output" "${red}[FAIL]${reset}"
  assert_contains "$output" "${yellow}[SKIP]${reset}"
  assert_contains "$output" "${purple}[BLOCKED]${reset}"
  assert_contains "$output" "${cyan}==== pipeline: pre-commit ====${reset}"
  assert_contains "$output" "${cyan}==== summary: pre-commit ====${reset}"
}

test_no_colors() {
  local output esc
  output=$(run_graph never)
  esc=$(printf '\033')
  case $output in
    *"$esc"*)
      printf '  unexpected ANSI escape in plain output\n' >&2
      exit 1
      ;;
  esac
}

test_modes() {
  local output status
  # Which steps each mode runs is checked by runner-modes.test.sh, with
  # stub steps. Here only the mode contract of the entry point is checked.
  output=$(RUNNER_COLOR=never "$runner" verify 2>&1)
  status=$?
  assert_status 2 "$status"
  assert_contains "$output" "unknown mode 'verify'"
  assert_contains "$output" "usage:"
  output=$(RUNNER_COLOR=never "$runner" 2>&1)
  status=$?
  assert_status 2 "$status"
  assert_contains "$output" "usage:"
}

test_graph_errors() {
  local output status
  output=$(bad_graph late-dep 2>&1)
  status=$?
  assert_status 2 "$status"
  assert_contains "$output" \
    "dependency 'early' is unknown or declared after the step"

  output=$(bad_graph duplicate 2>&1)
  status=$?
  assert_status 2 "$status"
  assert_contains "$output" "duplicate step id 'dup'"

  output=$(bad_graph invalid-id 2>&1)
  status=$?
  assert_status 2 "$status"
  assert_contains "$output" "invalid step id 'Bad'"

  output=$(bad_graph missing-script 2>&1)
  status=$?
  assert_status 2 "$status"
  assert_contains "$output" "script not found"
}

test_input_skip() {
  local output status
  rm -f "$tmp"/marker-*
  output=$(inputs_graph $'README.md\nspecs/a.md\n')
  status=$?
  assert_status 0 "$status"
  assert_line_count "$output" '[SKIP] Guarded step: no input changed' 1
  assert_line_count "$output" '[SKIP] After guarded: no input changed' 1
  assert_line_count "$output" '[ OK ] Plain step (' 1
  assert_file_absent "$tmp/marker-guarded"
  assert_file_absent "$tmp/marker-after"
  assert_file_present "$tmp/marker-plain"
}

assert_runs_on() {
  local output
  rm -f "$tmp"/marker-*
  output=$(inputs_graph "$1"$'\n')
  assert_not_contains "$output" '[SKIP] Guarded step'
  assert_file_present "$tmp/marker-guarded"
}

test_input_match_runs() {
  assert_runs_on 'internal/domain/job.go' || exit 1
  assert_runs_on 'docs/a.md' || exit 1
}

test_implicit_inputs_run() {
  assert_runs_on '.devsecops/steps/guarded.sh' || exit 1
  assert_runs_on '.devsecops/runner.sh' || exit 1
  assert_runs_on '.devsecops/engine.sh' || exit 1
  assert_runs_on '.devsecops/logging.sh' || exit 1
  assert_runs_on '.devsecops/lib/go.sh' || exit 1
}

test_no_declared_input_runs() {
  local output
  rm -f "$tmp"/marker-*
  output=$(inputs_graph $'unrelated.txt\n')
  assert_file_present "$tmp/marker-plain"
  output=$(inputs_graph '')
  assert_file_present "$tmp/marker-plain"
  assert_contains "$output" '[SKIP] Guarded step: no input changed'
}

test_unknown_changed_paths_run_everything() {
  local output
  rm -f "$tmp"/marker-*
  output=$(inputs_graph unknown)
  assert_not_contains "$output" 'no input changed'
  assert_file_present "$tmp/marker-guarded"
  assert_file_present "$tmp/marker-plain"
  assert_file_present "$tmp/marker-after"
  rm -f "$tmp"/marker-*
  output=$(inputs_graph missing)
  assert_not_contains "$output" 'no input changed'
  assert_file_present "$tmp/marker-guarded"
}

run_test() {
  local name=$1 fn=$2
  total=$((total + 1))
  if ( "$fn" ); then
    printf '[ OK ] %s\n' "$name"
  else
    printf '[FAIL] %s\n' "$name" >&2
    failures=$((failures + 1))
  fi
}

run_test "DAG blocking and the four labels" test_dag
run_test "labels and headers use the toolkit colors" test_colors
run_test "plain output has no ANSI escapes" test_no_colors
run_test "unknown modes are rejected with usage" test_modes
run_test "invalid graphs are rejected" test_graph_errors
run_test "a step with no changed input is skipped" test_input_skip
run_test "a changed input runs the step" test_input_match_runs
run_test "a changed implicit input runs the step" test_implicit_inputs_run
run_test "a step with no declared input always runs" test_no_declared_input_runs
run_test "unknown changed paths run every step" \
  test_unknown_changed_paths_run_everything

printf '\n%d test(s), %d failure(s)\n' "$total" "$failures"
[ "$failures" -eq 0 ]
