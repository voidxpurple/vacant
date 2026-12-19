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

failed=0
timings=()
suite_start=$(date +%s%N)
for file in "${files[@]}"; do
  name=${file#"$root/"}
  printf 'self-tests: running %s\n' "$name"
  start=$(date +%s%N)
  if bash "$file"; then
    verdict=passed
  else
    verdict=failed
    failed=$((failed + 1))
  fi
  elapsed=$(($(date +%s%N) - start))
  timings+=("$elapsed $name")
  if [[ $verdict == passed ]]; then
    printf 'self-tests: %s passed in %ss\n' "$name" "$(seconds "$elapsed")"
  else
    printf 'self-tests: %s failed in %ss\n' "$name" \
      "$(seconds "$elapsed")" >&2
    printf 'self-tests: %s failed\n' "$name" >&2
  fi
done
suite_elapsed=$(($(date +%s%N) - suite_start))

printf 'self-tests: total %ss\n' "$(seconds "$suite_elapsed")"
printf 'self-tests: slowest files\n'
while read -r elapsed name; do
  printf 'self-tests:   %ss %s\n' "$(seconds "$elapsed")" "$name"
done < <(printf '%s\n' "${timings[@]}" | sort -rn -k1,1 | head -n 5)

if ((failed)); then
  printf 'self-tests: %d test file(s) failed\n' "$failed" >&2
  exit 1
fi
printf 'self-tests: %d test file(s) passed\n' "${#files[@]}"
