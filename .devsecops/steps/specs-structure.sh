#!/usr/bin/env bash
# Pipeline step: every numbered folder under specs/ (NNN-name) has a spec.md,
# a tasks.md and a contracts/ folder that holds at least one file (R-036; git
# does not track an empty folder). specs/_template and loose files are
# ignored. The content of a spec is a review task. In pre-commit the step
# runs only when a file under specs/ is staged, a deletion included, and
# judges the staged index, exported to a temporary tree; in any other mode
# it judges the working tree. SPECS_STRUCTURE_ROOT overrides PROJECT_ROOT so
# the self-tests can use fixtures.
set -u -o pipefail

root=${SPECS_STRUCTURE_ROOT:-${PROJECT_ROOT:-}}
if [[ -z $root ]]; then
  printf 'specs-structure: PROJECT_ROOT is not set\n' >&2
  exit 1
fi

# shellcheck source=../lib/staged.sh
source "$(dirname "${BASH_SOURCE[0]}")/../lib/staged.sh"
cd "$root" || exit 1
staged_skip_unless_touched 'specs files' '^specs/'
if [[ ${RUNNER_MODE:-} == pre-commit ]]; then
  tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-specs-structure.XXXXXX") || exit 1
  trap 'rm -rf "$tmp"' EXIT HUP INT TERM
  staged_export_all "$tmp" || {
    printf 'specs-structure: cannot export the staged tree\n' >&2
    exit 1
  }
  root=$tmp
fi

problems=0
problem() {
  printf 'specs-structure: %s\n' "$1" >&2
  problems=$((problems + 1))
}

for dir in "$root"/specs/[0-9][0-9][0-9]-*/; do
  [[ -d $dir ]] || continue
  name=specs/$(basename "$dir")
  [[ -f $dir/spec.md ]] || problem "$name: missing spec.md"
  [[ -f $dir/tasks.md ]] || problem "$name: missing tasks.md"
  [[ -d $dir/contracts &&
    -n $(find "$dir/contracts" -type f -print -quit 2>/dev/null) ]] ||
    problem "$name: missing contracts/"
done

((problems == 0)) || exit 1
