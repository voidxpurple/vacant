#!/usr/bin/env bash
# inputs: .devsecops/steps/ specs/001-governance/spec.md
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
    'go-build go-format markdown openapi specs-structure secrets language astgrep ast-rules-catalog go-vet go-lint' ]]
}

test_pre_push_steps() {
  [[ $(joined pre-push) == \
    'self-tests go-test guard dependencies go-coverage sbom vulnerability' ]]
}

test_only_container_scan_is_registered_for_ci_alone() {
  local alone
  alone=$(comm -23 <(ids ci | sort) \
    <({ ids pre-commit; ids pre-push; } | sort -u))
  [[ $alone == container-scan ]]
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
    <({ ids pre-commit; mutated_runner_ids 's/"pre-push ci" sbom/"ci" sbom/' pre-push; } | sort -u) |
    grep -vxF container-scan)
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
    $r021 == *'A red test commit must compile'* &&
    $r021 == *'container-scan'* ]]
}

# changed_repo <name>: a repository with a copy of the runner whose only
# steps are two markers, one that reads src/ and one that reads docs/, and
# a ref origin/main at the first commit.
changed_repo() {
  local dir=$tmp/$1 name
  mkdir -p "$dir/.devsecops/steps" "$dir/src" "$dir/docs"
  cp "$root/.devsecops/engine.sh" "$root/.devsecops/logging.sh" \
    "$dir/.devsecops/"
  sed '/^register_step "pre-push ci" self-tests/,$d' \
    "$root/.devsecops/runner.sh" >"$dir/.devsecops/runner.sh"
  for name in reads-src reads-docs reads-nothing; do
    printf '#!/usr/bin/env bash\nexit 0\n' \
      >"$dir/.devsecops/steps/$name.sh"
  done
  printf '%s\n' \
    'register_step "pre-commit pre-push ci" reads-src "Reads src" "" \' \
    '  "$SCRIPT_DIR/steps/reads-src.sh" "src/"' \
    'register_step "pre-commit pre-push ci" reads-docs "Reads docs" "" \' \
    '  "$SCRIPT_DIR/steps/reads-docs.sh" "docs/"' \
    'register_step "pre-commit pre-push ci" reads-nothing "Reads nothing" "" \' \
    '  "$SCRIPT_DIR/steps/reads-nothing.sh"' \
    'engine_run' 'exit $?' >>"$dir/.devsecops/runner.sh"
  printf 'a\n' >"$dir/src/a.txt"
  printf 'a\n' >"$dir/docs/a.txt"
  gitq "$1" init -q
  gitq "$1" add -A
  gitq "$1" commit -q -m base
}

gitq() {
  local name=$1
  shift
  GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null git -C "$tmp/$name" \
    -c user.name=t -c user.email=t@example.test -c commit.gpgsign=false \
    -c init.defaultBranch=main "$@"
}

run_changed() {
  local name=$1
  shift
  (cd "$tmp/$name" && env "$@" RUNNER_COLOR=never \
    bash .devsecops/runner.sh "${MODE:?}" 2>&1)
}

test_pre_commit_uses_the_staged_files() {
  local out
  changed_repo staged
  printf 'b\n' >"$tmp/staged/docs/a.txt"
  printf 'b\n' >"$tmp/staged/src/a.txt"
  gitq staged add docs/a.txt
  out=$(MODE=pre-commit run_changed staged)
  [[ $out == *'[SKIP] Reads src: no input changed'* ]] || return 1
  [[ $out == *'[ OK ] Reads docs'* ]] || return 1
  [[ $out == *'[ OK ] Reads nothing'* ]] || return 1
}

test_pre_push_uses_the_files_since_the_merge_base() {
  local out
  changed_repo pushed
  gitq pushed update-ref refs/remotes/origin/main HEAD
  printf 'b\n' >"$tmp/pushed/src/a.txt"
  gitq pushed commit -q -am change
  out=$(MODE=pre-push run_changed pushed)
  [[ $out == *'[ OK ] Reads src'* ]] || return 1
  [[ $out == *'[SKIP] Reads docs: no input changed'* ]] || return 1
  [[ $out == *'[ OK ] Reads nothing'* ]] || return 1
}

test_pre_push_counts_an_uncommitted_file() {
  local out
  changed_repo dirty
  gitq dirty update-ref refs/remotes/origin/main HEAD
  printf 'b\n' >"$tmp/dirty/docs/a.txt"
  printf 'b\n' >"$tmp/dirty/src/new.txt"
  out=$(MODE=pre-push run_changed dirty)
  [[ $out == *'[ OK ] Reads src'* ]] || return 1
  [[ $out == *'[ OK ] Reads docs'* ]] || return 1
}

test_pre_push_without_origin_main_runs_everything() {
  local out
  changed_repo noorigin
  out=$(MODE=pre-push run_changed noorigin)
  [[ $out != *'no input changed'* ]] || return 1
  [[ $out == *'[ OK ] Reads src'* && $out == *'[ OK ] Reads docs'* ]]
}

test_ci_uses_the_files_since_pipeline_base() {
  local out base
  changed_repo pr
  base=$(gitq pr rev-parse HEAD)
  printf 'b\n' >"$tmp/pr/docs/a.txt"
  gitq pr commit -q -am change
  out=$(MODE=ci run_changed pr PIPELINE_BASE="$base")
  [[ $out == *'[ OK ] Reads docs'* ]] || return 1
  [[ $out == *'[SKIP] Reads src: no input changed'* ]] || return 1
}

test_ci_without_pipeline_base_runs_everything() {
  local out
  changed_repo push
  printf 'b\n' >"$tmp/push/docs/a.txt"
  gitq push commit -q -am change
  out=$(MODE=ci run_changed push PIPELINE_BASE=)
  [[ $out != *'no input changed'* ]] || return 1
  [[ $out == *'[ OK ] Reads src'* && $out == *'[ OK ] Reads docs'* ]]
}

test_ci_ignores_a_stale_changed_file_variable() {
  local out
  changed_repo stale
  printf 'x\n' >"$tmp/stale-list"
  out=$(MODE=ci run_changed stale PIPELINE_CHANGED_FILE="$tmp/stale-list")
  [[ $out != *'no input changed'* ]]
}

go_inputs_repo() {
  local name=$1 path=$2 dir=$tmp/$1
  mkdir -p "$dir"
  cp -R "$tmp/.devsecops" "$dir/"
  printf 'a\n' >"$dir/seed.txt"
  gitq "$name" init -q
  gitq "$name" add -A
  gitq "$name" commit -q -m base
  mkdir -p "$dir/$(dirname "$path")"
  printf 'b\n' >"$dir/$path"
  gitq "$name" add -A
  gitq "$name" commit -q -m change
}

go_steps_skipped() {
  local name=$1 path=$2 out
  go_inputs_repo "$name" "$path"
  out=$(MODE=ci run_changed "$name" PIPELINE_BASE="$(gitq "$name" rev-parse HEAD~1)")
  [[ $out == *'[SKIP] Go test: no input changed'* &&
    $out == *'[SKIP] Go coverage: no input changed'* ]]
}

go_steps_run() {
  local name=$1 path=$2 out
  go_inputs_repo "$name" "$path"
  out=$(MODE=ci run_changed "$name" PIPELINE_BASE="$(gitq "$name" rev-parse HEAD~1)")
  [[ $out == *'[ OK ] Go test'* && $out == *'[ OK ] Go coverage'* ]]
}

test_markdown_changes_skip_the_go_steps() {
  go_steps_skipped skip-docs docs/a.md &&
    go_steps_skipped skip-spec specs/001-governance/spec.md &&
    go_steps_skipped skip-readme README.md
}

test_go_inputs_run_the_go_steps() {
  go_steps_run run-aliases specs/003-job-model/contracts/aliases.yaml &&
    go_steps_run run-messages specs/004-publish-jobs/contracts/messages/en.yaml &&
    go_steps_run run-deps config/architecture/dependencies.yaml &&
    go_steps_run run-mod go.mod &&
    go_steps_run run-go internal/x/y.go
}

test_openapi_inputs_skip_and_run() {
  local out
  go_inputs_repo openapi-skip README.md
  out=$(MODE=ci run_changed openapi-skip PIPELINE_BASE="$(gitq openapi-skip rev-parse HEAD~1)")
  [[ $out == *'[SKIP] OpenAPI: no input changed'* ]] || return 1

  local path name
  for path in specs/002-foundations/contracts/openapi.yaml \
    .devsecops/tools.lock vacuum.conf.yaml; do
    name=openapi-${path##*/}
    go_inputs_repo "$name" "$path"
    out=$(MODE=ci run_changed "$name" PIPELINE_BASE="$(gitq "$name" rev-parse HEAD~1)")
    [[ $out == *'[ OK ] OpenAPI'* ]] || return 1
  done

  local dir=$tmp/openapi-script
  mkdir -p "$dir"
  cp -R "$tmp/.devsecops" "$dir/"
  printf 'a\n' >"$dir/seed.txt"
  gitq openapi-script init -q
  gitq openapi-script add -A
  gitq openapi-script commit -q -m base
  printf '#!/usr/bin/env bash\n# touched\nexit 0\n' \
    >"$dir/.devsecops/steps/openapi.sh"
  gitq openapi-script add -A
  gitq openapi-script commit -q -m change
  out=$(MODE=ci run_changed openapi-script PIPELINE_BASE="$(gitq openapi-script rev-parse HEAD~1)")
  [[ $out == *'[ OK ] OpenAPI'* ]]
}

test_container_scan_inputs_skip_and_run() {
  local out
  go_inputs_repo container-skip README.md
  out=$(MODE=ci run_changed container-skip PIPELINE_BASE="$(gitq container-skip rev-parse HEAD~1)")
  [[ $out == *'[SKIP] Container scan: no input changed'* ]] || return 1

  local path name
  for path in infra/Dockerfile .dockerignore go.mod go.sum \
    .devsecops/tools.lock; do
    name=container-${path##*/}
    go_inputs_repo "$name" "$path"
    out=$(MODE=ci run_changed "$name" PIPELINE_BASE="$(gitq "$name" rev-parse HEAD~1)")
    [[ $out == *'[ OK ] Container scan'* ]] || return 1
  done

  local dir=$tmp/container-script
  mkdir -p "$dir"
  cp -R "$tmp/.devsecops" "$dir/"
  printf 'a\n' >"$dir/seed.txt"
  gitq container-script init -q
  gitq container-script add -A
  gitq container-script commit -q -m base
  printf '#!/usr/bin/env bash\n# touched\nexit 0\n' \
    >"$dir/.devsecops/steps/container-scan.sh"
  gitq container-script add -A
  gitq container-script commit -q -m change
  out=$(MODE=ci run_changed container-script PIPELINE_BASE="$(gitq container-script rev-parse HEAD~1)")
  [[ $out == *'[ OK ] Container scan'* ]]
}

run_case test_markdown_changes_skip_the_go_steps
run_case test_go_inputs_run_the_go_steps
run_case test_openapi_inputs_skip_and_run
run_case test_container_scan_inputs_skip_and_run
run_case test_pre_commit_steps
run_case test_pre_push_steps
run_case test_no_step_in_both_local_modes
run_case test_only_container_scan_is_registered_for_ci_alone
run_case test_a_ci_only_step_is_detected
run_case test_a_step_in_both_local_modes_is_detected
run_case test_ci_registers_every_step
run_case test_every_mode_passes_with_stubs
run_case test_unregistered_dependency_is_a_graph_error
run_case test_go_test_does_not_depend_on_go_build
run_case test_spec_states_the_modes
run_case test_pre_commit_uses_the_staged_files
run_case test_pre_push_uses_the_files_since_the_merge_base
run_case test_pre_push_counts_an_uncommitted_file
run_case test_pre_push_without_origin_main_runs_everything
run_case test_ci_uses_the_files_since_pipeline_base
run_case test_ci_without_pipeline_base_runs_everything
run_case test_ci_ignores_a_stale_changed_file_variable

printf '%d/%d passed\n' "$((total - failures))" "$total"
exit $((failures > 0))
