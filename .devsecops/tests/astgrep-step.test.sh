#!/usr/bin/env bash
# inputs: .devsecops/steps/astgrep.sh config/ast-grep/ .devsecops/tools.lock
# Self-tests of the ast-grep step (R-028): the rule-test harness and the
# scan of Go and shell sources. Fixture trees only.
set -u
LC_ALL=C
export LC_ALL

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd) || exit 1
step=$root/.devsecops/steps/astgrep.sh
tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-astgrep-test.XXXXXX") || exit 1
trap 'rm -rf "$tmp"' EXIT HUP INT TERM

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

# fixture <name>: a tree with the config, the shipped Go rule and a shell
# rule, each with a valid and an invalid example.
fixture() {
  local dir=$tmp/$1
  mkdir -p "$dir/config/ast-grep/rules" "$dir/config/ast-grep/tests" \
    "$dir/internal/x" "$dir/scripts"
  cp "$root/config/ast-grep/sgconfig.yml" "$dir/config/ast-grep/"
  cp "$root/config/ast-grep/rules/no-panic-in-internal.yml" \
    "$dir/config/ast-grep/rules/"
  cp "$root/config/ast-grep/tests/no-panic-in-internal-test.yml" \
    "$dir/config/ast-grep/tests/"
  cat >"$dir/config/ast-grep/rules/no-eval.yml" <<'YML'
id: no-eval
language: bash
severity: error
message: 'No eval.'
rule:
  pattern: eval $$$ARGS
YML
  cat >"$dir/config/ast-grep/tests/no-eval-test.yml" <<'YML'
id: no-eval
valid:
  - |
    echo hi
invalid:
  - |
    eval "$cmd"
YML
  printf 'package x\n\nfunc Run() error { return nil }\n' \
    >"$dir/internal/x/x.go"
  printf '#!/usr/bin/env bash\necho hi\n' >"$dir/scripts/ok.sh"
}

run_step() {
  ASTGREP_ROOT=$tmp/$1 bash "$step" 2>&1
}

test_clean_tree_passes() {
  fixture clean
  local out rc
  out=$(run_step clean)
  rc=$?
  assert_status 0 "$rc"
  assert_contains "$out" 'passed'
}

test_rule_without_failing_example_fails() {
  fixture noinvalid
  cat >"$tmp/noinvalid/config/ast-grep/tests/no-eval-test.yml" <<'YML'
id: no-eval
valid:
  - |
    echo hi
invalid: []
YML
  local out rc
  out=$(run_step noinvalid)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'rule no-eval has no failing (invalid) example'
}

test_rule_without_test_file_fails() {
  fixture notest
  rm "$tmp/notest/config/ast-grep/tests/no-eval-test.yml"
  local out rc
  out=$(run_step notest)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'rule no-eval has no test file'
}

test_go_violation_shows_file_and_line() {
  fixture gobad
  printf 'package x\n\nfunc Run() {\n\tpanic("boom")\n}\n' \
    >"$tmp/gobad/internal/x/x.go"
  local out rc
  out=$(run_step gobad)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'internal/x/x.go:4'
  assert_contains "$out" 'no-panic-in-internal'
}

test_shell_violation_shows_file_and_line() {
  fixture shbad
  printf '#!/usr/bin/env bash\necho hi\neval "$1"\n' \
    >"$tmp/shbad/scripts/bad.sh"
  local out rc
  out=$(run_step shbad)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'scripts/bad.sh:3'
  assert_contains "$out" 'no-eval'
}

test_hidden_workflow_violation_fails() {
  fixture hidden
  cp "$root/config/ast-grep/rules/workflow-action-pinned-by-sha.yml" \
    "$tmp/hidden/config/ast-grep/rules/"
  cp "$root/config/ast-grep/tests/workflow-action-pinned-by-sha-test.yml" \
    "$tmp/hidden/config/ast-grep/tests/"
  mkdir -p "$tmp/hidden/.github/workflows"
  printf 'on: push\njobs:\n  a:\n    steps:\n      - uses: actions/checkout@v4\n' \
    >"$tmp/hidden/.github/workflows/ci.yml"
  local out rc
  out=$(run_step hidden)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" '.github/workflows/ci.yml:5'
  assert_contains "$out" 'workflow-action-pinned-by-sha'
}

test_inline_ignore_fails() {
  fixture ignore
  printf 'package x\n\n// ast-grep-%s\nfunc Run() {}\n' 'ignore' \
    >"$tmp/ignore/internal/x/x.go"
  local out rc
  out=$(run_step ignore)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'inline ignore comments are not allowed'
}

test_shipped_rules_pass_on_repository() {
  local out rc
  out=$(ASTGREP_ROOT=$root bash "$step" 2>&1)
  rc=$?
  assert_status 0 "$rc"
}

for t in test_clean_tree_passes test_rule_without_failing_example_fails \
  test_rule_without_test_file_fails test_go_violation_shows_file_and_line \
  test_shell_violation_shows_file_and_line \
  test_hidden_workflow_violation_fails test_inline_ignore_fails \
  test_shipped_rules_pass_on_repository; do
  run_case "$t"
done

printf '\n%d test(s), %d failure(s)\n' "$total" "$failures"
[ "$failures" -eq 0 ]
