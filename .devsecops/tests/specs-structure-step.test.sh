#!/usr/bin/env bash
# inputs: .devsecops/steps/specs-structure.sh specs/
# Self-tests for the specs-structure step (R-036): a numbered folder under
# specs/ without spec.md, tasks.md or contracts/ fails it and the message
# names the folder and what is missing; specs/_template and loose files are
# ignored. Registration in the runner is asserted by runner-modes.test.sh.
set -u
LC_ALL=C
export LC_ALL

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd) || exit 1
step=$root/.devsecops/steps/specs-structure.sh
tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-specs-structure.XXXXXX") || exit 1
trap 'rm -rf "$tmp"' EXIT HUP INT TERM

failures=0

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
  if ( set -u; "$1" ); then
    printf 'ok   %s\n' "$1"
  else
    printf 'FAIL %s\n' "$1"
    failures=$((failures + 1))
  fi
}

# feature <root> <folder> [skip...]: a complete feature folder, leaving out
# each named part (spec, tasks, contracts).
feature() {
  local dir=$tmp/$1/specs/$2
  shift 2
  mkdir -p "$dir"
  case " $* " in *' spec '*) ;; *) : >"$dir/spec.md" ;; esac
  case " $* " in *' tasks '*) ;; *) : >"$dir/tasks.md" ;; esac
  case " $* " in
    *' contracts '*) ;;
    *) mkdir -p "$dir/contracts" && : >"$dir/contracts/README.md" ;;
  esac
}

run_step() {
  SPECS_STRUCTURE_ROOT=$tmp/$1 PROJECT_ROOT=$tmp/$1 bash "$step" 2>&1
}

test_complete_features_pass() {
  feature ok 001-one
  feature ok 002-two
  local out rc
  out=$(run_step ok)
  rc=$?
  assert_status 0 "$rc"
}

test_missing_spec_names_the_folder() {
  feature nospec 001-one spec
  local out rc
  out=$(run_step nospec)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'specs/001-one: missing spec.md'
}

test_missing_tasks_fails() {
  feature notasks 002-two tasks
  local out rc
  out=$(run_step notasks)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'specs/002-two: missing tasks.md'
}

test_missing_contracts_fails() {
  feature nocontracts 003-three contracts
  local out rc
  out=$(run_step nocontracts)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'specs/003-three: missing contracts/'
}

test_contracts_as_a_file_fails() {
  feature file 003-three contracts
  : >"$tmp/file/specs/003-three/contracts"
  local out rc
  out=$(run_step file)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'specs/003-three: missing contracts/'
}

test_empty_contracts_directory_fails() {
  feature empty 003-three contracts
  mkdir "$tmp/empty/specs/003-three/contracts"
  local out rc
  out=$(run_step empty)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'specs/003-three: missing contracts/'
}

test_nested_contracts_file_counts() {
  feature nested 003-three contracts
  mkdir -p "$tmp/nested/specs/003-three/contracts/sub"
  : >"$tmp/nested/specs/003-three/contracts/sub/a.yaml"
  local out rc
  out=$(run_step nested)
  rc=$?
  assert_status 0 "$rc"
}

test_every_problem_is_reported() {
  feature many 004-four spec tasks contracts
  feature many 005-five tasks
  local out rc
  out=$(run_step many)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'specs/004-four: missing spec.md'
  assert_contains "$out" 'specs/004-four: missing tasks.md'
  assert_contains "$out" 'specs/004-four: missing contracts/'
  assert_contains "$out" 'specs/005-five: missing tasks.md'
}

test_template_and_loose_files_are_ignored() {
  feature ign 001-one
  feature ign _template spec tasks contracts
  : >"$tmp/ign/specs/README.md"
  mkdir -p "$tmp/ign/specs/notes"
  local out rc
  out=$(run_step ign)
  rc=$?
  assert_status 0 "$rc"
}

test_missing_specs_dir_passes() {
  mkdir -p "$tmp/none"
  local out rc
  out=$(run_step none)
  rc=$?
  assert_status 0 "$rc"
}

test_missing_project_root_fails() {
  local out rc
  out=$(env -u PROJECT_ROOT -u SPECS_STRUCTURE_ROOT bash "$step" 2>&1)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'PROJECT_ROOT is not set'
}

test_the_repository_passes() {
  local out rc
  out=$(PROJECT_ROOT=$root bash "$step" 2>&1)
  rc=$?
  assert_status 0 "$rc"
}

# staged_repo <name>: a fixture repository with a committed complete
# feature, ready for staged changes. Prints its path.
staged_repo() {
  local repo=$tmp/$1
  mkdir -p "$repo/specs/001-one/contracts"
  git -C "$repo" init -q
  : >"$repo/specs/001-one/spec.md"
  : >"$repo/specs/001-one/tasks.md"
  : >"$repo/specs/001-one/contracts/README.md"
  git -C "$repo" add specs
  git -C "$repo" -c user.name=t -c user.email=t@example.com \
    -c commit.gpgsign=false commit -q --no-verify -m init
  printf '%s\n' "$repo"
}

# pre_commit <repo>: runs the step in pre-commit mode inside the repo.
pre_commit() {
  (cd "$1" && RUNNER_MODE=pre-commit PROJECT_ROOT=$1 bash "$step" 2>&1)
}

test_pre_commit_skips_without_staged_specs() {
  local repo out rc
  repo=$(staged_repo skip)
  : >"$repo/a.txt"
  git -C "$repo" add a.txt
  out=$(pre_commit "$repo")
  rc=$?
  assert_status 10 "$rc"
  assert_contains "$out" 'no staged specs files'
}

test_pre_commit_runs_with_staged_specs() {
  local repo out rc
  repo=$(staged_repo runs)
  : >"$repo/specs/001-one/notes.md"
  git -C "$repo" add specs
  out=$(pre_commit "$repo")
  rc=$?
  assert_status 0 "$rc"
}

test_staged_tasks_deletion_runs_and_fails() {
  local repo out rc
  repo=$(staged_repo deltasks)
  git -C "$repo" rm -q specs/001-one/tasks.md
  out=$(pre_commit "$repo")
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'specs/001-one: missing tasks.md'
}

test_staged_spec_deletion_runs_and_fails() {
  local repo out rc
  repo=$(staged_repo delspec)
  git -C "$repo" rm -q specs/001-one/spec.md
  out=$(pre_commit "$repo")
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'specs/001-one: missing spec.md'
}

test_staged_contracts_deletion_runs_and_fails() {
  local repo out rc
  repo=$(staged_repo delcontracts)
  git -C "$repo" rm -q specs/001-one/contracts/README.md
  out=$(pre_commit "$repo")
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'specs/001-one: missing contracts/'
}

test_untracked_tasks_does_not_count_in_pre_commit() {
  local repo out rc
  repo=$(staged_repo untracked)
  git -C "$repo" rm -q --cached specs/001-one/tasks.md
  : >"$repo/specs/001-one/tasks.md"
  out=$(pre_commit "$repo")
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'specs/001-one: missing tasks.md'
}

test_untracked_tasks_counts_in_ci() {
  local repo out rc
  repo=$(staged_repo untrackedci)
  git -C "$repo" rm -q --cached specs/001-one/tasks.md
  : >"$repo/specs/001-one/tasks.md"
  out=$(cd "$repo" && RUNNER_MODE=ci PROJECT_ROOT=$repo bash "$step" 2>&1)
  rc=$?
  assert_status 0 "$rc"
}

test_working_tree_deletion_does_not_fail_pre_commit() {
  local repo out rc
  repo=$(staged_repo wtdelete)
  : >"$repo/specs/001-one/notes.md"
  git -C "$repo" add specs
  rm "$repo/specs/001-one/tasks.md"
  out=$(pre_commit "$repo")
  rc=$?
  assert_status 0 "$rc"
}

test_working_tree_deletion_fails_ci() {
  local repo out rc
  repo=$(staged_repo wtdeleteci)
  rm "$repo/specs/001-one/tasks.md"
  out=$(cd "$repo" && RUNNER_MODE=ci PROJECT_ROOT=$repo bash "$step" 2>&1)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'specs/001-one: missing tasks.md'
}

run_case test_complete_features_pass
run_case test_missing_spec_names_the_folder
run_case test_missing_tasks_fails
run_case test_missing_contracts_fails
run_case test_contracts_as_a_file_fails
run_case test_empty_contracts_directory_fails
run_case test_nested_contracts_file_counts
run_case test_every_problem_is_reported
run_case test_template_and_loose_files_are_ignored
run_case test_missing_specs_dir_passes
run_case test_missing_project_root_fails
run_case test_the_repository_passes
run_case test_pre_commit_skips_without_staged_specs
run_case test_pre_commit_runs_with_staged_specs
run_case test_staged_tasks_deletion_runs_and_fails
run_case test_staged_spec_deletion_runs_and_fails
run_case test_staged_contracts_deletion_runs_and_fails
run_case test_untracked_tasks_does_not_count_in_pre_commit
run_case test_untracked_tasks_counts_in_ci
run_case test_working_tree_deletion_does_not_fail_pre_commit
run_case test_working_tree_deletion_fails_ci

exit $((failures > 0))
