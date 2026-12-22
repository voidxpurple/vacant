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

assert_not_contains() {
  case $1 in
    *"$2"*)
      printf '  unexpected: %s\n' "$2" >&2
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

# pkg <module> <subpkg> <lib body> [<test body>]: adds a subpackage.
pkg() {
  mkdir -p "$tmp/$1/$2"
  printf 'package %s\n\n%s\n' "$2" "$3" >"$tmp/$1/$2/lib.go"
  if [ $# -ge 4 ]; then
    printf 'package %s\n\nimport "testing"\n\n%s\n' "$2" "$4" \
      >"$tmp/$1/$2/lib_test.go"
  fi
}

# multimodule <name>: initializes an empty fixture module.
multimodule() {
  mkdir -p "$tmp/$1"
  printf 'module example.test/%s\n\ngo 1.21\n' "$1" >"$tmp/$1/go.mod"
}

run_step() {
  GO_ROOT=$tmp/$1 PROJECT_ROOT=$tmp/$1 RUNNER_MODE=ci bash "$step" 2>&1
}

tail_output() {
  printf '%s\n' "$1" | tail -n 25
}

summary_section() {
  printf '%s\n' "$1" | awk '/^go-test: failure summary$/ { show = 1 } show'
}

test_passing_tests_pass() {
  module good 'func One() int { return 1 }' \
    'func TestOne(t *testing.T) { if One() != 1 { t.Fatal("x") } }'
  local out rc
  out=$(run_step good)
  rc=$?
  assert_status 0 "$rc"
  assert_not_contains "$out" 'failure summary'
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

test_failed_non_last_package_in_engine_tail() {
  multimodule engtail
  pkg engtail a 'func One() int { return 1 }' \
    'func TestFailA(t *testing.T) { t.Fatal("boom") }'
  local ztests='' i
  for i in $(seq -w 1 30); do
    ztests+="func TestPass${i}(t *testing.T) {}"$'\n'
  done
  pkg engtail z 'func Two() int { return 2 }' "$ztests"
  local out rc
  out=$(
    PROJECT_ROOT=$tmp/engtail
    GO_ROOT=$tmp/engtail
    RUNNER_MODE=ci
    export PROJECT_ROOT GO_ROOT RUNNER_MODE
    # shellcheck source=../logging.sh
    source "$root/.devsecops/logging.sh"
    # shellcheck source=../engine.sh
    source "$root/.devsecops/engine.sh"
    engine_add_step go-test "Go test" "" "$step"
    engine_run
  )
  rc=$?
  assert_status 1 "$rc"
  grep -qx 'ENGINE_TAIL_LINES=25' "$root/.devsecops/engine.sh" || exit 1
  assert_contains "$out" 'FAIL example.test/engtail/a (-test.shuffle '
  assert_contains "$out" 'test example.test/engtail/a: TestFailA'
}

test_data_race_summary_in_tail() {
  multimodule racetail
  pkg racetail a 'func Inc(n *int) { *n++ }' \
    'func TestRace(t *testing.T) {
	n := 0
	done := make(chan bool)
	go func() { Inc(&n); done <- true }()
	Inc(&n)
	<-done
}'
  pkg racetail z 'func Ok() int { return 1 }' \
    'func TestOk(t *testing.T) {}'
  local out rc tail
  out=$(run_step racetail)
  rc=$?
  assert_status 1 "$rc"
  tail=$(tail_output "$out")
  assert_contains "$tail" 'FAIL example.test/racetail/a (-test.shuffle '
  assert_contains "$tail" 'data race'
  assert_contains "$tail" 'test example.test/racetail/a: TestRace'
}

test_compile_error_summary_names_package() {
  multimodule buildfail
  pkg buildfail a 'func Bad() { missingSymbol() }' \
    'func TestA(t *testing.T) {}'
  pkg buildfail z 'func Ok() int { return 1 }' \
    'func TestOk(t *testing.T) {}'
  local out rc tail
  out=$(run_step buildfail)
  rc=$?
  assert_status 1 "$rc"
  tail=$(tail_output "$out")
  assert_contains "$tail" 'FAIL example.test/buildfail/a (build failed)'
}

test_panic_summary_names_package() {
  multimodule panicfail
  pkg panicfail a 'func Ok() int { return 1 }' \
    'func TestBgPanic(t *testing.T) {
	ch := make(chan struct{})
	go func() { panic("bgboom") }()
	<-ch
}'
  pkg panicfail b 'func Ok() int { return 1 }' \
    'func TestDirectPanic(t *testing.T) { panic("directboom") }'
  pkg panicfail z 'func Ok() int { return 1 }' \
    'func TestOk(t *testing.T) {}'
  local out rc tail
  out=$(run_step panicfail)
  rc=$?
  assert_status 1 "$rc"
  tail=$(tail_output "$out")
  assert_contains "$tail" 'FAIL example.test/panicfail/a (-test.shuffle '
  assert_contains "$tail" 'panic'
  assert_contains "$tail" 'FAIL example.test/panicfail/b (-test.shuffle '
  assert_contains "$tail" 'test example.test/panicfail/b: TestDirectPanic'
}

test_many_failures_prioritize_packages_and_count_omitted() {
  multimodule manyfail
  local atests='' i
  for i in $(seq -w 1 26); do
    atests+="func TestA${i}(t *testing.T) { t.Fatal(\"fail\") }"$'\n'
  done
  pkg manyfail a 'func One() int { return 1 }' "$atests"
  pkg manyfail b 'func Two() int { return 2 }' \
    'func TestB01(t *testing.T) { t.Fatal("fail") }'
  local out rc summary line_count pkg_a_line pkg_b_line first_test_line
  out=$(run_step manyfail)
  rc=$?
  assert_status 1 "$rc"
  summary=$(summary_section "$out")
  line_count=$(printf '%s\n' "$summary" | wc -l)
  if [ "$line_count" -gt 25 ]; then
    printf '  summary too long: %d lines\n' "$line_count" >&2
    exit 1
  fi
  assert_contains "$summary" 'FAIL example.test/manyfail/a (-test.shuffle '
  assert_contains "$summary" 'FAIL example.test/manyfail/b (-test.shuffle '
  assert_contains "$summary" '6 more failing test(s) omitted'
  pkg_a_line=$(printf '%s\n' "$summary" |
    grep -n 'FAIL example.test/manyfail/a ' | cut -d: -f1)
  pkg_b_line=$(printf '%s\n' "$summary" |
    grep -n 'FAIL example.test/manyfail/b ' | cut -d: -f1)
  first_test_line=$(printf '%s\n' "$summary" |
    grep -n '^  test ' | head -n 1 | cut -d: -f1)
  if [ -z "$first_test_line" ] ||
    [ "$pkg_a_line" -ge "$first_test_line" ] ||
    [ "$pkg_b_line" -ge "$first_test_line" ]; then
    printf '  package lines must precede all test lines\n' >&2
    printf '%s\n' "$summary" >&2
    exit 1
  fi
}

test_many_failed_packages_fit_tail_and_count_omitted() {
  multimodule manypkgs
  local i
  for i in $(seq -w 1 26); do
    pkg manypkgs "p${i}" 'func One() int { return 1 }' \
      "func TestP${i}(t *testing.T) { t.Fatal(\"fail\") }"
  done
  local out rc summary line_count
  out=$(run_step manypkgs)
  rc=$?
  assert_status 1 "$rc"
  summary=$(summary_section "$out")
  line_count=$(printf '%s\n' "$summary" | wc -l)
  if [ "$line_count" -gt 25 ]; then
    printf '  summary too long: %d lines\n' "$line_count" >&2
    exit 1
  fi
  assert_contains "$summary" '3 more failed package(s)'
  assert_contains "$summary" '26 failing test(s) omitted'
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
run_case test_failed_non_last_package_in_engine_tail
run_case test_data_race_summary_in_tail
run_case test_compile_error_summary_names_package
run_case test_panic_summary_names_package
run_case test_many_failures_prioritize_packages_and_count_omitted
run_case test_many_failed_packages_fit_tail_and_count_omitted

printf '%d test(s), %d failure(s)\n' "$total" "$failures"
exit $((failures > 0))
