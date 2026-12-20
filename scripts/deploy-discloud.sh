#!/usr/bin/env bash
# Upload the zip to Discloud with the documented API and check that the app
# runs (ADR-017, R-021). The token comes from DISCLOUD_TOKEN and the app id
# from DISCLOUD_APP_ID; with either missing the script skips with a notice.
# The token goes to curl on stdin, so no command line and no log shows it.
# Usage: scripts/deploy-discloud.sh <zip>
# After the restart it polls the status 30 times, 10 seconds apart (about 5
# minutes). DISCLOUD_API_URL, DEPLOY_RETRY_SLEEP, DEPLOY_STATUS_SLEEP and
# DEPLOY_STATUS_TRIES override the defaults for self-tests.
set -u -o pipefail
LC_ALL=C
export LC_ALL

fail() {
  printf 'deploy-discloud: %s\n' "$1" >&2
  exit 1
}

zip_file=${1:-}
token=${DISCLOUD_TOKEN:-}
app_id=${DISCLOUD_APP_ID:-}
if [[ -z $token || -z $app_id ]]; then
  printf '::notice::deploy skipped: set the DISCLOUD_TOKEN secret and the DISCLOUD_APP_ID variable\n'
  exit 0
fi
[[ -f $zip_file ]] || fail 'usage: deploy-discloud.sh <zip>'
[[ $app_id =~ ^[A-Za-z0-9_-]+$ ]] || fail 'DISCLOUD_APP_ID has invalid characters'
command -v curl >/dev/null 2>&1 || fail 'curl is not installed'
command -v jq >/dev/null 2>&1 || fail 'jq is not installed'

api=${DISCLOUD_API_URL:-https://api.discloud.app/v2}
retry_sleep=${DEPLOY_RETRY_SLEEP:-5}
status_sleep=${DEPLOY_STATUS_SLEEP:-10}
status_tries=${DEPLOY_STATUS_TRIES:-30}
body=$(mktemp "${TMPDIR:-/tmp}/vacant-deploy.XXXXXX") ||
  fail 'cannot create a temporary file'
trap 'rm -f "$body"' EXIT HUP INT TERM

call() {
  local method=$1 path=$2 max_time=$3
  shift 3
  local attempt=1 code rc
  while :; do
    code=$(printf 'header = "api-token: %s"\n' "$token" |
      curl -sS -K - --max-time "$max_time" -X "$method" \
        -o "$body" -w '%{http_code}' "$@" "$api$path")
    rc=$?
    if ((rc == 0)) && [[ $code =~ ^2 ]]; then
      return 0
    fi
    if ((rc == 0)) && [[ $code != 429 && ! $code =~ ^5 ]]; then
      printf 'deploy-discloud: %s %s answered HTTP %s\n' \
        "$method" "$path" "$code" >&2
      return 1
    fi
    if ((attempt >= 3)); then
      printf 'deploy-discloud: %s %s failed after %d attempts (curl %d, HTTP %s)\n' \
        "$method" "$path" "$attempt" "$rc" "$code" >&2
      return 1
    fi
    attempt=$((attempt + 1))
    sleep "$retry_sleep"
  done
}

call PUT "/app/$app_id/commit" 300 -F "file=@$zip_file" ||
  fail 'the upload failed'
printf 'deploy-discloud: upload accepted\n'

call PUT "/app/$app_id/restart" 60 || fail 'the restart failed'

tries=0
while ((tries < status_tries)); do
  tries=$((tries + 1))
  if call GET "/app/$app_id/status" 30; then
    container=$(jq -r '[.apps | if type == "array" then .[] else . end
      | .container // "" | tostring] | join(",")' "$body" 2>/dev/null |
      tr -cd '[:print:]' | cut -c1-60)
    printf 'deploy-discloud: status %d/%d: container=%s\n' \
      "$tries" "$status_tries" "$container"
    if jq -e '[.apps | if type == "array" then .[] else . end
      | .container // "" | ascii_downcase]
      | any(. == "online" or . == "running")' "$body" >/dev/null 2>&1; then
      printf 'deploy-discloud: the app runs\n'
      exit 0
    fi
  else
    printf 'deploy-discloud: status %d/%d: no answer\n' \
      "$tries" "$status_tries"
  fi
  sleep "$status_sleep"
done
fail 'the app does not run after the upload'
