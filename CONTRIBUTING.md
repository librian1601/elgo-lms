# Contributing to elgo-lms

Thank you for helping improve `elgo-lms`. This guide covers the local setup, the rules every change follows, and how to get a pull request merged.

- **Bugs and feature ideas:** open an issue with the bug report or feature request form.
- **Security vulnerabilities:** do **not** open a public issue. Follow [SECURITY.md](SECURITY.md).
- **Larger changes** (a new module, a schema redesign, a new dependency): open a feature request first so the design can be agreed before you write code.

## 1. Prerequisites

| Tool | Version | Notes |
| :--- | :--- | :--- |
| Go | 1.27.4 or newer | Version pinned in [`backend/go.mod`](backend/go.mod) |
| Node.js and npm | Node 22.12 or newer | Declared in [`frontend/package.json`](frontend/package.json) `engines` |
| PostgreSQL | 16 or newer | Native packages, Homebrew, DBngin or a managed instance |
| Redis | 7 or newer | Same |
| [`sqlc`](https://sqlc.dev) | 1.31+ | Generates Go query code from SQL |
| [`oapi-codegen`](https://github.com/oapi-codegen/oapi-codegen) | v2.9+ | Generates the Go API server |
| [`goose`](https://github.com/pressly/goose) | v3.30+ | Runs SQL migrations |
| [`golangci-lint`](https://golangci-lint.run) | v2.15+ | Backend linter (same version as CI) |
| [`air`](https://github.com/air-verse/air) | optional | Live reload for `make dev-backend` |

The Go tools install with `go install`, for example:

```bash
go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1
go install github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.9.0
go install -tags='no_clickhouse no_libsql no_mssql no_mysql no_sqlite no_turso no_vertica no_ydb' \
  github.com/pressly/goose/v3/cmd/goose@v3.30.2
```

Docker is not needed for development.

## 2. Local setup

```bash
git clone https://github.com/<your-account>/elgo-lms.git
cd elgo-lms
cp .env.example .env
cd frontend && npm ci && cd ..
```

Edit `.env`:

- `DATABASE_URL`: your development database, for example `elgo_lms_dev`.
- `TEST_DATABASE_URL`: a **separate** database whose name ends in `_test`. Integration tests write to it.
- `REDIS_ADDR` and `TEST_REDIS_DB`: tests use Redis database `14` so they never touch development data.

Create both databases, then apply the migrations and seed a local administrator:

```bash
make migrate-up
goose -dir backend/sql/migrations postgres "$TEST_DATABASE_URL" up
make seed-admin
```

Run the backend and the frontend in two terminals:

```bash
make dev-backend    # API on http://localhost:8080
make dev-frontend   # SPA on http://localhost:5173
```

## 3. Repository layout

| Path | Contents |
| :--- | :--- |
| `api/openapi.yaml` | The REST API contract: the single source of truth for endpoints and payloads |
| `backend/cmd/` | `server` (the application) and tools for development and tests, such as `seed-admin` and `loadtest-exam` |
| `backend/internal/modules/<domain>/` | The 31 domain modules: handlers, services, repositories, events |
| `backend/internal/platform/` | Shared infrastructure: config, db, redis, rbac, realtime, storage, worker, sanitize |
| `backend/sql/migrations/` | `goose` migrations, embedded in the binary |
| `backend/sql/queries/<module>.sql` | `sqlc` queries, one file per module |
| `frontend/src/features/<domain>/` | Frontend feature slices |
| `frontend/src/components/ui/` | Shared UI primitives |
| `frontend/src/styles/tokens.css` | Semantic design tokens for light and dark themes |
| `frontend/e2e/` | Browser tests with Playwright |
| `deploy/` | Installers, packages (`packaging/`, `windows/`), Compose files, the public demo and templates for proxies and Kubernetes |
| `docs/`, `scripts/` | Documentation, and the script that takes its screenshots |

Read [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) before changing module boundaries.

## 4. Engineering rules

Pull requests that break these rules are not merged, even when CI passes.

### Contract-first API
1. Change [`api/openapi.yaml`](api/openapi.yaml) **first**: paths, schemas, error responses.
2. Run `make gen`.
3. Implement the generated interfaces.

**Never edit generated files by hand:** `backend/internal/api/generated/`, `backend/internal/db/`, `frontend/src/api/generated/`. Commit them together with the source change that produced them.

### Database and module isolation
- Write explicit SQL in `backend/sql/queries/<module>.sql`. No ORM, and **no `SELECT *`**: list every column.
- A module reads and writes **only its own tables**. To use another module's data, call a small Go interface defined on the consumer side (wired in `backend/internal/api/` or `backend/internal/app/`), or react to an event from `internal/platform/eventbus`. No cross-module `JOIN`s.
- Publish events **only after** the database transaction has committed.
- New migrations go in `backend/sql/migrations/` with the next number and both `Up` and `Down` sections. Core tables use UUIDv7 primary keys, `TIMESTAMPTZ` timestamps in UTC, and `metadata JSONB NOT NULL DEFAULT '{}'`. Never edit a migration that has been released.

### Go
- Write plain, explicit Go. Pass `ctx context.Context` first to every service, repository and database call.
- Wrap errors with context (`fmt.Errorf("course.CreateCourse: %w", err)`) and map domain errors to HTTP problem responses only in the handler layer. Never return raw SQL errors to clients.
- Never discard an error with `_ =`.
- Every background goroutine needs a shutdown path through context cancellation.
- Log with `log/slog`.
- Prefer table-driven tests; tests must pass with `-race`, and integration tests must clean up after themselves.

### TypeScript and React
- `strict` TypeScript. **Never use `any`**: use `unknown` and narrow it.
- Use request and response types from `src/api/generated/schema.d.ts`; do not redeclare API types by hand.
- Server state lives in TanStack Query; use Zustand only for global client state.
- **Semantic design tokens only.** Style with token-backed classes (`bg-surface`, `text-foreground`, `bg-primary`, …) or `var(--color-*)`. Hard-coded hex or RGB colors and raw Tailwind palette classes (`bg-blue-600`) are not accepted for brand or layout surfaces.
- Expose `<ExtensionSlot name="..." context={...} />` at major layout and navigation anchors.
- All visible text goes through `useI18n()`. Add every new key to both the Indonesian (`id`) and English (`en`) locale files in `src/core/i18n/locales/`, and prefer CSS logical properties (`ms-*`, `pe-*`, `text-start`) so right-to-left languages work.
- Build controls from `src/components/ui/` instead of one-off styles.

### Security
- Sanitize user HTML on write with `internal/platform/sanitize`; render it with `SafeContent`.
- Validate uploaded images with `internal/platform/imagecheck`.
- Every new route is protected by default. Making a route public or optional-auth requires an explicit entry in the route access map and a reason in the pull request.
- Check capabilities through the RBAC engine at the right context level (`System → Category → Course → Activity`).

## 5. Verification gate

Run these before you open a pull request. CI runs the same checks.

```bash
make gen                      # when api/openapi.yaml or backend/sql/ changed; commit the output
make check                    # golangci-lint + oxlint + go test -race ./... + tsc + vite build
cd frontend && npm test       # frontend unit tests
make build-release            # single binary with the embedded SPA
cd backend && go test -tags embed_ui -race -count=1 ./internal/webui/...
make test-e2e                 # Playwright against that binary, on a database of its own
```

The browser tests need Chromium once: `cd frontend && npx playwright install chromium`. When you change them, also run `npm run typecheck:e2e` there.

A few backend tests use Redis timing and can fail on a busy machine; rerun once before investigating.

## 6. Translations

There are two ways to help with languages:

- **Indonesian and English** are part of the program. Change the files in `frontend/src/core/i18n/locales/` (`*.id.ts` and `*.en.ts`). TypeScript reports keys that are missing in one of them. Keep placeholders such as `{count}` as they are.
- **Other languages** are language packs that need no change to the code. In a running portal, open *Site administration → General → General & Language → Languages*, export the template, translate it, and import it again. The import checks the placeholders. To share a finished pack, open a feature request and attach the file.

Write short, plain sentences, and use the same word for the same thing everywhere. For a right-to-left language, look at a few pages with the pack enabled and report layout problems as bugs.

## 7. Commits and pull requests

1. Fork the repository and branch from `main` (`feat/quiz-overrides`, `fix/forum-ws-reconnect`).
2. Keep each pull request to **one topic**. Do not mix refactoring with features.
3. Write commit messages in [Conventional Commits](https://www.conventionalcommits.org/) style, as in the existing history: `feat(quiz): …`, `fix(realtime): …`, `docs: …`, `chore: …`.
4. Add or update tests, documentation and the `Unreleased` section of [CHANGELOG.md](CHANGELOG.md).
5. Open the pull request against `main` and fill in the template.
6. A maintainer reviews it once CI is green. Maintainers squash or merge; please do not force-push after review has started unless asked.

## 8. License of contributions

`elgo-lms` is licensed under the [GNU AGPL-3.0](LICENSE). By submitting a contribution, you agree that it is licensed under the same terms. If you add a dependency, a font or other work of somebody else, check that its license allows this, and add it to [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
