#!/usr/bin/env bash
# inputs: .devsecops/steps/go-test.sh .devsecops/tools.lock
# Self-tests of the Go test step (R-026, ER-005). Fixture modules only.
set -u
LC_ALL=C
export LC_ALL

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd) || exit 1
step=$root/.devsecops/steps/go-test.sh
runner=$root/.devsecops/runner.sh
tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-gotest.XXXXXX") || exit 1
trap 'rm -rf "$tmp"' EXIT HUP INT TERM
export GOFLAGS=-mod=mod GOPATH=$tmp/gopath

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

# module <name> <lib body> [<test body>]: a fixture module in package lib.
module() {
  mkdir -p "$tmp/$1"
  printf 'module example.test/%s\n\ngo 1.21\n' "$1" >"$tmp/$1/go.mod"
  printf 'package lib\n\n%s\n' "$2" >"$tmp/$1/lib.go"
  if [ $# -ge 3 ]; then
    printf 'package lib\n\nimport "testing"\n\n%s\n' "$3" \
      >"$tmp/$1/lib_test.go"
  fi
}

run_step() {
  GO_ROOT=$tmp/$1 PROJECT_ROOT=$tmp/$1 RUNNER_MODE=ci bash "$step" 2>&1
}

test_passing_tests_pass() {
  module good 'func One() int { return 1 }' \
    'func TestOne(t *testing.T) { if One() != 1 { t.Fatal("x") } }'
  local out rc
  out=$(run_step good)
  rc=$?
  assert_status 0 "$rc"
}

test_deleted_tests_fail() {
  module notests 'func One() int { return 1 }'
  local out rc
  out=$(run_step notests)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'no tests'
}

test_failing_test_fails() {
  module bad 'func One() int { return 1 }' \
    'func TestOne(t *testing.T) { t.Fatal("boom") }'
  local out rc
  out=$(run_step bad)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'boom'
}

test_data_race_fails() {
  module race 'func Inc(n *int) { *n++ }' \
    'func TestRace(t *testing.T) {
	n := 0
	done := make(chan bool)
	go func() { Inc(&n); done <- true }()
	Inc(&n)
	<-done
}'
  local out rc
  out=$(run_step race)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'DATA RACE'
}

test_skipped_test_fails() {
  module skipped 'func One() int { return 1 }' \
    'func TestOne(t *testing.T) { t.Skip("later") }'
  local out rc
  out=$(run_step skipped)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'skipped test'
}

test_file_without_test_functions_fails() {
  module empty 'func One() int { return 1 }' 'var _ = testing.Short'
  local out rc
  out=$(run_step empty)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'no tests'
}

# flag_in_step <file>: true when the step passes -short, -skip or -run.
flag_in_step() {
  grep -qE '^[^#]*go test.*(-short|-skip|-run)' "$1"
}

test_step_has_no_short_or_skip_flag() {
  ! flag_in_step "$step"
}

test_flag_check_catches_a_short_flag() {
  local flag mutated=$tmp/mutated.sh
  for flag in -short -skip=X -run=X; do
    sed "s/-count=1/-count=1 $flag/" "$step" >"$mutated"
    flag_in_step "$mutated" || {
      printf '  flag check missed %s\n' "$flag" >&2
      exit 1
    }
  done
}

test_goflags_short_fails() {
  module goflags 'func One() int { return 1 }' \
    'func TestOne(t *testing.T) { if One() != 1 { t.Fatal("x") } }'
  local out rc
  out=$(GOFLAGS=-short run_step goflags)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'GOFLAGS'
  out=$(GOFLAGS=-run=TestOne run_step goflags)
  rc=$?
  assert_status 1 "$rc"
}

test_indirect_skip_fails_at_run_time() {
  module indirect 'func One() int { return 1 }' \
    'func TestOne(t *testing.T) { f := t.Skip; f("later") }'
  local out rc
  out=$(run_step indirect)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'skipped at run time'
}

test_skip_message_names_the_file() {
  module skipnamed 'func One() int { return 1 }' \
    'func TestOne(t *testing.T) { t.Skip("later") }'
  local out
  out=$(run_step skipnamed)
  assert_contains "$out" 'lib_test.go:'
}

test_step_uses_race_and_shuffle() {
  grep -qE 'go test .*-race' "$step" && grep -qE 'go test .*-shuffle=on' "$step"
}

test_missing_module_skips() {
  mkdir -p "$tmp/empty-root"
  local out rc
  out=$(run_step empty-root)
  rc=$?
  assert_status 10 "$rc"
}

test_missing_project_root_fails() {
  local out rc
  out=$(env -u PROJECT_ROOT -u GO_ROOT bash "$step" 2>&1)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'PROJECT_ROOT is not set'
}

test_runner_registers_the_step() {
  grep -qE '^register_step "pre-push ci" go-test ' "$runner"
}

run_case test_passing_tests_pass
run_case test_deleted_tests_fail
run_case test_failing_test_fails
run_case test_data_race_fails
run_case test_skipped_test_fails
run_case test_file_without_test_functions_fails
run_case test_step_has_no_short_or_skip_flag
run_case test_flag_check_catches_a_short_flag
run_case test_goflags_short_fails
run_case test_indirect_skip_fails_at_run_time
run_case test_skip_message_names_the_file
run_case test_step_uses_race_and_shuffle
run_case test_missing_module_skips
run_case test_missing_project_root_fails
run_case test_runner_registers_the_step

printf '%d test(s), %d failure(s)\n' "$total" "$failures"
exit $((failures > 0))
