#!/usr/bin/env bash
# Dependency-graph executor. Sourced by runner.sh, never executed.
#
# A step is a bash script run as its own process from PROJECT_ROOT.
# Exit code 0 = OK, 10 = SKIP (the first non-empty output line is the
# reason) and anything else = FAIL.
#
# Dependencies are declared before the step that uses them, so an unknown
# id or a cycle is rejected when the step is added. The scheduler is
# sequential and needs bash 4.3 or later. A step runs when every dependency is
# OK or SKIP; a FAIL or BLOCKED dependency blocks it and the step does not
# run.
#
# A step may declare the paths it reads (pathspecs, 5th argument of
# engine_add_step). PIPELINE_CHANGED_FILE names a file with one changed path
# per line; when it is unset or unreadable the changed paths are unknown and
# every step runs. When they are known and none matches an input of a step,
# the step is skipped with the reason 'no input changed'. The script of the
# step, the runner, the engine, the logging helper and lib/ always count as
# inputs. A pathspec ends in / for a directory, or is a glob whose * also
# matches /.

set -u

ENGINE_SKIP_CODE=10
ENGINE_TAIL_LINES=25
ENGINE_IDS=()
ENGINE_LABEL=()
ENGINE_DEPS=()
ENGINE_SCRIPT=()
ENGINE_INPUTS=()
ENGINE_STATE=()
ENGINE_DETAIL=()
ENGINE_TMP=''
ENGINE_START=0

engine_die() {
  printf 'engine: %s\n' "$*" >&2
  exit 2
}

# engine_pos <id>: prints the index of a step and fails when unknown.
engine_pos() {
  local i
  for ((i = 0; i < ${#ENGINE_IDS[@]}; i++)); do
    if [[ ${ENGINE_IDS[$i]} == "$1" ]]; then
      printf '%d' "$i"
      return 0
    fi
  done
  return 1
}

# engine_changed_known: succeeds when the changed paths are known.
engine_changed_known() {
  [[ -n ${PIPELINE_CHANGED_FILE:-} && -r $PIPELINE_CHANGED_FILE ]]
}

# engine_path_matches <path> <pathspec>...: succeeds when a pathspec names
# the path itself, a directory above it or a glob that matches it.
engine_path_matches() {
  local path=$1 spec
  shift
  for spec in "$@"; do
    spec=${spec%/}
    case $path in
      $spec | "$spec"/*) return 0 ;;
    esac
  done
  return 1
}

# engine_inputs_changed <pathspec>...: succeeds when a changed path matches.
engine_inputs_changed() {
  local path
  while IFS= read -r path; do
    [[ -n $path ]] || continue
    engine_path_matches "$path" "$@" && return 0
  done <"$PIPELINE_CHANGED_FILE"
  return 1
}

# engine_implicit_inputs: the paths every step and every test file read.
engine_implicit_inputs() {
  printf '%s %s %s %s\n' .devsecops/runner.sh .devsecops/engine.sh \
    .devsecops/logging.sh .devsecops/lib/
}

# engine_step_skippable <index>: succeeds when the step declares inputs, the
# changed paths are known and none of them is an input of the step.
engine_step_skippable() {
  local inputs=${ENGINE_INPUTS[$1]} script=${ENGINE_SCRIPT[$1]}
  local -a specs
  [[ -n $inputs ]] || return 1
  engine_changed_known || return 1
  read -r -a specs <<<"$inputs ${script#"$PROJECT_ROOT/"} $(engine_implicit_inputs)"
  ! engine_inputs_changed "${specs[@]}"
}

# engine_add_step <id> <label> <comma-separated deps or ""> <script path>
#   [inputs]: inputs is a space-separated list of pathspecs.
engine_add_step() {
  local id=$1 label=$2 deps=$3 script=$4 inputs=${5:-} dep pos
  local -a dep_list
  dep_list=()
  [[ $id =~ ^[a-z][a-z0-9-]*$ ]] || engine_die "invalid step id '$id'"
  if pos=$(engine_pos "$id"); then
    engine_die "duplicate step id '$id'"
  fi
  [[ -f $script ]] || engine_die "step '$id': script not found: $script"
  if [[ -n $deps ]]; then
    IFS=',' read -r -a dep_list <<<"$deps"
    for dep in "${dep_list[@]}"; do
      [[ -n $dep ]] || engine_die "step '$id': empty dependency"
      engine_pos "$dep" >/dev/null ||
        engine_die "step '$id': dependency '$dep' is unknown or declared after the step"
    done
  fi
  pos=${#ENGINE_IDS[@]}
  ENGINE_IDS[$pos]=$id
  ENGINE_LABEL[$pos]=$label
  ENGINE_DEPS[$pos]=$deps
  ENGINE_SCRIPT[$pos]=$script
  ENGINE_INPUTS[$pos]=$inputs
  ENGINE_STATE[$pos]=PENDING
  ENGINE_DETAIL[$pos]=''
}

# engine_deps_verdict <index> -> "ready", "wait" or "blocked:<dep>"
engine_deps_verdict() {
  local deps=${ENGINE_DEPS[$1]} dep dep_pos state must_wait=0
  local -a list
  list=()
  if [[ -z $deps ]]; then
    printf 'ready'
    return 0
  fi
  IFS=',' read -r -a list <<<"$deps"
  for dep in "${list[@]}"; do
    dep_pos=$(engine_pos "$dep") || engine_die "unknown dependency '$dep'"
    state=${ENGINE_STATE[$dep_pos]}
    case $state in
      OK | SKIP) ;;
      FAIL | BLOCKED)
        printf 'blocked:%s' "$dep"
        return 0
        ;;
      *) must_wait=1 ;;
    esac
  done
  if ((must_wait)); then
    printf 'wait'
  else
    printf 'ready'
  fi
}

# engine_announce <index> <label> <note>: one line per step, not a label.
engine_announce() {
  printf '[STEP %d/%d] %s - %s\n' "$(($1 + 1))" "${#ENGINE_IDS[@]}" "$2" "$3"
}

# engine_run_step <index>: runs one step and prints its one label line.
engine_run_step() {
  local index=$1 id=${ENGINE_IDS[$1]} label=${ENGINE_LABEL[$1]}
  local script=${ENGINE_SCRIPT[$1]} out="$ENGINE_TMP/$id.out"
  local started=$SECONDS rc state detail='' elapsed
  if engine_step_skippable "$index"; then
    ENGINE_STATE[$index]=SKIP
    ENGINE_DETAIL[$index]='no input changed'
    printf '%s %s: %s (0s)\n' "$(state_tag SKIP)" "$label" \
      "${ENGINE_DETAIL[$index]}"
    return 0
  fi
  engine_announce "$index" "$label" "Running"
  (
    cd "$PROJECT_ROOT" || exit 1
    bash "$script"
  ) >"$out" 2>&1
  rc=$?
  elapsed=$((SECONDS - started))
  case $rc in
    0) state=OK ;;
    "$ENGINE_SKIP_CODE")
      state=SKIP
      detail=$(awk 'NF { print; exit }' "$out")
      [[ -n $detail ]] || detail='no reason given'
      ;;
    *)
      state=FAIL
      detail="exit $rc"
      ;;
  esac
  ENGINE_STATE[$index]=$state
  ENGINE_DETAIL[$index]=$detail
  printf '%s %s%s (%ss)\n' "$(state_tag "$state")" "$label" \
    "${detail:+: $detail}" "$elapsed"
}

# engine_block <index> <dependency>: a dependent that must not run.
engine_block() {
  local index=$1 dep=$2
  ENGINE_STATE[$index]=BLOCKED
  ENGINE_DETAIL[$index]="dependency '$dep' did not pass"
  engine_announce "$index" "${ENGINE_LABEL[$index]}" "Blocked"
  printf '%s %s: %s\n' "$(state_tag BLOCKED)" "${ENGINE_LABEL[$index]}" \
    "${ENGINE_DETAIL[$index]}"
}

engine_summary() {
  local total=${#ENGINE_IDS[@]} i id state bad=0
  local elapsed=$((SECONDS - ENGINE_START))
  printf '\n'
  header "summary: ${RUNNER_MODE:-?}"
  if ((total == 0)); then
    printf ' No steps registered for mode %s.\n' "${RUNNER_MODE:-?}"
    return 0
  fi
  for ((i = 0; i < total; i++)); do
    id=${ENGINE_IDS[$i]}
    state=${ENGINE_STATE[$i]}
    printf ' %-14s %-8s %s\n' "$id" "$state" "${ENGINE_DETAIL[$i]}"
    case $state in
      FAIL | BLOCKED) bad=1 ;;
    esac
  done
  if ((bad)); then
    printf '\n%sProject does NOT meet validation criteria%s\n' \
      "$C_RED" "$C_RESET"
    printf 'Recommended actions:\n'
    printf '  - Fix every FAIL and run again. '
    printf 'Never bypass the hooks with --no-verify.\n'
    printf '  - BLOCKED steps did not run because a dependency did not pass.\n'
    for ((i = 0; i < total; i++)); do
      [[ ${ENGINE_STATE[$i]} == FAIL ]] || continue
      id=${ENGINE_IDS[$i]}
      printf '\n--- %s (last %d lines of output) ---\n' \
        "${ENGINE_LABEL[$i]}" "$ENGINE_TAIL_LINES"
      tail -n "$ENGINE_TAIL_LINES" "$ENGINE_TMP/$id.out" |
        sed 's/^/  /'
    done
  else
    printf '\n%sProject meets all validation criteria%s\n' \
      "$C_GREEN" "$C_RESET"
  fi
  printf 'Total time: %ss\n' "$elapsed"
  return "$bad"
}

# engine_run: runs the graph, prints the summary and returns 1 on failure.
engine_run() {
  local total=${#ENGINE_IDS[@]} i id verdict dep
  [[ -n ${PROJECT_ROOT:-} ]] || engine_die "PROJECT_ROOT is not set"
  ENGINE_TMP=$(mktemp -d "${TMPDIR:-/tmp}/vacant-pipeline.XXXXXX") ||
    engine_die "cannot create a temporary directory"
  trap 'rm -rf "$ENGINE_TMP" "${RUNNER_CHANGED_TMP:-}"' EXIT
  ENGINE_START=$SECONDS
  header "pipeline: ${RUNNER_MODE:-?}"
  for ((i = 0; i < total; i++)); do
    id=${ENGINE_IDS[$i]}
    verdict=$(engine_deps_verdict "$i")
    case $verdict in
      ready) engine_run_step "$i" ;;
      wait) engine_die "step '$id': dependency still pending (graph order bug)" ;;
      blocked:*)
        dep=${verdict#blocked:}
        engine_block "$i" "$dep"
        ;;
      *)
        engine_die "step '$id': invalid dependency verdict '$verdict'"
        ;;
    esac
  done
  engine_summary
}
