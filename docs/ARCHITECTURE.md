# System Architecture — elgo-lms

`elgo-lms` is a realtime-first, high-concurrency open-source Learning Management System built as a **Modular Monolith** in **Go** (`chi/v5`, `pgx/v5`, `sqlc`, `goose`, `coder/websocket`, `log/slog`) paired with a **React + Vite + TypeScript** SPA (`TanStack Query`, `Zustand`, `Tailwind CSS`).

In production, `make build-release` (and the multi-stage non-root [`Dockerfile`](../Dockerfile)) compiles the backend and embeds the built SPA (`-tags embed_ui`) into a **single self-contained binary** requiring only **PostgreSQL 16+**, **Redis 7+**, and (for multi-node clusters) **S3-compatible object storage**.

```text
                Browser (React SPA + IndexedDB Offline Exam Drafts)
                         │                                 │
              HTTPS / REST (/api/v1/*)         WebSocket (/api/v1/ws/*)
                         ▼                                 ▼
               [Reverse Proxy / Load Balancer / Kubernetes Ingress]
                   (Probes: GET /healthz & GET /readyz draining)
                                       │
                                       ▼
┌──────────────────────────────────────────────────────────────────────────────┐
│                       elgo-lms Single Binary (Go)                            │
│  ┌────────────────────────────────────────────────────────────────────────┐  │
│  │  app.App (SwitchableHandler) + Operational Probes + Embedded SPA       │  │
│  │   • Probes: /healthz (liveness), /readyz (readiness + draining),       │  │
│  │             optional /metrics (Prometheus 0.0.4)                       │  │
│  │   • Setup Mode: Web Installer (/api/v1/install/*)                      │  │
│  │   • Live Mode:  REST API (201 protected routes), Signed Downloads,     │  │
│  │                 Namespace-Isolated WebSocket Hub                       │  │
│  │                 (quiz | forum | proctor)                               │  │
│  └───────────────────────────────────┬────────────────────────────────────┘  │
│                                      ▼                                       │
│  ┌────────────────────────────────────────────────────────────────────────┐  │
│  │  16 Domain Modules (backend/internal/modules/)                         │  │
│  │  iam | cohort | course | activity | assignment | quiz | forum |        │  │
│  │  choice | attendance | completion | gradebook | theme | site |         │  │
│  │  installer | system | trash                                            │  │
│  └──────────────────┬─────────────────────────────┬───────────────────────┘  │
│                     ▼                             ▼                          │
│         [platform/eventbus]             [platform/db (pgx + sqlc)]           │
│         [platform/realtime]             [platform/storage (Local / S3)]      │
│         [platform/worker]               [platform/sanitize & imagecheck]     │
└─────────────────────┼─────────────────────────────┼──────────────────────────┘
                      ▼                             ▼
        [Redis 7+ (Cache, Streams,        [PostgreSQL 16+ (30 migrations)
    Rate Limit, Pub/Sub, Presence,        & Local Disk / S3-Compatible]
           Cluster Heartbeats)]
```

---

## 1. Boot Modes, Env-Only Config, Migration CLI & Graceful Draining

`backend/internal/app` manages the server lifecycle through an `httpserver.SwitchableHandler` wrapped by operational probe handlers (`/healthz`, `/readyz`, optional `/metrics`):

1. **Setup Mode** (when `elgo.yaml` does not exist and required runtime environment variables are incomplete):
   - Generates a cryptographically random one-time **Setup Token** (or honors `ELGO_SETUP_TOKEN`) and prints it to stdout/logs.
   - Serves only `/api/v1/install/*` (plus the embedded SPA). All other `/api/v1/*` routes return `503 setup_required`, routing visitors directly to `/install`. `/healthz` answers `200 alive`; `/readyz` answers `503 setup_required`.
2. **Installation & Live Hand-Over (`POST /api/v1/install/complete`)**:
   - Probes PostgreSQL, Redis, and the chosen storage driver, runs all **30 embedded `goose` SQL migrations** (`backend/sql/migrations/embed.go`), seeds the primary System Administrator (`admin`), site locale, institution branding, and theme preset, writes `elgo.yaml` (`0600`), and atomically swaps into **Live Mode** with zero restart.
3. **Environment-Only Live Mode & Dedicated Migration CLI (Kubernetes Ready)**:
   - Setting `DATABASE_URL`, `REDIS_URL`/`REDIS_ADDR`, and `JWT_SECRET` via environment variables (`ConfigMap` / `Secret`) boots straight into **Live Mode** without requiring or writing a local `elgo.yaml` (`readOnlyRootFilesystem: true`).
   - `elgo-lms migrate up` and `elgo-lms migrate status` run embedded migrations under a PostgreSQL session lock (`lock.NewPostgresSessionLocker`) from a Kubernetes `Job` or `InitContainer`, while `AUTO_MIGRATE=false` (the default) prevents concurrently starting replicas from racing migrations.
4. **Graceful Draining & Ordered Shutdown**:
   - On `SIGTERM` / `SIGINT`, `app.App.StartDraining` immediately flips `GET /readyz` to `503 Service Unavailable` (`status: "draining"`) and updates the node's Redis cluster heartbeat to `draining`.
   - After an optional `DRAIN_DELAY` pause (allowing Kubernetes Endpoints, HAProxy, or Nginx to remove the pod from rotation), the server drains in-flight HTTP requests and shuts down live components in strict reverse dependency order (quiz sweeper → Redis background worker → cluster heartbeat cleanup → realtime hub → event bus → object storage → Redis → PostgreSQL).

---

## 2. Contract-First API, Route Security & Code Generation

All HTTP endpoints and payload schemas are defined in [`api/openapi.yaml`](../api/openapi.yaml). Running `make gen` regenerates every typed boundary cleanly:

| Source | Tool | Generated Output |
| :--- | :--- | :--- |
| `backend/sql/queries/*.sql` | `sqlc` | `backend/internal/db/` (type-safe Go query bindings; no ORM, no `SELECT *`) |
| `api/openapi.yaml` | `oapi-codegen` | `backend/internal/api/generated/` (Live API router & DTOs) |
| `api/openapi.yaml` | `oapi-codegen` | `backend/internal/api/generated/installapi/` (Setup Mode installer API) |
| `api/openapi.yaml` | `openapi-typescript` | `frontend/src/api/generated/schema.d.ts` (TypeScript API types) |

Generated directories are never edited by hand.

### Default-Deny Route Protection
`backend/internal/api/server.go` registers an explicit `routeAccess` map for public (`AccessPublic`), optional-auth (`AccessOptional`, such as catalog listings, public course media/images, dynamic language bundles, and published portal announcements/agenda), and session-only (`AccessSession`, for forced password changes) endpoints. Every other API route requires a valid Bearer access token by default—**201 protected routes**, continuously verified by `TestRoutesRequireAuthentication` in `backend/internal/api/server_test.go`. Operational root paths (`/healthz`, `/readyz`, `/metrics`) bypass the SPA fallback in `backend/internal/webui/spa.go`.

---

## 3. Backend Module Boundaries (`backend/internal/modules/`)

The monolith is organized into **16 domain modules** under `backend/internal/modules/<domain>`. Each module separates HTTP adapters (`handler.go`), domain logic and authorization (`service.go`, `rules.go`), persistence (`repository.go` wrapping `sqlc` queries), and domain events (`events.go`).

| Module | SQL File | Responsibilities |
| :--- | :--- | :--- |
| `iam` | `iam.sql` | Users, extended profiles, safe raster avatars, `email_visibility` privacy projection, Argon2id credentials, `force_password_change` gating, JWT access/refresh rotation with family revocation, roles, role assignments, and two-stage synchronous + async CSV bulk user import. Usernames and emails are unique, case-insensitively, only among accounts that are not deleted (`uq_users_username_active`, `uq_users_email_lower_active`, migration v27): a soft-deleted account frees both for a new account (create, update, CSV import), never signs in again, and keeps its row. |
| `cohort` | `cohort.sql` | System- and category-scoped user cohorts (`cohort:view`, `cohort:manage`), bulk member management, cohort candidate search, and course Cohort Sync bindings reconciled via post-commit events and Redis worker fan-out. |
| `course` | `course.sql` | Nested categories, courses with extended authoring settings (format, appearance, upload cap, completion flags, group mode), `course_tags`, safe raster cover images (`/api/v1/course-images/{filename}`), sections, manual/self/cohort-sync enrolments, course-scoped enrolment candidate search, and course groups (`course_groups`, `course_group_members`) with even round-robin auto-assign. Leaving a course, manually or through Cohort Sync, removes the user from its groups in the same transaction. |
| `activity` | `activity.sql` | Canonical **Activity Registry** (11 active modules), per-user `user_starred_activity_modules`, section ordering, signed file resources, rich HTML/Markdown pages, inline `text_media` blocks, `folder` multi-file storage with streaming ZIP download, `book` two-level chapters/sub-chapters, safe inline course media (`/api/v1/course-media/{filename}`), and prerequisite enforcement hook. |
| `assignment` | `assignment.sql` | Assignment configuration, student file/text submissions bounded by course `max_upload_bytes`, late tracking, teacher grading, and feedback. |
| `quiz` | `quiz.sql` | Hierarchical **Question Bank Categories** (auto-default category, anti-cycle validation, non-cascading category deletion with atomic move), rich-text HTML questions, **Multi-Format Import & Export** (`modules/quiz/qformat`), quiz slots (fixed and random-from-category) on pages with repagination, **sub-tests** (`quiz_sections`) with their own scores and passing scores, teacher previews, formula-safe CSV export of attempts, timed exam attempts, idempotent autosave, exam WebSocket adapter (`/api/v1/ws/quiz-attempts/{attemptId}`), expiry sweeper, auto-grading/manual essay grading, and **Live Exam Proctoring** (`quiz:proctor`, multi-node Redis presence, `/api/v1/ws/quizzes/{quizId}/proctor`, force-submit, extend-time, and `quiz_proctor_actions` audit log). |
| `forum` | `forum.sql` | General discussion and course announcement forums (`activity_forums`, `forum_threads`, `forum_posts`), threaded sanitized HTML replies, moderation (`pin`/`lock`/delete), ticketed live forum WebSocket adapter (`/api/v1/ws/forums/{id}`), and post-commit realtime event fanout. |
| `choice` | `choice.sql` | Single- and multi-option polls (`activity_choices`, `choice_options`, `choice_responses`), open/close windows, `show_results` and `show_names` visibility policies, concurrency-safe per-option `max_answers` quotas enforced under row locks (`FOR UPDATE`), and formula-safe CSV export. |
| `attendance` | `attendance.sql` | Attendance sessions and records (`attendance_sessions`, `attendance_records`), bulk teacher roll-call (`present`, `late`, `excused`, `absent`), constant-time PIN-protected student self-marking within session windows, per-student attendance summaries, and formula-safe CSV export. |
| `completion` | `completion.sql` | Per-activity completion rules (`none`, `manual`, `auto` with view/submit/grade + `min_grade_percent`), prerequisite DAGs (`activity_prerequisites`) with transitive anti-cycle validation (`409 prerequisite_cycle`), backend access guard (`403 prerequisite_not_met` for learners; staff bypass), idempotent post-commit `eventbus` evaluation, course progress summaries, and teacher completion reports. |
| `gradebook` | `gradebook.sql` | Weighted grade categories, grade items synced from assignments/quizzes, student grade breakdowns, teacher grade matrix, and formula-safe CSV export. |
| `theme` | `theme.sql` | Institution name/tagline, safe raster logo upload, curated palettes, typography and border-radius presets, and public theme payload. |
| `site` | `site.sql` | Site-wide administrative settings (`default_locale`, active `supported_locales`), **Dynamic Language Packs** (`language_packs` with BCP-47 validation, auto-RTL detection, `replace`/`merge` JSON imports, Redis-cached ETag bundles), and dynamic public home-page portal content (`portal_announcements`, `portal_agenda_items`). |
| `installer` | `installer.sql` | Setup Mode token verification, PostgreSQL/Redis/Storage live probes, installation orchestration, atomic `elgo.yaml` writer, and embedded `goose` migration runner (`MigrateUp`, `MigrationStatus`). |
| `system` | `health.sql` | Public `/api/v1/health`, Kubernetes probes (`/healthz`, `/readyz` with draining state), optional Prometheus `/metrics`, Redis multi-node cluster heartbeats (`elgo:cluster:nodes:<node_id>`), and `GET /api/v1/admin/cluster` (`system:manage`) serving read-only cluster topology and HA readiness audits. |
| `trash` | `trash.sql` | **Recycle Bin** (`system:manage`): one listing of the soft-deleted courses, sections, activities, categories and accounts with per-type counts, search, estimated file sizes and reclaimable bytes; restore with conflict checks; permanent purge of one item or of the whole bin (children first: activity → section → course → category → account); the retention (`trash_settings.trash_retention_days`, migration v28, 0 = off) applied hourly by the worker. Its only table is `trash_settings`; the deleted rows are listed, restored and purged by the modules that own them (see *Recycle Bin* below). |

### Isolation Rules, Cross-Module Interfaces & Guardrails
- **No cross-module table access:** Every module owns its tables and explicit queries in `backend/sql/queries/<module>.sql`. Modules never run SQL `JOIN`s against or mutate another module's tables directly—including `cohort.sql`, `forum.sql`, `choice.sql`, `attendance.sql`, `completion.sql`, and `quiz.sql`.
- **Explicit integration seams:** Cross-module reads and commands cross narrow Go interfaces wired in `backend/internal/api/` and `backend/internal/app/`:
  - **Course Upload Limit Enforcement:** `course` exposes `CourseMaxUploadBytes` through `api.CourseSections`, consumed by `activity` and `assignment`, clamped to the site upload ceiling.
  - **User Identity & Roster Projections:** `forum`, `choice`, `attendance`, `completion`, `gradebook`, `quiz` (including proctoring snapshots), and `cohort` resolve user profiles through `iam` directory interfaces (preserving `email_visibility`) and read active rosters through `course` interfaces.
  - **Course Groups & `group_mode` Enforcement:** `course` owns groups and exposes `ListUserGroupIDs` and `ListGroupMemberIDs` through `api.CourseGroups`, consumed by `forum`, `gradebook`, `attendance`, `assignment`, and `quiz` (results filter); none of them reads `course_group_members`. Every staff list (participants, forum discussions, gradebook matrix and CSV export, attendance roll-call, summary and CSV export, assignment submissions) accepts `?group_id=`, and a group of another course is `400`. With `group_mode = separate`, participants without `course:enroll_manage` see only participants who share a group with them, and forum learners see discussions for everyone plus those of their own groups (`403` on any other group's discussion, read or reply). With `visible`, learners read every group's discussions but reply only within their own; learners must start discussions in one of their groups (`403 group_membership_required` without one). Groups are soft-deleted, so `forum_threads.group_id` keeps pointing at a deleted group, whose discussions stay visible to staff only.
  - **Activity Prerequisite Guard:** `completion.Service` implements `activity.PrerequisiteGuard`, blocking learner access (`403 prerequisite_not_met` with unmet prerequisite details) when course completion tracking is enabled and prerequisite activities remain incomplete, while permitting staff holding `activity:manage`.
  - **Soft-Deleted Sections & Section Guard (migration v27):** `course_sections` is soft-deleted (`deleted_at`, partial index `idx_course_sections_course_position_active`), so its row stays and nothing cascades: activities deleted from a section earlier keep their quiz attempts, assignment submissions and files, forum threads, choice responses, attendance records and grade entries after the section is deleted. Every `course.sql` section query ignores deleted sections, so the syllabus (`ListSections`, `api.CourseSections` for `activity`) never shows them and positions stay gapless among live sections. `DeleteSection` still refuses a section with activities that are not deleted, hidden ones included (`409 section_not_empty`, asked of `activity` through `SectionActivityChecker` inside the course transaction). Because the row survives, the foreign key no longer stops an activity from landing in a section deleted a moment earlier: `activity.SectionGuard` (implemented by `course.Repository.LockLiveSection`, wired with `SetSectionGuard`) takes a `FOR KEY SHARE` lock on the course row inside every activity insert, which waits for a `DeleteSection` in progress, and then rereads the section (`404` once it is gone). Migration v27's Down removes deleted sections without activities and restores the others hidden, after the live ones, rather than losing student work.
  - **Dynamic Locale Validation (`LocaleValidator`):** `site.Service` exposes `IsLocaleEnabled` via narrow `LocaleValidator` interfaces wired into `iam` (`user_profiles.preferred_language`) and `course` (`courses.force_language`), validating built-in (`id`, `en`) and active custom language packs with zero cross-module SQL joins while allowing disabled/deleted packs to fall back cleanly to `site.default_locale` at runtime.
  - **Orphan Storage Key Reporting:** Modules holding storage objects (`iam`, `course`, `activity`, `assignment`, `theme`) implement `worker.KeyReporter` so scheduled orphan cleanup never performs cross-module SQL joins. The reporters include soft-deleted rows: the files of everything in the recycle bin stay referenced until a purge, so a restore finds them intact. Deleting an account therefore no longer deletes its picture (it is only no longer served); purging the account does.
  - **Recycle Bin (`modules/trash`, migration v28):** `trash.Service` reads no table but `trash_settings`. Each entity type is a `trash.Bin` adapted in `internal/api/trash.go` from the module that owns the rows (`course` for courses, sections and categories, `activity`, `iam`), and the stored files of a purge are reported by `trash.FileSource`s (`course` covers, `activity` resources, folder files and course media, `assignment` submissions, `iam` pictures). A purge locks the deleted row, collects its files and deletes the row in **one transaction** (`trash.Repository.InTx`), then deletes the files after the commit, best effort (a file left behind is logged and swept later by the orphan cleanup). Rows that still need the item fail it with `409 entity_in_use`, never `500`: `ON DELETE RESTRICT` (`courses.created_by`, `activities.created_by`, `questions.created_by`, `course_media.uploaded_by`, `questions.category_id`, a category's courses and subcategories, deleted ones included) and the deferred `quiz_questions`/`quiz_responses` keys checked at `COMMIT`. A course purge deletes its question bank (`quiz.PurgeCourseBankInTx`: questions, then question categories) before the course row, because the cascade from `courses` would otherwise reach `question_categories` before `questions`. Restores refuse what cannot come back as it was: `409 parent_deleted` (category of a course, parent of a category, course of a section, course or section of an activity), `code_conflict` (`UPPER(code)` or ID number of a live course), `slug_conflict`, `email_conflict`/`username_conflict`; restored sections and activities go to the end of their parent, and a restored account keeps its revoked sessions. A restored assignment or quiz publishes `activity.restored`, on which `assignment` and `quiz` announce their grades again, since the gradebook dropped the column of the deleted activity. `POST /api/v1/admin/trash/empty` (`{entity_type?, older_than_days?}`) and the hourly `trash_auto_purge` job (Redis lock `elgo:lock:trash_auto_purge`) purge one item per transaction in that order, skip and report what is still in use (`{purged_count, skipped_count, freed_bytes, errors[≤50]}`), and stop at 5,000 items per type per run.
  - **Manual Storage Cleanup:** `POST /api/v1/admin/storage/cleanup` (`system:manage`, `202` + `BackgroundJob`, polled through `GET /api/v1/jobs/{jobId}`) queues `storage.orphan_cleanup`, or returns the one already queued or running; its grace period is `max(ORPHAN_CLEANUP_GRACE, 15 minutes)`, so an upload whose row is not committed yet is never taken. The result reports `deleted_bytes`. A storage driver that cannot list its objects answers `409 storage_cleanup_unavailable`.
- **Post-commit `eventbus` orchestration:** Side effects across modules are published to `platform/eventbus` strictly **after** the owning database transaction commits (driving Cohort Sync enrolments, Gradebook syncs, Forum realtime fanout, Activity Completion automatic evaluation, and Proctor action audit events).

---

## 4. Question Bank Scale, Multi-Format Import/Export & Course Authoring

### Question Bank Categories & Multi-Format Engine (`modules/quiz/qformat`)
- **Hierarchical Categories (`question_categories`):** Deterministic auto-default category per course, recursive CTE filtering (`?category_id=&include_subcategories=true`), anti-cycle parent validation, bulk move (`POST /api/v1/courses/{courseId}/questions/move`), and non-cascading category deletion that atomically migrates questions/subcategories to a target category.
- **5 Import Formats (Two-Stage Stateless Dry-Run Preview & Execute):**
  - `aiken` (`ANSWER: X`, or weighted `ANS:`/`ANSWER: A=3, B=5, …`), `blackboard` (tab-delimited text + Blackboard Pool XML + ZIP), `gift` (with `$CATEGORY:` directives, escapes, feedback, and all 6 question types — several positive `%n%` credits that do not add up to a multiple answer's 100% become `weighted_mcq`), `elgo_xml` (native lossless `<elgoquiz version="1">` **and** direct **Moodle XML** `<quiz>` import compatibility, where a `<single>true</single>` multichoice with several positive fractions becomes `weighted_mcq`), and `missing_word`.
  - **`mcq_mapping`** (`standard` default, `weighted_desc`, `weighted_asc`) on both preview and import turns every parsed `mcq` of any format into a `weighted_mcq` weighted N…1 or 1…N by option position (default points of 1 become N); other kinds and questions the file already weights are untouched (`qformat.ApplyMCQMapping`).
- **4 Export Formats:** `elgo_xml` (verified lossless round-trip, weights and `lock_option_order` included), `gift` (weights as percentages of the highest), `aiken` (cleanly skips non-MCQ types, `weighted_mcq` included, counted in `X-Export-Skipped-Count`; CORS exposes it and `X-Export-Exported-Count`, and the export page saves no 0-byte file but explains it and offers ELGO XML or GIFT), and printable `xhtml` (with optional `?include_answers=true|false`, which also shows weights).
- **Import Security Controls:** Hard rejection of XML `<!DOCTYPE` / `<!ENTITY` (anti-XXE / XML bomb), ZIP traversal/symlink/compression-ratio guards, 5 MiB upload and 500-item synchronous caps, layered `platform/sanitize.HTML` enforcement on all imported stems/options/explanations, and safe download headers (`Content-Disposition: attachment`, `X-Content-Type-Options: nosniff`, `Cache-Control: private, no-store`).

### Activity Registry, Rich Resources & Course Authoring
- **Single Backend Registry (`modules/activity/registry.go`):** 11 active modules — 5 activities (`assignment`, `quiz`, `forum`, `choice`, `attendance`) and 6 resources (`file`, `page`, `url`, `text_media`, `folder`, `book`) — with personal stars (`user_starred_activity_modules`) and `<ActivityChooserModal/>` gated by Global Edit Mode.
- **Safe Inline Course Media (`/api/v1/course-media/{filename}`):** Raster PNG/JPEG/WebP uploads verified by `platform/imagecheck` (explicit SVG/GIF refusal) and allowlisted exclusively by regex in `platform/sanitize`.
- **Course Authoring Expansion:** Full-page authoring (`/courses/new`, `/courses/:courseId/settings`, guarded by `useBlocker`) with cover image upload (`/api/v1/course-images/{filename}`) and 6 collapsible configuration sections (Course format, Appearance, Files and uploads, Completion tracking, Groups, Tags).

---

## 5. Core Platform Packages (`backend/internal/platform/`)

| Package | Role |
| :--- | :--- |
| `config/` | Loads `elgo.yaml` and environment variables, enables env-only Live Mode, parses `TRUSTED_PROXIES` CIDRs, `AUTO_MIGRATE`, `DRAIN_DELAY`, `METRICS_ENABLED`/`METRICS_TOKEN`, `POD_NAME`/`POD_NAMESPACE`, worker settings, and local/S3 storage settings. |
| `db/` | Configures `pgxpool` and transaction helpers (`WithTx`) over PostgreSQL 16+. |
| `redis/` | Configures the `go-redis` client used by RBAC caching, rate limiting, realtime Pub/Sub, multi-node exam presence, Redis Streams worker, distributed locks, and cluster node heartbeats. |
| `worker/` | Redis Streams (`XADD`/`XREADGROUP`/`XACK`) background job engine backed by durable PostgreSQL `background_jobs` state, bounded concurrency, exponential backoff retry, dead-letter stream, crash reclaim, graceful drain, `WORKER_ENABLED` toggle per node, and Redis `SET NX EX` distributed lock scheduler powering async CSV user imports, async cohort sync fan-out, scheduled and on-demand orphan storage cleanup, and the hourly recycle bin auto-purge. |
| `httpserver/` | Shared `chi/v5` middleware stack: structured `log/slog` access logs, CORS, RFC 7807 JSON problem responses, `SwitchableHandler`, and anti-spoofing `ClientIP` extraction (`TRUSTED_PROXIES`). |
| `ratelimit/` | Fail-open Redis fixed-window limiters protecting login, password change, self-enrolment, course/cohort candidate search, forum writes (`ForumWrite`), and PIN-protected attendance self-marking (`AttendanceSelfMark`). |
| `rbac/` | Context-scoped capability engine (`System -> Category -> Course -> Activity`) with Redis caching and PostgreSQL fallback. |
| `realtime/` | `coder/websocket` hub with ticketed upgrades, room subscriptions, Redis Pub/Sub cross-instance fanout, authoritative timer heartbeats, immediate slow-consumer teardown, O(1) per-namespace connection metrics, and **per-namespace per-user connection quotas** (`quiz`, `forum`, `proctor`). |
| `eventbus/` | In-process typed event dispatcher decoupling cross-module side effects after transaction commit. |
| `storage/` | Unified `Store` abstraction with Local disk (HMAC-signed URLs) and S3-compatible (AWS SDK v2 SigV4 presigned URLs), `Lister` for orphan cleanup, full `Probe` for Setup Mode, and lightweight `HealthChecker` (`Stat` / `HeadBucket`) for `/readyz`. |
| `sanitize/` & `imagecheck/` | Strict `bluemonday` HTML allowlist sanitizer (permitting only `/api/v1/course-media/<uuid>.(png|jpg|webp)` images) and magic-byte raster image validator with pure-Go EXIF/GPS metadata stripping for logos, avatars, course covers, and inline course media. |
| `apperr/` & `authctx/` | Canonical domain error types and request-scoped authenticated principal helpers. |

---

## 6. Realtime Architecture: Exam Engine, Live Proctoring & Live Forum

### Namespace-Isolated WebSocket Quotas
Live exams (`/api/v1/ws/quiz-attempts/{attemptId}`, `Namespace: "quiz"`), live forums (`/api/v1/ws/forums/{id}`, `Namespace: "forum"`), and live proctoring (`/api/v1/ws/quizzes/{quizId}/proctor`, `Namespace: "proctor"`) share a single Redis-backed `realtime.Hub` while isolating per-user connection quotas by `(userID, namespace)`. Forum or proctoring tabs can never starve a learner's exam WebSocket quota.

### Offline-Resilient Realtime Exam Engine
1. **Ticketed WebSocket Auth:** Single-use tickets via `elgo.v1` / `elgo.ticket.*` subprotocols join `attempt:<id>` and `quiz:<id>` rooms.
2. **Local-First Draft Queue & Monotonic Idempotent Autosave:** Active exam answers persist to browser **IndexedDB** before dispatching via WebSocket (`autosave` → `autosave.ack`) or HTTP batch fallback (`PUT /api/v1/quiz-attempts/{id}/responses`), enforced by `WHERE EXCLUDED.seq > seq`.
3. **Authoritative Timer & Auto-Expiry:** Server broadcasts `timer.sync` heartbeats and pushes `exam.force_submit` on expiry or instructor action. Verified under load via `make loadtest-exam` ([LOADTEST_M4.md](./LOADTEST_M4.md)).

### Multi-Node Live Exam Proctoring
- **Isolated Proctor Room:** Only holders of `quiz:proctor` (`teacher`, `system_admin`) can fetch `GET /api/v1/quizzes/{quizId}/proctor`, request a proctor WS ticket, or join `proctor:<quizId>`. Students are refused `403`, and proctor payloads never expose question prompts, student answer text, or answer keys.
- **Multi-Node Redis Presence (`modules/quiz/presence.go`):** Learner WebSocket connections maintain time-bounded leases in Redis ZSETs (`elgo:exam:conns:<attemptId>`) and durable session counters (`disconnect_count`, `tab_hidden_count`, `tab_state`, `last_seen_at`) in Redis Hashes (`elgo:exam:state:<attemptId>`), read in one pipeline round-trip across any cluster pod.
- **Audited Interventions:** `POST .../proctor/attempts/{attemptId}/extend-time` atomically extends `deadline_at`, records `quiz_proctor_actions`, and broadcasts `timer.sync` so the learner's Exam Runner extends smoothly without reloading. `POST .../proctor/attempts/{attemptId}/force-submit` atomically finalizes, auto-grades, records the audit trail, and broadcasts `exam.force_submit` across all learner tabs.

### Quiz Authoring: Pages, Random Slots, Teacher Preview & Grading Methods (migrations v22 & v24)
- **Slots, not just questions:** `quiz_questions` rows are *slots*. A `fixed` slot names one bank question; a `random` slot names a `random_category_id` (optionally with its subcategories) and draws a different question per attempt. A strict `CHECK` keeps exactly one of `question_id` / `random_category_id` set, and `(quiz_id, question_id)` is a partial unique index over fixed slots only. `PUT /api/v1/quizzes/{id}/questions` takes both kinds with `points` and `page_number`, refuses a category of another course (`400 random_category_id`) and a bank too small for the random slots once the quiz's fixed questions are set aside (`409 random_questions_insufficient`). Category pools form a laminar family, so the check is Hall's condition over the pools themselves; a category used by a live quiz cannot be deleted (`409 question_category_in_use`, re-checked under a share lock).
- **Pages:** every slot carries `page_number` (non-decreasing, gaps closed on save). `POST /api/v1/quizzes/{id}/repaginate` (`questions_per_page` 0 = all on page 1, or 1–50) rewrites them atomically. Shuffling reorders questions within each page only.
- **Frozen draws:** starting an attempt (or a preview) draws random slots with `crypto/rand` inside the start transaction — smallest pool first, never repeating a fixed question or another draw — and freezes question ids with their `page_number` in `quiz_attempts.question_order`. Older attempts without `page_number` read as page 1; `GET /api/v1/quiz-attempts/{id}` always returns it, and the Exam Runner shows a page at a time when an attempt spans more than one page.
- **Teacher preview (`quiz_attempts.is_preview`):** `POST`/`DELETE /api/v1/quizzes/{id}/preview` (`quiz:manage`) start, resume or discard a preview at any time — before `open_at`, after `close_at`, without enrolment. Previews share the one-open-attempt-per-user rule and the attempt-number sequence, but publish no `quiz.graded` event (so no gradebook entry or completion), are left out of attempt lists, `GET /api/v1/quizzes/{id}/attempt-stats`, attempt quotas, proctoring snapshots and presence, never lock the question list, and are removed whenever the slots change.
- **Unlimited attempts & multi-attempt grading methods (`quizzes.grading_method`, migration v24):** `max_attempts = 0` means unlimited (`CHECK (max_attempts >= 0)`). `grading_method` (`highest`, `average`, `first`, `last`; default `highest`) aggregates a participant's non-preview graded attempts after auto-grading, manual essay grading, or whenever an instructor changes `grading_method` via `PATCH /api/v1/quizzes/{id}`, publishing authoritative aggregated `quiz.graded` events (`Aggregated: true`) so **Gradebook** (replacing prior per-attempt source records while rejecting stale out-of-order timestamps) and **Completion** stay in sync with zero cross-module SQL joins.
- **WYSIWYG authoring, Show-all picker & exam-style question preview:** `instructions` and MCQ/multi-select `options[].text` are sanitized on write via `platform/sanitize.HTML` (permitting inline `/api/v1/course-media/...` images while preserving legacy Markdown and rejecting empty HTML options). `GET /api/v1/courses/{courseId}/questions` supports `limit` up to `500` for Show-all picker and random-pool inspection, and `/courses/:courseId/questions/:questionId/preview` opens a standalone lazy-loaded exam-style question preview outside `AppShell`.
- **Exam page type (`quizzes.exam_mode`, migration v25):** `standard` (default, also when a client omits it) or `strict`, set via `POST .../quizzes` and `PATCH /api/v1/quizzes/{id}` and returned on `Quiz` and on every `Attempt` (from the quiz as it is now), so the Exam Runner needs no extra fetch. For a participant's `strict` attempt the Exam Runner hides every way back, holds in-app navigation off the exam page (Back, Alt+Left, swipe-back) with the router's `useBlocker` until the attempt is over, warns on `beforeunload`, and covers the questions until the page is in fullscreen (timer and autosave keep running); a browser without the Fullscreen API, or one that refuses it, gets a warning instead of a lock, and teacher previews are never locked. Fullscreen is a deterrent, not a server-enforced boundary.
- **Six question kinds:** `mcq`, `multi_select`, `true_false`, `short_answer`, `essay` and `weighted_mcq` (migration v26, TKP style). Every option of a `weighted_mcq` carries a `weight` from 0 to 1000 (at least one above 0; weights are refused on other kinds); the answer is an `option_id` like `mcq`, and it scores `round2(points × weight / highest weight)`, `is_correct` only for a highest weight. Attempt options use the `AttemptOption` schema, which has no weight, so weights and explanations reach a participant only in `answer_key` once results are visible (staff always). `payload.lock_option_order` keeps the authored order even when `shuffle_options` is on. Migration v26's Down turns weighted questions into `mcq` keyed on their first highest-weight option rather than deleting rows that quizzes and attempts still reference.
- **"Ragu-ragu" marks (device-local):** flagged questions live only in the browser, in the `flags` store of IndexedDB `elgo-lms-exam-v1` (schema version 2, which adds the store without touching `snapshots`/`answers`), survive reloads and offline periods, and are cleared with the attempt's local cache when it ends. The submit dialog lists them and offers to review them first.
- **Sub-tests (`quiz_sections`, migration v29, SKD CPNS / CAT BKN style):** a quiz may be split into up to 50 sub-tests (such as TWK, TIU and TKP) under **one shared timer**; participants move freely between them. Each has a `title`, an optional `max_score` (the points earned are rescaled to it; without one the maximum is the sum of its slots' points), an optional `passing_score` and `shuffle_questions`. A slot joins one through `quiz_questions.section_id` (`ON DELETE SET NULL`: deleting a sub-test keeps its questions, outside any).
  - **Endpoints (`quiz:manage`):** `POST /api/v1/quizzes/{id}/sections`, `PATCH`/`DELETE .../sections/{sectionId}`, `PUT .../sections/reorder`. Adding, deleting and reordering follow the question list: refused with `409 quiz_has_attempts` once a real attempt exists, and they discard previews. `PATCH` stays open, because attempts hold a snapshot.
  - **Order and shuffling:** slots are stored grouped by sub-test, those outside any last, with pages renumbered to stay non-decreasing. Shuffling (the quiz's or the sub-test's) happens within a sub-test and never mixes two, unless the quiz turns on `mix_sections`; without sub-tests it stays within a page as before. Random draws remain unique across the whole attempt.
  - **One mixed list (`mix_sections`, migration v30):** the exam shows all questions as one run of numbers, without the names of the sub-tests. With `shuffle_questions` the whole list is shuffled across the sub-tests, and pages keep their sizes (a question takes the page of the place it lands on); without it the questions keep the order of the sub-tests, and a sub-test's own `shuffle_questions` still applies within it. `quiz_attempts.mix_sections` freezes the choice when an attempt starts. Until the results are visible, participants of such an attempt receive an empty `sections`, and questions without `section_id` and `section_title`; holders of `quiz:grade` always receive them. Scores, maximums, passing scores, the Gradebook and the CSV file do not depend on it.
  - **Scoring:** `quizzes.max_score` is kept equal to the sum of the sub-tests' maximums plus the points outside them, so `PATCH /quizzes/{id}` ignores `max_score` for such a quiz. Starting an attempt freezes the sub-tests that have questions in `quiz_attempts.section_snapshot`; grading (automatic, and again after every essay grade) writes `quiz_attempts.section_scores`, and their sum is the attempt's score in `quiz.graded`, hence in the Gradebook. `passed` is true when every passing score is met, null when there is none.
  - **Visibility:** `section_scores` and `passed` follow the score: empty and null for a participant while results are hidden or the attempt is not graded yet; staff always see them.
- **Attempts export:** `GET /api/v1/quizzes/{id}/attempts/export` (`quiz:grade`) returns UTF-8 CSV with the filters of the attempt list (`status`, `group_id`): one row per real attempt with a column per sub-test, the total and the pass result. Cells a spreadsheet would run as a formula are prefixed with an apostrophe.
- **Results:** `GET /api/v1/quizzes/{id}/attempt-stats` and `GET .../attempts` accept `?group_id=` (a group of another course is `400`), resolved through `api.CourseGroups` without touching `course_group_members`.

### Live Forum Discussions
Forum views connect to `/api/v1/ws/forums/{id}` with bounded exponential backoff and offline polling fallback; post-commit events broadcast lightweight ID-only notifications so clients refetch fresh authorized payloads via REST.

---

## 7. Multi-Node Cluster Observability & Cloud-Native Operations

- **Read-Only Observability:** `elgo-lms` never executes `kubectl` or holds Kubernetes API write credentials. Cluster orchestration lives externally in Kubernetes / Load Balancers (`deploy/k8s/`, `deploy/loadbalancer/`).
- **Redis Cluster Heartbeats (`elgo:cluster:nodes:<node_id>`):** Every Live Mode instance publishes its identity (`node_id`, `pod_name`, `pod_namespace`), binary version, startup time, status (`ready` / `draining`), and live WebSocket breakdown (`quiz`, `forum`, `proctor`) to Redis with a 30-second TTL refreshed every 10 seconds, transitioning immediately to `draining` on shutdown and removing its key cleanly on exit.
- **Admin Cluster Audit (`GET /api/v1/admin/cluster`):** Requires `system:manage`. Returns the serving node ID, detected runtime (`kubernetes`, `container`, `bare_metal`), sorted active nodes from Redis (`SCAN` + `MGET`), and a 5-point automated **HA Readiness Checklist** (`storage_driver`, `trusted_proxies`, `redis_pubsub`, `background_worker`, `config_source`), rendered live on `/admin/system` with optional 10-second foreground-only auto-refresh.

---

## 8. Frontend Architecture (`frontend/src/`) & Security Controls

The frontend is a strict TypeScript (`strict: true`, `noUncheckedIndexedAccess: true`) React SPA structured by responsibility:

- `api/` — HTTP client wrapper (`apiRequest`, `apiDownload`), TanStack Query client, and generated OpenAPI types (`generated/schema.d.ts`).
- `core/` — Cross-cutting infrastructure: `auth/` (in-memory access token & HttpOnly refresh session), `editmode/` (Global Edit Mode), `i18n/` (built-in `id` + lazy `en` + dynamic language pack loader, auto-sync JSON export & `{placeholder}` validator), `plugins/` (`ExtensionSlot`), `router/` (`AppRouter`, `ProtectedRoute`, `RequireCapability`, password-change gate), `setup/` (`SetupModeGuard`), `theme/` (`ThemeProvider`), `ui/`, and `widgets/`.
- `components/` — Reusable semantic UI primitives (`components/ui/`, including `SafeContent`), lazy-loaded rich-text editor (`components/editor/`), and layout shells (`AppShell`, `TopNavBar`, `FormPageLayout`, `BrandLogo`).
- `features/` — Domain slices (`activities`, `admin` including `cluster/`, `languages/`, `navigation/` and `trash/`, `cohorts`, `completion`, `courses`, `gradebook`, `iam`, `installer`, `portal`, `quizzes` including `proctoring/`, `theme`), each owning its queries, runtime guards, pure logic tests, and lazy-loaded route pages.
- `styles/tokens.css` — Single source of truth for Light and Dark semantic CSS custom properties (`--color-*`, `--radius-*`, `--font-*`).

### Dynamic Language Packs & Runtime i18n (migration v23)
- **Database & Multi-Node Cache:** Custom UI translations live in PostgreSQL (`language_packs` with strict lowercase BCP-47 `code` PK, `name`, `native_name`, `bcp47`, `dir` (`ltr`/`rtl` with auto-RTL for `ar`/`he`/`fa`/`ur`), `is_enabled`, flat string `messages JSONB` capped at 2 MiB / 10,000 keys, `key_count`, and monotonic `version`). `user_profiles.preferred_language` and `courses.force_language` enforce lowercase BCP-47 syntax at the DB layer and active-locale membership via `LocaleValidator` at the service layer.
- **ETag Bundles & Cluster Invalidation:** `GET /api/v1/site` returns active `supported_locales` metadata cached in Redis (`site:settings:v2`) with strong `ETag` / `304 Not Modified`. `GET /api/v1/languages/{code}/bundle` serves enabled custom packs publicly via Redis (`site:lang:bundle:v1:<code>`) with `ETag` / `If-None-Match` (`304`) and also permits `system:manage` administrators to export disabled packs (`Cache-Control: private, no-store`). Admin mutations (`PUT` replace/atomic merge, `PATCH` metadata/toggle, `DELETE`) immediately invalidate both Redis keys across Standalone, Load Balancer, and Kubernetes replicas, while rejecting disabling/deleting the active `site.default_locale` with `409 Conflict`.
- **Zero-Rebuild AI Translation Workflow & Client Resolution:** `I18nProvider` resolves UI language deterministically (`course.force_language` → `user.preferred_language` → `site.default_locale`), loads custom packs on demand per `code@version` with `activeDictionary[key] ?? idMessages[key]` fallback, and synchronizes `<html lang dir>` and `Intl` formatting (`bcp47`). Lazy-loaded `/admin/languages` and `/admin/languages/import` auto-sync full JSON templates and missing-key deltas directly from the active code catalog and verify `{placeholder}` parity before import.

### Cross-Cutting Authoring, Privacy & Security Controls
- **Code Splitting & Bundle Hygiene:** Heavy views (`RichTextEditorImpl`, `/admin/*` including `SystemHealthPage`, `LanguagesPage`, `LanguageImportPage`, `TrashStoragePage` (`/admin/trash`, `system:manage`), `QuizProctoringPage`, `QuestionPreviewPage`, `QuestionImportPage`, `QuestionExportPage`, `CompletionReportPanel`, `ExamRunnerPage`, and all activity viewers) load in dedicated lazy chunks, keeping the main `index-*.js` entry bundle well below 500 kB (~121 kB).
- **Site Administration Navigation:** `features/admin/navigation/adminNav.ts` is the single registry of the five sidebar sections (`/admin/general`, `/admin/appearance`, `/admin/people`, `/admin/courses`, `/admin/operations`), the pages in each, their tabs, and the capabilities that open them. The sidebar, the section landing pages and their routes, the tabs, and the breadcrumbs (`resolveAdminTrail`) are all derived from it; `/admin` redirects to the first section open to the user. A new admin page needs an entry there and its own guarded route in `AppRouter`, with the same capabilities. Plugins extend it through the `admin.sidebar.items`, `admin.section.pages` and `admin.page.tabs` slots.
- **Defense-in-Depth HTML Sanitization:** Authored and imported HTML is sanitized on write via `platform/sanitize` (`bluemonday`) and sanitized again on render via `SafeContent` (`DOMPurify`).
- **Privacy & Compliance:** `force_password_change` API + SPA gating, `email_visibility` projection across all user lists and proctoring views, OWASP CSV formula-injection neutralization across all exports, and strict zero-token browser storage policy.

---

## 9. Extensibility & Database Conventions

- **Semantic Theming & Extension Slots:** All UI components consume semantic CSS tokens from `tokens.css` and expose `<ExtensionSlot name="..." context={...} />` at major layout anchors.
- **Database Conventions:** UUIDv7 primary keys, UTC `TIMESTAMPTZ` timestamps, `metadata JSONB NOT NULL DEFAULT '{}'` on core entity tables, and **30 forward/backward SQL migrations** (`00001_init_iam.sql` through `00030_quiz_mix_sections.sql`) in `backend/sql/migrations/` managed by `goose` and embedded in the release binary. See [DEPLOYMENT.md](./DEPLOYMENT.md) for single-server, Load Balancer, and Kubernetes deployment procedures.
