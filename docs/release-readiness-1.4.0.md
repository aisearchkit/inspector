# Inspect 1.4.0 Release Readiness

**Status: RELEASED — all exact-tag gates and published-asset verification passed.**

This record distinguishes completed v1.4.0 functionality from explicitly deferred roadmap work. A green main-branch CI run is necessary but does not substitute for the exact-tag Release workflow and artifact verification.

## Release decision and scope

The release ships the completed performance trend analysis (up to six hours), offline slow-log import/correlation, and opt-in continuous diagnostics/alerting with secure webhook delivery. The release owner has directed publication of this scope. The following work is deferred beyond 1.4.0 and remains incomplete:

- 24-hour/7-day roll-up tiers and long-retention resource budgets.
- Cross-node baseline comparisons and richer anomaly context.
- Sanitized product/version slow-log corpus and live logger-layout verification.
- Safe Operations Preview (typed operation catalog, impact preview, explicit confirmation and immutable audit).
- Live Elasticsearch/OpenSearch/Easysearch version and security-role certification.
- Third-party production webhook endpoint certification.

## Candidate source

- Branch: `main`
- Previous published release: `v1.3.0`
- Target release: `v1.4.0`
- Frontend package metadata: `1.4.0`
- Exact release source commit: `b4e831fef69f82183c20a49c33ed1e8fd1d15e97`.
- Annotated tag `v1.4.0` points to the exact release source commit above.

## Completed feature scope

- Performance Analyzer history through 6 hours, 2h/6h query windows, Offline Analysis export and node/thread-pool trend analysis.
- Synthetic 1/10/50-node six-hour storage benchmark; new writes use 30-minute buckets and retain compatibility with legacy five-minute bucket data.
- Offline slow-log import for JSON/NDJSON and common Java text formats, redaction, bounded parsing and cautious GC/performance correlation.
- Opt-in scheduled diagnostics, bounded concurrency, timeout/jitter/backoff/cancellation, persistent Pending/Firing/Resolved alert lifecycle, deduplication and secure webhook delivery queue/history.

## Known limitations to disclose

- No live Elasticsearch, OpenSearch or Easysearch version/security-role certification is claimed. Slow-log parser supports documented common formats; arbitrary custom logger layouts and multiline JSON are not certified.
- Six-hour storage benchmark uses synthetic data. The observed test-process RSS is not a production-service memory acceptance result. Raw retention remains capped at six hours; 24-hour/7-day tiers are not implemented.
- No third-party production webhook endpoint has been live-certified. Delivery is at-least-once; receivers should deduplicate by `event_id` / `Idempotency-Key`.
- `INSPECTOR_WEBHOOK_ENCRYPTION_KEY` must be a stable random value of at least 32 bytes and retained across restarts/backups; changing it makes saved webhook URLs unreadable.
- The web UI has no application login/authorization. Remote access requires a trusted authenticated TLS boundary.
- Cluster credentials in SQLite are not encrypted at rest; protect the database, WAL/SHM files and backups.
- Webhook targets are restricted to public HTTPS DNS endpoints on port 443; private-network destinations are intentionally blocked.

## Main-branch evidence

The audited main commit `fd6d965` passed CI, CodeQL and Secret Scan. The release-preparation commit must pass the same workflows before tagging. These development checks do not replace the exact-tag Release workflow.

## Exact-tag release gates

- [x] Deferred work is explicitly identified in the roadmap and release notes.
- [x] `web/package.json` and lockfile are synchronized for version `1.4.0`.
- [x] Changelog moved to dated `1.4.0` heading with upgrade notes and known limitations.
- [x] README and installation/release docs updated for the 1.4.0 release.
- [x] Representative v1.3.0 database upgrade/migration verified using the published v1.3.0 Linux amd64 binary to create the database, then opening it with the v1.4.0 candidate; integrity, new tables, saved cluster and credential fields preserved.
- [x] Full Release workflow passes on exact tag, including Playwright, Go race/vet, single-binary smoke test and five-platform cross-build.
- [x] All five archives and SPDX SBOM pass SHA256 verification and archive/architecture checks.
- [x] SPDX SBOM and SLSA provenance/SBOM attestations cryptographically verify for all five release archives.
- [x] Linux amd64 packaged binary passes the release smoke test; other platforms are validated by archive integrity and binary format/architecture, not native runtime execution.

## Upgrade and rollback

Stop Inspect before making a consistent backup of the SQLite database and its `-wal` / `-shm` sidecars. Startup applies compatible schema migrations. A downgrade of the executable does not reverse database migrations; restore the pre-upgrade database backup if rollback is required. A migration check used the actual published v1.3.0 Linux amd64 binary to initialize a fresh v1.3.0 SQLite database, inserted a representative saved cluster, then opened that same database with the v1.4.0 candidate. Startup succeeded, `PRAGMA integrity_check` returned `ok`, expected diagnostic/notification tables were present, and the saved cluster endpoint, username, password and product metadata were preserved. This is a representative schema/data migration test, not a production customer database test.

## Publication evidence

- GitHub Release: [Inspect v1.4.0](https://github.com/sdevit/esinspector/releases/tag/v1.4.0), published 2026-12-13; public, not draft and not prerelease.
- Exact-tag Release workflow: [run 49177032718](https://github.com/sdevit/esinspector/actions/runs/49177032718) — Validate source, all five platform builds, SPDX SBOM generation, provenance attestation, SBOM attestation, checksum generation and publish all succeeded.
- Exact-tag main CI: [run 49176780115](https://github.com/sdevit/esinspector/actions/runs/49176780115) — success. CodeQL: [run 49176779910](https://github.com/sdevit/esinspector/actions/runs/49176779910) — success. Secret Scan: [run 49176780032](https://github.com/sdevit/esinspector/actions/runs/49176780032) — success.
- Downloaded all seven release assets. All five archives and the SPDX SBOM pass `sha256sum -c SHA256SUMS`.
- Archive contents include executable, README, LICENSE, NOTICE, CHANGELOG and this release-readiness document. Binary headers verified: Linux amd64 ELF x86-64; Linux arm64 ELF AArch64; macOS amd64 Mach-O x86_64; macOS arm64 Mach-O arm64; Windows amd64 PE x86-64.
- Linux amd64 binary extracted from the published archive passed `scripts/release-smoke.sh` for version `1.4.0` (health/version endpoint, embedded UI, API and SQLite integrity/permissions). Other four platforms were not natively executed.
- SPDX 2.3 SBOM contains 337 packages.
- GitHub CLI 2.107.0 cryptographic verification passed for SLSA provenance (`https://slsa.dev/provenance/v1`) and SPDX SBOM (`https://spdx.dev/Document/v2.3`) attestations for each of the five archives. Verified certificate issuer is `https://token.actions.githubusercontent.com`; signer identity is `sdevit/esinspector/.github/workflows/release.yml@refs/tags/v1.4.0`; source commit is `b4e831fef69f82183c20a49c33ed1e8fd1d15e97`.

### Published SHA256

```text
b47149308f894e54722774311b6be3b51f6c8c3db4857b8adf199f406f3000ac  inspect_1.4.0_darwin_amd64.tar.gz
7582eaeb9aa4063a1cfb20e6d0c71dffb08142670782b7869f40d1bbacc86d6f  inspect_1.4.0_darwin_arm64.tar.gz
7d7aa5b3a8cdcb124265ca1051a19d4b470736691c623a13a592aa9bc03e685b  inspect_1.4.0_linux_amd64.tar.gz
2958cc304e9df5b7c7bc7225984abc148cb71a5dcaf892e5e70352d4c1bb0514  inspect_1.4.0_linux_arm64.tar.gz
cda47080739823166cb06145b8ebdd5a4c415f98ab6dd287183365dbdc49c598  inspect_1.4.0_windows_amd64.zip
6e9a7efc941a3a84bc3841c2846199c8f7029ff60d6320f6e05fee879157eca1  inspect_v1.4.0_sbom.spdx.json
```
