#!/usr/bin/env bash
# Pipeline step: every direct module in apps/bot/go.mod (a require without
# "// indirect") has an entry in docs/DEPENDENCIES.md with its three fields,
# and every entry names a direct requirement (ER-003, R-030). An entry is a
# "### <module>" heading under the "## Go modules" section, followed by the
# bullets "What it solves", "Why not the standard library" and "Maintenance
# cost". Other sections and fenced code blocks are ignored. Whether a reason
# is good is a review task.
# DEPENDENCIES_ROOT overrides PROJECT_ROOT so the self-tests can use fixtures.
set -u -o pipefail

root=${DEPENDENCIES_ROOT:-${PROJECT_ROOT:-}}
if [[ -z $root ]]; then
  printf 'dependencies: PROJECT_ROOT is not set\n' >&2
  exit 1
fi

gomod=$root/apps/bot/go.mod
registry=$root/docs/DEPENDENCIES.md
fields=('What it solves' 'Why not the standard library' 'Maintenance cost')

problems=0
problem() {
  printf 'dependencies: %s\n' "$1" >&2
  problems=$((problems + 1))
}

# Requirements of go.mod: direct ones in modules, "// indirect" ones in
# indirect. Both blocks and single-line requires are read.
modules=()
indirect=()
if [[ -f $gomod ]]; then
  while IFS=$'\t' read -r module kind; do
    case $kind in
      d) modules+=("$module") ;;
      i) indirect+=("$module") ;;
    esac
  done < <(
    awk '
      function emit(name, line) {
        printf "%s\t%s\n", name, (line ~ /\/\/[[:space:]]*indirect/ ? "i" : "d")
      }
      /^[[:space:]]*\/\// { next }
      /^require[[:space:]]*\(/ { inblock = 1; next }
      inblock && /^[[:space:]]*\)/ { inblock = 0; next }
      inblock { if (NF >= 2) emit($1, $0); next }
      /^require[[:space:]]+[^(]/ { emit($2, $0) }
    ' "$gomod" | LC_ALL=C sort -u
  )
fi

if [[ ! -f $registry ]]; then
  if ((${#modules[@]} == 0)); then
    printf 'dependencies: no direct modules and no registry\n'
    exit 0
  fi
  printf 'dependencies: docs/DEPENDENCIES.md not found\n' >&2
  exit 1
fi

# Registry: one "module<TAB><TAB>" row per entry heading and one
# "module<TAB>field<TAB>value" row per field. Only "### " headings inside
# the "## Go modules" section count, and fenced code blocks are skipped.
rows=$(
  awk '
    /^[[:space:]]*(```|~~~)/ { fenced = !fenced; next }
    fenced { next }
    /^##[[:space:]]/ {
      section = ($0 ~ /^##[[:space:]]+Go modules[[:space:]]*$/)
      module = ""
      next
    }
    /^#/ && !/^###[[:space:]]/ { module = ""; next }
    section && /^###[[:space:]]/ {
      module = $0
      sub(/^###[[:space:]]+/, "", module)
      sub(/[[:space:]]+$/, "", module)
      gsub(/`/, "", module)
      printf "%s\t\t\n", module
      next
    }
    /^###[[:space:]]/ { module = ""; next }
    module != "" && /^[[:space:]]*[-*][[:space:]]+\*\*[^*]+:\*\*/ {
      line = $0
      sub(/^[[:space:]]*[-*][[:space:]]+\*\*/, "", line)
      name = line
      sub(/:\*\*.*/, "", name)
      value = line
      sub(/^[^*]*:\*\*[[:space:]]*/, "", value)
      sub(/[[:space:]]+$/, "", value)
      printf "%s\t%s\t%s\n", module, name, value
    }
  ' "$registry"
)

in_list() {
  local needle=$1
  shift
  local item
  for item in "$@"; do
    [[ $item == "$needle" ]] && return 0
  done
  return 1
}

entries=()
while IFS=$'\t' read -r module name _; do
  [[ -n $module && -z $name ]] && entries+=("$module")
done <<< "$rows"

for module in ${modules[@]+"${modules[@]}"}; do
  in_list "$module" ${entries[@]+"${entries[@]}"} ||
    problem "$module: no entry in docs/DEPENDENCIES.md"
done

for module in ${entries[@]+"${entries[@]}"}; do
  if in_list "$module" ${indirect[@]+"${indirect[@]}"}; then
    problem "$module: not a direct requirement"
    continue
  fi
  if ! in_list "$module" ${modules[@]+"${modules[@]}"}; then
    problem "$module: not in go.mod"
    continue
  fi
  for field in "${fields[@]}"; do
    value=''
    while IFS=$'\t' read -r m n v; do
      [[ $m == "$module" && $n == "$field" ]] && value=$v
    done <<< "$rows"
    [[ -n $value ]] || problem "$module: empty field \"$field\""
  done
done

((problems == 0)) || exit 1
printf 'dependencies: %d direct module(s) registered\n' "${#modules[@]}"
