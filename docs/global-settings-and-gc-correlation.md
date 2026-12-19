# Global settings and GC/performance correlation

## Global settings

- Application-wide outbound proxy is persisted in the SQLite `app_settings` table (`proxy_url`).
- The proxy is applied to every new Elasticsearch/OpenSearch/Easysearch HTTP client, including background performance collection.
- Supported URL schemes: HTTP, HTTPS, SOCKS5 and SOCKS5H. An empty value removes the application override and restores `HTTP_PROXY` / `HTTPS_PROXY` environment behavior.
- The proxy URL is never returned by the settings API, because it may contain credentials. The SQLite database is created with owner-only file permissions; protect the data directory accordingly.
- Proxy changes affect newly constructed clients. Existing in-flight requests are not interrupted. The saved proxy is loaded on process startup.
- Theme (light/dark/system), layout density and sidebar preference are browser-local preferences; they are not shared across server users.

## Request latency telemetry

Performance collection now requests `_nodes/stats/.../indices` and stores cumulative search query count/time and indexing operation count/time alongside existing node telemetry. Average service time is derived from adjacent counter deltas:

- Search average = delta `search.query_time_in_millis` / delta `search.query_total`.
- Indexing average = delta `indexing.index_time_in_millis` / delta `indexing.index_total`.

These are node-level aggregate average service times per operation, not request p95/p99 latency and not end-to-end client latency. Counter resets and missing counters are not interpreted as zero. Existing metric storage retains the counters as time series, so the new metrics survive process restarts.

## GC correlation

The GC parser estimates allocation rate between adjacent GC events as `max(0, current.heap_before - previous.heap_after) / elapsed_seconds`. It only emits an estimate when both heap values and comparable wall-clock timestamps or JVM uptime are present. This is a rough inter-GC heap growth estimate, not an exact JVM allocation counter; it can undercount allocations reclaimed by concurrent collectors or affected by unrelated heap changes.

Imported GC events are held in the browser session and scoped to the selected cluster. A file is associated with a node only when its filename contains the node name or node ID. Events with wall-clock timestamps are aligned to the nearest node performance sample within 30 seconds. Events containing only JVM uptime are deliberately excluded from wall-clock correlation. Timestamps without an explicit zone are interpreted by the browser runtime as local time; verify the JVM host and browser time zones before relying on alignment.

The GC overhead estimate is total parsed pause time divided by the wall-clock span between the first and last timestamped pause in that file. It is a diagnostic estimate, not a continuous duty-cycle measurement when the log is partial or has gaps. Heap occupancy is sampled telemetry near each event; it is not a measurement taken at the exact pause boundary. Search service time shown beside events is derived from the adjacent cumulative counter samples bracketing the nearest telemetry observation. It is an interval-level average, not a per-request latency sample or a true p95/p99 measurement. Temporal correlation is evidence for investigation, not proof of causality.

## Diagnostics cross-signal analysis

The Diagnostics run now carries the persisted node counters into the shared evidence graph and derives additional correlations from adjacent, fresh samples:

- **GC / operation service time:** a GC-heavy interval (at least 10% of interval wall time) is correlated only when node-level Search or Indexing average service time also rises by at least 50 ms and 50% versus the preceding interval. This is a node-level interval average, not client latency or p95/p99.
- **Allocation pressure:** positive heap growth while GC collections/time increase and occupancy is high is reported as net heap growth. It is not presented as an exact allocation rate.
- **Old-generation GC:** collector names containing `old`, `tenured`, `cms`, or `mark-sweep` are recognized conservatively. JVM vendors and collector versions use different names; unrecognized labels are not guessed to be old-generation collectors.
- **Heap trend / projection:** at least three observations spanning one minute and a 15 percentage-point rise produce a sampled trend. A 30-minute linear extrapolation is shown only when it crosses 90%; it is a heuristic, not a probabilistic forecast. Without synchronized GC events, the system cannot claim that the post-GC heap floor is rising.
- **Index/node hotspot:** per-index/per-node assigned shard counts from `_cat/shards` are joined with node CPU and thread-pool queue pressure. Index primary-store size is shown as index-wide context and is never apportioned to a node without shard-level size evidence.

Correlations and derived root-cause candidates are marked non-causal and retain the source evidence references. Missing, failed, stale, reset or non-overlapping samples are excluded rather than filled with zero. The imported GC log parser remains browser-session scoped; these Diagnostics rules currently use persisted `_nodes/stats` GC counters, not transient imported files. To include offline GC files in a future persisted Diagnostics run, the import/export contract must explicitly carry node identity, timezone normalization, and event timestamps.
