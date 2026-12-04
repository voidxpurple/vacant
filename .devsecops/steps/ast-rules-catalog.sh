#!/usr/bin/env bash
# Pipeline step: AST rules catalog (R-028, ER-010). Every rule file under
# config/ast-grep/rules needs an entry in docs/AST-RULES.md, and every entry
# needs a rule file and a reason. An entry is a list item that starts with
# the rule id in backticks, followed by a colon and the reason, which may
# continue on the indented lines below.
set -u -o pipefail
# sort and comm must agree on one collation, so the locale is fixed.
LC_ALL=C
export LC_ALL

root=${PROJECT_ROOT:-}
if [[ -z $root ]]; then
  printf 'ast-rules-catalog: PROJECT_ROOT is not set\n' >&2
  exit 1
fi
cd "$root" || exit 1
# shellcheck source=../lib/staged.sh
source "$(dirname "${BASH_SOURCE[0]}")/../lib/staged.sh"
staged_skip_unless_touched 'rule or catalog files' '^config/ast-grep/rules/' \
  '^docs/AST-RULES\.md$'

catalog=docs/AST-RULES.md
rules_dir=config/ast-grep/rules

[[ -f $catalog ]] || {
  printf 'ast-rules-catalog: %s does not exist\n' "$catalog" >&2
  exit 1
}

problems=''
ids_listed=''
current=''
reason=''
finish_entry() {
  [[ -n $current ]] || return 0
  [[ -n $reason ]] ||
    problems+="entry $current has no reason in $catalog"$'\n'
  current=''
  reason=''
}
while IFS= read -r line || [[ -n $line ]]; do
  if [[ $line =~ ^-\ \`([A-Za-z0-9_-]+)\`:(.*)$ ]]; then
    finish_entry
    current=${BASH_REMATCH[1]}
    reason=${BASH_REMATCH[2]//[[:space:]]/}
    ids_listed+=$current$'\n'
  elif [[ -n $current && $line =~ ^[[:space:]]+[^[:space:]] ]]; then
    reason+=x
  else
    finish_entry
  fi
done <"$catalog"
finish_entry

ids_ruled=''
for rule in "$rules_dir"/*.yml; do
  [[ -e $rule ]] || continue
  ids_ruled+=$(basename "$rule" .yml)$'\n'
done
listed_sorted=$(printf '%s' "$ids_listed" | sort -u)
ruled_sorted=$(printf '%s' "$ids_ruled" | sort -u)
while IFS= read -r id; do
  [[ -n $id ]] || continue
  problems+="rule $id has no entry in $catalog"$'\n'
done < <(comm -13 <(printf '%s\n' "$listed_sorted") \
  <(printf '%s\n' "$ruled_sorted"))
while IFS= read -r id; do
  [[ -n $id ]] || continue
  problems+="entry $id has no rule file ($rules_dir/$id.yml)"$'\n'
done < <(comm -23 <(printf '%s\n' "$listed_sorted") \
  <(printf '%s\n' "$ruled_sorted"))

if [[ -n $problems ]]; then
  printf '%s' "$problems" | sort >&2
  printf 'ast-rules-catalog: rule files and %s must match\n' "$catalog" >&2
  exit 1
fi
printf 'ast-rules-catalog: every rule has an entry and every entry a rule\n'
