#!/usr/bin/env bash
# Pipeline step: build the container image from infra/Dockerfile and scan it
# for known vulnerabilities with trivy (R-021, R-029, R-034). Any fixable
# vulnerability of any severity, a scan error or a missing tool fails the
# step. CONTAINER_SCAN_ROOT overrides PROJECT_ROOT for self-tests.
set -u -o pipefail
LC_ALL=C
export LC_ALL

root=${CONTAINER_SCAN_ROOT:-${PROJECT_ROOT:-}}
if [[ -z $root ]]; then
  printf 'container-scan: PROJECT_ROOT is not set\n' >&2
  exit 1
fi
cd "$root" || exit 1

fail() {
  printf 'container-scan: %s\n' "$1" >&2
  exit 1
}

docker_bin=${DOCKER:-docker}
trivy_bin=${TRIVY:-trivy}
command -v "$docker_bin" >/dev/null 2>&1 || fail 'docker is not installed'
command -v "$trivy_bin" >/dev/null 2>&1 || fail 'trivy is not installed'

[[ -f infra/Dockerfile ]] || fail 'infra/Dockerfile not found'

tag="vacant-container-scan:local-$$"
built=0
cleanup() {
  if ((built)); then
    "$docker_bin" rmi -f "$tag" >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT HUP INT TERM

"$docker_bin" build -f infra/Dockerfile -t "$tag" . ||
  fail 'docker build failed'
built=1

"$trivy_bin" image \
  --exit-code 1 \
  --no-progress \
  --severity UNKNOWN,LOW,MEDIUM,HIGH,CRITICAL \
  --ignore-unfixed \
  --scanners vuln \
  "$tag"
