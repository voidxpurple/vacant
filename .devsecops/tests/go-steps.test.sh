#!/usr/bin/env bash
# inputs: .devsecops/steps/go-build.sh .devsecops/steps/go-vet.sh .devsecops/steps/go-format.sh .devsecops/steps/go-lint.sh .golangci.yml .devsecops/tools.lock
# Self-tests of the Go steps: build, format, vet and lint (R-021, ER-005).
set -u
LC_ALL=C
export LC_ALL

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd) || exit 1
steps=$root/.devsecops/steps
runner=$root/.devsecops/runner.sh
tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-go.XXXXXX") || exit 1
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
  printf 'version: "2"\n' >"$tmp/relaxed/.golangci.yaml"
  local out rc
  out=$(run_step lint relaxed)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'relaxed config file found'
}

test_nolint_under_node_modules_fails_lint() {
  module nmnolint "$(clean_src)"
  mkdir -p "$tmp/nmnolint/node_modules/x"
  printf 'package x\n\n// F is a fixture.\nfunc F() {} //nolint:all\n' \
    >"$tmp/nmnolint/node_modules/x/x.go"
  local out rc
  out=$(run_step lint nmnolint)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'suppression comment'
}

test_nested_lint_config_fails_lint() {
  module nestedcfg "$(clean_src)"
  mkdir -p "$tmp/nestedcfg/sub"
  printf 'version: "2"\n' >"$tmp/nestedcfg/sub/.golangci.yml"
  local out rc
  out=$(run_step lint nestedcfg)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'relaxed config file found: ./sub/.golangci.yml'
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
  mkdir -p "$tmp/nomod"
  printf 'package main\n' >"$tmp/nomod/main.go"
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
}

# staged_module <name> <staged body> [<worktree body>]: a git fixture whose
# index holds <staged body> as main.go; the working tree holds <worktree
# body> when given.
staged_module() {
  module "$1" "$2"
  git -C "$tmp/$1" init -q
  git -C "$tmp/$1" add -A
  if [ $# -ge 3 ]; then
    printf '%s\n' "$3" >"$tmp/$1/main.go"
  fi
}

# run_pre_commit <step> <module>
run_pre_commit() {
  GO_ROOT=$tmp/$2 PROJECT_ROOT=$tmp/$2 RUNNER_MODE=pre-commit \
    GOLANGCI_CONFIG=$root/.golangci.yml bash "$steps/go-$1.sh" 2>&1
}

test_staged_build_break_fails_pre_commit() {
  staged_module stagedbad "$(printf 'package main\n\nfunc main() { undefined() }\n')"
  local step rc
  for step in build vet; do
    run_pre_commit "$step" stagedbad >/dev/null
    rc=$?
    assert_status 1 "$rc"
  done
}

test_unstaged_build_break_passes_pre_commit() {
  staged_module unstagedbad "$(clean_src)" \
    "$(printf 'package main\n\nfunc main() { undefined() }\n')"
  local step rc
  for step in build format vet lint; do
    run_pre_commit "$step" unstagedbad >/dev/null
    rc=$?
    assert_status 0 "$rc"
  done
}

test_index_break_fails_even_with_clean_worktree() {
  # The working tree is clean but the index is broken: the index wins.
  staged_module stagedonly "$(printf 'package main\n\nfunc main() { undefined() }\n')" \
    "$(clean_src)"
  local rc
  run_pre_commit build stagedonly >/dev/null
  rc=$?
  assert_status 1 "$rc"
}

test_untracked_file_is_not_judged_in_pre_commit() {
  staged_module untracked "$(clean_src)"
  printf 'package main\n\nfunc broken() { undefined() }\n' \
    >"$tmp/untracked/extra.go"
  local rc
  run_pre_commit build untracked >/dev/null
  rc=$?
  assert_status 0 "$rc"
}

test_red_test_with_compiling_stub_passes_pre_commit() {
  staged_module redtest "$(printf '// Package main is a fixture.\npackage main\n\nfunc main() {}\n\n// Double returns twice n; the stub is wrong on purpose.\nfunc Double(n int) int { return n }')"
  printf '// Package main is a fixture.\npackage main\n\nimport "testing"\n\nfunc TestDouble(t *testing.T) {\n\tif Double(2) != 4 {\n\t\tt.Fatal("want 4")\n\t}\n}\n' \
    >"$tmp/redtest/main_test.go"
  git -C "$tmp/redtest" add -A
  local step rc
  for step in build format vet lint; do
    run_pre_commit "$step" redtest >/dev/null
    rc=$?
    assert_status 0 "$rc"
  done
}

test_pre_commit_skips_without_staged_go() {
  mkdir -p "$tmp/nogo"
  git -C "$tmp/nogo" init -q
  printf 'x\n' >"$tmp/nogo/README.md"
  git -C "$tmp/nogo" add -A
  local rc
  run_pre_commit build nogo >/dev/null
  rc=$?
  assert_status 10 "$rc"
}

test_pre_push_judges_the_working_tree() {
  staged_module worktree "$(clean_src)" \
    "$(printf 'package main\n\nfunc main() { undefined() }\n')"
  local out rc
  out=$(GO_ROOT=$tmp/worktree PROJECT_ROOT=$tmp/worktree RUNNER_MODE=pre-push \
    bash "$steps/go-build.sh" 2>&1)
  rc=$?
  assert_status 1 "$rc"
}

# committed_module <name>: a fixture with a commit holding main.go (calls
# helper) and helper.go, so that a later staged change is a real deletion.
# The global and system git configuration is ignored, so no outside hook runs.
committed_module() {
  module "$1" "$(printf '// Package main is a fixture.\npackage main\n\nfunc main() { helper() }')"
  printf 'package main\n\nfunc helper() {}\n' >"$tmp/$1/helper.go"
  printf 'package main\n\nfunc unused() {}\n' >"$tmp/$1/unused.go"
  printf 'readme\n' >"$tmp/$1/README.md"
  git -C "$tmp/$1" init -q
  git -C "$tmp/$1" add -A
  GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null git -C "$tmp/$1" \
    -c user.name=t -c user.email=t@example.test -c commit.gpgsign=false \
    commit -q -m 'fixture'
}

test_staged_deletion_of_used_file_fails_build() {
  committed_module delused
  git -C "$tmp/delused" rm -q helper.go
  local rc
  run_pre_commit build delused >/dev/null
  rc=$?
  assert_status 1 "$rc"
}

test_staged_deletion_of_unused_file_passes_build() {
  committed_module delunused
  git -C "$tmp/delunused" rm -q unused.go
  local rc
  run_pre_commit build delunused >/dev/null
  rc=$?
  assert_status 0 "$rc"
}

test_staged_rename_away_from_go_is_not_skipped() {
  committed_module renamed
  git -C "$tmp/renamed" mv helper.go helper.txt
  local rc
  run_pre_commit build renamed >/dev/null
  rc=$?
  assert_status 1 "$rc"
}

test_staged_readme_deletion_skips_go_steps() {
  committed_module delreadme
  git -C "$tmp/delreadme" rm -q README.md
  local step rc
  for step in build format vet lint; do
    run_pre_commit "$step" delreadme >/dev/null
    rc=$?
    assert_status 10 "$rc"
  done
}

# run_default_config <mode> <module>: go-lint with GOLANGCI_CONFIG and
# GO_ROOT unset, so the step finds the module at the root and reads
# .golangci.yml from the root of the tree it judges.
run_default_config() {
  env -u GOLANGCI_CONFIG -u GO_ROOT PROJECT_ROOT=$tmp/$2 \
    RUNNER_MODE=$1 bash "$steps/go-lint.sh" 2>&1
}

# config_module <name>: a fixture in the project layout whose index holds the
# project lint config at the root and a file that only errcheck rejects.
config_module() {
  mkdir -p "$tmp/$1"
  printf 'module example.test/%s\n\ngo 1.21\n' "$1" >"$tmp/$1/go.mod"
  printf '// Package main is a fixture.\npackage main\n\nimport "os"\n\nfunc main() {\n\tos.Remove("x")\n}\n' \
    >"$tmp/$1/main.go"
  cp "$root/.golangci.yml" "$tmp/$1/.golangci.yml"
  git -C "$tmp/$1" init -q
  git -C "$tmp/$1" add -A
}

test_lint_reads_the_staged_config_in_pre_commit() {
  config_module cfgstaged
  # The working tree has no config: only the index can supply one.
  rm "$tmp/cfgstaged/.golangci.yml"
  local out rc
  out=$(run_default_config pre-commit cfgstaged)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'errcheck'
}

test_lint_reads_the_worktree_config_in_pre_push() {
  config_module cfgwork
  # The index holds the strict config; the working tree has none, so
  # pre-push must report the missing configuration.
  rm "$tmp/cfgwork/.golangci.yml"
  local out rc
  out=$(run_default_config pre-push cfgwork)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'configuration not found'
  # With the config back in the working tree the finding appears.
  cp "$root/.golangci.yml" "$tmp/cfgwork/.golangci.yml"
  out=$(run_default_config pre-push cfgwork)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'errcheck'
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
run_case test_nolint_under_node_modules_fails_lint
run_case test_nested_lint_config_fails_lint
run_case test_missing_module_skips
run_case test_go_files_without_module_fail
run_case test_nolint_without_module_is_not_hidden
run_case test_missing_project_root_fails
run_case test_missing_lint_tool_fails
run_case test_runner_registers_the_steps
run_case test_staged_build_break_fails_pre_commit
run_case test_unstaged_build_break_passes_pre_commit
run_case test_index_break_fails_even_with_clean_worktree
test_two_lint_runs_at_the_same_time_both_pass() {
  local locktmp=$tmp/lint-tmp holder out rc i
  command -v golangci-lint >/dev/null 2>&1 || {
    printf '  golangci-lint is not installed\n' >&2
    return 1
  }
  mkdir -p "$locktmp"
  module parallel "$(clean_src)"
  flock "$locktmp/golangci-lint.lock" bash -c \
    ': >"$1/held"; for _ in $(seq 1 200); do [ -e "$1/release" ] && exit 0; sleep 0.05; done' \
    _ "$locktmp" &
  holder=$!
  for i in $(seq 1 100); do
    [ -e "$locktmp/held" ] && break
    sleep 0.05
  done
  [ -e "$locktmp/held" ] || {
    : >"$locktmp/release"
    wait "$holder"
    printf '  the lock holder did not start\n' >&2
    return 1
  }
  out=$(TMPDIR=$locktmp run_step lint parallel)
  rc=$?
  : >"$locktmp/release"
  wait "$holder"
  assert_status 0 "$rc"
}

run_case test_two_lint_runs_at_the_same_time_both_pass
run_case test_untracked_file_is_not_judged_in_pre_commit
run_case test_red_test_with_compiling_stub_passes_pre_commit
run_case test_pre_commit_skips_without_staged_go
run_case test_staged_deletion_of_used_file_fails_build
run_case test_staged_deletion_of_unused_file_passes_build
run_case test_staged_rename_away_from_go_is_not_skipped
run_case test_staged_readme_deletion_skips_go_steps
run_case test_lint_reads_the_staged_config_in_pre_commit
run_case test_lint_reads_the_worktree_config_in_pre_push
run_case test_pre_push_judges_the_working_tree
run_case test_config_has_no_exclusions

printf '%d/%d passed\n' "$((total - failures))" "$total"
exit $((failures > 0))
