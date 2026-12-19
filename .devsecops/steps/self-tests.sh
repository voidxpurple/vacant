#!/usr/bin/env bash
# Pipeline step: run every shell self-test (*.test.sh) under hooks/tests,
# .devsecops/tests and tests. Exit 0 when all pass, 1 when any fails or none
# is found. It never skips. SELF_TESTS_ROOT overrides PROJECT_ROOT so the
# self-tests of this step can run against fixtures.
set -u -o pipefail

root=${SELF_TESTS_ROOT:-${PROJECT_ROOT:-}}
if [[ -z $root ]]; then
  printf 'self-tests: PROJECT_ROOT is not set\n' >&2
  exit 1
fi

files=()
for dir in "$root/hooks/tests" "$root/.devsecops/tests" "$root/tests"; do
  [[ -d $dir ]] || continue
  while IFS= read -r file; do
    files+=("$file")
  done < <(find "$dir" -type f -name '*.test.sh' -print | LC_ALL=C sort)
done

if ((${#files[@]} == 0)); then
  printf 'self-tests: no *.test.sh files found under %s\n' "$root" >&2
  exit 1
fi

seconds() {
  local ms=$(($1 / 1000000))
  printf '%d.%d' $((ms / 1000)) $((ms % 1000 / 100))
}

max_jobs=${SELF_TESTS_JOBS:-$(nproc 2>/dev/null || printf 1)}
[[ $max_jobs =~ ^[0-9]+$ ]] && ((max_jobs >= 1)) || max_jobs=1

work=$(mktemp -d "${TMPDIR:-/tmp}/vacant-self-tests-step.XXXXXX") || exit 1
trap 'rm -rf "$work"' EXIT HUP INT TERM

run_file() {
  local index=$1 file=$2 start rc
  start=$(date +%s%N)
  bash "$file" >"$work/$index.out" 2>"$work/$index.err"
  rc=$?
  printf '%d %d\n' "$rc" $(($(date +%s%N) - start)) >"$work/$index.res"
}

failed=0
timings=()
suite_start=$(date +%s%N)
for index in "${!files[@]}"; do
  while (($(jobs -rp | wc -l) >= max_jobs)); do
    wait -n
  done
  run_file "$index" "${files[$index]}" &
done
wait
suite_elapsed=$(($(date +%s%N) - suite_start))

for index in "${!files[@]}"; do
  name=${files[$index]#"$root/"}
  read -r rc elapsed <"$work/$index.res"
  printf 'self-tests: running %s\n' "$name"
  cat "$work/$index.out"
  cat "$work/$index.err" >&2
  if ((rc == 0)); then
    verdict=passed
    printf 'self-tests: %s passed in %ss\n' "$name" "$(seconds "$elapsed")"
  else
    verdict=failed
    failed=$((failed + 1))
    printf 'self-tests: %s failed in %ss\n' "$name" \
      "$(seconds "$elapsed")" >&2
    printf 'self-tests: %s failed\n' "$name" >&2
  fi
  timings+=("$elapsed $verdict $name")
done

if [[ -n ${GITHUB_STEP_SUMMARY:-} ]]; then
  total_verdict=passed
  ((failed)) && total_verdict=failed
  {
    printf '### Self-tests\n\n| File | Seconds | Result |\n|---|---|---|\n'
    while read -r elapsed verdict name; do
      printf '| %s | %s | %s |\n' "$name" "$(seconds "$elapsed")" "$verdict"
    done < <(printf '%s\n' "${timings[@]}" | sort -rn -k1,1)
    printf '| Total | %s | %s |\n\n' "$(seconds "$suite_elapsed")" \
      "$total_verdict"
  } >>"$GITHUB_STEP_SUMMARY"
fi

printf 'self-tests: total %ss\n' "$(seconds "$suite_elapsed")"
printf 'self-tests: slowest files\n'
while read -r elapsed _ name; do
  printf 'self-tests:   %ss %s\n' "$(seconds "$elapsed")" "$name"
done < <(printf '%s\n' "${timings[@]}" | sort -rn -k1,1 | head -n 5)

if ((failed)); then
  printf 'self-tests: %d test file(s) failed\n' "$failed" >&2
  exit 1
fi
printf 'self-tests: %d test file(s) passed\n' "${#files[@]}"
