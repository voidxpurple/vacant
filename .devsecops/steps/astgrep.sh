#!/usr/bin/env bash
# Pipeline step: ast-grep rules (R-028, ER-010). Every rule needs a test
# file with at least one passing and one failing example; a rule without a
# failing example fails the step. The rule tests run first, then the rules
# scan the working tree, hidden directories included but not .git (Go,
# shell and workflow sources, whatever language a rule declares), and each
# finding is printed with its file and line. Inline ignore comments fail the
# step (ER-005).
# ASTGREP_ROOT overrides PROJECT_ROOT so the self-tests can use fixtures.
set -u -o pipefail

root=${ASTGREP_ROOT:-${PROJECT_ROOT:-}}
if [[ -z $root ]]; then
  printf 'astgrep: PROJECT_ROOT is not set\n' >&2
  exit 1
fi

tool=${AST_GREP:-ast-grep}
command -v "$tool" >/dev/null 2>&1 || {
  printf 'astgrep: ast-grep is not installed\n' >&2
  exit 1
}
cd "$root" || exit 1
# shellcheck source=../lib/staged.sh
source "$(dirname "${BASH_SOURCE[0]}")/../lib/staged.sh"
staged_skip_unless 'Go, shell or ast-grep files' '\.go$' '\.sh$' \
  '^config/ast-grep/'

config=config/ast-grep/sgconfig.yml
rules_dir=config/ast-grep/rules
tests_dir=config/ast-grep/tests

[[ -f $config ]] || {
  printf 'astgrep: %s does not exist\n' "$config" >&2
  exit 1
}

problems=''
for rule in "$rules_dir"/*.yml; do
  [[ -e $rule ]] || continue
  id=$(basename "$rule" .yml)
  grep -qxF "id: $id" "$rule" ||
    problems+="rule $rule: id must be $id"$'\n'
  test_file=$tests_dir/$id-test.yml
  if [[ ! -f $test_file ]]; then
    problems+="rule $id has no test file ($test_file)"$'\n'
    continue
  fi
  grep -qxF "id: $id" "$test_file" ||
    problems+="test $test_file: id must be $id"$'\n'
  counts=$(awk '
    /^valid:/ { sec = "valid"; next }
    /^invalid:/ { sec = "invalid"; next }
    /^[^ ]/ { sec = "" }
    sec != "" && /^  - / { n[sec]++ }
    END { printf "%d %d\n", n["valid"], n["invalid"] }
  ' "$test_file")
  ((${counts% *} >= 1)) ||
    problems+="rule $id has no passing (valid) example"$'\n'
  ((${counts#* } >= 1)) ||
    problems+="rule $id has no failing (invalid) example"$'\n'
done
for test_file in "$tests_dir"/*-test.yml; do
  [[ -e $test_file ]] || continue
  id=$(basename "$test_file" -test.yml)
  [[ -f $rules_dir/$id.yml ]] ||
    problems+="test $test_file has no rule ($rules_dir/$id.yml)"$'\n'
done
if [[ -n $problems ]]; then
  printf '%s' "$problems" >&2
  printf 'astgrep: every rule needs a passing and a failing example\n' >&2
  exit 1
fi

# The bracket keeps this pattern from matching its own line.
hits=$(grep -rInE --include='*.go' --include='*.sh' \
  --exclude-dir=.git --exclude-dir=node_modules \
  'ast-grep-[i]gnore' . || true)
if [[ -n $hits ]]; then
  printf '%s\n' "$hits" >&2
  printf 'astgrep: inline ignore comments are not allowed\n' >&2
  exit 1
fi

"$tool" test --config "$config" --skip-snapshot-tests || exit 1
# Hidden directories (.devsecops, .github) hold shell and workflows that the
# rules must see; only .git is left out.
"$tool" scan --config "$config" --no-ignore hidden --globs '!.git' . ||
  exit 1
printf 'astgrep: rule tests and scan passed\n'
