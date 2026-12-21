# elgo-lms frontend

The React + Vite + TypeScript single-page app of [elgo-lms](../README.md). In production it is embedded in the Go binary (`make build-release`); during development it runs on the Vite dev server.

## Commands

Run from `frontend/` (Node.js 22.12 or newer):

| Command | Description |
| :--- | :--- |
| `npm ci` | Install the locked dependencies |
| `npm run dev` | Dev server on http://localhost:5173 (same as `make dev-frontend`) |
| `npm run build` | Type-check (`tsc -b`) and build into `dist/` |
| `npm run lint` | `oxlint` |
| `npm test` | Unit tests (`node --test` on `src/**/*.test.ts`) |

## Configuration

| Variable | Default | Purpose |
| :--- | :--- | :--- |
| `VITE_API_BASE_URL` | `http://localhost:8080` | API origin. Release builds use `/` (same origin as the binary). |
| `DEV_HOST` | unset | Host the dev server listens on, for example `0.0.0.0` for testing on a phone. |
| `DEV_ALLOWED_HOSTS` | unset | Comma-separated extra host names the dev server accepts. |

Put local values in `frontend/.env.development.local` (ignored by Git).

## Structure

| Path | Contents |
| :--- | :--- |
| `src/api/` | HTTP client, TanStack Query client, generated OpenAPI types (`generated/`, never edited by hand) |
| `src/core/` | Auth, edit mode, i18n and locale files, extension slots, router, theme, setup-mode guard |
| `src/components/` | Shared UI primitives, rich-text editor and layout shells |
| `src/features/` | Feature slices (courses, quizzes, admin, installer, …) |
| `src/styles/tokens.css` | Semantic design tokens for light and dark themes |

Coding rules (strict TypeScript, semantic tokens, translations, extension slots) are in [CONTRIBUTING.md](../CONTRIBUTING.md).
