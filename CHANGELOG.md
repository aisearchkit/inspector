# Changelog

All notable changes to Inspect are documented here. This repository begins its public release history at v0.1.0.

## [Unreleased] — v0.2.0 development

### Planned
- Complete durable Metrics roll-up persistence, 24-hour/7-day retention and long-range query routing.
- Add native Elasticsearch/OpenSearch/Easysearch filtering, sorting and pagination where each engine API supports it, then verify against live clusters.

## [0.1.6] - 2026-12-24

### Added
- Add server-side SQLite pagination, filtering, sorting, filtered totals and high-water snapshots for diagnostic runs, interventions, alert lifecycle records, alert transition events and webhook delivery history.
- Add composite indexes for diagnostic history, root-cause-scoped interventions, alert transitions and webhook delivery timelines.
- Expose paged diagnostics HTTP responses while retaining legacy bounded responses for existing clients.
- Migrate Diagnostics and Offline Analysis data loading to bounded page responses.
- Add interactive server-side page navigation, search, sorting and filtering with high-water snapshot continuity for diagnostic runs, interventions, alerts, alert transitions, webhook deliveries and root-cause review history.
- Add a deterministic 1-minute/5-minute Metrics roll-up aggregation contract preserving gauge min/avg/max, counter deltas/resets, sample coverage and gap information.
- Add reproducible 10k/100k Diagnostics SQLite benchmarks and document p50/p95, process CPU, heap and RSS measurements.

### Known limitations
- Metrics roll-up currently provides aggregation semantics only; independent roll-up TSDB persistence, 24-hour/7-day retention, restart recovery and long-range query routing are not implemented.
- Elasticsearch/OpenSearch/Easysearch CAT inventory still downloads full result sets before application-side paging; native engine-side query pushdown and live-cluster verification remain open.
- Performance time-series and some Diagnostics history queries are not yet fully query-pushed.

## [0.1.5] - 2026-12-22

### Added
- Add a chronological Diagnostics evidence timeline linking initial observations, metric windows, interventions and follow-up observations.
- Add detailed DevTools operation-audit inspection, including persisted response bodies, and field-level validation for proxy and webhook URLs.
- Introduce a shared server-side data-grid query contract for page, page size, sorting, search and field/operator filters.
- Move DevTools request history, operation audit and Inspection history pagination, filtering and sorting into SQLite queries using `WHERE`, `ORDER BY`, `LIMIT` and `OFFSET`, with independent filtered row counts.
- Add stable secondary ordering, allowlisted sort/filter fields, bounded pagination and snapshot high-water marks so concurrent inserts do not shift later pages within a browsing session.
- Add server-driven search, sorting and pagination controls to DevTools history/audit and Inspection history.

### Security
- Upgrade i18next and pin Monaco's DOMPurify dependency to patched releases; the production dependency audit reports no known vulnerabilities.
- Upgrade the indirect Brotli dependency to v1.2.8 to address GO-2026-6888 decompression memory-allocation exposure, and fasthttp to v1.70.0 to remove the GO-2026-4950 vulnerable package version.

### Fixed
- Bound primary/replica count parsing to the native integer width and reject out-of-range values instead of allowing integer overflow.

### Improved
- Unify table filtering, sorting, loading/empty/error states and responsive behavior; strengthen dark/light theme contrast.
- Read filtered totals and page rows in one SQLite read transaction for a consistent result.
- Add database indexes for the history query paths and retain previous page data while server queries are in flight.
- Strengthen regression coverage for large result sets, filtered totals, invalid sort fields, stable ordering, HTTP pagination and concurrent inserts.

### Known limitations
- Server-side table migration is incremental: Diagnostics event/history lists, Metrics/Performance time-series queries and live Elasticsearch/OpenSearch/Easysearch datasets are not yet fully query-pushed.

### Quality
- Validate Go race tests, vet and govulncheck; the complete frontend test suite, browser release acceptance, production build, bundle budget, full pnpm audit, localization catalogs, UI quality and WCAG AA theme contrast.
- Verify the embedded single-binary release smoke test and cross-platform archive contents.

## [0.1.4] - 2026-12-20

### Added
- Add one-click JSON diagnostic report export in DevTools, combining application build metadata, browser environment, Inspect service version and Go runtime profile, and the currently connected cluster version and health summary.
- Redact cluster endpoint credentials, query strings and paths; exclude passwords, API keys, request history, audit payloads and index/document contents from exported reports.
- Include server runtime OS, architecture, compiler and CPU count in runtime profile diagnostics.

### Fixed
- Keep diagnostic report export available when one or more environment sources cannot be collected, and record collection errors in the report rather than failing the entire export.
- Keep diagnostic metadata and the release version synchronized with the packaged application version.

### Known limitations
- Server-side table migration is incremental: Diagnostics event/history lists, Metrics/Performance time-series queries and live Elasticsearch/OpenSearch/Easysearch datasets are not yet fully query-pushed.

### Quality
- Add browser acceptance coverage for downloaded report contents, server and cluster versions, runtime metadata and credential exclusion.

## [0.1.3] - 2026-12-20

### Fixed
- Move settings navigation into a compact floating preferences menu so it no longer consumes a permanent page column.
- Place webhook test notification at the leading edge of the webhook action row, with clear/save actions grouped at the trailing edge.
- Reflow shard analyzer search and state filters to prevent control collisions at desktop and mobile widths.
- Add thread-pool name filtering and sortable columns for queue, active threads, peak queue, rejected delta and rejection rate.
- Make table sorting indicators, filter affordances and select popup sizing consistent across shared table experiences.
- Improve inspection result transparency by showing all baseline checks, including healthy checks, their coverage and duration.
- Replace the oversized DevTools execution action with a compact, accessible run control.

### Known limitations
- Server-side table migration is incremental: Diagnostics event/history lists, Metrics/Performance time-series queries and live Elasticsearch/OpenSearch/Easysearch datasets are not yet fully query-pushed.

### Quality
- Add browser regression checks for floating settings navigation, mobile shard-filter geometry, and thread-pool filtering and sorting.
- Verify frontend typecheck, complete unit tests, i18n, UI quality, production build, Playwright browser acceptance, Go race tests and vet.

## [0.1.2] - 2026-12-20

### Fixed
- Vertically align table headers and keep header/body geometry consistent while resizing columns.
- Add reusable categorical column filters and improve node-role filtering for performance investigations.
- Align shard analyzer refresh and column controls; add sortable shard columns.
- Improve index storage treemap navigation with a full-layout overview and separate closed-index/system-index visibility controls.
- Simplify DevTools request execution, combine formatting and cURL actions into a compact tools menu, and reclaim response/editor space.
- Prevent DevTools history and fullscreen layouts from clipping request content.

### Known limitations
- Server-side table migration is incremental: Diagnostics event/history lists, Metrics/Performance time-series queries and live Elasticsearch/OpenSearch/Easysearch datasets are not yet fully query-pushed.

### Quality
- Add regression coverage for categorical table filtering and node-role filtering.
- Re-run frontend, browser, UI quality and backend validation for the patch release.

## [0.1.1] - 2026-12-20

### Fixed
- Stabilized the index storage profiler browser acceptance check by measuring drawer geometry after its entrance animation completes.

### Known limitations
- Server-side table migration is incremental: Diagnostics event/history lists, Metrics/Performance time-series queries and live Elasticsearch/OpenSearch/Easysearch datasets are not yet fully query-pushed.

### Quality
- Extended browser acceptance to verify the profiler drawer at a 390 px viewport and with reduced-motion enabled.
- Re-ran the complete UI, frontend, backend and production-build validation suite successfully.

## [0.1.0] - 2026-12-19

### Added
- Initial public release of Inspect, a local-first inspection and operations console for Elasticsearch, OpenSearch and Easysearch.
- Cluster connectivity, overview, index and shard exploration, node inventory, diagnostics, DevTools, offline analysis and performance monitoring.
- Chinese and English interfaces, embedded single-binary frontend, SQLite persistence and configurable outbound proxy support.
- Cross-platform release workflow for Linux, macOS and Windows, including checksums, SBOM and build attestations.

### Notes
- This release establishes a clean repository history under `aisearchkit/inspector`; earlier development history remains available only in the original `sdevit/esinspector` repository.
- The web UI has no application login/authorization. Remote access requires a trusted authenticated TLS boundary. Cluster credentials in SQLite are not encrypted at rest.
