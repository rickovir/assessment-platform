# Assessment Platform: one entry point for local work and CI.
# Requires: Docker, Go (version in apps/api/go.mod), Node 24 with pnpm via
# `corepack enable`, and GNU make (on Windows: Git Bash or WSL).

SHELL := bash
.SHELLFLAGS := -eu -o pipefail -c
.DEFAULT_GOAL := help

-include .env
export

API      := apps/api
WEB      := apps/web
COMPOSE  := docker compose -f infra/docker-compose.yml
PNPM     ?= pnpm
# go test flags; on Windows without a working cgo toolchain use GOTESTFLAGS= CGO_ENABLED=0
GOTESTFLAGS ?= -race
APP      := cd $(API) && go run ./cmd/app
SQLC_IMG := sqlc/sqlc:1.31.1
LINT_IMG := golangci/golangci-lint:v2.16.0
# Docker on Windows (Git Bash) needs a Windows path for bind mounts.
API_ABS   = $(shell cd $(API) && (pwd -W 2>/dev/null || pwd))
DOCKER_GO = MSYS_NO_PATHCONV=1 docker run --rm -v "$(API_ABS):/src" -w /src

.PHONY: help
help: ## List targets
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2}'

# ---------- local development ----------

.PHONY: dev
dev: install up migrate ## Start Postgres, Mailpit, API, worker and web (Ctrl-C stops the app processes)
	@echo "API http://localhost:8080/healthz   Web http://localhost:$(or $(WEB_PORT),3000)   Mail http://localhost:8025"
	@"$(MAKE)" --no-print-directory -j3 dev-api dev-worker dev-web

.PHONY: dev-api dev-worker dev-web
dev-api:
	@$(APP) serve
dev-worker:
	@$(APP) worker
dev-web:
	@PORT=$(or $(WEB_PORT),3000) $(PNPM) --filter web dev

.PHONY: install
install: ## Install Node dependencies (Go modules download on first build)
	@$(PNPM) install --frozen-lockfile

.PHONY: up
up: ## Start Postgres and Mailpit and wait until Postgres is healthy
	@$(COMPOSE) up -d --wait postgres mailpit

.PHONY: up-all
up-all: ## Run everything in containers, including api and worker
	@$(COMPOSE) --profile app up -d --build --wait

.PHONY: down
down: ## Stop local services (keeps data)
	@$(COMPOSE) --profile app down

.PHONY: reset-db
reset-db: ## Delete the local database volume and start fresh
	@$(COMPOSE) --profile app down -v
	@"$(MAKE)" --no-print-directory up migrate

# ---------- database ----------

.PHONY: migrate
migrate: ## Apply River's schema and every pending module migration
	@$(APP) migrate up

.PHONY: migrate-down
migrate-down: ## Roll back the last module migration (N=3 for three, N=all for all)
	@$(APP) migrate down $(or $(N),1)

.PHONY: migration
migration: ## Create a migration pair: make migration MODULE=3 NAME=modules
	@test -n "$(MODULE)" -a -n "$(NAME)" || { echo "usage: make migration MODULE=<0-8> NAME=<snake_case>"; exit 1; }
	@ts=$$(date -u +%Y%m%d%H%M%S); base=$(API)/db/migrations/$${ts}_m$(MODULE)_$(NAME); \
	  printf -- '-- M$(MODULE): $(NAME)\n' > $$base.up.sql; printf -- '-- M$(MODULE): undo $(NAME)\n' > $$base.down.sql; \
	  echo "created $$base.up.sql and .down.sql"

.PHONY: seed
seed: ## Create a company and its first recruiter: make seed COMPANY="Acme" EMAIL=ann@acme.test [PASSWORD=...]
	@test -n "$(COMPANY)" -a -n "$(EMAIL)" || { echo 'usage: make seed COMPANY="Acme" EMAIL=ann@acme.test [PASSWORD=...]'; exit 1; }
	@SEED_PASSWORD="$(PASSWORD)" $(APP) seed company --name "$(COMPANY)" --admin-email "$(EMAIL)"

# ---------- code generation ----------

.PHONY: gen gen-sql gen-client
gen: gen-sql gen-client ## Regenerate sqlc Go code and the TypeScript API client

gen-sql:
	@$(DOCKER_GO) $(SQLC_IMG) generate

gen-client:
	@$(PNPM) --filter @assessment/api-client gen

.PHONY: check-gen
check-gen: gen ## Fail if generated code differs from what is committed
	@git diff --exit-code -- $(API)/db/sqlc packages/api-client/src \
	  || { echo "Generated code is stale: run 'make gen' and commit the result."; exit 1; }
	@test -z "$$(git status --porcelain -- $(API)/db/sqlc packages/api-client/src)" \
	  || { echo "Untracked generated files: run 'make gen' and commit them."; exit 1; }

# ---------- quality ----------

.PHONY: test test-api test-web
test: test-api test-web ## Run every test and type check

test-api: ## Go unit and integration tests (integration tests start Postgres with testcontainers)
	@cd $(API) && go test $(GOTESTFLAGS) -count=1 ./...

test-web: ## Type-check the web app and the API client
	@$(PNPM) -r --if-present typecheck

.PHONY: lint lint-api lint-web
lint: lint-api lint-web check-migrations ## Run every linter

lint-api:
	@$(DOCKER_GO) $(LINT_IMG) golangci-lint run ./...

lint-web:
	@$(PNPM) -r --if-present lint

.PHONY: e2e
e2e: ## Candidate runner end-to-end tests (Playwright; needs `make up`; first run: pnpm --filter web exec playwright install chromium)
	@$(PNPM) --filter web e2e

.PHONY: check-migrations
check-migrations: ## Check migration names and that every up has a down
	@bash scripts/check-migrations.sh $(API)/db/migrations

.PHONY: build
build: ## Build the API binary and the web app
	@cd $(API) && go build -o bin/app ./cmd/app
	@$(PNPM) --filter web build
