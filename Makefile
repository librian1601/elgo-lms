SHELL := /bin/bash
PATH := $(PATH):/usr/local/go/bin:$(HOME)/go/bin
export PATH

-include .env
export

.PHONY: gen migrate-up migrate-down migrate-status seed-admin lint test check dev-backend dev-frontend loadtest-exam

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
	cd backend && go test -race ./...
	cd frontend && npm run build

check: lint test

dev-backend:
	cd backend && air

dev-frontend:
	cd frontend && npm run dev

# M4-06 exam load test: 1,000 students against a throwaway elgo_lms_loadtest
# database that is created, migrated and dropped (see docs/LOADTEST_M4.md).
# Pass flags through LOADTEST_ARGS, e.g. make loadtest-exam LOADTEST_ARGS="-students=3000".
LOADTEST_ARGS ?=
loadtest-exam:
	cd backend && go run ./cmd/loadtest-exam $(LOADTEST_ARGS)
