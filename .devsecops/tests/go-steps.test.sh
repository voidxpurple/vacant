#!/usr/bin/env bash
# Self-tests of the Go steps: build, format, vet and lint (R-021, ER-005).
set -u
LC_ALL=C
export LC_ALL

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd) || exit 1
steps=$root/.devsecops/steps
runner=$root/.devsecops/runner.sh
tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-go.XXXXXX") || exit 1
trap 'rm -rf "$tmp"' EXIT HUP INT TERM
export GOFLAGS=-mod=mod GOCACHE=$tmp/cache GOPATH=$tmp/gopath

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

# module <name> <body>: a fixture module whose main.go holds <body>.
module() {
  mkdir -p "$tmp/$1"
  printf 'module example.test/%s\n\ngo 1.21\n' "$1" >"$tmp/$1/go.mod"
  printf '%s\n' "$2" >"$tmp/$1/main.go"
}

clean_src() {
  printf '// Package main is a fixture.\npackage main\n\nfunc main() {}\n'
}

# run_step <step> <module>
run_step() {
  GO_ROOT=$tmp/$2 PROJECT_ROOT=$tmp/$2 RUNNER_MODE=ci GOLANGCI_CONFIG=$root/.golangci.yml \
    bash "$steps/go-$1.sh" 2>&1
}

test_clean_module_passes_all_steps() {
  module clean "$(clean_src)"
  local step out rc
  for step in build format vet lint; do
    out=$(run_step "$step" clean)
    rc=$?
    assert_status 0 "$rc"
  done
}

test_unformatted_file_fails_format() {
  module unformatted "$(printf 'package main\n\nfunc main() {\nx := 1\n_ = x}\n')"
  local out rc
  out=$(run_step format unformatted)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'unformatted files'
}

test_compile_error_fails_build() {
  module broken "$(printf 'package main\n\nfunc main() { undefined() }\n')"
  local out rc
  out=$(run_step build broken)
  rc=$?
  assert_status 1 "$rc"
}

test_vet_finding_fails_vet() {
  module vetfail "$(printf 'package main\n\nimport "fmt"\n\nfunc main() {\n\tfmt.Printf("%%d\\n", "x")\n}')"
  local out rc
  out=$(run_step vet vetfail)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'Printf'
}

test_lint_finding_fails_lint() {
  module lintfail "$(printf 'package main\n\nimport "os"\n\nfunc main() {\n\tos.Remove("x")\n}')"
  local out rc
  out=$(run_step lint lintfail)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'errcheck'
}

test_nolint_comment_fails_lint() {
  module nolint "$(printf 'package main\n\nimport "os"\n\nfunc main() {\n\tos.Remove("x") //nolint:errcheck\n}')"
  local out rc
  out=$(run_step lint nolint)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'suppression comment'
}

test_relaxed_lint_config_fails_lint() {
  module relaxed "$(clean_src)"
  printf 'version: "2"\n' >"$tmp/relaxed/.golangci.yml"
  local out rc
  out=$(run_step lint relaxed)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'relaxed config file found'
}

test_missing_module_skips() {
  mkdir -p "$tmp/empty"
  local step out rc
  for step in build format vet lint; do
    out=$(run_step "$step" empty)
    rc=$?
    assert_status 10 "$rc"
  done
}

test_go_files_without_module_fail() {
  mkdir -p "$tmp/nomod/apps/bot"
  printf 'package main\n' >"$tmp/nomod/apps/bot/main.go"
  local step out rc
  for step in build format vet lint; do
    out=$(run_step "$step" nomod)
    rc=$?
    assert_status 1 "$rc"
    assert_contains "$out" 'but there is no module'
  done
}

test_nolint_without_module_is_not_hidden() {
  mkdir -p "$tmp/nomod2"
  printf 'package main\n\nfunc main() {} //nolint\n' >"$tmp/nomod2/main.go"
  local out rc
  out=$(run_step lint nomod2)
  rc=$?
  assert_status 1 "$rc"
}

test_missing_project_root_fails() {
  local step out rc
  for step in build format vet lint; do
    out=$(env -u PROJECT_ROOT -u GO_ROOT bash "$steps/go-$step.sh" 2>&1)
    rc=$?
    assert_status 1 "$rc"
    assert_contains "$out" 'PROJECT_ROOT is not set'
  done
}

test_missing_lint_tool_fails() {
  module notool "$(clean_src)"
  local out rc
  out=$(GOLANGCI_LINT=/nonexistent/golangci-lint run_step lint notool)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'golangci-lint is not installed'
}

test_runner_registers_the_steps() {
  local id
  for id in go-build go-format go-vet go-lint; do
    grep -qE '^register_step "[^"]*\<ci\>[^"]*" '"$id " "$runner" || return 1
  done
  grep -qE '^register_step "[^"]*\<pre-commit\>[^"]*" go-format ' "$runner" ||
    return 1
}

test_config_has_no_exclusions() {
  ! grep -qiE 'exclusions|exclude|nolint:|skip-' "$root/.golangci.yml"
}

run_case test_clean_module_passes_all_steps
run_case test_unformatted_file_fails_format
run_case test_compile_error_fails_build
run_case test_vet_finding_fails_vet
run_case test_lint_finding_fails_lint
run_case test_nolint_comment_fails_lint
run_case test_relaxed_lint_config_fails_lint
run_case test_missing_module_skips
run_case test_go_files_without_module_fail
run_case test_nolint_without_module_is_not_hidden
run_case test_missing_project_root_fails
run_case test_missing_lint_tool_fails
run_case test_runner_registers_the_steps
run_case test_config_has_no_exclusions

printf '%d/%d passed\n' "$((total - failures))" "$total"
exit $((failures > 0))
