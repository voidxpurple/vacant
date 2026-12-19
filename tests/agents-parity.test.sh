#!/bin/sh
# inputs: .claude/ .opencode/ .agents/ AGENTS.md .github/CODEOWNERS .devsecops/steps/guard.sh docs/runbooks/antigravity-cli.md
# Verify that the Claude Code, OpenCode and Antigravity CLI agent roles stay
# in parity and that the tools ask before editing protected files and deny
# git hook bypasses.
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

agy_dir=$root/.agents/agents
runbook=$root/docs/runbooks/antigravity-cli.md
[ -d "$agy_dir" ] || fail "missing directory: .agents/agents"
[ -f "$runbook" ] || fail "missing file: docs/runbooks/antigravity-cli.md"

list_roles "$agy_dir" > "$tmp/agy-roles"
diff -u "$tmp/expected" "$tmp/agy-roles" > "$tmp/roles.diff" || {
  cat "$tmp/roles.diff" >&2
  fail "Antigravity CLI roles do not match the expected set"
}

agy_tools_expected() {
  sed -n 's/^tools:[[:space:]]*//p' "$1" | tr ',' '\n' | tr -d ' ' |
    sed -e 's/^Read$/read_file/' -e 's/^Grep$/read_file/' \
      -e 's/^Glob$/read_file/' -e 's/^Edit$/edit_file/' \
      -e 's/^Write$/write_file/' -e 's/^Bash$/run_command/' |
    sort -u
}

agy_tools() {
  awk '
    /^tools:/ { in_list = 1; next }
    in_list && /^[[:space:]]+-[[:space:]]/ {
      sub(/^[[:space:]]+-[[:space:]]*/, ""); print; next
    }
    in_list { exit }
  ' "$1" | sort -u
}

while IFS= read -r role; do
  agy_file=$agy_dir/$role.md
  claude_file=$claude_dir/$role.md
  [ -f "$agy_file" ] || fail "missing role: .agents/agents/$role.md"

  agy_name=$(frontmatter_value name "$agy_file") ||
    fail "missing name in .agents/agents/$role.md"
  [ "$agy_name" = "$role" ] ||
    fail ".agents/agents/$role.md declares name '$agy_name'"

  claude_description=$(frontmatter_value description "$claude_file")
  agy_description=$(frontmatter_value description "$agy_file") ||
    fail "missing description in .agents/agents/$role.md"
  [ "$claude_description" = "$agy_description" ] ||
    fail "$role has different descriptions in .agents/agents"

  [ "$(frontmatter_value subagent "$agy_file")" = "true" ] ||
    fail ".agents/agents/$role.md is not a subagent"
  [ "$(frontmatter_value mainAgent "$agy_file")" = "false" ] ||
    fail ".agents/agents/$role.md can run as the main agent"

  agy_tools_expected "$claude_file" > "$tmp/tools-expected"
  agy_tools "$agy_file" > "$tmp/tools-agy"
  diff -u "$tmp/tools-expected" "$tmp/tools-agy" > "$tmp/tools.diff" || {
    cat "$tmp/tools.diff" >&2
    fail "$role has other tools in .agents/agents than in .claude/agents"
  }

  body "$agy_file" > "$tmp/agy-body" ||
    fail "invalid frontmatter in .agents/agents/$role.md"
  body "$claude_file" > "$tmp/claude-body"
  diff -u "$tmp/claude-body" "$tmp/agy-body" > "$tmp/body.diff" || {
    cat "$tmp/body.diff" >&2
    fail "$role has different instructions in .agents/agents"
  }
done <<'EOF'
spec-architect
architecture-auditor
tdd-test-engineer
go-implementer
EOF

# AGENTS.md reaches the Antigravity CLI as an always-on rules file, cut at
# 24,000 bytes with no warning.
agents_size=$(wc -c < "$root/AGENTS.md" | tr -d ' ')
[ "$agents_size" -le 24000 ] ||
  fail "AGENTS.md has $agents_size bytes, over the 24000 the CLI loads"

# The CLI reads no project permission file, so the rules live in the first
# JSON block of the runbook, to paste into the global settings.
awk '
  /^```json$/ && !done { in_block = 1; next }
  in_block && /^```$/ { done = 1; in_block = 0 }
  in_block { print }
' "$runbook" > "$tmp/agy-block"
[ -s "$tmp/agy-block" ] ||
  fail "no JSON block in docs/runbooks/antigravity-cli.md"

agy_list() {
  awk -v key="$1" '
    $0 ~ "\"" key "\"[[:space:]]*:[[:space:]]*\\[" { in_list = 1; next }
    in_list && /^[[:space:]]*\]/ { exit }
    in_list { print }
  ' "$tmp/agy-block" | sed -e 's/^[[:space:]]*"//' -e 's/",*$//'
}

agy_list deny > "$tmp/agy-deny"
agy_list ask > "$tmp/agy-ask"
[ -s "$tmp/agy-deny" ] || fail "missing permissions.deny in the runbook block"
[ -s "$tmp/agy-ask" ] || fail "missing permissions.ask in the runbook block"

# A deny rule beats an ask rule, so no write rule may sit in the deny list.
if grep -Fq 'write_file(' "$tmp/agy-deny"; then
  fail "the Antigravity block denies writes that must only ask"
fi

# Each deny rule of Claude Code has one regex, one command that it must
# match and one that it must not. The CLI anchors the regex as ^(?:...)$.
S='[[:space:]]'
while IFS= read -r line; do
  [ -n "$line" ] || continue
  claude_rule=$(printf '%s' "$line" | awk -F ' @@ ' '{ print $1 }')
  regex=$(printf '%s' "$line" | awk -F ' @@ ' '{ print $2 }')
  yes=$(printf '%s' "$line" | awk -F ' @@ ' '{ print $3 }')
  no=$(printf '%s' "$line" | awk -F ' @@ ' '{ print $4 }')
  grep -Fq -- "\"Bash($claude_rule)\"" "$tmp/claude-deny" ||
    fail "the case table has a rule that Claude Code lacks: $claude_rule"
  grep -Fxq -- "command(regex:$regex)" "$tmp/agy-deny" ||
    fail "missing Antigravity deny rule: command(regex:$regex)"
  printf '%s\n' "$yes" | grep -Eq "^($regex)\$" ||
    fail "the regex of '$claude_rule' does not match: $yes"
  if printf '%s\n' "$no" | grep -Eq "^($regex)\$"; then
    fail "the regex of '$claude_rule' matches: $no"
  fi
done <<EOF
git commit *--no-verify* @@ git${S}+commit${S}.*--no-verify.* @@ git commit -m x --no-verify @@ git commit -m verify
git commit -n * @@ git${S}+commit${S}+-n(${S}.*)? @@ git commit -n -m x @@ git commit -m next
git commit * -n * @@ git${S}+commit.*${S}-n(${S}.*)? @@ git commit -m x -n @@ git commit -m x --note
git push *--no-verify* @@ git${S}+push${S}.*--no-verify.* @@ git push origin x --no-verify @@ git push origin x
git config *core.hooksPath* @@ git${S}+config${S}.*core[.]hooksPath.* @@ git config core.hooksPath /tmp @@ git config user.name x
git config *core.hookspath* @@ git${S}+config${S}.*core[.]hookspath.* @@ git config core.hookspath /tmp @@ git config user.name x
git -c core.hooksPath=* * @@ git${S}+-c${S}+core[.]hooksPath=.* @@ git -c core.hooksPath=/x status @@ git -c user.name=x status
git -c core.hookspath=* * @@ git${S}+-c${S}+core[.]hookspath=.* @@ git -c core.hookspath=/x status @@ git -c user.name=x status
chmod *hooks* @@ chmod${S}.*hooks.* @@ chmod +x hooks/pre-push @@ chmod +x bin/run
rm *hooks* @@ rm${S}.*hooks.* @@ rm -f hooks/pre-push @@ rm -f bin/run
mv *hooks* @@ mv${S}.*hooks.* @@ mv hooks/pre-push /tmp/x @@ mv bin/run /tmp/x
gh issue comment * @@ gh${S}+issue${S}+comment${S}.* @@ gh issue comment 1 -b x @@ gh issue view 1
gh pr comment * @@ gh${S}+pr${S}+comment${S}.* @@ gh pr comment 1 -b x @@ gh pr view 1
gh pr review * @@ gh${S}+pr${S}+review${S}.* @@ gh pr review 1 -a @@ gh pr view 1
gh api */comments* @@ gh${S}+api${S}.*/comments.* @@ gh api repos/o/r/issues/1/comments @@ gh api repos/o/r/issues/1
gh api */reviews* @@ gh${S}+api${S}.*/reviews.* @@ gh api repos/o/r/pulls/1/reviews @@ gh api repos/o/r/pulls/1
python * @@ python${S}.* @@ python x.py @@ pythonic x
python3 * @@ python3${S}.* @@ python3 x.py @@ python x.py
perl -e * @@ perl${S}+-e${S}.* @@ perl -e 1 @@ perl x.pl
perl -i* @@ perl${S}+-i.* @@ perl -i.bak x @@ perl x.pl
perl -pi* @@ perl${S}+-pi.* @@ perl -pi -e x f @@ perl x.pl
ruby -e * @@ ruby${S}+-e${S}.* @@ ruby -e 1 @@ ruby x.rb
node -e * @@ node${S}+-e${S}.* @@ node -e 1 @@ node x.js
sed -i* @@ sed${S}+-i.* @@ sed -i s/a/b/ f @@ sed -n 1p f
sed * -i* @@ sed${S}.*${S}-i.* @@ sed -n -i x f @@ sed -n 1p f
sed --in-place* @@ sed${S}+--in-place.* @@ sed --in-place x f @@ sed -n 1p f
tee * @@ tee${S}.* @@ tee out.txt @@ teeth x
EOF

# The protected paths of the guard need an ask rule in the block. The CLI
# takes a path, not a glob, so "**/X" and "X" both become <repo>/X.
sed -n 's/^write_file(<repo>\/\(.*\))$/\1/p' "$tmp/agy-ask" |
  sed -e 's|/$||' | sort -u > "$tmp/keys-agy"
sed -e 's|^\*\*/||' "$tmp/keys-guard" | sort -u > "$tmp/keys-guard-flat"
while IFS= read -r key; do
  [ -n "$key" ] || continue
  if ! grep -Fxq -- "$key" "$tmp/keys-agy"; then
    printf '[FAIL] agents-parity: %s is missing from: %s\n' "$key" \
      'docs/runbooks/antigravity-cli.md' >&2
    bad=1
  fi
done < "$tmp/keys-guard-flat"
while IFS= read -r key; do
  [ -n "$key" ] || continue
  if ! grep -Fxq -- "$key" "$tmp/keys-guard-flat"; then
    printf '[FAIL] agents-parity: %s is in %s but not in the guard\n' \
      "$key" 'docs/runbooks/antigravity-cli.md' >&2
    bad=1
  fi
done < "$tmp/keys-agy"
[ "$bad" -eq 0 ] || exit 1

ok "roles and permission rules are in parity"
