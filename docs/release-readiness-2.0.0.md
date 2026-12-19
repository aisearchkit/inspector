# Inspect 2.0.0 Release Readiness

## Release decision

- Target release: `v2.0.0` (major release: the default data root and supported environment-variable namespace changed without automatic legacy migration).
- Previous published release: `v1.4.0`.
- Candidate branch: `main`.
- Frontend package metadata: `2.0.0`.
- Candidate scope: Kibana-style Monaco DevTools Console, offline/self-hosted editor assets, workspace and inspection UX refinements, standardized Inspect data directories, and embedded VictoriaMetrics process-ownership protection.
- Publication status: preparation only. Do not create or push the tag until all exact-tag gates below pass and the release owner authorizes publication.

## User-visible scope

- Monaco-based Kibana Console editor with syntax highlighting, formatting, REST endpoint and URL parameter completion, dynamic index-name completion, Query DSL structure/value suggestions and keyboard shortcuts.
- Monaco assets are self-hosted and bundled into the single application binary; the editor does not depend on a public CDN.
- Refined navigation, dialogs, Settings navigation, Index Storage Map, Shard Analyzer, diagnostics, inspection feedback and Chinese/English localization.
- Standardized application data root under the platform-specific `inspect` directory and preference key namespace.
- Exclusive process ownership of the embedded VictoriaMetrics data root to prevent concurrent bucket pruning while another process still has active background watchers.

## Explicit limitations and upgrade disclosures

- DevTools executes one Console request at a time. Multi-request batch execution and Mapping-field-aware completion are not implemented.
- No automatic migration from the legacy `.esinspector` data root or old `ESINSPECTOR_*` environment variables is provided. Existing data is not deleted; users who need it must explicitly select the old root with `-data-dir` or restore/copy a consistent backup while Inspect is stopped. The new default is platform-specific and ends in `inspect`.
- Frontend preferences stored under the previous browser storage key are not imported.
- Only one Inspect process may use a given `performance-metrics` directory at a time. A second process must use a separate data root.
- Back up SQLite `data.db` and its `-wal` / `-shm` sidecars with Inspect stopped. Downgrading the executable does not reverse schema migrations.
- Elasticsearch, OpenSearch and Easysearch live version/security-role certification is not claimed. Arbitrary custom slow-log logger layouts and multiline JSON are not certified.
- Performance history remains capped at six hours; 24-hour/7-day roll-ups and formal production resource budgets remain deferred.
- Third-party production webhook delivery has not been live-certified and is at-least-once; receivers must deduplicate by `event_id` / `Idempotency-Key`. Keep `INSPECTOR_WEBHOOK_ENCRYPTION_KEY` stable (random, at least 32 bytes); changing it makes saved webhook URLs unreadable.
- The UI has no application login/authorization. Remote access requires a trusted authenticated TLS boundary. Cluster credentials in SQLite are not encrypted at rest.

## Candidate source and baseline evidence

- Previous release: `v1.4.0` — https://github.com/sdevit/esinspector/releases/tag/v1.4.0
- Previous storage-fix source: `9abd2acc6f03690afa58f3eed91221cb9d22fd60`.
- Code and feature baseline tested before the version-number correction: `9226ae338df12e7343c6d3310a1e8dd8e615eafc`. Final v2.0.0 version-correction commit: `a18c623db7a67aa7088a4b095c4309e2b3b611fe`.
- Core baseline CI: https://github.com/sdevit/esinspector/actions/runs/49206030369 — success (includes Playwright 10/10, Go tests/vet, versioned binary build and release smoke test).
- Final v2.0.0 candidate CI: https://github.com/sdevit/esinspector/actions/runs/49206484882 — success.
- Final v2.0.0 candidate CodeQL: https://github.com/sdevit/esinspector/actions/runs/49206485095 — success.
- Final v2.0.0 candidate Secret Scan: https://github.com/sdevit/esinspector/actions/runs/49206484858 — success.
- The exact release tag must still run the full Release workflow; main-branch evidence is not a substitute.

## Release gates

- [x] Version selected as `2.0.0` and frontend package metadata updated. The major bump follows the documented SemVer rule for incompatible configuration/data-directory changes.
- [x] Changelog includes feature scope, upgrade notes and known limitations.
- [x] README release instructions no longer recommend reusing the published `v1.4.0` tag.
- [x] Core code baseline `9226ae3` passed main CI, CodeQL and Secret Scan before the version-number correction.
- [x] Final `v2.0.0` version-correction commit `a18c623` passes main CI, CodeQL and Secret Scan.
- [ ] Review final diff, dependencies, open issues and security findings.
- [ ] Exact-tag Release workflow passes: frontend checks, Playwright, Go race tests/vet, single-binary smoke test and all five platform builds.
- [ ] Verify Linux amd64/arm64, macOS amd64/arm64 and Windows amd64 archive contents and binary formats.
- [ ] Verify all SHA256 checksums, SPDX SBOM, SLSA provenance and SBOM attestations.
- [ ] Download published assets and independently verify checksums and attestations.
- [ ] Confirm GitHub Release is public, not draft, and prerelease status matches the tag.

## Publication policy

Do not move or overwrite `v1.4.0`. Publish `v2.0.0` from the exact validated commit only after explicit release authorization. If any exact-tag gate fails, fix the source, create a new candidate commit and rerun the checks before tagging.
