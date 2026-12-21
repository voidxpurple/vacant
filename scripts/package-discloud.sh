#!/usr/bin/env bash
# Build the zip that Discloud takes (ADR-017, R-021): the Dockerfile at the
# root, discloud.config, the Go sources the image build needs and the three
# files the bot reads at run time, at the paths cmd/vacant/collect.go opens.
# The database lives on the Discloud volume /home/discloud (S22).
# Usage: scripts/package-discloud.sh [output.zip] (default: dist/vacant.zip)
# PACKAGE_ROOT overrides the repository root for self-tests.
set -u -o pipefail
LC_ALL=C
export LC_ALL

fail() {
  printf 'package-discloud: %s\n' "$1" >&2
  exit 1
}

root=${PACKAGE_ROOT:-}
if [[ -z $root ]]; then
  root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd) ||
    fail 'cannot find the repository root'
fi
cd "$root" || fail 'cannot enter the repository root'

out=${1:-dist/vacant.zip}
command -v zip >/dev/null 2>&1 || fail 'zip is not installed'
runtime_files=(
  config/lever-companies.yaml
  specs/003-job-model/contracts/aliases.yaml
  specs/003-job-model/contracts/language-policy.yaml
)
for path in infra/Dockerfile discloud.config go.mod go.sum cmd internal \
  "${runtime_files[@]}"; do
  [[ -e $path ]] || fail "missing $path"
done

stage=$(mktemp -d "${TMPDIR:-/tmp}/vacant-package.XXXXXX") ||
  fail 'cannot create a temporary directory'
trap 'rm -rf "$stage"' EXIT HUP INT TERM

awk '
  $0 == "ENV DATABASE_PATH=/data/vacant.db" {
    print "ENV DATABASE_PATH=/home/discloud/vacant.db"
    found = 1
    next
  }
  { print }
  END { exit found ? 0 : 1 }
' infra/Dockerfile >"$stage/Dockerfile" ||
  fail 'infra/Dockerfile has no DATABASE_PATH line to point at the volume'

cp discloud.config go.mod go.sum "$stage/" || fail 'cannot copy files'
for path in "${runtime_files[@]}"; do
  mkdir -p "$stage/$(dirname "$path")" || fail "cannot copy $path"
  cp "$path" "$stage/$path" || fail "cannot copy $path"
done
git ls-files -z cmd internal | while IFS= read -r -d '' file; do
  case $file in
    *_test.go | testdata/* | */testdata/*) continue ;;
  esac
  mkdir -p "$stage/$(dirname "$file")" && cp "$file" "$stage/$file" ||
    exit 1
done || fail 'cannot copy the sources'

mkdir -p "$(dirname "$out")" || fail 'cannot create the output directory'
out_abs=$(cd "$(dirname "$out")" && pwd)/$(basename "$out")
rm -f "$out_abs"
(cd "$stage" && zip -q -r -X "$out_abs" .) || fail 'zip failed'
printf 'package-discloud: wrote %s\n' "$out"
