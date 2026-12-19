#!/bin/sh
# inputs: hooks/post-commit
# Self-tests for hooks/post-commit with a fixture guard: a passing and a
# failing graph, three commits where only the second is bad, and a
# missing guard step.
set -u
LC_ALL=C
export LC_ALL

root=$(CDPATH='' cd -- "$(dirname -- "$0")/../.." && pwd) || exit 1
tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-post-commit.XXXXXX") || exit 1
trap 'rm -rf "$tmp"' EXIT HUP INT TERM

failures=0
total=0

assert_contains() {
  name=$1
  haystack=$2
  needle=$3
  total=$((total + 1))
  case $haystack in
    *"$needle"*) printf '[ OK ] %s\n' "$name" ;;
    *)
      printf '[FAIL] %s: missing %s\n' "$name" "$needle"
      failures=$((failures + 1))
      ;;
  esac
}

assert_lacks() {
  name=$1
  haystack=$2
  needle=$3
  total=$((total + 1))
  case $haystack in
    *"$needle"*)
      printf '[FAIL] %s: unexpected %s\n' "$name" "$needle"
      failures=$((failures + 1))
      ;;
    *) printf '[ OK ] %s\n' "$name" ;;
  esac
}

check() {
  name=$1
  actual=$2
  expected=$3
  total=$((total + 1))
  if [ "$actual" = "$expected" ]; then
    printf '[ OK ] %s\n' "$name"
  else
    printf '[FAIL] %s: expected %s, got %s\n' "$name" "$expected" "$actual"
    failures=$((failures + 1))
  fi
}

work=$tmp/work
mkdir -p "$work/hooks" "$work/.devsecops/steps" "$tmp/gitconfig" || exit 1
git init -q "$work" || exit 1
install -m 755 "$root/hooks/post-commit" "$work/hooks/post-commit" || exit 1
printf '[core]\n\thooksPath = hooks\n' > "$tmp/gitconfig/config"
GIT_CONFIG_GLOBAL=$tmp/gitconfig/config
export GIT_CONFIG_GLOBAL
git -C "$work" config user.email test@example.com || exit 1
git -C "$work" config user.name Test || exit 1

# Fixture guard: fails when the commit touches a file named protected.txt.
cat > "$work/.devsecops/steps/guard.sh" <<'GUARD'
#!/usr/bin/env bash
if git diff --name-only "$GUARD_BASE" HEAD | grep -qx protected.txt; then
  printf 'guard: unsigned commit touches protected.txt\n' >&2
  exit 1
fi
exit 0
GUARD

commit_file() {
  printf '%s\n' "$2" > "$work/$1"
  git -C "$work" add "$1" || exit 1
  git -C "$work" commit -q -m "feat(hooks): change $1 $3" 2>&1
}

# Direct invocation: the hook never exits non-zero.
out=$(cd "$work" && ./hooks/post-commit 2>&1)
check 'hook exits 0 on a repository without commits' "$?" '0'

# Three commits, only the second is bad.
out1=$(commit_file a.txt one first)
out2=$(commit_file protected.txt two second)
bad=$(git -C "$work" rev-parse --short HEAD)
check 'failing commit still succeeds' "$(git -C "$work" log --oneline | wc -l | tr -d ' ')" '2'
assert_lacks 'passing commit prints no failure' "$out1" '[FAIL] post-commit'
assert_contains 'failing commit prints the failure' "$out2" \
  '[FAIL] post-commit: commit '"$bad"' failed the guard'
assert_contains 'failure names the path' "$out2" 'protected.txt'
assert_contains 'failure names the fix' "$out2" 'maintainer commits them signed'
out3=$(commit_file b.txt three third)
assert_lacks 'third commit prints no failure' "$out3" '[FAIL] post-commit'

# Missing guard step: says so and does not crash.
rm "$work/.devsecops/steps/guard.sh"
out=$(cd "$work" && ./hooks/post-commit 2>&1)
check 'missing guard exits 0' "$?" '0'
assert_contains 'missing guard is reported' "$out" 'guard step not found'

printf '\n%d test(s), %d failure(s)\n' "$total" "$failures"
[ "$failures" -eq 0 ]
