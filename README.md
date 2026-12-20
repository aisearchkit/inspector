# Inspect

[![CI](https://github.com/aisearchkit/inspector/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/aisearchkit/inspector/actions/workflows/ci.yml)
[![Latest Release](https://img.shields.io/github/v/release/aisearchkit/inspector)](https://github.com/aisearchkit/inspector/releases/latest)
[![GitHub Issues](https://img.shields.io/github/issues/aisearchkit/inspector)](https://github.com/aisearchkit/inspector/issues)
[![License](https://img.shields.io/github/license/aisearchkit/inspector)](LICENSE)

**Current release:** [v0.1.2](https://github.com/aisearchkit/inspector/releases/tag/v0.1.2)

**License:** [Apache License 2.0](LICENSE)

Inspect is a local-first inspection and operations console for Elasticsearch, OpenSearch and Easysearch.

## Features

- Connect clusters using no authentication, Basic Auth or API Key; automatic product detection with an explicit engine override for ambiguous compatibility modes.
- Cluster overview: version, nodes, indices, shards, JVM heap and disk metrics.
- Index explorer with filtering, sortable/configurable columns, per-index field counts and expandable deep-dive details.
- Index profiler: recursively browsable mapping field tree (including object/multi-fields/runtime fields), field-type distribution, index settings, aliases, document/store statistics, indexing/search counters, segment and cache/merge metrics, plus raw mapping JSON.
- Cluster Explorer: node roles and resource pressure, per-node shard placement, cluster settings, and a cluster-wide topology view.
- Shard Analyzer: server-filtered and paginated primary/replica inventory, unassigned reasons, relocating/initializing states, and active recovery stages with file/byte/translog progress.
- Node Explorer: searchable node inventory with roles, JVM heap/CPU/disk pressure and thread-pool activity/queue/rejection metrics.
- Scenario-based baseline inspections for red/yellow cluster health, JVM pressure, unassigned/high shard counts, zero-replica indices, oversized/undersized primary shards and deleted-document ratios.
- Diagnostics rule engine correlates live cluster health, shard placement/allocation, per-node JVM and thread-pool telemetry, index statistics, and saved inspection history into evidence-backed findings with severity, confidence, root-cause context and remediation guidance (`GET /api/clusters/{id}/diagnostics`). Partial optional telemetry failures are reported alongside findings instead of discarding the entire report.
- Inspection runs persist complete findings, evidence and remediation guidance; historical runs can be expanded and filtered by severity.
- Inspection history, diagnostic reports, configuration, DevTools history and operation audit persisted in SQLite.
- Guided DevTools console with API path suggestions, request examples, endpoint-aware hints, JSON request bodies, response formatting, status and latency.
- DevTools request history persisted in SQLite; guided mode allows GET and an explicit allowlist of read-only POST APIs.
- Explicit 15-minute operation mode for mutating DevTools requests, with a warning before enabling and a separate per-request confirmation.
- SQLite operation audit log records mutation attempts, request payloads, HTTP status, duration, outcome and confirmation state.
- Offline Analysis: export a versioned evidence bundle without cluster credentials/endpoints; import JVM GC and Elasticsearch/OpenSearch/Easysearch slow logs locally with query-literal redaction and bounded telemetry correlation.
- Performance Analyzer: embedded VictoriaMetrics storage with restart persistence, configurable retention up to 6 hours, and 5m/15m/30m/60m/2h/6h analysis windows.
- Internationalized UI and diagnostic messages (Simplified Chinese and English).
- Single-binary distribution: Vite builds into `web/.public`, then Go embeds the frontend at compile time.

## Releases and dependency updates

- Dependabot checks GitHub Actions, Go modules and pnpm-locked frontend dependencies weekly, grouping related updates into pull requests.
- Pushing a `v*` tag runs the release pipeline: frontend/backend validation, deterministic Elasticsearch-backed Playwright browser acceptance, cross-compilation and GitHub Release publication.
- Release archives are provided for Linux (amd64/arm64), macOS (amd64/arm64) and Windows (amd64), with a `SHA256SUMS` file.
- To rebuild an existing tagged release, run the **Release** workflow manually and provide its tag.

The [Performance Analyzer trend semantics](docs/performance-analysis.md) documents node comparisons and thread-pool hotspot interpretation ([简体中文](docs/performance-analysis.zh-CN.md)); [performance storage architecture](docs/performance-storage.md) describes the current implementation. Release notes are in [CHANGELOG.md](CHANGELOG.md). See [Release Process](docs/release-process.md), [CONTRIBUTING.md](CONTRIBUTING.md), [SECURITY.md](SECURITY.md) and [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md) for release, contribution and security guidance.

Create a release by pushing a version tag, for example:

```bash
git tag v0.1.2
git push origin v0.1.2
```

## Development

Requirements: Go 1.27.5 (module language version 1.27.4), Node.js 22, Corepack and pnpm 10.32.1 (pinned in `web/package.json`).

```bash
make web
make test
make build
./inspect
```

For browser-level release acceptance, build the embedded frontend, install Playwright Chromium once, then run:

```bash
cd web
pnpm install --frozen-lockfile
pnpm run build
pnpm exec playwright install chromium
pnpm run test:e2e
```

The product name and executable are `Inspect` / `inspect`; the default listener is `127.0.0.1:8080` and the default data directory is the operating-system user data directory under `inspect` (for example, `~/.local/share/inspect` on Linux, `~/Library/Application Support/inspect` on macOS, and `%LOCALAPPDATA%\inspect` on Windows; Linux honors an absolute `XDG_DATA_HOME`). SQLite is stored as `data.db`, and embedded performance history is stored in `performance-metrics/`. Override the root with `-data-dir` or `INSPECTOR_DATA_DIR`; individual stores can be overridden with `-db` / `INSPECTOR_DB` and `-metrics-dir` / `INSPECTOR_METRICS_DIR` (database file permissions are restricted to the current user). Cluster credentials are stored in SQLite and are **not encrypted at rest**; protect the database, WAL/SHM files and backups with operating-system permissions and encryption at rest where required. Binding to localhost is intentional: the UI has no login or application-level user authentication, so do not expose it to an untrusted network. HTTPS and access control for remote deployments must be provided by a trusted reverse proxy/network boundary. TLS certificate verification can be disabled per cluster; use that option only for controlled environments. To listen on another interface, set `INSPECTOR_LISTEN` or pass `-listen` and protect access at the network layer.

See [Slow-log Analysis](docs/performance-slow-logs.md) ([简体中文](docs/performance-slow-logs.zh-CN.md)) for supported offline import formats, redaction and correlation limits. See the [Installation and Upgrade Guide](docs/installation.md), [Troubleshooting Guide](docs/troubleshooting.md), and [Platform and Search Engine Adapters](docs/architecture/platform-and-engines.md) for engine identification, compatibility boundaries and the planned adapter ports. See the [Search Engine Compatibility Matrix](docs/architecture/engine-compatibility-matrix.md) for the live contract test and current verification status.

## Stack

- Backend: Go 1.27.5, Fiber v2, SQLite (`modernc.org/sqlite`).
- Frontend: React, TypeScript, Vite 7, TanStack Router/Query/Table/Virtual, Base UI, Tailwind CSS 4, Lucide React.
- Package management: pnpm 10.32.1 with the committed `web/pnpm-lock.yaml`; use frozen-lockfile installs.
- Internationalization: i18next + react-i18next with Simplified Chinese (`zh-CN`) and English (`en-US`); browser locale is used on first launch and the language preference is saved locally.
- Distribution: Vite output `web/.public/`, embedded by `static.go`.

## Architecture

The repository is organized as a Go backend and an independently buildable frontend:

```text
.
├── internal/
│   ├── application/
│   │   ├── cluster/             # Cluster lifecycle and explorer use cases
│   │   ├── inspection/          # Inspection history and diagnostics orchestration
│   │   └── devtools/            # Guided DevTools and operation-mode use cases
│   ├── diagnostics/             # Independent diagnostic rules and evidence correlation engine
│   ├── domain/                  # Persistence- and transport-independent domain models
│   ├── httpapi/                 # HTTP routes, request/response contracts
│   ├── infrastructure/
│   │   └── persistence/sqlite/  # SQLite adapter and schema initialization
│   ├── inspection/              # Legacy baseline inspection rules
│   ├── engines/compat/          # Shared Elasticsearch-compatible REST adapter
│   ├── platform/
│   │   ├── config/              # Product-neutral process configuration
│   │   ├── engine/              # Search distribution identity and metadata
│   │   ├── httpclient/          # Shared outbound transport and proxy policy
│   │   └── httpserver/          # Fiber application and middleware
│   └── repository/              # Persistence ports consumed by application services
├── web/
│   ├── src/
│   │   ├── features/            # Feature-oriented UI modules
│   │   ├── pages/               # Application pages and composition
│   │   ├── services/            # Backend API client
│   │   └── shared/              # Shared formatting and UI utilities
│   ├── public/
│   └── package.json
├── main.go
└── static.go                    # Embeds web/.public into the Go binary
```

The frontend is built from `web/` (`make web`, `make dev`, `make test-web`). Its generated `web/.public` directory is embedded by Go, preserving the single-binary deployment model. Frontend server state is managed by TanStack Query (query caching, refetching and invalidation); persisted browser preferences and the in-memory GC/slow-log analysis session use small `useSyncExternalStore` stores; transient form, editor and panel state stays local to each feature. UI copy is translated through paired `zh-CN`/`en-US` catalogs; feature catalogs are loaded with their lazy feature chunks to protect the initial JavaScript budget. Diagnostic, inspection and performance findings expose stable `message_code` plus structured `message_params`; the frontend resolves locale-specific templates by semantic code and retains legacy English text fields for API/history compatibility. The HTTP runtime is Fiber v2 with recovery, request ID, access logging and compression middleware. Existing API handlers are adapted at the transport boundary during the migration, keeping API semantics stable while allowing route handlers and domain services to be migrated incrementally.

Backend dependencies point inward: domain models and repository ports do not depend on SQLite or HTTP. Application use cases are split by business capability; `infrastructure/persistence/sqlite` is the concrete repository adapter, `engines/compat` owns shared Elasticsearch-compatible API access; `platform` owns cross-cutting runtime services and identifies Elasticsearch, OpenSearch and Easysearch without coupling diagnostic rules to a vendor, and `diagnostics` evaluates immutable snapshots without knowing how telemetry was collected. `GET /api/clusters/{id}/diagnostics` assembles timestamped observations and prior inspection evidence into a diagnostic report. Feature UI code belongs under `web/src/features/<feature>` rather than growing the application page into a monolith.

## Project governance and community

Inspect welcomes focused, evidence-backed contributions. Please read [CONTRIBUTING.md](CONTRIBUTING.md) before opening a pull request. Bug reports and feature proposals use the GitHub issue forms. Security issues must be reported privately; see [SECURITY.md](SECURITY.md). Project decision-making and release responsibilities are described in [GOVERNANCE.md](GOVERNANCE.md).

## Runtime Profile

The live **Runtime Profile** monitor is enabled by default. To disable it in production only, set `INSPECTOR_ENV=production` and `INSPECTOR_PROFILE_ENABLED=false`, then restart. See [Runtime Profile](docs/runtime-profile.md).
