# Changelog

All notable changes to Inspect are documented here. This repository begins its public release history at v0.1.0.

## [0.1.2] - 2026-12-20

### Fixed
- Vertically align table headers and keep header/body geometry consistent while resizing columns.
- Add reusable categorical column filters and improve node-role filtering for performance investigations.
- Align shard analyzer refresh and column controls; add sortable shard columns.
- Improve index storage treemap navigation with a full-layout overview and separate closed-index/system-index visibility controls.
- Simplify DevTools request execution, combine formatting and cURL actions into a compact tools menu, and reclaim response/editor space.
- Prevent DevTools history and fullscreen layouts from clipping request content.

### Quality
- Add regression coverage for categorical table filtering and node-role filtering.
- Re-run frontend, browser, UI quality and backend validation for the patch release.

## [0.1.1] - 2026-12-20

### Fixed
- Stabilized the index storage profiler browser acceptance check by measuring drawer geometry after its entrance animation completes.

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
