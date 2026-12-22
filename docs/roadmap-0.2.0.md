# Inspector v0.2.0 Roadmap — Scalable Diagnostics & Query Execution

## Product objective

Make diagnostic history and operational datasets scale without transferring unbounded result sets to the browser. Preserve the local-first single-binary architecture and distinguish SQLite business history from VictoriaMetrics time-series storage.

## Architecture boundaries

- SQLite stores diagnostic runs, interventions, alert lifecycle/events, webhook delivery history, inspections and audit records.
- VictoriaMetrics remains the embedded TSDB for metric samples. Do not store time-series samples in SQLite or depend on VictoriaMetrics internal storage packages.
- All paged queries use the shared `internal/datagrid` contract: bounded page size, allowlisted sort/filter fields, bound SQL values, stable `id` tie-breakers and high-water snapshots.
- Missing, stale, reset or failed telemetry remains explicitly unavailable; never fabricate samples or confidence.
- No new cluster mutation surface is included in this milestone. Existing DevTools operation-mode confirmation and audit remain mandatory.

## P0 — Diagnostics server-side query migration

- [x] Add SQLite page queries for diagnostic runs/history.
- [x] Add SQLite page queries for diagnostic interventions, with optional root-cause filtering.
- [x] Add SQLite page queries for alert lifecycle records and transition events.
- [x] Add SQLite page queries for webhook delivery history.
- [x] Reuse the shared page contract, allowlisted columns, bound parameters, filtered totals, stable ordering and high-water snapshots.
- [x] Add supporting composite indexes for time-ordered and root-cause-scoped access paths.
- [x] Expose paged HTTP responses while retaining legacy bounded endpoints for older clients.
- [x] Migrate Diagnostics and Offline Analysis clients to bounded page responses.
- [x] Add browser pagination controls for all five lists and verify keyboard/focus behavior, filtering, sorting and snapshot continuity in Playwright.
- [x] Add server-side pagination for root-cause review history and move Offline Analysis review loading to the bounded page response.
- [x] Add reproducible 10k/100k SQLite history benchmark with first/deep/filtered p50/p95, fixture load, process CPU, heap and RSS measurements. See `docs/diagnostics-query-performance-v0.2.0.md`.
- [ ] Define formal p95 query budgets after representative deployment data and browser measurements.
- [ ] Review search behavior for large JSON diagnostic reports and add a normalized searchable summary if query plans show unacceptable scans.

## P1 — Metrics query and retention

- [x] Implement deterministic 1-minute/5-minute roll-up aggregation primitives with min/avg/max gauges, per-counter delta/reset accounting, observed/expected coverage, gap detection and replay-stable bucket boundaries. This is the aggregation contract only; it is not persisted or query-routed yet.
- [ ] Persist 1-minute roll-ups for 24h and 5-minute roll-ups for 7d in a separate VictoriaMetrics tier, preserving raw 6h retention.
- [ ] Profile 50-node memory use and formalize CPU/RSS/disk/query budgets for 6-hour retention.
- [ ] Implement 1-minute/24-hour and 5-minute/7-day roll-up tiers with coverage, reset, replay and recovery semantics.
- [ ] Add range-aware downsampling and query limits; keep raw and rolled-up data provenance visible.
- [ ] Route 24h/7d API ranges through persisted roll-up tiers, with raw-to-roll-up boundary overlap deduplication and restart recovery.
- [ ] Benchmark restart recovery, bucket cleanup, query p50/p95 and concurrent readers/writers.

## P1 — Live cluster query pushdown

- [ ] Move large index/shard datasets to native product filtering/sorting where supported and use bounded server responses. The current compatibility adapter still downloads the full CAT shard/index result before app-side pagination; CAT endpoints do not expose a conventional `from/size` offset contract, so true native pagination must be proven per product/API before claiming it.
- [ ] Keep Elasticsearch, OpenSearch and Easysearch capabilities separately declared; do not claim support without fixtures or live verification.
- [ ] Add cancellation, timeout, partial-response and unsupported-API behavior tests.

## P2 — Diagnostics investigation workflow

- [ ] Connect alert → transition → evidence timeline → intervention → follow-up observation with stable links.
- [x] Add server-side paging for root-cause review history.
- [ ] Audit remaining diagnostics/inspection history endpoints for unbounded loads.
- [ ] Improve empty, partial, stale and failed data states; retain evidence quality and uncertainty.

## Release gates

- Go: `go test -race ./...`, `go vet ./...`.
- Frontend: typecheck, complete Vitest, localization, UI quality, contrast, production build and bundle budget.
- Browser: Playwright primary workflows, pagination, filters, keyboard/focus, narrow viewport and dark/light themes; preserve screenshots, traces, HTML and JUnit artifacts.
- Security: SQL identifier allowlists, parameterized values, tenant/cluster isolation, snapshot behavior, input bounds and no regression in DevTools confirmation/audit.
- Performance: representative 10k/100k history datasets and measured p50/p95, CPU and RSS; no unmeasured performance claims.
- Release: exact-tag CI gates pass before creating a GitHub Release. Release archives contain only platform executable and `LICENSE`, with checksums/SBOM as separate release metadata.

## Current implementation status

The Diagnostics P0 path now includes paged SQLite repositories and HTTP routes for runs, interventions, alerts, alert events, webhook deliveries and root-cause reviews; all six browser grids use bounded pages with sort/filter/search and high-water snapshot continuity. A Playwright regression covers page navigation and snapshot reuse. The synthetic 10k/100k SQLite benchmark is reproducible and recorded, but formal SLOs remain open. Metrics has deterministic 1m/5m aggregation primitives with coverage/reset/replay semantics; persistence, long-range query routing and retention are still open. Cluster CAT inventory still loads full results before server-side paging; native per-product filtering/sorting/pagination capability work remains open.
