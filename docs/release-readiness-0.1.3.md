# Inspect v0.1.3 Release Readiness

## Scope

This patch completes the settings, shard analyzer, thread-pool and shared-table interaction refinements while including the inspection transparency and DevTools usability improvements already validated in the release candidate workspace.

## UI changes

- Settings navigation is a compact floating menu rather than a permanent side rail; the active section remains accessible through linked tab semantics.
- Webhook test notification is the leading action; clear/save remain trailing actions.
- Shard analyzer search and state filters wrap without overlap at desktop and mobile widths.
- Thread-pool rows can be filtered by name and sorted by every displayed metric; active sort direction is visible.
- Shared table sorting indicators, filter affordances and select popup sizing are consistent.
- DevTools request execution uses a compact icon control while preserving keyboard execution and confirmation safeguards.

## Inspection transparency

The baseline inspection reports all seven implemented checks, including healthy checks, coverage, duration and data sources. This is a baseline rule set, not a claim of exhaustive Elasticsearch diagnostics.

## Validation

- TypeScript typecheck, production build and bundle budget.
- Complete Vitest suite and Playwright browser release acceptance.
- UI quality, i18n and diagnostic catalog checks.
- Go formatting, race tests and vet.
- Versioned single-binary release smoke test.

## Artifact contract

Each platform archive contains only the `inspect` executable (or `inspect.exe`) and `LICENSE`. The frontend is embedded in the executable. No docs directory, README, source tree or separately built web assets are shipped.

## Publication

Publication is complete only after the `v0.1.3` tag's GitHub Release workflow succeeds and all five platform archives and checksums are verified.
