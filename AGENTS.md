# AGENTS.md — elgo-lms Master Engineering Contract

## 1. Project Identity & Stack
**elgo-lms** is a realtime-first, high-concurrency open-source LMS built as a Modular Monolith.
- **Backend (`backend/`):** Go 1.27+, `chi/v5`, PostgreSQL 16+ (`pgx/v5` + `sqlc`), Redis, `goose`, `oapi-codegen`, `log/slog`.
- **Frontend (`frontend/`):** React + Vite + TypeScript `5.8.x` (`npm`, `strict: true`), `oxlint`, TanStack Query, Zustand, Tailwind CSS with semantic CSS Design Tokens, `openapi-typescript`.
- **Local Services:** PostgreSQL & Redis managed via **DBngin** (do NOT introduce Docker dependencies for local dev).

## 2. On-Demand Reading Map (Save Context Window)
- Product scope, glossary, phases → `docs/PROJECT_SPEC.md`
- System architecture, module boundaries, extensibility → `docs/ARCHITECTURE.md`
- Active tasks & milestone order → `docs/BACKLOG.md`
- Editing `backend/` → MUST read `docs/STYLE_GO.md` first.
- Editing `frontend/` → MUST read `docs/STYLE_TS.md` first.

## 3. Non-Negotiable Hard Constraints
1. **Contract-First API:** Define/update endpoints in `api/openapi.yaml` first, then run `make gen`. NEVER hand-edit generated files (`backend/internal/api/generated/*`, `backend/internal/db/*`, `frontend/src/api/generated/*`).
2. **Modular Isolation:** `backend/internal/modules/<domain>` MUST NOT query or mutate another module's DB tables directly. Communicate only via Go interfaces or `internal/platform/eventbus`.
3. **No ORM & No `SELECT *`:** Use explicit PostgreSQL queries in `backend/sql/queries/<module>.sql` compiled via `sqlc`.
4. **Extensibility Readiness:**
   - Core DB tables MUST include `metadata JSONB NOT NULL DEFAULT '{}'`, `UUID` (v7) PKs, and UTC `TIMESTAMPTZ` timestamps.
   - Publish typed events to `platform/eventbus` ONLY after DB transaction commit succeeds.
   - Frontend MUST use semantic CSS Variables (`var(--color-*)`) and NEVER hardcode hex colors or raw Tailwind color palettes for brand/layout surfaces.
   - Expose `<ExtensionSlot name="..." context={...} />` at major layout/navigation anchors.
5. **Strict Typing:** NEVER use `any` in TypeScript. NEVER ignore errors (`_ = ...`) in Go.
6. **Single-Task Discipline:** Work on ONE unchecked task at a time from the active milestone in `docs/BACKLOG.md`. Never skip to Milestone N+1 before Milestone N passes.

## 4. Standard CLI Commands (`Makefile`)
- `make gen`          — Run `sqlc` + OpenAPI Go & TypeScript codegen
- `make migrate-up`   — Apply pending `goose` SQL migrations
- `make test`         — Run `go test -race ./...` + `tsc --noEmit` + Vite build
- `make lint`         — Run `golangci-lint` + `oxlint`
- `make check`        — Mandatory verification gate (`lint` + `test`)

## 5. Definition of Done (Every Task)
1. SQL migration tested with `make migrate-up` (if schema changed).
2. `api/openapi.yaml` updated and `make gen` succeeded cleanly (if API changed).
3. Unit/integration tests added and passing with `-race`.
4. `make check` exits with status `0` (NEVER claim done without running it).
5. Mark `[x]` on the completed task in `docs/BACKLOG.md`.
## Third-Party Agent Skills Precedence
Installed skills under `.agents/skills/` (symlinked to `.claude/skills/` and `.agent/skills/`) provide design craft, React performance, and PostgreSQL optimization guidance.
If ANY third-party skill conflicts with repository contracts (`AGENTS.md`, `docs/ARCHITECTURE.md`, `docs/STYLE_GO.md`, or `docs/STYLE_TS.md`—such as raw Tailwind palette colors, hardcoded hex values, bypassing semantic CSS tokens, or cross-module SQL joins), **repository documents ALWAYS win**.
