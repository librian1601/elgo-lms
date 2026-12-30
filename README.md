# elgo-lms

**A realtime-first, open-source Learning Management System that ships as a single Go binary.**

[![CI](https://github.com/librian1601/elgo-lms/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/librian1601/elgo-lms/actions/workflows/ci.yml)
· Latest release: **v1.8.1**
· License: **[AGPL-3.0](LICENSE)**

`elgo-lms` is a modular-monolith LMS written in **Go** with a **React + Vite + TypeScript** single-page app embedded in the same executable. A production server needs only the binary, **PostgreSQL 16+** and **Redis 7+**: no Node.js runtime, no PHP, no container required. The same binary runs on a school lab PC, scales out behind a load balancer, or runs as stateless pods on **Kubernetes**.

- **One binary, one origin.** REST API, WebSocket hub and SPA are served together; embedded SQL migrations run from the binary (`elgo-lms migrate up`).
- **Built for exam day.** Offline-first exam runner, authoritative server timer, idempotent autosave and live proctoring, load-tested with 1,000 concurrent students ([report](docs/LOADTEST_M4.md)).
- **Guided install.** A browser-based installer at `/install` tests your database, Redis and storage, recommends a deployment profile for your hardware, and switches to live mode without a restart.

---

## Features in v1.8.1

### Teaching and learning
- **16 activity modules** from one backend registry: 10 activities (`assignment`, `quiz`, `forum`, `choice`, `attendance`, `feedback`, `glossary`, `sticky_notes`, `wiki`, `lesson`) and 6 resources (`file`, `page`, `url`, `text_media`, `folder`, `book`).
- **Courses**: nested categories, sections, tags, cover images, course-level upload caps, forced course language, and full-page course settings.
- **Enrolment**: manual, self-enrolment with key, and **cohort sync** (system- or category-scoped cohorts).
- **Course groups and `group_mode`** (`none`, `separate`, `visible`), with round-robin auto-assign and `?group_id=` filters on participants, forums, gradebook, attendance, assignments and quiz results.
- **Activity completion and prerequisites**: manual or automatic rules (view, submit, grade with minimum percentage), cycle-checked prerequisite graphs, learner access guard, and teacher completion reports.
- **Realtime forums** with threaded, sanitized rich-text replies and moderation; **polls** with answer quotas; **attendance** with PIN self-marking.
- **Feedback surveys**, anonymous or named, with response summaries and CSV export; **glossaries** with aliases, search and optional teacher approval.
- **Weighted gradebook** with categories, teacher matrix, student breakdown and CSV export.

### Assessment
- **Question bank** with hierarchical categories, bulk move and rich-text questions (multiple choice, multi-select, true/false, short answer, essay).
- **Import**: Aiken, Blackboard (tab-delimited, pool XML, and ZIP bundles including ExamView exports with embedded images), GIFT, ELGO XML and Moodle XML, Missing Word. Every import runs a dry-run preview first.
- **Export**: ELGO XML (lossless round-trip), GIFT, Aiken, and printable XHTML with or without answers.
- **Four-tab quiz authoring** (quiz, settings, questions, results): fixed and **random slots** drawn per attempt, pages with **repaginate**, teacher **preview mode**, unlimited attempts, and **grading methods** (`highest`, `average`, `first`, `last`).
- **Offline-first exam runner**: answers are queued in IndexedDB, autosaved over WebSocket with HTTP fallback, and reconciled with monotonic sequence numbers; the server owns the timer and force-submits on expiry.
- **Live proctoring**: per-quiz dashboard with multi-node presence, tab-switch and disconnect counters, extend-time and force-submit actions, and an audit log.

### Administration and operations
- **Web installer (`/install`)** protected by a one-time setup token, with three deployment profiles (**Standalone**, **Load Balancer**, **Kubernetes**) and a **host recommendation assistant** that sizes the profile from the host's CPU, memory, disk and expected concurrent exam takers. Cluster profiles produce a shareable `elgo.yaml` or ready-to-apply Kubernetes `ConfigMap` and `Secret`.
- **Cluster topology (`/admin/system`)**: live view of every node or pod, its WebSocket load and status, plus an HA readiness checklist.
- **Kubernetes-ready runtime**: environment-only configuration, `/healthz` liveness and `/readyz` readiness probes, graceful draining (`DRAIN_DELAY`), optional Prometheus `/metrics`, and manifests in [`deploy/k8s/`](deploy/k8s/).
- **Background worker** on Redis Streams with durable job state, retries, dead-lettering and distributed scheduling (CSV user import, cohort sync, orphaned-file cleanup).
- **Storage**: local disk or any S3-compatible service (AWS S3, Cloudflare R2, MinIO, DigitalOcean Spaces).
- **Users**: extended profiles, CSV bulk import with dry-run, forced password change, and email-visibility privacy settings.
- **Theme studio**: institution logo, curated palettes, typography and corner-radius presets with live WCAG AA contrast checks, in light and dark modes.

### Languages
- Built-in **Bahasa Indonesia** and **English**, plus **dynamic language packs** stored in the database: add any BCP-47 language without rebuilding, including right-to-left scripts.
- Export a **full** JSON template or a **delta** of missing keys, translate it with any tool (an AI-ready prompt is provided), and import with `{placeholder}` parity checks.
- Language resolution order: course forced language, then user preference, then site default.

### Security
- Context-based RBAC (`System → Category → Course → Activity`) with Redis-cached capability checks and default-deny routing.
- Argon2id password hashing, short-lived JWT access tokens with rotating refresh tokens and family revocation, and rate limiting on login, enrolment keys and attendance PINs.
- HTML sanitized on write (bluemonday) and on render (DOMPurify); image uploads verified by magic bytes with EXIF/GPS metadata stripped.
- XML imports reject `DOCTYPE`/`ENTITY` (XXE), ZIP imports are guarded against traversal, symlinks and compression bombs.
- Client IPs are taken from forwarding headers only for `TRUSTED_PROXIES`. See [SECURITY.md](SECURITY.md).

---

## Architecture at a glance

| Layer | Technology |
| :--- | :--- |
| Backend | Go, `chi/v5`, `pgx/v5` + `sqlc` (no ORM), `goose` migrations, `coder/websocket`, `log/slog` |
| Frontend | React, Vite, TypeScript (strict), TanStack Query, Zustand, Tailwind CSS with semantic design tokens |
| Data | PostgreSQL 16+ (35 embedded migrations), Redis 7+ (cache, rate limits, pub/sub, streams, presence) |
| API | Contract-first [`api/openapi.yaml`](api/openapi.yaml), generated Go server and TypeScript types |

The backend is split into **21 domain modules** (`iam`, `cohort`, `course`, `activity`, `assignment`, `quiz`, `forum`, `choice`, `attendance`, `feedback`, `glossary`, `stickynotes`, `wiki`, `lesson`, `completion`, `gradebook`, `theme`, `site`, `installer`, `system`, `trash`). Modules own their tables and talk to each other only through Go interfaces and a post-commit event bus. Details: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

---

## Quick start

### Option 1: Release binary and web installer (recommended)

The install scripts [`deploy/install.sh`](deploy/install.sh) (Linux, macOS) and [`deploy/install.ps1`](deploy/install.ps1) (Windows) set up everything, including PostgreSQL, Redis and a service: see [Quick Install](docs/DEPLOYMENT.md#quick-install). To try it by hand, you need an **empty PostgreSQL 16+ database** and **Redis 7+**.

1. Download the archive for your platform (`linux_amd64`, `linux_arm64`, `darwin_amd64` or `darwin_arm64`; on Windows `elgo-lms-windows-amd64.exe`) and `SHA256SUMS.txt` from [GitHub Releases](https://github.com/librian1601/elgo-lms/releases), then verify and unpack it:

   ```bash
   VERSION=v1.8.1
   ARCH=linux_amd64
   sha256sum -c --ignore-missing SHA256SUMS.txt
   tar -xzf "elgo-lms_${VERSION}_${ARCH}.tar.gz"
   cd "elgo-lms_${VERSION}_${ARCH}"
   ./elgo-lms --version
   ```

2. Start the server. Without an `elgo.yaml` it boots in **Setup Mode** and prints a one-time **setup token**:

   ```bash
   ./elgo-lms
   ```

3. Open `http://localhost:8080/install` and complete the five steps: language and token; deployment profile, PostgreSQL, Redis and storage (with the host recommendation assistant); institution and theme; administrator account; review and install. The server writes `elgo.yaml` (mode `0600`) and switches to live mode without a restart.

For HTTPS, systemd, Caddy or Nginx, multi-node load balancing and Kubernetes, follow [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md).

### Option 2: Docker

No prebuilt image is published; build one from the repository [`Dockerfile`](Dockerfile) (multi-stage, non-root, read-only-root friendly):

```bash
git clone https://github.com/librian1601/elgo-lms.git && cd elgo-lms
git checkout v1.8.1
docker build --build-arg VERSION=v1.8.1 -t elgo-lms:v1.8.1 .

docker volume create elgo-lms-data
docker run -d --name elgo-lms -p 8080:8080 \
  -v elgo-lms-data:/var/lib/elgo-lms \
  elgo-lms:v1.8.1
docker logs elgo-lms   # copy the setup token from the banner
```

Then open `http://localhost:8080/install`. The installer saves `elgo.yaml` in the `elgo-lms-data` volume. PostgreSQL and Redis must be reachable from the container (on Docker Desktop, use `host.docker.internal` as the host). To skip the installer, pass `DATABASE_URL`, `REDIS_URL`, `JWT_SECRET` (32+ characters) and `APP_URL` as environment variables and run `docker run --rm ... elgo-lms:v1.8.1 migrate up` once before starting the server.

### Option 3: Local development

Prerequisites:

- **Go 1.27.4+** (see [`backend/go.mod`](backend/go.mod)) and **Node.js 22.12+** with npm
- **PostgreSQL 16+** and **Redis 7+** running locally (DBngin, Homebrew, or native packages)
- Tools on `PATH`: [`sqlc`](https://sqlc.dev), [`oapi-codegen`](https://github.com/oapi-codegen/oapi-codegen), [`goose`](https://github.com/pressly/goose), [`golangci-lint`](https://golangci-lint.run) v2, and optionally [`air`](https://github.com/air-verse/air) for live reload

```bash
cp .env.example .env              # set DATABASE_URL, TEST_DATABASE_URL (ending in _test), REDIS_ADDR
cd frontend && npm ci && cd ..

make migrate-up                   # development database
goose -dir backend/sql/migrations postgres "$TEST_DATABASE_URL" up   # test database
make seed-admin                   # local administrator (see .env.example)

make dev-backend                  # API on http://localhost:8080
make dev-frontend                 # SPA on http://localhost:5173
```

### Make targets

| Command | Description |
| :--- | :--- |
| `make gen` | Regenerate `sqlc` queries, the Go API server (`oapi-codegen`) and TypeScript API types (`openapi-typescript`) |
| `make migrate-up` | Apply pending migrations to `DATABASE_URL` (`migrate-down`, `migrate-status` also available) |
| `make seed-admin` | Create a local development administrator |
| `make lint` | `golangci-lint` (backend) and `oxlint` (frontend) |
| `make test` | `go test -race ./...` and `tsc -b && vite build` |
| `make check` | Full verification gate (`lint` + `test`) |
| `make build-release` | Build `bin/elgo-lms` with the SPA embedded (`-tags embed_ui`) |
| `make loadtest-exam` | Run the exam load test against a throwaway database ([docs/LOADTEST_M4.md](docs/LOADTEST_M4.md)) |

Frontend unit tests run with `cd frontend && npm test`.

---

## Deployment profiles

| Profile | Use it for | Requirements |
| :--- | :--- | :--- |
| **Standalone** | One server or VPS | PostgreSQL, Redis, local disk or S3 storage |
| **Load Balancer** | Two or more servers behind Nginx or HAProxy | Shared PostgreSQL and Redis, S3-compatible storage, `TRUSTED_PROXIES` |
| **Kubernetes** | Autoscaling pods | Shared PostgreSQL and Redis, S3-compatible storage, migration `Job`, `TRUSTED_PROXIES` |

Reference configurations: [`deploy/systemd/`](deploy/systemd/), [`deploy/caddy/`](deploy/caddy/), [`deploy/nginx/`](deploy/nginx/), [`deploy/loadbalancer/`](deploy/loadbalancer/), [`deploy/k8s/`](deploy/k8s/).

---

## Documentation

| Document | Contents |
| :--- | :--- |
| [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md) | Production install, reverse proxies, S3, backup, upgrades, load balancing, Kubernetes |
| [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | Boot modes, module boundaries, realtime engine, frontend structure |
| [docs/LOADTEST_M4.md](docs/LOADTEST_M4.md) | Exam engine load test: method, results, tuning |
| [api/openapi.yaml](api/openapi.yaml) | REST API contract |
| [CONTRIBUTING.md](CONTRIBUTING.md) | Development setup, coding rules and pull request flow |
| [SECURITY.md](SECURITY.md) | Supported versions and how to report a vulnerability |
| [CHANGELOG.md](CHANGELOG.md) | Release history |

---

## Contributing and security

Contributions are welcome: read [CONTRIBUTING.md](CONTRIBUTING.md) before opening a pull request. Please report vulnerabilities privately as described in [SECURITY.md](SECURITY.md), not in public issues.

## License

`elgo-lms` is free software licensed under the **GNU Affero General Public License v3.0 (AGPL-3.0)**. See [LICENSE](LICENSE) for the full text. The application shell and the public home page link back to this source repository ("Powered by elgo-lms · AGPL-3.0").

- **Use and adapt freely:** schools, universities, educators and communities may self-host, use and modify `elgo-lms`.
- **Network copyleft (AGPL-3.0 section 13):** if you modify `elgo-lms` and offer it to users over a network, you must make the complete corresponding source code of your modified version available to those users under the AGPL-3.0.
- **Other licensing:** organizations that need terms without the AGPL-3.0 obligations may contact the repository owner.

Copyright (C) 2026 librian1601
