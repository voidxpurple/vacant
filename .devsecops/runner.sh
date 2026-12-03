#!/usr/bin/env bash
# Pipeline entry point: .devsecops/runner.sh <pre-commit|pre-push|ci>
#
# The graph is composed by the tasks that add steps. This file owns the
# mode contract: there are exactly three modes and no `verify`.
set -u -o pipefail

MODE=${1:-}
case $MODE in
  pre-commit | pre-push | ci) ;;
  *)
    if [[ -n $MODE ]]; then
      printf "runner: unknown mode '%s'\n" "$MODE" >&2
    fi
    printf 'usage: %s <pre-commit|pre-push|ci>\n' "$0" >&2
    exit 2
    ;;
esac

SCRIPT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
PROJECT_ROOT=$(cd "$SCRIPT_DIR/.." && pwd)
export PROJECT_ROOT
export RUNNER_MODE=$MODE

# shellcheck source=logging.sh
source "$SCRIPT_DIR/logging.sh"
# shellcheck source=engine.sh
source "$SCRIPT_DIR/engine.sh"

# register_step <modes> <id> <label> <deps> <script>: adds the step only in
# the listed modes. ci runs every step, because local hooks can be skipped
# or missing. The concrete steps are added by later issues.
register_step() {
  local modes=$1
  shift
  case " $modes " in
    *" $MODE "*) engine_add_step "$@" ;;
  esac
}

register_step "pre-push ci" self-tests "Self-tests" "" \
  "$SCRIPT_DIR/steps/self-tests.sh"

register_step "pre-commit pre-push ci" markdown "Markdown" "" \
  "$SCRIPT_DIR/steps/markdown.sh"

register_step "pre-push ci" go-build "Go build" "" \
  "$SCRIPT_DIR/steps/go-build.sh"

register_step "pre-commit pre-push ci" go-format "Go format" "" \
  "$SCRIPT_DIR/steps/go-format.sh"

register_step "pre-push ci" go-vet "Go vet" "go-build" \
  "$SCRIPT_DIR/steps/go-vet.sh"

register_step "pre-push ci" go-test "Go test" "go-build" \
  "$SCRIPT_DIR/steps/go-test.sh"

register_step "pre-push ci" go-coverage "Go coverage" "go-test" \
  "$SCRIPT_DIR/steps/go-coverage.sh"

register_step "pre-push ci" go-lint "Go lint" "go-build" \
  "$SCRIPT_DIR/steps/go-lint.sh"

register_step "pre-commit pre-push ci" secrets "Secrets" "" \
  "$SCRIPT_DIR/steps/secrets.sh"

register_step "pre-commit pre-push ci" astgrep "ast-grep" "" \
  "$SCRIPT_DIR/steps/astgrep.sh"

engine_run
exit $?
