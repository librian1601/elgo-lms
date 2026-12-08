# BACKLOG.md — elgo-lms Execution Tracker

> **Agent Rule:** Pick ONE unchecked task at a time from the active milestone. Never start Milestone N+1 until Milestone N's verification gate passes. Mark `[x]` only after `make check` exits `0`.

## Milestone 0: Walking Skeleton & Tooling Verification (Week 1)
- [x] **M0-01:** Add `backend/sqlc.yaml`, `backend/oapi-codegen.yaml`, `backend/.golangci.yml`, and `backend/.air.toml`.
- [x] **M0-02:** Define initial `api/openapi.yaml` with `GET /api/v1/health` (checks DB & Redis connectivity).
- [x] **M0-03:** Implement `backend/internal/platform/config`, `db` (`pgxpool`), `redis`, and `eventbus` (in-memory pub/sub).
- [x] **M0-04:** Wire `backend/cmd/server/main.go` using `chi` router, CORS middleware, structured `slog` logging, and graceful shutdown.
- [x] **M0-05:** Configure frontend foundation: Tailwind CSS + semantic CSS Design Tokens (`src/styles/tokens.css`), `ThemeProvider`, empty `ExtensionSlot` component, and typed API fetch wrapper consuming `src/api/generated/schema.d.ts`.
- [x] **M0-06:** Verify end-to-end: `make gen`, `make migrate-up`, `make check`, and frontend displaying live `/api/v1/health` status.

## Milestone 1: IAM & Context-Based RBAC (Weeks 2–4)
- [x] **M1-01:** Migration `00001_init_iam.sql`: `users`, `refresh_tokens`, `roles`, `capabilities`, `role_capabilities`, `role_assignments` (with `context_type`, `context_id`, and `metadata JSONB`).
- [x] **M1-02:** Seed default roles (`system_admin`, `course_creator`, `teacher`, `student`) and base capability matrix.
- [x] **M1-03:** Implement `modules/iam`: password hashing (`argon2id`), login, refresh token rotation, logout, `/me` endpoint, and auth middleware.
- [x] **M1-04:** Implement `platform/rbac`: `Can(ctx, userID, capability, contextType, contextID)` with Redis short-TTL caching + invalidation on role update.
- [x] **M1-05:** Integration tests for auth flows & hierarchical permission checks (`System -> Category -> Course`).
- [x] **M1-06:** Frontend Login page, Auth context/store, Protected Routes, and basic Admin User CRUD table.

## Milestone 2: Course Structure & Enrolment (Weeks 5–8)
- [x] **M2-01:** Migration for `categories`, `courses`, `course_sections`, `enrollments` (all with `metadata JSONB`).
- [x] **M2-02:** Implement `modules/course`: Category tree CRUD, Course CRUD, Section ordering, publish/archive events.
- [x] **M2-03:** Implement Enrolment flows: manual enroll by teacher/admin + self-enrol via course enrollment key.
- [ ] **M2-04:** Frontend Course Catalog, My Courses Dashboard, and Course Workspace shell (with `<ExtensionSlot name="course.tabs" />`).

## Milestone 3: Core Activities & File Storage (Weeks 9–12)
- [ ] **M3-01:** Implement `platform/storage` interface (local disk driver for dev, S3-compatible driver ready for prod) + signed download URLs.
- [ ] **M3-02:** Migration & module for `activities` polymorphic base + `resource` (file/URL) and `page` (rich text/markdown).
- [ ] **M3-03:** Implement `modules/assignment`: create assignment, student file/text submission, late submission tracking, teacher grading & feedback.
- [ ] **M3-04:** Frontend Course Builder (add/reorder sections & activities) + Assignment submission & grading UI.

## Milestone 4: Realtime Anti-Down Quiz Engine (Months 4–5)
- [ ] **M4-01:** Question Bank schema (`questions` with `payload JSONB` for MCQ/Multi/TF/Short/Essay, tags, course scoping).
- [ ] **M4-02:** Quiz & Attempt schema (`quizzes`, `quiz_questions`, `quiz_attempts`, `quiz_responses`) with idempotency sequence numbers.
- [ ] **M4-03:** Implement `platform/realtime` WebSocket hub backed by Redis Pub/Sub (timer heartbeat, force-submit signal, connection state).
- [ ] **M4-04:** Implement Quiz auto-grader (objective types) + manual grading queue (essay) + publish `quiz.graded` event.
- [ ] **M4-05:** Frontend Offline-First Exam Runner: IndexedDB local queue, debounced autosave, network status banner, timer sync.
- [ ] **M4-06:** Load test exam submission endpoint (simulate 1,000+ concurrent attempts locally via `k6` or Go benchmark).

## Milestone 5: Gradebook v1 & Theme Tokens v1 (Month 6)
- [ ] **M5-01:** `modules/gradebook` subscribing to `assignment.graded` and `quiz.graded` via `eventbus`.
- [ ] **M5-02:** Weighted grade calculation, student grade view, teacher grade matrix, CSV export.
- [ ] **M5-03:** Admin Theme Customizer UI saving `theme.json` tokens (colors, fonts, logo, radius) dynamically loaded on boot.

## Milestone 6–8 (High-Level — Expand Upon Reaching Month 6)
- [ ] **M6:** Forums, Announcements, Activity Completion, Live Exam Proctoring Dashboard.
- [ ] **M7:** Outbound Webhooks, Admin API Keys, LTI 1.3 integration, Sandboxed SCORM/H5P iframe runner.
- [ ] **M8:** Third-Party Plugin Runtime (`wazero`/`goja`), Dynamic ESM UI Plugin Loader, Layout Override Themes, SDK Documentation.