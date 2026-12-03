#!/usr/bin/env bash
# Pipeline step: scan for secrets with gitleaks (ER-009). Findings are
# redacted and a missing scanner is a failure, never a silent pass.
# pre-commit scans only the staged content (the index, not the working
# tree); pre-push scans the working tree; ci scans the commits of the pull
# request (SECRETS_BASE..HEAD, default origin/main) or the whole history
# when the base does not exist. Allowlists and inline ignores fail the step.
# SECRETS_ROOT overrides PROJECT_ROOT so the self-tests can use fixtures.
set -u -o pipefail

root=${SECRETS_ROOT:-${PROJECT_ROOT:-}}
if [[ -z $root ]]; then
  printf 'secrets: PROJECT_ROOT is not set\n' >&2
  exit 1
fi

fail() {
  printf 'secrets: %s\n' "$1" >&2
  exit 1
}

tool=${GITLEAKS:-gitleaks}
command -v "$tool" >/dev/null 2>&1 || fail 'gitleaks is not installed'
cd "$root" || exit 1
# shellcheck source=../lib/staged.sh
source "$(dirname "${BASH_SOURCE[0]}")/../lib/staged.sh"
staged_skip_unless 'files' '.*'

# check_suppression <dir>: allowlist files and inline ignores are rejected.
check_suppression() {
  local dir=$1 bad=0 file hit
  while IFS= read -r file; do
    printf 'secrets: allowlist file found: %s\n' "${file#"$dir/"}" >&2
    bad=1
  done < <(find "$dir" \( -name .git -o -name node_modules \) -prune -o \
    -type f \( -name '.gitleaks*' -o -name 'gitleaks*.toml' \) -print |
    LC_ALL=C sort)
  while IFS= read -r hit; do
    printf 'secrets: inline ignore at %s\n' "${hit#"$dir/"}" >&2
    bad=1
  # The bracket keeps this pattern from matching its own line, so no file
  # needs to be excluded: gitleaks honors the comment in any file.
  done < <(grep -rInE --exclude-dir=.git --exclude-dir=node_modules \
    'gitleaks:[a]llow' "$dir" || true)
  ((bad == 0)) || fail 'allowlists and inline ignores are not allowed'
}

scan_dir() {
  "$tool" dir --no-banner --redact --report-format json --report-path - .
}

case ${RUNNER_MODE:-} in
  pre-commit)
    tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-secrets.XXXXXX") || exit 1
    trap 'rm -rf "$tmp"' EXIT HUP INT TERM
    staged_export "$tmp" || fail 'cannot export the staged files'
    check_suppression "$tmp"
    cd "$tmp" || exit 1
    scan_dir
    ;;
  ci)
    check_suppression "$PWD"
    base=${SECRETS_BASE:-origin/main}
    range=()
    if git rev-parse --verify --quiet "$base^{commit}" >/dev/null; then
      range=(--log-opts "$base..HEAD")
    fi
    "$tool" git --no-banner --redact --report-format json \
      --report-path - ${range[@]+"${range[@]}"} .
    ;;
  *)
    check_suppression "$PWD"
    scan_dir
    ;;
esac
