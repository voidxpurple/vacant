#!/usr/bin/env bash
# Output helpers for the pipeline runner. Sourced, never executed.
#
# RUNNER_COLOR selects when ANSI colors are used:
#   auto    only when stdout is a terminal (default)
#   always  always, so self-tests and CI logs keep the codes
#   never   never
#
# A step prints exactly one label: [ OK ] green, [FAIL] red, [SKIP]
# yellow and [BLOCKED] purple. Section headers are bold cyan.

set -u

case ${RUNNER_COLOR:-auto} in
  always) LOG_COLOR=1 ;;
  never) LOG_COLOR=0 ;;
  *)
    if [[ -t 1 ]]; then
      LOG_COLOR=1
    else
      LOG_COLOR=0
    fi
    ;;
esac

if ((LOG_COLOR)); then
  C_RESET=$'\033[0m'
  C_RED=$'\033[31m'
  C_GREEN=$'\033[32m'
  C_YELLOW=$'\033[33m'
  C_PURPLE=$'\033[35m'
  C_HEADER=$'\033[1;36m'
else
  C_RESET=''
  C_RED=''
  C_GREEN=''
  C_YELLOW=''
  C_PURPLE=''
  C_HEADER=''
fi

# header <text>: bold cyan section header.
header() {
  printf '%s==== %s ====%s\n' "$C_HEADER" "$*" "$C_RESET"
}

# state_tag <STATE>: the one label a step prints.
state_tag() {
  case $1 in
    OK) printf '%s[ OK ]%s' "$C_GREEN" "$C_RESET" ;;
    FAIL) printf '%s[FAIL]%s' "$C_RED" "$C_RESET" ;;
    SKIP) printf '%s[SKIP]%s' "$C_YELLOW" "$C_RESET" ;;
    BLOCKED) printf '%s[BLOCKED]%s' "$C_PURPLE" "$C_RESET" ;;
    *) printf '[%s]' "$1" ;;
  esac
}
