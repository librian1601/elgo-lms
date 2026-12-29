SHELL := /bin/bash
PATH := $(PATH):/usr/local/go/bin:$(HOME)/go/bin
export PATH

-include .env
export

.PHONY: gen migrate-up migrate-down migrate-status seed-admin lint test check dev-backend dev-frontend build-release loadtest-exam test-e2e

gen:
	@mkdir -p backend/internal/api/generated/installapi backend/internal/db frontend/src/api/generated
	cd backend && sqlc generate
	cd backend && oapi-codegen -config oapi-codegen.yaml ../api/openapi.yaml
	cd backend && oapi-codegen -config oapi-codegen.installer.yaml ../api/openapi.yaml
	cd frontend && npx --no-install openapi-typescript ../api/openapi.yaml -o src/api/generated/schema.d.ts

migrate-up:
	goose -dir backend/sql/migrations postgres "$(DATABASE_URL)" up

migrate-down:
	goose -dir backend/sql/migrations postgres "$(DATABASE_URL)" down

migrate-status:
	goose -dir backend/sql/migrations postgres "$(DATABASE_URL)" status

seed-admin:
	cd backend && go run ./cmd/seed-admin

lint:
	cd backend && golangci-lint run ./...
	cd frontend && npm run lint

test:
	cd backend && go test -race -timeout 20m ./...
	cd frontend && npm run build

check: lint test

dev-backend:
	cd backend && air

dev-frontend:
	cd frontend && npm run dev

# Single binary with the web interface embedded (build tag embed_ui), which
# serves the SPA and the API on one origin. RELEASE_API_BASE_URL=/ makes the
# SPA call the API on the origin it was loaded from.
RELEASE_API_BASE_URL ?= /
WEBUI_DIST := backend/internal/webui/dist
build-release:
	cd frontend && VITE_API_BASE_URL=$(RELEASE_API_BASE_URL) npm run build
	find $(WEBUI_DIST) -mindepth 1 ! -name .gitkeep -delete
	cp -R frontend/dist/. $(WEBUI_DIST)/
	@mkdir -p bin
	cd backend && go build -tags embed_ui -trimpath -o ../bin/elgo-lms ./cmd/server
	@echo "Built bin/elgo-lms with the web interface embedded."

# Exam load test: 1,000 students against a throwaway elgo_lms_loadtest
# database that is created, migrated and dropped (see docs/LOADTEST_M4.md).
# Pass flags through LOADTEST_ARGS, e.g. make loadtest-exam LOADTEST_ARGS="-students=3000".
LOADTEST_ARGS ?=
loadtest-exam:
	cd backend && go run ./cmd/loadtest-exam $(LOADTEST_ARGS)

# Frontend Playwright E2E QA suite against the embedded-UI release binary on
# an isolated elgo_lms_e2e database and Redis DB 14 (never touches elgo_lms_dev).
# Set SKIP_BUILD=1 to reuse ./bin/elgo-lms; pass Playwright flags via E2E_ARGS.
E2E_ARGS ?=
SKIP_BUILD ?=
test-e2e:
	SKIP_BUILD=$(SKIP_BUILD) E2E_ARGS="$(E2E_ARGS)" node frontend/e2e/run-e2e.mjs
