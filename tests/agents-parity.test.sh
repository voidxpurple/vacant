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

require_ask() {
  grep -Fq -- "$1" "$tmp/claude-ask" ||
    fail "missing Claude Code ask rule: $1"
}

# R-023 protects these four paths at any depth: both tools need the "**/"
# form, and a root-only rule does not satisfy it.
require_ask_any_depth() {
  grep -Fq -- "$1" "$tmp/claude-ask" ||
    fail "missing Claude Code ask rule at any depth (**/ form): $1"
}

# A deny rule beats an ask rule, so no edit rule may sit in the deny list.
if grep -Fq 'Edit(' "$tmp/claude-deny"; then
  fail "Claude Code denies edits that must only ask"
fi

while IFS= read -r path; do
  [ -n "$path" ] || continue
  require_ask_any_depth "\"Edit(**/$path)\""
done <<'EOF'
AGENTS.md
CLAUDE.md
.claude/**
.opencode/**
EOF

while IFS= read -r path; do
  [ -n "$path" ] || continue
  require_ask "\"Edit(/$path)\""
done <<'EOF'
specs/*/spec.md
.devsecops/**
hooks/**
config/**
.github/**
allowed_signers
CONTRIBUTING.md
SECURITY.md
LICENSE
.golangci.yml
specs/003-job-model/contracts/catalogs.yaml
specs/003-job-model/contracts/language-policy.yaml
EOF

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
  rule="{ \"action\": \"edit\", \"resource\": \"**/$resource\","
  rule="$rule \"effect\": \"ask\" }"
  grep -Fq -- "$rule" "$opencode_config" ||
    fail "missing OpenCode ask rule at any depth (**/ form): $rule"
done <<'EOF'
AGENTS.md
CLAUDE.md
.claude/*
.opencode/*
EOF

while IFS= read -r resource; do
  [ -n "$resource" ] || continue
  rule="{ \"action\": \"edit\", \"resource\": \"$resource\","
  rule="$rule \"effect\": \"ask\" }"
  require_line "$opencode_config" "$rule"
done <<'EOF'
specs/*/spec.md
.devsecops/*
hooks/*
config/*
.github/*
allowed_signers
CONTRIBUTING.md
SECURITY.md
LICENSE
.golangci.yml
specs/003-job-model/contracts/catalogs.yaml
specs/003-job-model/contracts/language-policy.yaml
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

claude_ask_keys() {
  claude_list ask |
    sed -e 's/^[[:space:]]*"//' -e 's/",$//' -e 's/"$//' -e 's|^Edit(||' -e 's/)$//' -e 's|^/||' -e 's|/\*\*$|/*|' |
    sort -u
}

opencode_ask_keys() {
  grep -F '{ "action": "edit"' "$opencode_config" |
    grep -F '"effect": "ask"' |
    sed -n 's/.*"resource": "\([^"]*\)".*/\1/p' |
    sed -e 's|/\*\*$|/*|' |
    sort -u
}

claude_ask_keys > "$tmp/claude-ask-keys"
opencode_ask_keys > "$tmp/opencode-ask-keys"
diff -u "$tmp/claude-ask-keys" "$tmp/opencode-ask-keys" > "$tmp/ask.diff" || {
  cat "$tmp/ask.diff" >&2
  fail "Claude Code and OpenCode ask lists differ"
}

ok "roles and permission rules are in parity"
