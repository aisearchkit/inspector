# Release Process

## Versioning

Inspect follows Semantic Versioning (`MAJOR.MINOR.PATCH`) and publishes tags as `vMAJOR.MINOR.PATCH`.

- **MAJOR:** incompatible changes to supported APIs, persisted data, configuration or user workflows.
- **MINOR:** backward-compatible features and capabilities.
- **PATCH:** backward-compatible bug fixes, security fixes and documentation corrections.
- Pre-releases use a SemVer suffix such as `-rc.1`; they must be explicitly identified as pre-release builds.

A published version tag is immutable. Do not move or overwrite it to replace assets; publish a new patch version.

## Changelog

`CHANGELOG.md` follows a Keep a Changelog-style structure. Add user-visible changes under `Unreleased` as they are merged, grouped under Added, Changed, Deprecated, Removed, Fixed and Security where relevant. Before a release, move the relevant entries to a dated version heading and include migration notes and known limitations.

Do not list internal refactors as user-visible features unless they change behavior. Distinguish implemented support, synthetic fixture coverage and live-cluster verification.

## Release gates

1. Confirm the target version in `web/package.json`, release documentation and changelog.
2. Review open issues, known limitations, dependency updates and security findings.
3. Run formatting, actionlint, Go race tests/vet, frontend typecheck/tests/i18n/build/bundle budget and the single-binary smoke test.
4. Verify that all five target archives build and contain the expected executable, README, LICENSE and NOTICE.
5. Push the version tag only after validation succeeds.
6. Confirm the release workflow publishes all archives, `SHA256SUMS`, an SPDX JSON SBOM, provenance and SBOM attestations.
7. Download the published assets and independently verify checksums and archive contents.
8. Verify attestations with GitHub CLI, for example:

```bash
VERSION=0.1.2
gh attestation verify "inspect_${VERSION}_linux_amd64.tar.gz" \
  --repo aisearchkit/inspector
```

For an SPDX SBOM attestation, include `--predicate-type https://spdx.dev/Document/v2.3` when verifying the SBOM predicate.

## Release artifacts

The current workflow targets Linux amd64/arm64, macOS amd64/arm64 and Windows amd64. Archives contain only the single executable and LICENSE. The frontend is embedded in the executable; documentation, source files and separately compiled web assets are not shipped.

The workflow generates SHA-256 checksums and an SPDX JSON source SBOM. GitHub artifact attestations provide build provenance and SBOM attestations for release archives. Attestations complement checksums: checksums detect corruption, while attestations help verify build origin and associated supply-chain metadata.
