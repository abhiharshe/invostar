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

REDIS_HOST ?= localhost
REDIS_PORT ?= 6379
REDIS_PASSWORD ?= invostar_redis_dev_2026

COMPOSE_INFRA := docker compose -f docker/docker-compose.infra.yml
COMPOSE_PROD  := docker compose -f docker/docker-compose.prod.yml

# Colors for terminal output
COLOR_RESET   := \033[0m
COLOR_BOLD    := \033[1m
COLOR_MAUVE   := \033[38;2;118;106;122m
COLOR_GREEN   := \033[32m
COLOR_YELLOW  := \033[33m
COLOR_CYAN    := \033[36m

.PHONY: help dev-infra dev-infra-down dev-infra-logs dev-backend dev-frontend \
        prod-build prod-up prod-down prod-logs prod-migrate prod-seed \
        migrate-up migrate-down migrate-create \
        seed seed-system seed-essential seed-demo \
        test test-backend test-backend-coverage test-frontend test-e2e \
        lint lint-backend lint-frontend clean

## ── HELP ──────────────────────────────────────────────────────────────────────

help: ## Show this interactive help message
	@echo -e "$(COLOR_BOLD)$(COLOR_MAUVE)Invostar ERP & High-Speed POS$(COLOR_RESET)"
	@echo -e "Available targets in root Makefile:\n"
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z0-9_-]+:.*?## / {printf "  $(COLOR_CYAN)%-22s$(COLOR_RESET) %s\n", $$1, $$2}' $(MAKEFILE_LIST)

## ── PRODUCTION ORCHESTRATION ──────────────────────────────────────────────────

prod-build: ## Build all production Docker containers (Frontend SSR, Backend API Gateway)
	@echo -e "$(COLOR_GREEN)Building production Docker containers...$(COLOR_RESET)"
	@$(COMPOSE_PROD) build

prod-up: ## Start full production stack in background (Nginx, SSR, API, PostgreSQL, Redis)
	@echo -e "$(COLOR_GREEN)Starting Invostar production stack...$(COLOR_RESET)"
	@$(COMPOSE_PROD) up -d

prod-down: ## Stop production stack
	@echo -e "$(COLOR_YELLOW)Stopping Invostar production stack...$(COLOR_RESET)"
	@$(COMPOSE_PROD) down

prod-logs: ## Tail production container logs
	@$(COMPOSE_PROD) logs -f

prod-migrate: ## Run database migrations inside production environment
	@echo -e "$(COLOR_GREEN)Running production migrations...$(COLOR_RESET)"
	@$(COMPOSE_PROD) run --rm backend-migrate

prod-seed: ## Seed essential system roles and master permissions in production
	@echo -e "$(COLOR_GREEN)Seeding system roles in production...$(COLOR_RESET)"
	@$(COMPOSE_PROD) run --rm backend-seed

## ── INFRASTRUCTURE & CONTAINERS ──────────────────────────────────────────────

dev-infra: ## Start PostgreSQL 16 and Redis 7 containers in background
	@echo -e "$(COLOR_GREEN)Starting Invostar infrastructure containers (PostgreSQL & Redis)...$(COLOR_RESET)"
	@$(COMPOSE_INFRA) up -d

dev-infra-down: ## Stop and remove infrastructure containers
	@echo -e "$(COLOR_YELLOW)Stopping Invostar infrastructure containers...$(COLOR_RESET)"
	@$(COMPOSE_INFRA) down

dev-infra-logs: ## Follow infrastructure container logs (PostgreSQL & Redis)
	@$(COMPOSE_INFRA) logs -f

## ── LOCAL DEVELOPMENT ────────────────────────────────────────────────────────

dev-backend: ## Run Go API Gateway and microservices in development mode
	@echo -e "$(COLOR_GREEN)Starting Go Backend API Gateway...$(COLOR_RESET)"
	@cd backend && go run cmd/gateway/main.go

dev-frontend: ## Run Nuxt 3 Frontend and POS terminal on port 3000
	@echo -e "$(COLOR_GREEN)Starting Nuxt 3 Frontend development server...$(COLOR_RESET)"
	@cd frontend && pnpm dev

## ── DATABASE MIGRATIONS ──────────────────────────────────────────────────────

migrate-up: ## Apply all pending database schema migrations
	@echo -e "$(COLOR_GREEN)Applying database migrations...$(COLOR_RESET)"
	@if command -v migrate >/dev/null 2>&1; then \
		migrate -path backend/migrations -database "$(DATABASE_URL)" up; \
	elif command -v golang-migrate >/dev/null 2>&1; then \
		golang-migrate -path backend/migrations -database "$(DATABASE_URL)" up; \
	else \
		docker run --rm -v $(CURDIR)/backend/migrations:/migrations --network host migrate/migrate:v4.17.0 -path=/migrations -database "$(DATABASE_URL)" up; \
	fi

migrate-down: ## Rollback the last applied database migration step
	@echo -e "$(COLOR_YELLOW)Rolling back last database migration...$(COLOR_RESET)"
	@if command -v migrate >/dev/null 2>&1; then \
		migrate -path backend/migrations -database "$(DATABASE_URL)" down 1; \
	elif command -v golang-migrate >/dev/null 2>&1; then \
		golang-migrate -path backend/migrations -database "$(DATABASE_URL)" down 1; \
	else \
		docker run --rm -v $(CURDIR)/backend/migrations:/migrations --network host migrate/migrate:v4.17.0 -path=/migrations -database "$(DATABASE_URL)" down 1; \
	fi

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

test-backend-coverage: ## Run Go tests with race detection and HTML coverage report
	@echo -e "$(COLOR_GREEN)Running Go backend tests with coverage report...$(COLOR_RESET)"
	@cd backend && go test -v -race -coverprofile=coverage.out ./... && go tool cover -html=coverage.out -o coverage.html

test-frontend: ## Run frontend unit tests using Vitest
	@echo -e "$(COLOR_GREEN)Running Nuxt 3 / Vitest unit tests...$(COLOR_RESET)"
	@cd frontend && pnpm test:unit

test-e2e: ## Run end-to-end browser tests using Playwright
	@echo -e "$(COLOR_GREEN)Running Playwright E2E cashier tests...$(COLOR_RESET)"
	@cd frontend && pnpm test:e2e

## ── CODE QUALITY & LINTING ───────────────────────────────────────────────────

lint: lint-backend lint-frontend ## Lint both backend Go and frontend Nuxt codebases

lint-backend: ## Run golangci-lint on backend code
	@echo -e "$(COLOR_GREEN)Linting Go backend...$(COLOR_RESET)"
	@cd backend && golangci-lint run ./...

lint-frontend: ## Run ESLint and TypeScript checks on frontend code
	@echo -e "$(COLOR_GREEN)Linting Nuxt 3 frontend...$(COLOR_RESET)"
	@cd frontend && pnpm lint

## ── CLEANUP ──────────────────────────────────────────────────────────────────

clean: ## Clean up compiled binaries, coverage files, and temporary caches
	@echo -e "$(COLOR_YELLOW)Cleaning build artifacts, coverage reports, and caches...$(COLOR_RESET)"
	@rm -rf backend/bin
	@rm -f backend/coverage.out backend/coverage.html
	@rm -rf frontend/.nuxt frontend/.output frontend/dist

