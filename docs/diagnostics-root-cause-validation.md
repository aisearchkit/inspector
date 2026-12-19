# Diagnostics: Root Cause Validation & Historical Analysis

## Purpose

Root-cause candidates remain hypotheses until their behavior is observed across time or evaluated against a recorded intervention. The validation layer enriches each diagnostic report; it does not rewrite the candidate's original evidence or silently promote correlation to causation.

## Validation dimensions

- **Repeated diagnostic runs:** the last 50 saved reports are ordered chronologically and matched by stable root-cause ID.
- **Continuous metric windows:** retained node samples are evaluated for supported pressure candidates. A sustained window requires at least three qualifying samples, at least 60 seconds of span, and no sampling gap greater than 30 seconds. Current thresholds are JVM heap >= 80%, CPU >= 75%, and the combined CPU/heap thresholds for coincident pressure.
- **Appearance comparison:** CPU, heap, thread-pool queue, GC time rate and thread-pool rejection rate are compared in five-minute windows before and after the first observed candidate timestamp. Missing windows remain unavailable rather than being treated as zero.
- **Intervention comparison:** operator-recorded actions are compared over five-minute pre/post windows. Each side needs at least three samples. A >=10% change in CPU, heap or queue is labeled improvement/worsening observed; it is an association, not proof of causality.
- **Historical confidence:** candidate confidence is adjusted by historical support and data-quality coverage. This is an evidence-coverage adjustment, not a calibrated probability.

## Status semantics

| Status | Meaning |
| --- | --- |
| `candidate` | One observation; persistence is not established. |
| `persistent` | Consecutive diagnostic observations within the continuity limit or a sustained metric window. |
| `repeated` | Seen more than once, but the gap is too large to claim continuity. |
| `recurring` | The candidate disappeared in an intervening diagnostic run and later returned. |
| `resolved` | Absent from the current report and all relevant current telemetry is complete. |
| `unverified` | Absent from the current report, but relevant telemetry is missing, failed or stale. |

`duration_seconds` is the elapsed span from first to last observation. `active_duration_seconds` excludes diagnostic gaps and is supplemented by a sustained metric window when one exists.

## Intervention API

- `GET /api/clusters/{id}/diagnostics/interventions?root_cause_id=...`
- `POST /api/clusters/{id}/diagnostics/interventions`

Example request:

```json
{
  "root_cause_id": "root-cause:node:jvm-heap-pressure",
  "occurred_at": "2026-12-11T12:30:00Z",
  "title": "Reduce query concurrency",
  "action": "Reduced client-side search concurrency",
  "notes": "Operator-confirmed change"
}
```

The endpoint records an annotation only. It never executes the described operation. A root-cause ID must exist in recent saved diagnostic history, and future timestamps are rejected.

## Limitations

- Diagnostic history is bounded; the application reads at most 50 recent runs for validation.
- Performance sample comparisons are limited by the embedded metrics store's retention window.
- The first implementation uses observational pre/post comparisons. It does not control for traffic, workload mix, topology changes, deployments or concurrent actions. Therefore `intervention_associated_change` must not be displayed as causal proof.
- The follow-on implementation now adds same-cluster control-node cohorts, interrupted time-series estimates, difference-in-differences, explicit confounder annotations and operator-reviewed root-cause outcomes. See [Causal Inference & Root-Cause Learning](diagnostics-causal-learning.md). These remain observational support, not proof of causality.
