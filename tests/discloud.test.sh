#!/usr/bin/env bash
# inputs: scripts/package-discloud.sh scripts/deploy-discloud.sh discloud.config infra/Dockerfile cmd/vacant/collect.go config/lever-companies.yaml specs/003-job-model/contracts/aliases.yaml specs/003-job-model/contracts/language-policy.yaml
# Self-tests of the Discloud package and deploy scripts (R-021, ER-009).
# A stub curl on PATH: no network and no token.
set -u
LC_ALL=C
export LC_ALL

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd) || exit 1
package=$root/scripts/package-discloud.sh
deploy=$root/scripts/deploy-discloud.sh
tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-discloud.XXXXXX") || exit 1
trap 'rm -rf "$tmp"' EXIT HUP INT TERM

failures=0
total=0

check() {
  local name=$1
  shift
  total=$((total + 1))
  local status
  (set -e; "$@")
  status=$?
  if ((status == 0)); then
    printf '[ OK ] discloud: %s\n' "$name"
  else
    printf '[FAIL] discloud: %s\n' "$name" >&2
    failures=$((failures + 1))
  fi
}

mkdir -p "$tmp/bin"
cat >"$tmp/bin/curl" <<'STUB'
#!/usr/bin/env bash
out=
url=
while (($#)); do
  case $1 in
    -o) out=$2; shift ;;
    -*) ;;
    *) url=$1 ;;
  esac
  shift
done
cat >>"$STUB_DIR/stdin.log"
printf '%s\n' "$url" >>"$STUB_DIR/urls.log"
case $url in
  */commit)
    if [[ -n ${STUB_COMMIT_BODY+x} ]]; then
      printf '%s' "$STUB_COMMIT_BODY" >"$out"
    else
      printf '{}' >"$out"
    fi
    printf '%s' "${STUB_COMMIT_CODE:-200}"
    ;;
  */restart)
    if [[ -n ${STUB_RESTART_BODY+x} ]]; then
      printf '%s' "$STUB_RESTART_BODY" >"$out"
    else
      printf '{}' >"$out"
    fi
    printf '%s' "${STUB_RESTART_CODE:-200}"
    ;;
  */status)
    polls=$(cat "$STUB_DIR/polls" 2>/dev/null || printf 0)
    printf '%s' $((polls + 1)) >"$STUB_DIR/polls"
    if ((polls < ${STUB_OFFLINE_POLLS:-0})); then
      printf '{"apps":{"container":"Offline"}}' >"$out"
    elif [[ -n ${STUB_STATUS_BODY+x} ]]; then
      printf '%s' "$STUB_STATUS_BODY" >"$out"
    else
      printf '{"apps":{"container":"Online"}}' >"$out"
    fi
    printf '%s' "${STUB_STATUS_CODE:-200}"
    ;;
  */logs)
    log_polls=$(cat "$STUB_DIR/log_polls" 2>/dev/null || printf 0)
    printf '%s' $((log_polls + 1)) >"$STUB_DIR/log_polls"
    if ((log_polls < ${STUB_UNCONNECTED_LOG_POLLS:-0})); then
      if [[ -n ${STUB_UNCONNECTED_LOGS_BODY+x} ]]; then
        printf '%s' "$STUB_UNCONNECTED_LOGS_BODY" >"$out"
      else
        printf '%s' '{"apps":{"terminal":{"big":"bot starting\n"}}}' >"$out"
      fi
    elif [[ -n ${STUB_LOGS_BODY+x} ]]; then
      printf '%s' "$STUB_LOGS_BODY" >"$out"
    else
      printf '%s' '{"apps":{"terminal":{"big":"bot starting\ndiscord commands registered\n"}}}' >"$out"
    fi
    printf '%s' "${STUB_LOGS_CODE:-200}"
    ;;
  *)
    printf '{}' >"$out"
    printf '200'
    ;;
esac
STUB
cat >"$tmp/bin/sleep" <<'STUB'
#!/usr/bin/env bash
printf '%s\n' "$1" >>"$STUB_DIR/sleeps.log"
STUB
chmod +x "$tmp/bin/curl" "$tmp/bin/sleep"

reset_stub() {
  : >"$tmp/stdin.log"
  : >"$tmp/urls.log"
  : >"$tmp/sleeps.log"
  printf 0 >"$tmp/polls"
  printf 0 >"$tmp/log_polls"
}

run_deploy() {
  reset_stub
  PATH=$tmp/bin:$PATH STUB_DIR=$tmp DEPLOY_RETRY_SLEEP=0 \
    DEPLOY_STATUS_SLEEP=0 DEPLOY_STATUS_TRIES=${DEPLOY_STATUS_TRIES:-2} \
    "$deploy" "$tmp/app.zip" >"$tmp/out.log" 2>&1
}

run_deploy_defaults() {
  reset_stub
  PATH=$tmp/bin:$PATH STUB_DIR=$tmp "$deploy" "$tmp/app.zip" \
    >"$tmp/out.log" 2>&1
}

runtime_files=(
  config/lever-companies.yaml
  specs/003-job-model/contracts/aliases.yaml
  specs/003-job-model/contracts/language-policy.yaml
)

mkdir -p "$tmp/root/infra" "$tmp/root/cmd/vacant" \
  "$tmp/root/internal/x/migrations" "$tmp/root/internal/x/msgs" \
  "$tmp/root/internal/x/testdata" "$tmp/root/config" \
  "$tmp/root/specs/003-job-model/contracts"
cp "$root/infra/Dockerfile" "$tmp/root/infra/"
cp "$root/discloud.config" "$tmp/root/"
for file in "${runtime_files[@]}"; do
  printf 'fixture: %s\n' "$file" >"$tmp/root/$file"
done
touch "$tmp/root/go.mod" "$tmp/root/go.sum" "$tmp/root/.env" \
  "$tmp/root/vacant.db" "$tmp/root/cmd/vacant/main.go" \
  "$tmp/root/cmd/vacant/main_test.go" "$tmp/root/internal/x/x.go" \
  "$tmp/root/internal/x/migrations/0001_init.sql" \
  "$tmp/root/internal/x/msgs/en.yaml" "$tmp/root/internal/x/tags.yaml" \
  "$tmp/root/internal/x/testdata/case.json"
printf '//go:embed migrations/*.sql msgs/*.yaml\n' >"$tmp/root/internal/x/x.go"
git -C "$tmp/root" init -q
git -C "$tmp/root" add cmd internal go.mod go.sum infra discloud.config \
  config specs

commit_root() {
  git -C "$tmp/root" -c user.name=fixture -c user.email=fixture@example.com \
    -c commit.gpgsign=false commit -q --allow-empty -m "$1"
}
commit_root 'first'

package_version() {
  unzip -p "$tmp/version.zip" Dockerfile | sed -n 's/^ARG VERSION=//p'
}

package_carries_embedded_files() {
  PACKAGE_ROOT=$tmp/root "$package" "$tmp/app.zip" >/dev/null
  list=$(unzip -Z1 "$tmp/app.zip")
  grep -qx 'internal/x/migrations/0001_init.sql' <<<"$list"
  grep -qx 'internal/x/msgs/en.yaml' <<<"$list"
  grep -qx 'internal/x/tags.yaml' <<<"$list"
  if grep -q 'testdata' <<<"$list"; then
    return 1
  fi
}

real_package_matches_every_embed() {
  "$package" "$tmp/real.zip" >/dev/null
  mkdir -p "$tmp/real"
  unzip -q -o "$tmp/real.zip" -d "$tmp/real"
  local count=0 file dir line pattern
  while IFS= read -r file; do
    dir=$(dirname "$file")
    while IFS= read -r line; do
      for pattern in ${line#//go:embed }; do
        pattern=${pattern#all:}
        count=$((count + 1))
        (cd "$dir" && compgen -G "$pattern" >/dev/null) || {
          printf '  no file for //go:embed %s in %s\n' "$pattern" "$file" >&2
          return 1
        }
      done
    done < <(grep '^//go:embed ' "$file")
  done < <(find "$tmp/real/cmd" "$tmp/real/internal" -name '*.go')
  ((count > 0))
}

package_lists_only_needed() {
  PACKAGE_ROOT=$tmp/root "$package" "$tmp/app.zip" >/dev/null
  list=$(unzip -Z1 "$tmp/app.zip")
  grep -qx 'Dockerfile' <<<"$list"
  grep -qx 'discloud.config' <<<"$list"
  grep -qx 'cmd/vacant/main.go' <<<"$list"
  if grep -Eq '(^|/)\.env|\.db|\.git|snapshot|_test\.go' <<<"$list"; then
    return 1
  fi
}

package_carries_the_runtime_files() {
  local file
  PACKAGE_ROOT=$tmp/root "$package" "$tmp/app.zip" >/dev/null
  list=$(unzip -Z1 "$tmp/app.zip")
  for file in "${runtime_files[@]}"; do
    grep -qx "$file" <<<"$list"
    [[ $(unzip -p "$tmp/app.zip" "$file") == "fixture: $file" ]]
  done
}

real_package_holds_the_files_the_bot_reads() {
  local count=0 file
  "$package" "$tmp/real-runtime.zip" >/dev/null
  list=$(unzip -Z1 "$tmp/real-runtime.zip")
  while IFS= read -r file; do
    count=$((count + 1))
    grep -qx "$file" <<<"$list"
    cmp -s "$root/$file" <(unzip -p "$tmp/real-runtime.zip" "$file")
  done < <(grep -E '^[[:space:]]+[A-Za-z]+Path +=' \
    "$root/cmd/vacant/collect.go" | sed -E 's/.*"([^"]+)".*/\1/')
  ((count == ${#runtime_files[@]}))
}

package_dockerfile_keeps_the_working_directory() {
  local file
  unzip -p "$tmp/app.zip" Dockerfile | grep -qx 'WORKDIR /app'
  for file in "${runtime_files[@]}"; do
    unzip -p "$tmp/app.zip" Dockerfile | grep -q "^COPY $file /src/$file\$"
  done
}

package_fails_without_a_runtime_file() {
  local file
  for file in "${runtime_files[@]}"; do
    rm -rf "$tmp/missing"
    mkdir -p "$tmp/missing"
    cp -R "$tmp/root/." "$tmp/missing/"
    rm "$tmp/missing/$file"
    if PACKAGE_ROOT=$tmp/missing "$package" "$tmp/missing.zip" \
      >/dev/null 2>&1; then
      return 1
    fi
  done
}

package_points_database_at_volume() {
  unzip -p "$tmp/app.zip" Dockerfile |
    grep -qx 'ENV DATABASE_PATH=/home/discloud/vacant.db'
}

package_fails_without_database_line() {
  mkdir -p "$tmp/bad/infra"
  cp -R "$tmp/root/." "$tmp/bad/"
  printf 'FROM scratch\n' >"$tmp/bad/infra/Dockerfile"
  if PACKAGE_ROOT=$tmp/bad "$package" "$tmp/bad.zip" >/dev/null 2>&1; then
    return 1
  fi
}

dockerfile_passes_the_version_to_the_build() {
  grep -qx 'ARG VERSION=dev' "$root/infra/Dockerfile"
  grep -q '^RUN .*go build .*-X main\.version=\${VERSION}' \
    "$root/infra/Dockerfile"
}

dockerfile_keeps_the_download_layer_before_the_version() {
  local arg download
  arg=$(grep -n '^ARG VERSION=' "$root/infra/Dockerfile" | cut -d: -f1)
  download=$(grep -n '^RUN go mod download' "$root/infra/Dockerfile" |
    cut -d: -f1)
  ((download < arg))
}

package_uses_the_short_commit_without_a_tag() {
  local short
  short=$(git -C "$tmp/root" rev-parse --short HEAD)
  PACKAGE_ROOT=$tmp/root "$package" "$tmp/version.zip" >/dev/null
  [[ $(package_version) == "$short" ]]
}

package_uses_the_tag() {
  git -C "$tmp/root" tag v1.2.3
  PACKAGE_ROOT=$tmp/root "$package" "$tmp/version.zip" >/dev/null
  [[ $(package_version) == v1.2.3 ]]
}

package_keeps_user_and_database_with_a_version() {
  unzip -p "$tmp/version.zip" Dockerfile | grep -qx 'USER 1000:1000'
  unzip -p "$tmp/version.zip" Dockerfile |
    grep -qx 'ENV DATABASE_PATH=/home/discloud/vacant.db'
  [[ $(unzip -p "$tmp/version.zip" Dockerfile | grep -c '^ARG VERSION=') -eq 1 ]]
}

package_rejects_an_unsafe_version() {
  local bad
  for bad in 'a b' 'a"b' "a'b" $'a\nb' 'a;b' '' 'a$b'; do
    rm -f "$tmp/unsafe.zip"
    if PACKAGE_VERSION=$bad PACKAGE_ROOT=$tmp/root "$package" \
      "$tmp/unsafe.zip" >/dev/null 2>&1; then
      return 1
    fi
    [[ ! -e $tmp/unsafe.zip ]]
  done
}

package_accepts_the_allowed_characters() {
  PACKAGE_VERSION='1.2.3-rc.1+build_5' PACKAGE_ROOT=$tmp/root "$package" \
    "$tmp/version.zip" >/dev/null
  [[ $(package_version) == '1.2.3-rc.1+build_5' ]]
}

package_fails_without_git_history() {
  mkdir -p "$tmp/nogit"
  cp -R "$tmp/root/." "$tmp/nogit/"
  rm -rf "$tmp/nogit/.git"
  if PACKAGE_ROOT=$tmp/nogit "$package" "$tmp/nogit.zip" >/dev/null 2>&1; then
    return 1
  fi
}

package_fails_without_a_dockerfile_arg() {
  mkdir -p "$tmp/noarg"
  cp -R "$tmp/root/." "$tmp/noarg/"
  grep -v '^ARG VERSION=' "$root/infra/Dockerfile" >"$tmp/noarg/infra/Dockerfile"
  if PACKAGE_ROOT=$tmp/noarg "$package" "$tmp/noarg.zip" >/dev/null 2>&1; then
    return 1
  fi
}

config_has_no_secret() {
  grep -qx 'MAIN=Dockerfile' "$root/discloud.config"
  if grep -Eiq 'token|secret|password' "$root/discloud.config"; then
    return 1
  fi
}

deploy_skips_without_token() {
  : >"$tmp/urls.log"
  DISCLOUD_TOKEN='' DISCLOUD_APP_ID=1 PATH=$tmp/bin:$PATH "$deploy" \
    "$tmp/app.zip" >"$tmp/out.log" 2>&1
  grep -q '^::notice::' "$tmp/out.log"
  [[ ! -s $tmp/urls.log ]]
}

deploy_skips_without_app_id() {
  DISCLOUD_TOKEN=t DISCLOUD_APP_ID='' PATH=$tmp/bin:$PATH "$deploy" \
    "$tmp/app.zip" >"$tmp/out.log" 2>&1
  grep -q '^::notice::' "$tmp/out.log"
}

deploy_uploads_and_checks() {
  DISCLOUD_TOKEN=sekret-value DISCLOUD_APP_ID=abc run_deploy
  grep -q '/app/abc/commit$' "$tmp/urls.log"
  grep -q '/app/abc/status$' "$tmp/urls.log"
  grep -q 'api-token: sekret-value' "$tmp/stdin.log"
  if grep -q 'sekret-value' "$tmp/out.log" "$tmp/urls.log"; then
    return 1
  fi
}

deploy_fails_when_upload_rejected() {
  if STUB_COMMIT_CODE=401 DISCLOUD_TOKEN=t DISCLOUD_APP_ID=abc run_deploy; then
    return 1
  fi
  [[ $(grep -c '/commit$' "$tmp/urls.log") -eq 1 ]]
}

deploy_retries_transient_error() {
  if STUB_COMMIT_CODE=503 DISCLOUD_TOKEN=t DISCLOUD_APP_ID=abc run_deploy; then
    return 1
  fi
  [[ $(grep -c '/commit$' "$tmp/urls.log") -eq 3 ]]
}

deploy_fails_when_app_offline() {
  if STUB_STATUS_BODY='{"apps":{"container":"Offline"}}' \
    DISCLOUD_TOKEN=t DISCLOUD_APP_ID=abc run_deploy; then
    return 1
  fi
}

deploy_waits_for_online() {
  STUB_OFFLINE_POLLS=3 DEPLOY_STATUS_TRIES=5 DISCLOUD_TOKEN=t \
    DISCLOUD_APP_ID=abc run_deploy
  [[ $(grep -c '/status$' "$tmp/urls.log") -eq 4 ]]
}

deploy_polls_by_default() {
  if STUB_OFFLINE_POLLS=99 DISCLOUD_TOKEN=t DISCLOUD_APP_ID=abc \
    run_deploy_defaults; then
    return 1
  fi
  [[ $(grep -c '/status$' "$tmp/urls.log") -eq 30 ]]
  [[ $(grep -c '^10$' "$tmp/sleeps.log") -eq 30 ]]
}

deploy_prints_each_container_value() {
  STUB_OFFLINE_POLLS=2 DEPLOY_STATUS_TRIES=5 DISCLOUD_TOKEN=t \
    DISCLOUD_APP_ID=abc run_deploy
  grep -qx 'deploy-discloud: status 1/5: container=Offline' "$tmp/out.log"
  grep -qx 'deploy-discloud: status 2/5: container=Offline' "$tmp/out.log"
  grep -qx 'deploy-discloud: status 3/5: container=Online' "$tmp/out.log"
}

deploy_prints_no_answer_and_no_body() {
  if STUB_STATUS_CODE=500 STUB_STATUS_BODY='{"secret":"leak-me"}' \
    DEPLOY_STATUS_TRIES=2 DISCLOUD_TOKEN=t DISCLOUD_APP_ID=abc \
    run_deploy; then
    return 1
  fi
  grep -qx 'deploy-discloud: status 1/2: no answer' "$tmp/out.log"
  grep -qx 'deploy-discloud: status 2/2: no answer' "$tmp/out.log"
  if grep -q 'leak-me' "$tmp/out.log"; then
    return 1
  fi
}

deploy_prints_refusal_message_and_logs() {
  if STUB_COMMIT_CODE=401 \
    STUB_COMMIT_BODY='{"message":"plan limit","logs":"step 1\nstep 2","secret":"hide-me"}' \
    DISCLOUD_TOKEN=test-api-token DISCLOUD_APP_ID=abc run_deploy; then
    return 1
  fi
  grep -q 'HTTP 401' "$tmp/out.log"
  grep -q 'plan limit' "$tmp/out.log"
  grep -q 'step 1' "$tmp/out.log"
  grep -q 'step 2' "$tmp/out.log"
  if grep -q 'hide-me' "$tmp/out.log"; then
    return 1
  fi
}

deploy_prints_reason_for_restart_and_status() {
  if STUB_RESTART_CODE=403 \
    STUB_RESTART_BODY='{"message":"restart blocked","logs":"crash line"}' \
    DISCLOUD_TOKEN=test-api-token DISCLOUD_APP_ID=abc run_deploy; then
    return 1
  fi
  grep -q 'HTTP 403' "$tmp/out.log"
  grep -q 'restart blocked' "$tmp/out.log"
  grep -q 'crash line' "$tmp/out.log"

  if STUB_STATUS_CODE=404 \
    STUB_STATUS_BODY='{"message":"missing app","logs":"no container"}' \
    DEPLOY_STATUS_TRIES=1 DISCLOUD_TOKEN=test-api-token DISCLOUD_APP_ID=abc \
    run_deploy; then
    return 1
  fi
  grep -q 'HTTP 404' "$tmp/out.log"
  grep -q 'missing app' "$tmp/out.log"
  grep -q 'no container' "$tmp/out.log"
}

deploy_redacts_token_in_reason() {
  local tok='sekret/123&abc'
  if STUB_COMMIT_CODE=401 \
    STUB_COMMIT_BODY='{"message":"bad token sekret/123&abc here","logs":"auth=sekret/123&abc\ndone"}' \
    DISCLOUD_TOKEN=$tok DISCLOUD_APP_ID=abc run_deploy; then
    return 1
  fi
  if grep -qF "$tok" "$tmp/out.log"; then
    return 1
  fi
  grep -q 'bad token \[REDACTED\] here' "$tmp/out.log"
  grep -q 'auth=\[REDACTED\]' "$tmp/out.log"
  grep -q 'done' "$tmp/out.log"
}

deploy_neutralizes_workflow_commands() {
  if STUB_COMMIT_CODE=400 \
    STUB_COMMIT_BODY='{"message":"::error::msg","logs":"::error::boom\n  ::warning::sneaky\nok"}' \
    DISCLOUD_TOKEN=test-api-token DISCLOUD_APP_ID=abc run_deploy; then
    return 1
  fi
  grep -q '::error::msg' "$tmp/out.log"
  grep -q '::error::boom' "$tmp/out.log"
  grep -q '::warning::sneaky' "$tmp/out.log"
  if grep -Eq '^[[:space:]]*::' "$tmp/out.log"; then
    return 1
  fi
}

deploy_truncates_logs_by_lines_and_chars() {
  local lines i
  lines=''
  for ((i = 1; i <= 70; i++)); do
    lines+="line-${i}\n"
  done
  if STUB_COMMIT_CODE=500 \
    STUB_COMMIT_BODY="{\"message\":\"fail\",\"logs\":\"$lines\"}" \
    DISCLOUD_TOKEN=test-api-token DISCLOUD_APP_ID=abc run_deploy; then
    return 1
  fi
  grep -q 'line-21$' "$tmp/out.log"
  grep -q 'line-70$' "$tmp/out.log"
  if grep -q 'line-20$' "$tmp/out.log"; then
    return 1
  fi

  local pad long_logs printed_len
  pad=$(printf '%*s' 4500 '' | tr ' ' 'x')
  long_logs="HEAD_MARKER_${pad}_TAIL_MARKER"
  if STUB_COMMIT_CODE=500 \
    STUB_COMMIT_BODY="{\"logs\":\"$long_logs\"}" \
    DISCLOUD_TOKEN=test-api-token DISCLOUD_APP_ID=abc run_deploy; then
    return 1
  fi
  grep -q 'TAIL_MARKER' "$tmp/out.log"
  if grep -q 'HEAD_MARKER' "$tmp/out.log"; then
    return 1
  fi
  printed_len=$(sed -n 's/^deploy-discloud:   //p' "$tmp/out.log" | tr -d '\n' | wc -c)
  ((printed_len <= 4000))
}

deploy_ignores_non_json_or_empty_body() {
  if STUB_COMMIT_CODE=502 \
    STUB_COMMIT_BODY='<html>502 Bad Gateway</html>' \
    DISCLOUD_TOKEN=t DISCLOUD_APP_ID=abc run_deploy; then
    return 1
  fi
  grep -q 'HTTP 502' "$tmp/out.log"
  if grep -Eq '<html>|jq:|message:|logs:' "$tmp/out.log"; then
    return 1
  fi

  if STUB_COMMIT_CODE=401 STUB_COMMIT_BODY='' \
    DISCLOUD_TOKEN=t DISCLOUD_APP_ID=abc run_deploy; then
    return 1
  fi
  grep -q 'HTTP 401' "$tmp/out.log"
  if grep -Eq 'jq:|message:|logs:' "$tmp/out.log"; then
    return 1
  fi

  if STUB_COMMIT_CODE=422 STUB_COMMIT_BODY='{"detail":"ignored"}' \
    DISCLOUD_TOKEN=t DISCLOUD_APP_ID=abc run_deploy; then
    return 1
  fi
  grep -q 'HTTP 422' "$tmp/out.log"
  if grep -Eq 'ignored|jq:|message:|logs:' "$tmp/out.log"; then
    return 1
  fi
}

deploy_passes_when_commands_registered_after_last_start() {
  STUB_LOGS_BODY='{"apps":{"terminal":{"big":"{\"msg\":\"bot starting\"}\n{\"msg\":\"discord commands registered\"}\n"}}}' \
    DISCLOUD_TOKEN=t DISCLOUD_APP_ID=abc run_deploy
  grep -q '/app/abc/logs$' "$tmp/urls.log"

  STUB_LOGS_BODY='{"apps":[{"terminal":{"big":null,"small":"bot starting\ndiscord commands registered\n"}}]}' \
    DISCLOUD_TOKEN=t DISCLOUD_APP_ID=abc run_deploy

  STUB_LOGS_BODY='{"apps":{"terminal":{"big":"bot starting\ndiscord start step failed, waiting to try again\ndiscord commands registered\n"}}}' \
    DISCLOUD_TOKEN=t DISCLOUD_APP_ID=abc run_deploy

  STUB_UNCONNECTED_LOG_POLLS=2 DEPLOY_STATUS_TRIES=4 \
    DISCLOUD_TOKEN=t DISCLOUD_APP_ID=abc run_deploy
  [[ $(grep -c '/logs$' "$tmp/urls.log") -eq 3 ]]
}

deploy_fails_when_not_connected_within_poll_limit() {
  if STUB_LOGS_BODY='{"apps":{"terminal":{"big":"bot starting\n"}}}' \
    DEPLOY_STATUS_TRIES=2 DISCLOUD_TOKEN=t DISCLOUD_APP_ID=abc run_deploy; then
    return 1
  fi
  [[ $(grep -c '/logs$' "$tmp/urls.log") -eq 2 ]]
  grep -qi 'did not connect' "$tmp/out.log"
  if grep -qiE 'keeps trying|another deploy' "$tmp/out.log"; then
    return 1
  fi

  if STUB_LOGS_BODY='{"apps":{"terminal":{"big":"no start line\n"}}}' \
    DEPLOY_STATUS_TRIES=1 DISCLOUD_TOKEN=t DISCLOUD_APP_ID=abc run_deploy; then
    return 1
  fi
  grep -qi 'did not connect' "$tmp/out.log"
}

deploy_fails_with_retry_guidance_when_waiting_in_last_start() {
  if STUB_LOGS_BODY='{"apps":{"terminal":{"big":"{\"msg\":\"bot starting\"}\n{\"msg\":\"discord start step failed, waiting to try again\"}\n"}}}' \
    DEPLOY_STATUS_TRIES=2 DISCLOUD_TOKEN=t DISCLOUD_APP_ID=abc run_deploy; then
    return 1
  fi
  grep -qi 'did not connect' "$tmp/out.log"
  grep -qi 'keeps trying' "$tmp/out.log"
  grep -qi 'another deploy does not help' "$tmp/out.log"

  if STUB_LOGS_BODY='{"apps":{"terminal":{"big":"bot starting\ndiscord start step failed, waiting to try again\nbot starting\n"}}}' \
    DEPLOY_STATUS_TRIES=1 DISCLOUD_TOKEN=t DISCLOUD_APP_ID=abc run_deploy; then
    return 1
  fi
  grep -qi 'did not connect' "$tmp/out.log"
  if grep -qiE 'keeps trying|another deploy' "$tmp/out.log"; then
    return 1
  fi
}

deploy_ignores_commands_registered_from_older_start() {
  if STUB_LOGS_BODY='{"apps":{"terminal":{"big":"bot starting\ndiscord commands registered\nbot starting\n"}}}' \
    DEPLOY_STATUS_TRIES=2 DISCLOUD_TOKEN=t DISCLOUD_APP_ID=abc run_deploy; then
    return 1
  fi
  grep -qi 'did not connect' "$tmp/out.log"

  if STUB_LOGS_BODY='{"apps":{"terminal":{"big":"discord commands registered\n"}}}' \
    DEPLOY_STATUS_TRIES=1 DISCLOUD_TOKEN=t DISCLOUD_APP_ID=abc run_deploy; then
    return 1
  fi
  grep -qi 'did not connect' "$tmp/out.log"
}

deploy_does_not_print_raw_app_logs_or_token() {
  local tok='sekret/123&abc'
  STUB_LOGS_BODY="{\"apps\":{\"terminal\":{\"big\":\"bot starting\n::error::raw-cmd\nsecret-log-line ${tok}\ndiscord commands registered\n\"}}}" \
    DISCLOUD_TOKEN=$tok DISCLOUD_APP_ID=abc run_deploy
  if grep -qF "$tok" "$tmp/out.log"; then
    return 1
  fi
  if grep -qE 'secret-log-line|raw-cmd' "$tmp/out.log"; then
    return 1
  fi

  if STUB_LOGS_CODE=404 \
    STUB_LOGS_BODY="{\"message\":\"no logs for ${tok}\",\"logs\":\"::error::${tok}\\nline\",\"secret\":\"hide-me\"}" \
    DEPLOY_STATUS_TRIES=1 DISCLOUD_TOKEN=$tok DISCLOUD_APP_ID=abc run_deploy; then
    return 1
  fi
  grep -q 'HTTP 404' "$tmp/out.log"
  grep -q 'no logs for \[REDACTED\]' "$tmp/out.log"
  if grep -qF "$tok" "$tmp/out.log"; then
    return 1
  fi
  if grep -q 'hide-me' "$tmp/out.log"; then
    return 1
  fi
  if grep -Eq '^[[:space:]]*::' "$tmp/out.log"; then
    return 1
  fi
}

check 'zip holds the needed files only' package_lists_only_needed
check 'zip carries the embedded files' package_carries_embedded_files
check 'real package matches every go:embed pattern' \
  real_package_matches_every_embed
check 'zip carries the run-time files at the paths the bot reads' \
  package_carries_the_runtime_files
check 'real package holds the three files that collect.go reads' \
  real_package_holds_the_files_the_bot_reads
check 'zip Dockerfile keeps the working directory with those files' \
  package_dockerfile_keeps_the_working_directory
check 'packaging fails when a run-time file is missing' \
  package_fails_without_a_runtime_file
check 'zip points the database at the volume' package_points_database_at_volume
check 'packaging fails without the database line' \
  package_fails_without_database_line
check 'Dockerfile passes the version to the go build' \
  dockerfile_passes_the_version_to_the_build
check 'Dockerfile keeps the module download before the version' \
  dockerfile_keeps_the_download_layer_before_the_version
check 'zip version is the short commit without a tag' \
  package_uses_the_short_commit_without_a_tag
check 'zip version is the tag' package_uses_the_tag
check 'zip keeps the user and the database path with a version' \
  package_keeps_user_and_database_with_a_version
check 'packaging rejects an unsafe version and writes no zip' \
  package_rejects_an_unsafe_version
check 'packaging accepts letters, digits and . - + _' \
  package_accepts_the_allowed_characters
check 'packaging fails without git' package_fails_without_git_history
check 'packaging fails without the ARG line' \
  package_fails_without_a_dockerfile_arg
check 'discloud.config holds no secret' config_has_no_secret
check 'deploy skips without a token' deploy_skips_without_token
check 'deploy skips without an app id' deploy_skips_without_app_id
check 'deploy uploads and checks the status without leaking the token' \
  deploy_uploads_and_checks
check 'deploy fails when the upload is rejected' \
  deploy_fails_when_upload_rejected
check 'deploy retries a transient error' deploy_retries_transient_error
check 'deploy fails when the app is offline' deploy_fails_when_app_offline
check 'deploy waits for the app to come online after the restart' \
  deploy_waits_for_online
check 'deploy polls 30 times, 10 seconds apart, by default' \
  deploy_polls_by_default
check 'deploy prints the container value of each poll' \
  deploy_prints_each_container_value
check 'deploy prints no answer and no response body' \
  deploy_prints_no_answer_and_no_body
check 'deploy prints refusal message and logs without raw body' \
  deploy_prints_refusal_message_and_logs
check 'deploy prints refusal reason for restart and status' \
  deploy_prints_reason_for_restart_and_status
check 'deploy redacts token in refusal reason' \
  deploy_redacts_token_in_reason
check 'deploy neutralizes workflow commands in refusal reason' \
  deploy_neutralizes_workflow_commands
check 'deploy truncates logs to last 50 lines and 4000 characters' \
  deploy_truncates_logs_by_lines_and_chars
check 'deploy ignores non-JSON, empty or fieldless bodies' \
  deploy_ignores_non_json_or_empty_body
check 'deploy passes when discord commands registered after last bot starting' \
  deploy_passes_when_commands_registered_after_last_start
check 'deploy fails when bot does not connect within poll limit' \
  deploy_fails_when_not_connected_within_poll_limit
check 'deploy fails with retry guidance when waiting in last start' \
  deploy_fails_with_retry_guidance_when_waiting_in_last_start
check 'deploy ignores commands registered from older start' \
  deploy_ignores_commands_registered_from_older_start
check 'deploy does not print raw app logs or token' \
  deploy_does_not_print_raw_app_logs_or_token

printf 'discloud: %d of %d checks failed\n' "$failures" "$total"
((failures == 0))
