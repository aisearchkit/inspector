# Inspect v0.1.2 Release Readiness

## Scope

This patch focuses on table geometry and filtering, shard analyzer controls, index storage treemap navigation, closed/system index visibility, and the DevTools workspace layout.

## UI changes

- Table headers are vertically centered; fixed table layout keeps header and body columns aligned during resizing.
- DataGrid supports reusable categorical header filters.
- Node inventory supports filtering by Elasticsearch node role; performance tables expose categorical filters where applicable.
- Shard analyzer refresh and column settings share one toolbar row; shard headers support sorting.
- Index storage treemap provides a full-layout overview for navigating focused regions, with separate controls for closed and system indices.
- DevTools uses a single primary execution control, groups formatting and cURL copy into a compact tools menu, and reduces history/response/editor layout overflow.

## Validation

- TypeScript typecheck, production build and bundle budget.
- Complete Vitest suite and Playwright release acceptance.
- UI quality, i18n and diagnostic catalog checks.
- Go race tests and vet.
- Versioned single-binary release smoke test.

## Artifact contract

Each platform archive contains only the `inspect` executable (or `inspect.exe`) and `LICENSE`. The frontend is embedded in the executable. No docs directory, README, source tree or separately built web assets are shipped.

## Publication

This document records release readiness. Publication is complete only after the `v0.1.2` tag's GitHub Release workflow succeeds and all five platform archives and checksums are verified.
