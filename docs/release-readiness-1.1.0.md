# Inspect 1.1.0 Release Readiness

This document is the release gate and evidence record for 1.1.0. A checked item must have reproducible evidence; an unrun or skipped check is not a pass. The final `v1.1.0` tag must not be pushed until all required gates are complete.

## Release scope / feature inventory

| Area | 1.1.0 scope | Evidence / boundary |
|---|---|---|
| Cluster Explorer | Cluster overview, node roles/resources, shard placement, settings and topology | Automated backend/API and frontend tests; live engine certification is separate |
| Index Explorer / Profiler | Searchable index inventory, details, mappings, settings, aliases, document/store and performance counters | Index inventory uses the shared CAT-compatible implementation |
| Index Storage Map | Treemap sized by reported index storage | Values are only as accurate as upstream store-size telemetry |
| Shard Analyzer | Server-side filtering/sorting/pagination, virtualized table, unassigned reasons and recovery progress | ES `_cat/shards` still returns a complete upstream snapshot; pagination reduces browser payload/DOM, not upstream collection cost |
| Diagnostics | Rule manifest, evidence correlation, severity/confidence, remediation and persisted history | Findings are evidence-backed heuristics, not automatic proof of root cause |
| Performance Analyzer | Embedded VictoriaMetrics storage, query, restart recovery and retention cleanup | Validate data-directory ownership, disk capacity and retention on deployment |
| DevTools | Guided read-only requests, request history, explicit time-limited mutation mode and per-request confirmation/audit | UI is not an authorization boundary; protect the listener and database |
| Offline Analysis | Versioned JSON evidence export and local GC log import | Bundle may contain operationally sensitive topology, names, addresses, metrics and notes; review before sharing |
| GC analysis | HotSpot unified and common legacy pause records, optional gzip, bounded file/event limits | Parser coverage depends on JVM, collector and log format |
| Internationalization | Simplified Chinese and English UI/diagnostic messages | Both catalogs and source keys checked in CI |
| Distribution | Embedded frontend in one Go binary; Linux amd64/arm64, macOS amd64/arm64, Windows amd64 archives | Archive build/format checks are not equivalent to running each binary on its native OS |

## Engine support statement

- Elasticsearch, OpenSearch and Easysearch have separate adapter registrations and endpoint-profile ownership.
- Their current business operations and normalized response conversion still share `internal/engines/compat`.
- Existing per-product fixtures are synthetic root-identity fixtures only. They are not captured vendor responses.
- No live product/version/security profile is currently certified. A skipped integration test is **not verified**.
- Do not claim independent wire-protocol implementations or full feature parity for the three products. See `architecture/engine-compatibility-matrix.md`.

## Known limitations and operator warnings

1. SQLite stores cluster usernames, passwords and API keys in plaintext. The database is chmod 0600 on creation, but credentials are **not encrypted at rest**. Protect the database, `-wal`/`-shm` files, backups and host volume; use host/disk encryption where required. Do not share database files or backups casually.
2. The UI has no login or application-level user/role model. The default listener is loopback. Remote access requires a trusted reverse proxy/network boundary with authentication, TLS and access controls. Never expose the listener directly to an untrusted network.
3. Per-cluster TLS verification bypass is available for controlled/self-signed environments and weakens server identity verification. Avoid it in production unless the risk is accepted.
4. Shard pagination is applied after the complete CAT shard snapshot is collected from the cluster. It does not currently reduce upstream response volume or collection work.
5. Engine capabilities describe implemented operations, not effective privileges. API permissions and product/version differences may cause runtime failures.
6. Diagnostics provide hypotheses and remediation guidance; validate against raw evidence and operational context before making changes.
7. Offline evidence exports can contain internal node addresses, names, topology, metrics and review notes even though credentials and connection endpoints are excluded.
8. GC import is bounded (50 MiB input/compressed, 64 MiB expanded, 25,000 retained recognized events per file); capped input is explicitly partial.
9. Performance history is retained for a bounded window (default 60 minutes); it is not a long-term metrics backend.

## Required release gates

- [x] Feature inventory, release notes and known limitations reviewed and included in the published release source.
- [x] Frontend package metadata and versioned binary `/api/health` report `1.1.0` in local build/smoke test.
- [x] CI and Release workflow passed from the exact `v1.1.0` source commit: frontend typecheck/i18n/tests/build/bundle budget, Go race tests, vet, single-binary smoke test and all five archive builds.
- [x] Linux/amd64 native single-binary smoke test passes: startup, health/version, cluster list, diagnostics catalog, embedded UI, SQLite integrity/schema and restrictive database file mode.
- [x] Upgrade test using the `v1.0.0` SQLite schema preserves cluster credentials/configuration, inspection history, diagnostic runs/interventions and operation audit while applying additive schema changes.
- [x] SQLite data-security behavior and warnings documented; no claim of encryption at rest.
- [x] All five published target archives downloaded and independently checked: Linux amd64/arm64, macOS amd64/arm64 and Windows amd64. Archive integrity, executable headers/architectures and SHA256 checksums verified. Only Linux/amd64 has native runtime smoke evidence so far.
- [x] Final release tag `v1.1.0` was created after CI and local acceptance passed; GitHub Release assets and checksums were downloaded and verified after publication.

## Evidence record

| Gate | Result | Evidence |
|---|---|---|
| CI / Release pipeline | Pass | https://github.com/sdevit/esinspector/actions/runs/48961947460 — release source commit `776971bc3e6ecea35461f944ccbf11b25fe8a16f`; validate, five builds and publish all succeeded |
| Native binary smoke | Pass (Linux/amd64) | Release workflow job `Validate source`, step `Smoke test single binary`; `scripts/release-smoke.sh ./inspector 1.1.0` |
| v1.0.0 database upgrade | Pass (schema-derived fixture) | `TestUpgradeFromV100PreservesOperationalDataAndRestrictsDatabaseMode` |
| Linux amd64 archive | Pass (release workflow + downloaded asset) | ELF x86-64 executable header and archive contents verified; SHA256 verified |
| Linux arm64 archive | Pass (release workflow + downloaded asset) | ELF aarch64 executable header and archive contents verified; SHA256 verified |
| macOS amd64 archive | Pass (release workflow + downloaded asset) | Mach-O x86_64 executable header and archive contents verified; SHA256 verified |
| macOS arm64 archive | Pass (release workflow + downloaded asset) | Mach-O arm64 executable header and archive contents verified; SHA256 verified |
| Windows amd64 archive | Pass (release workflow + downloaded asset) | Release archive ZIP integrity and PE32+ x86-64 header verified; SHA256 verified |
| GitHub Release | Published | https://github.com/sdevit/esinspector/releases/tag/v1.1.0 — all five archives and `SHA256SUMS` downloaded; all five checksums passed |
| Live engine certification | Not verified | No real endpoints configured; not a 1.1.0 release gate for the compatibility-baseline claim |
