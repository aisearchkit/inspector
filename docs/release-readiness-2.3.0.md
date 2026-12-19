# Inspect 2.3.0 Release Readiness

## Release decision

- Target release: `v2.3.0` (minor release; additive analysis workflows and product-wide usability improvements).
- Previous release baseline: `v2.2.0`.
- Candidate branch: `main`.
- Frontend package metadata: `2.3.0`.
- Release candidate scope: synchronized Performance small multiples and incident navigation, dense Node Explorer, focused treemap navigation, shared theme/table corrections, DevTools full-screen workspace and contextual floating actions.
- Release publication: only from the exact commit validated by the `v2.3.0` Release workflow.

## Product-wide UI review record

The review covers every first-party feature area and the shared application shell/components:

- Application shell: navigation grouping, breadcrumb, sticky top bar, theme surfaces, responsive sidebar and keyboard skip navigation.
- Overview and Explorer: cluster state, node context, topology and high-density data presentation.
- Nodes: 100-node-oriented dense inventory, filtering, sorting, metric availability and uptime.
- Indices: virtualized table, theme-aware storage treemap, small-tile drill-in and detail surfaces.
- Shards: dense table alignment, filters, sorting and column controls.
- Diagnostics and Inspections: evidence presentation, finding states, actions and contextual details.
- Performance: independent CPU/heap/GC/thread-pool charts, synchronized time axis/cursor/zoom and incident evidence navigation.
- Offline Analysis: import/analysis workflows, event navigation, evidence and export surfaces.
- DevTools: request-line actions, full-screen editor/response workspace, floating history/audit and response copy.
- Runtime Profile and Settings: monitoring states, forms, theme/locale parity and responsive controls.

Review principles: no theme-specific hard-coded surfaces; no oversized card walls for high-cardinality data; no secondary action bars that consume content space; contextual actions stay near the content they affect; long data collections scroll inside their own region; missing metrics remain distinct from zero; tables and controls use shared theme tokens; locale and responsive behavior remain consistent.

Automated evidence (executed on the release candidate before tagging):

- `check:ui-quality`: 19/19 checks passed.
- Vitest: 22 test files / 92 tests passed.
- Playwright: 12/12 release acceptance scenarios passed.
- TypeScript, production build and bundle budget passed (137.34 KiB gzip / 150 KiB budget).
- English/Chinese source catalogs and all 16 diagnostic rules passed localization checks.
- GC and Slow Log parser suites passed.
- Go race tests, `go vet`, Actionlint and `git diff --check` passed.

- `check:ui-quality` enforces shared navigation, theme, dialog, select, table, node inventory and treemap rules.
- Playwright release acceptance covers first-run navigation, keyboard accessibility, desktop/narrow layouts, both themes, cluster/index/shard flows, DevTools, large treemap, Settings, dialogs, Performance, Offline Analysis and diagnostics/webhook workflows.
- Vitest covers feature logic and component behavior, including nodes, treemap, DevTools, parsers and incident cursor state.

This is a product-wide source and automated-regression review, not a claim of manual certification on every browser/OS/display configuration or live certification against every Elasticsearch-compatible server/security profile.

## User-visible scope

- Performance now presents CPU utilization, heap utilization, GC time delta and thread-pool queue as synchronized small multiples. Slow-query and GC-pause evidence can position the shared cursor and time window and expose nearby node samples.
- Node Explorer uses a dense filterable/sortable table suitable for large clusters, including JVM, CPU, disk, uptime, queue, rejections and name sort modes.
- Small treemap tiles can be opened into a focused re-layout, with a path back to the complete storage map.
- Shared table and control surfaces consistently inherit light/dark theme tokens; index table width and dark contrast are corrected.
- DevTools provides a full-screen request/response workspace. Request actions are adjacent to the request line; response copy, recent requests and audit history are contextual floating controls.
- Top navigation surfaces and page layouts are refined to avoid translucent content bleed and unnecessary page scrolling.
- English and Simplified Chinese copy and regression checks are updated together.

## Explicit limitations and upgrade disclosures

- Browser acceptance uses deterministic Elasticsearch-compatible fixtures. It is not live certification across every Elasticsearch, OpenSearch or Easysearch version, plugin combination or security-role profile.
- The UI review covers implemented breakpoints and automated browser scenarios; it cannot guarantee identical rendering on every browser, OS, display scale or assistive technology.
- Runtime Profile remains a lightweight read-only monitor, not a full pprof capture/analysis interface. Process RSS is currently populated on Linux only.
- No application-level login/authorization is provided. Remote access requires a trusted authenticated TLS boundary. Cluster credentials in SQLite are not encrypted at rest.
- Back up SQLite `data.db` and its `-wal` / `-shm` sidecars with Inspect stopped. Downgrading the executable does not reverse schema migrations.

## Release gates

- [x] Version metadata, README, changelog and release scope updated for `2.3.0`.
- [x] Product-wide UI review scope and limitations documented.
- [x] Review final diff since `v2.2.0`; no dependency changes were introduced in this release candidate. Security-sensitive existing boundaries and regression checks were reviewed.
- [ ] Exact-tag Release workflow passes frontend checks, Playwright, Go race tests/vet, single-binary smoke test and all five platform builds.
- [ ] Verify Linux amd64/arm64, macOS amd64/arm64 and Windows amd64 archives.
- [ ] Verify SHA256 checksums, SPDX SBOM and build/SBOM attestations.
- [ ] Verify published GitHub Release and downloadable assets.

## Publication policy

Publish `v2.3.0` from the exact validated commit. Do not move or overwrite prior tags. If an exact-tag gate fails, fix the source, create a new candidate commit and rerun validation before publishing.
