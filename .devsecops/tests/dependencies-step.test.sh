#!/usr/bin/env bash
# Self-tests for the dependencies step: a module without an entry, an entry
# with an empty field and an entry for a module no longer in go.mod fail it;
# matching fixtures pass. Registration in the runner is asserted by
# runner-modes.test.sh.
set -u
LC_ALL=C
export LC_ALL

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd) || exit 1
step=$root/.devsecops/steps/dependencies.sh
tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-dependencies.XXXXXX") || exit 1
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

# entry <module> [what] [why] [cost]: one registry entry.
entry() {
  printf '### %s\n\n- **What it solves:** %s\n' "$1" "${2-Parses things.}"
  printf -- '- **Why not the standard library:** %s\n' "${3-It has no parser.}"
  printf -- '- **Maintenance cost:** %s\n\n' "${4-Low, one release a year.}"
}

# fixture <name> <go.mod body> <registry body>
fixture() {
  mkdir -p "$tmp/$1/apps/bot" "$tmp/$1/docs"
  printf '%s\n' "$2" >"$tmp/$1/apps/bot/go.mod"
  printf '# Dependencies\n\n## Go modules\n\n%s\n' "$3" >"$tmp/$1/docs/DEPENDENCIES.md"
}

gomod='module example.com/vacant

go 1.25

require (
	example.com/a v1.0.0
	example.com/b v2.0.0 // indirect
)

require example.com/c v0.1.0'

full() {
  entry example.com/a
  entry example.com/c
}

run_step() {
  DEPENDENCIES_ROOT=$tmp/$1 PROJECT_ROOT=$tmp/$1 bash "$step" 2>&1
}

test_matching_registry_passes() {
  fixture ok "$gomod" "$(full)"
  local out rc
  out=$(run_step ok)
  rc=$?
  assert_status 0 "$rc"
}

test_missing_module_fails() {
  fixture missing "$gomod" "$(entry example.com/a)"
  local out rc
  out=$(run_step missing)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'example.com/c: no entry'
}

test_empty_field_fails() {
  fixture empty "$gomod" "$(entry example.com/a; entry example.com/c '')"
  local out rc
  out=$(run_step empty)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'example.com/c: empty field "What it solves"'
}

test_absent_field_fails() {
  fixture absent "$(printf '%s\nrequire example.com/d v1.0.0' "$gomod")" \
    "$(full; printf '### example.com/d\n\n- **What it solves:** x\n')"
  local out rc
  out=$(run_step absent)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'example.com/d: empty field "Why not the standard library"'
}

test_stale_entry_fails() {
  fixture stale "$gomod" "$(full; entry example.com/gone)"
  local out rc
  out=$(run_step stale)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'example.com/gone: not in go.mod'
}

test_no_modules_and_no_entries_passes() {
  fixture none 'module example.com/vacant

go 1.25' ''
  local out rc
  out=$(run_step none)
  rc=$?
  assert_status 0 "$rc"
}

test_missing_registry_fails_when_modules_exist() {
  fixture noreg "$gomod" ''
  rm "$tmp/noreg/docs/DEPENDENCIES.md"
  local out rc
  out=$(run_step noreg)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'docs/DEPENDENCIES.md not found'
}

test_missing_project_root_fails() {
  local out rc
  out=$(env -u PROJECT_ROOT -u DEPENDENCIES_ROOT bash "$step" 2>&1)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'PROJECT_ROOT is not set'
}

test_fenced_example_heading_is_ignored() {
  fixture fenced "$gomod" "$(printf '```markdown\n'; entry example.com/x; \
    printf '```\n\n'; full)"
  local out rc
  out=$(run_step fenced)
  rc=$?
  assert_status 0 "$rc"
}

test_prose_section_is_ignored() {
  fixture prose "$gomod" "$(full; printf '## Notes\n\n'; \
    entry example.com/x '')"
  local out rc
  out=$(run_step prose)
  rc=$?
  assert_status 0 "$rc"
}

test_tools_section_is_ignored() {
  fixture tools "$gomod" "$(full; printf '## Tools\n\n'; \
    entry example.com/tool '')"
  local out rc
  out=$(run_step tools)
  rc=$?
  assert_status 0 "$rc"
}

test_indirect_only_module_needs_no_entry() {
  fixture indirect "$gomod" "$(full)"
  local out rc
  out=$(run_step indirect)
  rc=$?
  assert_status 0 "$rc"
}

test_entry_for_indirect_module_fails() {
  fixture indirect_entry "$gomod" "$(full; entry example.com/b)"
  local out rc
  out=$(run_step indirect_entry)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'example.com/b: not a direct requirement'
}

test_single_line_indirect_is_ignored() {
  fixture single "$(printf '%s\nrequire example.com/e v1.0.0 // indirect' \
    "$gomod")" "$(full)"
  local out rc
  out=$(run_step single)
  rc=$?
  assert_status 0 "$rc"
}

test_direct_module_still_needs_an_entry() {
  fixture direct "$gomod" "$(entry example.com/c)"
  local out rc
  out=$(run_step direct)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'example.com/a: no entry'
}

run_case test_matching_registry_passes
run_case test_missing_module_fails
run_case test_empty_field_fails
run_case test_absent_field_fails
run_case test_stale_entry_fails
run_case test_no_modules_and_no_entries_passes
run_case test_missing_registry_fails_when_modules_exist
run_case test_missing_project_root_fails
run_case test_fenced_example_heading_is_ignored
run_case test_prose_section_is_ignored
run_case test_tools_section_is_ignored
run_case test_indirect_only_module_needs_no_entry
run_case test_entry_for_indirect_module_fails
run_case test_single_line_indirect_is_ignored
run_case test_direct_module_still_needs_an_entry

exit $((failures > 0))
