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
│  │   • Live Mode:  REST API (151 protected routes), Signed Downloads,     │  │
│  │                 Namespace-Isolated WebSocket Hub (quiz | forum)        │  │
│  └───────────────────────────────────┬────────────────────────────────────┘  │
│                                      ▼                                       │
│  ┌────────────────────────────────────────────────────────────────────────┐  │
│  │  14 Domain Modules (backend/internal/modules/)                         │  │
│  │  iam | cohort | course | activity | assignment | quiz | forum |        │  │
│  │  choice | attendance | gradebook | theme | site | installer | system   │  │
│  └──────────────────┬─────────────────────────────┬───────────────────────┘  │
│                     ▼                             ▼                          │
│         [platform/eventbus]             [platform/db (pgx + sqlc)]           │
│         [platform/realtime]             [platform/storage (Local / S3)]      │
│         [platform/sanitize]             [platform/imagecheck]                │
└─────────────────────┼─────────────────────────────┼──────────────────────────┘
                      ▼                             ▼
           [Redis 7+ (Cache,               [PostgreSQL 16+ (17 migrations)
        Rate Limit, Pub/Sub)]              & Local Disk / S3-Compatible]
```

---

## 1. Two-Phase Boot & Zero-Restart Web Installer

`backend/internal/app` manages the server lifecycle through an `httpserver.SwitchableHandler` so the binary can bootstrap on a blank host without manual config editing:

1. **Setup Mode** (when `elgo.yaml` does not exist and required runtime environment variables are incomplete):
   - Generates a cryptographically random one-time **Setup Token** (or honors `ELGO_SETUP_TOKEN`) and prints it to stdout/logs.
   - Serves only `/api/v1/install/*` (plus the embedded SPA). All other `/api/v1/*` routes return `503 setup_required`, causing the frontend `SetupModeGuard` to route visitors directly to `/install`.
   - Protects token verification with an in-memory failure rate limiter scoped to the trusted client IP.
2. **Installation & Live Hand-Over (`POST /api/v1/install/complete`)**:
   - Validates and probes PostgreSQL, Redis, and the chosen storage driver (Local disk or S3-compatible bucket write/delete probe).
   - Runs all 17 embedded `goose` SQL migrations (`backend/sql/migrations/embed.go`).
   - Seeds the primary System Administrator (`admin`), site locale, institution identity, optional logo, and starting theme preset.
   - Atomically writes `elgo.yaml` (`0600`) with freshly generated JWT and download-signing secrets.
   - Calls `BuildLive` on the root server context and atomically swaps the active handler (`SwitchableHandler.Swap`) into **Live Mode**—with zero process restart. Subsequent requests to `/api/v1/install/*` immediately return `404`.
3. **Live Mode**:
   - Loads `elgo.yaml` (with environment variable overrides), initializes PostgreSQL, Redis, object storage, the RBAC checker, the WebSocket hub, the background exam expiry sweeper, and all **14 domain modules**.
   - Graceful shutdown drains the HTTP server first, then closes live components in reverse dependency order (sweeper → realtime hub → event bus → storage → Redis → PostgreSQL).

---

## 2. Contract-First API, Route Security & Code Generation

All HTTP endpoints and payload schemas are defined in a single source of truth: [`api/openapi.yaml`](../api/openapi.yaml). Running `make gen` regenerates every typed boundary cleanly:

| Source | Tool | Generated Output |
| :--- | :--- | :--- |
| `backend/sql/queries/*.sql` | `sqlc` | `backend/internal/db/` (type-safe Go query bindings; no ORM, no `SELECT *`) |
| `api/openapi.yaml` | `oapi-codegen` | `backend/internal/api/generated/` (Live API router & DTOs) |
| `api/openapi.yaml` | `oapi-codegen` | `backend/internal/api/generated/installapi/` (Setup Mode installer API) |
| `api/openapi.yaml` | `openapi-typescript` | `frontend/src/api/generated/schema.d.ts` (TypeScript API types) |

Generated directories are never edited by hand.

### Default-Deny Route Protection
`backend/internal/api/server.go` registers an explicit `routeAccess` map for public (`AccessPublic`), optional-auth (`AccessOptional`, such as catalog listings, public course media/images, and published portal announcements/agenda), and session-only (`AccessSession`, for forced password changes) endpoints. Every other route requires a valid Bearer access token by default—**151 protected routes** in v1.5.0, continuously verified by `TestRoutesRequireAuthentication` in `backend/internal/api/server_test.go`.

---

## 3. Backend Module Boundaries (`backend/internal/modules/`)

The monolith is organized into **14 domain modules** under `backend/internal/modules/<domain>`. Each module separates HTTP adapters (`handler.go`), domain logic and authorization (`service.go`, `rules.go`), persistence (`repository.go` wrapping `sqlc` queries), and domain events (`events.go`).

| Module | SQL File | Responsibilities |
| :--- | :--- | :--- |
| `iam` | `iam.sql` | Users, extended profiles, safe raster avatars, `email_visibility` privacy projection, Argon2id credentials, `force_password_change` gating, JWT access/refresh rotation with family revocation, roles, role assignments, and two-stage CSV bulk user import. |
| `cohort` | `cohort.sql` | System- and category-scoped user cohorts (`cohort:view`, `cohort:manage`), bulk member management, cohort candidate search, and course Cohort Sync bindings reconciled via post-commit events. |
| `course` | `course.sql` | Nested categories, courses with extended authoring settings (format, appearance, upload cap, completion flags, group mode), `course_tags`, safe raster cover images (`/api/v1/course-images/{filename}`), sections, manual/self/cohort-sync enrolments, and course-scoped enrolment candidate search. |
| `activity` | `activity.sql` | Canonical **Activity Registry** (11 active modules), per-user `user_starred_activity_modules`, section ordering, signed file resources, rich HTML/Markdown pages, inline `text_media` blocks, `folder` multi-file storage with streaming ZIP download, `book` two-level chapters/sub-chapters, and safe inline course media (`/api/v1/course-media/{filename}`). |
| `assignment` | `assignment.sql` | Assignment configuration, student file/text submissions bounded by course `max_upload_bytes`, late tracking, teacher grading, and feedback. |
| `quiz` | `quiz.sql` | Question bank (`mcq`, `multi_select`, `true_false`, `short_answer`, `essay`), timed exam attempts, idempotent autosave, exam WebSocket adapter (`/api/v1/ws/quiz-attempts/{attemptId}`), expiry sweeper, objective auto-grading, and manual essay grading. |
| `forum` | `forum.sql` | General discussion and course announcement forums (`activity_forums`, `forum_threads`, `forum_posts`), threaded sanitized HTML replies, moderation (`pin`/`lock`/delete), ticketed live forum WebSocket adapter (`/api/v1/ws/forums/{id}`), and post-commit realtime event fanout. |
| `choice` | `choice.sql` | Single- and multi-option polls (`activity_choices`, `choice_options`, `choice_responses`), open/close windows, `show_results` and `show_names` visibility policies, concurrency-safe per-option `max_answers` quotas enforced under row locks (`FOR UPDATE`), and formula-safe CSV export. |
| `attendance` | `attendance.sql` | Attendance sessions and records (`attendance_sessions`, `attendance_records`), bulk teacher roll-call (`present`, `late`, `excused`, `absent`), constant-time PIN-protected student self-marking within session windows, per-student attendance summaries, and formula-safe CSV export. |
| `gradebook` | `gradebook.sql` | Weighted grade categories, grade items synced from assignments/quizzes, student grade breakdowns, teacher grade matrix, and formula-safe CSV export. |
| `theme` | `theme.sql` | Institution name/tagline, safe raster logo upload, curated palettes, typography and border-radius presets, and public theme payload. |
| `site` | `site.sql` | Site-wide administrative settings (active portal locale `id` / `en`) and dynamic public home-page portal content (`portal_announcements`, `portal_agenda_items`). |
| `installer` | `installer.sql` | Setup Mode token verification, PostgreSQL/Redis/Storage live probes, installation orchestration, and atomic `elgo.yaml` writer. |
| `system` | `health.sql` | Public `/api/v1/health` and authenticated admin system health diagnostics (database, Redis, storage, runtime metrics). |

### Isolation Rules, Cross-Module Interfaces & Guardrails
- **No cross-module table access:** Every module owns its tables and explicit queries in `backend/sql/queries/<module>.sql`. Modules never run SQL `JOIN`s against or mutate another module's tables directly—for example, `cohort.sql`, `forum.sql`, `choice.sql`, and `attendance.sql` never query `users`, `categories`, or `enrollments`.
- **Explicit integration seams:** Cross-module reads and commands cross narrow Go interfaces wired at composition time in `backend/internal/api/` and `backend/internal/app/`:
  - **Course Upload Limit Enforcement:** `course` exposes `CourseMaxUploadBytes` through `api.CourseSections`, consumed by both `activity` (file resources, folder uploads, inline course media) and `assignment` (student file submissions), clamped to the site upload ceiling.
  - **User Identity & Roster Projections:** `forum`, `choice`, `attendance`, `gradebook`, and `cohort` resolve user profiles through `iam` directory interfaces (preserving each user's `email_visibility` policy) and read active course rosters/enrolments through `course` interfaces.
  - **Section Deletion Guardrail (`DeleteSection`):** Before deleting a section, `course` invokes `api.SectionRecords.HasStudentRecords` inside its own PostgreSQL transaction. Each owning module inspects only its own tables (`activity` lists all section activity IDs including soft-deleted ones, while `assignment`, `quiz`, `forum`, `choice`, and `attendance` check for submissions, quiz attempts, discussions, choice responses, or live-session attendance records), preventing accidental loss of student work (`409 section_has_student_records`).
- **Post-commit `eventbus` orchestration:** Side effects across modules are published to `platform/eventbus` only **after** the owning database transaction commits:
  - **Cohort Sync Enrolment:** Mutations in `cohort` publish post-commit events (`cohort.members_added`, `cohort.members_removed`, `cohort.sync_created`, `cohort.sync_deleted`, `cohort.deleted`) handled by `backend/internal/modules/cohort/subscriber.go` through `course`'s `SyncEnrolUsers` / `SyncUnenrolUsers` interface without altering manual or self-enrolments.
  - **Forum Realtime Fanout:** Committed `forum.*` events (`forum.thread_created`, `forum.thread_updated`, `forum.thread_deleted`, `forum.post_created`, `forum.post_updated`, `forum.post_deleted`) are subscribed by `forum.Subscribe(bus, hub)` and published as ID-only notifications to `forum:<id>` rooms over Redis Pub/Sub so connected clients refetch fresh authorized payloads via REST.

---

## 4. Activity Registry, Rich Course Authoring & Inline Media

### Activity Registry & Chooser
- **Single Backend Source of Truth:** `backend/internal/modules/activity/registry.go` defines the immutable `DefaultRegistry()` containing all **11 active modules**:
  - **Activities (5):** `assignment`, `quiz`, `forum`, `choice`, `attendance`
  - **Resources (6):** `file`, `page`, `url`, `text_media`, `folder`, `book`
- **Strict Kind Enforcement:** Creating an activity whose kind is unregistered or marked unavailable is rejected at both the service and repository (`CreateInTx`) layers.
- **Personal Stars & Chooser UI:** Authenticated users star/unstar favorite modules in `user_starred_activity_modules` (`GET /api/v1/activity-modules`, `PUT/DELETE /api/v1/activity-modules/{type}/star`). On the frontend, `<ActivityChooserModal/>` opens from course sections only while **Edit Mode** is active, supports `All` / `Activities` / `Resources` / `Starred` tabs, instant search, and bilingual (`id`/`en`) `ⓘ` descriptions and usage tips, and routes each chosen module to its dedicated full-page creation flow.

### Rich Resource Modules & Inline Course Media
- **Text and Media Area (`text_media`):** Renders sanitized rich HTML inline directly inside a course section without requiring a separate detail page.
- **Folder (`folder`):** Accepts batched multi-file uploads constrained by the course's `max_upload_bytes` and per-folder caps, issues short-lived signed download URLs per file, and streams full-folder archives via `GET /api/v1/activities/{id}/folder/download-zip` (`backend/internal/modules/activity/folder.go` streaming `archive/zip` over `io.Pipe` with strict zip-slip filename sanitization).
- **Book (`book`):** Organizes multi-page course readings into ordered chapters and one-level sub-chapters with per-chapter visibility controls, table of contents, and previous/next navigation authored via `<RichTextEditor/>`.
- **Safe Inline Course Media (`/api/v1/course-media/{filename}`):** Teachers upload raster images (PNG, JPEG, WebP) from `<RichTextEditor/>` via `POST /api/v1/courses/{courseId}/media`. Uploads pass `platform/imagecheck` (magic-byte sniffing, decoded header dimension/size checks, explicit SVG/GIF refusal) and receive opaque UUID filenames served under `/api/v1/course-media/{filename}`. `platform/sanitize` enforces a strict regex allowlist permitting `<img>` tags only when `src` matches `^/api/v1/course-media/<uuid>\.(png|jpg|webp)$` (plus optional `alt`), stripping external image URLs, `data:` URIs, SVGs, event handlers, and inline styles.

### Course Authoring Expansion (`course`)
- Dedicated full-page authoring workflows at `/courses/new` and `/courses/:courseId/settings` (`CourseFields.tsx`, guarded by `useBlocker`) present **General** and **Description** (WYSIWYG summary + drag-and-drop safe raster cover image upload via `/api/v1/course-images/{filename}` with `CourseCover` fallback) above **6 collapsible sections** (collapsed by default):
  1. **Course format:** `topics`, `weekly`, `single_activity`, hidden section display, and course layout.
  2. **Appearance:** forced course language (`id` / `en`), announcement count, student grade visibility (`show_grades`), and activity date display.
  3. **Files and uploads:** course-wide `max_upload_bytes` limit enforced across modules.
  4. **Completion tracking:** enablement and condition display flags (reserved for upcoming activity completion rules).
  5. **Groups:** group mode (`none`, `separate`, `visible`) and force group mode flags.
  6. **Tags:** normalized course tags persisted in `course_tags` with autocomplete.

---

## 5. Core Platform Packages (`backend/internal/platform/`)

| Package | Role |
| :--- | :--- |
| `config/` | Loads `elgo.yaml` and environment variables, distinguishes Setup vs Live mode, parses `TRUSTED_PROXIES` CIDRs, and validates local/S3 storage settings. |
| `db/` | Configures `pgxpool` and provides transaction helpers (`WithTx`) over PostgreSQL 16+. |
| `redis/` | Configures the `go-redis` client used by RBAC caching, rate limiting, and realtime Pub/Sub. |
| `httpserver/` | Shared `chi/v5` middleware stack: structured `log/slog` access logs, CORS, JSON error/404 responses, `SwitchableHandler`, and anti-spoofing `ClientIP` extraction (defaults to `r.RemoteAddr` unless the peer matches `TRUSTED_PROXIES`, then walks `X-Forwarded-For` right-to-left). |
| `ratelimit/` | Fail-open Redis fixed-window limiters protecting login, password change, self-enrolment, course/cohort candidate directory search, forum writes (`ForumWrite` on thread/post creation), and PIN-protected attendance self-marking (`AttendanceSelfMark` scoped per `userID:sessionID`). |
| `rbac/` | Context-scoped capability engine (`System -> Category -> Course -> Activity`) with Redis caching and safe PostgreSQL fallback under heavy load. |
| `realtime/` | `coder/websocket` hub with ticketed upgrades, room subscriptions, Redis Pub/Sub cross-instance fanout, authoritative timer broadcasts, non-blocking slow-consumer dropping with immediate `CloseNow()` teardown, and **per-namespace per-user connection quotas** (`quiz` vs `forum`). |
| `eventbus/` | In-process typed event dispatcher decoupling cross-module side effects after transaction commit. |
| `storage/` | Unified `Store` abstraction with two drop-in drivers: **Local disk** (HMAC-signed time-limited download URLs) and **S3-compatible** (AWS SDK v2 supporting AWS S3, Cloudflare R2, MinIO, and DigitalOcean Spaces with SigV4 presigned URLs and a write/delete `Probe` for the installer). |
| `sanitize/` | `bluemonday`-based strict HTML allowlist sanitizer (`sanitize.HTML`) matching the rich-text editor schema (headings `h2`–`h4`, formatting, lists, blockquotes, code, tables, parsed `http`/`https`/`mailto` links with `rel="nofollow noreferrer"` / `target="_blank"`, and strictly validated `/api/v1/course-media/<uuid>.(png|jpg|webp)` images). Strips `<script>`, `<svg>`, `<math>`, inline styles, and event handlers prior to persistence. |
| `imagecheck/` | Shared safe raster image validator accepting only magic-byte-sniffed **PNG, JPEG, and WebP** uploads whose decoded headers pass size and pixel-dimension limits (refusing SVG, GIF, truncated containers, and spoofed `Content-Type` headers) and generating opaque UUID filenames for `theme` logos, `iam` avatars, `course` cover images, and `activity` inline course media. |
| `apperr/` & `authctx/` | Canonical domain error types mapped to consistent RFC 7807 JSON problem responses, plus request-scoped authenticated principal helpers. |

### Embedded Web UI (`backend/internal/webui/`)
- Default `go build` compiles with `embed_disabled.go` (API-only mode for fast local iteration with Vite HMR).
- Production builds (`-tags embed_ui`, via `make build-release`) embed `backend/internal/webui/dist/` via `go:embed`, serving immutable hashed assets with long-term caching and SPA fallback routing for client-side paths while preserving JSON `404` responses under `/api/`.

---

## 6. Realtime Architecture: Exam Engine & Live Forum

### Namespace-Isolated WebSocket Quotas
Both live exams (`/api/v1/ws/quiz-attempts/{attemptId}`, `Namespace: "quiz"`) and live forums (`/api/v1/ws/forums/{id}`, `Namespace: "forum"`) share a single Redis-backed `realtime.Hub`, while `Hub` keys per-user connection limits (`MaxConnectionsPerUser`) by `(userID, namespace)`. Opening multiple discussion tabs can never exhaust or block a student's exam WebSocket connection quota.

### Offline-Resilient Realtime Exam Engine
High-concurrency exams are engineered to survive brief network drops and submission spikes without losing student answers:

1. **Ticketed WebSocket Auth:** Clients exchange their authenticated session for a short-lived single-use ticket and connect to `/api/v1/ws/quiz-attempts/{attemptId}` using the `elgo.v1` and `elgo.ticket.*` subprotocols, joining `attempt:<id>` and `quiz:<id>` rooms.
2. **Local-First Draft Queue:** Active exam questions and answers are persisted in browser **IndexedDB** before network dispatch, allowing students to keep working smoothly through brief disconnects.
3. **Monotonic Idempotent Autosave:** Each answer update carries a per-question sequence number (`seq`) sent via WebSocket (`autosave` → `autosave.ack`) or HTTP batch fallback (`PUT /api/v1/quiz-attempts/{id}/responses`). PostgreSQL upserts enforce `WHERE EXCLUDED.seq > seq`, guaranteeing that delayed replays or duplicates never overwrite newer answers.
4. **Authoritative Timer & Auto-Expiry:** The server broadcasts remaining time heartbeats every 10 seconds. A background sweeper (`backend/internal/modules/quiz/sweeper.go`) automatically finalizes expired attempts and pushes `exam.force_submit` over the hub.
5. **Verified Under Load:** The exam engine is continuously benchmarkable via `make loadtest-exam` (`backend/cmd/loadtest-exam`), verified at 1,000–3,000 concurrent students with zero lost answers and zero deadlocks. See [LOADTEST_M4.md](./LOADTEST_M4.md) for methodology and measurements.

### Live Forum Discussions
Forum views request a single-use ticket from `POST /api/v1/forums/{id}/ws-ticket` and connect to `/api/v1/ws/forums/{id}` with bounded exponential backoff reconnection and offline polling fallback. Post-commit forum domain events broadcast lightweight ID-only notifications (`forum_id`, `thread_id`, optional `post_id`) so clients invalidate TanStack Query caches and retrieve fresh permission-filtered data over HTTPS.

---

## 7. Frontend Architecture (`frontend/src/`) & Cross-Cutting Security Controls

The frontend is a strict TypeScript (`strict: true`, `noUncheckedIndexedAccess: true`) React SPA structured by responsibility:

- `api/` — HTTP client wrapper (`apiRequest`, `apiDownload`), TanStack Query client (`queryClient.ts`), and auto-generated OpenAPI types (`generated/schema.d.ts`).
- `core/` — Cross-cutting infrastructure: `auth/` (in-memory token & HttpOnly refresh session manager), `editmode/` (Global Edit Mode store & contextual authoring hooks), `i18n/` (`id` / `en` dictionaries, `LocaleScope`), `plugins/` (`ExtensionSlot`), `router/` (`AppRouter`, `ProtectedRoute`, `RequireCapability`, password-change enforcement guard), `setup/` (`SetupModeGuard`), `theme/` (`ThemeProvider`), `ui/` (Zustand UI state), and `widgets/`.
- `components/` — Reusable UI primitives (`components/ui/`, including `SafeContent`), lazy-loaded rich-text editor (`components/editor/`), and layout shells (`AppShell`, `TopNavBar`, `FormPageLayout`, `BrandLogo`, `SourceAttribution`).
- `features/` — Domain slices (`activities` including `chooser/`, `forum/`, `choice/`, `attendance/`, `admin`, `cohorts`, `courses`, `gradebook`, `iam`, `installer`, `portal`, `quizzes`, `theme`), each owning its queries, components, and lazy-loaded route pages.
- `styles/tokens.css` — Single source of truth for Light and Dark semantic CSS custom properties (`--color-bg`, `--color-surface`, `--color-text`, `--color-primary`, `--color-accent`, `--color-activity-*`, `--radius-*`, `--font-*`).

### Cross-Cutting Authoring, Privacy & Security Controls
- **Code Splitting & Bundle Hygiene:** Heavy authoring views (`RichTextEditorImpl`), site administration pages (`/admin/portal`, `/admin/theme`, `/admin/users/*`, `/admin/cohorts/*`), and every activity viewer (`FolderView`, `BookView`, `ForumView`, `ForumThreadPage`, `ChoiceView`, `AttendanceView`, `AttendanceSessionFormPage`, `AttendanceTakePage`, `QuizView`, `ExamRunnerPage`) load in dedicated lazy chunks, keeping the main `index-*.js` entry bundle well below 500 kB.
- **Defense-in-Depth HTML Sanitization:** Authored HTML is sanitized on write via `platform/sanitize` (`bluemonday`) and sanitized again on render via `SafeContent` (`DOMPurify`), restricting embedded images strictly to validated `/api/v1/course-media/*` raster assets.
- **Global Edit Mode:** `frontend/src/core/editmode/` manages a site-wide authoring toggle in `TopNavBar` that defaults to **OFF**, persists across reloads in browser storage, resets to **OFF** on logout, and activates only on routes where the authenticated user holds authoring permissions (`resolveCanEditHere`), unlocking course section editing, `<ActivityChooserModal/>`, and direct `system_admin` announcement/agenda management controls on `/`.
- **Dynamic Portal (`/` & `/admin/portal`):** `LandingPage.tsx` loads live announcements (`GET /api/v1/portal/announcements`) and academic agenda entries (`GET /api/v1/portal/agenda`) from PostgreSQL via the `site` module. Anonymous visitors receive published items only; `system_admin` manages drafts and entries on dedicated full-page forms (`/admin/portal/*`) guarded by `useBlocker`.
- **`force_password_change` Enforcement:** Accounts created with generated passwords or flagged by an administrator must change their password before accessing the application. Backend authentication middleware enforces this at the API layer (`iam.AccessSession`), allowing only `GET /api/v1/auth/me`, `POST /api/v1/account/password`, and logout/refresh while rejecting every other protected endpoint with `403 password_change_required`; the SPA mirrors this gate by redirecting flagged sessions to `/account/password`.
- **`email_visibility` Privacy Filtering:** User accounts specify email visibility (`hidden`, `course_participants`, `everyone`). Backend directory and candidate projections omit private email addresses before serialization unless the caller is the account owner, holds `user:read`, or shares an eligible course context.
- **OWASP CSV Formula-Injection Protection:** All server-generated CSV exports (`gradebook`, `choice`, `attendance`) and bulk user import reports/templates emit a UTF-8 BOM and neutralize cells beginning with `=`, `+`, `-`, `@`, tab, or carriage return with a leading apostrophe.
- **Two-Stage CSV Bulk User Import (`/admin/users/import`):** Administrators with `user:manage` preview CSV uploads (`POST /api/v1/users/import/preview`) with zero database writes before executing batched account creation (`POST /api/v1/users/import`), with role-escalation guards, optional `cohort` resolution by `id_number`, and one-time `crypto/rand` password generation.
- **Course-Scoped Candidate Search (`GET /api/v1/courses/{courseId}/enrolments/candidates`):** Allows course staff with `course:enroll_manage` to search and enrol users without global `user:read`, enforcing minimum query length, pagination, `email_visibility`, and rate limiting via `platform/ratelimit`.

---

## 8. Extensibility & Database Conventions

### Extensibility Foundations
- **Semantic Theming:** All UI components consume semantic CSS custom properties from `frontend/src/styles/tokens.css` rather than hardcoded colors, allowing administrators to customize palettes, typography, border radius, and institution branding live in Theme Studio across Light and Dark modes.
- **UI Extension Slots:** Major layout, portal, course form, and activity workspace anchors expose `<ExtensionSlot name="..." context={...} />` hooks so future plugins can inject widgets and sections without forking core pages.
- **Domain Events:** Core modules emit typed post-commit events via `platform/eventbus`, forming the integration boundary for future webhooks, LTI 1.3 integrations, and plugin hooks.

### Database Conventions
- **Primary keys:** `UUID` (v7 for time-ordered B-tree index locality).
- **Timestamps:** `TIMESTAMPTZ` stored in UTC (`created_at`, `updated_at`, optional `deleted_at`).
- **Schema extensibility:** Core entity tables include `metadata JSONB NOT NULL DEFAULT '{}'` for structured extension attributes without invasive core schema forks.
- **Migrations:** **17 forward/backward SQL migrations** (`00001_init_iam.sql` through `00017_activity_choice_attendance.sql`) in `backend/sql/migrations/` managed by `goose` and embedded in the release binary for first-boot installation. See [DEPLOYMENT.md](./DEPLOYMENT.md) for production deployment and upgrade procedures.
