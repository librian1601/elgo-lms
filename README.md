# elgo-lms

**An open-source Learning Management System in one program: courses, live exams that survive a lost connection, and certificates anyone can verify.**

[![CI](https://github.com/librian1601/elgo-lms/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/librian1601/elgo-lms/actions/workflows/ci.yml)
· [Releases](https://github.com/librian1601/elgo-lms/releases)
· License: **[AGPL-3.0](LICENSE)**

![Home page of a portal, built with the Homepage Builder](docs/screenshots/homepage.png)

- **One program to install.** The Go server contains the React web interface and the database migrations. It needs PostgreSQL 16+ and Redis 7+, and no Node.js, PHP or container.
- **Made for exam day.** Answers are saved on the student's device first and sent when the connection is back. The server keeps the time, and teachers watch progress live. In the [load test](docs/LOADTEST_M4.md), 1,000 students took the same exam at once and no answer was lost.
- **From one computer to a cluster.** The same program runs on a school PC, on several servers behind a load balancer, or on Kubernetes.
- **Free software** under the AGPL-3.0: use it, study it, change it and share it.

## Install

You need a 64-bit computer. Every way ends at the web installer, `http://localhost:8080/install`, which tests your database, Redis and storage, and creates the administrator account.

| System | How | PostgreSQL and Redis |
| :--- | :--- | :--- |
| **Windows 10/11, Server** | Setup wizard: `elgo-lms_<version>_windows_amd64_setup.exe` | Optional tasks of the wizard |
| **Ubuntu, Debian** | `sudo apt install ./elgo-lms_<version>_linux_amd64.deb` | Installed as recommended packages¹ |
| **RHEL, Rocky, AlmaLinux** | `sudo dnf install ./elgo-lms_<version>_linux_amd64.rpm` | Install them first¹ |
| **Linux, one command** | [`install.sh`](deploy/install.sh), see below | Installed for you, with optional HTTPS |
| **macOS, one command** | [`install.sh`](deploy/install.sh), see below | Installed with Homebrew |
| **Windows, one command** | [`install.ps1`](deploy/install.ps1), see below | Installed with `winget` |
| **Docker Compose** | [`deploy/docker/`](deploy/docker/), builds the image from this repository | Included |

¹ The package does not create a database, and some distributions only have older versions of PostgreSQL or Redis. See [Linux packages](docs/DEPLOYMENT.md#linux-packages-deb-and-rpm).

Download the files from [Releases](https://github.com/librian1601/elgo-lms/releases) and compare them with `SHA256SUMS.txt`. Linux packages also exist for `arm64`.

**Linux and macOS** (on macOS without `sudo`):

```bash
curl -fsSL https://github.com/librian1601/elgo-lms/releases/latest/download/install.sh | sudo bash
```

**Windows**, in PowerShell as administrator:

```powershell
irm https://github.com/librian1601/elgo-lms/releases/latest/download/install.ps1 | iex
```

**Docker Compose:**

```bash
git clone https://github.com/librian1601/elgo-lms.git && cd elgo-lms/deploy/docker
cp .env.example .env                   # then set POSTGRES_PASSWORD
docker compose up -d --build
docker compose logs app                # shows the setup token
```

Then read the [Quickstart](docs/QUICKSTART.md) for the first day as administrator or teacher, and the [deployment guide](docs/DEPLOYMENT.md) for HTTPS, backups and upgrades. To set up a public demo that resets itself, see [`deploy/demo/`](deploy/demo/).

## What is new in 2.0

- **21 activities and resources**, now with **SCORM 1.2 and 2004**, **H5P** with a built-in player, **IMS Content Packages**, **Lesson**, **Workshop** (peer assessment), **Database**, Wiki, Glossary, Feedback and Sticky Notes.
- **Exam reports:** item analysis with difficulty and discrimination, results by section for selection tests such as CPNS, weighted answers, and export to CSV, XLSX and PDF.
- **E-certificates:** a drag-and-drop template editor, automatic issuing, an optional second page with a grade transcript, and public verification by QR code. PDFs are made in Go, without a browser.
- **Homepage Builder:** arrange the public home page from 11 widgets, with draft, preview and publish.
- **Drag-and-drop syllabus** with mouse, touch and keyboard.
- **Academic calendar** with a personal `.ics` feed, academic terms, and a **notification center** (in the portal, live, and by email).
- **Sign-in** with Google, generic OpenID Connect, LDAP / Active Directory and CAS, and self-registration with approval.
- **Operations:** `elgo-lms backup` and `restore`, an audit log that the database refuses to change, course clone and portable course archives.
- **Installers** for Windows, Debian and Ubuntu, and RHEL and its relatives.

The [changelog](CHANGELOG.md) has the details.

## Screenshots

| | |
| :---: | :---: |
| ![A course with its sections and activities](docs/screenshots/course-syllabus.png) | ![Live proctoring of a running exam, dark mode](docs/screenshots/live-proctoring.png) |
| Course and syllabus | Live proctoring (dark mode) |
| ![Gradebook with weighted final grades](docs/screenshots/gradebook.png) | ![Homepage Builder in site administration, dark mode](docs/screenshots/homepage-builder.png) |
| Gradebook | Site administration: Homepage Builder (dark mode) |

The pictures show the sample data of the demo. [`scripts/capture-screenshots.mjs`](scripts/capture-screenshots.mjs) takes them again.

## Features

**Teaching.** 14 activities (assignment, quiz, forum, choice, attendance, feedback, glossary, sticky notes, wiki, lesson, workshop, database, SCORM, H5P) and 7 resources (file, page, link, text and media, folder, book, IMS content package). Categories, sections, groups, cohorts, completion rules, prerequisites, and a weighted gradebook.

**Assessment.** A question bank with six question types and random questions. Import from Aiken, GIFT, Blackboard and ExamView, Moodle XML and Missing Word, always with a preview first. A full-screen exam mode, time extensions and forced submission during the exam.

**Administration.** A theme studio with contrast checks and dark mode, bulk user import from CSV, roles at site, category, course and activity level, legal pages, trash, and a view of all servers of a cluster.

**Languages.** Indonesian and English are built in. Others can be added as language packs without rebuilding, including right-to-left scripts.

**Storage.** Local disk, or any S3-compatible service.

## Architecture and measurements

| Layer | Technology |
| :--- | :--- |
| Server | Go, `chi`, `pgx` + `sqlc` (no ORM), `goose` migrations, WebSocket, `log/slog` |
| Web interface | React, Vite, strict TypeScript, TanStack Query, Zustand, Tailwind CSS with semantic design tokens |
| Data | PostgreSQL 16+ (46 embedded migrations), Redis 7+ (cache, rate limits, pub/sub, job queue) |
| API | Contract first: [`api/openapi.yaml`](api/openapi.yaml) generates the Go server interface and the TypeScript types |

The server is a **modular monolith** of 31 domain modules. Each owns its tables, and modules talk to each other only through Go interfaces and events that are published after the transaction. [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) explains the design.

**Load test of the exam engine:** 1,000 students start, save and submit the same exam at the same moment. The load generator, server, PostgreSQL and Redis shared one MacBook Air (Apple M2, 16 GB):

| Phase | Requests | Median | 95th percentile |
| :--- | ---: | ---: | ---: |
| Start the exam | 1,000 | 367 ms | 431 ms |
| Save answers over HTTP (10 per request) | 3,000 | 126 ms | 247 ms |
| Save one answer over WebSocket | 18,184 | 39 ms | 133 ms |
| Submit | 1,000 | 483 ms | 501 ms |

There were no errors or timeouts, all 10,000 answers were stored and graded correctly, and the server used at most 178 MiB of memory. The test was made on 2026-12-09 with the exam engine of version 1.0. Method, other runs and limits are in [docs/LOADTEST_M4.md](docs/LOADTEST_M4.md); `make loadtest-exam` repeats it on your hardware.

**Size:** the Linux program with the web interface is 64 MB (`amd64`) or 58 MB (`arm64`), and the `.deb` and `.rpm` packages are 20 to 23 MB.

## Development

You need Go 1.27.4+, Node.js 22.12+, PostgreSQL 16+ and Redis 7+, but no Docker. [CONTRIBUTING.md](CONTRIBUTING.md) lists the other tools and the rules for changes.

```bash
cp .env.example .env              # set DATABASE_URL, TEST_DATABASE_URL (ending in _test), REDIS_ADDR
cd frontend && npm ci && cd ..

make migrate-up                   # development database
make seed-admin                   # local administrator, see .env.example
make dev-backend                  # API on http://localhost:8080
make dev-frontend                 # web interface on http://localhost:5173
```

| Command | What it does |
| :--- | :--- |
| `make gen` | Generates code from the SQL queries and `api/openapi.yaml` |
| `make check` | All linters and tests: run it before every pull request |
| `make test-e2e` | Browser tests with Playwright against the release program |
| `make build-release` | Builds `bin/elgo-lms` with the web interface |
| `make loadtest-exam` | Load test against a throwaway database |

## Documentation

| Document | Contents |
| :--- | :--- |
| [Quickstart](docs/QUICKSTART.md) | The first day as administrator and as teacher |
| [Deployment guide](docs/DEPLOYMENT.md) | Installers, HTTPS, S3, backup, upgrades, load balancing, Kubernetes |
| [Architecture](docs/ARCHITECTURE.md) | Modules, boot modes, realtime engine, frontend |
| [Load test](docs/LOADTEST_M4.md) | Method, results and tuning |
| [Public demo](deploy/demo/README.md) | A demo that resets itself |
| [Contributing](CONTRIBUTING.md) · [Security](SECURITY.md) · [Changelog](CHANGELOG.md) | Taking part, reporting vulnerabilities, release history |

## License

`elgo-lms` is free software under the **GNU Affero General Public License v3.0**; see [LICENSE](LICENSE). You may use, study, change and share it. If you change it and let others use it over a network, you have to offer them the source code of your version (section 13).

The program includes components of others, such as the H5P player and fonts, under their own licenses: see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md). Organizations that need other terms may contact the repository owner.

Copyright (C) 2026 librian1601
