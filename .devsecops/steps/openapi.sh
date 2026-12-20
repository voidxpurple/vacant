#!/usr/bin/env bash
# Pipeline step: lint specs/002-foundations/contracts/openapi.yaml with
# vacuum (ADR-003, R-017, R-021, ER-005). Warnings fail the step. Relaxed
# configuration files, ignore files and rule-disabling comments fail the step.
# While the contract does not exist yet, the step skips (exit 10).
# OPENAPI_ROOT overrides PROJECT_ROOT so the self-tests can use fixtures.
set -u -o pipefail
LC_ALL=C
export LC_ALL

root=${OPENAPI_ROOT:-${PROJECT_ROOT:-}}
if [[ -z $root ]]; then
  printf 'openapi: PROJECT_ROOT is not set\n' >&2
  exit 1
fi
cd "$root" || exit 1

fail() {
  printf 'openapi: %s\n' "$1" >&2
  exit 1
}

# shellcheck source=../lib/staged.sh
source "$(dirname "${BASH_SOURCE[0]}")/../lib/staged.sh"
staged_skip_unless 'OpenAPI files' \
  '^specs/002-foundations/contracts/openapi\.yaml$' \
  '(^|/)(\.?vacuum\.conf\.|\.vacuum|vacuum-ignore|vacuum-ruleset|vacuum\.ya?ml$|\.?spectral)'

tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-openapi.XXXXXX") || exit 1
trap 'rm -rf "$tmp"' EXIT HUP INT TERM

ls_args=(--cached -z)
if [[ ${RUNNER_MODE:-} != pre-commit ]]; then
  ls_args+=(--others --exclude-standard)
fi
tracked=$tmp/tracked
git -c core.quotePath=false ls-files "${ls_args[@]}" >"$tracked" ||
  fail 'git ls-files failed'

configs=()
while IFS= read -r -d '' file; do
  if [[ ${RUNNER_MODE:-} != pre-commit && ! -e $file ]]; then
    continue
  fi
  case ${file##*/} in
    vacuum.conf.* | .vacuum.conf.* | .vacuum* | vacuum-ignore* | \
      vacuum-ruleset* | vacuum.yaml | vacuum.yml | .spectral* | spectral.*)
      configs+=("$file")
      ;;
  esac
done <"$tracked"
if ((${#configs[@]})); then
  for file in "${configs[@]}"; do
    printf 'openapi: relaxed config file found: %s\n' "$file" >&2
  done
  fail 'relaxed configuration and ignore files are not allowed'
fi

contract=specs/002-foundations/contracts/openapi.yaml
if [[ ${RUNNER_MODE:-} == pre-commit ]]; then
  if ! git cat-file -e ":$contract" 2>/dev/null; then
    printf 'no OpenAPI contract at %s\n' "$contract"
    exit 10
  fi
  staged_tree=$tmp/tree
  mkdir -p "$staged_tree" || fail 'cannot create staging directory'
  staged_export_all "$staged_tree" || fail 'cannot export the staged tree'
  target=$staged_tree/$contract
else
  if [[ ! -f $contract ]]; then
    printf 'no OpenAPI contract at %s\n' "$contract"
    exit 10
  fi
  target=$root/$contract
fi

if grep -inE \
  '(#[[:space:]]*(vacuum|spectral|openapi|lint)[[:space:]]*[-:]?[[:space:]]*(disable|ignore|off|suppress)|#[[:space:]]*(disable|ignore|suppress)[[:space:]]*[-:]?[[:space:]]*(vacuum|spectral|openapi|rule|lint)|#[[:space:]]*nolint|x-(lint|zally)-ignore)' \
  "$target" >"$tmp/suppressed"; then
  while IFS= read -r hit; do
    printf 'openapi: suppression comment at %s:%s\n' "$contract" "$hit" >&2
  done <"$tmp/suppressed"
  fail 'rule-disabling comments and inline suppressions are not allowed'
fi

tool=${VACUUM:-vacuum}
command -v "$tool" >/dev/null 2>&1 || fail 'vacuum is not installed'

empty_config=$tmp/empty.yaml
printf '{}\n' >"$empty_config"

"$tool" lint \
  --config "$empty_config" \
  --no-update-check \
  --remote=false \
  --fail-severity warn \
  --no-banner \
  --no-style \
  --details \
  "$target"
