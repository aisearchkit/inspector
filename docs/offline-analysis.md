# Offline Analysis and GC Log Import

Inspect's Offline Analysis workspace creates a point-in-time JSON evidence bundle for analysis in disconnected or restricted environments. It also parses imported JVM GC logs locally in the browser.

## Export package

The `inspect-ai-analysis` package contains:

- Cluster distribution and version (no connection endpoint or credentials).
- Cluster overview, node inventory, shard topology and index inventory.
- Up to 6 hours of retained node performance telemetry, subject to the configured retention window.
- Persisted diagnostic history, latest persisted diagnostic report, root-cause interventions and human root-cause reviews.
- Inspection history.
- Imported GC log event records, summaries, warnings and source filenames.
- Schema version, source availability/error status, a data dictionary and an AI analysis guide.

Export reads persisted diagnostic history; it does not start a new diagnostic run. Sources that cannot be loaded are marked `failed` or `unavailable`, not silently represented as empty measurements.

The bundle excludes credentials and connection endpoints. It still contains operationally sensitive information such as internal node addresses, node/index names, shard placement, metrics and review notes. Review the file before sharing it with an external AI service.

## GC log import

Supported inputs:

- HotSpot unified GC logging (JDK 9+), including pause events with `GC(n) Pause ...`.
- Common legacy HotSpot `[GC ...]` and `[Full GC ...]` pause records.
- Gzip-compressed log files (`.gz`) when the browser supports `DecompressionStream`.

Per-file limits are 50 MiB compressed/input and 64 MiB expanded. The parser retains at most 25,000 recognized GC events per file to bound browser memory; if the cap is reached, it emits an explicit warning and the aggregate summary covers only the retained events. Split very large logs into smaller time windows for complete analysis.

For recognized events, the parser extracts line number, timestamp or JVM uptime when present, pause classification, pause duration, heap before/after/capacity, and a short raw event line. It calculates event counts, total/average/maximum and P95/P99 pause duration, long-pause counts and estimated reclaimed heap bytes. These are parsing-derived observations, not proof of a root cause. Coverage depends on the JVM version, collector and logging configuration.

Files are read and parsed in the browser; they are not uploaded to the Inspect server. Exporting after import embeds parsed GC event data in the JSON bundle.

## Suggested offline workflow

1. While connected to the cluster, open **Offline Analysis** and wait for evidence sources to load.
2. Import the affected nodes' GC logs. Include node identity in filenames where possible.
3. Export the AI analysis package.
4. Transfer the JSON file to the offline AI environment and ask the model to follow `ai_analysis_guide`.
5. Validate proposed causes against raw logs and additional evidence before taking operational action.
