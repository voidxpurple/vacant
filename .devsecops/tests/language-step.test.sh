#!/usr/bin/env bash
# inputs: .devsecops/steps/language.sh .devsecops/runner.sh
# Self-tests of the language scan step (R-021, ER-002, R-018). Fixture
# repositories only. Accented text is assembled from octal escapes, so this
# file stays English and ASCII.
set -u
LC_ALL=C
export LC_ALL

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd) || exit 1
step=$root/.devsecops/steps/language.sh
tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-language-test.XXXXXX") || exit 1
trap 'rm -rf "$tmp"' EXIT HUP INT TERM
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.test
export GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@example.test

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

assert_lacks() {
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

e_acute=$(printf '\303\251')
c_cedilla=$(printf '\303\247')
o_slash=$(printf '\303\270')
d_stroke=$(printf '\304\221')
last_letter=$(printf '\311\217')
past_range=$(printf '\311\220')
times=$(printf '\303\227')
divide=$(printf '\303\267')
middle_dot=$(printf '\302\267')
em_dash=$(printf '\342\200\224')

# repo <name>: an initialised repository with one clean commit.
repo() {
  local dir=$tmp/$1
  mkdir -p "$dir"
  git -C "$dir" init -q -b main
  printf 'clean\n' >"$dir/README.txt"
  git -C "$dir" add README.txt
  git -C "$dir" commit -q -m init
}

# put <name> <path> <content>: writes a file and stages it.
put() {
  local dir=$tmp/$1
  mkdir -p "$dir/$(dirname "$2")"
  printf '%s\n' "$3" >"$dir/$2"
  git -C "$dir" add "$2"
}

run_step() {
  local name=$1 mode=$2
  (cd "$tmp/$name" && PROJECT_ROOT=$tmp/$name RUNNER_MODE=$mode \
    bash "$step" 2>&1)
}

test_flags_a_file_outside_the_bundles() {
  repo flag
  put flag docs/note.md "caf$e_acute"
  local out rc
  out=$(run_step flag ci)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'docs/note.md'
}

test_names_every_offending_file() {
  repo many
  put many docs/a.md "caf$e_acute"
  put many docs/b.md "fa$c_cedilla"
  local out rc
  out=$(run_step many ci)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'docs/a.md'
  assert_contains "$out" 'docs/b.md'
}

test_every_range_of_letters_is_flagged() {
  local letter n=0 out rc
  repo ranges
  for letter in "$e_acute" "$o_slash" "$d_stroke" "$last_letter"; do
    n=$((n + 1))
    put ranges "docs/r$n.md" "x $letter y"
  done
  out=$(run_step ranges ci)
  rc=$?
  assert_status 1 "$rc"
  for n in 1 2 3 4; do
    assert_contains "$out" "docs/r$n.md"
  done
}

test_the_bundles_are_excluded() {
  repo bundles
  put bundles specs/004-publish-jobs/contracts/messages/pt-BR.yaml "a: $c_cedilla"
  put bundles specs/004-publish-jobs/contracts/messages/sub/x.yaml "a: $c_cedilla"
  put bundles internal/adapters/locale/messages/pt-BR.yaml "a: $c_cedilla"
  local out rc
  out=$(run_step bundles ci)
  rc=$?
  assert_status 0 "$rc"
}

test_lookalike_places_are_flagged() {
  repo lookalike
  put lookalike specs/004-publish-jobs/contracts/messages-other/note.txt "$c_cedilla"
  put lookalike internal/adapters/locale/messages/other.yaml "a: $c_cedilla"
  put lookalike internal/adapters/locale/other/pt-BR.yaml "a: $c_cedilla"
  put lookalike internal/adapters/locale/messages/sub/pt-BR.yaml "a: $c_cedilla"
  local out rc
  out=$(run_step lookalike ci)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'specs/004-publish-jobs/contracts/messages-other/note.txt'
  assert_contains "$out" 'internal/adapters/locale/messages/other.yaml'
  assert_contains "$out" 'internal/adapters/locale/other/pt-BR.yaml'
  assert_contains "$out" 'internal/adapters/locale/messages/sub/pt-BR.yaml'
}

test_symbols_that_are_not_letters_pass() {
  repo symbols
  put symbols docs/symbols.md "a $middle_dot b $em_dash c $times d $divide e"
  local out rc
  out=$(run_step symbols ci)
  rc=$?
  assert_status 0 "$rc"
}

test_a_character_past_the_range_passes() {
  repo past
  put past docs/a.md "x $past_range y"
  local out rc
  out=$(run_step past ci)
  rc=$?
  assert_status 0 "$rc"
}

test_a_file_that_is_not_utf8_is_ignored() {
  repo binary
  local dir=$tmp/binary
  mkdir -p "$dir/internal/testdata"
  printf '\377\376\303\251\n' >"$dir/internal/testdata/binary.bin"
  git -C "$dir" add internal/testdata/binary.bin
  local out rc
  out=$(run_step binary ci)
  rc=$?
  assert_status 0 "$rc"
}

test_a_clean_tree_passes() {
  repo clean
  put clean docs/a.md 'plain text'
  local out rc
  out=$(run_step clean ci)
  rc=$?
  assert_status 0 "$rc"
}

test_pre_commit_judges_the_staged_content() {
  repo staged
  put staged docs/a.md "caf$e_acute"
  printf 'plain\n' >"$tmp/staged/docs/a.md"
  local out rc
  out=$(run_step staged pre-commit)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'docs/a.md'
}

test_pre_commit_ignores_an_unstaged_edit() {
  repo unstaged
  put unstaged docs/a.md 'plain'
  printf 'caf%s\n' "$e_acute" >"$tmp/unstaged/docs/a.md"
  local out rc
  out=$(run_step unstaged pre-commit)
  rc=$?
  assert_status 0 "$rc"
}

test_pre_commit_ignores_an_untracked_file() {
  repo untracked
  printf 'caf%s\n' "$e_acute" >"$tmp/untracked/new.md"
  local out rc
  out=$(run_step untracked pre-commit)
  rc=$?
  assert_status 0 "$rc"
}

test_pre_commit_runs_when_nothing_is_staged() {
  repo nothing
  put nothing docs/a.md "caf$e_acute"
  git -C "$tmp/nothing" commit -q -m accent
  local out rc
  out=$(run_step nothing pre-commit)
  rc=$?
  assert_status 1 "$rc"
}

test_a_path_with_spaces_is_named() {
  repo spaced
  put spaced 'docs/my note.md' "caf$e_acute"
  local out rc
  out=$(run_step spaced ci)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'docs/my note.md'
}

test_missing_project_root_fails() {
  local out rc
  out=$(env -u PROJECT_ROOT bash "$step" 2>&1)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'PROJECT_ROOT is not set'
}

test_runner_registers_the_step_without_inputs() {
  grep -qE '^register_step "pre-commit ci" language "Language" "" \\$' \
    "$root/.devsecops/runner.sh" &&
    grep -A1 -E '^register_step "pre-commit ci" language ' \
      "$root/.devsecops/runner.sh" | tail -n 1 |
    grep -qE '^  "\$SCRIPT_DIR/steps/language\.sh"$'
}

run_case test_flags_a_file_outside_the_bundles
run_case test_names_every_offending_file
run_case test_every_range_of_letters_is_flagged
run_case test_the_bundles_are_excluded
run_case test_lookalike_places_are_flagged
run_case test_symbols_that_are_not_letters_pass
run_case test_a_character_past_the_range_passes
run_case test_a_file_that_is_not_utf8_is_ignored
run_case test_a_clean_tree_passes
run_case test_pre_commit_judges_the_staged_content
run_case test_pre_commit_ignores_an_unstaged_edit
run_case test_pre_commit_ignores_an_untracked_file
run_case test_pre_commit_runs_when_nothing_is_staged
run_case test_a_path_with_spaces_is_named
run_case test_missing_project_root_fails
run_case test_runner_registers_the_step_without_inputs

printf '%d test(s), %d failure(s)\n' "$total" "$failures"
exit $((failures > 0))
