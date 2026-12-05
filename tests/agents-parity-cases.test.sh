#!/bin/sh
# Failure cases of tests/agents-parity.test.sh, run on copies of the agent
# settings. R-023 protects AGENTS.md, CLAUDE.md, .claude/ and .opencode/ at
# any depth, so both tools need the "**/" rule; every other path stays exact.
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
  cp -R "$root/.claude" "$root/.opencode" "$dir/" || exit 1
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

for path in AGENTS.md CLAUDE.md '.claude/**' '.opencode/**'; do
  name=${path%/\*\*}
  spath=$(printf '%s' "$path" | sed 's/[.*]/\\&/g')
  # Claude Code: the "**/" rule is missing, or only the root rule is left.
  fixture "c-gone-$name"
  grep -Fv "\"Edit(**/$path)\"" "$root/.claude/settings.json" \
    > "$tmp/c-gone-$name/.claude/settings.json"
  expect_fail "Claude Code without the any-depth rule for $path" \
    "c-gone-$name" "any depth (**/ form): \"Edit(**/$path)\""

  fixture "c-root-$name"
  sed "s|\"Edit(\*\*/$spath)\"|\"Edit(/$path)\"|" \
    "$root/.claude/settings.json" \
    > "$tmp/c-root-$name/.claude/settings.json"
  expect_fail "Claude Code with a root-only rule for $path" \
    "c-root-$name" "any depth (**/ form): \"Edit(**/$path)\""

  # OpenCode: same two cases.
  res=${path%\*\*}
  [ "$res" = "$path" ] || res=$res*
  sres=$(printf '%s' "$res" | sed 's/[.*]/\\&/g')
  fixture "o-gone-$name"
  grep -Fv "\"resource\": \"**/$res\"" "$root/.opencode/opencode.jsonc" \
    > "$tmp/o-gone-$name/.opencode/opencode.jsonc"
  expect_fail "OpenCode without the any-depth rule for $path" \
    "o-gone-$name" "OpenCode ask rule at any depth (**/ form)"

  fixture "o-root-$name"
  sed "s|\"resource\": \"\*\*/$sres\"|\"resource\": \"$res\"|" \
    "$root/.opencode/opencode.jsonc" \
    > "$tmp/o-root-$name/.opencode/opencode.jsonc"
  expect_fail "OpenCode with a root-only rule for $path" \
    "o-root-$name" "OpenCode ask rule at any depth (**/ form)"
done

# Every other path stays strict.
fixture c-other
grep -Fv '"Edit(/.devsecops/**)"' "$root/.claude/settings.json" \
  > "$tmp/c-other/.claude/settings.json"
expect_fail 'Claude Code without the .devsecops rule' c-other \
  'missing Claude Code ask rule: "Edit(/.devsecops/**)"'

fixture c-other-nested
sed 's|"Edit(/.devsecops/\*\*)"|"Edit(**/.devsecops/**)"|' \
  "$root/.claude/settings.json" > "$tmp/c-other-nested/.claude/settings.json"
expect_fail 'Claude Code with a nested rule where only the root is allowed' \
  c-other-nested 'missing Claude Code ask rule: "Edit(/.devsecops/**)"'

fixture o-other
grep -Fv '"resource": ".devsecops/*"' "$root/.opencode/opencode.jsonc" \
  > "$tmp/o-other/.opencode/opencode.jsonc"
expect_fail 'OpenCode without the .devsecops rule' o-other \
  'missing rule in'

fixture o-other-nested
sed 's|"resource": ".devsecops/\*"|"resource": "**/.devsecops/*"|' \
  "$root/.opencode/opencode.jsonc" \
  > "$tmp/o-other-nested/.opencode/opencode.jsonc"
expect_fail 'OpenCode with a nested rule where only the root is allowed' \
  o-other-nested 'missing rule in'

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

printf '\n%d test(s), %d failure(s)\n' "$total" "$failures"
[ "$failures" -eq 0 ]
