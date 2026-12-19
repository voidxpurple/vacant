#!/bin/sh
# inputs: tests/agents-parity.test.sh .claude/ .opencode/ .agents/ AGENTS.md .github/CODEOWNERS .devsecops/steps/guard.sh docs/runbooks/antigravity-cli.md
# Failure cases of tests/agents-parity.test.sh, run on copies of the agent
# settings. R-023 protects AGENTS.md, CLAUDE.md, .claude/, .opencode/ and
# .agents/ at any depth, so the tools need the "**/" rule; every other path
# stays exact.
set -u
LC_ALL=C
export LC_ALL

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd) || exit 1
parity=$root/tests/agents-parity.test.sh
tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-parity-cases.XXXXXX") || exit 1
trap 'rm -rf "$tmp"' EXIT HUP INT TERM

failures=0
total=0

pass() {
  total=$((total + 1))
  printf '[ OK ] %s\n' "$1"
}

miss() {
  total=$((total + 1))
  failures=$((failures + 1))
  printf '[FAIL] %s\n' "$1"
}

fixture() {
  dir=$tmp/$1
  mkdir -p "$dir" || exit 1
  cp -R "$root/.claude" "$root/.opencode" "$root/.agents" "$dir/" ||
    exit 1
  mkdir -p "$dir/.devsecops/steps" "$dir/.github" "$dir/docs/runbooks" ||
    exit 1
  cp "$root/docs/runbooks/antigravity-cli.md" "$dir/docs/runbooks/" ||
    exit 1
  cp "$root/.devsecops/steps/guard.sh" "$dir/.devsecops/steps/" || exit 1
  cp "$root/AGENTS.md" "$dir/" || exit 1
  cp "$root/.github/CODEOWNERS" "$dir/.github/" || exit 1
}

run() {
  AGENTS_PARITY_ROOT=$1 sh "$parity" > "$tmp/out" 2>&1
}

# expect_fail NAME FIXTURE MESSAGE: the check must fail and say MESSAGE.
expect_fail() {
  if run "$tmp/$2"; then
    miss "$1: expected a failure"
  elif grep -Fq -- "$3" "$tmp/out"; then
    pass "$1"
  else
    miss "$1: message lacks '$3'"
    sed 's/^/    /' "$tmp/out"
  fi
}

fixture base
if run "$tmp/base"; then
  pass 'the repository settings pass the parity check'
else
  miss 'the repository settings pass the parity check'
  sed 's/^/    /' "$tmp/out"
fi

for path in AGENTS.md CLAUDE.md '.claude/**' '.opencode/**' '.agents/**'; do
  name=${path%/\*\*}
  spath=$(printf '%s' "$path" | sed 's/[.*]/\\&/g')
  # Claude Code: the "**/" rule is missing, or only the root rule is left.
  fixture "c-gone-$name"
  grep -Fv "\"Edit(**/$path)\"" "$root/.claude/settings.json" \
    > "$tmp/c-gone-$name/.claude/settings.json"
  expect_fail "Claude Code without the any-depth rule for $path" \
    "c-gone-$name" "**/$name is missing from: .claude/settings.json"

  fixture "c-root-$name"
  sed "s|\"Edit(\*\*/$spath)\"|\"Edit(/$path)\"|" \
    "$root/.claude/settings.json" \
    > "$tmp/c-root-$name/.claude/settings.json"
  expect_fail "Claude Code with a root-only rule for $path" \
    "c-root-$name" "**/$name is missing from: .claude/settings.json"

  # OpenCode: same two cases.
  res=${path%\*\*}
  [ "$res" = "$path" ] || res=$res*
  sres=$(printf '%s' "$res" | sed 's/[.*]/\\&/g')
  fixture "o-gone-$name"
  grep -Fv "\"resource\": \"**/$res\"" "$root/.opencode/opencode.jsonc" \
    > "$tmp/o-gone-$name/.opencode/opencode.jsonc"
  expect_fail "OpenCode without the any-depth rule for $path" \
    "o-gone-$name" "**/$name is missing from: .opencode/opencode.jsonc"

  fixture "o-root-$name"
  sed "s|\"resource\": \"\*\*/$sres\"|\"resource\": \"$res\"|" \
    "$root/.opencode/opencode.jsonc" \
    > "$tmp/o-root-$name/.opencode/opencode.jsonc"
  expect_fail "OpenCode with a root-only rule for $path" \
    "o-root-$name" "**/$name is missing from: .opencode/opencode.jsonc"
done

# Every other path stays strict.
fixture c-other
grep -Fv '"Edit(/.devsecops/**)"' "$root/.claude/settings.json" \
  > "$tmp/c-other/.claude/settings.json"
expect_fail 'Claude Code without the .devsecops rule' c-other \
  '.devsecops is missing from: .claude/settings.json'

fixture c-other-nested
sed 's|"Edit(/.devsecops/\*\*)"|"Edit(**/.devsecops/**)"|' \
  "$root/.claude/settings.json" > "$tmp/c-other-nested/.claude/settings.json"
expect_fail 'Claude Code with a nested rule where only the root is allowed' \
  c-other-nested '.devsecops is missing from: .claude/settings.json'

fixture o-other
grep -Fv '"resource": ".devsecops/*"' "$root/.opencode/opencode.jsonc" \
  > "$tmp/o-other/.opencode/opencode.jsonc"
expect_fail 'OpenCode without the .devsecops rule' o-other \
  '.devsecops is missing from: .opencode/opencode.jsonc'

fixture o-other-nested
sed 's|"resource": ".devsecops/\*"|"resource": "**/.devsecops/*"|' \
  "$root/.opencode/opencode.jsonc" \
  > "$tmp/o-other-nested/.opencode/opencode.jsonc"
expect_fail 'OpenCode with a nested rule where only the root is allowed' \
  o-other-nested '.devsecops is missing from: .opencode/opencode.jsonc'

# Both tools deny the GitHub comment and review commands (R-024).
for cmd in 'gh issue comment *' 'gh pr comment *' 'gh pr review *' \
  'gh api */comments*' 'gh api */reviews*' \
  'python *' 'python3 *' 'perl -e *' 'perl -i*' 'perl -pi*' 'ruby -e *' \
  'node -e *' 'sed -i*' 'sed * -i*' 'sed --in-place*' 'tee *'; do
  tag=$(printf '%s' "$cmd" | od -An -tx1 | tr -d ' \n')
  fixture "c-gh-$tag"
  grep -Fv "\"Bash($cmd)\"" "$root/.claude/settings.json" \
    > "$tmp/c-gh-$tag/.claude/settings.json"
  expect_fail "Claude Code without the deny rule for $cmd" "c-gh-$tag" \
    "missing Claude Code deny rule: \"Bash($cmd)\""

  fixture "o-gh-$tag"
  grep -Fv "\"resource\": \"$cmd\"" "$root/.opencode/opencode.jsonc" \
    > "$tmp/o-gh-$tag/.opencode/opencode.jsonc"
  expect_fail "OpenCode without the deny rule for $cmd" "o-gh-$tag" \
    'missing rule in'
done

# The protected list comes from the guard array, never from the test.
if grep -Fq 'allowed_signers' "$parity"; then
  miss 'the parity test holds a list of protected paths of its own'
else
  pass 'the parity test holds no list of protected paths of its own'
fi

# A path added to the guard array only: the test names it and every file
# that lacks it.
fixture g-added
sed 's|^  allowed_signers$|&\n  new-protected/|' \
  "$root/.devsecops/steps/guard.sh" \
  > "$tmp/g-added/.devsecops/steps/guard.sh"
expect_fail 'a path added to the guard array only' g-added \
  'new-protected'
for file in .claude/settings.json .opencode/opencode.jsonc AGENTS.md \
  .github/CODEOWNERS docs/runbooks/antigravity-cli.md; do
  if grep -F 'new-protected' "$tmp/out" | grep -Fq -- "$file"; then
    pass "the failure names $file"
  else
    miss "the failure names $file"
    sed 's/^/    /' "$tmp/out"
  fi
done

# A guard path that only one file lacks names that file alone.
fixture g-codeowners
grep -Fv '/LICENSE ' "$root/.github/CODEOWNERS" \
  > "$tmp/g-codeowners/.github/CODEOWNERS"
expect_fail 'CODEOWNERS without LICENSE' g-codeowners \
  'LICENSE is missing from: .github/CODEOWNERS'

fixture g-agents
grep -Fv "\`LICENSE\`" "$root/AGENTS.md" > "$tmp/g-agents/AGENTS.md"
expect_fail 'AGENTS.md without the protected paths of the guard' g-agents \
  'is missing from: AGENTS.md'

for role in spec-architect architecture-auditor tdd-test-engineer \
  go-implementer; do
  fixture "a-gone-$role"
  rm "$tmp/a-gone-$role/.agents/agents/$role.md"
  expect_fail "Antigravity CLI without the role $role" "a-gone-$role" \
    'Antigravity CLI roles do not match'

  fixture "a-desc-$role"
  sed 's|^description: .*|description: Changed.|' \
    "$root/.agents/agents/$role.md" \
    > "$tmp/a-desc-$role/.agents/agents/$role.md"
  expect_fail "Antigravity CLI with another description for $role" \
    "a-desc-$role" "$role has different descriptions in .agents/agents"

  fixture "a-body-$role"
  printf 'An extra line.\n' >> "$tmp/a-body-$role/.agents/agents/$role.md"
  expect_fail "Antigravity CLI with another body for $role" \
    "a-body-$role" "$role has different instructions in .agents/agents"

  fixture "a-tool-$role"
  sed 's|^  - read_file$|  - read_file\n  - web_search|' \
    "$root/.agents/agents/$role.md" \
    > "$tmp/a-tool-$role/.agents/agents/$role.md"
  expect_fail "Antigravity CLI with an extra tool for $role" \
    "a-tool-$role" "$role has other tools in .agents/agents"
done

# AGENTS.md is cut at 24,000 bytes by the CLI, with no warning.
fixture agents-big
head -c 24001 /dev/zero | tr '\0' 'x' >> "$tmp/agents-big/AGENTS.md"
expect_fail 'AGENTS.md over 24000 bytes' agents-big 'over the 24000'

# The runbook block holds every deny rule and one ask rule per guard path.
fixture r-nodeny
grep -Fv 'command(regex:tee[[:space:]].*)' \
  "$root/docs/runbooks/antigravity-cli.md" \
  > "$tmp/r-nodeny/docs/runbooks/antigravity-cli.md"
expect_fail 'the runbook block without the tee deny rule' r-nodeny \
  'missing Antigravity deny rule: command(regex:tee'

fixture r-noask
grep -Fv '"write_file(<repo>/.devsecops)"' \
  "$root/docs/runbooks/antigravity-cli.md" \
  > "$tmp/r-noask/docs/runbooks/antigravity-cli.md"
expect_fail 'the runbook block without the .devsecops ask rule' r-noask \
  '.devsecops is missing from: docs/runbooks/antigravity-cli.md'

fixture r-noagents
grep -Fv '"write_file(<repo>/.agents)"' \
  "$root/docs/runbooks/antigravity-cli.md" \
  > "$tmp/r-noagents/docs/runbooks/antigravity-cli.md"
expect_fail 'the runbook block without the .agents ask rule' r-noagents \
  '.agents is missing from: docs/runbooks/antigravity-cli.md'

fixture g-agents-dir
grep -Fv ':(glob)**/.agents/**' "$root/.devsecops/steps/guard.sh" \
  > "$tmp/g-agents-dir/.devsecops/steps/guard.sh"
expect_fail 'the guard without .agents while the files protect it' \
  g-agents-dir '.agents is in'

printf '\n%d test(s), %d failure(s)\n' "$total" "$failures"
[ "$failures" -eq 0 ]
