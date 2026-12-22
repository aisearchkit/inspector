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
- [ ] Add browser pagination controls for all five lists and verify keyboard/focus behavior at narrow and wide viewports.
- [ ] Add large-history API and UI benchmarks (10k/100k records) and formal p95 query budgets.
- [ ] Review search behavior for large JSON diagnostic reports and add a normalized searchable summary if query plans show unacceptable scans.

## P1 — Metrics query and retention

- [ ] Profile 50-node memory use and formalize CPU/RSS/disk/query budgets for 6-hour retention.
- [ ] Implement 1-minute/24-hour and 5-minute/7-day roll-up tiers with coverage, reset, replay and recovery semantics.
- [ ] Add range-aware downsampling and query limits; keep raw and rolled-up data provenance visible.
- [ ] Benchmark restart recovery, bucket cleanup, query p50/p95 and concurrent readers/writers.

## P1 — Live cluster query pushdown

- [ ] Move large index/shard datasets to native product pagination and filtering where supported.
- [ ] Keep Elasticsearch, OpenSearch and Easysearch capabilities separately declared; do not claim support without fixtures or live verification.
- [ ] Add cancellation, timeout, partial-response and unsupported-API behavior tests.

## P2 — Diagnostics investigation workflow

- [ ] Connect alert → transition → evidence timeline → intervention → follow-up observation with stable links.
- [ ] Add server-side paging for root-cause reviews and any remaining unbounded history endpoints.
- [ ] Improve empty, partial, stale and failed data states; retain evidence quality and uncertainty.

## Release gates

- Go: `go test -race ./...`, `go vet ./...`.
- Frontend: typecheck, complete Vitest, localization, UI quality, contrast, production build and bundle budget.
- Browser: Playwright primary workflows, pagination, filters, keyboard/focus, narrow viewport and dark/light themes; preserve screenshots, traces, HTML and JUnit artifacts.
- Security: SQL identifier allowlists, parameterized values, tenant/cluster isolation, snapshot behavior, input bounds and no regression in DevTools confirmation/audit.
- Performance: representative 10k/100k history datasets and measured p50/p95, CPU and RSS; no unmeasured performance claims.
- Release: exact-tag CI gates pass before creating a GitHub Release. Release archives contain only platform executable and `LICENSE`, with checksums/SBOM as separate release metadata.

## Current implementation status

The first P0 backend slice is implemented on `main`: all five SQLite page repositories, HTTP page routes, composite indexes, and frontend page-shaped API consumption. The browser currently requests a bounded first page; interactive page navigation and larger-scale performance budgets remain open. Metrics roll-ups and native cluster dataset pagination are not included in this slice.
