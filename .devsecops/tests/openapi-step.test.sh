#!/usr/bin/env bash
# inputs: .devsecops/steps/openapi.sh .devsecops/tools.lock
# Self-tests of the OpenAPI lint step (R-021, R-017, ER-005). Fixture
# repositories only: valid and invalid contracts, warning-as-error,
# rule-disabling comments, relaxed configs, staged pre-commit behavior and
# missing contract skip.
set -u
LC_ALL=C
export LC_ALL

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd) || exit 1
step=$root/.devsecops/steps/openapi.sh
runner=$root/.devsecops/runner.sh
tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-openapi.XXXXXX") || exit 1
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

run_case() {
  local name=$1
  total=$((total + 1))
  if (
    set -u
    "$name"
  ); then
    printf 'ok   %s\n' "$name"
  else
    printf 'FAIL %s\n' "$name"
    failures=$((failures + 1))
  fi
}

contract_rel=specs/002-foundations/contracts/openapi.yaml

valid_contract() {
  cat <<'YAML'
openapi: 3.1.0
info:
  title: Vacant Health API
  version: 0.1.0
  description: Health endpoint for Vacant.
  contact:
    name: Vacant Maintainers
    url: https://github.com/voidxpurple/vacant
    email: maintainers@example.test
  license:
    name: Apache-2.0
    url: https://www.apache.org/licenses/LICENSE-2.0
servers:
  - url: http://localhost:8080
    description: Local server
tags:
  - name: health
    description: Service health
paths:
  /health:
    get:
      operationId: getHealth
      summary: Health check
      description: Reports liveness and readiness.
      tags:
        - health
      responses:
        "200":
          description: Service is ready.
YAML
}

warning_contract() {
  cat <<'YAML'
openapi: 3.1.0
info:
  title: Vacant Health API
  version: 0.1.0
  description: Health endpoint for Vacant.
  contact:
    name: Vacant Maintainers
    url: https://github.com/voidxpurple/vacant
    email: maintainers@example.test
  license:
    name: Apache-2.0
    url: https://www.apache.org/licenses/LICENSE-2.0
tags:
  - name: health
    description: Service health
paths:
  /health:
    get:
      operationId: getHealth
      summary: Health check
      description: Reports liveness and readiness.
      tags:
        - health
      responses:
        "200":
          description: Service is ready.
YAML
}

invalid_contract() {
  cat <<'YAML'
openapi: 3.1.0
info:
  title: Broken API
  version: "0.1.0"
paths:
  /health:
    get:
      responses:
        "200":
          description: ok
YAML
}

# repo <name>: an initialised git repository with one committed README.
repo() {
  local dir=$tmp/$1
  mkdir -p "$dir"
  git -C "$dir" init -q -b main
  printf 'clean\n' >"$dir/README.md"
  git -C "$dir" add README.md
  git -C "$dir" -c core.hooksPath=/dev/null -c commit.gpgsign=false \
    commit -q -m init
}

# put <name> <path> <content>: writes a file and stages it.
put() {
  local dir=$tmp/$1
  mkdir -p "$dir/$(dirname "$2")"
  printf '%s\n' "$3" >"$dir/$2"
  git -C "$dir" add "$2"
}

run_step() {
  local name=$1 mode=${2:-ci}
  (
    cd "$tmp/$name" &&
      OPENAPI_ROOT=$tmp/$name PROJECT_ROOT=$tmp/$name RUNNER_MODE=$mode \
        bash "$step" 2>&1
  )
}

test_valid_contract_passes() {
  repo valid
  put valid "$contract_rel" "$(valid_contract)"
  local out rc
  out=$(run_step valid ci)
  rc=$?
  assert_status 0 "$rc"
}

test_invalid_contract_fails() {
  repo invalid
  put invalid "$contract_rel" "$(invalid_contract)"
  local out rc
  out=$(run_step invalid ci)
  rc=$?
  assert_status 1 "$rc"
}

test_warning_in_contract_fails() {
  repo warn
  put warn "$contract_rel" "$(warning_contract)"
  local out rc
  out=$(run_step warn ci)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'oas3-api-servers'
}

test_disabling_comment_fails() {
  local c
  repo disabled
  c=$(printf '%s\n# %s-%s oas3-api-servers' "$(valid_contract)" vacuum disable)
  put disabled "$contract_rel" "$c"
  local out rc
  out=$(run_step disabled ci)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'suppression'
}

test_spectral_disabling_comment_fails() {
  local c
  repo spectralcomment
  c=$(printf '%s\n# %s-%s info-description' "$(valid_contract)" spectral ignore)
  put spectralcomment "$contract_rel" "$c"
  local out rc
  out=$(run_step spectralcomment ci)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'suppression'
}

test_x_lint_ignore_fails() {
  local c
  repo xlint
  c=$(valid_contract | sed '/operationId: getHealth/a\      x-lint-ignore: operation-description')
  put xlint "$contract_rel" "$c"
  local out rc
  out=$(run_step xlint ci)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'suppression'
}

test_only_contract_is_scanned_for_disabling_comments() {
  local other
  repo onlycontract
  put onlycontract "$contract_rel" "$(printf '# Health endpoint contract\n# Ignore unknown headers\n%s' "$(valid_contract)")"
  other=$(printf 'key: value\n# %s-%s oas3-api-servers' vacuum disable)
  put onlycontract specs/003-job-model/contracts/aliases.yaml "$other"
  local out rc
  out=$(run_step onlycontract ci)
  rc=$?
  assert_status 0 "$rc"
}

test_relaxed_config_file_fails() {
  repo relaxed
  put relaxed "$contract_rel" "$(valid_contract)"
  put relaxed vacuum.conf.yaml 'fail-severity: none'
  local out rc
  out=$(run_step relaxed ci)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'relaxed config file found: vacuum.conf.yaml'
}

test_relaxed_spectral_config_file_fails() {
  repo spectralcfg
  put spectralcfg "$contract_rel" "$(valid_contract)"
  put spectralcfg specs/002-foundations/contracts/.spectral.yaml 'rules: {}'
  local out rc
  out=$(run_step spectralcfg ci)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'relaxed config file found'
}

test_untracked_relaxed_config_ignored_in_pre_commit() {
  repo untrackedcfg
  put untrackedcfg "$contract_rel" "$(valid_contract)"
  printf 'fail-severity: none\n' >"$tmp/untrackedcfg/vacuum.conf.yaml"
  local out rc
  out=$(run_step untrackedcfg pre-commit)
  rc=$?
  assert_status 0 "$rc"
}

test_untracked_relaxed_config_fails_in_pre_push() {
  repo untrackedpush
  put untrackedpush "$contract_rel" "$(valid_contract)"
  printf 'fail-severity: none\n' >"$tmp/untrackedpush/vacuum.conf.yaml"
  local out rc
  out=$(run_step untrackedpush pre-push)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'relaxed config file found: vacuum.conf.yaml'
}

test_missing_contract_skips() {
  repo missing
  local out rc
  out=$(run_step missing ci)
  rc=$?
  assert_status 10 "$rc"
  assert_contains "$out" 'no OpenAPI contract'
}

test_pre_commit_skips_when_contract_not_staged() {
  repo notstaged
  put notstaged "$contract_rel" "$(invalid_contract)"
  git -C "$tmp/notstaged" -c core.hooksPath=/dev/null -c commit.gpgsign=false \
    commit -q -m contract
  printf 'note\n' >"$tmp/notstaged/README.md"
  git -C "$tmp/notstaged" add README.md
  local out rc
  out=$(run_step notstaged pre-commit)
  rc=$?
  assert_status 10 "$rc"
  assert_contains "$out" 'no staged OpenAPI'
}

test_pre_commit_judges_staged_content() {
  repo staged
  put staged "$contract_rel" "$(invalid_contract)"
  printf '%s\n' "$(valid_contract)" >"$tmp/staged/$contract_rel"
  local out rc
  out=$(run_step staged pre-commit)
  rc=$?
  assert_status 1 "$rc"

  repo stagedok
  put stagedok "$contract_rel" "$(valid_contract)"
  printf '%s\n' "$(invalid_contract)" >"$tmp/stagedok/$contract_rel"
  out=$(run_step stagedok pre-commit)
  rc=$?
  assert_status 0 "$rc"
}

test_ambient_xdg_config_cannot_relax_lint() {
  repo xdg
  put xdg "$contract_rel" "$(invalid_contract)"
  mkdir -p "$tmp/xdg-home"
  printf 'rules: {}\n' >"$tmp/xdg-home/empty-rules.yaml"
  printf 'ruleset: %s/xdg-home/empty-rules.yaml\nfail-severity: none\n' \
    "$tmp" >"$tmp/xdg-home/vacuum.conf.yaml"
  local out rc
  out=$(XDG_CONFIG_HOME=$tmp/xdg-home run_step xdg ci)
  rc=$?
  assert_status 1 "$rc"
}

test_missing_project_root_fails() {
  local out rc
  out=$(env -u PROJECT_ROOT -u OPENAPI_ROOT bash "$step" 2>&1)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'PROJECT_ROOT is not set'
}

test_missing_tool_fails() {
  repo notool
  put notool "$contract_rel" "$(valid_contract)"
  local out rc
  out=$(VACUUM=/nonexistent/vacuum run_step notool ci)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'vacuum is not installed'
}

test_runner_registers_step_and_inputs() {
  grep -qE '^register_step "pre-commit ci" openapi "OpenAPI" "" \\$' "$runner" &&
    grep -A2 -E '^register_step "pre-commit ci" openapi ' "$runner" |
    grep -qF 'specs/002-foundations/contracts/openapi.yaml' &&
    grep -A2 -E '^register_step "pre-commit ci" openapi ' "$runner" |
    grep -qF '.devsecops/steps/openapi.sh' &&
    grep -A2 -E '^register_step "pre-commit ci" openapi ' "$runner" |
    grep -qF '.devsecops/tools.lock'
}

for t in \
  test_valid_contract_passes \
  test_invalid_contract_fails \
  test_warning_in_contract_fails \
  test_disabling_comment_fails \
  test_spectral_disabling_comment_fails \
  test_x_lint_ignore_fails \
  test_only_contract_is_scanned_for_disabling_comments \
  test_relaxed_config_file_fails \
  test_relaxed_spectral_config_file_fails \
  test_untracked_relaxed_config_ignored_in_pre_commit \
  test_untracked_relaxed_config_fails_in_pre_push \
  test_missing_contract_skips \
  test_pre_commit_skips_when_contract_not_staged \
  test_pre_commit_judges_staged_content \
  test_ambient_xdg_config_cannot_relax_lint \
  test_missing_project_root_fails \
  test_missing_tool_fails \
  test_runner_registers_step_and_inputs; do
  run_case "$t"
done

printf '\n%d test(s), %d failure(s)\n' "$total" "$failures"
[ "$failures" -eq 0 ]
