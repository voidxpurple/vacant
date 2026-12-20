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

# changed_paths: prints the changed paths of the mode, one per line, and
# fails when they are unknown, so that every step runs.
#   pre-commit  the staged files
#   pre-push    the files changed since the merge base with origin/main,
#               the working tree included
#   ci          the files between PIPELINE_BASE and HEAD; unknown when
#               PIPELINE_BASE is empty or unset
changed_paths() {
  local base
  case $MODE in
    pre-commit)
      git -C "$PROJECT_ROOT" -c core.quotePath=false diff --cached \
        --name-only --no-renames
      ;;
    pre-push)
      git -C "$PROJECT_ROOT" rev-parse --verify --quiet origin/main \
        >/dev/null || return 1
      base=$(git -C "$PROJECT_ROOT" merge-base origin/main HEAD) || return 1
      git -C "$PROJECT_ROOT" -c core.quotePath=false diff --name-only \
        --no-renames "$base" || return 1
      git -C "$PROJECT_ROOT" -c core.quotePath=false ls-files --others \
        --exclude-standard
      ;;
    ci)
      [[ -n ${PIPELINE_BASE:-} ]] || return 1
      git -C "$PROJECT_ROOT" -c core.quotePath=false diff --name-only \
        --no-renames "$PIPELINE_BASE" HEAD
      ;;
  esac
}

unset PIPELINE_CHANGED_FILE
RUNNER_CHANGED_TMP=$(mktemp "${TMPDIR:-/tmp}/vacant-changed.XXXXXX") || exit 2
if changed_paths >"$RUNNER_CHANGED_TMP" 2>/dev/null; then
  export PIPELINE_CHANGED_FILE=$RUNNER_CHANGED_TMP
fi
# register_step <modes> <id> <label> <deps> <script> [inputs]: adds the step
# only in the listed modes. inputs is a space-separated list of pathspecs the
# step reads; without it the step always runs. When the changed paths are
# known, a step whose inputs have no changed path is skipped; ci registers
# every step and skips unchanged ones on pull requests.
register_step() {
  local modes=$1
  shift
  case " $modes " in
    *" $MODE "*) engine_add_step "$@" ;;
  esac
}

# Each step runs in the earliest mode where it can and no later local mode
# repeats it (R-021). A dependency must be registered in the same modes as
# its dependent, or the engine rejects the graph.
register_step "pre-push ci" self-tests "Self-tests" "" \
  "$SCRIPT_DIR/steps/self-tests.sh"

# The steps that start the longest chains come first, so they start first.
# The Go tests read Go files, go.mod, go.sum, config/architecture/ and the
# contracts of specs/003-job-model and specs/004-publish-jobs. A repository
# path that a new Go test reads must be added to go-test and go-coverage.
register_step "pre-push ci" go-test "Go test" "" \
  "$SCRIPT_DIR/steps/go-test.sh" \
  "*.go go.mod go.sum internal/ cmd/ config/architecture/ specs/003-job-model/contracts/ specs/004-publish-jobs/contracts/ .devsecops/tools.lock"

register_step "pre-commit ci" go-build "Go build" "" \
  "$SCRIPT_DIR/steps/go-build.sh" \
  "*.go go.mod go.sum internal/ cmd/ .devsecops/tools.lock"

register_step "pre-push ci" guard "Guard" "" \
  "$SCRIPT_DIR/steps/guard.sh"

register_step "pre-push ci" dependencies "Dependencies" "" \
  "$SCRIPT_DIR/steps/dependencies.sh" \
  "go.mod docs/DEPENDENCIES.md .devsecops/tools.lock"

register_step "pre-commit ci" go-format "Go format" "" \
  "$SCRIPT_DIR/steps/go-format.sh" \
  "*.go go.mod go.sum .devsecops/tools.lock"

register_step "pre-commit ci" markdown "Markdown" "" \
  "$SCRIPT_DIR/steps/markdown.sh" \
  "*.md *.markdown *rumdl.toml *markdownlint* pyproject.toml .devsecops/tools.lock"

register_step "pre-commit ci" openapi "OpenAPI" "" \
  "$SCRIPT_DIR/steps/openapi.sh" \
  "specs/002-foundations/contracts/openapi.yaml *vacuum.conf* *.vacuum* *vacuum-ignore* *vacuum-ruleset* *spectral* .devsecops/steps/openapi.sh .devsecops/tools.lock"

register_step "pre-commit ci" specs-structure "Specs structure" "" \
  "$SCRIPT_DIR/steps/specs-structure.sh" \
  "specs/"

register_step "pre-commit ci" secrets "Secrets" "" \
  "$SCRIPT_DIR/steps/secrets.sh"

register_step "pre-commit ci" language "Language" "" \
  "$SCRIPT_DIR/steps/language.sh"

register_step "pre-commit ci" astgrep "ast-grep" "" \
  "$SCRIPT_DIR/steps/astgrep.sh" \
  "*.go *.sh hooks/ *.yml *.yaml config/ast-grep/ .devsecops/tools.lock"

register_step "pre-commit ci" ast-rules-catalog "AST rules catalog" "" \
  "$SCRIPT_DIR/steps/ast-rules-catalog.sh" \
  "config/ast-grep/rules/ docs/AST-RULES.md"

register_step "pre-commit ci" go-vet "Go vet" "go-build" \
  "$SCRIPT_DIR/steps/go-vet.sh" \
  "*.go go.mod go.sum internal/ cmd/ .devsecops/tools.lock"

register_step "pre-commit ci" go-lint "Go lint" "go-build" \
  "$SCRIPT_DIR/steps/go-lint.sh" \
  "*.go go.mod go.sum internal/ cmd/ *.golangci.* *golangci.* .devsecops/tools.lock"

register_step "pre-push ci" go-coverage "Go coverage" "go-test" \
  "$SCRIPT_DIR/steps/go-coverage.sh" \
  "*.go go.mod go.sum internal/ cmd/ config/architecture/ specs/003-job-model/contracts/ specs/004-publish-jobs/contracts/ .devsecops/tools.lock"

register_step "pre-push ci" sbom "SBOM" "" \
  "$SCRIPT_DIR/steps/sbom.sh" \
  "*.go go.mod go.sum internal/ cmd/ .devsecops/tools.lock"

register_step "pre-push ci" vulnerability "Vulnerability scan" "" \
  "$SCRIPT_DIR/steps/vulnerability.sh" \
  "*.go go.mod go.sum internal/ cmd/ .devsecops/tools.lock"

register_step "ci" container-scan "Container scan" "" \
  "$SCRIPT_DIR/steps/container-scan.sh" \
  "infra/Dockerfile .dockerignore go.mod go.sum .devsecops/tools.lock .devsecops/steps/container-scan.sh"

engine_run
status=$?
rm -f "$RUNNER_CHANGED_TMP"
exit "$status"
