# Diagnostics: Causal Inference & Root-Cause Learning

## Scope and collection boundary

- The existing 10-second performance sampler remains the only continuous collection path used by this work.
- Historical diagnostic observations still come from explicit Diagnostics executions. This change does not add a scheduled high-frequency diagnostic loop.
- Allocation Explain remains bounded to at most 20 unassigned shards per run and at most four concurrent requests. It is not called by the time-series learner.
- Missing, failed or stale telemetry remains unavailable evidence; it is never filled with zero or treated as a healthy observation.

## Intervention analysis

An operator can record an intervention with:

- `control_node_ids`: optional comma-separated node IDs or names that were not in the affected root-cause scope.
- `confounders`: optional key/value annotations for traffic, workload mix, deployment, topology, configuration changes and other concurrent events.

The analysis uses the five-minute windows before and after the recorded timestamp and requires at least three treated samples on each side. It calculates:

1. A segmented linear trend before and after the intervention for CPU, heap and thread-pool queue.
2. The estimated level shift at the intervention boundary.
3. When a control cohort is supplied, the control cohort's level shift and difference-in-differences (treated shift minus control shift).

A control cohort must not overlap the root cause's affected node scope. A same-cluster node cohort is supported; a separate control cluster is not yet wired into the sample retrieval path. Results are labeled as observed change / controlled observed change, never as proven causality. The current implementation does not test the parallel-trends assumption, randomize controls or remove unmeasured confounding.

## Explicit outcome review and knowledge base

- `POST /api/clusters/{id}/diagnostics/root-causes/reviews` records an append-only operator review: `confirmed`, `rejected`, or `inconclusive`.
- The root cause must exist in the cluster's recent saved diagnostic history. Its kind and predicted confidence are captured from that report rather than accepted from the client.
- `GET /api/diagnostics/knowledge-base` aggregates reviewed outcomes across clusters by root-cause kind.
- Inconclusive reviews are retained but excluded from calibration calculations. Reviews are append-only, but only the latest review for each cluster/root-cause pair counts as one calibration observation; re-reviewing the same candidate does not inflate sample size.
- Each knowledge entry reports confirmed/rejected counts, observed confirmation rate, mean predicted confidence, Brier score (`mean((confidence - outcome)^2)`, with confirmed=1 and rejected=0) and 20-point confidence reliability bins.
- Calibration is marked `measurable` only after at least 10 confirmed/rejected labels for a root-cause kind. Below that threshold, the statistics are exploratory and must not be used to automatically rewrite confidence scores.

The original diagnostic confidence remains a heuristic score. The knowledge base does not silently retrain or change it. Future calibration should first assess label consistency, sample size, class balance and temporal drift before applying a calibration transform.

## API additions

- `POST /api/clusters/{id}/diagnostics/interventions` accepts `control_node_ids` and `confounders` in addition to the original intervention fields.
- `POST /api/clusters/{id}/diagnostics/root-causes/reviews`
- `GET /api/clusters/{id}/diagnostics/root-causes/reviews`
- `GET /api/diagnostics/knowledge-base`

SQLite migrations add the new intervention metadata columns idempotently and preserve existing intervention records.

## Validation semantics

`improvement_observed` and `worsening_observed` describe unadjusted pre/post changes. `controlled_improvement_observed` and `controlled_worsening_observed` indicate a difference-in-differences contrast. Neither label establishes causality. The validation report explicitly records this limitation.
