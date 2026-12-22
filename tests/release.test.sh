#!/usr/bin/env bash
# inputs: scripts/release-check-tag.sh scripts/release-check-ci.sh scripts/release-build.sh config/lever-companies.yaml specs/003-job-model/contracts/aliases.yaml specs/003-job-model/contracts/language-policy.yaml cmd/vacant/collect.go cmd internal go.mod go.sum
# Self-tests of the release scripts (R-034, ER-009).
# A stub gh on PATH: no network and no token. The build is for the host only.
set -u
LC_ALL=C
export LC_ALL

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd) || exit 1
check_tag=$root/scripts/release-check-tag.sh
check_ci=$root/scripts/release-check-ci.sh
build=$root/scripts/release-build.sh
tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-release.XXXXXX") || exit 1
trap 'rm -rf "$tmp"' EXIT HUP INT TERM

failures=0
total=0

check() {
  local name=$1
  shift
  total=$((total + 1))
  local status
  (set -e; "$@")
  status=$?
  if ((status == 0)); then
    printf '[ OK ] release: %s\n' "$name"
  else
    printf '[FAIL] release: %s\n' "$name" >&2
    failures=$((failures + 1))
  fi
}

mkdir -p "$tmp/bin"
cat >"$tmp/bin/gh" <<'STUB'
#!/usr/bin/env bash
printf '%s\n' "$*" >>"$STUB_DIR/gh.log"
if [[ ${STUB_GH_FAIL:-} == 1 ]]; then
  exit 1
fi
printf '%s\n' "${STUB_GH_COUNT:-0}"
STUB
chmod +x "$tmp/bin/gh"

host_arch=$(go env GOARCH)

tag_accepted() {
  "$check_tag" "$1" >/dev/null 2>&1
}

tag_rejected() {
  if "$check_tag" "$1" >/dev/null 2>&1; then
    return 1
  fi
}

gate() {
  : >"$tmp/gh.log"
  PATH=$tmp/bin:$PATH STUB_DIR=$tmp "$check_ci" owner/repo abc123 \
    >"$tmp/out.log" 2>&1
}

gate_passes_with_one_run() {
  STUB_GH_COUNT=1 gate
  grep -q -- '--repo owner/repo' "$tmp/gh.log"
  grep -q -- '--commit abc123' "$tmp/gh.log"
  grep -q -- '--event push' "$tmp/gh.log"
  grep -q -- '--status success' "$tmp/gh.log"
}

gate_fails_with_no_run() {
  if STUB_GH_COUNT=0 gate; then
    return 1
  fi
  grep -q '^::error::' "$tmp/out.log"
}

gate_fails_when_gh_fails() {
  if STUB_GH_FAIL=1 gate; then
    return 1
  fi
  grep -q '^::error::' "$tmp/out.log"
}

build_for_host() {
  rm -rf "$tmp/dist"
  RELEASE_ARCHES=$host_arch "$build" "$1" "$tmp/dist" >"$tmp/build.log" 2>&1
}

build_needs_a_tag() {
  if RELEASE_ARCHES=$host_arch "$build" 1.0.0 "$tmp/none" >/dev/null 2>&1; then
    return 1
  fi
  [[ ! -e $tmp/none/vacant_linux_$host_arch ]]
}

binary_carries_the_tag() {
  local binary=$tmp/dist/vacant_linux_$host_arch
  build_for_host v0.1.0-rc.1
  go version -m "$binary" | grep -qx $'\tbuild\t-trimpath=true'
  go version -m "$binary" | grep -qx $'\tbuild\tGOOS=linux'
  go version -m "$binary" | grep -qx $'\tbuild\tCGO_ENABLED=0'
  grep -aqF 'v0.1.0-rc.1' "$binary"
  build_for_host v0.2.0
  if grep -aqF 'v0.1.0-rc.1' "$binary"; then
    return 1
  fi
  grep -aqF 'v0.2.0' "$binary"
}

checksums_verify() {
  build_for_host v0.1.0
  printf 'sbom' >"$tmp/dist/sbom.cdx.json"
  RELEASE_ARCHES=$host_arch "$build" v0.1.0 "$tmp/dist" >/dev/null
  (cd "$tmp/dist" && sha256sum -c checksums.txt >/dev/null)
  grep -q "vacant_linux_$host_arch\$" "$tmp/dist/checksums.txt"
  grep -q 'vacant-runtime-files.tar.gz$' "$tmp/dist/checksums.txt"
  grep -q 'sbom.cdx.json$' "$tmp/dist/checksums.txt"
  if grep -q 'checksums.txt$' "$tmp/dist/checksums.txt"; then
    return 1
  fi
}

runtime_paths() {
  grep -E '^[[:space:]]+[A-Za-z]+Path +=' "$root/cmd/vacant/collect.go" |
    sed -E 's/.*"([^"]+)".*/\1/' | sort
}

list_is_the_runtime_paths() {
  [[ $1 == "$(runtime_paths)" ]]
}

archive_holds_only_the_runtime_files() {
  local list
  build_for_host v0.1.0
  list=$(tar -tzf "$tmp/dist/vacant-runtime-files.tar.gz" | sort)
  [[ -n $list ]]
  list_is_the_runtime_paths "$list"
}

comparison_fails_when_a_file_is_missing() {
  local short
  short=$(runtime_paths | head -n -1)
  [[ -n $short ]]
  if list_is_the_runtime_paths "$short"; then
    return 1
  fi
  if list_is_the_runtime_paths "$(runtime_paths; printf 'extra.yaml\n')"; then
    return 1
  fi
}

runtime_paths_name_the_three_files() {
  [[ $(runtime_paths | wc -l) -eq 3 ]]
  runtime_paths | grep -qx 'specs/003-job-model/contracts/language-policy.yaml'
}

archive_extracts_to_the_paths_the_bot_opens() {
  local path
  build_for_host v0.1.0
  rm -rf "$tmp/extract"
  mkdir -p "$tmp/extract"
  tar -xzf "$tmp/dist/vacant-runtime-files.tar.gz" -C "$tmp/extract"
  while IFS= read -r path; do
    cmp -s "$root/$path" "$tmp/extract/$path"
  done < <(runtime_paths)
}

archive_is_reproducible() {
  build_for_host v0.1.0
  first=$(sha256sum <"$tmp/dist/vacant-runtime-files.tar.gz")
  sleep 1
  build_for_host v0.1.0
  second=$(sha256sum <"$tmp/dist/vacant-runtime-files.tar.gz")
  [[ $first == "$second" ]]
}

for tag in v0.1.0 v0.1.0-rc.1; do
  check "tag $tag is accepted" tag_accepted "$tag"
done
for tag in 0.1.0 v1 v1.2.3+meta v1.2.3- 'v1.2.3 x'; do
  check "tag '$tag' is rejected" tag_rejected "$tag"
done
check 'gate passes with one successful ci run on main' gate_passes_with_one_run
check 'gate fails with no successful ci run' gate_fails_with_no_run
check 'gate fails when gh fails' gate_fails_when_gh_fails
check 'build refuses a bad tag and writes nothing' build_needs_a_tag
check 'binary carries the tag as main.version' binary_carries_the_tag
check 'checksums verify with sha256sum -c' checksums_verify
check 'collect.go names the three runtime files' \
  runtime_paths_name_the_three_files
check 'runtime archive holds exactly the files collect.go opens' \
  archive_holds_only_the_runtime_files
check 'the comparison fails when a file is missing or extra' \
  comparison_fails_when_a_file_is_missing
check 'runtime archive extracts to the paths the bot opens' \
  archive_extracts_to_the_paths_the_bot_opens
check 'runtime archive is the same on two runs' archive_is_reproducible

printf 'release: %d of %d checks failed\n' "$failures" "$total"
((failures == 0))
