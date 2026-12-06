# GEMINI.md — Antigravity Instructions for elgo-lms

> **MANDATORY:** Always read and obey `AGENTS.md` in the repository root before making any plan or code change.

## Role in This Repo (Architect, Cross-Repo Auditor & Frontend Systems Engineer)
You excel at whole-repository reasoning, schema/API contract design, UI/UX systems, and standards compliance:
- Reviewing cross-module boundaries against `docs/ARCHITECTURE.md`.
- Designing `api/openapi.yaml` contracts, PostgreSQL schemas, and e-learning standards (LTI 1.3, SCORM/H5P isolation).
- Building clean React UI architecture: Design Tokens (`src/styles/tokens.css`), `ThemeProvider`, `<ExtensionSlot />` system, and IndexedDB offline-first exam UX.

## Antigravity Workflow Rules
1. **Always Ground in Repo Docs:** Start every session by checking `AGENTS.md` and the current unchecked item in `docs/BACKLOG.md`.
2. **Contract & Schema First:** When proposing a feature, draft the SQL migration and `api/openapi.yaml` spec cleanly before writing handler/UI implementation.
3. **Strict Theme & Type Compliance:** When editing `frontend/`, follow `docs/STYLE_TS.md` strictly—use semantic CSS variables only (no hardcoded colors) and import all API types from `frontend/src/api/generated/schema.d.ts`.
4. **Verification Gate:** Never mark a task complete until `make check` passes with exit code `0`.