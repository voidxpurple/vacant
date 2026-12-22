#!/bin/sh
# inputs: hooks/pre-commit hooks/pre-push .devsecops/steps/guard.sh config/commit-scopes.txt
# Self-tests for hooks/pre-commit and hooks/pre-push.
# Every hook is exercised with one passing and one failing fixture graph;
# the fixture graph uses the real engine, so a failing step yields the
# runner's real non-zero exit code. Real git operations then confirm that
# the failing hooks block the commit and the push.
set -u
LC_ALL=C
export LC_ALL

root=$(CDPATH='' cd -- "$(dirname -- "$0")/../.." && pwd) || exit 1
tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-pipeline-hooks.XXXXXX") || exit 1
trap 'rm -rf "$tmp"' EXIT HUP INT TERM

failures=0
total=0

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

assert_file() {
  name=$1
  path=$2
  expected=$3
  if [ -f "$path" ]; then
    actual=$(cat "$path")
  else
    actual='<missing>'
  fi
  check "$name" "$actual" "$expected"
}

assert_contains() {
  name=$1
  haystack=$2
  needle=$3
  total=$((total + 1))
  case $haystack in
    *"$needle"*)
      printf '[ OK ] %s\n' "$name"
      ;;
    *)
      printf '[FAIL] %s: missing %s\n' "$name" "$needle"
      failures=$((failures + 1))
      ;;
  esac
}

# Build a throw-away repository with the real hooks and engine. install(1)
# sets the executable bit git requires; no agent command changes a mode
# inside this repository's hooks/ directory.
work=$tmp/work
mkdir -p "$work/hooks" "$work/.devsecops/steps" "$work/config" "$tmp/gitconfig" ||
  exit 1
git init -q "$work" || exit 1
for name in commit-msg pre-commit pre-push; do
  if [ ! -f "$root/hooks/$name" ]; then
    printf '[FAIL] hooks/%s does not exist\n' "$name"
    exit 1
  fi
  install -m 755 "$root/hooks/$name" "$work/hooks/$name" || exit 1
done
install -m 755 "$root/.devsecops/steps/guard.sh" \
  "$work/.devsecops/steps/guard.sh" || exit 1
for name in logging.sh engine.sh; do
  install -m 644 "$root/.devsecops/$name" "$work/.devsecops/$name" || exit 1
done
install -m 644 "$root/config/commit-scopes.txt" \
  "$work/config/commit-scopes.txt" || exit 1

cat > "$tmp/runner.sh" <<'RUNNER'
#!/usr/bin/env bash
# Fixture runner: real engine and one step that passes or fails. It records
# the mode and working directory so the hooks can be checked directly.
set -u -o pipefail
MODE=${1:-}
case $MODE in
  pre-commit | pre-push | ci) ;;
  *)
    printf 'usage: fixture <pre-commit|pre-push|ci>\n' >&2
    exit 2
    ;;
esac
SCRIPT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
PROJECT_ROOT=$(cd "$SCRIPT_DIR/.." && pwd)
export PROJECT_ROOT
export RUNNER_MODE=$MODE
if [[ -n ${FIXTURE_MODE_FILE:-} ]]; then
  printf '%s\n' "$MODE" > "$FIXTURE_MODE_FILE"
fi
if [[ -n ${FIXTURE_PWD_FILE:-} ]]; then
  printf '%s\n' "$PWD" > "$FIXTURE_PWD_FILE"
fi
# shellcheck source=logging.sh
source "$SCRIPT_DIR/logging.sh"
# shellcheck source=engine.sh
source "$SCRIPT_DIR/engine.sh"
if [[ ${FIXTURE_RESULT:-pass} == pass ]]; then
  engine_add_step fixture 'Fixture pass' '' "$SCRIPT_DIR/fixture-pass.sh"
else
  engine_add_step fixture 'Fixture fail' '' "$SCRIPT_DIR/fixture-fail.sh"
fi
engine_run
exit $?
RUNNER
install -m 755 "$tmp/runner.sh" "$work/.devsecops/runner.sh" || exit 1

cat > "$work/.devsecops/fixture-pass.sh" <<'STEP'
#!/usr/bin/env bash
exit 0
STEP
cat > "$work/.devsecops/fixture-fail.sh" <<'STEP'
#!/usr/bin/env bash
printf 'fixture failure\n' >&2
exit 1
STEP

# Direct invocation: each hook must call its own mode and propagate the
# runner's exit code, from the repository root.
for hook_name in pre-commit pre-push; do
  for result in pass fail; do
    mode_file=$tmp/$hook_name-$result.mode
    pwd_file=$tmp/$hook_name-$result.pwd
    logfile=$tmp/$hook_name-$result.log
    rm -f "$mode_file" "$pwd_file"
    (
      cd "$work" || exit 1
      FIXTURE_RESULT=$result FIXTURE_MODE_FILE=$mode_file \
        FIXTURE_PWD_FILE=$pwd_file "./hooks/$hook_name"
    ) >"$logfile" 2>&1
    rc=$?
    expected_rc=0
    [ "$result" = fail ] && expected_rc=1
    check "$hook_name with $result graph exits $expected_rc" \
      "$rc" "$expected_rc"
    assert_file "$hook_name uses mode $hook_name" "$mode_file" "$hook_name"
    assert_file "$hook_name runs from the repo root" "$pwd_file" "$work"
    if [ "$result" = pass ]; then
      assert_contains "$hook_name with pass graph reports OK" \
        "$(cat "$logfile")" '[ OK ] Fixture pass'
    else
      assert_contains "$hook_name with fail graph reports FAIL" \
        "$(cat "$logfile")" '[FAIL] Fixture fail: exit 1'
    fi
  done
done

# Real git operations. core.hooksPath is supplied through the environment
# so the agent never changes this repository's git configuration.
printf '[core]\n\thooksPath = hooks\n' > "$tmp/gitconfig/config"
GIT_CONFIG_GLOBAL=$tmp/gitconfig/config
export GIT_CONFIG_GLOBAL
hooks_path=$(git -C "$work" config --get core.hooksPath) || exit 1
check 'core.hooksPath points at hooks' "$hooks_path" 'hooks'
git -C "$work" config user.email test@example.com || exit 1
git -C "$work" config user.name Test || exit 1

commit_mode=$tmp/commit.mode
commit_pwd=$tmp/commit.pwd
printf 'first\n' > "$work/file.txt"
git -C "$work" add file.txt || exit 1

FIXTURE_RESULT=pass FIXTURE_MODE_FILE=$commit_mode \
  FIXTURE_PWD_FILE=$commit_pwd git -C "$work" commit \
  -m 'wip(cli): bad message' >"$tmp/invalid-message.log" 2>&1
rc=$?
check 'commit-msg rejects an invalid message' "$rc" '1'
assert_contains 'commit-msg hook is active' \
  "$(cat "$tmp/invalid-message.log")" '[FAIL] commit-msg: unknown type: wip'

FIXTURE_RESULT=pass FIXTURE_MODE_FILE=$commit_mode \
  FIXTURE_PWD_FILE=$commit_pwd git -C "$work" commit \
  -m 'feat(hooks): add git hooks' >"$tmp/commit-pass.log" 2>&1
rc=$?
check 'commit with a passing graph succeeds' "$rc" '0'
assert_file 'pre-commit ran during commit' "$commit_mode" 'pre-commit'
assert_file 'pre-commit ran from the repo root' "$commit_pwd" "$work"
head_before=$(git -C "$work" rev-parse HEAD) || exit 1

printf 'second\n' > "$work/file.txt"
git -C "$work" add file.txt || exit 1
FIXTURE_RESULT=fail FIXTURE_MODE_FILE=$commit_mode \
  FIXTURE_PWD_FILE=$commit_pwd git -C "$work" commit \
  -m 'feat(hooks): second change' >"$tmp/commit-fail.log" 2>&1
rc=$?
check 'failing pre-commit blocks the commit' "$rc" '1'
head_after=$(git -C "$work" rev-parse HEAD) || exit 1
check 'blocked commit did not change HEAD' "$head_after" "$head_before"
assert_contains 'failing pre-commit reported FAIL' \
  "$(cat "$tmp/commit-fail.log")" '[FAIL] Fixture fail: exit 1'
git -C "$work" checkout -q HEAD -- file.txt || exit 1

git init -q --bare "$tmp/remote.git" || exit 1
git -C "$work" remote add origin "$tmp/remote.git" || exit 1
push_mode=$tmp/push.mode
FIXTURE_RESULT=pass FIXTURE_MODE_FILE=$push_mode \
  FIXTURE_PWD_FILE=$commit_pwd git -C "$work" push origin HEAD:refs/heads/main \
  >"$tmp/push-pass.log" 2>&1
rc=$?
check 'push with a passing graph succeeds' "$rc" '0'
assert_file 'pre-push ran during push' "$push_mode" 'pre-push'
remote_before=$(git -C "$tmp/remote.git" rev-parse refs/heads/main) || exit 1

printf 'third\n' > "$work/file.txt"
git -C "$work" add file.txt || exit 1
FIXTURE_RESULT=pass git -C "$work" commit \
  -m 'feat(hooks): third change' >"$tmp/commit-third.log" 2>&1
rc=$?
check 'third commit succeeds for the push test' "$rc" '0'

FIXTURE_RESULT=fail FIXTURE_MODE_FILE=$push_mode \
  FIXTURE_PWD_FILE=$commit_pwd git -C "$work" push origin HEAD:refs/heads/main \
  >"$tmp/push-fail.log" 2>&1
rc=$?
check 'failing pre-push blocks the push' "$rc" '1'
remote_after=$(git -C "$tmp/remote.git" rev-parse refs/heads/main) || exit 1
check 'blocked push did not change the remote' "$remote_after" "$remote_before"
assert_contains 'failing pre-push reported FAIL' \
  "$(cat "$tmp/push-fail.log")" '[FAIL] Fixture fail: exit 1'

printf '\n%d test(s), %d failure(s)\n' "$total" "$failures"
[ "$failures" -eq 0 ]
