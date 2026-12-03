#!/usr/bin/env bash
# Helpers for steps that only matter when files of one kind are staged.
# Sourced by steps, never executed. bash 3.2 compatible (macOS /bin/bash).
#
# The filter applies to the pre-commit mode only. pre-push and ci always run
# the whole step, because they check what leaves the machine and ci cannot
# trust a local filter. Outside the runner (RUNNER_MODE unset) a step also
# runs whole.

# staged_skip_unless <what> <regex>...
# In pre-commit, exits 10 (SKIP, reason "no staged <what>") when no staged
# file matches any regular expression. The patterns are POSIX extended
# regular expressions matched with `[[ =~ ]]`: anchor both ends where a
# `case` glob was exact (`^Cargo\.toml$`) and anchor the end where it was a
# suffix (`\.rs$`). Deleted files do not count. When git cannot list the
# staged files, or a pattern is not a valid regular expression, the step
# runs: a failed filter must never hide a check.
staged_skip_unless() {
  local what=$1 files file pattern match_status
  shift
  [[ ${RUNNER_MODE:-} == pre-commit ]] || return 0
  files=$(git -c core.quotePath=false diff --cached --name-only \
    --diff-filter=ACMR 2>/dev/null) || return 0
  while IFS= read -r file; do
    [[ -n $file ]] || continue
    for pattern in "$@"; do
      [[ $file =~ $pattern ]]
      match_status=$?
      if (( match_status > 1 )); then
        return 0
      fi
      if (( match_status == 0 )); then
        return 0
      fi
    done
  done <<<"$files"
  printf 'no staged %s\n' "$what"
  exit 10
}

# staged_export <dir>: writes the staged version of every added, copied,
# modified or renamed file into <dir>, keeping its path. The index content
# is exported, so an unstaged edit or an untracked file is never included.
staged_export() {
  git -c core.quotePath=false diff --cached --name-only --diff-filter=ACMR \
    -z | git checkout-index --prefix="$1/" -z --stdin
}
