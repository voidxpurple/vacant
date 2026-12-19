#!/usr/bin/env bash
# Dependency-graph executor. Sourced by runner.sh, never executed.
#
# A step is a bash script run as its own process from PROJECT_ROOT.
# Exit code 0 = OK, 10 = SKIP (the first non-empty output line is the
# reason) and anything else = FAIL.
#
# Dependencies are declared before the step that uses them, so an unknown
# id or a cycle is rejected when the step is added. The scheduler needs bash
# 4.3 or later (wait -n) and GNU tools: the maintainer works on Linux only. A
# step starts, as a background job, when every dependency is OK or SKIP and a
# slot is free; at most PIPELINE_JOBS steps run at once (default nproc, one
# when that is not available, never below 1). A FAIL or BLOCKED dependency
# blocks the step and it does not run; a failing step never stops a running
# one. [STEP i/N] label - Running prints when a step starts and its result
# line when it ends, whatever the order of the others; the summary keeps the
# order of registration.
#
# The output of a step goes to a temporary file that is shown only on a
# failure, except its progress lines: a line that starts with the marker
# '@progress ' is shown at once as 'label: text'. A step prints one with
# engine_progress <text>.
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
ENGINE_PROGRESS_MARK='@progress '
ENGINE_JOBS=1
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

# engine_progress <text>: a step prints a progress line the engine shows at
# once. Outside the engine it prints the text alone.
engine_progress() {
  if [[ -n ${PIPELINE_ENGINE:-} ]]; then
    printf '%s%s\n' "$ENGINE_PROGRESS_MARK" "$*"
  else
    printf '%s\n' "$*"
  fi
}

# engine_set_jobs: reads PIPELINE_JOBS; a missing or invalid value means nproc
# (one when that is not available) and a value below 1 means 1.
engine_set_jobs() {
  local jobs=${PIPELINE_JOBS:-}
  if [[ ! $jobs =~ ^[0-9]+$ ]]; then
    jobs=$(nproc 2>/dev/null) || jobs=1
    [[ $jobs =~ ^[0-9]+$ ]] || jobs=1
  fi
  ((jobs >= 1)) || jobs=1
  ENGINE_JOBS=$jobs
}

# engine_skip_step <index>: a step with no changed input; it takes no slot.
engine_skip_step() {
  ENGINE_STATE[$1]=SKIP
  ENGINE_DETAIL[$1]='no input changed'
  printf '%s %s: %s (0s)\n' "$(state_tag SKIP)" "${ENGINE_LABEL[$1]}" \
    "${ENGINE_DETAIL[$1]}"
}

# engine_show_progress <label>: copies the progress lines of stdin to stdout.
engine_show_progress() {
  local line
  while IFS= read -r line; do
    printf '%s: %s\n' "$1" "${line#"$ENGINE_PROGRESS_MARK"}"
  done
}

# engine_start_step <index>: starts a step as a background job. The job writes
# '<state> <seconds> <detail>' to <id>.res when it ends.
engine_start_step() {
  local index=$1 id=${ENGINE_IDS[$1]} label=${ENGINE_LABEL[$1]}
  local script=${ENGINE_SCRIPT[$1]} out="$ENGINE_TMP/$id.out"
  ENGINE_STATE[$index]=RUNNING
  engine_announce "$index" "$label" "Running"
  (
    local started=$SECONDS rc state detail='' elapsed
    (
      cd "$PROJECT_ROOT" || exit 1
      PIPELINE_ENGINE=1 bash "$script"
    ) 2>&1 | tee "$out" |
      grep --line-buffered "^$ENGINE_PROGRESS_MARK" |
      engine_show_progress "$label"
    rc=${PIPESTATUS[0]}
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
    printf '%s %s %s\n' "$state" "$elapsed" "$detail" >"$ENGINE_TMP/$id.tmp"
    mv "$ENGINE_TMP/$id.tmp" "$ENGINE_TMP/$id.res"
  ) &
}

# engine_collect <index>: reads the result of a finished step and prints its
# result line. Succeeds when the step has ended.
engine_collect() {
  local res="$ENGINE_TMP/${ENGINE_IDS[$1]}.res" state elapsed detail
  [[ -f $res ]] || return 1
  read -r state elapsed detail <"$res"
  ENGINE_STATE[$1]=$state
  ENGINE_DETAIL[$1]=$detail
  printf '%s %s%s (%ss)\n' "$(state_tag "$state")" "${ENGINE_LABEL[$1]}" \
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
  local total=${#ENGINE_IDS[@]} i id verdict running=0 pending moved
  pending=$total
  [[ -n ${PROJECT_ROOT:-} ]] || engine_die "PROJECT_ROOT is not set"
  ENGINE_TMP=$(mktemp -d "${TMPDIR:-/tmp}/vacant-pipeline.XXXXXX") ||
    engine_die "cannot create a temporary directory"
  trap 'kill $(jobs -p) 2>/dev/null; rm -rf "$ENGINE_TMP" "${RUNNER_CHANGED_TMP:-}"' EXIT
  trap 'exit 130' INT TERM
  engine_set_jobs
  ENGINE_START=$SECONDS
  header "pipeline: ${RUNNER_MODE:-?}"
  while ((pending > 0 || running > 0)); do
    moved=0
    for ((i = 0; i < total; i++)); do
      [[ ${ENGINE_STATE[$i]} == PENDING ]] || continue
      id=${ENGINE_IDS[$i]}
      verdict=$(engine_deps_verdict "$i")
      case $verdict in
        wait) ;;
        blocked:*)
          engine_block "$i" "${verdict#blocked:}"
          pending=$((pending - 1))
          moved=1
          ;;
        ready)
          if engine_step_skippable "$i"; then
            engine_skip_step "$i"
            pending=$((pending - 1))
            moved=1
          elif ((running < ENGINE_JOBS)); then
            engine_start_step "$i"
            pending=$((pending - 1))
            running=$((running + 1))
            moved=1
          fi
          ;;
        *)
          engine_die "step '$id': invalid dependency verdict '$verdict'"
          ;;
      esac
    done
    ((moved)) && continue
    ((running > 0)) ||
      engine_die "steps are pending and none can start (graph order bug)"
    wait -n
    for ((i = 0; i < total; i++)); do
      [[ ${ENGINE_STATE[$i]} == RUNNING ]] || continue
      engine_collect "$i" && running=$((running - 1))
    done
  done
  engine_summary
}
