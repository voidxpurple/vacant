#!/usr/bin/env bash
# inputs: .devsecops/steps/dependencies.sh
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
  mkdir -p "$tmp/$1/docs"
  printf '%s\n' "$2" >"$tmp/$1/go.mod"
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

# lock <fixture> <tool>...: a tools.lock with one table per tool, plus the
# sub-tables the real file has.
lock() {
  local name=$1 tool
  shift
  mkdir -p "$tmp/$name/.devsecops"
  : >"$tmp/$name/.devsecops/tools.lock"
  printf 'version = 1\n' >>"$tmp/$name/.devsecops/tools.lock"
  for tool in "$@"; do
    printf '\n[tools.%s]\nversion = "1.0.0"\n\n[tools.%s.sha256]\nlinux-amd64 = "x"\n' \
      "$tool" "$tool" >>"$tmp/$name/.devsecops/tools.lock"
  done
}

# tools_section <entry>...: the Tools section after the Go modules one.
tools_section() {
  printf '\n## Tools\n\n%s\n' "$*"
}

test_matching_tools_pass() {
  fixture tools_ok "$gomod" "$(full; tools_section "$(entry alpha; entry beta)")"
  lock tools_ok alpha beta
  local out rc
  out=$(run_step tools_ok)
  rc=$?
  assert_status 0 "$rc"
  assert_contains "$out" '2 tool(s) registered'
}

test_locked_tool_without_entry_fails() {
  fixture tools_missing "$gomod" "$(full; tools_section "$(entry alpha)")"
  lock tools_missing alpha beta
  local out rc
  out=$(run_step tools_missing)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'beta: tool has no entry'
}

test_entry_for_unlocked_tool_fails() {
  fixture tools_stale "$gomod" "$(full; tools_section "$(entry alpha; entry gone)")"
  lock tools_stale alpha
  local out rc
  out=$(run_step tools_stale)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'gone: tool is not in .devsecops/tools.lock'
}

test_tool_entry_empty_field_fails() {
  fixture tools_empty "$gomod" \
    "$(full; tools_section "$(entry alpha 'Lints.' '' 'Low.')")"
  lock tools_empty alpha
  local out rc
  out=$(run_step tools_empty)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'alpha: empty field "Why not the standard library"'
}

test_tool_entry_absent_field_fails() {
  fixture tools_absent "$gomod" \
    "$(full; tools_section "$(printf '### alpha\n\n- **What it solves:** x\n')")"
  lock tools_absent alpha
  local out rc
  out=$(run_step tools_absent)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'alpha: empty field "Maintenance cost"'
}

test_tool_entry_under_go_modules_does_not_count() {
  fixture tools_wrong "$gomod" "$(full; entry alpha)"
  lock tools_wrong alpha
  local out rc
  out=$(run_step tools_wrong)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'alpha: not in go.mod'
  assert_contains "$out" 'alpha: tool has no entry'
}

test_tools_without_registry_fail() {
  fixture tools_noreg 'module example.com/vacant

go 1.25' ''
  rm "$tmp/tools_noreg/docs/DEPENDENCIES.md"
  lock tools_noreg alpha
  local out rc
  out=$(run_step tools_noreg)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'docs/DEPENDENCIES.md not found'
}

test_modules_check_ignores_tools_state() {
  fixture tools_gomod "$gomod" "$(entry example.com/a)"
  lock tools_gomod
  local out rc
  out=$(run_step tools_gomod)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'example.com/c: no entry'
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
run_case test_matching_tools_pass
run_case test_locked_tool_without_entry_fails
run_case test_entry_for_unlocked_tool_fails
run_case test_tool_entry_empty_field_fails
run_case test_tool_entry_absent_field_fails
run_case test_tool_entry_under_go_modules_does_not_count
run_case test_tools_without_registry_fail
run_case test_modules_check_ignores_tools_state
run_case test_indirect_only_module_needs_no_entry
run_case test_entry_for_indirect_module_fails
run_case test_single_line_indirect_is_ignored
run_case test_direct_module_still_needs_an_entry

exit $((failures > 0))
