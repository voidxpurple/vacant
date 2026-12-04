#!/usr/bin/env bash
# Pipeline step: every direct module in apps/bot/go.mod (a require without
# "// indirect") has an entry in docs/DEPENDENCIES.md with its three fields,
# and every entry names a direct requirement (ER-003, R-030). An entry is a
# "### <module>" heading under the "## Go modules" section, followed by the
# bullets "What it solves", "Why not the standard library" and "Maintenance
# cost". Other sections and fenced code blocks are ignored. Whether a reason
# is good is a review task. The same holds for tools: every [tools.<name>] in
# .devsecops/tools.lock has a "### <name>" entry under the "## Tools" section
# with the same three fields, and every entry there names a locked tool.
# DEPENDENCIES_ROOT overrides PROJECT_ROOT so the self-tests can use fixtures.
set -u -o pipefail

root=${DEPENDENCIES_ROOT:-${PROJECT_ROOT:-}}
if [[ -z $root ]]; then
  printf 'dependencies: PROJECT_ROOT is not set\n' >&2
  exit 1
fi

gomod=$root/apps/bot/go.mod
registry=$root/docs/DEPENDENCIES.md
lockfile=$root/.devsecops/tools.lock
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

# Tools locked in tools.lock: one "[tools.<name>]" table each. Sub-tables such
# as [tools.<name>.sha256] are not tools of their own.
tools=()
if [[ -f $lockfile ]]; then
  while IFS= read -r tool; do
    [[ -n $tool ]] && tools+=("$tool")
  done < <(
    sed -n 's/^\[tools\.\([^].]*\)\][[:space:]]*$/\1/p' "$lockfile" |
      LC_ALL=C sort -u
  )
fi

if [[ ! -f $registry ]]; then
  if ((${#modules[@]} == 0 && ${#tools[@]} == 0)); then
    printf 'dependencies: no direct modules, no tools and no registry\n'
    exit 0
  fi
  printf 'dependencies: docs/DEPENDENCIES.md not found\n' >&2
  exit 1
fi

# registry_rows <section>: one "name<TAB><TAB>" row per entry heading and one
# "name<TAB>field<TAB>value" row per field. Only "### " headings inside the
# "## <section>" section count, and fenced code blocks are skipped.
registry_rows() {
  awk -v want="$1" '
    /^[[:space:]]*(```|~~~)/ { fenced = !fenced; next }
    fenced { next }
    /^##[[:space:]]/ {
      title = $0
      sub(/^##[[:space:]]+/, "", title)
      sub(/[[:space:]]+$/, "", title)
      section = (title == want)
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
}

rows=$(registry_rows 'Go modules')
tool_rows=$(registry_rows 'Tools')

in_list() {
  local needle=$1
  shift
  local item
  for item in "$@"; do
    [[ $item == "$needle" ]] && return 0
  done
  return 1
}

# entry_names <rows>: the names that have a heading row.
entry_names() {
  local name field
  while IFS=$'\t' read -r name field _; do
    [[ -n $name && -z $field ]] && printf '%s\n' "$name"
  done <<< "$1"
}

# check_fields <rows> <name>: a problem for each empty or absent field.
check_fields() {
  local name=$2 field value m n v
  for field in "${fields[@]}"; do
    value=''
    while IFS=$'\t' read -r m n v; do
      [[ $m == "$name" && $n == "$field" ]] && value=$v
    done <<< "$1"
    [[ -n $value ]] || problem "$name: empty field \"$field\""
  done
}

entries=()
while IFS= read -r name; do
  entries+=("$name")
done < <(entry_names "$rows")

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
  check_fields "$rows" "$module"
done

tool_entries=()
while IFS= read -r name; do
  tool_entries+=("$name")
done < <(entry_names "$tool_rows")

for tool in ${tools[@]+"${tools[@]}"}; do
  in_list "$tool" ${tool_entries[@]+"${tool_entries[@]}"} ||
    problem "$tool: tool has no entry in the Tools section of docs/DEPENDENCIES.md"
done

for tool in ${tool_entries[@]+"${tool_entries[@]}"}; do
  if ! in_list "$tool" ${tools[@]+"${tools[@]}"}; then
    problem "$tool: tool is not in .devsecops/tools.lock"
    continue
  fi
  check_fields "$tool_rows" "$tool"
done

((problems == 0)) || exit 1
printf 'dependencies: %d direct module(s) and %d tool(s) registered\n' \
  "${#modules[@]}" "${#tools[@]}"
