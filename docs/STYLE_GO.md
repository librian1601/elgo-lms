# STYLE_GO.md — Backend Go Coding Standards

## 1. Core Philosophy
Write boring, explicit, idiomatic Go. Avoid deep inheritance hierarchies, reflection magic, and premature abstractions.

## 2. Project & Package Conventions
- **Router:** `github.com/go-chi/chi/v5`. Bind generated OpenAPI handlers (`oapi-codegen` strict server interface) directly to module handlers.
- **Database:** `github.com/jackc/pgx/v5/pgxpool` + `sqlc`.
  - Keep SQL queries readable, explicitly list columns (NEVER `SELECT *`), and use PostgreSQL named parameters or clear `$1, $2` bindings.
  - Every `sqlc` query MUST be scoped to its owning module (separate query files per module: `backend/sql/queries/iam.sql`, `course.sql`, etc.).
- **UUIDs:** Use `github.com/google/uuid` (`uuid.NewV7()` for new primary keys).
- **Logging:** Use standard library `log/slog` with JSON output in production and text output in development. Always include `request_id` and `user_id` when available.

## 3. Error Handling
- Always wrap errors with context: `fmt.Errorf("course.CreateCourse: %w", err)`.
- Define typed sentinel/domain errors in `internal/platform/apperr` (e.g., `ErrNotFound`, `ErrForbidden`, `ErrConflict`, `ErrValidation`).
- Map domain errors to consistent HTTP Problem JSON responses (`code`, `message`, `details`) exclusively in the HTTP handler/middleware layer—NEVER return raw SQL or stack traces to clients.
- NEVER ignore returned errors (`_ = ...` is forbidden except for explicitly documented `defer resp.Body.Close()`).

## 4. Context & Concurrency
- Always pass `ctx context.Context` as the first parameter of every service, repository, and DB method.
- Respect `ctx.Done()` in loops and background workers.
- Every goroutine spawned outside an HTTP request MUST have a clear shutdown path (via `context.Context` cancellation or `errgroup.Group`) to prevent leaks.

## 5. Module Boundaries & Events
- Inter-module dependencies MUST be injected via small Go interfaces defined on the consumer side.
- After committing a DB transaction for a state change, publish a typed event to `platform/eventbus` (never publish before `tx.Commit()` succeeds).

## 6. Testing Rules
- Table-driven unit tests (`*_test.go`) for all business logic (especially RBAC, grading formulas, quiz scoring).
- Use `t.Parallel()` where safe.
- Always run tests with `-race` (`go test -race ./...`).
- Integration tests must clean up their test data or run inside a rolled-back transaction / isolated test DB.