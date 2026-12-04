#!/usr/bin/env bash
# Helpers for the Go steps (build, format, vet, lint). Sourced, never run.
# GO_ROOT overrides PROJECT_ROOT so the self-tests can use fixtures. The Go
# module lives in apps/bot (ADR-001). While it does not exist the step is
# skipped; once go.mod exists, every problem is a failure.
#
# In pre-commit the steps judge the staged content: the index is exported to
# a temporary tree and the step runs there. In pre-push and ci they judge the
# working tree. GO_TREE holds the tree the step runs in.

set -u

# go_setup <step>: sets GO_MODULE_DIR and enters it. Exits 1 when no root
# is known, 10 (SKIP) when there is no module or, in pre-commit, no staged
# Go file.
go_setup() {
  local step=$1 root
  root=${GO_ROOT:-${PROJECT_ROOT:-}}
  if [[ -z $root ]]; then
    printf '%s: PROJECT_ROOT is not set\n' "$step" >&2
    exit 1
  fi
  cd "$root" || exit 1
  # shellcheck source=staged.sh
  source "$(dirname "${BASH_SOURCE[0]}")/staged.sh"
  staged_skip_unless_touched 'Go files' '\.go$' '(^|/)go\.(mod|sum)$'
  if [[ ${RUNNER_MODE:-} == pre-commit ]]; then
    GO_STAGED_TMP=$(mktemp -d "${TMPDIR:-/tmp}/vacant-go-staged.XXXXXX") ||
      exit 1
    trap 'rm -rf "$GO_STAGED_TMP"' EXIT HUP INT TERM
    staged_export_all "$GO_STAGED_TMP" || {
      printf '%s: cannot export the staged tree\n' "$step" >&2
      exit 1
    }
    root=$GO_STAGED_TMP
  fi
  GO_TREE=$root
  GO_MODULE_DIR=$root/apps/bot
  [[ -n ${GO_ROOT:-} ]] && GO_MODULE_DIR=$root
  if [[ ! -f $GO_MODULE_DIR/go.mod ]]; then
    # Skip only while the repository holds no Go at all. Any Go file or
    # module file without a module is a failure, in every mode, so a wrong
    # path can never hide the Go checks.
    stray=$(find "$root" \( -name .git -o -name node_modules \) -prune -o \
      -type f \( -name '*.go' -o -name go.mod -o -name go.work \) -print |
      LC_ALL=C sort | head -n 1)
    if [[ -n $stray ]]; then
      printf '%s: Go files exist (%s) but there is no module at %s\n' \
        "$step" "${stray#"$root"/}" "${GO_MODULE_DIR#"$root"}" >&2
      exit 1
    fi
    printf 'no Go module at %s\n' "${GO_MODULE_DIR#"$root"}"
    exit 10
  fi
  command -v go >/dev/null 2>&1 || {
    printf '%s: go is not installed\n' "$step" >&2
    exit 1
  }
  cd "$GO_MODULE_DIR" || exit 1
}
