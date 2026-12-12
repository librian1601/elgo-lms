# elgo-lms

**elgo-lms** is a realtime-first, high-concurrency open-source Learning Management System built as a modular monolith in **Go** and **React + TypeScript**. It compiles into a single self-contained binary with the web interface embedded—requiring only PostgreSQL and Redis in production, with no Docker or Node.js runtime needed on your server.

## Key Features (Phase 1)

- **Warm Studio Campus UI:** Calm, accessible editorial interface built on semantic CSS design tokens with Light and Dark modes.
- **Context-Based RBAC & Security:** Hierarchical permissions (`System -> Category -> Course -> Activity`), Argon2id password hashing, JWT access/refresh rotation, Redis permission caching, rate limiting, and anti-spoofing `TRUSTED_PROXIES` support.
- **Courses, Activities & Assignments:** Nested category trees, structured course sections, manual and key-based self-enrolment, Markdown pages, signed file resources, file/text assignment submissions, late tracking, and teacher grading.
- **Offline-Resilient Realtime Exam Engine:** Question bank (MCQ, multi-select, true/false, short answer, essay), IndexedDB local draft queue, debounced autosave, WebSocket timer heartbeats backed by Redis Pub/Sub, objective auto-grading, and manual essay grading.
- **Weighted Gradebook:** Configurable weighted categories, student grade breakdown, teacher grade matrix, and CSV export.
- **Theme Studio & Admin-Managed i18n:** Curated academic palettes, typography and corner-radius presets, institution logo upload, live WCAG AA contrast checks, and site-wide Bahasa Indonesia (`id`) / English (`en`) switching.
- **Moodle-Style Web Installer (`/install`):** First-boot Setup Mode protected by a one-time setup token, live PostgreSQL/Redis/Storage probes, automatic embedded migrations, atomic `elgo.yaml` (`0600`) generation, and zero-restart switch to Live Mode.
- **Flexible Object Storage:** Local disk storage out of the box or S3-compatible object storage (AWS S3, Cloudflare R2, MinIO, DigitalOcean Spaces) with SigV4 presigned downloads.

## Quickstart (Single Binary + Web Installer)

The fastest way to run `elgo-lms` on Linux or macOS is with a prebuilt release binary (requires an empty **PostgreSQL 16+** database and **Redis 7+**):

1. Download the archive for your platform (`linux_amd64`, `linux_arm64`, or `darwin_arm64`) and `SHA256SUMS.txt` from **GitHub Releases**, then verify the checksum:

   ```bash
   sha256sum -c --ignore-missing SHA256SUMS.txt
   tar -xzf elgo-lms_vX.Y.Z_linux_amd64.tar.gz
   cd elgo-lms_vX.Y.Z_linux_amd64
   ./elgo-lms --version
   ```

2. Start the server (without `elgo.yaml`, it automatically boots in **Setup Mode**):

   ```bash
   ./elgo-lms
   ```

3. Copy the one-time **Setup token** printed in the terminal banner, open `http://localhost:8080/install` in your browser, and complete the 5-step wizard:
   - Choose the portal language and verify the Setup Token.
   - Connect and test PostgreSQL, Redis, and Storage (Local disk or S3-compatible).
   - Set your institution identity, optional logo, and starting theme preset.
   - Create the primary System Administrator account (`admin`).
   - Review and click **Install elgo-lms**—the server switches straight to Live Mode without a restart.

For production Linux deployments with `systemd`, Caddy, or Nginx, see **[docs/DEPLOYMENT.md](docs/DEPLOYMENT.md)**.

## Local Development

### Prerequisites

- **Go** `1.27+` (see `backend/go.mod`)
- **Node.js** `22 LTS` & `npm`
- **PostgreSQL** `16+` and **Redis** `7+` running locally (e.g., via DBngin, Homebrew, or native packages)
- **Tooling** for code generation and migrations: `sqlc`, `oapi-codegen`, `goose`, `golangci-lint`

### Setup & Commands

1. Copy `.env.example` to `.env` and fill in your local `DATABASE_URL`, `TEST_DATABASE_URL` (database name ending in `_test`), and `REDIS_ADDR`:

   ```bash
   cp .env.example .env
   ```

2. Apply SQL migrations to both your development and test databases:

   ```bash
   make migrate-up
   goose -dir backend/sql/migrations postgres "$TEST_DATABASE_URL" up
   ```

3. Run the backend and frontend dev servers in separate terminals:

   ```bash
   make dev-backend    # Go API on http://localhost:8080 (with air live reload)
   make dev-frontend   # Vite SPA on http://localhost:5173
   ```

### Useful `Makefile` Targets

| Command | Description |
| :--- | :--- |
| `make gen` | Regenerate `sqlc`, OpenAPI Go servers (`oapi-codegen`), and TypeScript schema (`openapi-typescript`) |
| `make migrate-up` | Apply pending `goose` SQL migrations to `DATABASE_URL` |
| `make seed-admin` | Seed a local development System Administrator account |
| `make lint` | Run `golangci-lint` (backend) and `oxlint` (frontend) |
| `make test` | Run `go test -race ./...` and `tsc -b && vite build` |
| `make check` | Mandatory verification gate (`lint` + `test`) |
| `make build-release` | Build the production single binary `bin/elgo-lms` with the SPA embedded (`-tags embed_ui`) |

## Documentation

- [Production Deployment Guide (Ubuntu/Debian, systemd, Caddy/Nginx, S3, Backup & Upgrade)](docs/DEPLOYMENT.md)
- [System Architecture & Module Boundaries](docs/ARCHITECTURE.md)
- [Product Specification](docs/PROJECT_SPEC.md)
- [Realtime Exam Load Test Report](docs/LOADTEST_M4.md)

## License

`elgo-lms` is open-source software licensed under the **GNU Affero General Public License v3.0 (AGPL-3.0)** — see the [LICENSE](./LICENSE) file for the full text.

- **Free to use and adapt:** Schools, universities, educators, and communities are free to self-host, use, and modify `elgo-lms`.
- **Network copyleft (AGPL-3.0 Section 13):** If you modify `elgo-lms` and run it as a network service (such as a web portal or SaaS), you must make the complete corresponding source code of your modifications available to users under the AGPL-3.0 license.
- **Commercial / closed white-label licensing:** Organizations that require a proprietary or closed-source white-label license without AGPL-3.0 copyleft obligations may contact the repository owner.

Copyright (C) 2026 librian1601
