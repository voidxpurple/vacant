#!/usr/bin/env bash
# inputs: .devsecops/steps/go-coverage.sh .devsecops/tools.lock
# Self-tests of the Go coverage step (R-025, ER-005). Fixture modules only.
set -u
LC_ALL=C
export LC_ALL

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd) || exit 1
step=$root/.devsecops/steps/go-coverage.sh
runner=$root/.devsecops/runner.sh
tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-gocover.XXXXXX") || exit 1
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

# module <name>: an empty fixture module.
module() {
  mkdir -p "$tmp/$1"
  printf 'module example.test/%s\n\ngo 1.21\n' "$1" >"$tmp/$1/go.mod"
}

# pkg <module> <dir> <lib body> [<test body>]: a package in a fixture.
pkg() {
  mkdir -p "$tmp/$1/$2"
  printf 'package %s\n\n%s\n' "$2" "$3" >"$tmp/$1/$2/lib.go"
  if [ $# -ge 4 ]; then
    printf 'package %s\n\nimport "testing"\n\n%s\n' "$2" "$4" \
      >"$tmp/$1/$2/lib_test.go"
  fi
}

full_lib='func One() int { return 1 }'
full_test='func TestOne(t *testing.T) { if One() != 1 { t.Fatal("x") } }'
half_lib='func A(b bool) int {
	if b {
		return 1
	}
	return 2
}'
half_test='func TestA(t *testing.T) { if A(true) != 1 { t.Fatal("x") } }'

run_step() {
  GO_ROOT=$tmp/$1 PROJECT_ROOT=$tmp/$1 RUNNER_MODE=ci bash "$step" 2>&1
}

test_covered_module_passes() {
  module good
  pkg good a "$full_lib" "$full_test"
  local out rc
  out=$(run_step good)
  rc=$?
  assert_status 0 "$rc"
}

test_low_package_fails_and_is_named() {
  module low
  pkg low a "$full_lib" "$full_test"
  pkg low b "$half_lib" "$half_test"
  local out rc
  out=$(run_step low)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'example.test/low/b'
}

test_package_without_tests_fails() {
  module untested
  pkg untested a "$full_lib" "$full_test"
  pkg untested b "$full_lib"
  local out rc
  out=$(run_step untested)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'example.test/untested/b'
}

test_just_above_threshold_passes() {
  module edge
  pkg edge a 'func A(n int) int {
	if n == 0 {
		return 0
	}
	n++
	n++
	n++
	return n
}' 'func TestA(t *testing.T) { if A(1) != 4 { t.Fatal("x") } }'
  local out rc
  out=$(run_step edge)
  rc=$?
  # 5 of 6 statements run: above the threshold.
  assert_status 0 "$rc"
}

test_module_total_below_threshold_fails() {
  module total
  pkg total a "$half_lib" "$half_test"
  local out rc
  out=$(run_step total)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'module'
}

test_exclusion_file_fails() {
  local f
  for f in .codecov.yml codecov.yml .coverignore .testcoverage.yml; do
    module "excl"
    pkg excl a "$full_lib" "$full_test"
    : >"$tmp/excl/$f"
    local out rc
    out=$(run_step excl)
    rc=$?
    assert_status 1 "$rc"
    assert_contains "$out" "$f"
    rm -f "$tmp/excl/$f"
  done
}

test_ignore_directive_fails() {
  local d
  for d in '// coverage:ignore' '//nocover' '// cover:ignore' '// LCOV_EXCL_LINE'; do
    module directive
    pkg directive a "$full_lib
$d" "$full_test"
    local out rc
    out=$(run_step directive)
    rc=$?
    assert_status 1 "$rc"
    assert_contains "$out" 'lib.go:'
  done
}

test_build_tag_fails() {
  module tags
  pkg tags a "$full_lib" "$full_test"
  printf '//go:build ignore\n\npackage a\n' >"$tmp/tags/a/extra.go"
  local out rc
  out=$(run_step tags)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'extra.go'
}

test_goflags_tags_or_coverpkg_fails() {
  module flags
  pkg flags a "$full_lib" "$full_test"
  local out rc
  out=$(GOFLAGS=-tags=x run_step flags)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'GOFLAGS'
  out=$(GOFLAGS=-coverpkg=./a run_step flags)
  rc=$?
  assert_status 1 "$rc"
}

test_failing_tests_fail() {
  module broken
  pkg broken a "$full_lib" 'func TestOne(t *testing.T) { t.Fatal("boom") }'
  local out rc
  out=$(run_step broken)
  rc=$?
  assert_status 1 "$rc"
}

test_goflags_overlay_fails() {
  module overlay
  pkg overlay a "$full_lib" "$full_test"
  local out rc
  out=$(GOFLAGS=-overlay=x.json run_step overlay)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'GOFLAGS'
}

test_file_name_suffix_fails() {
  module suffix
  pkg suffix a "$full_lib" "$full_test"
  printf 'package a\n\nfunc W() int { return 4 }\n' \
    >"$tmp/suffix/a/lib_windows.go"
  local out rc
  out=$(run_step suffix)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'lib_windows.go'
}

# 1998 of 2501 statements: 79.968%, which go test prints as 80.0%.
test_rounding_does_not_hide_a_shortfall() {
  module round
  mkdir -p "$tmp/round/a"
  {
    printf 'package a\n\nfunc Hit() int {\n\tx := 0\n'
    seq 1998 | sed 's/.*/\tx++/'
    printf '\treturn x\n}\n\nfunc Miss() int {\n\tx := 0\n'
    seq 499 | sed 's/.*/\tx++/'
    printf '\treturn x\n}\n'
  } >"$tmp/round/a/lib.go"
  printf 'package a\n\nimport "testing"\n\n%s\n' \
    'func TestHit(t *testing.T) { Hit() }' >"$tmp/round/a/lib_test.go"
  local out rc
  out=$(run_step round)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'below 80%'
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
  grep -qE '^register_step "pre-push ci" go-coverage ' "$runner"
}

run_case test_covered_module_passes
run_case test_low_package_fails_and_is_named
run_case test_package_without_tests_fails
run_case test_just_above_threshold_passes
run_case test_module_total_below_threshold_fails
run_case test_exclusion_file_fails
run_case test_ignore_directive_fails
run_case test_build_tag_fails
run_case test_goflags_tags_or_coverpkg_fails
run_case test_failing_tests_fail
run_case test_goflags_overlay_fails
run_case test_file_name_suffix_fails
run_case test_rounding_does_not_hide_a_shortfall
run_case test_missing_module_skips
run_case test_missing_project_root_fails
run_case test_runner_registers_the_step

printf '%d test(s), %d failure(s)\n' "$total" "$failures"
exit $((failures > 0))
