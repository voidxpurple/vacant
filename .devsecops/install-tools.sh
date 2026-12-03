#!/usr/bin/env bash
# Install every tool pinned in .devsecops/tools.lock (R-029) into one
# directory. The lock holds two sha256 values per tool and platform: the
# archive (checked before it is extracted) and the extracted binary (checked
# before it is installed). A different hash fails the install and nothing
# is placed in the directory.
# A tool with no release asset has `build = "go-install"` in the lock and no
# archive. It is built from its module with
#   go install -trimpath <module>@v<version>
# under the pinned toolchain (GOTOOLCHAIN=go<go>) with CGO_ENABLED=0, and the
# sha256 of the binary must match the lock for the platform. -trimpath keeps
# the build directory and the module cache path out of the binary, which is
# what makes the hash the same on every machine. GOPROXY, GOSUMDB and GOCACHE
# are taken from the environment, so the self-tests build offline.
# TOOLS_LOCK, TOOLS_BIN and BOOTSTRAP_PLATFORM override the lock, the target
# directory and the platform. TOOLS_ARCHIVE_DIR supplies already downloaded
# archives, which is how the self-tests run without the network.
# GITHUB_PATH receives the directory when running in GitHub Actions.
set -u -o pipefail

fail() {
  printf 'install-tools: %s\n' "$1" >&2
  exit 1
}

root=${PROJECT_ROOT:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}
lock=${TOOLS_LOCK:-$root/.devsecops/tools.lock}
bin_dir=${TOOLS_BIN:-${RUNNER_TEMP:-${TMPDIR:-/tmp}}/vacant-tools/bin}
archive_dir=${TOOLS_ARCHIVE_DIR:-}
tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-install-tools.XXXXXX") ||
  fail 'cannot create a temporary directory'
trap 'rm -rf "$tmp"' EXIT HUP INT TERM

detect_platform() {
  local os arch
  case $(uname -s) in
    Linux) os=linux ;;
    Darwin) os=darwin ;;
    *) fail 'unsupported platform: operating system' ;;
  esac
  case $(uname -m) in
    x86_64 | amd64) arch=amd64 ;;
    arm64 | aarch64) arch=arm64 ;;
    *) fail 'unsupported platform: CPU architecture' ;;
  esac
  printf '%s-%s\n' "$os" "$arch"
}

# lock_value <lock> <section> <key>
lock_value() {
  awk -v section="[$2]" -v key="$3" '
    $0 == section { inside = 1; next }
    /^\[/ { inside = 0 }
    inside && $1 == key && $2 == "=" {
      value = $3
      gsub(/"/, "", value)
      print value
      exit
    }
  ' "$1"
}

lock_tools() {
  awk '/^\[tools\.[^.]*\]$/ {
    name = $0
    sub(/^\[tools\./, "", name)
    sub(/\]$/, "", name)
    print name
  }' "$1"
}

hash_file() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{ print $1 }'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{ print $1 }'
  else
    fail 'no sha256 tool is available'
  fi
}

extract_binary() {
  local tool=$1 archive=$2 dir=$3 binary
  mkdir -p "$dir" || fail "cannot create $dir"
  case $archive in
    *.zip)
      command -v unzip >/dev/null 2>&1 ||
        fail "unzip is not installed; it is needed to extract $archive"
      unzip -oq "$archive" -d "$dir" || fail "cannot unzip $archive"
      ;;
    *.tar.gz) tar -xzf "$archive" -C "$dir" || fail "cannot untar $archive" ;;
    *) fail "unsupported archive '$archive'" ;;
  esac
  binary=$(find "$dir" -type f -name "$tool" -print | head -n 1)
  [[ -n $binary ]] || fail "no $tool binary in $archive"
  printf '%s\n' "$binary"
}

# build_go_tool <tool> <platform> <dir>: builds the tool for the platform
# and prints the path of the binary.
build_go_tool() {
  local tool=$1 platform=$2 dir=$3 module version goversion modcache binary
  module=$(lock_value "$lock" "tools.$tool" module)
  version=$(lock_value "$lock" "tools.$tool" version)
  goversion=$(lock_value "$lock" "tools.$tool" go)
  [[ -n $module && -n $goversion ]] ||
    fail "tools.lock has no module or go version for $tool"
  command -v go >/dev/null 2>&1 ||
    fail "go is not installed; it is needed to build $tool"
  modcache=$(go env GOMODCACHE) || fail 'cannot read GOMODCACHE'
  # No GOBIN: go install refuses to cross-compile into it. The module cache
  # keeps its own place so a temporary GOPATH does not download again.
  # Every variable that changes the compiler or linker output is set to its
  # default, so the hash does not depend on the machine: GOAMD64 and GOARM64
  # (instruction level), GOFLAGS (ldflags, tags, gcflags), GOEXPERIMENT,
  # GOFIPS140, and GOENV=off so `go env -w` settings are not read either.
  env -u GOBIN GOENV=off GOFLAGS= GOEXPERIMENT= GOFIPS140=off \
    GOAMD64=v1 GOARM64=v8.0 GOTOOLCHAIN="go$goversion" CGO_ENABLED=0 \
    GOPATH="$dir/gopath" GOMODCACHE="$modcache" \
    GOOS="${platform%-*}" GOARCH="${platform#*-}" \
    go install -trimpath "$module@v$version" >&2 ||
    fail "go install failed for $tool $version on $platform"
  binary=$(find "$dir/gopath/bin" -type f -name "$tool" -print | head -n 1)
  [[ -n $binary ]] || fail "go install produced no $tool binary"
  printf '%s\n' "$binary"
}

[[ -f $lock ]] || fail "missing tools.lock: $lock"
platform=${BOOTSTRAP_PLATFORM:-}
[[ -n $platform ]] || platform=$(detect_platform)
case $platform in
  linux-amd64 | linux-arm64 | darwin-amd64 | darwin-arm64) ;;
  *) fail "unsupported platform: $platform" ;;
esac

names=$(lock_tools "$lock")
[[ -n $names ]] || fail 'tools.lock has no tools'

# Verify every tool before installing any, so a bad hash leaves the target
# directory untouched.
staged=()
while IFS= read -r name; do
  [[ -n $name ]] || continue
  version=$(lock_value "$lock" "tools.$name" version)
  [[ -n $version ]] || fail "tools.lock has no version for $name"
  expected=$(lock_value "$lock" "tools.$name.sha256" "$platform")
  [[ -n $expected ]] || fail "no sha256 for $name on $platform"
  if [[ $(lock_value "$lock" "tools.$name" build) == go-install ]]; then
    binary=$(build_go_tool "$name" "$platform" "$tmp/build-$name") ||
      exit 1
    actual=$(hash_file "$binary")
    [[ $actual == "$expected" ]] ||
      fail "sha256 mismatch for $name on $platform (expected $expected, got $actual)"
    staged+=("$name $version $binary")
    continue
  fi
  expected_archive=$(lock_value "$lock" "tools.$name.archive-sha256" "$platform")
  [[ -n $expected_archive ]] || fail "no archive sha256 for $name on $platform"
  asset=$(lock_value "$lock" "tools.$name.asset" "$platform")
  [[ -n $asset ]] || fail "no asset for $name on $platform"

  archive=$tmp/$name-$asset
  if [[ -n $archive_dir && -f $archive_dir/$asset ]]; then
    cp "$archive_dir/$asset" "$archive" || fail "cannot copy $asset"
  else
    repo=$(lock_value "$lock" "tools.$name" repo)
    tag=$(lock_value "$lock" "tools.$name" tag)
    [[ -n $repo && -n $tag ]] || fail "tools.lock has no repo or tag for $name"
    url=https://github.com/$repo/releases/download/$tag/$asset
    curl -fsSL "$url" -o "$archive" || fail "download failed: $url"
  fi

  actual_archive=$(hash_file "$archive")
  [[ $actual_archive == "$expected_archive" ]] ||
    fail "archive sha256 mismatch for $name on $platform (expected $expected_archive, got $actual_archive)"

  binary=$(extract_binary "$name" "$archive" "$tmp/extract-$name")
  actual=$(hash_file "$binary")
  [[ $actual == "$expected" ]] ||
    fail "sha256 mismatch for $name on $platform (expected $expected, got $actual)"
  staged+=("$name $version $binary")
done <<<"$names"

mkdir -p "$bin_dir" || fail "cannot create $bin_dir"
for entry in "${staged[@]}"; do
  read -r name version binary <<<"$entry"
  install -m 755 "$binary" "$bin_dir/$name" ||
    fail "cannot install $name into $bin_dir"
  printf 'install-tools: %s %s installed\n' "$name" "$version"
done

if [[ -n ${GITHUB_PATH:-} ]]; then
  printf '%s\n' "$bin_dir" >>"$GITHUB_PATH" ||
    fail "cannot add $bin_dir to GITHUB_PATH"
fi
printf 'install-tools: binaries in %s\n' "$bin_dir"
