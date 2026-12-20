# Release Readiness 0.1.1

- Repository: https://github.com/aisearchkit/inspector
- Target tag: `v0.1.1`
- Prepared: 2026-12-20
- Release type: patch / UI acceptance quality update
- Publication status: **not published**; tag must only be pushed after final approval.

## UI review

- Reviewed first-run workspace, navigation, connection flow, cluster overview, node inventory, indices, storage treemap/profiler, shard analysis, diagnostics, performance analyzer, offline analysis, DevTools, runtime profile and settings.
- Browser scenarios exercised both light/dark themes, Simplified Chinese/English, desktop/narrow viewport, keyboard navigation, dialogs, selects/popovers, table sorting/geometry, loading/pending states, and reduced-motion behavior.
- Initial treemap-profiler geometry assertion sampled the intentional 220 ms entrance animation. The acceptance test now waits for the animation to finish before checking final drawer geometry; no production layout change was required.
- Added narrow-screen (390 px) full-width drawer and reduced-motion checks.

## Validation

- TypeScript typecheck: passed.
- Translation source/key parity: passed (1,263 unique keys).
- Diagnostic catalogs: passed (16 rules in both locales).
- UI quality gate: 19/19 passed.
- Legacy UI dependency check: passed.
- Initial JavaScript gzip: 137.34 KiB / 150 KiB budget.
- Vitest: 22 files, 92 tests passed.
- Playwright: 12/12 passed.
- Production frontend build: passed.
- Go race tests: passed.
- Go vet: passed.

## Release boundary

This patch contains a browser acceptance test improvement only; no runtime application UI code was changed during this review. Keep the currently published `v0.1.0` as Latest until `v0.1.1` is explicitly approved and published.
