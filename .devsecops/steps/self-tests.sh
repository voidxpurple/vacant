#!/usr/bin/env bash
# Pipeline step: run every shell self-test (*.test.sh) under hooks/tests,
# .devsecops/tests and tests. Exit 0 when all pass, 1 when any fails or none
# is found. SELF_TESTS_ROOT overrides PROJECT_ROOT so the self-tests of this
# step can run against fixtures.
#
# A test file may declare the paths it reads in a line `# inputs: <pathspec>
# ...` among its first 20 lines. When the runner knows the changed paths
# (PIPELINE_CHANGED_FILE) and none matches the inputs of a file, the file
# itself, the step, the runner, the engine, the logging helper or lib/, the
# file is skipped. A file with no such line always runs.
set -u -o pipefail

# shellcheck source=../engine.sh
source "$(dirname "${BASH_SOURCE[0]}")/../engine.sh"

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

priority=(install-tools go-steps go-test-step agents-parity-cases
  go-coverage-step)
ordered=()
for name in "${priority[@]}"; do
  for file in "${files[@]}"; do
    [[ ${file##*/} == "$name.test.sh" ]] && ordered+=("$file")
  done
done
for file in "${files[@]}"; do
  [[ " ${ordered[*]:-} " == *" $file "* ]] || ordered+=("$file")
done
files=("${ordered[@]}")

seconds() {
  local ms=$(($1 / 1000000))
  printf '%d.%d' $((ms / 1000)) $((ms % 1000 / 100))
}

max_jobs=${SELF_TESTS_JOBS:-$(nproc 2>/dev/null || printf 1)}
[[ $max_jobs =~ ^[0-9]+$ ]] && ((max_jobs >= 1)) || max_jobs=1

work=$(mktemp -d "${TMPDIR:-/tmp}/vacant-self-tests-step.XXXXXX") || exit 1
trap 'rm -rf "$work"' EXIT HUP INT TERM

run_file() {
  local index=$1 file=$2 start rc elapsed
  start=$(date +%s%N)
  bash "$file" >"$work/$index.out" 2>"$work/$index.err"
  rc=$?
  elapsed=$(($(date +%s%N) - start))
  printf '%d %d\n' "$rc" "$elapsed" >"$work/$index.res"
  engine_progress "ended ${file#"$root/"} in $(seconds "$elapsed")s"
}

# declared_inputs <file>: the inputs of the first declaration in its first
# 20 lines; prints nothing when it declares none.
declared_inputs() {
  head -n 20 "$1" | sed -n 's/^# inputs:[[:space:]]*//p' | head -n 1
}

# is_skipped <file>: succeeds when the file declares inputs, the changed paths
# are known and none of them is an input of the file.
is_skipped() {
  local file=$1 inputs
  local -a specs
  inputs=$(declared_inputs "$file")
  [[ -n $inputs ]] || return 1
  engine_changed_known || return 1
  read -r -a specs <<<"$inputs ${file#"$root/"} .devsecops/steps/self-tests.sh $(engine_implicit_inputs)"
  ! engine_inputs_changed "${specs[@]}"
}

failed=0
skipped=0
timings=()
suite_start=$(date +%s%N)
for index in "${!files[@]}"; do
  if is_skipped "${files[$index]}"; then
    printf 'skipped\n' >"$work/$index.skip"
    continue
  fi
  while (($(jobs -rp | wc -l) >= max_jobs)); do
    wait -n
  done
  engine_progress "starting ${files[$index]#"$root/"}"
  run_file "$index" "${files[$index]}" &
done
wait
suite_elapsed=$(($(date +%s%N) - suite_start))

for index in "${!files[@]}"; do
  name=${files[$index]#"$root/"}
  if [[ -e $work/$index.skip ]]; then
    skipped=$((skipped + 1))
    printf 'self-tests: %s skipped: no input changed\n' "$name"
    timings+=("0 skipped $name")
    continue
  fi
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
done < <(printf '%s\n' "${timings[@]}" | grep -v '^0 skipped ' |
  sort -rn -k1,1 | head -n 5)

if ((failed)); then
  printf 'self-tests: %d test file(s) failed\n' "$failed" >&2
  exit 1
fi
ran=$((${#files[@]} - skipped))
if ((skipped)); then
  printf 'self-tests: %d test file(s) passed, %d skipped\n' "$ran" "$skipped"
else
  printf 'self-tests: %d test file(s) passed\n' "$ran"
fi
