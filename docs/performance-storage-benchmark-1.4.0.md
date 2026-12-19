# Performance Storage Benchmark — Inspect 1.4.0

## Scope and evidence level

This is a repeatable **synthetic storage-layer benchmark**, not a live Elasticsearch, OpenSearch or Easysearch test. It exercises the embedded VictoriaMetrics store directly and does not issue cluster requests.

The workload models 10-second collection for 1, 10 and 50 nodes. Each sample writes 23 metric values across CPU, JVM, GC, search, indexing, thread-pool and filesystem dimensions. The generated history covers approximately 5h55m inside a six-hour query/retention window. The five-minute start margin prevents the oldest synthetic sample expiring while the multi-node benchmark is running.

Run it with:

```bash
INSPECTOR_RUN_STORAGE_BENCHMARK=1 go test ./internal/infrastructure/metrics/embedded \
  -run '^TestSixHourScaleBenchmark$' -count=1 -v
```

The test reports write time, opening and closing all persisted buckets, average bucket reopen time, six-hour query p50/p95 (five measured runs after one warm-up), one-hour query time, recovered sample count after closing and reopening the store, disk bytes, Go heap statistics, process RSS and process CPU time. RSS and CPU are process-wide measurements of the Go test process, not isolated service-only measurements. CPU time sums process threads and can exceed wall-clock time.

## Baseline environment and results

Baseline collected in the Inspect Box Linux environment on 2026-12-13. The first run measured the original five-minute physical bucket layout; a second run compared the optimized thirty-minute layout using the same workload and process. Values are a single run and should be treated as a reproducible baseline, not a cross-machine performance guarantee.

### Optimized thirty-minute layout

| Nodes | Samples | Buckets | Write | Reopen all buckets | Avg reopen/bucket | 6h query p50 | 6h query p95 | 1h query | Disk | HeapAlloc | HeapSys | RSS | Process CPU |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | 2,130 | 13 | 0.14 s | 0.10 s | 7.4 ms | 0.13 s | 0.14 s | 0.02 s | 3.1 MB | 8.7 MB | 62.2 MB | 35.6 MB | 1.34 s |
| 10 | 21,300 | 13 | 0.53 s | 0.17 s | 12.9 ms | 0.51 s | 0.57 s | 0.10 s | 24.2 MB | 19.1 MB | 188.0 MB | 159.7 MB | 5.45 s |
| 50 | 106,500 | 13 | 1.98 s | 0.30 s | 22.8 ms | 1.33 s | 1.44 s | 0.18 s | 62.6 MB | 432.1 MB | 729.1 MB | 755.4 MB | 15.06 s |

All generated samples were recovered after reopening the store: 2,130 / 21,300 / 106,500. The benchmark's recent in-memory tier is intentionally not used for historical backfill; a regression test ensures old backfilled samples are not pinned in the five-minute hot tier. The process RSS/HeapSys figures include the test harness, synthetic data generation and query allocations.

### Original five-minute layout (comparison)

| Nodes | Buckets | 6h query p50 | 6h query p95 | 1h query | Disk | Reopen all buckets | Process CPU | RSS |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | 72 | 0.58 s | 0.59 s | 0.09 s | 17.2 MB | 0.43 s | 5.68 s | 38.0 MB |
| 10 | 72 | 2.10 s | 2.17 s | 0.33 s | 137.6 MB | 1.05 s | 21.13 s | 235.2 MB |
| 50 | 72 | 4.91 s | 5.13 s | 0.83 s | 355.5 MB | 1.61 s | 49.79 s | 723.1 MB |

## Findings

1. **Thirty-minute buckets materially improve the six-hour path.** At 50 nodes, p95 fell from 5.13s to 1.42s (about 72% lower); one-hour query time fell from 0.83s to 0.24s.
2. **Bucket lifecycle overhead fell sharply.** Reopening all buckets fell from 1.61s to 0.26s at 50 nodes. The query now visits 13 buckets instead of 72.
3. **Disk use fell from 355.5 MB to 62.6 MB** for the same 50-node workload (about 82% lower). The 30-minute layout also reduced process CPU from 49.79s to 15.25s in this run.
4. **Memory remains a follow-up concern.** The optimized 50-node run still reported about 755 MB RSS and 729 MB HeapSys. These include the test harness, generated data and query allocations; they are not a clean measurement of an idle production process. A dedicated memory profile is still required before increasing retention.
5. **Thirty-minute buckets trade physical cleanup granularity for query efficiency.** Exact query cutoffs remain unchanged, but expired data can remain on disk for up to 30 minutes. The previous five-minute layout remains readable during upgrade and is pruned with its original bucket IDs.

The 50-node six-hour query now has a much healthier synthetic p95 of about 1.44s, but formal performance/resource budgets are not yet set. This benchmark is storage-layer evidence only, not a live-cluster or full UI acceptance test.

## 24-hour / 7-day roll-up proposal (design only)

Do not extend the raw 10-second tier to 24 hours or seven days. Keep a bounded raw window and add two derived tiers:

| Tier | Resolution | Retention | Approx. points per node | Purpose |
| --- | ---: | ---: | ---: | --- |
| Raw | 10 seconds | 6 hours | 2,160 | Recent investigation and fine-grained correlation |
| Roll-up A | 1 minute | 24 hours | 1,440 | Daily trend and comparison |
| Roll-up B | 5 minutes | 7 days | 2,016 | Weekly trend and capacity direction |

### Aggregation contract

- Gauges (CPU, heap occupancy, queue depth, active workers, filesystem availability): persist `min`, `max`, `avg`, `last`, and observed sample count for each node/metric/dimension/window.
- Counters (GC counts/time, search/indexing totals, rejected tasks, filesystem I/O): persist the non-negative delta accumulated during the window, first/last counter values, observed interval count and a reset/gap marker. Never turn a counter reset into a negative rate.
- Keep node identity and bounded dimensions such as thread-pool name and GC collector. Do not introduce unbounded labels from query text, user data or arbitrary request metadata.
- Every roll-up carries expected/observed sample coverage and a quality state (`complete`, `partial`, `gap`, `counter_reset`). Averages and rates must not imply full coverage when samples are missing.
- Long-range queries read only the matching roll-up tier; do not transparently scan raw buckets for a seven-day view.

### Storage and recovery contract

- Keep the existing raw tier isolated. Use one long-lived TSDB per roll-up tier (or coarse daily partitions only if measured cleanup requires them); do not create a directory per minute or per five-minute roll-up window.
- Close a roll-up window only after its end plus a bounded late-sample allowance. Persist a checkpoint only after the roll-up write is durable.
- Make replay after a crash idempotent by stable `(tier, window_start, cluster, node, metric, dimension)` identity and deterministic replacement/deduplication semantics. Verify this against VictoriaMetrics behavior before implementation.
- On restart, replay only uncheckpointed closed windows from the raw tier. If raw data has already expired, expose the missing interval rather than fabricating a roll-up.
- Test exact retention boundaries, late samples, gaps, counter resets, duplicate replay, partial writes, process restart and physical disk cleanup.

### Before implementation

1. Profile the 50-node raw query with CPU and allocation profiles; separate bucket open/close, TSDB scan, sample reconstruction and response serialization.
2. Evaluate 1-hour raw partitions versus a bounded open-store cache. Measure query p50/p95, RSS, file descriptors and expiry lag; keep the thirty-minute layout unless a better trade-off is demonstrated.
3. Prototype both roll-up tiers with deterministic replay and compare disk growth/query latency against the raw baseline.
4. Set explicit performance and resource budgets from repeatable runs on the supported minimum deployment profile.

No 24-hour or seven-day retention option is implemented by this design document.
