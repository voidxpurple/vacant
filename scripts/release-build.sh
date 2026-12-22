#!/usr/bin/env bash
# Build the release assets (R-034) into one directory: a static Linux binary
# per architecture, the runtime files archive and checksums.txt. The checksums
# cover every other file already in the directory, so a file written before
# this script runs, such as the SBOM, is listed too. The tag goes to the
# binary as main.version, which the User-Agent of the bot carries. The
# archive holds the files that cmd/vacant/collect.go opens at run time, read
# from its path constants.
# Usage: scripts/release-build.sh <tag> <output-dir>
# RELEASE_ARCHES overrides the architectures (default: amd64 arm64) for
# self-tests.
set -u -o pipefail
LC_ALL=C
export LC_ALL

fail() {
  printf 'release-build: %s\n' "$1" >&2
  exit 1
}

tag=${1:-}
out=${2:-}
[[ -n $tag && -n $out ]] || fail 'usage: release-build.sh <tag> <output-dir>'
"$(dirname "${BASH_SOURCE[0]}")/release-check-tag.sh" "$tag" || exit 1

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd) ||
  fail 'cannot find the repository root'
cd "$root" || fail 'cannot enter the repository root'
mkdir -p "$out" || fail 'cannot create the output directory'

for arch in ${RELEASE_ARCHES:-amd64 arm64}; do
  CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -trimpath \
    -ldflags "-s -w -X main.version=$tag" \
    -o "$out/vacant_linux_$arch" ./cmd/vacant ||
    fail "build for $arch failed"
done

mapfile -t runtime_files < <(
  grep -E '^[[:space:]]+[A-Za-z]+Path +=' cmd/vacant/collect.go |
    sed -E 's/.*"([^"]+)".*/\1/'
)
((${#runtime_files[@]} > 0)) ||
  fail 'cmd/vacant/collect.go names no runtime file'
for path in "${runtime_files[@]}"; do
  [[ -f $path ]] || fail "missing runtime file $path"
done

tar --sort=name --owner=0 --group=0 --numeric-owner --mtime=@0 -cf - \
  "${runtime_files[@]}" |
  gzip -n >"$out/vacant-runtime-files.tar.gz"
[[ ${PIPESTATUS[0]} -eq 0 && ${PIPESTATUS[1]} -eq 0 ]] ||
  fail 'cannot write the runtime files archive'

rm -f "$out/checksums.txt"
(
  cd "$out" || exit 1
  files=()
  for file in *; do
    [[ -f $file ]] && files+=("$file")
  done
  sha256sum "${files[@]}" >checksums.txt
) || fail 'cannot write the checksums'
