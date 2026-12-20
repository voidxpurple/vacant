#!/usr/bin/env bash
# inputs: .devsecops/steps/container-scan.sh .devsecops/tools.lock
# Self-tests of the container build and scan step (R-021, R-029, R-034).
# Stubs for docker and trivy on PATH: no network and no Docker daemon.
set -u
LC_ALL=C
export LC_ALL

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd) || exit 1
step=$root/.devsecops/steps/container-scan.sh
runner=$root/.devsecops/runner.sh
tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-container-scan.XXXXXX") || exit 1
trap 'rm -rf "$tmp"' EXIT HUP INT TERM

failures=0
total=0

assert_status() {
  if [ "$1" -ne "$2" ]; then
    printf '  expected exit %d, got %d\n' "$1" "$2" >&2
    exit 1
  fi
}

assert_contains() {
  case $1 in
    *"$2"*) ;;
    *)
      printf '  missing: %s\n' "$2" >&2
      printf '%s\n' "$1" | sed 's/^/    /' >&2
      exit 1
      ;;
  esac
}

run_case() {
  local name=$1
  total=$((total + 1))
  if (
    set -u
    "$name"
  ); then
    printf 'ok   %s\n' "$name"
  else
    printf 'FAIL %s\n' "$name"
    failures=$((failures + 1))
  fi
}

# fixture <name> [no-dockerfile]: a project directory with stub docker and
# trivy executables placed in <name>/bin.
fixture() {
  local dir=$tmp/$1
  mkdir -p "$dir/bin" "$dir/repo/infra"
  if [ "${2:-}" != no-dockerfile ]; then
    printf 'FROM scratch\n' >"$dir/repo/infra/Dockerfile"
  fi
  cat >"$dir/bin/docker" <<'STUB'
#!/usr/bin/env bash
set -u
printf '%s\n' "$*" >>"${DOCKER_LOG:?}"
case ${1:-} in
  build) exit "${DOCKER_BUILD_RC:-0}" ;;
  rmi) exit "${DOCKER_RMI_RC:-0}" ;;
  *) exit 1 ;;
esac
STUB
  cat >"$dir/bin/trivy" <<'STUB'
#!/usr/bin/env bash
set -u
printf '%s\n' "$*" >>"${TRIVY_LOG:?}"
if [[ -n ${TRIVY_OUT:-} ]]; then
  printf '%s\n' "$TRIVY_OUT"
fi
if [[ -n ${TRIVY_ERR:-} ]]; then
  printf '%s\n' "$TRIVY_ERR" >&2
fi
exit "${TRIVY_RC:-0}"
STUB
  chmod +x "$dir/bin/docker" "$dir/bin/trivy"
}

run_step() {
  local name=$1 dir=$tmp/$1
  shift
  env "$@" \
    PATH="$dir/bin:$PATH" \
    DOCKER_LOG="$dir/docker.log" \
    TRIVY_LOG="$dir/trivy.log" \
    CONTAINER_SCAN_ROOT="$dir/repo" \
    PROJECT_ROOT="$dir/repo" \
    RUNNER_MODE=ci \
    bash "$step" 2>&1
}

extracted_tag() {
  awk '$1 == "build" { for (i = 1; i <= NF; i++) if ($i == "-t") print $(i + 1) }' "$1"
}

test_clean_image_passes() {
  fixture clean
  local out rc tag
  out=$(run_step clean)
  rc=$?
  assert_status 0 "$rc"
  tag=$(extracted_tag "$tmp/clean/docker.log")
  [ -n "$tag" ] || { printf '  missing built tag in docker.log\n' >&2; exit 1; }
  assert_contains "$(cat "$tmp/clean/docker.log")" "build -f infra/Dockerfile -t $tag ."
  assert_contains "$(cat "$tmp/clean/docker.log")" "rmi -f $tag"
  assert_contains "$(cat "$tmp/clean/trivy.log")" "image "
  assert_contains "$(cat "$tmp/clean/trivy.log")" "--exit-code 1"
  assert_contains "$(cat "$tmp/clean/trivy.log")" "--severity UNKNOWN,LOW,MEDIUM,HIGH,CRITICAL"
  assert_contains "$(cat "$tmp/clean/trivy.log")" "--ignore-unfixed"
  assert_contains "$(cat "$tmp/clean/trivy.log")" "--scanners vuln"
  assert_contains "$(cat "$tmp/clean/trivy.log")" "$tag"
}

test_vulnerable_fixture_fails_and_cleans_up_image() {
  fixture vuln
  local out rc tag
  out=$(run_step vuln TRIVY_RC=1 TRIVY_OUT='CVE-2099-0001 HIGH fixed: 1.2.3')
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'CVE-2099-0001'
  tag=$(extracted_tag "$tmp/vuln/docker.log")
  [ -n "$tag" ] || { printf '  missing built tag in docker.log\n' >&2; exit 1; }
  assert_contains "$(cat "$tmp/vuln/docker.log")" "rmi -f $tag"
}

test_trivy_scan_error_fails() {
  fixture scanerr
  local out rc tag
  out=$(run_step scanerr TRIVY_RC=2 TRIVY_ERR='error: db missing')
  rc=$?
  [ "$rc" -ne 0 ] || { printf '  expected failure on scan error\n' >&2; exit 1; }
  assert_contains "$out" 'db missing'
  tag=$(extracted_tag "$tmp/scanerr/docker.log")
  assert_contains "$(cat "$tmp/scanerr/docker.log")" "rmi -f $tag"
}

test_docker_build_failure_fails_without_scanning() {
  fixture buildfail
  local out rc
  out=$(run_step buildfail DOCKER_BUILD_RC=1)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'docker build failed'
  [ ! -e "$tmp/buildfail/trivy.log" ] || {
    printf '  trivy ran after failed docker build\n' >&2
    exit 1
  }
  case $(cat "$tmp/buildfail/docker.log") in
    *rmi*)
      printf '  rmi ran after failed docker build\n' >&2
      exit 1
      ;;
  esac
}

minimal_path_without() {
  local dir=$1 skip=$2 cmd
  mkdir -p "$dir/path"
  for cmd in bash dirname mktemp rm; do
    ln -s "$(command -v "$cmd")" "$dir/path/$cmd"
  done
  if [ "$skip" != docker ]; then
    ln -s "$dir/bin/docker" "$dir/path/docker"
  fi
  if [ "$skip" != trivy ]; then
    ln -s "$dir/bin/trivy" "$dir/path/trivy"
  fi
}

test_missing_docker_fails() {
  fixture nodocker
  minimal_path_without "$tmp/nodocker" docker
  local out rc
  out=$(
    PATH="$tmp/nodocker/path" \
      DOCKER_LOG="$tmp/nodocker/docker.log" \
      TRIVY_LOG="$tmp/nodocker/trivy.log" \
      CONTAINER_SCAN_ROOT="$tmp/nodocker/repo" \
      PROJECT_ROOT="$tmp/nodocker/repo" \
      RUNNER_MODE=ci \
      bash "$step" 2>&1
  )
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'docker is not installed'
}

test_missing_trivy_fails() {
  fixture notrivy
  minimal_path_without "$tmp/notrivy" trivy
  local out rc
  out=$(
    PATH="$tmp/notrivy/path" \
      DOCKER_LOG="$tmp/notrivy/docker.log" \
      TRIVY_LOG="$tmp/notrivy/trivy.log" \
      CONTAINER_SCAN_ROOT="$tmp/notrivy/repo" \
      PROJECT_ROOT="$tmp/notrivy/repo" \
      RUNNER_MODE=ci \
      bash "$step" 2>&1
  )
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'trivy is not installed'
}

test_missing_dockerfile_fails() {
  fixture nodockerfile no-dockerfile
  local out rc
  out=$(run_step nodockerfile)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'infra/Dockerfile'
}

test_missing_project_root_fails() {
  local out rc
  out=$(env -u PROJECT_ROOT -u CONTAINER_SCAN_ROOT bash "$step" 2>&1)
  rc=$?
  assert_status 1 "$rc"
  assert_contains "$out" 'PROJECT_ROOT is not set'
}

test_runner_registers_step_in_ci_only_with_inputs() {
  local block
  block=$(awk '
    /^register_step "ci" container-scan "Container scan" "" \\$/ { on = 1 }
    on { print; if ($0 !~ /\\$/) exit }
  ' "$runner")
  [ -n "$block" ] || {
    printf '  missing ci registration for container-scan\n' >&2
    exit 1
  }
  for want in infra/Dockerfile .dockerignore go.mod go.sum \
    .devsecops/tools.lock .devsecops/steps/container-scan.sh; do
    assert_contains "$block" "$want"
  done
}

for t in \
  test_clean_image_passes \
  test_vulnerable_fixture_fails_and_cleans_up_image \
  test_trivy_scan_error_fails \
  test_docker_build_failure_fails_without_scanning \
  test_missing_docker_fails \
  test_missing_trivy_fails \
  test_missing_dockerfile_fails \
  test_missing_project_root_fails \
  test_runner_registers_step_in_ci_only_with_inputs; do
  run_case "$t"
done

printf '\n%d test(s), %d failure(s)\n' "$total" "$failures"
[ "$failures" -eq 0 ]
