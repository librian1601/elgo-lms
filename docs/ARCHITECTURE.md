# System Architecture — elgo-lms

`elgo-lms` is a realtime-first, high-concurrency open-source Learning Management System built as a **Modular Monolith** in **Go** (`chi/v5`, `pgx/v5`, `sqlc`, `goose`, `coder/websocket`, `log/slog`) paired with a **React + Vite + TypeScript** SPA (`TanStack Query`, `Zustand`, `Tailwind CSS`).

In production, `make build-release` compiles the backend and embeds the built SPA (`-tags embed_ui`) into a **single self-contained binary** requiring only **PostgreSQL 16+** and **Redis 7+**.

```text
                Browser (React SPA + IndexedDB Offline Exam Drafts)
                         │                                 │
              HTTPS / REST (/api/v1/*)         WebSocket (/api/v1/ws/*)
                         ▼                                 ▼
┌──────────────────────────────────────────────────────────────────────────────┐
│                       elgo-lms Single Binary (Go)                            │
│  ┌────────────────────────────────────────────────────────────────────────┐  │
│  │  app.Boot (SwitchableHandler) + webui (Embedded SPA, -tags embed_ui)   │  │
│  │   • Setup Mode: Web Installer (/api/v1/install/*)                      │  │
│  │   • Live Mode:  REST API, Signed Downloads, Exam WebSocket Hub         │  │
│  └───────────────────────────────────┬────────────────────────────────────┘  │
│                                      ▼                                       │
│  ┌────────────────────────────────────────────────────────────────────────┐  │
│  │  Domain Modules (backend/internal/modules/)                            │  │
│  │  iam | course | activity | assignment | quiz | gradebook | theme |     │  │
│  │  site | installer | system                                             │  │
│  └──────────────────┬─────────────────────────────┬───────────────────────┘  │
│                     ▼                             ▼                          │
│         [platform/eventbus]             [platform/db (pgx + sqlc)]           │
│         [platform/realtime]             [platform/storage (Local / S3)]      │
└─────────────────────┼─────────────────────────────┼──────────────────────────┘
                      ▼                             ▼
           [Redis 7+ (Cache,               [PostgreSQL 16+ &
        Rate Limit, Pub/Sub)]          Local Disk / S3-Compatible]
```

---

## 1. Two-Phase Boot & Zero-Restart Web Installer

`backend/internal/app` manages the server lifecycle through a `httpserver.SwitchableHandler` so the binary can bootstrap on a blank host without manual config editing:

1. **Setup Mode** (when `elgo.yaml` does not exist and required runtime environment variables are incomplete):
   - Generates a cryptographically random one-time **Setup Token** (or honors `ELGO_SETUP_TOKEN`) and prints it to stdout/logs.
   - Serves only `/api/v1/install/*` (plus the embedded SPA). All other `/api/v1/*` routes return `503 setup_required`, causing the frontend `SetupModeGuard` to route visitors directly to `/install`.
   - Protects token verification with an in-memory failure rate limiter scoped to the trusted client IP.
2. **Installation & Live Hand-Over (`POST /api/v1/install/complete`)**:
   - Validates and probes PostgreSQL, Redis, and the chosen storage driver (Local disk or S3-compatible bucket write/delete probe).
   - Runs embedded `goose` SQL migrations (`backend/sql/migrations/embed.go`).
   - Seeds the primary System Administrator (`admin`), site locale, institution identity, optional logo, and starting theme preset.
   - Atomically writes `elgo.yaml` (`0600`) with freshly generated JWT and download-signing secrets.
   - Calls `BuildLive` on the root server context and atomically swaps the active handler (`SwitchableHandler.Swap`) into **Live Mode**—with zero process restart. Subsequent requests to `/api/v1/install/*` immediately return `404`.
3. **Live Mode**:
   - Loads `elgo.yaml` (with environment variable overrides), initializes PostgreSQL, Redis, object storage, the RBAC checker, the WebSocket hub, the background exam expiry sweeper, and all domain modules.
   - Graceful shutdown drains the HTTP server first, then closes live components in reverse dependency order (sweeper → realtime hub → event bus → storage → Redis → PostgreSQL).

---

## 2. Contract-First API & Code Generation

All HTTP endpoints and payload schemas are defined in a single source of truth: [`api/openapi.yaml`](../api/openapi.yaml). Running `make gen` regenerates every typed boundary cleanly:

| Source | Tool | Generated Output |
| :--- | :--- | :--- |
| `backend/sql/queries/*.sql` | `sqlc` | `backend/internal/db/` (type-safe Go query bindings; no ORM, no `SELECT *`) |
| `api/openapi.yaml` | `oapi-codegen` | `backend/internal/api/generated/` (Live API router & DTOs) |
| `api/openapi.yaml` | `oapi-codegen` | `backend/internal/api/generated/installapi/` (Setup Mode installer API) |
| `api/openapi.yaml` | `openapi-typescript` | `frontend/src/api/generated/schema.d.ts` (TypeScript API types) |

Generated directories are never edited by hand.

---

## 3. Backend Module Boundaries (`backend/internal/modules/`)

The monolith is organized into domain modules under `backend/internal/modules/<domain>`. Each module typically separates HTTP adapters (`handler.go`), domain logic and authorization (`service.go`, `rules.go`), persistence (`repository.go` wrapping `sqlc` queries), and domain events (`events.go`).

| Module | Responsibilities |
| :--- | :--- |
| `iam` | Users, Argon2id credentials, JWT access/refresh token rotation with family revocation, roles, and role assignments. |
| `course` | Nested course categories, courses, sections, manual enrolment, and self-enrolment with optional enrolment keys and seat limits. |
| `activity` | Course activities (Markdown pages, signed file resources, and links to assignments/quizzes) and section ordering. |
| `assignment` | Assignment configuration, student file/text submissions, late tracking, teacher grading, and feedback. |
| `quiz` | Question bank (`mcq`, `multi_select`, `true_false`, `short_answer`, `essay`), timed exam attempts, idempotent autosave, WebSocket adapter, expiry sweeper, objective auto-grading, and manual essay grading. |
| `gradebook` | Weighted grade categories, grade items synced from assignments/quizzes, student grade breakdowns, teacher grade matrix, and CSV export. |
| `theme` | Institution name/tagline, logo upload, curated palettes, typography and border-radius presets, and public theme payload. |
| `site` | Site-wide administrative settings (such as active portal language `id` / `en`). |
| `installer` | Setup Mode token verification, PostgreSQL/Redis/Storage live probes, installation orchestration, and atomic `elgo.yaml` writer. |
| `system` | Public `/api/v1/health` and authenticated admin system health diagnostics (database, Redis, storage, runtime metrics). |

### Isolation Rules
- **No cross-module table access:** A module owns its database tables and SQL queries in `backend/sql/queries/<module>.sql`. Modules never run SQL `JOIN`s against or mutate another module's tables directly.
- **Explicit integration seams:** Cross-module reads/commands go through narrow Go interfaces wired at composition time in `backend/internal/api/` and `backend/internal/app/`.
- **Post-commit events:** Asynchronous side effects (such as updating gradebook entries or invalidating caches) are published to `platform/eventbus` only **after** the owning database transaction commits.

---

## 4. Core Platform Packages (`backend/internal/platform/`)

| Package | Role |
| :--- | :--- |
| `config/` | Loads `elgo.yaml` and environment variables, distinguishes Setup vs Live mode, parses `TRUSTED_PROXIES` CIDRs, and validates local/S3 storage settings. |
| `db/` | Configures `pgxpool` and provides transaction helpers (`WithTx`) over PostgreSQL 16+. |
| `redis/` | Configures the `go-redis` client used by RBAC caching, rate limiting, and realtime Pub/Sub. |
| `httpserver/` | Shared `chi/v5` middleware stack: structured `log/slog` access logs, CORS, JSON error/404 responses, `SwitchableHandler`, and anti-spoofing `ClientIP` extraction (defaults to `r.RemoteAddr` unless the peer matches `TRUSTED_PROXIES`, then walks `X-Forwarded-For` right-to-left). |
| `ratelimit/` | Redis-backed rate limiters protecting authentication and self-enrolment endpoints per trusted client IP. |
| `rbac/` | Context-scoped capability engine (`System -> Category -> Course -> Activity`) with Redis caching and safe PostgreSQL fallback under heavy load. |
| `realtime/` | `coder/websocket` connection hub with room subscriptions, Redis Pub/Sub fanout across instances, authoritative timer broadcasts, and non-blocking slow-consumer dropping with immediate `CloseNow()` teardown. |
| `eventbus/` | In-process typed event dispatcher decoupling cross-module side effects after transaction commit. |
| `storage/` | Unified `Store` abstraction with two drop-in drivers: **Local disk** (HMAC-signed time-limited download URLs) and **S3-compatible** (AWS SDK v2 supporting AWS S3, Cloudflare R2, MinIO, and DigitalOcean Spaces with SigV4 presigned URLs and a write/delete `Probe` for the installer). |
| `apperr/` & `authctx/` | Canonical domain error types mapped to consistent JSON error responses, plus request-scoped authenticated principal helpers. |

### Embedded Web UI (`backend/internal/webui/`)
- Default `go build` compiles with `embed_disabled.go` (API-only mode for fast local iteration with Vite HMR).
- Production builds (`-tags embed_ui`, via `make build-release`) embed `backend/internal/webui/dist/` via `go:embed`, serving immutable hashed assets with long-term caching and SPA fallback routing for client-side paths while preserving JSON `404` responses under `/api/`.

---

## 5. Offline-Resilient Realtime Exam Engine

High-concurrency exams are engineered to survive brief network drops and submission spikes without losing student answers:

1. **Ticketed WebSocket Auth:** Clients exchange their authenticated session for a short-lived single-use ticket and connect to `/api/v1/ws/quiz-attempts/{attemptId}` using the `elgo.v1` and `elgo.ticket.*` subprotocols, joining `attempt:<id>` and `quiz:<id>` rooms.
2. **Local-First Draft Queue:** Active exam questions and answers are persisted in browser **IndexedDB** before network dispatch, allowing students to keep working smoothly through brief disconnects.
3. **Monotonic Idempotent Autosave:** Each answer update carries a per-question sequence number (`seq`) sent via WebSocket (`autosave` → `autosave.ack`) or HTTP batch fallback (`PUT /api/v1/quiz-attempts/{id}/responses`). PostgreSQL upserts enforce `WHERE EXCLUDED.seq > seq`, guaranteeing that delayed replays or duplicates never overwrite newer answers.
4. **Authoritative Timer & Auto-Expiry:** The server broadcasts remaining time heartbeats every 10 seconds. A background sweeper (`backend/internal/modules/quiz/sweeper.go`) automatically finalizes expired attempts and pushes `exam.force_submit` over the hub.
5. **Verified Under Load:** The exam engine is continuously benchmarkable via `make loadtest-exam` (`backend/cmd/loadtest-exam`), verified at 1,000–3,000 concurrent students with zero lost answers and zero deadlocks. See [LOADTEST_M4.md](./LOADTEST_M4.md) for methodology and measurements.

---

## 6. Frontend Architecture (`frontend/src/`)

The frontend is a strict TypeScript (`strict: true`, `noUncheckedIndexedAccess: true`) React SPA structured by responsibility:

- `api/` — HTTP client wrapper, TanStack Query client (`queryClient.ts`), and auto-generated OpenAPI types (`generated/schema.d.ts`).
- `core/` — Cross-cutting infrastructure: `auth/` (token & refresh session manager), `i18n/` (`id` / `en` dictionaries, `LocaleScope`), `plugins/` (`ExtensionSlot`), `router/` (`AppRouter`, `ProtectedRoute`, `RequireCapability`), `setup/` (`SetupModeGuard`), `theme/` (`ThemeProvider`), `ui/` (Zustand UI state), and `widgets/`.
- `components/` — Reusable UI primitives (`components/ui/`) and layout shells (`AppShell`, `TopNavBar`, `FormPageLayout`, `BrandLogo`, `SourceAttribution`).
- `features/` — Domain slices (`activities`, `admin`, `courses`, `gradebook`, `iam`, `installer`, `portal`, `quizzes`, `theme`), each owning its queries, components, and lazy-loaded route pages.
- `styles/tokens.css` — Single source of truth for semantic CSS custom properties (`--color-bg`, `--color-surface`, `--color-text`, `--color-primary`, `--color-accent`, `--radius-*`, `--font-*`).

---

## 7. Extensibility & Database Conventions

### Extensibility Foundations
- **Semantic Theming:** All UI components consume semantic CSS custom properties rather than hardcoded colors, allowing administrators to customize palettes, typography, border radius, and institution branding live in Theme Studio across Light and Dark modes.
- **UI Extension Slots:** Key layout and portal regions expose `<ExtensionSlot name="..." context={...} />` anchors so future plugins can inject widgets and sections without forking core pages.
- **Domain Events:** Core modules emit typed post-commit events via `platform/eventbus`, forming the integration boundary for future webhooks, LTI 1.3 integrations, and plugin hooks.

### Database Conventions
- **Primary keys:** `UUID` (v7 for time-ordered B-tree index locality).
- **Timestamps:** `TIMESTAMPTZ` stored in UTC (`created_at`, `updated_at`, optional `deleted_at`).
- **Schema extensibility:** Core entity tables include `metadata JSONB NOT NULL DEFAULT '{}'` for structured extension attributes without invasive core schema forks.
- **Migrations:** Forward/backward SQL migrations in `backend/sql/migrations/` managed by `goose` and embedded in the release binary for first-boot installation.
