# STYLE_TS.md — Frontend React & TypeScript Standards

## 1. Toolchain & Strictness
- **Runtime/Bundler:** React + Vite + TypeScript `5.8.x` (`strict: true`, `noUncheckedIndexedAccess: true`).
- **Linter:** `oxlint` (run via `npm run lint`). Zero warnings/errors allowed before committing.
- **Package Manager:** `npm`.

## 2. Folder Organization (`frontend/src/`)
- `api/` — API client wrapper and `generated/schema.d.ts` (auto-generated via `openapi-typescript`; NEVER edit manually).
- `core/` — Cross-cutting app primitives: `auth/`, `theme/`, `plugins/` (`ExtensionSlot`), `router/`, `realtime/` (WebSocket client).
- `components/ui/` — Reusable headless/styled UI primitives (Button, Input, Modal, Table, Badge).
- `features/<domain>/` — Self-contained domain slices (`iam/`, `courses/`, `quiz/`, `gradebook/`) containing their own `api.ts`, `hooks/`, `components/`, and `pages/`.
- `styles/tokens.css` — Single source of truth for CSS Custom Properties.

## 3. TypeScript Rules
- NEVER use `any`. Use `unknown` with explicit narrowing or Zod schemas for untrusted runtime inputs (e.g., WebSocket messages, IndexedDB payloads, plugin manifests).
- Always import request/response DTO types from `src/api/generated/schema.d.ts`—NEVER duplicate backend API interfaces by hand.
- Prefer `type` for data shapes/unions and `interface` for extensible contracts (like Plugin SDK interfaces).

## 4. Styling & Theming (Mandatory for 3rd-Party Themes)
- Use Tailwind CSS utilities mapped to semantic CSS Custom Properties (`--color-bg`, `--color-surface`, `--color-text`, `--color-primary`, `--color-danger`, `--radius-md`).
- **FORBIDDEN:** Hardcoding hex/rgb colors or raw Tailwind palette classes (e.g., `bg-blue-600`, `#1d4ed8`) for brand/layout surfaces in feature components. Always use semantic tokens (e.g., `bg-primary`, `bg-surface`, `text-foreground`).

## 5. Data Fetching & State Management
- **Server State:** TanStack Query (`useQuery`, `useMutation`). Never store API response lists inside global React Context or Redux.
- **Client UI State:** Local `useState` first; lightweight store (`zustand`) only for genuinely global client state (auth session, active theme, sidebar collapse).
- **Offline Exam State:** Persist draft quiz answers in IndexedDB (`idb`) before dispatching network sync.

## 6. Extensibility Readiness
- Wrap key layout regions (sidebar items, course navigation tabs, dashboard widgets) with `<ExtensionSlot name="..." context={...} />` so future 3rd-party plugins can inject UI cleanly without modifying core pages.