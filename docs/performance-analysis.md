# Performance Analyzer — Trend and Hotspot Semantics

## Node trend comparisons

For each node and selected time range, Inspect reports:

- CPU and JVM heap average and peak over samples with valid values.
- CPU and heap change in percentage points, calculated as the last valid observation minus the first valid observation. This is a window comparison, not a regression slope or forecast.
- Observed sample count, expected sample count and estimated coverage. Expected count is derived from the selected range at the configured 10-second collection interval. Coverage is capped at 100% and therefore represents the fraction of expected samples actually present across the selected range; a node added recently can legitimately have lower coverage.
- Gap count for adjacent observations separated by more than 15 seconds. Manual collection and scheduling jitter can affect this heuristic.

Nodes are ordered by peak observed CPU, then aggregate rejected-task rate, then node name. This puts the most obvious hot nodes first without treating the order as a root-cause ranking.

## Thread-pool hotspots

Thread pools are analyzed independently by their native pool name. The UI shows latest queue/active values only when those values are present in the latest sample, plus average and peak queue depth over available observations, rejected counter delta and average rejected rate.

A counter reset is isolated to the affected pool. Missing counter observations are treated as gaps, not as zero and not automatically as a process restart. If a pool counter reset occurs within the window, its rejected rate is suppressed rather than presenting a misleading rate.

The initial hotspot thresholds are intentionally conservative investigation heuristics:

- Latest queue depth of at least 50, or
- Average rejected-task rate of at least 0.5 per second when the counter has no reset.

These values are not universal Elasticsearch/OpenSearch/Easysearch limits. Pool sizes and workload characteristics differ by product, version and configuration. A finding identifies the pool and measured evidence; it does not prove why that pool is saturated or recommend increasing its thread count.

## Interpretation limits

- Search/indexing service times are derived from node counter deltas and are interval averages, not request latency percentiles.
- CPU/heap peaks depend on the available samples and can miss short spikes between 10-second observations.
- Coverage is an estimate; it does not interpolate missing samples.
- A hotspot is a symptom and investigation lead, not causal proof. Correlate it with GC pauses, slow logs, shard placement, workload and cluster events before changing settings.
- The trend calculations are product-neutral over normalized telemetry. Live compatibility and permission coverage remains tracked separately in the [engine compatibility matrix](architecture/engine-compatibility-matrix.md).
