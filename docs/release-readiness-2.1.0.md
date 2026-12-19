# Inspect 2.1.0 Release Readiness

## Release decision

- Target release: `v2.1.0` (minor release; additive runtime observability and index visualization/performance improvements).
- Previous published release: `v2.0.0`.
- Candidate branch: `main`.
- Frontend package metadata: `2.1.0`.
- Candidate scope: Runtime Profile, Index Storage Map rendering and theme refinements, large-index treemap responsiveness, and index health indicators.
- Publication status: authorized by the release owner; publish only from the exact commit that passes the release workflow.

## User-visible scope

- Runtime Profile page is available without an Elasticsearch connection and polls process metrics every two seconds while active. It shows RSS (Linux), Go heap/runtime memory, goroutines, process CPU, allocation rate and GC/runtime counters; the browser retains at most 60 recent samples.
- Runtime Profile is enabled by default. It can only be disabled in production with `INSPECTOR_ENV=production INSPECTOR_PROFILE_ENABLED=false`; restart is required.
- Index Storage Map uses a distinct multi-color palette and canvas rendering. Rectangle area remains proportional to index storage size.
- Treemap layout uses an iterative algorithm and includes a 50,000-index stress acceptance test.
- Index health is represented by accessible green/amber/red indicators. Storage-map detail popups respect the configured dark theme.
- Runtime Profile and related UI copy are localized in Simplified Chinese and English.

## Explicit limitations and upgrade disclosures

- Process RSS is populated on Linux only. On macOS and Windows, RSS is unavailable; Go runtime memory metrics remain available.
- Runtime Profile is a lightweight read-only monitor, not a full pprof capture/analysis interface. It does not expose raw heap dumps, goroutine stacks or pprof control endpoints.
- Sampling is request-driven by the active browser page and retains the latest 60 samples in browser memory; samples are not persisted to SQLite or VictoriaMetrics.
- Runtime Profile's production opt-out takes effect after process restart. The opt-out is deliberately ignored outside `INSPECTOR_ENV=production`.
- No application-level login/authorization is provided. Remote access requires a trusted authenticated TLS boundary. Cluster credentials in SQLite are not encrypted at rest.
- Existing v2.0.0 data layout and upgrade/backup requirements are unchanged. Back up SQLite `data.db` and its `-wal` / `-shm` sidecars with Inspect stopped; downgrading the executable does not reverse schema migrations.
- Elasticsearch, OpenSearch and Easysearch live version/security-role certification is not claimed. Performance history remains capped at six hours; longer roll-up tiers remain deferred.

## Release gates

- [x] Version selected as `2.1.0` and frontend package metadata updated.
- [x] Changelog includes scope and known limitations.
- [x] Runtime Profile configuration and Linux-only RSS limitation documented.
- [ ] Review final diff, dependency changes and security-sensitive behavior.
- [ ] Exact-tag Release workflow passes frontend checks, Playwright, Go race tests/vet, single-binary smoke test and all five platform builds.
- [ ] Verify Linux amd64/arm64, macOS amd64/arm64 and Windows amd64 archives.
- [ ] Verify SHA256 checksums, SPDX SBOM and build/SBOM attestations.
- [ ] Verify published GitHub Release and downloadable assets.

## Publication policy

Publish `v2.1.0` from the exact validated commit. Do not move or overwrite prior tags. If an exact-tag gate fails, fix the source, create a new candidate commit and rerun validation before publishing.
