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
    printf '{}' >"$out"
    printf '%s' "${STUB_COMMIT_CODE:-200}"
    ;;
  */status)
    polls=$(cat "$STUB_DIR/polls" 2>/dev/null || printf 0)
    printf '%s' $((polls + 1)) >"$STUB_DIR/polls"
    if ((polls < ${STUB_OFFLINE_POLLS:-0})); then
      printf '{"apps":{"container":"Offline"}}' >"$out"
    else
      printf '%s' "${STUB_STATUS_BODY:-{\"apps\":{\"container\":\"Online\"}}}" >"$out"
    fi
    printf '%s' "${STUB_STATUS_CODE:-200}"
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

printf 'discloud: %d of %d checks failed\n' "$failures" "$total"
((failures == 0))
