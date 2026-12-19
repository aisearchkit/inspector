# Slow-log investigation

Elasticsearch-compatible `_nodes/stats` does **not** expose historical slow-query events. Inspect does not infer slow queries from node CPU, thread-pool counters or request totals. Slow-log evidence must be explicitly enabled and imported by the operator.

## Current implementation: local/offline import

The Offline Analysis workspace accepts Elasticsearch/OpenSearch/Easysearch JSON/NDJSON (one JSON object per line) and common Java slow-log text records. It recognizes common search/query and indexing logger names, timestamp, node name/ID, index, shard, operation, `took`/`took_millis`/nanosecond duration, search type and source event ID. Both search and indexing events are retained.

The normalized event deliberately does **not** retain the raw log line or raw query source. Query shape is summarized by DSL operators and field names. Scalar query literals are redacted, credential-like keys are removed, and repeated sanitized shapes receive a stable 32-bit FNV-1a fingerprint for grouping. This fingerprint is an analysis key, not a cryptographic identifier; collisions are possible. Node/index names and source event IDs remain visible and may still be sensitive.

The UI provides per-file parse warnings, search/indexing counts, took average/P95/max, top query fingerprints, and the top 100 slow events. CSV export includes normalized metadata and any matched telemetry values. Imported data is held in the active browser session and included in the versioned offline evidence bundle (`schema_version` 1.2.0); it is not uploaded to Inspect's backend or persisted across a browser reload unless the user exports the bundle.

## Time correlation

A slow event is aligned with node CPU, heap and thread-pool samples only when node ID/name matches and the event timestamp includes an explicit timezone. The 6-hour performance export is downsampled, so the nearest-sample tolerance is ±90 seconds. GC pause alignment additionally requires the GC filename to identify the same node and the GC event timestamp to include an explicit timezone. Events without a reliable wall-clock timezone remain visible but are not correlated. Missing alignment is shown as unavailable, never as zero.

Temporal proximity is an investigation clue, not proof of causality. A slow query may overlap with GC, CPU pressure or queue growth without being caused by it. Verify the affected node, index/shard placement, query workload and collection windows before proposing remediation.

## Resource and privacy limits

- Maximum compressed/plain file size: 50 MiB per file.
- Maximum expanded gzip size: 64 MiB and 100:1 decompression ratio.
- Maximum 1,000,000 input lines, 1 MiB per line and 25,000 retained events per file.
- Maximum 10 files and 100,000 retained events per browser analysis session.
- Only normalized event fields, redacted query shape/fingerprint and bounded aggregate summaries are retained; raw source text is not stored.
- Query leaf values are redacted, not merely values matching a known secret-key list. Field names and structural operators remain to support query-shape grouping.
- File names, node/index names, timestamps and source event IDs may contain internal information. Review the exported evidence bundle before sharing it externally.

## Compatibility evidence and remaining work

The parser is currently fixture-tested against representative JSON/NDJSON and common Elasticsearch-style Java log records, including indexing/search variants. It is a generic best-effort parser, **not** a certification of every Elasticsearch, OpenSearch or Easysearch version/logger layout. Product/version-specific sanitized fixtures and live-verified compatibility remain required in the compatibility matrix. Multiline JSON documents, arbitrary custom logger layouts and a remote log shipper/ingest API are not implemented.

For production collection, configure product-specific slow-log thresholds deliberately and ship node log files using an approved agent (for example Filebeat, Fluent Bit or Vector). Slow logging can add disk I/O and can expose query metadata. Inspect does not change cluster logging settings automatically. A future centralized ingest adapter/store is separate from this local/offline importer.
