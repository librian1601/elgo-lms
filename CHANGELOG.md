# Changelog

All notable changes to `elgo-lms` are listed here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow [Semantic Versioning](https://semver.org/). Each version links to its Git tag.

## [Unreleased]

## [2.0.0] - 2026-12-30

The second major version adds interactive content, peer assessment and other activities (21 activities and resources in all), certificates, a calendar and notifications, sign-in with the accounts of an institution, a homepage builder, and installers for Windows and Linux.

**Before you update:** make a backup. The migrations 25 to 46 are applied by the installers and packages; with your own setup, run `elgo-lms migrate up`. If the settings come from environment variables, check that `FRONTEND_ORIGIN` is the public address: `APP_URL` does not replace it.

### Added
- **Native packages and launch kit (`P3-06`):**
  - **Windows setup wizard** `elgo-lms_<version>_windows_amd64_setup.exe`: license, folders, and tasks for the Windows service, the firewall rule, `PATH`, and optionally PostgreSQL 16 and Memurai Developer through `winget`. It updates an existing installation, applies the migrations first, and keeps all data when it is uninstalled.
  - **`.deb` and `.rpm` packages** for `amd64` and `arm64` with a `systemd` service, an example configuration, and updates that apply the migrations before the restart.
  - **Docker Compose** file with PostgreSQL and Redis in `deploy/docker/`.
  - **Public demo** in `deploy/demo/` that deletes and recreates its sample data every six hours, on a network without access to the internet.
  - The release workflow installs, updates and removes the packages and the Windows setup on real systems before it publishes them, and can be started by hand without publishing. `SHA256SUMS.txt` lists every file of a release.
  - [Quickstart](docs/QUICKSTART.md) for administrators and teachers, `THIRD_PARTY_NOTICES.md`, and screenshots that a script can take again.
- **Visual Homepage Builder (`M7-11`):**
  - **Arrange the home page of the portal** under *Site Administration → Appearance → Homepage Builder*, or from Edit Mode on the home page. Sections have one to three columns and one of three surface colors. Sections and widgets move by dragging, with the keyboard or from their menus, also between columns and sections, and can be duplicated, hidden and deleted.
  - **11 widgets:** hero banner, featured courses, portal announcements, academic agenda and term, and institution statistics with live data; rich text with an image, feature cards, CTA banner, FAQ accordion, YouTube or Vimeo video, and spacer with content of your own.
  - **Draft and published version:** visitors see changes only after *Publish*. *Restore Default* brings the built-in home page back, which is also what portals without a layout of their own keep showing. If two people edit at the same time, the second one is told instead of overwriting the first.
  - **Safe by design:** no HTML, CSS or script can be entered. The server checks every field, sanitizes texts, strips uploaded images and accepts videos from YouTube and Vimeo only.
  - Published home pages follow the theme in light and dark mode. Visitors never download the builder.
- **Drag-and-Drop Syllabus (`M7-10`):**
  - **Arrange the syllabus by dragging** in Edit Mode: sections among each other, activities within a section and straight into another one, also an empty or collapsed one. It works with mouse, pen, touch (press the handle briefly, swipes still scroll) and keyboard (`Space` or `Enter`, arrow keys, `Escape`), with announcements for screen readers in Indonesian and English.
  - **The new order shows at once** and is taken back with a message if the server refuses it. Changes made in quick succession are saved one after another.
  - **`⋮` menu on every section and activity** with *Move up*, *Move down* and, for activities, *Move to section…* with a choice of start or end. It replaces the arrow buttons.
  - **`POST /api/v1/activities/{id}/move`** moves an activity of any kind to a position in its own or another section of the course, in one transaction that keeps positions contiguous under concurrent moves.
  - The drag and drop code loads only in Edit Mode. Participants never download it.
- **Operations & Governance (`M7-09`):**
  - **Install scripts:** `install.sh` for Linux (`systemd`) and macOS and `install.ps1` for Windows download a release, verify its SHA-256 checksum and set it up. They install PostgreSQL and Redis with a random database password, or use yours (`--skip-db`, `--skip-redis`). On Linux, `--domain` and `--caddy` add automatic HTTPS. Run again, they upgrade an installation and apply its migrations first. `--dry-run` shows the steps without doing them.
  - **Windows:** releases include `elgo-lms-windows-amd64.exe`, which runs as a native Windows service with a log file in its data directory. Releases now also include macOS on Intel and both install scripts.
  - **`elgo-lms backup` and `elgo-lms restore`:** one archive with `elgo.yaml` (redacted by default, or encrypted with a passphrase), a description of the database, the list of stored files on local disk or S3, and optionally a database dump and the local files. `restore` verifies the whole archive first, shows a plan by default, and never replaces files without `--force` or a database that is not empty.
  - **Admin audit log** at `/admin/audit-logs` for administrators with `system:manage`: changes to roles, accounts, grades, quiz attempts, exams, settings and certificates, with actor, address and details, filters by text, action, resource type and date, and a formula-safe CSV export. PostgreSQL refuses to change or delete entries, and they hold no passwords or secrets.
  - `--data-dir` starts the server in another directory.
- **Dynamic E-Certificates & Public QR Verification (`M7-08`):**
  - **Template editor** in the new *Certificates* tab of a course: place the student name, course title, completion date, final grade, certificate code, QR code and free text on an A4 page by dragging, with the arrow keys or by exact values; set font, size, color and alignment; upload a PNG or JPG background; and download a sample PDF before anything is issued. A ready-made layout is included for landscape and portrait.
  - **Issuing:** automatically when a student completes the course, or by hand for one or many enrolled students. Name, course title, institution, completion date and grade are fixed when the certificate is issued. Certificates can be revoked with a reason and reinstated with the same code.
  - **Optional second page with a grade transcript:** the final grade only, or every grade component with weight, score and percentage, each with a letter and a descriptor from a scale that the teacher can edit per course. Letter and descriptor can also be placed on the first page. Grades are fixed when the certificate is issued, and the public verification page never shows them.
  - **My Certificates** at `/certificates`, linked from the profile menu: every certificate of the signed-in user, with PDF download and verification link. Students are also notified when a certificate is issued.
  - **Public verification** at `/certificates/verify` and `/certificates/verify/{code}`, which the QR code opens without an account. It shows whether the certificate is valid or revoked, the recipient, course, institution and dates, but no account data and no grade, and it is rate-limited per IP.
  - PDFs and QR codes are rendered in Go with embedded fonts, so the single binary needs no browser or LibreOffice.
- **Academic Calendar, Dynamic Term Settings & Notification Center (`M7-07`):**
  - **Dynamic Academic Term (`site_settings`, migration v43):** Admin-configurable Academic Term (name, start/end dates with `end_date >= start_date` validation, active status, and homepage visibility) served via `GET /api/v1/site` and edited in Site Administration → General (`PATCH /api/v1/admin/site`), replacing hardcoded semester labels across the homepage, dashboard, and live theme preview.
  - **Unified Academic Calendar & Personal `.ics` Feed (`modules/calendar`, `/calendar`):** Aggregates assignment due dates, quiz open/close windows, attendance sessions, and portal agenda items across enrolled/managed courses via module ports (zero cross-module SQL), hiding hidden activities and hidden sections from learners. Adds a lazy-loaded `/calendar` page (Month Grid + Agenda List, course & type filters, event details, and live dashboard sidebar calendar/agenda widgets) plus personal SHA-256 hashed `.ics` feed token management (create/rotate/revoke) serving strict RFC 5545 calendars at `GET /api/v1/calendar/feed/{token}.ics`.
  - **Notification Center, Realtime WebSocket Push & Worker Email (`modules/notification`, `/notifications`):** Top-bar notification bell with unread counter (`99+`), dropdown inbox, internal-only link navigation (anti-open-redirect), lazy-loaded `/notifications` inbox & per-category delivery preferences (`assignment`, `quiz`, `grade`, `announcement`, `enrollment`, `system`), live push & cross-tab read sync over `/api/v1/ws/notifications` (single-use ticket + isolated `user:<userID>` room), and asynchronous `notification.send_email` worker jobs via `platform/worker` + `platform/mailer` (graceful no-op when SMTP is disabled).
- **Quiz Item Analysis & Exam Reports (`M7-06`):**
  - **Psychometric Item Analysis (`GET /api/v1/quizzes/{id}/reports/analysis`):** Computes exam summary statistics (mean, median, standard deviation, quartiles P25/P75, duration, combined pass rate), a 10-bucket score distribution histogram, per-subtest (`quiz_sections`) & per-category (`question_categories`) breakdowns, and per-item metrics across all 6 question kinds (facility index, corrected item-total correlation `r_it`, upper-lower 27% discrimination `D27`, option/distractor breakdowns, short-answer top responses, and essay grading stats) with `attempt_scope` (`effective`, `all`, `first`, `last`), strict exclusion of previews and `in_progress` attempts, and zero `NaN`/`Inf` guarantees.
  - **Formula-Safe CSV, 3-Sheet Native XLSX & Pure-Go PDF Exports (`GET /api/v1/quizzes/{id}/reports/export`):** Exports ranked exam results & item analysis as OWASP formula-safe CSV, a 3-worksheet native XLSX workbook (`Ringkasan`, `Hasil Peserta`, `Analisis Butir` via `excelize/v2`), or a clean printable Pure-Go PDF (`fpdf` + Go TrueType fonts, zero Chrome/LibreOffice dependency) with strict download security headers.
  - **Reports & Analysis Tab (`QuizAnalysisTab`):** Lazy-loaded quiz tab for staff (`quiz:grade` / `quiz:manage`) featuring semantic-token summary cards, CSS score histogram, sub-test/category tables, filterable item quality & expandable distractor panel, 60-second delayed blob downloads for CSV/XLSX/PDF, and clean browser print (`@media print`) support.
- **Course Clone, Portable `.elgo` Backup/Restore & Bulk Quiz Attempt Cleanup (`M7-05`):**
  - **Bulk & Single Quiz Attempt Deletion** (`DELETE /api/v1/quizzes/{id}/attempts/{attemptId}` and `POST /api/v1/quizzes/{id}/attempts/bulk-delete`, gated by `quiz:manage` or `quiz:grade`): atomic deletion of attempts, responses, and proctor logs with structured audit logging, `409 active_attempts_present` protection for live attempts (`force_active=true` cleanly terminates active Exam Runner WebSocket sessions via `exam.attempt_deleted`), and post-commit `gradebook` recalculation (`highest`/`average`/`first`/`last`) or full grade removal + `completion` resync with zero cross-module SQL. Quiz Results UI adds row checkboxes, header select-all (`indeterminate`), bulk action bar (`Delete selected (N)`), single-row delete, and an explicit active-attempt confirmation dialog.
  - **Course Clone** (`POST /api/v1/courses/{id}/clone`): duplicates course settings, cover image, live sections, inline `course_media` (rewriting `/api/v1/course-media/...` URLs automatically), hierarchical question bank, all Wave 1–4 activities (including sub-tests, Lesson branch jumps, Workshop rubrics, Database fields, and IMS CP/SCORM/H5P packages), and completion rules/prerequisites into a new course with zero learner data (zero enrolments, submissions, attempts, grades, or course groups).
  - **Portable `.elgo` Backup & Restore** (`POST /api/v1/courses/{id}/backup` and `POST /api/v1/courses/restore`): exports a learner-free self-contained `.elgo` ZIP archive (`manifest.json` v1, `course.json`, `question_bank.json`, `activities.json`, `assets/`) and restores under strict §4.0 ZIP security (anti-traversal, anti-symlink, entry/size/compression-ratio bounds via `io.LimitReader`), `imagecheck` safe-raster + EXIF stripping (rejecting `.svg`), `sanitize.HTML` re-sanitization, M7-03 interactive package revalidation, and atomic rollback cleanup of all newly written storage objects. Accessible from Course Settings, Course Actions, Course Catalog, My Courses, and Admin Categories.
- **Accounts, email and sign-in (`M7-04`):**
  - **Email (SMTP) settings** at `/admin/general/smtp`: server, STARTTLS or TLS, sender, a password that is stored encrypted and never shown again, and a test email that names the step that failed.
  - **Self-registration** at `/register`, off by default: open to everyone or with administrator approval, optionally limited to certain email domains, always with email verification. The settings are at `/admin/people/auth`.
  - **Approval queue** on the user list, with approve, reject (optional reason) and emails to the applicant.
  - **Generated password email notification**: creating a user with *Generate password* and *Email the password to the user* sends temporary credentials through SMTP (`email_notified: true`) while gracefully falling back to one-time manual copy when SMTP is disabled or delivery fails.
  - **Password reset flow** at `/forgot-password` and `/reset-password` (`POST /api/v1/auth/forgot-password` and `/reset-password`): single-use 1-hour SHA-256 hashed tokens delivered via SMTP, per-IP and per-email rate limiting, zero account enumeration, forced-password-change reset, and full revocation of existing refresh tokens.
  - **Sign-in with Google** (OAuth 2 with PKCE and a verified ID token), set up at `/admin/people/auth`. It follows the registration mode: closed admits existing accounts only, open creates accounts, and approval puts them in the queue. Existing accounts are linked by their email address.
  - **Enterprise Auth Providers** at `/admin/people/auth` (**Generic OIDC**, **LDAP / Active Directory**, and **CAS 2.0 / 3.0**): configurable alongside Google OAuth 2 with AES-256-GCM encrypted write-only secrets, live OIDC Discovery/JWKS and LDAP connectivity tests, shared verified account linking and registration-mode provisioning, LDAP injection & empty-password bind protection, XXE-hardened CAS XML ticket validation, local-login / forgot-password isolation for external accounts, and selectable `oidc`/`ldap`/`cas` user auth methods.
  - `API_ORIGIN` (`app.api_origin`): the origin at which browsers reach the API, when it differs from `FRONTEND_ORIGIN`. Google's redirect URI is built from it.
  - **Admin-editable Legal Pages** (`/privacy`, `/terms`, and Site Administration → General → **Legal Pages** at `/admin/general/legal`): bilingual (`id`/`en`) rich-text Privacy Policy and Terms of Service sanitized server-side via `bluemonday` and linked from public footers, sign-in, and registration screens.
  - **Playwright Frontend E2E QA Suite** (`make test-e2e` and CI `e2e` job): runs end-to-end Chromium specs (`frontend/e2e/`) against the embedded-UI release binary (`./bin/elgo-lms`) on an isolated `elgo_lms_e2e` database and Redis DB 14 covering public legal pages + forced password change, CSV bulk user import, Edit Mode + Activity Chooser course authoring, and timed exam offline IndexedDB resilience + realtime Live Proctoring + Gradebook sync.
- **Interactive content (`M7-03`):**
  - **SCORM Package** activity: upload a SCORM 1.2 or 2004 `.zip` and take it in the course, with the version detected from the package, a list of its modules, full screen, and progress that is saved while the content runs and resumed later. Teachers set the maximum and passing score, an attempt limit and a time window, preview the package without leaving a trace, and follow an attempt report with a formula-safe CSV export. The highest, latest or average score goes to the gradebook, and completion follows the status of the content. Packages pass the same checks and run in the same sandbox as IMS content packages.
  - **H5P Content** activity: upload an `.h5p` file, such as a quiz, an interactive video or flashcards, and play it in the course. The player is built in and needs no other server. Status, best score, time spent and number of interactions of each participant are recorded while they work, count toward completion, and appear in a participant report with a formula-safe CSV export. Teachers preview the content without leaving a trace, replace it without losing results, and can set a time window. Files are checked like the other packages, including missing and circular libraries, and content runs in the same sandbox. Videos from YouTube and media of other sites are not loaded.
  - **IMS Content Package** resource: upload a `.zip` with an `imsmanifest.xml` and read it page by page, with a multi-level table of contents, reading progress, previous and next, and full screen. A package can be replaced, and completion can require every page to be opened. Packages are checked for unsafe paths, links, file types, archive bombs and XML entities, and their pages run in a sandbox at `/pkg/`, without access to accounts or the network.
  - `Content-Security-Policy: frame-src` on the pages of the web interface admits frames of the portal itself and the two video players of the Homepage Builder. Neither a script nor a link in a package can take its frame to another site.
- **Lesson, Workshop and Database (`M7-02`):**
  - **Lesson** activity: content and question pages whose buttons and answers lead to the next page, back, to any chosen page or to the end, with feedback per answer, limited or unlimited attempts, a time window, optional review, an attempt report and a formula-safe CSV export. The highest, latest or average score goes to the gradebook.
  - **Workshop** activity: five-phase peer assessment workflow (`Setup`, `Submission`, `Peer Assessment`, `Grading Evaluation`, `Closed`) with weighted rubrics, balanced auto-allocation and manual pairing (preventing self-review), optional anonymous peer review, teacher overrides, formula-safe CSV export, and two separate gradebook items (submission grade and assessment grade).
  - **Database** activity: teacher-defined dynamic field schemas (10 field types including sanitized rich text, strict HTTP/HTTPS URLs, course-capped files, and safe-raster EXIF-stripped images), searchable/filterable/sortable list and single-entry views, optional instructor approval workflow, formula-safe dynamic CSV export, and Recycle Bin + orphan storage cleanup integration.
- **Feedback, Glossary, Sticky Notes and Wiki (`M7-01`):**
  - **Feedback** activity: surveys with single and multiple choice, rating, text and label questions, an open/close window, one or several responses per participant, a response summary that can be shared with participants, and a formula-safe CSV export. Anonymous surveys do not store names or accounts with the answers.
  - **Glossary** activity: rich-text entries with aliases, search over concepts, aliases and definitions, A–Z filters, entries by participants, and optional teacher approval.
  - **Sticky Notes** activity: multi-column collaborative board with semantic column tones, per-participant note caps, card moves, voting, anonymous authors, and board locking.
  - **Wiki** activity: collaborative rich-text pages with automatic home page creation, version history, optimistic-concurrency conflict detection (`409`), non-destructive revert, and page/wiki locking.
- `CONTRIBUTING.md`, `SECURITY.md`, this changelog, GitHub issue forms and a pull request template.
- `.dockerignore`, so host `node_modules`, build output, local uploads and secrets stay out of Docker builds.
- `engines.node` (`>=22.12.0`) in `frontend/package.json`, matching CI and the Dockerfile.

### Changed
- README rewritten for version 2.0, with all ways to install, screenshots and measurements.
- Kubernetes manifests and the deployment guide use a placeholder registry image, since no prebuilt image is published.
- `frontend/package-lock.json` resolves every package from the public npm registry.
- `api/openapi.yaml` reports API version `1.9.0`; users carry `email_verified` and `approval_status`, and `email`, `oauth2`, `oidc`, `ldap`, and `cas` are valid `auth_method` values.
- `frontend/README.md` describes the frontend instead of the Vite template.
- `.gitignore` also ignores `deploy/k8s/secret.yaml` and `deploy/k8s/configmap.yaml` copied from the example templates.

### Fixed
- `.env.example` and the README said that `APP_URL` replaces `FRONTEND_ORIGIN`. It does not, and without `FRONTEND_ORIGIN` live exams and notifications could not connect. Both now say so.
- `api/openapi.yaml` again defines 22 schemas for user imports, roles, categories and courses that had been lost from it, so `make gen` works.
- Automatic activity completion is no longer lost when two events of the same learner arrive at once, such as a SCORM package that is completed and graded together. Leaving the page right after completing an activity no longer loses the completion either.
- Creating or updating a lesson with an empty opening or closing time works. The form failed before it sent anything.
- A date that cannot be read, such as one with a five-digit year, is reported on its own field in activity and quiz forms.
- Forms no longer blame the connection for an error inside the app itself.
- Background worker jobs running longer than the initial visibility lease now automatically renew their lease while active and fence completion/failure updates with an attempt token (Redis + PostgreSQL), preventing duplicate concurrent execution of long-running imports while preserving at-least-once reclaim on worker crash.
- Blackboard and ExamView imports read each question's **points** and **explanation**, including explanations that are only an image. Both were lost before, so every question was worth 1 point. The import preview and result now show them.
- Anonymous visits to public query-backed routes such as `/privacy` and `/terms` no longer have their initial requests cancelled when cold-boot session refresh returns `401`.
- Signing in with an account requiring a forced password change (`force_password_change = true`) now redirects cleanly to `/account/change-password` without racing `/dashboard`.

## [1.8.1] - 2026-12-20

### Added
- Quiz **grading methods**: `highest` (default), `average`, `first` or `last` graded attempt, applied to the gradebook and completion; changing the method re-grades existing participants. `max_attempts = 0` allows unlimited attempts.
- Standalone exam-style **question preview** page.
- Question picker: **show all** (up to 500 questions) and **check all**.
- Rich-text (WYSIWYG) editing of quiz instructions and multiple-choice options, sanitized on save.

## [1.8.0] - 2026-12-20

### Added
- **Dynamic language packs**: add any BCP-47 language from the admin area without rebuilding, with right-to-left support, ETag-cached bundles, and enable, disable, replace or merge actions.
- Language pack **full and delta JSON export**, an AI-ready translation prompt, and `{placeholder}` validation on import.
- **Four-tab quiz authoring** (quiz, settings, questions, results), teacher **preview mode**, **repaginate**, and **random question slots** drawn from a category per attempt.
- Paged exam runner for quizzes that span several pages.

### Fixed
- Blackboard and ExamView ZIP imports keep embedded images as course media and render rich option text.

## [1.7.0] - 2026-12-20

### Added
- **Course groups** with even round-robin auto-assign and `group_mode` (`none`, `separate`, `visible`) enforced in participants and forums, plus group filters for the gradebook, attendance, assignments and quiz results.
- EXIF and GPS metadata stripping on every image upload.
- User preferred language applied across the interface.
- elgo-lms brand icon and favicon.
- Optional `DEV_HOST` and `DEV_ALLOWED_HOSTS` for the Vite development server.

### Changed
- Mobile navigation controls consolidated into a slide-over drawer; the desktop theme toggle moved into the profile menu.

### Fixed
- Intermittent failure in the realtime connection reaper test.

## [1.6.0] - 2026-12-14

### Added
- **Question bank categories** with bulk move, safe non-cascading deletion and rich-text questions.
- **Multi-format question import and export**: Aiken, Blackboard, GIFT, ELGO XML and Moodle XML, Missing Word, and printable XHTML, with a dry-run preview before every import.
- **Activity completion** rules, **prerequisites** with cycle detection and a learner access guard, and teacher completion reports.
- **Background worker** on Redis Streams for CSV user import, cohort sync and orphaned-file cleanup.
- **Live exam proctoring**: dashboard, multi-node presence, extend-time and force-submit actions with an audit log.
- **Kubernetes and HA readiness**: `/healthz` and `/readyz` probes, graceful draining, Redis cluster heartbeats, `elgo-lms migrate` subcommand, optional Prometheus metrics, the `/admin/system` cluster view, and manifests in `deploy/k8s/` and `deploy/loadbalancer/`.
- Web installer **deployment profiles** (Standalone, Load Balancer, Kubernetes) with a host recommendation assistant and beginner guides.

## [1.5.0] - 2026-12-13

### Added
- Course authoring: cover images, tags, course format, appearance, upload limits, completion and group settings.
- **Activity registry** with 11 modules, personal starred modules and an activity chooser.
- Resources: text and media blocks, folders with ZIP download, and books with chapters; safe inline course images.
- **Realtime forums** and dynamic home-page announcements and agenda.
- **Choice** (polls) and **attendance** activities.

### Changed
- WebSocket connection quotas are isolated per feature (exam, forum, proctoring); forum posting and attendance self-marking are rate limited.

## [1.4.0] - 2026-12-13

### Added
- Rich-text editor with server-side HTML sanitization.
- Global edit mode for course pages.
- Extended user profiles, avatars, self-service profile page and forced password change.
- **CSV bulk user import** with dry-run preview and one-time credential export.
- **Cohorts**, cohort sync enrolment, CSV cohort import and candidate search.

## [1.3.0] - 2026-12-12

### Added
- Licensed under **AGPL-3.0**, with a source code link in the web interface.
- `TRUSTED_PROXIES` for real client IPs behind reverse proxies.
- **S3-compatible storage** driver, configurable from the web installer.
- GitHub Actions CI and release workflows (cross-compiled archives with `SHA256SUMS.txt`), systemd, Caddy and Nginx templates, and a production deployment guide.

### Fixed
- Slow WebSocket consumers are disconnected immediately instead of lingering.

## [1.2.0] - 2026-12-12

### Added
- **Web installer** at `/install` with two-phase boot (Setup Mode, then Live Mode without a restart) and embedded migrations.
- Single-binary release build with the web interface embedded (`make build-release`).

### Changed
- Create and edit forms moved from dialogs to dedicated pages with unsaved-changes protection.

## [1.1.0] - 2026-12-11

### Added
- Refreshed campus interface: semantic design tokens, top navigation bar, contextual sidebar, administration hub, course covers and a dashboard.
- Interface translations in Bahasa Indonesia and English, with the site language managed from Site Administration.
- Lazy-loaded routes.

## [1.0.0] - 2026-12-09

First stable release.

### Added
- Identity and **context-based RBAC** (`System → Category → Course → Activity`) with Argon2id passwords, JWT access tokens and rotating refresh tokens.
- Course categories, courses, sections, and manual and key-based self-enrolment.
- File resources with signed download URLs, Markdown pages and **assignments** with grading.
- **Realtime exam engine**: question bank, offline-first exam runner, WebSocket timer and autosave, auto-grading, essay grading and an expiry sweeper, load-tested with 1,000 concurrent students.
- **Weighted gradebook** with CSV export, and theme customization.
- Login and enrolment rate limiting.

Pre-release development versions `0.1.0` to `0.5.0` are tagged in Git and are not listed here.

[Unreleased]: https://github.com/librian1601/elgo-lms/compare/v2.0.0...HEAD
[2.0.0]: https://github.com/librian1601/elgo-lms/compare/v1.8.1...v2.0.0
[1.8.1]: https://github.com/librian1601/elgo-lms/compare/v1.8.0...v1.8.1
[1.8.0]: https://github.com/librian1601/elgo-lms/compare/v1.7.0...v1.8.0
[1.7.0]: https://github.com/librian1601/elgo-lms/compare/v1.6.0...v1.7.0
[1.6.0]: https://github.com/librian1601/elgo-lms/compare/v1.5.0...v1.6.0
[1.5.0]: https://github.com/librian1601/elgo-lms/compare/v1.4.0...v1.5.0
[1.4.0]: https://github.com/librian1601/elgo-lms/compare/v1.3.0...v1.4.0
[1.3.0]: https://github.com/librian1601/elgo-lms/compare/v1.2.0-web-installer...v1.3.0
[1.2.0]: https://github.com/librian1601/elgo-lms/compare/v1.1.0-ui-refresh...v1.2.0-web-installer
[1.1.0]: https://github.com/librian1601/elgo-lms/compare/v1.0.0-phase1...v1.1.0-ui-refresh
[1.0.0]: https://github.com/librian1601/elgo-lms/releases/tag/v1.0.0-phase1
