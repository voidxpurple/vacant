#!/usr/bin/env bash
# Pipeline step: statement coverage of at least 80% for the module and for
# every package, with no exclusions (R-025, ER-005). It fails on an
# exclusion file, a coverage ignore directive, a build constraint (a
# //go:build line or a GOOS/GOARCH file name suffix that leaves a Go file
# out of the build), or a GOFLAGS that changes what is built or measured.
# The percentages come from the merged profile and are compared exactly, not
# from the rounded figure that go test prints.
set -u -o pipefail
# shellcheck source=../lib/go.sh
source "$(dirname "${BASH_SOURCE[0]}")/../lib/go.sh"
go_setup go-coverage

THRESHOLD=80

case ${GOFLAGS:-} in
  *-tags* | *-coverpkg* | *-overlay* | *-run* | *-skip* | *-short* | *-test.*)
    printf 'go-coverage: GOFLAGS must not change the measure: %s\n' \
      "$GOFLAGS" >&2
    exit 1
    ;;
esac

bad=0
while IFS= read -r hit; do
  printf 'go-coverage: coverage exclusion file: %s\n' "${hit#./}" >&2
  bad=1
done < <(find . \( -name .git -o -name node_modules \) -prune -o -type f \
  \( -name '.codecov.yml' -o -name 'codecov.yml' -o -name '.codecov.yaml' \
  -o -name 'codecov.yaml' -o -name '.coverignore' -o -name '.covignore' \
  -o -name '.testcoverage.yml' -o -name '.testcoverage.yaml' \) -print |
  LC_ALL=C sort)

while IFS= read -r hit; do
  printf 'go-coverage: ignore directive or build constraint at %s\n' \
    "${hit#./}" >&2
  bad=1
done < <(find . -type f -name '*.go' -print0 | LC_ALL=C xargs -0 -r grep -HnE \
  '^[[:space:]]*(//[[:space:]]*(go:build|\+build)([[:space:]]|$)|//[[:space:]]*(coverage|cover|cov)[:-]?[[:space:]]*(ignore|exclude|off)|//[[:space:]]*no-?cover|.*LCOV_EXCL)' \
  2>/dev/null | LC_ALL=C sort || true)

# Files that go leaves out of the build, whatever the reason (a build tag or
# a _windows.go style suffix): their statements would never be measured.
while IFS= read -r hit; do
  printf 'go-coverage: file left out of the build: %s\n' "$hit" >&2
  bad=1
done < <(go list -e -f \
  '{{if .IgnoredGoFiles}}{{.ImportPath}} {{.IgnoredGoFiles}}{{end}}' \
  ./... 2>/dev/null | LC_ALL=C sort)

((bad == 0)) || {
  printf 'go-coverage: exclusions are not allowed\n' >&2
  exit 1
}

tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-cover.XXXXXX") || exit 1
trap 'rm -rf "$tmp"' EXIT HUP INT TERM

out=$(go test -count=1 -covermode=atomic -coverprofile="$tmp/cover.out" \
  ./... 2>&1)
rc=$?
if ((rc != 0)); then
  printf '%s\n' "$out"
  exit 1
fi

# One profile line per block: <file>:<range> <statements> <count>. A package
# with no test files still has its blocks, with count 0. Packages with no
# statements have no blocks and are not measured.
report=$(awk -v t="$THRESHOLD" '
  NR > 1 {
    file = $1
    sub(/:.*/, "", file)
    sub(/\/[^\/]*$/, "", file)
    key = $1
    if (!(key in seen)) { seen[key] = $2; owner[key] = file }
    if ($3 > 0) hit[key] = 1
  }
  END {
    for (k in seen) {
      p = owner[k]
      pkgAll[p] += seen[k]
      all += seen[k]
      if (hit[k]) { pkgCov[p] += seen[k]; cov += seen[k] }
    }
    for (p in pkgAll)
      if (pkgCov[p] * 100 < t * pkgAll[p])
        printf "pkg %s %.2f\n", p, 100 * pkgCov[p] / pkgAll[p]
    if (all > 0 && cov * 100 < t * all)
      printf "module - %.2f\n", 100 * cov / all
    printf "total - %.1f\n", (all > 0) ? 100 * cov / all : 100
  }' "$tmp/cover.out" | LC_ALL=C sort)

fail=0
total=100
while read -r kind name pct; do
  case $kind in
    pkg)
      printf 'go-coverage: %s has %s%% coverage, below %s%%\n' \
        "$name" "$pct" "$THRESHOLD" >&2
      fail=1
      ;;
    module)
      printf 'go-coverage: module has %s%% coverage, below %s%%\n' \
        "$pct" "$THRESHOLD" >&2
      fail=1
      ;;
    total) total=$pct ;;
  esac
done <<<"$report"
((fail == 0)) || exit 1
printf 'go-coverage: module %s%%, every package at least %s%%\n' \
  "$total" "$THRESHOLD"
