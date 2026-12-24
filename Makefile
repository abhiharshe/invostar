# ==============================================================================
# Invostar — Master Automation & Developer Commands
# ==============================================================================

.DEFAULT_GOAL := help
SHELL := /bin/bash

# Load local environment configuration if .env exists
ifneq (,$(wildcard ./.env))
    include .env
    export
endif

# Database & Infrastructure Defaults
DB_USER ?= invostar
DB_PASSWORD ?= invostar_dev_secret_2026
DB_HOST ?= localhost
DB_PORT ?= 5432
DB_NAME ?= invostar_db
DB_SSLMODE ?= disable
DATABASE_URL ?= postgres://$(DB_USER):$(DB_PASSWORD)@$(DB_HOST):$(DB_PORT)/$(DB_NAME)?sslmode=$(DB_SSLMODE)

# Throwaway database for `make test-backend-db` (never the dev database). Override TEST_PG_URL when your
# local Postgres role differs, e.g. TEST_PG_URL=postgres://$$USER@localhost:5432
TEST_PG_URL  ?= postgres://$(DB_USER):$(DB_PASSWORD)@$(DB_HOST):$(DB_PORT)
TEST_DB_NAME ?= invostar_test

REDIS_HOST ?= localhost
REDIS_PORT ?= 6379
REDIS_PASSWORD ?= invostar_redis_dev_2026

COMPOSE       ?= docker compose
PKG_MGR       ?= $(shell if command -v pnpm >/dev/null 2>&1; then echo pnpm; else echo npm; fi)

# Colors for terminal output
COLOR_RESET   := \033[0m
COLOR_BOLD    := \033[1m
COLOR_MAUVE   := \033[38;2;118;106;122m
COLOR_GREEN   := \033[32m
COLOR_YELLOW  := \033[33m
COLOR_CYAN    := \033[36m

.PHONY: help up down logs build docker-up docker-down docker-build docker-logs \
        dev-infra dev-infra-down dev-infra-logs dev-backend dev-frontend \
        prod-build prod-up prod-down prod-logs prod-migrate prod-seed \
        migrate-up migrate-down migrate-status migrate-create \
        seed seed-system seed-essential seed-demo \
        test test-backend test-backend-db test-backend-coverage test-frontend test-e2e \
        lint lint-backend lint-frontend clean

## ── HELP ──────────────────────────────────────────────────────────────────────

help: ## Show this interactive help message
	@echo -e "$(COLOR_BOLD)$(COLOR_MAUVE)Invostar ERP & High-Speed POS$(COLOR_RESET)"
	@echo -e "Available targets in root Makefile:\n"
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z0-9_-]+:.*?## / {printf "  $(COLOR_CYAN)%-22s$(COLOR_RESET) %s\n", $$1, $$2}' $(MAKEFILE_LIST)

## ── DOCKER COMPOSE ORCHESTRATION ──────────────────────────────────────────────

up: docker-up ## Start full Invostar stack via Docker Compose (alias for docker-up)
down: docker-down ## Stop full Invostar stack (alias for docker-down)
logs: docker-logs ## Tail logs for all containers (alias for docker-logs)
build: docker-build ## Build all containers (alias for docker-build)

docker-up: ## Start entire stack (PostgreSQL, Redis, Go Backend, Nuxt Frontend)
	@echo -e "$(COLOR_GREEN)Starting full Invostar stack...$(COLOR_RESET)"
	@$(COMPOSE) up -d

docker-down: ## Stop all stack containers
	@echo -e "$(COLOR_YELLOW)Stopping Invostar stack...$(COLOR_RESET)"
	@$(COMPOSE) down

docker-build: ## Build all Docker container images
	@echo -e "$(COLOR_GREEN)Building Invostar container images...$(COLOR_RESET)"
	@$(COMPOSE) build

docker-logs: ## Follow logs for all stack containers
	@$(COMPOSE) logs -f

## ── INFRASTRUCTURE CONTAINERS ────────────────────────────────────────────────

dev-infra: ## Start Redis 7 container in background (PostgreSQL runs locally on host)
	@echo -e "$(COLOR_GREEN)Starting Invostar Redis cache container...$(COLOR_RESET)"
	@$(COMPOSE) up -d redis

dev-infra-down: ## Stop Redis container
	@echo -e "$(COLOR_YELLOW)Stopping Invostar Redis container...$(COLOR_RESET)"
	@$(COMPOSE) stop redis

dev-infra-logs: ## Follow Redis container logs
	@$(COMPOSE) logs -f redis

## ── PRODUCTION ORCHESTRATION ──────────────────────────────────────────────────

prod-build: docker-build ## Build all production Docker containers (alias for docker-build)

prod-up: docker-up ## Start full production stack in background (alias for docker-up)

prod-down: docker-down ## Stop production stack (alias for docker-down)

prod-logs: docker-logs ## Tail production container logs (alias for docker-logs)

prod-migrate: ## Run database migrations inside running backend container
	@echo -e "$(COLOR_GREEN)Running production migrations...$(COLOR_RESET)"
	@$(COMPOSE) exec backend /app/bin/migrate up

prod-seed: ## Seed essential system roles and master permissions in production
	@echo -e "$(COLOR_GREEN)Seeding system roles in production...$(COLOR_RESET)"
	@$(COMPOSE) exec backend /app/bin/seed --tier=system

## ── LOCAL DEVELOPMENT ────────────────────────────────────────────────────────

dev-backend: ## Run Go API Gateway and microservices in development mode
	@echo -e "$(COLOR_GREEN)Starting Go Backend API Gateway...$(COLOR_RESET)"
	@cd backend && go run cmd/gateway/main.go

dev-frontend: ## Run Nuxt 3 Frontend and POS terminal on port 3000
	@echo -e "$(COLOR_GREEN)Starting Nuxt 3 Frontend development server...$(COLOR_RESET)"
	@cd frontend && if [ "$(PKG_MGR)" = "pnpm" ]; then pnpm dev; else npm run dev; fi

## ── DATABASE MIGRATIONS ──────────────────────────────────────────────────────

migrate-up: ## Apply all pending database schema migrations
	@echo -e "$(COLOR_GREEN)Applying database migrations...$(COLOR_RESET)"
	@cd backend && go run cmd/migrate/main.go -database "$(DATABASE_URL)" up

migrate-down: ## Rollback the last applied database migration step
	@echo -e "$(COLOR_YELLOW)Rolling back last database migration...$(COLOR_RESET)"
	@cd backend && go run cmd/migrate/main.go -database "$(DATABASE_URL)" down 1

migrate-status: ## Check database schema migration status
	@echo -e "$(COLOR_GREEN)Checking database migration status...$(COLOR_RESET)"
	@cd backend && go run cmd/migrate/main.go -database "$(DATABASE_URL)" status

migrate-create: ## Create a new SQL migration file (usage: make migrate-create name=migration_name)
	@if [ -z "$(name)" ]; then \
		echo -e "$(COLOR_YELLOW)Error: name argument is required. Usage: make migrate-create name=add_feature$(COLOR_RESET)"; \
		exit 1; \
	fi
	@mkdir -p backend/migrations
	@timestamp=$$(date +%Y%m%d%H%M%S); \
	touch backend/migrations/$${timestamp}_$(name).up.sql; \
	touch backend/migrations/$${timestamp}_$(name).down.sql; \
	echo -e "$(COLOR_GREEN)Created migration files: backend/migrations/$${timestamp}_$(name).up.sql and down.sql$(COLOR_RESET)"

## ── DATABASE SEEDERS ─────────────────────────────────────────────────────────

seed-system: ## Seed Tier 1: Master system permissions, roles, and base UOM categories
	@echo -e "$(COLOR_GREEN)Seeding Tier 1: System permissions, roles, and standard UOMs...$(COLOR_RESET)"
	@cd backend && go run cmd/seed/main.go --tier=system

seed-essential: ## Seed Tier 2: Essential Onboarding (Org, Branch, Warehouse, SuperAdmin)
	@echo -e "$(COLOR_GREEN)Seeding Tier 2: Essential Onboarding data...$(COLOR_RESET)"
	@cd backend && go run cmd/seed/main.go --tier=essential

seed-demo: ## Seed Tier 3: Demo Retail Catalog, sample products, barcodes, and orders
	@echo -e "$(COLOR_GREEN)Seeding Tier 3: Demo Retail Catalog and POS records...$(COLOR_RESET)"
	@cd backend && go run cmd/seed/main.go --tier=demo

seed: seed-system seed-essential seed-demo ## Run all three seed tiers sequentially for local development

## ── TESTING & QUALITY ASSURANCE ──────────────────────────────────────────────

test: test-backend test-frontend ## Run both backend and frontend test suites

test-backend: ## Run all Go unit and integration tests with race detector
	@echo -e "$(COLOR_GREEN)Running Go backend unit tests with race detection...$(COLOR_RESET)"
	@cd backend && go test -v -race ./...

test-backend-db: ## Run ALL backend tests incl. Postgres integration on a throwaway DB (set TEST_PG_URL for your local role)
	@set -e; \
	echo -e "$(COLOR_GREEN)Creating scratch database $(TEST_DB_NAME)...$(COLOR_RESET)"; \
	psql "$(TEST_PG_URL)/postgres" -v ON_ERROR_STOP=1 -q -c "DROP DATABASE IF EXISTS $(TEST_DB_NAME)" -c "CREATE DATABASE $(TEST_DB_NAME)"; \
	status=0; \
	( for f in backend/migrations/*.up.sql backend/seeds/0*.sql; do \
	    psql "$(TEST_PG_URL)/$(TEST_DB_NAME)" -v ON_ERROR_STOP=1 -q -f "$$f" >/dev/null || { echo "failed applying $$f"; exit 1; }; \
	  done; \
	  echo -e "$(COLOR_GREEN)Running Go tests against $(TEST_DB_NAME) with race detection...$(COLOR_RESET)"; \
	  cd backend && DATABASE_URL="$(TEST_PG_URL)/$(TEST_DB_NAME)?sslmode=$(DB_SSLMODE)" go test -race -count=1 ./... ) || status=$$?; \
	psql "$(TEST_PG_URL)/postgres" -v ON_ERROR_STOP=1 -q -c "DROP DATABASE IF EXISTS $(TEST_DB_NAME)"; \
	exit $$status

test-backend-coverage: ## Run Go tests with race detection and HTML coverage report
	@echo -e "$(COLOR_GREEN)Running Go backend tests with coverage report...$(COLOR_RESET)"
	@cd backend && go test -v -race -coverprofile=coverage.out ./... && go tool cover -html=coverage.out -o coverage.html

test-frontend: ## Run frontend unit tests using Vitest
	@echo -e "$(COLOR_GREEN)Running Nuxt 3 / Vitest unit tests...$(COLOR_RESET)"
	@cd frontend && if [ "$(PKG_MGR)" = "pnpm" ]; then pnpm test:unit; else npm run test:unit; fi

test-e2e: ## Run end-to-end browser tests using Playwright
	@echo -e "$(COLOR_GREEN)Running Playwright E2E cashier tests...$(COLOR_RESET)"
	@cd frontend && if [ "$(PKG_MGR)" = "pnpm" ]; then pnpm test:e2e; else npm run test:e2e; fi

## ── CODE QUALITY & LINTING ───────────────────────────────────────────────────

lint: lint-backend lint-frontend ## Lint both backend Go and frontend Nuxt codebases

lint-backend: ## Run golangci-lint on backend code
	@echo -e "$(COLOR_GREEN)Linting Go backend...$(COLOR_RESET)"
	@cd backend && golangci-lint run ./...

lint-frontend: ## Run ESLint and TypeScript checks on frontend code
	@echo -e "$(COLOR_GREEN)Linting Nuxt 3 frontend...$(COLOR_RESET)"
	@cd frontend && if [ "$(PKG_MGR)" = "pnpm" ]; then pnpm lint; else npm run lint; fi

## ── CLEANUP ──────────────────────────────────────────────────────────────────

clean: ## Clean up compiled binaries, coverage files, and temporary caches
	@echo -e "$(COLOR_YELLOW)Cleaning build artifacts, coverage reports, and caches...$(COLOR_RESET)"
	@rm -rf backend/bin
	@rm -f backend/coverage.out backend/coverage.html
	@rm -rf frontend/.nuxt frontend/.output frontend/dist

