#!/usr/bin/env bash
# Pipeline step: protected files require a commit signed by an allowed key.
# Signatures are checked against the allowed_signers snapshot in the guard
# base, so a commit cannot authorize its own key. A base without
# allowed_signers fails; the working tree is never used. With --signer-key it
# prints the allowed_signers line for a public key file; with --list-protected
# it prints one protected pathspec per line.
# A merge commit is checked with the combined diff (`--cc`): only a path
# whose result differs from every parent is attributed to the merge. A
# conflict resolution that takes one parent's version wholesale is not
# listed, by design: that content already lives in a commit checked on
# its own. Paths first introduced by the merge itself are listed and need
# a signature, while clean merges stay unsigned as GitHub creates them.
set -u -o pipefail

fail() {
  printf 'guard: %s\n' "$1" >&2
  exit 1
}

protected=(
  ':(glob)**/AGENTS.md'
  ':(glob)**/CLAUDE.md'
  'specs/*/spec.md'
  ':(glob)**/.claude/**'
  ':(glob)**/.opencode/**'
  ':(glob)**/.agents/**'
  .devsecops/
  hooks/
  config/
  .github/
  allowed_signers
  CONTRIBUTING.md
  SECURITY.md
  LICENSE
  .golangci.yml
  specs/003-job-model/contracts/catalogs.yaml
  specs/003-job-model/contracts/language-policy.yaml
)

if [[ ${1:-} == --list-protected ]]; then
  [[ $# -eq 1 ]] || fail 'usage: guard.sh --list-protected'
  printf '%s\n' "${protected[@]}"
  exit 0
fi

if [[ ${1:-} == --signer-key ]]; then
  key=${2:-}
  [[ -n $key ]] || fail '--signer-key needs a public key file'
  [[ $key == *.pub ]] || fail 'expected a public key file ending in .pub'
  [[ -f $key ]] || fail "public key file not found: $key"
  line=''
  IFS= read -r line < "$key" || fail 'public key file is empty'
  [[ -n $line ]] || fail 'public key file is empty'
  case $line in
    *'PRIVATE KEY'* | *'-----BEGIN'*)
      fail 'expected an SSH public key, not a private key'
      ;;
  esac
  read -r type data principal _ <<< "$line"
  [[ -n $type && -n $data && -n $principal ]] ||
    fail 'public key needs "<type> <data> <comment>"'
  case $type in
    ssh-ed25519 | ssh-rsa | ecdsa-sha2-* | \
      sk-ssh-ed25519@openssh.com | sk-ecdsa-sha2-nistp256@openssh.com) ;;
    *) fail "unsupported public key type '$type'" ;;
  esac
  printf '%s %s %s\n' "$principal" "$type" "$data"
  exit 0
fi

[[ $# -eq 0 ]] || fail 'usage: guard.sh [--signer-key PUBLIC_KEY | --list-protected]'

root=${PROJECT_ROOT:?PROJECT_ROOT is not set}
cd "$root" || exit 1

base=${GUARD_BASE:-}
if [[ -z $base ]]; then
  if [[ -n ${GITHUB_BASE_REF:-} ]] &&
    git rev-parse --verify --quiet "origin/$GITHUB_BASE_REF" >/dev/null; then
    base="origin/$GITHUB_BASE_REF"
  elif git rev-parse --verify --quiet '@{upstream}' >/dev/null; then
    base='@{upstream}'
  elif git rev-parse --verify --quiet origin/main >/dev/null; then
    base=origin/main
  else
    fail 'cannot determine the guard base; set GUARD_BASE'
  fi
fi
base_commit=$(git rev-parse --verify "$base^{commit}" 2>/dev/null) ||
  fail "invalid guard base: $base"

allowed=$(mktemp "${TMPDIR:-/tmp}/vacant-guard-signers.XXXXXX") ||
  fail 'cannot create a temporary allowed_signers file'
trap 'rm -f "$allowed"' EXIT HUP INT TERM

if git cat-file -e "$base_commit:allowed_signers" 2>/dev/null; then
  git show "$base_commit:allowed_signers" > "$allowed" ||
    fail 'cannot read allowed_signers from the guard base'
else
  fail "the trust list (allowed_signers) is missing at the base ${base_commit:0:12}; it is read from the base commit only"
fi

bad=0
while IFS= read -r commit; do
  [[ -n $commit ]] || continue
  parent_line=$(git rev-list --parents -n 1 "$commit") ||
    fail "cannot inspect commit $commit"
  read -r -a parents <<< "$parent_line"
  if (( ${#parents[@]} > 2 )); then
    changed=$(git diff-tree --cc --no-commit-id --name-only -r "$commit" \
      -- "${protected[@]}") || fail "cannot inspect commit $commit"
  else
    changed=$(git diff-tree --no-commit-id --name-only -r "$commit" \
      -- "${protected[@]}") || fail "cannot inspect commit $commit"
  fi
  [[ -n $changed ]] || continue
  if ! git -c gpg.ssh.allowedSignersFile="$allowed" \
    verify-commit --raw "$commit" >/dev/null 2>&1; then
    printf 'guard: unsigned or untrusted commit %s touches protected files\n' \
      "${commit:0:12}" >&2
    printf '%s\n' "$changed" | sed 's/^/  /' >&2
    bad=1
  fi
done < <(git log --format=%H "$base_commit..HEAD")

((bad == 0)) || fail 'protected files require an allowed signature'
printf 'guard: protected changes are signed\n'
