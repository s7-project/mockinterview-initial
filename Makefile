# MockMATE - developer entrypoints.
#
#   make help          list targets
#   make up            full stack in Docker (SQLite)      -> http://localhost:5173
#   make up-postgres   full stack in Docker (PostgreSQL)
#   make backend       run the Go API locally  (needs make ml running too)
#   make ml            run the ML engine locally
#   make web           run the frontend dev server (proxies /api -> :8080)
#   make test          everything: Go + Python + frontend build

SHELL := /bin/bash
GO    ?= go

.PHONY: help up up-postgres down logs ps \
        backend ml web build \
        test test-backend test-ml test-web \
        lint fmt clean

help: ## List available targets
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2}'

# ---- docker ----

up: ## Full stack with Docker Compose (SQLite)
	docker compose up --build

up-postgres: ## Full stack with Docker Compose (PostgreSQL)
	docker compose -f docker-compose.yml -f docker-compose.postgres.yml up --build

down: ## Stop the stack (add VOLUMES=... never; data volumes persist)
	docker compose -f docker-compose.yml -f docker-compose.postgres.yml down

logs: ## Tail backend + engine logs
	docker compose logs -f backend ml_engine

ps: ## Show compose status
	docker compose ps

# ---- local development ----

backend: ## Run the Go API locally (port 8080)
	cd backend && $(GO) run ./cmd/api

ml: ## Run the ML engine locally (port 8000)
	cd ml_engine && uvicorn app.main:app --reload --port 8000

web: ## Run the Vite dev server (port 5173, proxies /api to :8080)
	cd frontend && npm run dev

build: ## Build the backend binary to backend/bin/api
	cd backend && $(GO) build -o bin/api ./cmd/api

# ---- tests ----

test: test-backend test-ml test-web ## Run every test suite

test-backend: ## Go unit + API tests
	cd backend && $(GO) test ./... -v

test-ml: ## ML engine pytest suite
	cd ml_engine && pytest

test-web: ## Frontend production build (catches breakage)
	cd frontend && npm ci --no-audit --no-fund && npm run build

# ---- hygiene ----

lint: ## gofmt check + go vet
	cd backend && test -z $$($(GO) fmt ./...) && $(GO) vet ./...

fmt: ## Format backend code
	cd backend && $(GO) fmt ./...

clean: ## Remove build artifacts and local data
	rm -rf backend/bin frontend/dist
	$(GO) clean -testcache
