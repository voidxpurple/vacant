#!/usr/bin/env bash
# inputs: .devsecops/steps/guard.sh allowed_signers
# Self-tests for the guard step: protected changes need an allowed signature.
# Signing keys are generated inside the fixture; no owner private key is read.
set -u
LC_ALL=C
export LC_ALL

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd) || exit 1
step=$root/.devsecops/steps/guard.sh
allowed=$root/allowed_signers
tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-guard.XXXXXX") || exit 1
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
  if [ "$actual" -ne 0 ]; then
    printf '[ OK ] %s\n' "$name"
  else
    printf '[FAIL] %s: expected a non-zero exit, got 0\n' "$name"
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

check 'guard step exists' \
  "$([[ -f $step ]] && printf yes || printf no)" yes
check 'allowed_signers exists' \
  "$([[ -f $allowed ]] && printf yes || printf no)" yes
if [[ -f $allowed ]]; then
  check 'allowed_signers uses the owner principal' \
    "$(awk 'NR == 1 { print $1 }' "$allowed")" \
    '22007659+danpamine@users.noreply.github.com'
  check 'allowed_signers lists the second signer' \
    "$(awk 'NR == 2 { print $1 }' "$allowed")" \
    '175569928+laporeon@users.noreply.github.com'
  check 'allowed_signers has one line per signer' \
    "$(wc -l < "$allowed" | tr -d ' ')" '2'
  check 'allowed_signers has no blank line' \
    "$(grep -c '^$' "$allowed")" '0'
  assert_not_contains 'allowed_signers has no private key marker' \
    "$(cat "$allowed")" 'PRIVATE KEY'
fi

key_a=$tmp/allowed
key_b=$tmp/other
ssh-keygen -q -t ed25519 -N '' -C 'signer@example.com' -f "$key_a" \
  >/dev/null 2>&1 || exit 1
ssh-keygen -q -t ed25519 -N '' -C 'other@example.com' -f "$key_b" \
  >/dev/null 2>&1 || exit 1

if [[ -f $step ]]; then
  derived=$("$step" --signer-key "$key_a.pub" 2>"$tmp/derive.err")
  rc=$?
  check 'signer key helper exits 0' "$rc" '0'
  expected="signer@example.com ssh-ed25519 $(awk '{print $2}' "$key_a.pub")"
  check 'signer key helper builds the allowed_signers line' \
    "$derived" "$expected"
  check 'signer key helper emits three fields' \
    "$(awk '{ print NF }' <<< "$derived")" '3'

  printf '%s\n' '-----BEGIN OPENSSH PRIVATE KEY-----' 'not-a-key' \
    > "$tmp/private"
  derived=$(bash "$step" --signer-key "$tmp/private" 2>"$tmp/private.err")
  rc=$?
  check_failure 'signer key helper rejects a private key' "$rc"
  assert_contains 'private key rejection explains the rule' \
    "$(cat "$tmp/private.err")" 'public key'
  assert_not_contains 'private key body is never emitted' "$derived" \
    'PRIVATE KEY'
fi

make_repo() {
  local dir=$1
  mkdir -p "$dir" || exit 1
  git init -q "$dir" || exit 1
  git -C "$dir" config user.email test@example.com || exit 1
  git -C "$dir" config user.name Test || exit 1
  printf '# Fixture\n\nBase.\n' > "$dir/README.md" || exit 1
  bash "$step" --signer-key "$key_a.pub" > "$dir/allowed_signers" || exit 1
  git -C "$dir" add README.md allowed_signers || exit 1
  GIT_CONFIG_GLOBAL=/dev/null git -C "$dir" commit -q -m 'chore(repo): base' \
    || exit 1
  git -C "$dir" rev-parse HEAD
}

make_repo_with_signers() {
  make_repo "$1"
}

commit_signer_change() {
  local dir=$1 signer=$2
  bash "$step" --signer-key "$key_b.pub" >> "$dir/allowed_signers" || exit 1
  git -C "$dir" add allowed_signers || exit 1
  GIT_CONFIG_GLOBAL=/dev/null git -C "$dir" -c gpg.format=ssh \
    -c user.signingkey="$signer" commit -q -S \
    -m 'docs(agents): add a second signer'
}

commit_protected() {
  local dir=$1 kind=$2
  printf 'changed\n' > "$dir/AGENTS.md" || exit 1
  git -C "$dir" add AGENTS.md || exit 1
  case $kind in
    unsigned)
      GIT_CONFIG_GLOBAL=/dev/null git -C "$dir" -c commit.gpgsign=false \
        commit -q -m 'docs(agents): change rules' ;;
    signed)
      GIT_CONFIG_GLOBAL=/dev/null git -C "$dir" -c gpg.format=ssh \
        -c user.signingkey="$key_a.pub" commit -q -S \
        -m 'docs(agents): signed change' ;;
    wrong)
      GIT_CONFIG_GLOBAL=/dev/null git -C "$dir" -c gpg.format=ssh \
        -c user.signingkey="$key_b.pub" commit -q -S \
        -m 'docs(agents): wrongly signed change' ;;
  esac
}

run_guard() {
  local dir=$1 base=$2 log=$3
  PROJECT_ROOT="$dir" GUARD_BASE="$base" bash "$step" > "$log" 2>&1
}

unsigned=$tmp/unsigned
unsigned_base=$(make_repo "$unsigned")
commit_protected "$unsigned" unsigned
run_guard "$unsigned" "$unsigned_base" "$tmp/unsigned.log"
rc=$?
check_failure 'unsigned protected change fails the guard' "$rc"
assert_contains 'unsigned change names the commit problem' \
  "$(cat "$tmp/unsigned.log")" 'unsigned or untrusted'
assert_contains 'unsigned change names the protected path' \
  "$(cat "$tmp/unsigned.log")" 'AGENTS.md'

signed=$tmp/signed
signed_base=$(make_repo "$signed")
commit_protected "$signed" signed
run_guard "$signed" "$signed_base" "$tmp/signed.log"
check 'signed protected change passes the guard' "$?" '0'

wrong=$tmp/wrong
wrong_base=$(make_repo "$wrong")
commit_protected "$wrong" wrong
run_guard "$wrong" "$wrong_base" "$tmp/wrong.log"
rc=$?
check_failure 'wrongly signed protected change fails the guard' "$rc"
assert_contains 'wrong signer is reported' \
  "$(cat "$tmp/wrong.log")" 'unsigned or untrusted'

self_signed=$tmp/self-signed
self_signed_base=$(make_repo_with_signers "$self_signed")
commit_signer_change "$self_signed" "$key_b.pub"
run_guard "$self_signed" "$self_signed_base" "$tmp/self-signed.log"
rc=$?
check_failure 'a self-authorized signer change fails the guard' "$rc"
assert_contains 'self-authorized signer is reported' \
  "$(cat "$tmp/self-signed.log")" 'unsigned or untrusted'

trusted=$tmp/trusted
trusted_base=$(make_repo_with_signers "$trusted")
commit_signer_change "$trusted" "$key_a.pub"
run_guard "$trusted" "$trusted_base" "$tmp/trusted.log"
check 'the first key can add a second signer' "$?" '0'

bootstrap=$tmp/bootstrap
mkdir -p "$bootstrap" || exit 1
git init -q "$bootstrap" || exit 1
git -C "$bootstrap" config user.email test@example.com || exit 1
git -C "$bootstrap" config user.name Test || exit 1
printf '# Fixture\n' > "$bootstrap/README.md" || exit 1
git -C "$bootstrap" add README.md || exit 1
GIT_CONFIG_GLOBAL=/dev/null git -C "$bootstrap" commit -q \
  -m 'chore(repo): base' || exit 1
bootstrap_base=$(git -C "$bootstrap" rev-parse HEAD)
bash "$step" --signer-key "$key_a.pub" > "$bootstrap/allowed_signers" || exit 1
git -C "$bootstrap" add allowed_signers || exit 1
GIT_CONFIG_GLOBAL=/dev/null git -C "$bootstrap" -c gpg.format=ssh \
  -c user.signingkey="$key_a.pub" commit -q -S \
  -m 'docs(agents): add the trust list' || exit 1
run_guard "$bootstrap" "$bootstrap_base" "$tmp/bootstrap.log"
rc=$?
check_failure 'a branch cannot sign with its own allowed_signers' "$rc"
assert_contains 'the self-added trust list is reported' \
  "$(cat "$tmp/bootstrap.log")" 'missing at the base'

tmpdir=$tmp/guard-tmp
mkdir -p "$tmpdir" || exit 1
TMPDIR="$tmpdir" PROJECT_ROOT="$signed" GUARD_BASE="$signed_base" \
  bash "$step" > "$tmp/tmpdir.log" 2>&1
check 'guard cleans up its signers temp file' \
  "$(find "$tmpdir" -type f | wc -l | tr -d ' ')" '0'

no_signers=$tmp/no-signers
mkdir -p "$no_signers" || exit 1
git init -q "$no_signers" || exit 1
git -C "$no_signers" config user.email test@example.com || exit 1
git -C "$no_signers" config user.name Test || exit 1
printf '# Fixture\n' > "$no_signers/README.md" || exit 1
git -C "$no_signers" add README.md || exit 1
GIT_CONFIG_GLOBAL=/dev/null git -C "$no_signers" commit -q -m 'chore(repo): base' \
  || exit 1
no_signers_base=$(git -C "$no_signers" rev-parse HEAD)
run_guard "$no_signers" "$no_signers_base" "$tmp/no-signers.log"
rc=$?
check_failure 'a missing allowed_signers fails the guard' "$rc"
assert_contains 'missing allowed_signers is reported' \
  "$(cat "$tmp/no-signers.log")" 'missing at the base'

make_clean_merge() {
  local dir=$1 branch=$2
  git -C "$dir" checkout -q -b feature || exit 1
  commit_protected "$dir" signed
  git -C "$dir" checkout -q "$branch" || exit 1
  printf 'main change\n' > "$dir/README.md" || exit 1
  git -C "$dir" add README.md || exit 1
  GIT_CONFIG_GLOBAL=/dev/null git -C "$dir" commit -q \
    -m 'docs(repo): main change' || exit 1
  GIT_CONFIG_GLOBAL=/dev/null git -C "$dir" merge --no-ff -q \
    -m 'merge(feature): keep signature history' feature || exit 1
}

make_evil_merge() {
  local dir=$1 branch=$2 kind=$3
  git -C "$dir" checkout -q -b feature || exit 1
  printf 'feature\n' > "$dir/README.md" || exit 1
  git -C "$dir" add README.md || exit 1
  GIT_CONFIG_GLOBAL=/dev/null git -C "$dir" commit -q \
    -m 'docs(repo): feature' || exit 1
  git -C "$dir" checkout -q "$branch" || exit 1
  printf 'main\n' > "$dir/README.md" || exit 1
  git -C "$dir" add README.md || exit 1
  GIT_CONFIG_GLOBAL=/dev/null git -C "$dir" commit -q \
    -m 'docs(repo): main' || exit 1
  if GIT_CONFIG_GLOBAL=/dev/null git -C "$dir" merge --no-ff \
    -m 'merge(feature): protected edit' feature >/dev/null 2>&1; then
    printf 'expected a conflicted merge in %s\n' "$dir" >&2
    exit 1
  fi
  printf 'resolved\n' > "$dir/README.md" || exit 1
  printf 'changed by the merge\n' > "$dir/AGENTS.md" || exit 1
  git -C "$dir" add README.md AGENTS.md || exit 1
  if [[ $kind == signed ]]; then
    GIT_CONFIG_GLOBAL=/dev/null git -C "$dir" -c gpg.format=ssh \
      -c user.signingkey="$key_a.pub" commit -q -S --no-edit || exit 1
  else
    GIT_CONFIG_GLOBAL=/dev/null git -C "$dir" -c commit.gpgsign=false \
      commit -q --no-edit || exit 1
  fi
}

make_wholesale_merge() {
  local dir=$1 branch=$2
  git -C "$dir" checkout -q -b feature || exit 1
  printf '# Fixture\nfeature\n' > "$dir/AGENTS.md" || exit 1
  git -C "$dir" add AGENTS.md || exit 1
  GIT_CONFIG_GLOBAL=/dev/null git -C "$dir" -c gpg.format=ssh \
    -c user.signingkey="$key_a.pub" commit -q -S \
    -m 'docs(agents): feature version' || exit 1
  git -C "$dir" checkout -q "$branch" || exit 1
  printf '# Fixture\nmain\n' > "$dir/AGENTS.md" || exit 1
  git -C "$dir" add AGENTS.md || exit 1
  GIT_CONFIG_GLOBAL=/dev/null git -C "$dir" -c gpg.format=ssh \
    -c user.signingkey="$key_a.pub" commit -q -S \
    -m 'docs(agents): main version' || exit 1
  if GIT_CONFIG_GLOBAL=/dev/null git -C "$dir" merge --no-ff \
    -m 'merge(feature): take one parent' feature >/dev/null 2>&1; then
    printf 'expected a conflicted merge in %s\n' "$dir" >&2
    exit 1
  fi
  printf '# Fixture\nfeature\n' > "$dir/AGENTS.md" || exit 1
  git -C "$dir" add AGENTS.md || exit 1
  GIT_CONFIG_GLOBAL=/dev/null git -C "$dir" -c commit.gpgsign=false \
    commit -q --no-edit || exit 1
}

merge=$tmp/merge
merge_base=$(make_repo "$merge")
merge_branch=$(git -C "$merge" symbolic-ref --short HEAD) || exit 1
make_clean_merge "$merge" "$merge_branch"
run_guard "$merge" "$merge_base" "$tmp/merge.log"
check 'a clean unsigned merge needs no signature' "$?" '0'

evil=$tmp/evil-merge
evil_base=$(make_repo "$evil")
evil_branch=$(git -C "$evil" symbolic-ref --short HEAD) || exit 1
make_evil_merge "$evil" "$evil_branch" unsigned
run_guard "$evil" "$evil_base" "$tmp/evil-merge.log"
rc=$?
check_failure 'an unsigned merge with a protected edit fails the guard' "$rc"
assert_contains 'the merge edit names the protected path' \
  "$(cat "$tmp/evil-merge.log")" 'AGENTS.md'
assert_contains 'the merge edit names the unsigned commit' \
  "$(cat "$tmp/evil-merge.log")" 'unsigned or untrusted'

signed_merge=$tmp/signed-merge
signed_merge_base=$(make_repo "$signed_merge")
signed_merge_branch=$(git -C "$signed_merge" symbolic-ref --short HEAD) || exit 1
make_evil_merge "$signed_merge" "$signed_merge_branch" signed
run_guard "$signed_merge" "$signed_merge_base" "$tmp/signed-merge.log"
check 'a signed merge with a protected edit passes the guard' "$?" '0'

wholesale=$tmp/wholesale-merge
wholesale_base=$(make_repo "$wholesale")
wholesale_branch=$(git -C "$wholesale" symbolic-ref --short HEAD) || exit 1
make_wholesale_merge "$wholesale" "$wholesale_branch"
run_guard "$wholesale" "$wholesale_base" "$tmp/wholesale.log"
check 'a resolution taking one parent version passes the guard' "$?" '0'

paths=$tmp/paths
paths_base=$(make_repo "$paths")
mkdir -p "$paths/specs/001-governance" "$paths/specs/003-job-model/contracts"
printf 'x\n' > "$paths/specs/001-governance/spec.md"
printf 'x\n' > "$paths/specs/003-job-model/contracts/catalogs.yaml"
printf 'x\n' > "$paths/.golangci.yml"
git -C "$paths" add -A || exit 1
GIT_CONFIG_GLOBAL=/dev/null git -C "$paths" -c commit.gpgsign=false \
  commit -q -m 'docs(spec): unsigned' || exit 1
run_guard "$paths" "$paths_base" "$tmp/paths.log"
check_failure 'unsigned spec, policy and lint files fail the guard' "$?"
for path in specs/001-governance/spec.md \
  specs/003-job-model/contracts/catalogs.yaml .golangci.yml; do
  assert_contains "guard names $path" "$(cat "$tmp/paths.log")" "$path"
done

# Table: every entry of the protected array of guard.sh, read from the step
# so the two cannot drift. A directory entry gets a file below it and the
# glob gets a concrete name.
mapfile -t protected_entries < <(
  sed -n '/^protected=(/,/^)/p' "$step" | sed '1d;$d' | tr -d "' " )
check 'the protected array was read' \
  "$([[ ${#protected_entries[@]} -gt 0 ]] && printf yes || printf no)" yes

listed=$(env -u PROJECT_ROOT bash "$step" --list-protected 2>"$tmp/list.err")
check 'list-protected exits 0 without PROJECT_ROOT' "$?" '0'
expected_list=$(printf '%s\n' "${protected_entries[@]}")
check 'list-protected prints the protected array' "$listed" "$expected_list"

bash "$step" --list-protected extra >"$tmp/list-extra.out" 2>"$tmp/list-extra.err"
check_failure 'list-protected rejects extra arguments' "$?"
index=0
for entry in "${protected_entries[@]}"; do
  # A pathspec entry is exercised at the root and nested, never as a name.
  concretes=()
  case $entry in
    :\(glob\)\*\*/*/\*\*)
      name=${entry#:(glob)**/}
      name=${name%/\*\*}
      concretes=("$name/probe.txt" "internal/app/$name/probe.txt") ;;
    :\(glob\)\*\*/*)
      name=${entry#:(glob)**/}
      concretes=("$name" "internal/app/$name") ;;
    */) concretes=("${entry}probe.txt") ;;
    specs/\*/spec.md) concretes=(specs/001-governance/spec.md) ;;
    *) concretes=("$entry") ;;
  esac
  for concrete in "${concretes[@]}"; do
    index=$((index + 1))
    dir=$tmp/table-$index
    table_base=$(make_repo "$dir")
    mkdir -p "$dir/$(dirname "$concrete")" || exit 1
    printf 'changed\n' >> "$dir/$concrete" || exit 1
    git -C "$dir" add -f -- "$concrete" || exit 1
    GIT_CONFIG_GLOBAL=/dev/null git -C "$dir" -c commit.gpgsign=false \
      commit -q -m 'docs(repo): unsigned' || exit 1
    run_guard "$dir" "$table_base" "$tmp/table-$index.log"
    check_failure "unsigned change to $concrete fails the guard" "$?"
    assert_contains "guard names $concrete" \
      "$(cat "$tmp/table-$index.log")" "  $concrete"
  done
done

nested=$tmp/nested-signed
nested_base=$(make_repo "$nested")
mkdir -p "$nested/internal/app" || exit 1
printf 'x\n' > "$nested/internal/app/CLAUDE.md" || exit 1
git -C "$nested" add internal/app/CLAUDE.md || exit 1
GIT_CONFIG_GLOBAL=/dev/null git -C "$nested" -c gpg.format=ssh \
  -c user.signingkey="$key_a.pub" commit -q -S \
  -m 'docs(agents): nested signed' || exit 1
run_guard "$nested" "$nested_base" "$tmp/nested-signed.log"
check 'a signed nested CLAUDE.md passes the guard' "$?" '0'

setup_runner() {
  local dir=$1 file
  mkdir -p "$dir/.devsecops/steps" || exit 1
  cp "$root/.devsecops/runner.sh" "$root/.devsecops/engine.sh" \
    "$root/.devsecops/logging.sh" "$dir/.devsecops/" || exit 1
  for file in "$root"/.devsecops/steps/*.sh; do
    printf '#!/usr/bin/env bash\nexit 0\n' \
      > "$dir/.devsecops/steps/${file##*/}" || exit 1
  done
  cp "$step" "$dir/.devsecops/steps/guard.sh" || exit 1
}
setup_runner "$unsigned"

for mode in pre-push ci; do
  output=$(
    cd "$unsigned" || exit 1
    RUNNER_COLOR=never GUARD_BASE="$unsigned_base" \
      .devsecops/runner.sh "$mode" 2>&1
  )
  rc=$?
  check_failure "$mode fails on an unsigned protected change" "$rc"
  assert_contains "$mode registers the guard step" "$output" 'Guard'
  assert_contains "$mode fails for the signature" "$output" \
    'unsigned or untrusted'
  assert_contains "$mode names the protected path" "$output" 'AGENTS.md'
done

setup_runner "$signed"
for mode in pre-push ci; do
  output=$(
    cd "$signed" || exit 1
    RUNNER_COLOR=never GUARD_BASE="$signed_base" \
      .devsecops/runner.sh "$mode" 2>&1
  )
  rc=$?
  check "$mode passes on a signed protected change" "$rc" '0'
  check "$mode reports the guard as OK" \
    "$(printf '%s\n' "$output" | grep -cE '^ *guard +OK')" '1'
done

printf '\n%d test(s), %d failure(s)\n' "$total" "$failures"
[ "$failures" -eq 0 ]
