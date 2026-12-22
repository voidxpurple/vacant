#!/usr/bin/env bash
# inputs: hooks/pre-push .devsecops/steps/guard.sh
# Self-tests for hooks/pre-push: refuse pushes with uncommitted changes to
# non-protected paths while allowing protected and ignored uncommitted files
# and leaving direct runner pre-push runs unaffected.
set -u
LC_ALL=C
export LC_ALL

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd) || exit 1
hook=$root/hooks/pre-push
guard=$root/.devsecops/steps/guard.sh
tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-pre-push-hook.XXXXXX") || exit 1
trap 'rm -rf "$tmp"' EXIT HUP INT TERM

failures=0
total=0

check() {
  local name=$1 actual=$2 expected=$3
  total=$((total + 1))
  if [[ $actual == "$expected" ]]; then
    printf '[ OK ] %s\n' "$name"
  else
    printf '[FAIL] %s: expected "%s", got "%s"\n' "$name" "$expected" "$actual"
    failures=$((failures + 1))
  fi
}

check_failure() {
  local name=$1 actual=$2
  total=$((total + 1))
  if ((actual != 0)); then
    printf '[ OK ] %s\n' "$name"
  else
    printf '[FAIL] %s: expected non-zero exit, got 0\n' "$name"
    failures=$((failures + 1))
  fi
}

assert_contains() {
  local name=$1 haystack=$2 needle=$3
  total=$((total + 1))
  if [[ $haystack == *"$needle"* ]]; then
    printf '[ OK ] %s\n' "$name"
  else
    printf '[FAIL] %s: missing %s\n' "$name" "$needle"
    printf '%s\n' "$haystack" | sed 's/^/    /' >&2
    failures=$((failures + 1))
  fi
}

assert_not_contains() {
  local name=$1 haystack=$2 needle=$3
  total=$((total + 1))
  if [[ $haystack != *"$needle"* ]]; then
    printf '[ OK ] %s\n' "$name"
  else
    printf '[FAIL] %s: unexpected %s\n' "$name" "$needle"
    failures=$((failures + 1))
  fi
}

mkdir -p "$tmp/gitconfig" || exit 1
printf '[core]\n\thooksPath = hooks\n' > "$tmp/gitconfig/config"

write_stub_runner() {
  local repo=$1
  cat > "$repo/.devsecops/runner.sh" <<'RUNNER'
#!/usr/bin/env bash
set -u -o pipefail
MODE=${1:-}
if [[ -n ${FIXTURE_RAN_FILE:-} ]]; then
  printf '%s\n' "$MODE" > "$FIXTURE_RAN_FILE"
fi
printf '[ OK ] Fixture runner (%s)\n' "$MODE"
exit 0
RUNNER
  chmod +x "$repo/.devsecops/runner.sh" || exit 1
}

# make_repo <name>: creates a repo with origin remote, real pre-push hook, real
# guard.sh, a stub runner, and one unpushed commit so git push invokes pre-push.
make_repo() {
  local name=$1 repo=$tmp/$1 remote=$tmp/$1-remote.git
  mkdir -p "$repo/hooks" "$repo/.devsecops/steps" \
    "$repo/specs/001-governance" "$repo/internal/app" || exit 1
  git init -q --initial-branch=main "$repo" || exit 1
  git init -q --bare "$remote" || exit 1
  git -C "$repo" config user.email test@example.com || exit 1
  git -C "$repo" config user.name Test || exit 1
  git -C "$repo" config commit.gpgsign false || exit 1
  git -C "$repo" remote add origin "$remote" || exit 1

  install -m 755 "$hook" "$repo/hooks/pre-push" || exit 1
  install -m 755 "$guard" "$repo/.devsecops/steps/guard.sh" || exit 1
  write_stub_runner "$repo"

  printf '*.log\nignored/\n' > "$repo/.gitignore"
  printf '# Fixture\n' > "$repo/README.md"
  printf '# Agents\n' > "$repo/AGENTS.md"
  printf '# Spec\n' > "$repo/specs/001-governance/spec.md"
  printf 'package app\n' > "$repo/internal/app/app.go"
  git -C "$repo" add -A || exit 1
  GIT_CONFIG_GLOBAL=/dev/null git -C "$repo" commit -q -m 'chore(repo): base' || exit 1
  GIT_CONFIG_GLOBAL=/dev/null git -C "$repo" push -q origin main || exit 1

  printf 'ready to push\n' >> "$repo/README.md"
  git -C "$repo" add README.md || exit 1
  GIT_CONFIG_GLOBAL=/dev/null git -C "$repo" commit -q -m 'docs(repo): update' || exit 1
}

run_push() {
  local name=$1 log=$2 ran=$3
  rm -f "$ran"
  GIT_CONFIG_GLOBAL="$tmp/gitconfig/config" FIXTURE_RAN_FILE="$ran" \
    git -C "$tmp/$name" push origin main >"$log" 2>&1
}

# 1. Modified unstaged non-protected file fails and names the file.
make_repo unstaged
before=$(git -C "$tmp/unstaged-remote.git" rev-parse refs/heads/main) || exit 1
printf 'dirty\n' >> "$tmp/unstaged/internal/app/app.go"
run_push unstaged "$tmp/unstaged.log" "$tmp/unstaged.ran"
rc=$?
check_failure 'unstaged non-protected change fails push' "$rc"
assert_contains 'unstaged failure names file' "$(cat "$tmp/unstaged.log")" \
  'internal/app/app.go'
check 'unstaged failure skips runner' \
  "$([[ -e $tmp/unstaged.ran ]] && printf yes || printf no)" 'no'
after=$(git -C "$tmp/unstaged-remote.git" rev-parse refs/heads/main) || exit 1
check 'unstaged failure keeps remote unchanged' "$after" "$before"

# 2. Staged non-protected file fails and names the file.
make_repo staged
before=$(git -C "$tmp/staged-remote.git" rev-parse refs/heads/main) || exit 1
printf 'package app\n' > "$tmp/staged/internal/app/staged.go"
git -C "$tmp/staged" add internal/app/staged.go || exit 1
run_push staged "$tmp/staged.log" "$tmp/staged.ran"
rc=$?
check_failure 'staged non-protected file fails push' "$rc"
assert_contains 'staged failure names file' "$(cat "$tmp/staged.log")" \
  'internal/app/staged.go'
check 'staged failure skips runner' \
  "$([[ -e $tmp/staged.ran ]] && printf yes || printf no)" 'no'
after=$(git -C "$tmp/staged-remote.git" rev-parse refs/heads/main) || exit 1
check 'staged failure keeps remote unchanged' "$after" "$before"

# 3. Untracked non-protected file in a new directory fails and names the file.
make_repo untracked
mkdir -p "$tmp/untracked/internal/newpkg" || exit 1
printf 'package newpkg\n' > "$tmp/untracked/internal/newpkg/new.go"
run_push untracked "$tmp/untracked.log" "$tmp/untracked.ran"
rc=$?
check_failure 'untracked non-protected file fails push' "$rc"
assert_contains 'untracked failure names file' "$(cat "$tmp/untracked.log")" \
  'internal/newpkg/new.go'
check 'untracked failure skips runner' \
  "$([[ -e $tmp/untracked.ran ]] && printf yes || printf no)" 'no'

# 4. Protected file renamed to an unprotected path (staged and unstaged).
make_repo rename-staged
before=$(git -C "$tmp/rename-staged-remote.git" rev-parse refs/heads/main) || exit 1
git -C "$tmp/rename-staged" mv AGENTS.md notes.md || exit 1
run_push rename-staged "$tmp/rename-staged.log" "$tmp/rename-staged.ran"
rc=$?
check_failure 'staged rename from protected to unprotected fails push' "$rc"
assert_contains 'staged rename names new unprotected path' \
  "$(cat "$tmp/rename-staged.log")" 'notes.md'
check 'staged rename skips runner' \
  "$([[ -e $tmp/rename-staged.ran ]] && printf yes || printf no)" 'no'
after=$(git -C "$tmp/rename-staged-remote.git" rev-parse refs/heads/main) || exit 1
check 'staged rename keeps remote unchanged' "$after" "$before"

make_repo rename-unstaged
mv "$tmp/rename-unstaged/AGENTS.md" "$tmp/rename-unstaged/notes-unstaged.md" || exit 1
run_push rename-unstaged "$tmp/rename-unstaged.log" "$tmp/rename-unstaged.ran"
rc=$?
check_failure 'unstaged rename from protected to unprotected fails push' "$rc"
assert_contains 'unstaged rename names new unprotected path' \
  "$(cat "$tmp/rename-unstaged.log")" 'notes-unstaged.md'
check 'unstaged rename skips runner' \
  "$([[ -e $tmp/rename-unstaged.ran ]] && printf yes || printf no)" 'no'

# 5. Multiple uncommitted non-protected files are all named.
make_repo multi
printf 'dirty\n' >> "$tmp/multi/internal/app/app.go"
printf 'staged\n' > "$tmp/multi/staged.txt"
git -C "$tmp/multi" add staged.txt || exit 1
printf 'untracked\n' > "$tmp/multi/untracked.txt"
run_push multi "$tmp/multi.log" "$tmp/multi.ran"
rc=$?
check_failure 'multiple uncommitted files fail push' "$rc"
assert_contains 'multi names modified file' "$(cat "$tmp/multi.log")" \
  'internal/app/app.go'
assert_contains 'multi names staged file' "$(cat "$tmp/multi.log")" 'staged.txt'
assert_contains 'multi names untracked file' "$(cat "$tmp/multi.log")" \
  'untracked.txt'

# 6. Only protected and ignored files uncommitted: push passes.
make_repo protected-only
head_commit=$(git -C "$tmp/protected-only" rev-parse HEAD) || exit 1
printf 'proposal\n' >> "$tmp/protected-only/specs/001-governance/spec.md"
printf 'staged proposal\n' >> "$tmp/protected-only/AGENTS.md"
git -C "$tmp/protected-only" add AGENTS.md || exit 1
mkdir -p "$tmp/protected-only/internal/app/.claude" \
  "$tmp/protected-only/ignored" || exit 1
printf 'nested\n' > "$tmp/protected-only/internal/app/CLAUDE.md"
printf '{}\n' > "$tmp/protected-only/internal/app/.claude/settings.json"
printf 'log\n' > "$tmp/protected-only/debug.log"
printf 'artifact\n' > "$tmp/protected-only/ignored/out.txt"
run_push protected-only "$tmp/protected-only.log" "$tmp/protected-only.ran"
rc=$?
check 'protected and ignored uncommitted files allow push' "$rc" '0'
check 'allowed push ran runner in pre-push mode' \
  "$(cat "$tmp/protected-only.ran" 2>/dev/null || true)" 'pre-push'
after=$(git -C "$tmp/protected-only-remote.git" rev-parse refs/heads/main) || exit 1
check 'allowed push updated remote' "$after" "$head_commit"

# 7. Mix of protected, ignored and one non-protected file: names only non-protected.
make_repo mixed
printf 'proposal\n' >> "$tmp/mixed/specs/001-governance/spec.md"
printf 'log\n' > "$tmp/mixed/debug.log"
printf 'unprotected\n' > "$tmp/mixed/extra.txt"
run_push mixed "$tmp/mixed.log" "$tmp/mixed.ran"
rc=$?
check_failure 'mixed dirty tree fails push' "$rc"
assert_contains 'mixed names unprotected file' "$(cat "$tmp/mixed.log")" \
  'extra.txt'
assert_not_contains 'mixed does not blame protected file' \
  "$(cat "$tmp/mixed.log")" 'specs/001-governance/spec.md'
assert_not_contains 'mixed does not blame ignored file' \
  "$(cat "$tmp/mixed.log")" 'debug.log'

# 8. Running the runner by hand in pre-push mode on the same dirty tree passes.
out=$(
  cd "$tmp/mixed" &&
    FIXTURE_RAN_FILE="$tmp/mixed-direct.ran" .devsecops/runner.sh pre-push 2>&1
)
rc=$?
check 'direct runner pre-push passes on dirty tree' "$rc" '0'
check 'direct runner ran in pre-push mode' \
  "$(cat "$tmp/mixed-direct.ran" 2>/dev/null || true)" 'pre-push'

# 9. Hook takes the protected list from guard.sh --list-protected.
make_repo custom-list
cat > "$tmp/custom-list/.devsecops/steps/guard.sh" <<'GUARD'
#!/usr/bin/env bash
set -u
if [[ ${1:-} == --list-protected ]]; then
  printf 'custom-protected.txt\n'
  exit 0
fi
exit 0
GUARD
git -C "$tmp/custom-list" add .devsecops/steps/guard.sh || exit 1
GIT_CONFIG_GLOBAL=/dev/null git -C "$tmp/custom-list" commit -q \
  -m 'chore(repo): custom guard list' || exit 1
printf 'allowed\n' > "$tmp/custom-list/custom-protected.txt"
run_push custom-list "$tmp/custom-list.log" "$tmp/custom-list.ran"
check 'hook uses guard.sh --list-protected output' "$?" '0'

printf 'ready to push again\n' >> "$tmp/custom-list/README.md"
git -C "$tmp/custom-list" add README.md || exit 1
GIT_CONFIG_GLOBAL=/dev/null git -C "$tmp/custom-list" commit -q \
  -m 'docs(repo): second update' || exit 1
printf 'now unprotected\n' >> "$tmp/custom-list/AGENTS.md"
run_push custom-list "$tmp/custom-list-refuse.log" "$tmp/custom-list-refuse.ran"
rc=$?
check_failure 'hook rejects path absent from guard.sh --list-protected' "$rc"
assert_contains 'hook names path absent from custom list' \
  "$(cat "$tmp/custom-list-refuse.log")" 'AGENTS.md'

# 10. Refuse push when guard.sh fails, prints nothing, or is missing.
make_repo list-fails
cat > "$tmp/list-fails/.devsecops/steps/guard.sh" <<'GUARD'
#!/usr/bin/env bash
set -u
exit 1
GUARD
run_push list-fails "$tmp/list-fails.log" "$tmp/list-fails.ran"
rc=$?
check_failure 'failing list-protected refuses push' "$rc"
check 'failing list-protected skips runner' \
  "$([[ -e $tmp/list-fails.ran ]] && printf yes || printf no)" 'no'

make_repo list-empty
cat > "$tmp/list-empty/.devsecops/steps/guard.sh" <<'GUARD'
#!/usr/bin/env bash
set -u
exit 0
GUARD
run_push list-empty "$tmp/list-empty.log" "$tmp/list-empty.ran"
rc=$?
check_failure 'empty list-protected refuses push' "$rc"
check 'empty list-protected skips runner' \
  "$([[ -e $tmp/list-empty.ran ]] && printf yes || printf no)" 'no'

make_repo list-missing
rm "$tmp/list-missing/.devsecops/steps/guard.sh"
run_push list-missing "$tmp/list-missing.log" "$tmp/list-missing.ran"
rc=$?
check_failure 'missing guard.sh refuses push' "$rc"
check 'missing guard.sh skips runner' \
  "$([[ -e $tmp/list-missing.ran ]] && printf yes || printf no)" 'no'

# 11. Refuse push when any git command of the check fails.
real_git=$(command -v git) || exit 1
make_repo git-failures
for fail_mode in rev-parse diff-cached diff ls-files hash-object; do
  shim_dir=$tmp/shim-$fail_mode
  mkdir -p "$shim_dir" || exit 1
  cat > "$shim_dir/git" <<SHIM
#!/usr/bin/env bash
set -u
fail_mode='$fail_mode'
real_git='$real_git'
if [[ \$fail_mode == rev-parse && " \$* " == *" rev-parse "* ]]; then
  exit 128
fi
if [[ \$fail_mode == diff-cached && " \$* " == *" diff --cached "* ]]; then
  exit 128
fi
if [[ \$fail_mode == diff && " \$* " == *" diff "* && " \$* " != *" --cached "* ]]; then
  exit 128
fi
if [[ \$fail_mode == ls-files && " \$* " == *" ls-files "* ]]; then
  exit 128
fi
if [[ \$fail_mode == hash-object && " \$* " == *" rev-parse --verify --quiet HEAD"* ]]; then
  exit 1
fi
if [[ \$fail_mode == hash-object && " \$* " == *" hash-object "* ]]; then
  exit 128
fi
exec "\$real_git" "\$@"
SHIM
  chmod +x "$shim_dir/git" || exit 1
  rm -f "$tmp/git-fail-$fail_mode.ran"
  (
    cd "$tmp/git-failures" || exit 1
    PATH="$shim_dir:$PATH" FIXTURE_RAN_FILE="$tmp/git-fail-$fail_mode.ran" \
      ./hooks/pre-push >"$tmp/git-fail-$fail_mode.log" 2>&1
  )
  rc=$?
  check_failure "failing git ($fail_mode) refuses hook" "$rc"
  check "failing git ($fail_mode) skips runner" \
    "$([[ -e $tmp/git-fail-$fail_mode.ran ]] && printf yes || printf no)" 'no'
done

printf '\n%d test(s), %d failure(s)\n' "$total" "$failures"
((failures == 0))
