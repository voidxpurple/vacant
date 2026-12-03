#!/usr/bin/env bash
# Pipeline step: lint all Markdown with rumdl under the markdownlint parity
# configuration of ADR-003 (R-031). Every rule is on, MD013 is at 80 columns
# (the default) and the flags below align rumdl with markdownlint. Relaxed
# configuration files and suppression comments fail the step.
# MARKDOWN_ROOT overrides PROJECT_ROOT so the self-tests can use fixtures.
set -u -o pipefail

root=${MARKDOWN_ROOT:-${PROJECT_ROOT:-}}
if [[ -z $root ]]; then
  printf 'markdown: PROJECT_ROOT is not set\n' >&2
  exit 1
fi
cd "$root" || exit 1
# shellcheck source=../lib/staged.sh
source "$(dirname "${BASH_SOURCE[0]}")/../lib/staged.sh"
staged_skip_unless 'Markdown files' '\.md$' '\.markdown$'

fail() {
  printf 'markdown: %s\n' "$1" >&2
  exit 1
}

tool=${RUMDL:-rumdl}
command -v "$tool" >/dev/null 2>&1 || fail 'rumdl is not installed'

files=()
configs=()
while IFS= read -r file; do
  case $file in
    *.md | *.markdown) files+=("$file") ;;
  esac
  case ${file##*/} in
    .rumdl.toml | rumdl.toml | .markdownlint* | markdownlint*)
      configs+=("$file") ;;
  esac
done < <(
  find . \( -name .git -o -name node_modules -o -name .rumdl_cache \) \
    -prune -o -type f -print | LC_ALL=C sort
)
if [[ -f pyproject.toml ]] &&
  grep -q '^\[tool\.rumdl\]' pyproject.toml; then
  configs+=(pyproject.toml)
fi
if ((${#configs[@]})); then
  for file in "${configs[@]}"; do
    printf 'markdown: relaxed config file found: %s\n' "$file" >&2
  done
  fail 'only the parity configuration in this step is allowed'
fi

suppressed=0
for file in ${files[@]+"${files[@]}"}; do
  while IFS= read -r hit; do
    printf 'markdown: suppression comment at %s:%s\n' "$file" "$hit" >&2
    suppressed=1
  done < <(
    grep -inE '<!--[[:space:]]*(rumdl|markdownlint)-(disable|enable|configure|capture|restore)|<!--[[:space:]]*prettier-ignore' \
      "$file" || true
  )
done
((suppressed == 0)) || fail 'suppression comments are not allowed'

if ((${#files[@]} == 0)); then
  printf 'markdown: no Markdown files found\n'
  exit 0
fi

"$tool" check --no-config \
  --config 'MD013.line-length = 80' \
  --config 'MD010.code-blocks = true' \
  --config 'MD027.list-items = true' \
  --config 'MD051.ignore-case = false' \
  --color never --no-cache \
  "${files[@]}"
