#!/usr/bin/env bash
# inputs: .devsecops/install-tools.sh .devsecops/tools.lock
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
  command -v sha256sum >/dev/null 2>&1 || {
    echo '  sha256sum is not installed' >&2
    exit 1
  }
  sha256sum "$1" | awk '{ print $1 }'
}

# fixture <name> <content> [tar|zip]: archives/demo.<ext> holding a demo
# binary with the given content. The lock pins the hash of the content
# "good" for the binary and the hash of the archive as built, so content
# other than "good" is a tampered binary inside an untampered archive.
fixture() {
  local dir=$tmp/$1 format=${3:-tar} ext good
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
    printf 'linux-amd64 = "demo.%s"\n' "$ext"
    printf '\n[tools.demo.archive-sha256]\n'
    printf 'linux-amd64 = "%s"\n' "$(sha "$dir/archives/demo.$ext")"
    printf '\n[tools.demo.sha256]\n'
    printf 'linux-amd64 = "%s"\n' "$good"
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

test_missing_hash_for_platform_fails() {
  local dir out status
  dir=$(fixture nohash good)
  sed -i.bak '/^linux-amd64 = "[0-9a-f]\{64\}"$/d' "$dir/tools.lock"
  out=$(install_in "$dir" linux-amd64)
  status=$?
  assert_status 1 "$status"
  assert_contains "$out" 'no sha256 for demo on linux-amd64'
}

test_unsupported_platform_fails() {
  local dir out status
  dir=$(fixture odd good)
  out=$(install_in "$dir" freebsd-amd64)
  status=$?
  assert_status 1 "$status"
  assert_contains "$out" 'unsupported platform'
}

test_other_platforms_are_unsupported_and_install_nothing() {
  local dir out status platform
  dir=$(fixture other-platforms good)
  for platform in darwin-arm64 linux-arm64; do
    out=$(install_in "$dir" "$platform")
    status=$?
    assert_status 1 "$status"
    assert_contains "$out" "unsupported platform: $platform"
    [ ! -e "$dir/bin/demo" ] ||
      { echo "  demo installed on $platform" >&2; exit 1; }
  done
}

install_on_machine() { # <fixture dir> <uname -s> <uname -m>
  local stubs=$1/stubs
  mkdir -p "$stubs"
  printf '#!/bin/sh\nif [ "$1" = -s ]; then echo %s; else echo %s; fi\n' \
    "$2" "$3" >"$stubs/uname"
  chmod 755 "$stubs/uname"
  env -u BOOTSTRAP_PLATFORM PATH="$stubs:$PATH" \
    TOOLS_LOCK=$1/tools.lock TOOLS_ARCHIVE_DIR=$1/archives \
    TOOLS_BIN=$1/bin PROJECT_ROOT=$root bash "$installer" 2>&1
}

test_darwin_machine_is_unsupported() {
  local dir out status
  dir=$(fixture darwin-machine good)
  out=$(install_on_machine "$dir" Darwin x86_64)
  status=$?
  assert_status 1 "$status"
  assert_contains "$out" 'unsupported platform: operating system'
  [ ! -e "$dir/bin/demo" ] || { echo '  demo installed' >&2; exit 1; }
}

test_arm_machine_is_unsupported() {
  local dir out status cpu
  for cpu in aarch64 arm64; do
    dir=$(fixture "arm-machine-$cpu" good)
    out=$(install_on_machine "$dir" Linux "$cpu")
    status=$?
    assert_status 1 "$status"
    assert_contains "$out" 'unsupported platform: CPU architecture'
    [ ! -e "$dir/bin/demo" ] || { echo '  demo installed' >&2; exit 1; }
  done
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
  out=$(install_in "$dir" linux-amd64)
  status=$?
  assert_status 1 "$status"
  assert_contains "$out" 'archive sha256 mismatch for demo on linux-amd64'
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
    !(in_a && /^linux-amd64 = /)' "$dir/tools.lock" >"$dir/lock.new"
  mv "$dir/lock.new" "$dir/tools.lock"
  out=$(install_in "$dir" linux-amd64)
  status=$?
  assert_status 1 "$status"
  assert_contains "$out" 'no archive sha256 for demo on linux-amd64'
}

test_missing_sha256sum_fails() {
  local dir out status cmd
  dir=$(fixture no-sha256sum good)
  mkdir -p "$dir/path"
  for cmd in bash dirname uname mktemp rm awk mkdir cp tar find head install; do
    ln -s "$(command -v "$cmd")" "$dir/path/$cmd"
  done
  out=$(
    PATH="$dir/path" TOOLS_LOCK=$dir/tools.lock \
      TOOLS_ARCHIVE_DIR=$dir/archives TOOLS_BIN=$dir/bin \
      BOOTSTRAP_PLATFORM=linux-amd64 PROJECT_ROOT=$root \
      "$dir/path/bash" "$installer" 2>&1
  )
  status=$?
  assert_status 1 "$status"
  assert_contains "$out" 'sha256sum'
  [ ! -e "$dir/bin/demo" ] ||
    { echo '  demo installed without sha256sum' >&2; exit 1; }
}

test_zip_archive_installs() {
  local dir out status
  dir=$(fixture zip-good good zip)
  out=$(install_in "$dir" linux-amd64)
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

lock_build() { # <tool>
  awk -v s="[tools.$1]" '
    $0 == s { in_s = 1; next } /^\[/ { in_s = 0 }
    in_s && $1 == "build" { gsub(/"/, "", $3); print $3 }' "$real_lock"
}

test_lock_pins_every_archive_on_linux_amd64() {
  local tools tool platform=linux-amd64 value
  tools=$(awk '/^\[tools\.[^.]*\]$/ { gsub(/^\[tools\.|\]$/, ""); print }' \
    "$real_lock")
  [ -n "$tools" ] || { echo '  no tools in tools.lock' >&2; exit 1; }
  for tool in $tools; do
    [ "$(lock_build "$tool")" = go-install ] && continue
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
}

test_lock_pins_every_tool_on_linux_amd64() {
  local tools tool platform=linux-amd64 value
  tools=$(awk '/^\[tools\.[^.]*\]$/ { gsub(/^\[tools\.|\]$/, ""); print }' \
    "$real_lock")
  [ -n "$tools" ] || { echo '  no tools in tools.lock' >&2; exit 1; }
  for tool in $tools; do
    value=$(awk -v s="[tools.$tool.sha256]" -v k="$platform" '
      $0 == s { in_s = 1; next }
      /^\[/ { in_s = 0 }
      in_s && $1 == k { gsub(/"/, "", $3); print $3 }' "$real_lock")
    case $value in
      *[!0-9a-f]* | '') echo "  bad sha256: $tool $platform" >&2; exit 1 ;;
    esac
    [ ${#value} -eq 64 ] || { echo "  bad sha256: $tool $platform" >&2; exit 1; }
  done
}

test_lock_has_no_other_platform() {
  if grep -qE '^(darwin-amd64|darwin-arm64|linux-arm64) = ' "$real_lock"; then
    echo '  tools.lock names a platform that is not supported' >&2
    exit 1
  fi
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

# --- govulncheck: built from source, pinned by the binary hash only -------
# These cases build the real tool, so they need the module cache the
# installer filled. They never use the network: GOPROXY is a file URL on the
# cache and the checksum database is off.
gv_lock_hash() { # <platform>
  awk -v k="$1" '
    $0 == "[tools.govulncheck.sha256]" { in_s = 1; next }
    /^\[/ { in_s = 0 }
    in_s && $1 == k { gsub(/"/, "", $3); print $3 }' "$real_lock"
}

gv_goversion() {
  awk '$0 == "[tools.govulncheck]" { in_s = 1; next } /^\[/ { in_s = 0 }
    in_s && $1 == "go" { gsub(/"/, "", $3); print $3 }' "$real_lock"
}

gv_offline_install() { # <bin dir> <lock> <platform>
  local modcache
  modcache=$(go env GOMODCACHE)
  [ -d "$modcache/cache/download/golang.org/x/vuln/@v" ] || {
    echo '  module cache is empty: run .devsecops/install-tools.sh first' >&2
    exit 1
  }
  GOPROXY=file://$modcache/cache/download GOSUMDB=off \
    GOCACHE=$tmp/gocache TOOLS_LOCK=$2 TOOLS_BIN=$1 \
    BOOTSTRAP_PLATFORM=$3 PROJECT_ROOT=$root bash "$installer" 2>&1
}

gv_only_lock() { # <file> <hash>: the real govulncheck entry, one hash
  awk '
    /^\[tools\./ { keep = ($0 ~ /^\[tools\.govulncheck/) }
    keep' "$real_lock" >"$1"
  [ -z "${2:-}" ] ||
    sed -i.bak "s/^linux-amd64 = .*/linux-amd64 = \"$2\"/" "$1"
  sed -i.bak '1i version = 1\n' "$1"
}

test_govulncheck_lock_entry_is_pinned_to_a_toolchain() {
  [ "$(lock_build govulncheck)" = go-install ] ||
    { echo '  govulncheck has no build = "go-install"' >&2; exit 1; }
  case $(gv_goversion) in
    [0-9]*.[0-9]*.[0-9]*) ;;
    *) echo '  govulncheck has no go toolchain version' >&2; exit 1 ;;
  esac
}

test_govulncheck_builds_to_the_pinned_hash() {
  local platform=linux-amd64 out status dir=$tmp/gv-ok
  gv_only_lock "$dir.lock"
  out=$(gv_offline_install "$dir/bin" "$dir.lock" "$platform")
  status=$?
  assert_status 0 "$status"
  assert_contains "$out" 'govulncheck 1.10.0 installed'
  [ -x "$dir/bin/govulncheck" ] ||
    { echo '  govulncheck not installed' >&2; exit 1; }
  [ "$(sha "$dir/bin/govulncheck")" = "$(gv_lock_hash "$platform")" ] ||
    { echo '  installed binary differs from the lock' >&2; exit 1; }
}

test_govulncheck_wrong_hash_names_tool_and_platform() {
  local platform=linux-amd64 out status dir=$tmp/gv-bad
  gv_only_lock "$dir.lock" \
    0000000000000000000000000000000000000000000000000000000000000000
  out=$(gv_offline_install "$dir/bin" "$dir.lock" "$platform")
  status=$?
  assert_status 1 "$status"
  assert_contains "$out" "sha256 mismatch for govulncheck on $platform"
  [ ! -e "$dir/bin/govulncheck" ] ||
    { echo '  mismatching binary installed' >&2; exit 1; }
}

# A variable that changes the compiler or linker output must not change the
# hash: build_go_tool sets each one to its default. Each case builds with the
# polluted variable and expects the hash of the lock.
gv_polluted_build_matches_lock() { # <platform> <VAR=value>...
  local platform=$1 dir out pair
  shift
  dir=$(mktemp -d "$tmp/gv-polluted.XXXXXX")
  gv_only_lock "$dir/lock"
  out=$(
    for pair in "$@"; do export "${pair%%=*}=${pair#*=}"; done
    gv_offline_install "$dir/bin" "$dir/lock" "$platform"
  ) || true
  [ -x "$dir/bin/govulncheck" ] || {
    printf '  govulncheck not installed with %s\n%s\n' "$*" "$out" >&2
    exit 1
  }
  [ "$(sha "$dir/bin/govulncheck")" = "$(gv_lock_hash "$platform")" ] ||
    { echo "  hash differs from the lock with $*" >&2; exit 1; }
}

test_govulncheck_hash_ignores_goamd64() {
  gv_polluted_build_matches_lock linux-amd64 GOAMD64=v3
}

test_govulncheck_hash_ignores_goflags() {
  gv_polluted_build_matches_lock linux-amd64 GOFLAGS=-ldflags=-s
}

test_govulncheck_hash_ignores_goexperiment() {
  gv_polluted_build_matches_lock linux-amd64 GOEXPERIMENT=nodwarf5
}

test_govulncheck_hash_ignores_gofips140() {
  gv_polluted_build_matches_lock linux-amd64 GOFIPS140=v1.0.0
}

test_govulncheck_hash_ignores_the_go_env_file() {
  printf 'GOFLAGS=-ldflags=-s\nGOAMD64=v3\n' >"$tmp/polluted.goenv"
  gv_polluted_build_matches_lock linux-amd64 GOENV="$tmp/polluted.goenv"
}

run_case test_installs_a_matching_binary
run_case test_tampered_binary_fails
run_case test_missing_hash_for_platform_fails
run_case test_unsupported_platform_fails
run_case test_other_platforms_are_unsupported_and_install_nothing
run_case test_darwin_machine_is_unsupported
run_case test_arm_machine_is_unsupported
run_case test_missing_lock_fails
run_case test_tampered_archive_fails_before_extraction
run_case test_missing_archive_hash_fails
run_case test_missing_sha256sum_fails
run_case test_zip_archive_installs
run_case test_zip_archive_with_tampered_binary_fails
run_case test_lock_pins_every_archive_on_linux_amd64
run_case test_lock_pins_every_tool_on_linux_amd64
run_case test_lock_has_no_other_platform
run_case test_lock_records_where_each_hash_came_from
run_case test_govulncheck_lock_entry_is_pinned_to_a_toolchain
run_case test_govulncheck_builds_to_the_pinned_hash
run_case test_govulncheck_wrong_hash_names_tool_and_platform
run_case test_govulncheck_hash_ignores_goamd64
run_case test_govulncheck_hash_ignores_goflags
run_case test_govulncheck_hash_ignores_goexperiment
run_case test_govulncheck_hash_ignores_gofips140
run_case test_govulncheck_hash_ignores_the_go_env_file

printf '%d case(s), %d failure(s)\n' "$total" "$failures"
[ "$failures" -eq 0 ]
