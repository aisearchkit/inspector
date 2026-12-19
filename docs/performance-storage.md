# Performance Analyzer storage

Performance telemetry uses a two-tier, process-local storage design. It does not use SQLite for high-frequency samples and does not require a separately installed database service.

## Tiers and lifecycle

- **Hot tier:** an in-memory buffer retains the latest five minutes for immediate UI reads while the embedded TSDB's normal background flush makes new points searchable.
- **History tier:** VictoriaMetrics `lib/storage` is embedded in the Inspect process and retains up to 6 hours on disk. New writes use independent thirty-minute TSDB directories to reduce bucket lifecycle overhead; whole expired buckets are removed by Inspect. The default remains 60 minutes for upgrade compatibility; `-metrics-retention` / `INSPECTOR_METRICS_RETENTION` accepts a duration from 5 minutes to 6 hours and is clamped to that range. A six-hour query normally visits at most 13 thirty-minute buckets. Existing five-minute `bucket-<id>` directories are read as a legacy layout and pruned using their original five-minute IDs, so upgrading does not hide retained history. Query cutoffs always enforce the exact configured retention boundary.
- **Sampling:** one background collection every 10 seconds per configured cluster, plus an explicit Collect now action.
- **Process ownership:** Inspect takes an exclusive lock on the metrics root before pruning or opening any bucket. Only one Inspect process may use a metrics directory at a time; this prevents one process from deleting an expired bucket while another process still has VictoriaMetrics background watchers attached to it. A second process fails startup with an actionable error instead of risking a fatal VictoriaMetrics panic.
- **Shutdown/restart:** `MustClose` flushes pending data, closes the active bucket and releases the root lock. A new process reopens the same metrics directory and can query persisted samples; the hot buffer starts empty.
- **SQLite:** continues to store cluster configuration, inspection/diagnostic history, rules, DevTools history and operation audit records. Performance samples are not written to SQLite.

The embedded adapter writes a bounded set of Prometheus-style metrics with low-cardinality labels (`cluster_id`, `node_id`, `node_name`, and only the relevant `pool` or `collector`). It uses VictoriaMetrics' storage search/block APIs directly; it does not embed or expose the full MetricsQL/PromQL query engine. Inspect performs the small set of required time-window aggregation and counter-reset handling itself.

`lib/storage.AddRows` has no error return. The adapter therefore serializes batches and compares the storage's public `RowsReceivedTotal` and `RowsAddedTotal` counters to detect rejected rows. Its cache budget is capped for a desktop inspection process rather than inheriting VictoriaMetrics' large server defaults.

Retention is applied at ingestion and query boundaries. Inspect deletes complete thirty-minute buckets in the current layout and complete five-minute buckets in the legacy layout as they expire. Physical disk reclamation may lag the exact retention cutoff by at most one bucket (30 minutes for new data, 5 minutes for legacy data), but queries never return samples outside the exact configured cutoff. The five-minute hot tier serves a fully covered recent window from memory; historical backfill is persisted to TSDB but is not pinned in the hot tier. The embedded TSDB remains the durable source of truth and is used after restart or whenever the hot window has gaps.

## Slow logs remain separate

`_nodes/stats` contains cumulative counters and gauges, not historical slow-query events. Slow-query analysis must use the separate log ingestion pipeline described in [performance-slow-logs.md](performance-slow-logs.md). CPU, thread-pool rejection, and request totals are never relabeled as slow-query counts.
