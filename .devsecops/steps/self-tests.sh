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

failed=0
for file in "${files[@]}"; do
  printf 'self-tests: running %s\n' "${file#"$root/"}"
  if ! bash "$file"; then
    printf 'self-tests: %s failed\n' "${file#"$root/"}" >&2
    failed=$((failed + 1))
  fi
done

if ((failed)); then
  printf 'self-tests: %d test file(s) failed\n' "$failed" >&2
  exit 1
fi
printf 'self-tests: %d test file(s) passed\n' "${#files[@]}"
