# Inspect 2.2.0 Release Readiness

## Release decision

- Target release: `v2.2.0` (minor release; additive Node Explorer capability and workflow/UI improvements).
- Previous published release: `v2.1.0`.
- Candidate branch: `main`.
- Frontend package metadata: `2.2.0`.
- Candidate scope: Node Explorer, DevTools interaction, Index Storage Map details, table sorting/layout, Performance and Offline Analysis navigation, shared UI refinements and bilingual copy.
- Publication status: explicitly requested by the release owner; publish only from the exact commit that passes the release workflow.

## User-visible scope

- Adds a dedicated Node Explorer page between Overview and Indices, using the existing cluster nodes API. It shows node identity/roles, JVM heap, CPU and disk pressure, plus thread-pool active/queued/rejected counters.
- Adds node search, refresh, loading/error/empty states and Chinese/English localization.
- Improves DevTools run/format/Copy as cURL interactions and applies the application theme to the editor.
- Moves Index Storage Map details into a themed side drawer and refines tile presentation.
- Fixes index table sorting with explicit numeric/natural ordering, stable null placement and accessible sort state.
- Improves shard table alignment, Performance node comparison and Offline Analysis tab navigation.
- Standardizes refresh controls as icon-only actions and refines shared form/data-grid/workspace styling.

## Explicit limitations and upgrade disclosures

- Node Explorer consumes the existing Elasticsearch-compatible nodes API. The release does not claim live certification across all Elasticsearch, OpenSearch or Easysearch versions and security-role combinations; browser acceptance uses deterministic fixtures.
- Runtime Profile remains a lightweight read-only monitor, not a full pprof capture/analysis interface. Process RSS is currently populated on Linux only.
- No application-level login/authorization is provided. Remote access requires a trusted authenticated TLS boundary. Cluster credentials in SQLite are not encrypted at rest.
- Existing data layout and schema are unchanged by this release. Back up SQLite `data.db` and its `-wal` / `-shm` sidecars with Inspect stopped; downgrading the executable does not reverse schema migrations.

## Release gates

- [x] Version selected as `2.2.0` and frontend package metadata updated.
- [x] Changelog and README release metadata updated.
- [x] Release scope and known limitations documented.
- [ ] Review final diff, dependency changes and security-sensitive behavior.
- [ ] Exact-tag Release workflow passes frontend checks, Playwright, Go race tests/vet, single-binary smoke test and all five platform builds.
- [ ] Verify Linux amd64/arm64, macOS amd64/arm64 and Windows amd64 archives.
- [ ] Verify SHA256 checksums, SPDX SBOM and build/SBOM attestations.
- [ ] Verify published GitHub Release and downloadable assets.

## Publication policy

Publish `v2.2.0` from the exact validated commit. Do not move or overwrite prior tags. If an exact-tag gate fails, fix the source, create a new candidate commit and rerun validation before publishing.
