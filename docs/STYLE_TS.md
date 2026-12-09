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

## 7. Visual Design Language: "Warm Studio Campus" (Editorial Academic)
All Core UI and default theme tokens MUST follow the **Warm Studio Campus** aesthetic—an evolution of Paper & Ink that stays calm, warm, editorial, and free of generic dark-navy "AI slop", while giving cards, popovers, and activity surfaces gentle tactile depth.

### Theme Defaults & Palette Tokens (`src/styles/tokens.css`)
- **Light Mode is the Default (Distinct Canvas vs. Crisp Card Surface):**
  - `--color-bg`: Warm studio parchment (`#F5F3EE`) — clearly separated from card surfaces
  - `--color-surface`: Pure crisp studio card (`#FFFFFF`)
  - `--color-surface-muted`: Warm stone (`#ECE9E1`)
  - `--color-border`: Hairline warm gray (`#E2DFD7`)
  - `--color-text`: Deep ink (`#1C1B18`)
  - `--color-text-muted`: Muted graphite (`#62605B`)
  - `--color-primary`: Restrained academic deep forest (`#1F4E46`, hover `#183D37`) with `#FAF9F6` foreground
  - `--color-accent`: Warm campus amber/ochre (`#D97736`, soft `#FBF0E6`, foreground `#8F4716`, contrast `#1C1B18`)
  - Semantic status colors (`success`, `warning`, `danger`) MUST be earthy and legible, never neon.
- **Dark Mode (Warm Charcoal, NEVER Navy/Slate Blue):**
  - `--color-bg`: `#131311`, `--color-surface`: `#1E1E1B`, `--color-surface-muted`: `#272723`, `--color-border`: `#33332E`, `--color-text`: `#F1EFEA`, `--color-primary`: `#4F9A8B`, `--color-accent`: `#E5945A` (soft `#2E231B`).
- **Tactile Elevations & Motion:**
  - `--shadow-card`, `--shadow-card-hover`, `--shadow-popover` (soft warm ink shadows in Light; subtle deep grounding shadows in Dark; zero colored glow).
  - `--transition-fast` (`140ms`) and `--transition-base` (`220ms`) with `cubic-bezier(0.2, 0, 0, 1)`; always respect `prefers-reduced-motion` and never animate `transition: all`.
- **Activity Soft Tints (Light & Dark, WCAG AA):**
  - `--color-activity-page-bg` / `--color-activity-page-fg`
  - `--color-activity-resource-bg` / `--color-activity-resource-fg`
  - `--color-activity-assignment-bg` / `--color-activity-assignment-fg`
  - `--color-activity-quiz-bg` / `--color-activity-quiz-fg`

### Typography, Rhythm & Internationalization
- Primary UI font: clean humanist sans (`Source Sans 3`, token `--font-sans`, with a system sans fallback) with generous line-height (`1.5`–`1.65`) for reading comfort.
- Display font: editorial serif (`Newsreader`, token `--font-display`, with a Georgia fallback) for headings (page, section and dialog titles), never for body text or controls.
- Monospace font (`IBM Plex Mono` / `ui-monospace`, token `--font-mono`) with `tabular-nums` strictly for exam timers, grades, course codes, and numeric telemetry.
- **Locale & RTL Readiness:** Prefer CSS logical properties (`ms-*`, `me-*`, `ps-*`, `pe-*`, `text-start`, `border-e`) in layout components so future RTL locales (e.g. `ar`) mirror cleanly. Route all UI copy through `useI18n()` (`src/core/i18n/`).

### Strict Anti-Slop Layout Rules
1. **No Card-in-Card Nesting:** Never nest bordered rounded cards inside another bordered card. Use elevated `bg-surface` cards on the `bg-bg` canvas, and separate inner regions with whitespace, clear typographic hierarchy, and `1px` hairline dividers (`border-border`).
2. **Disciplined Geometry:** Keep container radii subtle (`4px`–`6px`, `--radius-md: 0.375rem`, customizable via Theme Customizer presets). Zero decorative gradients, zero colored glow shadows.
3. **No Badge/Pill Spam:** Display routine states as quiet text or a small inline status dot. Reserve bordered badges strictly for actionable/critical states (e.g., `Exam Live`, `Late`, `Needs Grading`).
4. **Shared UI Primitives First:** Build core controls (`Button`, `Input`, `Table`, `Dialog`, `Select`) once in `src/components/ui/` and reuse them across all `features/`. Feature pages MUST NOT invent ad-hoc button or table styles.