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
│  │  11 Domain Modules (backend/internal/modules/)                         │  │
│  │  iam | cohort | course | activity | assignment | quiz | gradebook |    │  │
│  │  theme | site | installer | system                                     │  │
│  └──────────────────┬─────────────────────────────┬───────────────────────┘  │
│                     ▼                             ▼                          │
│         [platform/eventbus]             [platform/db (pgx + sqlc)]           │
│         [platform/realtime]             [platform/storage (Local / S3)]      │
│         [platform/sanitize]             [platform/imagecheck]                │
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
   - Loads `elgo.yaml` (with environment variable overrides), initializes PostgreSQL, Redis, object storage, the RBAC checker, the WebSocket hub, the background exam expiry sweeper, and all 11 domain modules.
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

The monolith is organized into **11 domain modules** under `backend/internal/modules/<domain>`. Each module typically separates HTTP adapters (`handler.go`), domain logic and authorization (`service.go`, `rules.go`), persistence (`repository.go` wrapping `sqlc` queries), and domain events (`events.go`).

| Module | Responsibilities |
| :--- | :--- |
| `iam` | Users, extended user profiles, safe raster avatars, `email_visibility` privacy projection, Argon2id credentials, `force_password_change` session gating, JWT access/refresh token rotation with family revocation, roles, role assignments, and two-stage CSV bulk user import. |
| `cohort` | System- and category-scoped user cohorts (`cohort:view`, `cohort:manage`), bulk member management, cohort candidate search, and course Cohort Sync bindings reconciled via post-commit events. |
| `course` | Nested course categories, courses, sections, manual and self-enrolment (with optional enrolment keys and seat limits), enrolment method tracking (`manual`, `self_enrol_key`, `cohort_sync`), Cohort Sync reconciliation endpoints/commands, and course-scoped enrolment candidate search. |
| `activity` | Course activities (rich HTML/Markdown pages, signed file resources, and links to assignments/quizzes) and section ordering. |
| `assignment` | Assignment configuration, student file/text submissions, late tracking, teacher grading, and feedback. |
| `quiz` | Question bank (`mcq`, `multi_select`, `true_false`, `short_answer`, `essay`), timed exam attempts, idempotent autosave, WebSocket adapter, expiry sweeper, objective auto-grading, and manual essay grading. |
| `gradebook` | Weighted grade categories, grade items synced from assignments/quizzes, student grade breakdowns, teacher grade matrix, and CSV export. |
| `theme` | Institution name/tagline, safe raster logo upload, curated palettes, typography and border-radius presets, and public theme payload. |
| `site` | Site-wide administrative settings (such as active portal language `id` / `en`). |
| `installer` | Setup Mode token verification, PostgreSQL/Redis/Storage live probes, installation orchestration, and atomic `elgo.yaml` writer. |
| `system` | Public `/api/v1/health` and authenticated admin system health diagnostics (database, Redis, storage, runtime metrics). |

### Isolation Rules & Cohort Sync Flow
- **No cross-module table access:** Every module owns its database tables and SQL queries in `backend/sql/queries/<module>.sql`. Modules never run SQL `JOIN`s against or mutate another module's tables directly. For example, `backend/sql/queries/cohort.sql` touches only `cohorts`, `cohort_members`, and `course_cohort_syncs`—never `users`, `categories`, or `enrollments`.
- **Explicit integration seams:** Cross-module reads and commands cross narrow Go interfaces wired at composition time in `backend/internal/api/` and `backend/internal/app/` (e.g., `cohort` consumes `iam` directory search and `course` category/enrolment interfaces; `iam` CSV bulk import resolves `cohort` `id_number` values and adds imported members through `iam.CohortResolver`).
- **Post-commit `eventbus` orchestration:** Side effects across modules are published to `platform/eventbus` only **after** the owning database transaction commits:
  - **Cohort Sync Enrolment:** Mutations in `cohort` publish typed post-commit events (`cohort.members_added`, `cohort.members_removed`, `cohort.sync_created`, `cohort.sync_deleted`, `cohort.deleted`). The cohort event subscriber (`backend/internal/modules/cohort/subscriber.go`) reconciles course enrolments exclusively through the `course` module's Go interface (`SyncEnrolUsers` / `SyncUnenrolUsers`):
    - Enrolments created by Cohort Sync carry `enrol_method = 'cohort_sync'` and reference their originating `cohort_sync_id`.
    - Removing a member, unlinking a sync, or soft-deleting a cohort only unenrols `cohort_sync` records tied to that sync—if the user is still covered by another active sync for the same course, ownership is reassigned to that remaining sync instead of dropping access, and manual or self-enrolments are never modified or removed.

---

## 4. Core Platform Packages (`backend/internal/platform/`)

| Package | Role |
| :--- | :--- |
| `config/` | Loads `elgo.yaml` and environment variables, distinguishes Setup vs Live mode, parses `TRUSTED_PROXIES` CIDRs, and validates local/S3 storage settings. |
| `db/` | Configures `pgxpool` and provides transaction helpers (`WithTx`) over PostgreSQL 16+. |
| `redis/` | Configures the `go-redis` client used by RBAC caching, rate limiting, and realtime Pub/Sub. |
| `httpserver/` | Shared `chi/v5` middleware stack: structured `log/slog` access logs, CORS, JSON error/404 responses, `SwitchableHandler`, and anti-spoofing `ClientIP` extraction (defaults to `r.RemoteAddr` unless the peer matches `TRUSTED_PROXIES`, then walks `X-Forwarded-For` right-to-left). |
| `ratelimit/` | Redis-backed rate limiters protecting login, password change, self-enrolment, and course/cohort candidate directory search endpoints against credential guessing and directory scraping. |
| `rbac/` | Context-scoped capability engine (`System -> Category -> Course -> Activity`) with Redis caching and safe PostgreSQL fallback under heavy load. |
| `realtime/` | `coder/websocket` connection hub with room subscriptions, Redis Pub/Sub fanout across instances, authoritative timer broadcasts, and non-blocking slow-consumer dropping with immediate `CloseNow()` teardown. |
| `eventbus/` | In-process typed event dispatcher decoupling cross-module side effects after transaction commit. |
| `storage/` | Unified `Store` abstraction with two drop-in drivers: **Local disk** (HMAC-signed time-limited download URLs) and **S3-compatible** (AWS SDK v2 supporting AWS S3, Cloudflare R2, MinIO, and DigitalOcean Spaces with SigV4 presigned URLs and a write/delete `Probe` for the installer). |
| `sanitize/` | `bluemonday`-based strict HTML allowlist sanitizer (`sanitize.HTML`) matching the rich-text editor schema (headings `h2`–`h4`, formatting, lists, blockquotes, code, tables, and parsed absolute `http`/`https`/`mailto` links with enforced `rel="nofollow noreferrer"` / `target="_blank"`). Strips `<script>`, `<svg>`, `<math>`, inline styles, and event handlers prior to persistence. |
| `imagecheck/` | Shared safe raster image validator accepting only magic-byte-sniffed **PNG, JPEG, and WebP** uploads whose decoded image headers pass size and pixel-dimension limits (refusing SVG, GIF, truncated containers, and spoofed `Content-Type` headers) and generating opaque UUIDv4 object names for `theme` logos and `iam` user avatars. |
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

## 6. Frontend Architecture (`frontend/src/`) & Cross-Cutting Security Controls

The frontend is a strict TypeScript (`strict: true`, `noUncheckedIndexedAccess: true`) React SPA structured by responsibility:

- `api/` — HTTP client wrapper, TanStack Query client (`queryClient.ts`), and auto-generated OpenAPI types (`generated/schema.d.ts`).
- `core/` — Cross-cutting infrastructure: `auth/` (token & refresh session manager), `editmode/` (Global Edit Mode store & contextual authoring hooks), `i18n/` (`id` / `en` dictionaries, `LocaleScope`), `plugins/` (`ExtensionSlot`), `router/` (`AppRouter`, `ProtectedRoute`, `RequireCapability`, password-change enforcement guard), `setup/` (`SetupModeGuard`), `theme/` (`ThemeProvider`), `ui/` (Zustand UI state), and `widgets/`.
- `components/` — Reusable UI primitives (`components/ui/`, including `SafeContent`), lazy-loaded rich-text editor (`components/editor/`), and layout shells (`AppShell`, `TopNavBar`, `FormPageLayout`, `BrandLogo`, `SourceAttribution`).
- `features/` — Domain slices (`activities`, `admin`, `cohorts`, `courses`, `gradebook`, `iam`, `installer`, `portal`, `quizzes`, `theme`), each owning its queries, components, and lazy-loaded route pages.
- `styles/tokens.css` — Single source of truth for semantic CSS custom properties (`--color-bg`, `--color-surface`, `--color-text`, `--color-primary`, `--color-accent`, `--radius-*`, `--font-*`).

### Cross-Cutting Authoring, Privacy & Security Controls
- **Lazy `<RichTextEditor/>` (Tiptap) & Defense-in-Depth Sanitization:** The rich-text editor (`frontend/src/components/editor/RichTextEditor.tsx`) dynamically imports its Tiptap implementation (`RichTextEditorImpl.tsx`) into an isolated lazy chunk so the main entry bundle stays well under 500 kB. Authored HTML is sanitized on write via `platform/sanitize` (`bluemonday`) and sanitized again on render via `SafeContent` (`DOMPurify`).
- **Global Edit Mode:** `frontend/src/core/editmode/` manages a site-wide authoring toggle in `TopNavBar` that defaults to **OFF**, persists across reloads in browser storage, resets to **OFF** on logout, and activates only on routes where the authenticated user has authoring permissions (`resolveCanEditHere`), keeping reading views uncluttered until editing is intentionally enabled.
- **`force_password_change` Enforcement:** Accounts created with generated passwords or flagged by an administrator must change their password before accessing the application. Backend authentication middleware enforces this at the API layer (`iam.AccessSession`), allowing only `GET /api/v1/auth/me`, `POST /api/v1/account/password`, and logout/refresh while rejecting every other protected endpoint with `403 password_change_required`; the SPA mirrors this gate by redirecting flagged sessions to `/account/password`.
- **`email_visibility` Privacy Filtering:** User accounts specify email visibility (`hidden`, `course_participants`, `everyone`). Backend directory and candidate projections omit private email addresses before serialization unless the caller is the account owner, holds `user:read`, or shares an eligible course context, ensuring hidden addresses are never leaked in API payloads.
- **Two-Stage CSV Bulk User Import (`/admin/users/import`):** Administrators with `user:manage` preview CSV uploads (`POST /api/v1/users/import/preview`) with zero database writes before executing batched account creation (`POST /api/v1/users/import`). The pipeline enforces upload-size and row caps, UTF-8 BOM handling, per-row role-escalation guards (`role:assign` required for role assignment; `system_admin` assignable only by an existing `system_admin`), optional `cohort` matching by `id_number` (triggering post-commit Cohort Sync), one-time `crypto/rand` password generation with `force_password_change = true`, and OWASP CSV formula-injection escaping on generated reports and templates.
- **Course-Scoped Candidate Search (`GET /api/v1/courses/{courseId}/enrolments/candidates`):** Allows course staff with `course:enroll_manage` in that course to search and enrol users via autocomplete without holding global `user:read`. Queries require a minimum length, are capped and paginated, exclude suspended and already-enrolled accounts, enforce `email_visibility`, and are rate-limited per caller and course via `platform/ratelimit`.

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
