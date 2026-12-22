# Diagnostics SQLite query benchmark — v0.2.0

## Scope and method

- Synthetic `diagnostic_runs` history rows in the embedded SQLite database.
- Separate fixtures of 10,000 and 100,000 rows.
- 50 rows per page; `generated_at DESC` ordering with the repository's stable `id DESC` tie-breaker.
- 30 measured requests after one warm-up for each query shape: first page, deep page, and filtered first page (`finding_count = 7`).
- Reported percentiles use nearest-rank ordering (p50 = sorted sample 15/30, p95 = sorted sample 29/30).
- Process CPU, Go heap delta, heap system allocation and Linux RSS are sampled across fixture load and query execution. They are process-level observations, not per-request attribution.
- Dataset is synthetic and local to the Box Linux environment; this is not a production-cluster benchmark.

## Results

| Rows | Fixture load | First page p50 / p95 | Deep page p50 / p95 | Filtered p50 / p95 |
|---:|---:|---:|---:|---:|
| 10,000 | 46.8 ms | 1.54 / 1.92 ms | 2.07 / 3.53 ms | 5.57 / 8.30 ms |
| 100,000 | 585.2 ms | 25.31 / 33.77 ms | 28.85 / 41.83 ms | 63.80 / 81.30 ms |

| Rows | Process CPU | Heap allocation delta | Heap system | RSS |
|---:|---:|---:|---:|---:|
| 10,000 | 370 ms | 163,216 B | 7.73 MB | 19.84 MB |
| 100,000 | 4.37 s | 1,503,920 B | 7.47 MB | 21.53 MB |

## Interpretation

- Stable time-ordered page reads remain bounded to 50 returned rows. Deep offset paging is slower than the first page, as expected, but remains below 42 ms p95 in this synthetic 100k-row run.
- The filtered count/page path is the slowest path at 100k rows (81.30 ms p95). `finding_count` is not currently a selective composite index; if this filter becomes a primary UI workflow, add a measured index rather than indexing every possible field pre-emptively.
- RSS is process-wide and includes Go runtime, SQLite, test harness and fixtures. It is not the incremental memory cost of a 100k-row query.
- No formal SLO is claimed yet. These numbers are a baseline to compare against after browser-level testing and representative production data distributions.

## Reproduction

```bash
INSPECTOR_RUN_DIAGNOSTICS_BENCHMARK=1 go test ./internal/infrastructure/persistence/sqlite -run '^TestDiagnosticHistoryScaleBenchmark$' -count=1 -v
```
