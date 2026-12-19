# Shard Explorer browser smoke benchmark — 2026-12-12

## Purpose

Validate that the new server-paginated, virtualized Shard Analyzer works in a real browser with a large shard inventory. This is a first smoke/measurement run, not a stable performance baseline or an acceptance threshold.

## Environment

- Browser: Google Chrome 157.0.8103.38, headless
- OS/kernel: Linux x86_64, kernel 6.8.0-142-generic
- CPU allocation: 2 vCPU, AMD EPYC 9254 host CPU
- Cluster fixture: synthetic Elasticsearch-compatible HTTP endpoint
- Shard inventory: 20,000 shard copies, 8 data nodes
- Server page size: 200 rows
- Browser viewport for shard scroller: 603 CSS px high
- Cache: warm after the first summary/shard request

## Results

| Measurement | Result |
|---|---:|
| Shard copies reported by server | 20,000 |
| Rows in one server page | 200 |
| DOM rows rendered at initial scroll position | 27 |
| DOM rows after scrolling to bottom | 26 |
| Scroll-to-bottom + two animation frames | 22.6 ms |
| Exact-match filter operations | 10 |
| Filter response p50 | 11.1 ms |
| Filter response p95 | 24.7 ms |
| Slowest observed filter | 24.7 ms |
| Rows rendered after exact-match filter | 1 |
| JS heap after the run | 14.2 MiB |
| CDP ScriptDuration | 39.5 ms |
| CDP LayoutDuration | 5.3 ms |
| CDP RecalcStyleDuration | 5.0 ms |
| Browser JavaScript exceptions | 0 |

The page displayed 20,000 total shard copies while transmitting/rendering only one 200-row page. TanStack Virtual kept the DOM bounded to roughly 26–27 visible/overscan rows. Ten distinct exact-match filters all returned the expected single-row result.

## Interpretation and limitations

- The filter p50/p95 values are measured in this one headless Chrome session against a warm in-process Go snapshot. They are not representative of a production cluster, browser hardware, network latency, or cold snapshot collection.
- The scroll result is one measurement, not a scroll p95. Repeated controlled runs and frame-time distributions are still required before making a performance acceptance claim.
- The Go API performs filtering, sorting, and pagination against a 15-second cached snapshot. Elasticsearch `_cat/shards` still returns the complete snapshot to Go; this run does not demonstrate reduced upstream Elasticsearch response volume or cluster work.
- The 20k fixture is synthetic and does not model every Elasticsearch/OpenSearch/Easysearch version or shard metadata distribution.

## Next benchmark requirements

1. Repeat at least 30 filter and scroll iterations on a dedicated, versioned runner.
2. Record cold and warm cache separately, including API collection latency and payload bytes.
3. Include 10k, 50k, and 100k shard fixtures and at least two supported cluster distributions.
4. Record Chrome version, CPU/memory limits, viewport, heap before/after, long tasks, layout/style duration, and p50/p95/p99 interaction times.
5. Add a streaming or index-scoped upstream collection strategy before claiming that server-side pagination reduces the cost of collecting `_cat/shards` itself.
