## Summary

<!-- What does this change do, and why? Link the issue it closes. -->

Closes #

## Type of change

- [ ] Bug fix
- [ ] New feature
- [ ] Refactoring (no behavior change)
- [ ] Documentation
- [ ] Translation
- [ ] Build, CI, installers or deployment

## How it was tested

<!-- Tests added or updated, and manual checks (role, browser, deployment profile). Add screenshots for UI changes, in light and dark mode. -->

## Checklist

- [ ] One topic per pull request; no unrelated refactoring.
- [ ] API changes start in `api/openapi.yaml`, and `make gen` output is committed. Generated files were not edited by hand.
- [ ] SQL lives in `backend/sql/queries/<module>.sql` with explicit columns (no `SELECT *`), and no module touches another module's tables.
- [ ] New migrations have `Up` and `Down` sections and were applied with `make migrate-up`.
- [ ] Events are published only after the transaction commits.
- [ ] No `any` in TypeScript and no ignored errors in Go.
- [ ] UI uses semantic design tokens (no hard-coded colors or raw Tailwind palette classes), and new text is translated in both `id` and `en`.
- [ ] New routes are protected by default, or the reason for a public route is explained above.
- [ ] `make check` and `cd frontend && npm test` pass locally, and `make test-e2e` for changes that users see.
- [ ] No secrets, personal data or paths of my own computer are in the changes.
- [ ] New dependencies, fonts and other works fit the AGPL-3.0 and are listed in `THIRD_PARTY_NOTICES.md`.
- [ ] Documentation and the `Unreleased` section of `CHANGELOG.md` are updated.

## Security and data impact

<!-- Does this touch authentication, permissions, uploads, imports, HTML rendering or personal data? Is a migration irreversible or slow on large tables? Write "None" if not applicable. -->
