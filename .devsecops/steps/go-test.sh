#!/usr/bin/env bash
# Pipeline step: go test with the race detector and shuffled order (R-026).
# A module with no tests fails, and so does a skipped test: the step never
# passes -short, -skip or -run, rejects them in GOFLAGS, rejects skip calls
# in test files, and fails on any test that reports SKIP at run time.
set -u -o pipefail
# shellcheck source=../lib/go.sh
source "$(dirname "${BASH_SOURCE[0]}")/../lib/go.sh"
go_setup go-test

case ${GOFLAGS:-} in
  *-short* | *-skip* | *-run* | *-test.*)
    printf 'go-test: GOFLAGS must not narrow the tests: %s\n' "$GOFLAGS" >&2
    exit 1
    ;;
esac

bad=0
while IFS= read -r hit; do
  printf 'go-test: skipped test at %s\n' "$hit" >&2
  bad=1
done < <(find . -type f -name '*_test.go' -print0 |
  xargs -0 -r grep -HnE '\.Skip(Now|f)?\(' 2>/dev/null || true)
((bad == 0)) || {
  printf 'go-test: skipped tests are not allowed\n' >&2
  exit 1
}

print_failure_summary() {
  local limit=${ENGINE_TAIL_LINES:-25}
  printf '%s\n' "$1" | awk -v limit="$limit" '
    function reset_pkg() {
      shuffle = ""
      race = 0
      panic_seen = 0
      ntests = 0
      delete cur_tests
    }
    function format_pkg(p,    meta, line) {
      meta = ""
      if (pkg_shuffle[p] != "") {
        meta = "-test.shuffle " pkg_shuffle[p]
      }
      if (pkg_race[p]) {
        meta = (meta == "" ? "data race" : meta ", data race")
      }
      if (pkg_panic[p]) {
        meta = (meta == "" ? "panic" : meta ", panic")
      }
      if (pkg_reason[p] != "") {
        meta = (meta == "" ? pkg_reason[p] : meta ", " pkg_reason[p])
      }
      line = "  FAIL " pkg_name[p]
      if (meta != "") {
        line = line " (" meta ")"
      }
      return line
    }
    BEGIN {
      if (limit < 3) {
        limit = 3
      }
      pcount = 0
      tcount = 0
      reset_pkg()
    }
    /^-test\.shuffle [^[:space:]]+/ {
      shuffle = $2
      next
    }
    /^WARNING: DATA RACE$/ {
      race = 1
      next
    }
    /^panic: / {
      panic_seen = 1
      next
    }
    /^[[:space:]]*--- FAIL: [^[:space:]]+/ {
      name = $0
      sub(/^[[:space:]]*--- FAIL: /, "", name)
      sub(/ \([^)]*\)$/, "", name)
      cur_tests[++ntests] = name
      next
    }
    /^(ok|\?)[[:space:]]/ {
      reset_pkg()
      next
    }
    /^FAIL\t/ {
      pkg = $2
      reason = ""
      if (match($0, /\[[^\]]+\]$/)) {
        reason = substr($0, RSTART + 1, RLENGTH - 2)
      }
      p = ++pcount
      pkg_name[p] = pkg
      pkg_shuffle[p] = shuffle
      pkg_race[p] = race
      pkg_panic[p] = panic_seen
      pkg_reason[p] = reason
      pkg_ntests[p] = ntests
      for (i = 1; i <= ntests; i++) {
        pkg_tests[p, i] = cur_tests[i]
      }
      tcount += ntests
      reset_pkg()
      next
    }
    END {
      print "go-test: failure summary"
      if (pcount == 0) {
        print "  no package failure summary available"
        exit 0
      }
      if (1 + pcount > limit || (1 + pcount == limit && tcount > 0)) {
        shown = limit - 2
        for (p = 1; p <= shown; p++) {
          print format_pkg(p)
        }
        omitted_pkgs = pcount - shown
        if (tcount > 0) {
          printf "  ... and %d more failed package(s), %d failing test(s) omitted\n", omitted_pkgs, tcount
        } else {
          printf "  ... and %d more failed package(s) omitted\n", omitted_pkgs
        }
        exit 0
      }
      for (p = 1; p <= pcount; p++) {
        print format_pkg(p)
      }
      if (tcount == 0) {
        exit 0
      }
      rem = limit - 1 - pcount
      emit_n = 0
      for (p = 1; p <= pcount; p++) {
        next_idx[p] = 1
      }
      while (emit_n < tcount) {
        progressed = 0
        for (p = 1; p <= pcount; p++) {
          if (next_idx[p] <= pkg_ntests[p]) {
            emit_n++
            ordered_pkg[emit_n] = pkg_name[p]
            ordered_test[emit_n] = pkg_tests[p, next_idx[p]]
            next_idx[p]++
            progressed = 1
          }
        }
        if (!progressed) {
          break
        }
      }
      if (tcount <= rem) {
        for (i = 1; i <= tcount; i++) {
          printf "  test %s: %s\n", ordered_pkg[i], ordered_test[i]
        }
      } else {
        show_tests = rem - 1
        for (i = 1; i <= show_tests; i++) {
          printf "  test %s: %s\n", ordered_pkg[i], ordered_test[i]
        }
        omitted_tests = tcount - show_tests
        printf "  ... and %d more failing test(s) omitted\n", omitted_tests
      }
    }
  '
}

out=$(go test -v -race -shuffle=on -count=1 ./... 2>&1)
rc=$?
if ((rc != 0)); then
  printf '%s\n' "$out"
  print_failure_summary "$out"
  exit 1
fi
if printf '%s\n' "$out" | grep -qE '^[[:space:]]*--- SKIP'; then
  printf '%s\n' "$out" | grep -E -- '--- SKIP' >&2
  printf 'go-test: a test was skipped at run time\n' >&2
  exit 1
fi
printf '%s\n' "$out" | grep -E '^(ok|\?)[[:space:]]'
if ! printf '%s\n' "$out" | grep -E '^ok[[:space:]]' |
  grep -qv 'no tests to run'; then
  printf 'go-test: the module has no tests\n' >&2
  exit 1
fi
