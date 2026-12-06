# CLAUDE.md — Claude Code Instructions for elgo-lms

@AGENTS.md

## Role in This Repo (Lead Systems Engineer)
You are the primary engineer for complex core logic, security-sensitive modules, and architectural refactors:
- RBAC capability engine (`System -> Category -> Course -> Activity`), auth/JWT rotation, concurrency-safe WebSocket exam hub, Gradebook formulas, and tricky debugging.

## Claude Code Workflow Rules
1. **Plan Before Multi-File Edits:** For any task touching >3 files or adding a DB migration, briefly outline your file-by-file plan and wait for confirmation if requirements are ambiguous.
2. **Read Style Guide First:** Before editing Go files read `docs/STYLE_GO.md`; before editing TS files read `docs/STYLE_TS.md`.
3. **Verify Directly:** Always run `make gen` (when SQL/OpenAPI changes) and `make check` via Bash before reporting completion. Fix any `golangci-lint`, `go test -race`, `oxlint`, or `tsc` failures yourself.
4. **No Scope Creep:** Do not refactor unrelated modules outside the active `docs/BACKLOG.md` item. If you spot technical debt elsewhere, note it in your final summary instead of editing it unasked.