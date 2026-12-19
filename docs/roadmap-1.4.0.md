# Inspect 1.4.0 Scope and Follow-up Roadmap — Cluster Intelligence & Operations

> Release scope decision: v1.4.0 ships the completed performance trend, offline slow-log analysis, and continuous diagnostics/alerting workstreams. The remaining items below are explicitly deferred; they are not represented as implemented or certified.

## Product objective

Move Inspect from cluster visibility toward continuous, explainable operational intelligence. The release must help an operator understand what changed, which nodes/indices/shards are affected, what evidence supports a diagnosis, and what a proposed action may impact. Avoid adding write operations until the preview, confirmation and audit contract is complete.

## Principles and release constraints

- Preserve the v1.3.0 Playwright release gate, failure screenshots, trace, HTML report and JUnit artifacts. Expand browser coverage as features land.
- Keep Elasticsearch, OpenSearch and Easysearch evidence levels separate: adapter implemented, fixture verified and live verified are not interchangeable.
- No fabricated telemetry: missing, stale, reset or failed data remains unavailable.
- Correlation and diagnostic confidence are hypotheses, not causal proof. Human review remains explicit.
- Performance samples stay in embedded VictoriaMetrics storage, never SQLite. Long retention must be measured for startup, disk growth, query latency and memory before increasing defaults.
- Keep remote access security limitation explicit: the web UI does not provide application login/authorization.

## Workstreams and priorities

### P0 — Performance history and trend analysis

- [x] Extend embedded metric retention ceiling to 6 hours while retaining the 60-minute default for upgrade compatibility.
- [x] Add 2-hour and 6-hour query windows and expose them only when configured retention permits.
- [x] Include up to 6 hours of retained samples in Offline Analysis export.
- [x] Extend Playwright with 6-hour configuration, range selector and offline-export coverage (5/5 browser suites pass).
- [x] Verify exact six-hour retention behavior across separate five-minute TSDB buckets.
- [x] Add a reproducible synthetic 6-hour storage benchmark for 1, 10 and 50 nodes, including bucket reopen cost, query p50/p95, process CPU, RSS/heap, disk growth and restart recovery. Baseline: 50-node 6h query p95 5.13s, 355.5 MB disk, 723 MB test-process RSS; this is measured, not an acceptance pass.
- [x] Document a 1m/24h and 5m/7d roll-up design with gauge/counter aggregation, coverage, reset, replay and recovery contracts; implementation remains pending.
- [x] Reduce 6-hour bucket lifecycle overhead by moving new writes to 30-minute buckets while preserving read/expiry compatibility for existing five-minute buckets; 50-node query p95 improved from 5.13s to 1.44s and disk use from 355.5 MB to 62.6 MB in the synthetic benchmark.
- [ ] **Deferred beyond 1.4.0:** Profile remaining 50-node memory use and establish formal query/resource budgets before increasing raw retention.
- [ ] **Deferred beyond 1.4.0:** Implement and test the 24-hour/7-day roll-up tiers; do not create hundreds/thousands of tiny TSDB directories or raise raw retention blindly.
- [x] Add per-node CPU/heap average, peak and window delta comparisons, sample coverage/gap estimates, CPU-peak hotspot ordering, and per-thread-pool queue/rejection ranking with pool-local counter-reset handling. Hotspot thresholds are investigation heuristics, not universal product limits.
- [ ] **Deferred beyond 1.4.0:** Add cross-node baseline comparisons and richer anomaly context with explicit sample coverage and counter-reset handling.

### P1 — Continuous diagnostics and alert delivery

- [x] Add an opt-in, bounded per-cluster diagnostic schedule. Keep the existing 10-second metrics sampler separate from expensive full diagnostics and allocation explain calls; new clusters default to disabled.
- [x] Define concurrency, timeout, jitter, backoff, cancellation, cluster removal and shutdown semantics. Global concurrency is semaphore-bounded; per-cluster overlap is prevented; cluster deletion and shutdown cancel and join tasks.
- [x] Persist Pending → Firing → Resolved alert state transitions, deduplicate by cluster/rule/entity, and retain severity, entity, observation window, data quality and verification recommendation.
- [x] Add encrypted webhook configuration, public-DNS/SSRF validation, pinned-IP HTTPS delivery, bounded retry/backoff, persistent delivery history and test-notification action.
- [x] Alert payloads include severity, affected entities, observed window, data-quality status and recommended verification; no root-cause certainty claims.

### P1 — Slow-log investigation

- [x] Add local/offline import for Elasticsearch/OpenSearch/Easysearch JSON/NDJSON and common Java slow-log text formats; current parser is fixture-tested, not version-certified.
- [x] Normalize node, timestamp/timezone confidence, index, shard, operation, took time, source event ID and sanitized query summary/fingerprint.
- [x] Redact all scalar query literals and remove credential-like fields before retaining/exporting normalized events; raw source text is not retained.
- [x] Correlate imported slow logs with node telemetry and GC events only when node identity and explicit timezone timestamps align; show unmatched counts and use a documented ±90s tolerance for downsampled 6h history.
- [x] Bound file size, gzip expansion/ratio, line/event/file/session counts and export data; parser warnings are visible.
- [ ] **Deferred beyond 1.4.0:** Add sanitized product/version fixture corpus and live-verified Elasticsearch/OpenSearch/Easysearch logger-layout matrix; custom/multiline layouts remain unsupported.

### P2 — Cluster topology and capacity intelligence

- [ ] Add node ↔ shard ↔ index drill-down with stable identifiers and clear ownership/replica semantics.
- [ ] Add shard skew, allocation pressure, disk watermarks, recovery backlog and index growth trend views.
- [ ] Add capacity estimates only when sample coverage and assumptions are visible; distinguish observed facts from projections.
- [ ] Add repeatable 10k/50k/100k shard browser/API benchmarks and regression budgets.

### P2 — Safe operations (deferred beyond 1.4.0)

- [ ] Create a typed operation catalog with product capability and permission requirements.
- [ ] Add preview/dry-run showing exact request, target scope, affected shards/indices/nodes, risk and reversibility.
- [ ] Require explicit confirmation for every mutation, with stronger confirmation for destructive or cluster-wide operations.
- [ ] Persist immutable audit records including actor/session context where available, request digest, outcome, response summary and timestamps; never store credentials.
- [ ] Start with low-risk, reversible operations. Destructive operations remain out of scope until tested against real product/version matrices.

### P2 — Product compatibility certification (deferred beyond 1.4.0)

- [ ] Capture sanitized response fixtures from supported Elasticsearch, OpenSearch and Easysearch versions.
- [ ] Build a read-only contract suite covering identity, health, nodes, indices, mappings, shards, allocation explain, recovery, settings and performance.
- [ ] Record product/version/security-role permission matrix and unsupported API behavior.
- [ ] Keep live certification opt-in and isolated; synthetic mocks must never be presented as live verification.

## Proposed milestone order

1. **1.4.0-A Performance history** — finish 6h query/storage benchmarks and UI, then define a roll-up design for longer history.
2. **1.4.0-B Slow-log analysis** — local parser, normalized event model, privacy controls, export and GC/performance correlation.
3. **1.4.0-C Diagnostic scheduling** — implemented opt-in schedule, bounded collection, persistent state transitions and secure webhook delivery; third-party live endpoint certification remains pending.
4. **Post-1.4.0 — Safe operations preview** — operation catalog, impact preview, confirmation and audit without broadening write access prematurely.
5. **Post-1.4.0 — Compatibility and long-retention** — product/version certification, 24h/7d roll-ups, formal resource budgets and richer cross-node baselines.

## Definition of done

- User-facing feature is documented in Chinese and English and has empty/loading/error/partial states.
- Go unit, race and API tests pass; frontend typecheck, full Vitest, i18n, UI quality, build and bundle budget pass.
- Playwright covers primary user journeys, keyboard/focus behavior, narrow viewport and relevant light/dark themes.
- Failure artifacts are uploaded even when tests fail.
- Storage changes include restart recovery, exact retention boundaries, cleanup, corruption/error behavior and resource benchmarks.
- Security review covers SSRF, request path policy, secrets, redaction, webhook destinations, operation authorization and audit integrity.
- Compatibility claims are backed by the stated evidence level.
- v1.4.0 release scope is limited to completed workstreams; deferred items must remain visibly deferred. Exact-tag release gates must pass on the tagged commit.
