SHELL := /bin/bash
.SHELLFLAGS := -eu -o pipefail -c

.DEFAULT_GOAL := help

TOOLS_BIN ?= $(HOME)/.local/bin
COMPOSE ?= docker compose
COMPOSE_FILES := -f infra/compose.yaml -f infra/compose.local.yaml

define need_container_engine
@command -v $(firstword $(COMPOSE)) >/dev/null 2>&1 || { \
  echo 'docker: $(firstword $(COMPOSE)) is not installed; make run needs only Go' >&2; \
  exit 1; }
endef

.PHONY: help install run build test lever-report docker-build docker-run docker-logs docker-down

help:
	@grep -E '^[a-zA-Z_-]+:.*## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*## "}; {printf "\033[36m%-30s\033[0m %s\n", $$1, $$2}'

install: ## Set up a clone: hooks and pinned tools (a person runs this)
	@git rev-parse --is-inside-work-tree >/dev/null 2>&1 || { \
	  echo 'install: not a git work tree; run it in a clone' >&2; exit 1; }
	git config core.hooksPath hooks
	@echo "core.hooksPath is now $$(git config --get core.hooksPath)"
	@TOOLS_BIN='$(TOOLS_BIN)' .devsecops/install-tools.sh || { \
	  echo 'install: the tools are missing; the hooks need them' >&2; \
	  echo 'install: fix the error above and run make install again' >&2; \
	  exit 1; }
	@case ":$$PATH:" in *":$(TOOLS_BIN):"*) ;; *) \
	  echo 'Add the tools to your PATH, for example in your shell profile:'; \
	  echo '  export PATH="$(TOOLS_BIN):$$PATH"' ;; esac

run: ## Start the bot locally
	@if [[ -z "$${DISCORD_TOKEN:-}" ]]; then \
	  read -rsp 'Discord token: ' DISCORD_TOKEN; \
	  printf 'loading...\n'; \
	  export DISCORD_TOKEN; \
	fi; \
	go run ./cmd/vacant

docker-build: ## Build the bot image with compose
	$(need_container_engine)
	$(COMPOSE) $(COMPOSE_FILES) build

docker-run: ## Build and run the bot in Docker, in the foreground; Ctrl+C stops it
	$(need_container_engine)
	@if [[ -z "$${DISCORD_TOKEN:-}" ]]; then \
	  read -rsp 'Discord token: ' DISCORD_TOKEN; \
	  printf 'loading...\n'; \
	fi; \
	export DISCORD_TOKEN; \
	$(COMPOSE) $(COMPOSE_FILES) up --build

docker-logs: ## Follow the logs of the bot container
	$(need_container_engine)
	$(COMPOSE) $(COMPOSE_FILES) logs -f

docker-down: ## Stop the bot container and keep the data volume
	$(need_container_engine)
	$(COMPOSE) $(COMPOSE_FILES) down

build: ## Build the bot into bin/
	@mkdir -p bin
	go build -o bin/vacant ./cmd/vacant

lever-report: ## Report what the Lever list yields; real requests; ARGS=-locations
	go run ./cmd/vacant lever-report $(ARGS)

test: ## Run Go tests with pipeline flags
	go test -v -race -shuffle=on -count=1 ./...
