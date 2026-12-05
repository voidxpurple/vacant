#!/bin/sh
# Verify that the Claude Code and OpenCode agent roles stay in parity and
# that both tools ask before editing protected files and deny git hook
# bypasses.
set -eu
LC_ALL=C
export LC_ALL

fail() {
  printf '[FAIL] agents-parity: %s\n' "$1" >&2
  exit 1
}

ok() {
  printf '[ OK ] agents-parity: %s\n' "$1"
}

# AGENTS_PARITY_ROOT lets the case tests run this check on a fixture.
root=${AGENTS_PARITY_ROOT:-}
if [ -z "$root" ]; then
  root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd) ||
    fail "cannot find the repository root"
fi
claude_dir=$root/.claude/agents
opencode_dir=$root/.opencode/agents
claude_settings=$root/.claude/settings.json
opencode_config=$root/.opencode/opencode.jsonc

[ -d "$claude_dir" ] || fail "missing directory: .claude/agents"
[ -d "$opencode_dir" ] || fail "missing directory: .opencode/agents"
[ -f "$claude_settings" ] || fail "missing file: .claude/settings.json"
[ -f "$opencode_config" ] || fail "missing file: .opencode/opencode.jsonc"

tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-agents-parity.XXXXXX") ||
  fail "cannot create a temporary directory"
trap 'rm -rf "$tmp"' EXIT HUP INT TERM

frontmatter() {
  awk '
    NR == 1 {
      if ($0 != "---") exit 1
      next
    }
    $0 == "---" {
      closed = 1
      exit
    }
    { print }
    END { if (!closed) exit 1 }
  ' "$1"
}

frontmatter_value() {
  key=$1
  file=$2
  frontmatter "$file" > "$tmp/frontmatter" || return 1
  sed -n "s/^$key:[[:space:]]*//p" "$tmp/frontmatter" | sed -n '1p'
}

body() {
  awk '
    NR == 1 {
      if ($0 != "---") exit 1
      next
    }
    !closed {
      if ($0 == "---") closed = 1
      next
    }
    { print }
    END { if (!closed) exit 1 }
  ' "$1"
}

list_roles() {
  for file in "$1"/*.md; do
    [ -f "$file" ] || continue
    basename "$file" .md
  done | sort
}

require_line() {
  file=$1
  line=$2
  grep -Fq -- "$line" "$file" ||
    fail "missing rule in $file: $line"
}

claude_list() {
  awk -v key="$1" '
    $0 ~ "\"" key "\"[[:space:]]*:[[:space:]]*\\[" { in_list = 1; next }
    in_list && /^[[:space:]]*\]/ { exit }
    in_list { print }
  ' "$claude_settings"
}

# The entries of the protected array in the guard, one per line.
guard_entries() {
  awk '
    /^protected=\(/ { in_list = 1; next }
    in_list && /^\)/ { exit }
    in_list { print }
  ' "$guard" | sed -e "s/^[[:space:]]*//" -e "s/^'//" -e "s/'\$//"
}

# One key per protected path, so lists in different syntaxes compare:
# no leading or trailing slash and no directory glob. A path that is also
# listed at any depth ("**/X") keeps only the any-depth key.
normalize() {
  sed -e 's|^/||' -e 's|/\*\*$||' -e 's|/\*$||' -e 's|/$||' | sort -u |
    awk '
      { keys[NR] = $0; seen[$0] = 1 }
      END {
        for (i = 1; i <= NR; i++)
          if (!(("**/" keys[i]) in seen)) print keys[i]
      }
    '
}

guard_keys() {
  guard_entries | sed -e 's|^:(glob)\*\*/|**/|' | normalize
}

claude_keys() {
  claude_list ask |
    sed -n 's/^[[:space:]]*"Edit(\(.*\))".*/\1/p' | normalize
}

opencode_keys() {
  grep -F '{ "action": "edit"' "$opencode_config" |
    grep -F '"effect": "ask"' |
    sed -n 's/.*"resource": "\([^"]*\)".*/\1/p' | normalize
}

# The bullets of the protected list in AGENTS.md: every backticked path;
# a bullet that says "at any depth" protects its paths at any depth.
agents_keys() {
  awk '
    /^protected paths are:/ { in_list = 1; next }
    in_list && /^Rules:/ { exit }
    in_list && /^- / {
      depth = ($0 ~ /at any depth/) ? "**/" : ""
      n = split($0, part, "`")
      for (i = 2; i <= n; i += 2) print depth part[i]
    }
  ' "$root/AGENTS.md" | normalize
}

# CODEOWNERS may hold more paths than the guard (for example the ADRs),
# so only the guard paths are required there.
codeowners_keys() {
  sed -n 's/^\([^#[:space:]][^[:space:]]*\)[[:space:]].*/\1/p' \
    "$root/.github/CODEOWNERS" | normalize
}

printf '%s\n' \
  spec-architect \
  architecture-auditor \
  tdd-test-engineer \
  go-implementer | sort > "$tmp/expected"

list_roles "$claude_dir" > "$tmp/claude-roles"
list_roles "$opencode_dir" > "$tmp/opencode-roles"

diff -u "$tmp/expected" "$tmp/claude-roles" > "$tmp/roles.diff" || {
  cat "$tmp/roles.diff" >&2
  fail "Claude Code roles do not match the expected set"
}
diff -u "$tmp/expected" "$tmp/opencode-roles" > "$tmp/roles.diff" || {
  cat "$tmp/roles.diff" >&2
  fail "OpenCode roles do not match the expected set"
}

while IFS= read -r role; do
  claude_file=$claude_dir/$role.md
  opencode_file=$opencode_dir/$role.md

  [ -f "$claude_file" ] || fail "missing role: .claude/agents/$role.md"
  [ -f "$opencode_file" ] || fail "missing role: .opencode/agents/$role.md"

  claude_name=$(frontmatter_value name "$claude_file") ||
    fail "missing name in .claude/agents/$role.md"
  [ "$claude_name" = "$role" ] ||
    fail ".claude/agents/$role.md declares name '$claude_name'"

  claude_description=$(frontmatter_value description "$claude_file") ||
    fail "missing description in .claude/agents/$role.md"
  opencode_description=$(frontmatter_value description "$opencode_file") ||
    fail "missing description in .opencode/agents/$role.md"
  [ -n "$claude_description" ] ||
    fail "empty description in .claude/agents/$role.md"
  [ "$claude_description" = "$opencode_description" ] ||
    fail "$role has different descriptions"

  opencode_mode=$(frontmatter_value mode "$opencode_file") ||
    fail "missing mode in .opencode/agents/$role.md"
  [ "$opencode_mode" = "subagent" ] ||
    fail ".opencode/agents/$role.md is not a subagent"

  body "$claude_file" > "$tmp/claude-body" ||
    fail "invalid frontmatter in .claude/agents/$role.md"
  body "$opencode_file" > "$tmp/opencode-body" ||
    fail "invalid frontmatter in .opencode/agents/$role.md"
  [ -s "$tmp/claude-body" ] ||
    fail "empty instructions in .claude/agents/$role.md"
  diff -u "$tmp/claude-body" "$tmp/opencode-body" > "$tmp/body.diff" || {
    cat "$tmp/body.diff" >&2
    fail "$role has different instructions"
  }
done <<'EOF'
spec-architect
architecture-auditor
tdd-test-engineer
go-implementer
EOF

claude_list deny > "$tmp/claude-deny"
[ -s "$tmp/claude-deny" ] ||
  fail "missing permissions.deny in .claude/settings.json"
claude_list ask > "$tmp/claude-ask"
[ -s "$tmp/claude-ask" ] ||
  fail "missing permissions.ask in .claude/settings.json"

require_deny() {
  grep -Fq -- "$1" "$tmp/claude-deny" ||
    fail "missing Claude Code deny rule: $1"
}

# A deny rule beats an ask rule, so no edit rule may sit in the deny list.
if grep -Fq 'Edit(' "$tmp/claude-deny"; then
  fail "Claude Code denies edits that must only ask"
fi

# The protected paths come from the protected array of the guard (R-023).
# A ':(glob)**/' entry is protected at any depth and needs the "**/" rule
# in both tools; every other entry stays exact at the repository root.
guard=$root/.devsecops/steps/guard.sh
[ -f "$guard" ] || fail "missing file: .devsecops/steps/guard.sh"
[ -n "$(guard_entries)" ] ||
  fail "no protected array in .devsecops/steps/guard.sh"

[ -f "$root/AGENTS.md" ] || fail "missing file: AGENTS.md"
[ -f "$root/.github/CODEOWNERS" ] || fail "missing file: .github/CODEOWNERS"

guard_keys > "$tmp/keys-guard"
claude_keys > "$tmp/keys-claude"
opencode_keys > "$tmp/keys-opencode"
agents_keys > "$tmp/keys-agents"
codeowners_keys > "$tmp/keys-codeowners"

# Every guard path must appear in every list; name the path and the files
# that lack it.
bad=0
while IFS= read -r key; do
  [ -n "$key" ] || continue
  lacking=
  for pair in \
    '.claude/settings.json:claude' \
    '.opencode/opencode.jsonc:opencode' \
    'AGENTS.md:agents' \
    '.github/CODEOWNERS:codeowners'; do
    if ! grep -Fxq -- "$key" "$tmp/keys-${pair##*:}"; then
      lacking="${lacking:+$lacking, }${pair%%:*}"
    fi
  done
  if [ -n "$lacking" ]; then
    printf '[FAIL] agents-parity: %s is missing from: %s\n' \
      "$key" "$lacking" >&2
    bad=1
  fi
done < "$tmp/keys-guard"

# The agent files must not protect more than the guard does.
for pair in \
  '.claude/settings.json:claude' \
  '.opencode/opencode.jsonc:opencode' \
  'AGENTS.md:agents'; do
  while IFS= read -r key; do
    [ -n "$key" ] || continue
    if ! grep -Fxq -- "$key" "$tmp/keys-guard"; then
      printf '[FAIL] agents-parity: %s is in %s but not in the guard\n' \
        "$key" "${pair%%:*}" >&2
      bad=1
    fi
  done < "$tmp/keys-${pair##*:}"
done
[ "$bad" -eq 0 ] || exit 1

while IFS= read -r rule; do
  [ -n "$rule" ] || continue
  require_deny "\"$rule\""
done <<'EOF'
Bash(git commit *--no-verify*)
Bash(git commit -n *)
Bash(git commit * -n *)
Bash(git push *--no-verify*)
Bash(git config *core.hooksPath*)
Bash(git config *core.hookspath*)
Bash(git -c core.hooksPath=* *)
Bash(git -c core.hookspath=* *)
Bash(chmod *hooks*)
Bash(rm *hooks*)
Bash(mv *hooks*)
Bash(gh issue comment *)
Bash(gh pr comment *)
Bash(gh pr review *)
Bash(gh api */comments*)
Bash(gh api */reviews*)
Bash(python *)
Bash(python3 *)
Bash(perl -e *)
Bash(perl -i*)
Bash(perl -pi*)
Bash(ruby -e *)
Bash(node -e *)
Bash(sed -i*)
Bash(sed * -i*)
Bash(sed --in-place*)
Bash(tee *)
EOF

while IFS= read -r resource; do
  [ -n "$resource" ] || continue
  rule="{ \"action\": \"shell\", \"resource\": \"$resource\","
  rule="$rule \"effect\": \"deny\" }"
  require_line "$opencode_config" "$rule"
done <<'EOF'
git commit *--no-verify*
git commit -n *
git commit * -n *
git push *--no-verify*
git config *core.hooksPath*
git config *core.hookspath*
git -c core.hooksPath=* *
git -c core.hookspath=* *
chmod *hooks*
rm *hooks*
mv *hooks*
gh issue comment *
gh pr comment *
gh pr review *
gh api */comments*
gh api */reviews*
python *
python3 *
perl -e *
perl -i*
perl -pi*
ruby -e *
node -e *
sed -i*
sed * -i*
sed --in-place*
tee *
EOF

# Later rules win in OpenCode, so no edit rule may deny what must only ask.
if grep -F '"action": "edit"' "$opencode_config" |
  grep -Fq '"effect": "deny"'; then
  fail "OpenCode denies edits that must only ask"
fi

ok "roles and permission rules are in parity"
