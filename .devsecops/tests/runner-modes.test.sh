#!/usr/bin/env bash
# Self-tests of the steps each runner mode registers (R-021). The real runner
# is copied next to stub steps, so the graph is checked without running Go.
set -u
LC_ALL=C
export LC_ALL

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd) || exit 1
tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-modes.XXXXXX") || exit 1
trap 'rm -rf "$tmp"' EXIT HUP INT TERM

failures=0
total=0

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

# Copy of the runner whose steps are stubs that pass.
mkdir -p "$tmp/.devsecops/steps"
cp "$root/.devsecops/runner.sh" "$root/.devsecops/engine.sh" \
  "$root/.devsecops/logging.sh" "$tmp/.devsecops/"
for step in "$root"/.devsecops/steps/*.sh; do
  printf '#!/usr/bin/env bash\nexit 0\n' >"$tmp/.devsecops/steps/$(basename "$step")"
done

# ids <mode>: the ids the runner registered, in order, one per line.
ids() {
  RUNNER_COLOR=never bash "$tmp/.devsecops/runner.sh" "$1" |
    awk '/^==== summary/ { on = 1; next } on && $2 == "OK" { print $1 }'
}

joined() {
  ids "$1" | paste -sd ' ' -
}

test_pre_commit_steps() {
  [[ $(joined pre-commit) == \
    'go-format markdown specs-structure secrets astgrep ast-rules-catalog go-build go-vet go-lint' ]]
}

test_pre_push_steps() {
  [[ $(joined pre-push) == \
    'self-tests guard dependencies go-test go-coverage sbom vulnerability' ]]
}

test_no_step_is_registered_for_ci_alone() {
  local alone
  alone=$(comm -23 <(ids ci | sort) \
    <({ ids pre-commit; ids pre-push; } | sort -u))
  [[ -z $alone ]]
}

mutated_runner_ids() {
  local sed_script=$1 mode=$2 copy
  copy=$(mktemp -d "$tmp/mutated.XXXXXX") || return 1
  mkdir -p "$copy/.devsecops"
  cp -r "$tmp/.devsecops/steps" "$tmp/.devsecops/engine.sh" \
    "$tmp/.devsecops/logging.sh" "$copy/.devsecops/"
  sed "$sed_script" "$root/.devsecops/runner.sh" >"$copy/.devsecops/runner.sh"
  RUNNER_COLOR=never bash "$copy/.devsecops/runner.sh" "$mode" |
    awk '/^==== summary/ { on = 1; next } on && $2 == "OK" { print $1 }'
}

test_a_ci_only_step_is_detected() {
  local alone
  alone=$(comm -23 \
    <(mutated_runner_ids 's/"pre-push ci" sbom/"ci" sbom/' ci | sort) \
    <({ ids pre-commit; mutated_runner_ids 's/"pre-push ci" sbom/"ci" sbom/' pre-push; } | sort -u))
  [[ $alone == sbom ]]
}

test_a_step_in_both_local_modes_is_detected() {
  local both
  both=$(comm -12 \
    <(mutated_runner_ids 's/"pre-push ci" sbom/"pre-commit pre-push ci" sbom/' pre-commit | sort) \
    <(mutated_runner_ids 's/"pre-push ci" sbom/"pre-commit pre-push ci" sbom/' pre-push | sort))
  [[ $both == sbom ]]
}

test_no_step_in_both_local_modes() {
  local both
  both=$(comm -12 <(ids pre-commit | sort) <(ids pre-push | sort))
  [[ -z $both ]]
}

test_ci_registers_every_step() {
  local file expected actual
  expected=$(for file in "$root"/.devsecops/steps/*.sh; do
    basename "$file" .sh
  done | sort)
  actual=$(ids ci | sort)
  [[ $expected == "$actual" ]]
}

test_every_mode_passes_with_stubs() {
  local mode
  for mode in pre-commit pre-push ci; do
    RUNNER_COLOR=never bash "$tmp/.devsecops/runner.sh" "$mode" >/dev/null ||
      return 1
  done
}

test_unregistered_dependency_is_a_graph_error() {
  # A step that depends on a step the mode did not register is rejected by
  # the engine with exit 2, not skipped.
  local out rc
  out=$(RUNNER_COLOR=never PROJECT_ROOT=$root bash -c '
    source "$1/.devsecops/logging.sh"
    source "$1/.devsecops/engine.sh"
    engine_add_step go-test "Go test" "go-build" "$1/.devsecops/steps/go-test.sh"
  ' _ "$root" 2>&1)
  rc=$?
  [[ $rc -eq 2 && $out == *"dependency 'go-build' is unknown"* ]]
}

test_go_test_does_not_depend_on_go_build() {
  grep -qE '^register_step "pre-push ci" go-test "Go test" "" ' \
    "$root/.devsecops/runner.sh"
}

test_spec_states_the_modes() {
  local r021
  r021=$(awk '/^### R-021/ { on = 1; next } /^### R-022/ { on = 0 } on' \
    "$root/specs/001-governance/spec.md" | tr '\n' ' ' | tr -s ' ')
  [[ $r021 == *'build, vet and lint'* &&
    $r021 == *'A red test commit must compile'* ]]
}

run_case test_pre_commit_steps
run_case test_pre_push_steps
run_case test_no_step_in_both_local_modes
run_case test_no_step_is_registered_for_ci_alone
run_case test_a_ci_only_step_is_detected
run_case test_a_step_in_both_local_modes_is_detected
run_case test_ci_registers_every_step
run_case test_every_mode_passes_with_stubs
run_case test_unregistered_dependency_is_a_graph_error
run_case test_go_test_does_not_depend_on_go_build
run_case test_spec_states_the_modes

printf '%d/%d passed\n' "$((total - failures))" "$total"
exit $((failures > 0))
