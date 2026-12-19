# Inspect 1.3.0 Release Readiness

This document records the browser-level release acceptance contract for Inspect 1.3.0. The release tag must not be created unless all required checks pass on the exact source commit.

## Scope

- Deterministic Elasticsearch 8.15 REST mock used by Playwright; no public third-party cluster or credentials are required.
- Green, Yellow and Red cluster health; empty, large and unassigned-shard data fixtures.
- Cluster connection, overview, index inventory, index details and mappings, Cluster Explorer, Shard Analyzer and active recovery inventory.
- Global proxy create/readback/update/clear, with credentials and URL query/fragment redacted from readback.
- Dialog initial focus, input scrolling, Escape and outside-click dismissal.
- Select popup viewport bounds, Switch checked state, Popover open/dismiss behavior.
- Settings tabs, English/Simplified Chinese switching, light/dark themes, and narrow viewport layout.
- Failure evidence: screenshot, video, Playwright trace, HTML report and JUnit XML.

## Required release gates

- [x] `pnpm install --frozen-lockfile` succeeds.
- [x] Complete Vitest suite (72/72), typecheck, i18n checks, UI source gate (10/10), production build and bundle budget (126.72 KiB gzip / 150 KiB) pass.
- [x] Playwright Chromium browser suite passes (4/4, no skipped tests).
- [x] Playwright report and `test-results` are uploaded by CI even when browser tests fail (artifact upload step uses `if: always()`).
- [x] Mock service is loopback-only, deterministic, and uses no external cluster or secrets.
- [x] Go race tests, vet, formatting and actionlint pass.
- [x] Version metadata in `web/package.json` matches `v1.3.0`.
- [x] Single-binary release smoke test passes for version `1.3.0`.
- [ ] All five cross-platform release archives build; checksums and attestations verify after publication.
- [ ] GitHub Release workflow succeeds for the exact tag commit.

## Browser scenarios

| Area | Acceptance evidence |
|---|---|
| Cluster health | Green, Yellow and Red states rendered after refresh |
| Index inventory | Empty index, large index and index with unassigned shards |
| Index detail | Field mapping tree, mapping JSON and index settings surface |
| Shards / Recovery | Unassigned shard alert, shard inventory and active recovery row |
| Proxy | Save, safe readback, replace and clear; credentials never appear in DOM readback |
| Dialog | Initial focus, scrollable form, Escape and outside-click close |
| Select / Switch / Popover | Popup stays in viewport, selection changes, checked state updates, popover dismisses |
| Settings | Horizontal tabs, language, dark theme, workspace tab and 390px viewport |

## Test boundaries

- The mock validates Inspect's HTTP contract and UI handling; it does not certify a live Elasticsearch cluster, security realm, plugin, license tier, or vendor-specific behavior.
- Playwright runs Chromium on Linux. Native Safari, Firefox, Windows and macOS rendering remain separate platform checks.
- The index row selection is currently exercised through a bubbling DOM click event because the virtualized table row can be unstable under Playwright's scroll-into-view pointer action. This verifies React event wiring but is not equivalent to a hardware pointer E2E; a dedicated stable row hit-target test remains an improvement item.
- Proxy tests validate persisted configuration and redacted readback, not outbound connectivity through a real proxy server.
- No new release tag is created by the CI workflow; release publication requires an explicit `v*` tag.

## Evidence

Record the final commit SHA, CI run, Playwright test totals, bundle size, Go test/race/vet results, release workflow URL, archive checksums and attestation verification here before announcing the release.


### Published release evidence

- Release: [Inspect v1.3.0](https://github.com/sdevit/esinspector/releases/tag/v1.3.0), published 2026-12-13; not draft and not prerelease.
- Release workflow: [run 49050054722](https://github.com/sdevit/esinspector/actions/runs/49050054722) — all validate, five platform builds, SBOM, provenance, SBOM attestation, checksum and publish jobs succeeded.
- Release source commit: `77e76ebc396b3d03380e1309f4b953a40e93fefa`.
- Downloaded all six release data assets plus `SHA256SUMS`; all five archives and the SPDX SBOM pass `sha256sum -c SHA256SUMS`.
- Archive integrity and machine checks passed: Linux amd64 ELF x86-64; Linux arm64 ELF AArch64; macOS amd64 Mach-O x86_64; macOS arm64 Mach-O arm64; Windows amd64 PE x86-64.
- Linux amd64 binary extracted from the published archive passed `scripts/release-smoke.sh` for version `1.3.0` (health/version endpoint, embedded UI, API and SQLite integrity/permissions).
- SPDX 2.3 SBOM contains 337 packages.
- GitHub CLI cryptographic verification passed for both SLSA provenance (`https://slsa.dev/provenance/v1`) and SPDX SBOM (`https://spdx.dev/Document/v2.3`) attestations on each of the five archives. Certificate identity resolves to `sdevit/esinspector/.github/workflows/release.yml@refs/tags/v1.3.0` and source commit `77e76ebc396b3d03380e1309f4b953a40e93fefa`.
- Platform execution boundary: Linux amd64 was executed; Linux arm64, both macOS architectures and Windows were validated by archive integrity and binary format/architecture only, not native runtime execution.

### Published SHA256

```text
3b82f81fd0fcf2b6f189eda9737af714ea998e684e3468c781186ff85396a649  inspect_1.3.0_darwin_amd64.tar.gz
802974ee0d85c3051451cfe1b74144f1c26cc31f3c3a17fbe83ca706beb0424b  inspect_1.3.0_darwin_arm64.tar.gz
8afe103b6b5344d38a9a6ae3515c21a25270965a64da2b87566ac22090dbbde5  inspect_1.3.0_linux_amd64.tar.gz
5396674d0afc512cd7a291b32b6b1056f62d08fa2e78f360e18e13925d7e7c91  inspect_1.3.0_linux_arm64.tar.gz
55b53bca7f4876aefe36ba6a586394ec1f1aead2896ea0740af6b9c15779b289  inspect_1.3.0_windows_amd64.zip
f3a53cef790f912349199bb503cb6f12f36651d76f358cf68c5f11fba3e7a8d5  inspect_v1.3.0_sbom.spdx.json
```
