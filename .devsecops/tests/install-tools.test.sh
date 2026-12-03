#!/usr/bin/env bash
# Self-tests of tools.lock and the tool installer (R-029). Fixture archives
# only: no network. The tampered case swaps the binary inside an archive.
set -u
LC_ALL=C
export LC_ALL

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd) || exit 1
installer=$root/.devsecops/install-tools.sh
real_lock=$root/.devsecops/tools.lock
tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-install-tools-test.XXXXXX") || exit 1
trap 'rm -rf "$tmp"' EXIT HUP INT TERM

failures=0
total=0

assert_status() {
  if [ "$1" -ne "$2" ]; then
    printf '  expected exit %d, got %d\n' "$1" "$2" >&2
    exit 1
  fi
}

assert_contains() {
  case $1 in
    *"$2"*) ;;
    *)
      printf '  missing: %s\n' "$2" >&2
      printf '%s\n' "$1" | sed 's/^/    /' >&2
      exit 1
      ;;
  esac
}

run_case() {
  local name=$1
  total=$((total + 1))
  if ( set -u; "$name" ); then
    printf 'ok   %s\n' "$name"
  else
    printf 'FAIL %s\n' "$name"
    failures=$((failures + 1))
  fi
}

sha() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{ print $1 }'
  else
    shasum -a 256 "$1" | awk '{ print $1 }'
  fi
}

# fixture <name> <content> [tar|zip]: archives/demo.<ext> holding a demo
# binary with the given content. The lock pins the hash of the content
# "good" for the binary and the hash of the archive as built, so content
# other than "good" is a tampered binary inside an untampered archive.
fixture() {
  local dir=$tmp/$1 format=${3:-tar} ext platform good
  mkdir -p "$dir/archives" "$dir/pkg" "$dir/bin"
  printf 'good\n' >"$dir/pkg/demo"
  chmod 755 "$dir/pkg/demo"
  good=$(sha "$dir/pkg/demo")
  printf '%s\n' "$2" >"$dir/pkg/demo"
  if [ "$format" = zip ]; then
    ext=zip
    (cd "$dir/pkg" && zip -q "$dir/archives/demo.zip" demo)
  else
    ext=tar.gz
    tar -czf "$dir/archives/demo.tar.gz" -C "$dir/pkg" demo
  fi
  {
    printf 'version = 1\n\n[tools.demo]\nversion = "1.0.0"\n'
    printf 'repo = "example/demo"\ntag = "v1.0.0"\n'
    printf 'source = "https://example.invalid/checksums.txt"\n\n'
    printf '[tools.demo.asset]\n'
    for platform in linux-amd64 linux-arm64 darwin-amd64 darwin-arm64; do
      printf '%s = "demo.%s"\n' "$platform" "$ext"
    done
    printf '\n[tools.demo.archive-sha256]\n'
    for platform in linux-amd64 linux-arm64 darwin-amd64 darwin-arm64; do
      printf '%s = "%s"\n' "$platform" "$(sha "$dir/archives/demo.$ext")"
    done
    printf '\n[tools.demo.sha256]\n'
    for platform in linux-amd64 linux-arm64 darwin-amd64 darwin-arm64; do
      printf '%s = "%s"\n' "$platform" "$good"
    done
  } >"$dir/tools.lock"
  printf '%s\n' "$dir"
}

install_in() { # <fixture dir> <platform>
  TOOLS_LOCK=$1/tools.lock TOOLS_ARCHIVE_DIR=$1/archives \
    TOOLS_BIN=$1/bin BOOTSTRAP_PLATFORM=$2 PROJECT_ROOT=$root \
    bash "$installer" 2>&1
}

test_installs_a_matching_binary() {
  local dir out status
  dir=$(fixture good good)
  out=$(install_in "$dir" linux-amd64)
  status=$?
  assert_status 0 "$status"
  assert_contains "$out" 'demo 1.0.0 installed'
  [ -x "$dir/bin/demo" ] || { echo '  demo not installed' >&2; exit 1; }
}

test_tampered_binary_fails() {
  local dir out status
  dir=$(fixture tampered evil)
  out=$(install_in "$dir" linux-amd64)
  status=$?
  assert_status 1 "$status"
  assert_contains "$out" 'sha256 mismatch for demo on linux-amd64'
  [ ! -e "$dir/bin/demo" ] || { echo '  tampered binary installed' >&2; exit 1; }
}

test_tampered_binary_fails_on_every_platform() {
  local dir out status platform
  dir=$(fixture tampered-all evil)
  for platform in linux-amd64 linux-arm64 darwin-amd64 darwin-arm64; do
    out=$(install_in "$dir" "$platform")
    status=$?
    assert_status 1 "$status"
    assert_contains "$out" "on $platform"
  done
}

test_missing_hash_for_platform_fails() {
  local dir out status
  dir=$(fixture nohash good)
  sed -i.bak '/^darwin-arm64 = "[0-9a-f]\{64\}"$/d' "$dir/tools.lock"
  out=$(install_in "$dir" darwin-arm64)
  status=$?
  assert_status 1 "$status"
  assert_contains "$out" 'no sha256 for demo on darwin-arm64'
}

test_unsupported_platform_fails() {
  local dir out status
  dir=$(fixture odd good)
  out=$(install_in "$dir" freebsd-amd64)
  status=$?
  assert_status 1 "$status"
  assert_contains "$out" 'unsupported platform'
}

test_missing_lock_fails() {
  local out status
  out=$(TOOLS_LOCK=$tmp/none.lock PROJECT_ROOT=$root bash "$installer" 2>&1)
  status=$?
  assert_status 1 "$status"
  assert_contains "$out" 'missing tools.lock'
}

test_tampered_archive_fails_before_extraction() {
  local dir out status
  dir=$(fixture tampered-archive good)
  # Same binary inside, but the archive no longer matches its pinned hash.
  printf 'padding\n' >>"$dir/archives/demo.tar.gz"
  out=$(install_in "$dir" linux-arm64)
  status=$?
  assert_status 1 "$status"
  assert_contains "$out" 'archive sha256 mismatch for demo on linux-arm64'
  case $out in
    *'cannot untar'* | *'install-tools: sha256 mismatch'*)
      echo '  the binary check ran: the archive was extracted' >&2
      exit 1
      ;;
  esac
  [ ! -e "$dir/bin/demo" ] || { echo '  tampered archive installed' >&2; exit 1; }
}

test_missing_archive_hash_fails() {
  local dir out status
  dir=$(fixture noarchivehash good)
  awk '
    /^\[/ { in_a = ($0 == "[tools.demo.archive-sha256]") }
    !(in_a && /^darwin-amd64 = /)' "$dir/tools.lock" >"$dir/lock.new"
  mv "$dir/lock.new" "$dir/tools.lock"
  out=$(install_in "$dir" darwin-amd64)
  status=$?
  assert_status 1 "$status"
  assert_contains "$out" 'no archive sha256 for demo on darwin-amd64'
}

test_zip_archive_installs() {
  local dir out status
  dir=$(fixture zip-good good zip)
  out=$(install_in "$dir" darwin-arm64)
  status=$?
  assert_status 0 "$status"
  assert_contains "$out" 'demo 1.0.0 installed'
  [ -x "$dir/bin/demo" ] || { echo '  demo not installed' >&2; exit 1; }
}

test_zip_archive_with_tampered_binary_fails() {
  local dir out status
  dir=$(fixture zip-evil evil zip)
  out=$(install_in "$dir" linux-amd64)
  status=$?
  assert_status 1 "$status"
  assert_contains "$out" 'sha256 mismatch for demo on linux-amd64 (expected'
  [ ! -e "$dir/bin/demo" ] || { echo '  tampered binary installed' >&2; exit 1; }
}

test_lock_pins_every_archive_on_four_platforms() {
  local tools tool platform value
  tools=$(awk '/^\[tools\.[^.]*\]$/ { gsub(/^\[tools\.|\]$/, ""); print }' \
    "$real_lock")
  [ -n "$tools" ] || { echo '  no tools in tools.lock' >&2; exit 1; }
  for tool in $tools; do
    for platform in linux-amd64 linux-arm64 darwin-amd64 darwin-arm64; do
      value=$(awk -v s="[tools.$tool.archive-sha256]" -v k="$platform" '
        $0 == s { in_s = 1; next }
        /^\[/ { in_s = 0 }
        in_s && $1 == k { gsub(/"/, "", $3); print $3 }' "$real_lock")
      case $value in
        *[!0-9a-f]* | '') echo "  bad archive sha256: $tool $platform" >&2; exit 1 ;;
      esac
      [ ${#value} -eq 64 ] ||
        { echo "  bad archive sha256: $tool $platform" >&2; exit 1; }
    done
  done
}

test_lock_pins_every_tool_on_four_platforms() {
  local tools tool platform value
  tools=$(awk '/^\[tools\.[^.]*\]$/ { gsub(/^\[tools\.|\]$/, ""); print }' \
    "$real_lock")
  [ -n "$tools" ] || { echo '  no tools in tools.lock' >&2; exit 1; }
  for tool in $tools; do
    for platform in linux-amd64 linux-arm64 darwin-amd64 darwin-arm64; do
      value=$(awk -v s="[tools.$tool.sha256]" -v k="$platform" '
        $0 == s { in_s = 1; next }
        /^\[/ { in_s = 0 }
        in_s && $1 == k { gsub(/"/, "", $3); print $3 }' "$real_lock")
      case $value in
        *[!0-9a-f]* | '') echo "  bad sha256: $tool $platform" >&2; exit 1 ;;
      esac
      [ ${#value} -eq 64 ] || { echo "  bad sha256: $tool $platform" >&2; exit 1; }
    done
  done
}

test_lock_records_where_each_hash_came_from() {
  local tools tool version source
  tools=$(awk '/^\[tools\.[^.]*\]$/ { gsub(/^\[tools\.|\]$/, ""); print }' \
    "$real_lock")
  for tool in $tools; do
    version=$(awk -v s="[tools.$tool]" '
      $0 == s { in_s = 1; next } /^\[/ { in_s = 0 }
      in_s && $1 == "version" { print $3 }' "$real_lock")
    source=$(awk -v s="[tools.$tool]" '
      $0 == s { in_s = 1; next } /^\[/ { in_s = 0 }
      in_s && $1 == "source" { print }' "$real_lock")
    [ -n "$version" ] || { echo "  no version: $tool" >&2; exit 1; }
    [ -n "$source" ] || { echo "  no source: $tool" >&2; exit 1; }
  done
}

run_case test_installs_a_matching_binary
run_case test_tampered_binary_fails
run_case test_tampered_binary_fails_on_every_platform
run_case test_missing_hash_for_platform_fails
run_case test_unsupported_platform_fails
run_case test_missing_lock_fails
run_case test_tampered_archive_fails_before_extraction
run_case test_missing_archive_hash_fails
run_case test_zip_archive_installs
run_case test_zip_archive_with_tampered_binary_fails
run_case test_lock_pins_every_archive_on_four_platforms
run_case test_lock_pins_every_tool_on_four_platforms
run_case test_lock_records_where_each_hash_came_from

printf '%d case(s), %d failure(s)\n' "$total" "$failures"
[ "$failures" -eq 0 ]
