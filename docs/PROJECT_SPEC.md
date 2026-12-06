# PROJECT_SPEC.md — elgo-lms

## 1. Vision
**elgo-lms** is a modern, lightweight, realtime-first Learning Management System built to replace legacy PHP/Moodle deployments without sacrificing academic depth or third-party extensibility.

### Core Design Goals
1. **High Concurrency & Low Footprint:** Handle thousands of simultaneous exam takers on modest hardware using Go + PostgreSQL + Redis.
2. **Realtime & Offline-Resilient Exams:** Zero lost answers during flaky networks via browser IndexedDB caching, idempotent autosave, and server-authoritative timers.
3. **Clean Modular Core:** Cover the essential 20% of Moodle features used by 80% of institutions exceptionally well, rather than cloning 20 years of bloated legacy modules.
4. **Safe Third-Party Ecosystem:** Support custom Themes (Design Tokens + Layout Overrides) and Plugins (Webhooks, LTI 1.3, UI Extension Slots, Sandboxed Runtime) without risking core crashes.

## 2. Domain Glossary (Aligned with Academic Workflows)
- **Context:** Hierarchical permission scope (`System -> Category -> Course -> Activity`).
- **Role & Capability:** Named role (e.g., `admin`, `teacher`, `teaching_assistant`, `student`) mapped to granular capabilities (e.g., `course:edit`, `quiz:grade`, `quiz:attempt`) evaluated within a Context.
- **Category:** Hierarchical folder grouping courses (e.g., Faculty -> Department -> Semester).
- **Course:** A learning workspace containing Sections, Activities, Enrollments, and a Gradebook.
- **Section:** Logical grouping inside a course (e.g., Week 1, Topic 2).
- **Activity:** An interactive or static item inside a section (`resource`, `page`, `assignment`, `quiz`, `forum`, `lti_tool`).
- **Enrollment:** Association linking a User to a Course with a specific Role and enrollment method (`manual`, `self_enrol_key`, `cohort_sync`).
- **Attempt:** A single student execution of a Quiz, tracking start time, deadline, autosaved responses, and final score.
- **Grade Item:** Any gradable entity inside a Course whose scores aggregate into the Course Gradebook.

## 3. Target Phases (9–12 Month Roadmap)

### Phase 1 — Core LMS & Anti-Down Exam Engine (Months 1–5)
- IAM: Auth (JWT access + refresh rotation), Users, Context-based RBAC.
- Course Management: Categories, Courses, Sections, Manual & Enrollment-Key Enrolment.
- Core Activities: File/URL Resources, Rich Text Pages, Assignments (submission + rubric/manual grading).
- Realtime Quiz Engine: Question Bank (MCQ, Multi-select, True/False, Short Answer, Essay), Timed Attempts, IndexedDB offline autosave, WebSocket timer/heartbeat, Auto-grading + Manual essay grading.
- Gradebook v1: Weighted categories, grade overview, CSV/Excel export.
- Theming v1: Semantic CSS Design Tokens + Light/Dark mode + Institution branding (logo, primary palette).

### Phase 2 — Collaboration, Scale & Open Standards (Months 6–8)
- Discussion Forums & Realtime Course Announcements/Notifications.
- Attendance Tracking & Activity Completion Rules (prerequisites/conditional access).
- Background Worker Queue (Redis) for bulk grading, bulk CSV user import, and PDF report exports.
- Live Exam Monitoring Dashboard (teacher sees online status, progress, tab-switch flags via WebSocket).
- Integrations: Outbound Event Webhooks, Admin API Keys, **LTI 1.3** Provider/Consumer, H5P/SCORM player (isolated iframe).

### Phase 3 — Third-Party Theme & Plugin Platform (Months 9–12)
- Theme Engine v2: Uploadable `theme.json`/`theme.css` + Dynamic ESM Layout Shell overrides (`LoginShell`, `AppNavbar`, `AppSidebar`).
- Frontend Plugin SDK: Versioned `<ExtensionSlot />` registry & runtime ESM plugin loader.
- Backend Plugin Runtime: Sandboxed hook execution (`wazero` Wasm or `goja` JS) subscribed to `eventbus` events.
- Plugin & Theme Marketplace/Manager UI in Admin Panel.

## 4. Non-Goals (Out of Scope for Year 1)
- 1:1 PHP Moodle `.mbz` backup/restore compatibility (we will build a clean JSON/ZIP course export format instead).
- Built-in video conferencing server (integrate Zoom/Jitsi/BigBlueButton via LTI 1.3 or URL activity).
- Native iOS/Android apps (prioritize responsive PWA first).