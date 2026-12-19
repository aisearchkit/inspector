# Continuous diagnostics and alert delivery (1.4.0)

## Scheduling model

Scheduled diagnostics are **opt-in per cluster**. A newly created or upgraded cluster has scheduling disabled; enabling it does not change the independent 10-second performance sampler.

- Configure with `GET/PUT /api/clusters/{id}/diagnostics/schedule`.
- Allowed interval: 60 seconds to 24 hours. The UI offers 1m, 5m, 15m, 30m and 1h presets; the API accepts any whole-second interval in range.
- Default interval shown for a new schedule: 5 minutes.
- Scheduler scans for due work every 5 seconds, starts at most one run per cluster, and acquires a global semaphore before spawning a worker. It does not accumulate an unbounded waiting goroutine queue.
- Defaults: 2 concurrent clusters, 90-second per-run timeout, up to ±30-second jitter (capped at 25% of the cluster interval), 2 complete observations before firing, 30-minute maximum backoff.
- Global safety controls:
  - `INSPECTOR_DIAGNOSTIC_TIMEOUT` (5s–5m)
  - `INSPECTOR_DIAGNOSTIC_MAX_CONCURRENT` (1–8)
  - `INSPECTOR_DIAGNOSTIC_JITTER` (0–10m)
  - `INSPECTOR_DIAGNOSTIC_MAX_BACKOFF` (at least the default 5m interval, at most 24h)
  - `INSPECTOR_DIAGNOSTIC_PENDING_OBSERVATIONS` (1–5)
- Failed runs use exponential backoff, capped at the greater of the configured maximum backoff and that cluster's schedule interval. A successful run resets the failure counter.
- Cluster deletion calls the scheduler cancellation hook immediately; the scheduler also reconciles its cluster list every 5 seconds as a safety net. Shutdown cancels the root context and waits for diagnostic workers before the server closes its stores.
- There are no separate per-node scheduled workers. Node-scoped findings are keyed by evidence entity; a complete later cluster run can resolve a node alert after that node/finding disappears.

The full diagnostic engine remains responsible for the requests inside a scheduled run. The scheduler does not run diagnostics from the 10-second metrics sampling loop.

## Alert lifecycle and data quality

The durable state machine is:

`Pending → Firing → Resolved`

- Dedupe key: cluster + rule code + evidence entity ID (finding ID is the fallback).
- A new finding enters Pending. Firing requires the configured number of **complete** consecutive observations (default 2).
- Partial, failed, missing or stale core evidence does not advance Pending and cannot resolve an existing alert. A failure in optional allocation-explain enrichment alone does not block transitions based on otherwise complete health, index and shard inventory data. Present findings may refresh their summary, but an absent finding in a partial run is not proof of recovery.
- A complete run that no longer contains a Pending alert resolves it without a recovery notification; a Firing alert creates a recovery event and notification.
- A resolved finding that returns re-enters Pending with a fresh observation window.
- Alert state, transitions and the notification outbox are written transactionally in SQLite. Resolved alert records are bounded to the newest 5,000 per cluster; active Pending/Firing alerts are not pruned. Event and delivery history are each bounded to the newest 2,000 records per cluster. Cluster deletion cascades schedule, alert, event and delivery records.
- A webhook event includes severity, title, affected entity, observed window (first/last observation), data-quality status and recommended verification. It is an investigation aid, not a root-cause assertion.

## Webhook security and delivery

Configure in Global Settings → Network → Diagnostic alert webhook.

- Set a random `INSPECTOR_WEBHOOK_ENCRYPTION_KEY` of at least 32 bytes on the server before saving a URL. The URL is encrypted with AES-256-GCM using a SHA-256-derived key and is never returned by the settings API. Keep the key stable across restarts, backups and restores. Losing/changing it makes the saved URL undecryptable; clear and reconfigure it after key loss.
- Only HTTPS DNS hostnames on port 443 are accepted. IP literals, userinfo and URL fragments are rejected. Every DNS answer must be public; loopback, private, link-local, multicast, carrier-grade NAT and reserved/documentation ranges are blocked.
- The sender resolves again for each delivery, pins the validated IP addresses in its dialer (mitigating DNS rebinding), does not use environment proxies and never follows redirects. TLS hostname verification remains enabled (TLS 1.2 minimum).
- Requests have an 8-second timeout. Response bodies are read only up to 4 KiB. Error history stores sanitized error text/status, never the URL or response body.
- Delivery is asynchronous. The worker polls every 3 seconds, sends one item at a time, and retries at most 5 attempts with exponential delays (30s, 60s, 120s, 240s). A crashed `sending` item becomes eligible again after its 2-minute lease. Final state is `sent` or `failed`; intermediate states are `queued`, `sending` and `retry`. Delivery is at-least-once: each event includes a stable `event_id` and `Idempotency-Key` header so receivers can deduplicate a send that succeeded just before a process crash.
- The “Send test notification” action sends a one-off test payload and reports the result; it does not create an alert transition.

## API

- `GET /api/clusters/{id}/diagnostics/schedule`
- `PUT /api/clusters/{id}/diagnostics/schedule` — `{ "enabled": true, "interval_seconds": 300 }`
- `GET /api/clusters/{id}/alerts?state=pending|firing|resolved`
- `GET /api/clusters/{id}/alerts/events`
- `GET /api/clusters/{id}/alerts/notifications`
- `GET /api/notifications/webhook` — configured boolean only
- `PUT /api/notifications/webhook` — `{ "url": "https://..." }`; empty URL clears the configuration
- `POST /api/notifications/webhook/test`

## Verification scope and limitations

Unit, SQLite, API, race and Playwright tests exercise schedule opt-in/validation, bounded concurrency, cancellation, state transitions, partial-evidence behavior, outbox persistence, retry behavior, encryption, DNS/SSRF rejection and UI workflows. Webhook delivery to an actual third-party endpoint has not been live-certified. Keep schedules disabled until the target cluster's diagnostic request load has been reviewed. The web application still has no built-in user authentication; expose it only behind a trusted authenticated TLS boundary.
