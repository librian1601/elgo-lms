# ARCHITECTURE.md — elgo-lms

## 1. Architectural Style: Modular Monolith
`elgo-lms` is built as a single deployable Go binary paired with a React + Vite SPA frontend (`npm`, TypeScript 5.8, Oxlint).
We deliberately avoid microservices in Year 1 to eliminate distributed transaction overhead while preserving strict internal boundaries so high-load domains (e.g., Realtime Quiz Engine) can be extracted later if needed.

```text
[React SPA + IndexedDB (Offline-First Exam)]
       │                         │
  REST (OpenAPI)           WebSocket / SSE
       ▼                         ▼
┌─────────────────────────────────────────────┐
│             Go Backend (elgo-lms)           │
│  ┌───────────────────────────────────────┐  │
│  │  Modules: iam | course | quiz | grade │  │
│  └───────────┬───────────────────┬───────┘  │
│              ▼                   ▼          │
│     [Internal Event Bus]    [sqlc / pgx]    │
└──────────────┬───────────────────┬──────────┘
               ▼                   ▼
     [Redis PubSub/Queue]    [PostgreSQL 16+]
```

## 2. Backend Module Layout
Every domain lives under `backend/internal/modules/<domain>` with a uniform structure:
- `handler.go` — HTTP / WebSocket transport adapters (maps OpenAPI structs to service calls).
- `service.go` — Pure business logic, permission checks, and Event Bus publishing.
- `repository.go` — Thin wrapper over `sqlc`-generated queries (owns only its domain tables).
- `events.go` — Event names & typed payloads published by this domain.

### Module Boundary Rules
- **Allowed:** `course` calling `iam.Service` via a Go interface to verify user roles/capabilities.
- **Forbidden:** `course` writing SQL `JOIN`s directly against `quiz_*` internal state tables, or mutating another module's tables.
- **Database Ownership:** Table names are prefixed by domain where ambiguous (e.g., `quiz_attempts`, `quiz_answers`, `grade_items`).

## 3. Core Platform Primitives (`backend/internal/platform/`)
- `config/` — Environment configuration loader (DBngin PostgreSQL & Redis in local dev).
- `db/` — `pgxpool` setup and transaction helper (`WithTx`).
- `redis/` — Redis client for cache, rate limiting, and Pub/Sub.
- `eventbus/` — Synchronous & asynchronous internal event dispatcher (foundation for Webhooks & Plugins).
- `realtime/` — WebSocket hub (`coder/websocket` or `gorilla/websocket`) with Redis Pub/Sub backing for live exam autosave, timer sync, and proctoring events.
- `rbac/` — Context-scoped capability engine (inspired by Moodle contexts: `System -> Category -> Course -> Activity`).
- `storage/` — Object storage abstraction (local filesystem in dev, S3/MinIO/R2 in production).

## 4. Realtime & Anti-Down Exam Design
1. Exam questions and active answers are cached locally in the browser using **IndexedDB**.
2. Answers autosave via **debounced HTTP/WebSocket sync** with idempotency keys (`attempt_id + question_id + seq`).
3. Server holds the authoritative exam timer; periodic heartbeat syncs remaining time.
4. High-concurrency submissions are buffered via Redis/Queue if DB write pressure spikes, guaranteeing zero lost student answers.

## 5. Third-Party Extensibility Roadmap (Built Into the Core)
To support 3rd-party Themes and Plugins without breaking core upgrades:

### Themes (Frontend)
- **Level 1 (MVP+):** Semantic CSS Custom Properties (`--color-bg`, `--color-surface`, `--color-primary`, `--radius-md`, etc.) loaded dynamically via `theme.json` / `theme.css`.
- **Level 2 (Phase 3):** Layout shell overrides (`LoginShell`, `AppNavbar`, `AppSidebar`) registered via dynamic ESM modules.

### Plugins (Backend & Frontend)
- **Backend Hooks (Phase 3):** `eventbus` events exposed to:
  1. Outbound **Webhooks + REST API** & **LTI 1.3** (for heavy tools like Turnitin, Zoom, H5P).
  2. Embedded sandboxed runtime (**`wazero` Wasm** or **`goja` JS**) for lightweight admin-uploaded hooks.
- **Frontend UI Slots (Phase 2/3):** Strategic `<ExtensionSlot name="..." context={...} />` anchors rendered across Core UI (sidebar, course tabs, dashboard widgets, activity renderers) loaded dynamically via browser-native ESM `import()`.

## 6. Database Conventions
- Primary keys: `UUID` (v7 preferred for index locality).
- Timestamps: `TIMESTAMPTZ` stored in UTC (`created_at`, `updated_at`, optional `deleted_at`).
- Extensibility: Core entity tables include `metadata JSONB NOT NULL DEFAULT '{}'`.