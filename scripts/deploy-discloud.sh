#!/usr/bin/env bash
# Upload the zip to Discloud with the documented API and check that the app
# runs and connects to Discord (ADR-017, R-021, R-043). The token comes from
# DISCLOUD_TOKEN and the app id from DISCLOUD_APP_ID; with either missing the
# script skips with a notice.
# The token goes to curl on stdin, so no command line and no log shows it.
# Usage: scripts/deploy-discloud.sh <zip>
# After the restart it polls the status and app logs 30 times, 10 seconds
# apart (about 5 minutes). DISCLOUD_API_URL, DEPLOY_RETRY_SLEEP,
# DEPLOY_STATUS_SLEEP and DEPLOY_STATUS_TRIES override the defaults for
# self-tests.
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

print_field() {
  local label=$1 filter=$2 first=1 line
  while IFS= read -r line; do
    if [[ $label == message ]]; then
      printf 'deploy-discloud: message: %s\n' "$line" >&2
    else
      if ((first)); then
        printf 'deploy-discloud: %s:\n' "$label" >&2
        first=0
      fi
      printf 'deploy-discloud:   %s\n' "$line" >&2
    fi
  done < <(
    jq -r "$filter" "$body" 2>/dev/null |
      tr -d '\000-\010\013-\037\177' || true
  )
}

print_reason() {
  [[ -s $body ]] || return 0
  local common msg_filter logs_filter
  common='
    def as_text:
      if . == null then empty
      elif type == "string" then .
      elif type == "array" then
        map(if type == "string" then . else tojson end) | join("\n")
      else tostring
      end;
    def clean:
      (env.DISCLOUD_TOKEN // "") as $t
      | (if $t != "" then split($t) | join("[REDACTED]") else . end)
      | gsub("\r\n?"; "\n")
      | gsub("[\u0000-\u0008\u000b-\u001f\u007f]"; "");
  '
  msg_filter='if type == "object" then .message | as_text | clean | sub("\n+$"; "") | select(length > 0) else empty end'
  logs_filter='if type == "object" then .logs | as_text | clean | sub("\n+$"; "") | split("\n") | .[-50:] | join("\n") | if length > 4000 then .[-4000:] else . end | select(length > 0) else empty end'
  print_field message "$common $msg_filter"
  print_field logs "$common $logs_filter"
}

call() {
  local method=$1 path=$2 max_time=$3
  shift 3
  local attempt=1 code rc
  while :; do
    : >"$body"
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
      print_reason
      return 1
    fi
    if ((attempt >= 3)); then
      printf 'deploy-discloud: %s %s failed after %d attempts (curl %d, HTTP %s)\n' \
        "$method" "$path" "$attempt" "$rc" "$code" >&2
      print_reason
      return 1
    fi
    attempt=$((attempt + 1))
    sleep "$retry_sleep"
  done
}

app_log_state() {
  local filter state
  filter='
    def as_text:
      if type == "string" then . else "" end;
    [
      .apps
      | if type == "array" then .[] else . end
      | select(type == "object")
      | .terminal
      | select(type == "object")
      | ((.big | as_text) as $b | (.small | as_text) as $s |
          if $b != "" then $b else $s end)
    ]
    | join("\n")
    | gsub("\r\n?"; "\n")
    | split("\n")
    | ([to_entries[] | select(.value | contains("bot starting")) | .key] | max) as $start
    | if $start == null then "no-start"
      else
        .[$start + 1:]
        | if any(contains("discord commands registered")) then "connected"
          elif any(contains("discord start step failed, waiting to try again")) then "waiting"
          else "starting"
          end
      end
  '
  state=$(jq -r "$filter" "$body" 2>/dev/null) || state=unknown
  case $state in
    connected | waiting | starting | no-start) printf '%s\n' "$state" ;;
    *) printf 'unknown\n' ;;
  esac
}

call PUT "/app/$app_id/commit" 300 -F "file=@$zip_file" ||
  fail 'the upload failed'
printf 'deploy-discloud: upload accepted\n'

call PUT "/app/$app_id/restart" 60 || fail 'the restart failed'

tries=0
app_online=0
waiting_seen=0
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
      app_online=1
      if call GET "/app/$app_id/logs" 30; then
        log_state=$(app_log_state)
        printf 'deploy-discloud: logs %d/%d: %s\n' \
          "$tries" "$status_tries" "$log_state"
        case $log_state in
          connected)
            printf 'deploy-discloud: the app runs and the bot connected\n'
            exit 0
            ;;
          waiting)
            waiting_seen=1
            ;;
          starting | no-start)
            waiting_seen=0
            ;;
        esac
      else
        printf 'deploy-discloud: logs %d/%d: no answer\n' \
          "$tries" "$status_tries"
      fi
    fi
  else
    printf 'deploy-discloud: status %d/%d: no answer\n' \
      "$tries" "$status_tries"
  fi
  sleep "$status_sleep"
done
if ((app_online == 0)); then
  fail 'the app does not run after the upload'
fi
if ((waiting_seen)); then
  fail 'the bot did not connect within the poll limit; the bot keeps trying and another deploy does not help'
fi
fail 'the bot did not connect within the poll limit'
