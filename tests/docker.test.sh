#!/usr/bin/env bash
# inputs: Makefile infra/Dockerfile infra/compose.yaml infra/compose.local.yaml .dockerignore README.md docs/runbooks/discord-setup.md cmd/vacant/collect.go internal/adapters/config/config.go
# Self-tests of the Docker targets and of the image run-time files (R-034).
# No Docker is needed: the targets run with make -n or with a PATH without it.
set -u
LC_ALL=C
export LC_ALL

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd) || exit 1
make_bin=$(command -v make) || exit 1
tmp=$(mktemp -d "${TMPDIR:-/tmp}/vacant-docker.XXXXXX") || exit 1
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
    printf '[ OK ] docker: %s\n' "$name"
  else
    printf '[FAIL] docker: %s\n' "$name" >&2
    failures=$((failures + 1))
  fi
}

dry() {
  (cd "$root" && "$make_bin" -n "$@" 2>&1)
}

runtime_paths() {
  grep -E '^[[:space:]]+[A-Za-z]+Path +=' "$root/cmd/vacant/collect.go" |
    sed -E 's/.*"([^"]+)".*/\1/'
}

mkdir -p "$tmp/nodocker"
ln -s "$make_bin" "$tmp/nodocker/make"

targets_print_compose_commands() {
  dry docker-build | grep -q 'docker compose -f infra/compose.yaml -f infra/compose.local.yaml build'
  dry docker-logs | grep -q 'docker compose -f infra/compose.yaml -f infra/compose.local.yaml logs -f'
  dry docker-down | grep -q 'docker compose -f infra/compose.yaml -f infra/compose.local.yaml down$'
  dry docker-run | grep -q 'docker compose -f infra/compose.yaml -f infra/compose.local.yaml up --build'
}

compose_command_can_be_overridden() {
  dry COMPOSE=podman-compose docker-build | grep -q 'podman-compose -f infra/compose.yaml'
  if dry COMPOSE=podman-compose docker-build | grep -q 'docker compose'; then
    return 1
  fi
}

down_keeps_the_volume() {
  if dry docker-down | grep -Eq 'down.* (-v|--volumes)'; then
    return 1
  fi
}

run_asks_for_the_token_without_echo() {
  dry docker-run | grep -q 'read -rsp'
  dry docker-run | grep -q 'export DISCORD_TOKEN'
}

token_stays_out_of_files_and_arguments() {
  if grep -Eq 'DISCORD_TOKEN *:?=' "$root/Makefile"; then
    return 1
  fi
  if dry docker-run DISCORD_TOKEN=fake-token-value | grep -q 'fake-token-value'; then
    return 1
  fi
  if grep -q 'fake-token' "$root/infra/compose.yaml" "$root/infra/compose.local.yaml"; then
    return 1
  fi
}

local_run_does_not_restart() {
  grep -Eq '^[[:space:]]+restart: "no"$' "$root/infra/compose.local.yaml"
  grep -qx '    restart: unless-stopped' "$root/infra/compose.yaml"
}

each_target_fails_without_docker() {
  local target out status
  for target in docker-build docker-run docker-logs docker-down; do
    status=0
    out=$(cd "$root" && PATH=$tmp/nodocker "$make_bin" "$target" \
      DISCORD_TOKEN=unused </dev/null 2>&1) || status=$?
    [[ $status -ne 0 ]]
    [[ $(grep -c 'docker is not installed' <<<"$out") -eq 1 ]]
    if grep -q 'read\|loading' <<<"$out"; then
      return 1
    fi
  done
}

make_run_still_works_without_docker() {
  out=$(cd "$root" && PATH=$tmp/nodocker "$make_bin" -n run 2>&1)
  grep -q 'go run ./cmd/vacant' <<<"$out"
}

compose_passes_every_variable_the_bot_reads() {
  local count=0 name
  while IFS= read -r name; do
    count=$((count + 1))
    grep -Eq "^[[:space:]]+$name: " "$root/infra/compose.yaml" || {
      printf '  compose.yaml does not pass %s\n' "$name" >&2
      return 1
    }
  done < <(grep -E '^[[:space:]]+env[A-Za-z0-9]+ +=' \
    "$root/internal/adapters/config/config.go" | sed -E 's/.*"([^"]+)".*/\1/')
  ((count == 6))
}

compose_holds_no_secret() {
  if grep -Eq '(DISCORD_TOKEN|B2_KEY_ID|B2_APPLICATION_KEY): [^$[:space:]]' \
    "$root/infra/compose.yaml"; then
    return 1
  fi
}

image_holds_each_runtime_file() {
  local count=0 path
  while IFS= read -r path; do
    count=$((count + 1))
    [[ -f $root/$path ]]
    grep -q "^COPY $path /src/$path\$" "$root/infra/Dockerfile"
    grep -q "$path" "$root/infra/Dockerfile"
    grep -qx "!$path" "$root/.dockerignore"
  done < <(runtime_paths)
  ((count == 3))
}

image_workdir_holds_the_runtime_files() {
  grep -qx 'WORKDIR /app' "$root/infra/Dockerfile"
  grep -q '^COPY --from=build --chown=1000:1000 /out/app /app$' \
    "$root/infra/Dockerfile"
  grep -q 'install -D -o 1000 -g 1000 -m 0444' "$root/infra/Dockerfile"
}

workdir_comes_before_the_user_switch() {
  local workdir user
  workdir=$(grep -n '^WORKDIR /app$' "$root/infra/Dockerfile" | cut -d: -f1)
  user=$(grep -n '^USER 1000:1000$' "$root/infra/Dockerfile" | cut -d: -f1)
  [[ -n $workdir && -n $user ]]
  ((workdir < user))
}

docs_show_both_ways_to_run() {
  local file
  for file in README.md docs/runbooks/discord-setup.md; do
    grep -q 'make run' "$root/$file"
    grep -q 'make docker-run' "$root/$file"
  done
  grep -q 'down -v' "$root/docs/runbooks/discord-setup.md"
}

image_health_check_is_in_exec_form() {
  grep -q '^HEALTHCHECK --interval=[0-9]*s --timeout=[0-9]*s --start-period=[0-9]*s' \
    "$root/infra/Dockerfile"
  grep -q '^  CMD \["/usr/local/bin/vacant", "healthcheck"\]$' \
    "$root/infra/Dockerfile"
}

check 'image health check runs the subcommand in exec form' \
  image_health_check_is_in_exec_form
check 'targets print the compose commands' targets_print_compose_commands
check 'COMPOSE can be overridden' compose_command_can_be_overridden
check 'docker-down keeps the data volume' down_keeps_the_volume
check 'docker-run asks for the token without echo' \
  run_asks_for_the_token_without_echo
check 'the token stays out of files and arguments' \
  token_stays_out_of_files_and_arguments
check 'a local run does not restart by itself' local_run_does_not_restart
check 'each docker target fails without docker' each_target_fails_without_docker
check 'make run still works without docker' make_run_still_works_without_docker
check 'compose passes every variable the bot reads' \
  compose_passes_every_variable_the_bot_reads
check 'compose holds no secret' compose_holds_no_secret
check 'image holds each run-time file the bot reads' \
  image_holds_each_runtime_file
check 'image working directory holds the run-time files' \
  image_workdir_holds_the_runtime_files
check 'image sets the working directory before the user switch' \
  workdir_comes_before_the_user_switch
check 'README and runbook show both ways to run' docs_show_both_ways_to_run

printf 'docker: %d of %d checks failed\n' "$failures" "$total"
((failures == 0))
