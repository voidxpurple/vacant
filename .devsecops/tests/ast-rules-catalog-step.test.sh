#!/usr/bin/env bash
# inputs: .devsecops/steps/ast-rules-catalog.sh config/ast-grep/rules/ docs/AST-RULES.md
# Self-tests of the AST rules catalog step (R-028): every rule file needs an
# entry in docs/AST-RULES.md and every entry needs a rule file. Fixture
# trees only.
set -u
LC_ALL=C
export LC_ALL

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd) || exit 1
step=$root/.devsecops/steps/ast-rules-catalog.sh
tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-ast-catalog-test.XXXXXX") || exit 1
trap 'rm -rf "$tmp"' EXIT HUP INT TERM

failures=0
total=0
bt=$(printf '\140')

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

# fixture <name>: two rule files and a catalog that lists both.
fixture() {
  local dir=$tmp/$1
  mkdir -p "$dir/config/ast-grep/rules" "$dir/docs"
  : >"$dir/config/ast-grep/rules/no-a.yml"
  : >"$dir/config/ast-grep/rules/no-b.yml"
  cat >"$dir/docs/AST-RULES.md" <<'MD'
# AST rules

- `no-a`: Reason of the first rule, long enough to wrap onto the next
  line of the entry.
- `no-b`: Reason of the second rule.
MD
  printf '%s\n' "$dir"
}

run_step() {
  out=$(PROJECT_ROOT=$1 "$step" 2>&1)
  status=$?
}

case_complete_catalog_passes() {
  local dir
  dir=$(fixture complete)
  run_step "$dir"
  assert_status 0 "$status"
  assert_contains "$out" 'ast-rules-catalog: every rule has an entry'
}

case_rule_without_entry_fails() {
  local dir
  dir=$(fixture missing)
  : >"$dir/config/ast-grep/rules/no-c.yml"
  run_step "$dir"
  assert_status 1 "$status"
  assert_contains "$out" 'rule no-c has no entry in docs/AST-RULES.md'
}

case_entry_without_rule_fails() {
  local dir
  dir=$(fixture extra)
  printf -- '- %s: Reason of a rule that does not exist.\n' "$bt"no-d"$bt" \
    >>"$dir/docs/AST-RULES.md"
  run_step "$dir"
  assert_status 1 "$status"
  assert_contains "$out" 'entry no-d has no rule file'
}

case_missing_and_extra_both_reported() {
  local dir
  dir=$(fixture both)
  : >"$dir/config/ast-grep/rules/no-c.yml"
  printf -- '- %s: Reason.\n' "$bt"no-d"$bt" >>"$dir/docs/AST-RULES.md"
  run_step "$dir"
  assert_status 1 "$status"
  assert_contains "$out" 'rule no-c has no entry'
  assert_contains "$out" 'entry no-d has no rule file'
}

case_entry_without_reason_fails() {
  local dir
  dir=$(fixture noreason)
  sed -i "s/^- .no-b.:.*/- \`no-b\`:/" "$dir/docs/AST-RULES.md"
  run_step "$dir"
  assert_status 1 "$status"
  assert_contains "$out" 'entry no-b has no reason'
}

case_missing_catalog_fails() {
  local dir
  dir=$(fixture nocatalog)
  rm "$dir/docs/AST-RULES.md"
  run_step "$dir"
  assert_status 1 "$status"
  assert_contains "$out" 'docs/AST-RULES.md does not exist'
}

case_missing_project_root_fails() {
  out=$(env -u PROJECT_ROOT "$step" 2>&1)
  status=$?
  assert_status 1 "$status"
  assert_contains "$out" 'PROJECT_ROOT is not set'
}

# staged_repo <name>: a fixture that is a git repository with everything
# committed, so a case can stage a deletion.
staged_repo() {
  local dir
  dir=$(fixture "$1")
  (
    cd "$dir" || exit 1
    git init -q . || exit 1
    git config user.email test@example.com
    git config user.name test
    git config commit.gpgsign false
    git add . && git commit -q -m init
  ) || exit 1
  printf '%s\n' "$dir"
}

case_staged_rule_deletion_runs_the_step() {
  local dir
  dir=$(staged_repo deletion)
  (cd "$dir" && git rm -q config/ast-grep/rules/no-b.yml) || exit 1
  out=$(cd "$dir" && RUNNER_MODE=pre-commit PROJECT_ROOT=$dir "$step" 2>&1)
  status=$?
  assert_status 1 "$status"
  assert_contains "$out" 'entry no-b has no rule file'
}

case_unrelated_staged_file_skips_the_step() {
  local dir
  dir=$(staged_repo unrelated)
  printf 'x\n' >"$dir/other.txt"
  (cd "$dir" && git add other.txt) || exit 1
  out=$(cd "$dir" && RUNNER_MODE=pre-commit PROJECT_ROOT=$dir "$step" 2>&1)
  status=$?
  assert_status 10 "$status"
}

case_shipped_catalog_is_complete() {
  run_step "$root"
  assert_status 0 "$status"
}

for name in \
  case_complete_catalog_passes \
  case_rule_without_entry_fails \
  case_entry_without_rule_fails \
  case_missing_and_extra_both_reported \
  case_entry_without_reason_fails \
  case_missing_catalog_fails \
  case_missing_project_root_fails \
  case_staged_rule_deletion_runs_the_step \
  case_unrelated_staged_file_skips_the_step \
  case_shipped_catalog_is_complete; do
  run_case "$name"
done

printf '%d of %d cases passed\n' "$((total - failures))" "$total"
[ "$failures" -eq 0 ]
