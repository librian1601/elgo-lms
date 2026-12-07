SHELL := /bin/bash
PATH := $(PATH):/usr/local/go/bin:$(HOME)/go/bin
export PATH

-include .env
export

.PHONY: gen migrate-up migrate-down migrate-status seed-admin lint test check dev-backend dev-frontend

gen:
	@mkdir -p backend/internal/api/generated backend/internal/db frontend/src/api/generated
	cd backend && sqlc generate
	cd backend && oapi-codegen -config oapi-codegen.yaml ../api/openapi.yaml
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
