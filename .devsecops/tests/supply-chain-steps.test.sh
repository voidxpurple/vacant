#!/usr/bin/env bash
# Self-tests of the SBOM and vulnerability steps (R-029). Fixture modules,
# a file:// module proxy and a local vulnerability database: no network.
set -u
LC_ALL=C
export LC_ALL

# Preflight: a missing tool is a failure with a clear line, never a skip.
preflight() {
  local tool how
  for tool in go zip cyclonedx-gomod govulncheck; do
    command -v "$tool" >/dev/null 2>&1 && continue
    case $tool in
      go) how='install the Go toolchain from https://go.dev/dl/' ;;
      zip) how='install the zip package of your system' ;;
      cyclonedx-gomod)
        how='run .devsecops/install-tools.sh, or go install github.com/CycloneDX/cyclonedx-gomod/cmd/cyclonedx-gomod@v1.12.0' ;;
      govulncheck)
        how='go install golang.org/x/vuln/cmd/govulncheck@v1.10.0' ;;
    esac
    printf 'supply-chain-steps: %s is not on PATH: %s\n' "$tool" "$how" >&2
    exit 1
  done
}
preflight

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd) || exit 1
sbom=$root/.devsecops/steps/sbom.sh
vuln=$root/.devsecops/steps/vulnerability.sh
runner=$root/.devsecops/runner.sh
tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-supply.XXXXXX") || exit 1
trap 'chmod -R u+w "$tmp" 2>/dev/null; rm -rf "$tmp"' EXIT HUP INT TERM
export GOFLAGS=-mod=mod GOCACHE=$tmp/cache GOPATH=$tmp/gopath
export GOPROXY=file://$tmp/proxy GOSUMDB=off GOTELEMETRY=off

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

# The dependency of the dirty module, served by the file:// proxy.
dep=$tmp/proxy/example.test/dep/@v
mkdir -p "$dep" "$tmp/depsrc"
printf 'module example.test/dep\n\ngo 1.21\n' >"$tmp/depsrc/go.mod"
printf 'package dep\n\nfunc Bad() int { return 1 }\n\nfunc Good() int { return 2 }\n' >"$tmp/depsrc/dep.go"
printf '{"Version":"v1.0.0","Time":"2020-01-01T00:00:00Z"}\n' \
  >"$dep/v1.0.0.info"
cp "$tmp/depsrc/go.mod" "$dep/v1.0.0.mod"
(cd "$tmp" && mkdir -p zip/example.test/dep@v1.0.0 &&
  cp depsrc/go.mod depsrc/dep.go zip/example.test/dep@v1.0.0/ &&
  cd zip && zip -qrD "$dep/v1.0.0.zip" example.test) || exit 1

# The local vulnerability database: one advisory for example.test/dep Bad.
db=$tmp/db
mkdir -p "$db/index" "$db/ID"
cat >"$db/ID/GO-2099-0001.json" <<'J'
{"schema_version":"1.3.1","id":"GO-2099-0001","modified":"2099-01-01T00:00:00Z","published":"2099-01-01T00:00:00Z","summary":"fixture advisory","details":"fixture advisory","affected":[{"package":{"name":"example.test/dep","ecosystem":"Go"},"ranges":[{"type":"SEMVER","events":[{"introduced":"0"}]}],"ecosystem_specific":{"imports":[{"path":"example.test/dep","symbols":["Bad"]}]}}],"database_specific":{"url":"https://example.test/GO-2099-0001"}}
J
printf '{"modified":"2099-01-01T00:00:00Z"}' >"$db/index/db.json"
printf '[{"path":"example.test/dep","vulns":[{"id":"GO-2099-0001","modified":"2099-01-01T00:00:00Z","fixed":"1.0.1"}]}]' \
  >"$db/index/modules.json"
printf '[{"id":"GO-2099-0001","modified":"2099-01-01T00:00:00Z","aliases":[]}]' \
  >"$db/index/vulns.json"

# clean <name>: a module without dependencies.
clean() {
  mkdir -p "$tmp/$1"
  printf 'module example.test/%s\n\ngo 1.21\n' "$1" >"$tmp/$1/go.mod"
  printf 'package main\n\nfunc main() {}\n' >"$tmp/$1/main.go"
}

# dirty <name>: a module that calls the vulnerable function of the dep.
dirty() {
  mkdir -p "$tmp/$1"
  printf 'module example.test/%s\n\ngo 1.21\n\nrequire example.test/dep v1.0.0\n' \
    "$1" >"$tmp/$1/go.mod"
  printf 'package main\n\nimport "example.test/dep"\n\nfunc main() { _ = dep.Bad() }\n' \
    >"$tmp/$1/main.go"
  (cd "$tmp/$1" && go mod tidy >/dev/null 2>&1) || return 1
}

# unreached <name>: imports the dep but never calls the vulnerable Bad.
unreached() {
  mkdir -p "$tmp/$1"
  printf 'module example.test/%s\n\ngo 1.21\n\nrequire example.test/dep v1.0.0\n' \
    "$1" >"$tmp/$1/go.mod"
  printf 'package main\n\nimport "example.test/dep"\n\nfunc main() { _ = dep.Good() }\n' \
    >"$tmp/$1/main.go"
  (cd "$tmp/$1" && go mod tidy >/dev/null 2>&1) || return 1
}

run_vuln() {
  GO_ROOT=$tmp/$1 PROJECT_ROOT=$tmp/$1 RUNNER_MODE=ci \
    GOVULNCHECK_DB=file://$db bash "$vuln" 2>&1
}

run_sbom() {
  GO_ROOT=$tmp/$1 PROJECT_ROOT=$tmp/$1 RUNNER_MODE=ci bash "$sbom" 2>&1
}

test_sbom_is_written_to_the_build_output() {
  clean sbomok
  local out rc
  out=$(run_sbom sbomok)
  rc=$?
  assert_status 0 "$rc"
  [ -s "$tmp/sbomok/bin/sbom.cdx.json" ] || {
    printf '  no SBOM in bin/\n' >&2
    exit 1
  }
  assert_contains "$(cat "$tmp/sbomok/bin/sbom.cdx.json")" CycloneDX
}

test_sbom_lists_the_dependencies() {
  dirty sbomdep
  local out rc
  out=$(run_sbom sbomdep)
  rc=$?
  assert_status 0 "$rc"
  assert_contains "$(cat "$tmp/sbomdep/bin/sbom.cdx.json")" example.test/dep
}

test_sbom_out_overrides_the_path() {
  clean sbomout
  local out rc
  out=$(SBOM_OUT=$tmp/elsewhere/s.json run_sbom sbomout)
  rc=$?
  assert_status 0 "$rc"
  [ -s "$tmp/elsewhere/s.json" ] || exit 1
}

test_sbom_missing_tool_fails() {
  clean sbomnotool
  local out rc
  out=$(CYCLONEDX_GOMOD=/nonexistent/cyclonedx-gomod run_sbom sbomnotool)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'not installed'
}

test_sbom_failing_tool_fails() {
  clean sbombroken
  printf '#!/bin/sh\nexit 3\n' >"$tmp/broken-tool"
  chmod +x "$tmp/broken-tool"
  local out rc
  out=$(CYCLONEDX_GOMOD=$tmp/broken-tool run_sbom sbombroken)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'cyclonedx-gomod failed'
}

test_sbom_without_module_is_skipped() {
  mkdir -p "$tmp/nomod"
  local out rc
  out=$(run_sbom nomod)
  rc=$?
  assert_status 10 "$rc"
}

test_vulnerability_clean_module_passes() {
  clean vulnok
  local out rc
  out=$(run_vuln vulnok)
  rc=$?
  assert_status 0 "$rc"
}

test_vulnerability_known_advisory_fails() {
  dirty vulnbad
  local out rc
  out=$(run_vuln vulnbad)
  rc=$?
  [ "$rc" -ne 0 ] || {
    printf '  expected a failure\n' >&2
    exit 1
  }
  assert_contains "$out" GO-2099-0001
}

test_vulnerability_missing_tool_fails() {
  clean vulnnotool
  local out rc
  out=$(GOVULNCHECK=/nonexistent/govulncheck run_vuln vulnnotool)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'not installed'
}

test_vulnerability_unreachable_advisory_passes() {
  unreached vulnunreached
  local out rc
  out=$(run_vuln vulnunreached)
  rc=$?
  assert_status 0 "$rc"
}

test_vulnerability_scan_error_fails() {
  clean vulnerr
  local out rc
  out=$(GO_ROOT=$tmp/vulnerr PROJECT_ROOT=$tmp/vulnerr RUNNER_MODE=ci \
    GOVULNCHECK_DB=file://$tmp/no-such-db bash "$vuln" 2>&1)
  rc=$?
  [ "$rc" -ne 0 ] || {
    printf '  expected a failure\n' >&2
    exit 1
  }
  case $out in
    *'No vulnerabilities found'*)
      printf '  a scan error reported no vulnerabilities\n' >&2
      exit 1
      ;;
  esac
}

test_vulnerability_without_module_is_skipped() {
  mkdir -p "$tmp/nomodv"
  local out rc
  out=$(run_vuln nomodv)
  rc=$?
  assert_status 10 "$rc"
}

test_only_ci_registers_both_steps() {
  local id
  for id in sbom vulnerability; do
    assert_contains "$(cat "$runner")" "register_step \"ci\" $id "
  done
}

for t in $(declare -F | awk '$3 ~ /^test_/ {print $3}'); do
  run_case "$t"
done
printf '%d case(s), %d failure(s)\n' "$total" "$failures"
[ "$failures" -eq 0 ]
