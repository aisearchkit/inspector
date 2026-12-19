# Project Community and Repository Standards

This document records the repository conventions and the current GitHub community-health baseline.

## GitHub entry points

- Bug reports and feature requests: `.github/ISSUE_TEMPLATE/`.
- Pull request checklist: `.github/pull_request_template.md`; changed-file labels are applied by `.github/workflows/labeler.yml`.
- Contribution workflow and code conventions: `CONTRIBUTING.md`.
- Community expectations: `CODE_OF_CONDUCT.md`.
- Private vulnerability reports: `SECURITY.md` and GitHub Private Vulnerability Reporting.
- User support: `SUPPORT.md`.
- Maintainer and release decisions: `GOVERNANCE.md`; current code ownership: `.github/CODEOWNERS`.
- Release versioning, changelog and signing/attestation gates: `docs/release-process.md`.

Issue form labels are intentionally limited to labels already present in the repository (`bug`, `enhancement`).

## Source and tooling conventions

- `.editorconfig` defines UTF-8, LF, final newlines, whitespace trimming and language-appropriate indentation.
- `.gitattributes` normalizes text line endings and marks common binary assets.
- GitHub Actions are checked with pinned `actionlint`; Dependabot updates action references weekly.
- CI uses read-only repository permissions by default, disables persisted checkout credentials, and has a concurrency group to cancel superseded branch builds.
- Go changes must be `gofmt` formatted. The module language version is Go 1.27.4 and the toolchain is pinned to Go 1.27.5.
- Frontend dependencies are managed only by pnpm 10.32.1 with the committed lockfile and frozen installs.
- Conventional Commit-style subjects are used in current project history (`feat:`, `fix:`, `refactor:`, `test:`, `docs:`, `chore:`). This is a project convention, not yet an enforced commit-message gate.
- Pull requests should include relevant tests, compatibility impact, security considerations and documentation updates.

## Security automation

- CodeQL analyzes Go and JavaScript/TypeScript on pushes, pull requests and a weekly schedule.
- Gitleaks scans repository history for exposed secrets.
- Dependency Review rejects newly introduced high and critical known vulnerabilities.
- Dependabot updates GitHub Actions, Go modules and pnpm dependencies weekly.

The frontend Dependabot target is `/web`, where the pnpm lockfile is stored.

## Release discipline

- Release tags use `vMAJOR.MINOR.PATCH`.
- Release workflows build Linux amd64/arm64, macOS amd64/arm64 and Windows amd64 archives and publish SHA256 checksums.
- Release workflow generates an SPDX JSON SBOM and GitHub artifact attestations for release archives.
- Release notes must distinguish implementation, synthetic fixture coverage and live-cluster verification.
- Do not amend or move an already published version tag to replace release contents; publish a new patch version for corrections.

## License and attribution

Apache-2.0 is the project license. `LICENSE` contains the canonical license text; `NOTICE` identifies the project attribution as “Copyright 2026 Inspect contributors”. Contributors retain copyright to their own contributions and license them under Apache-2.0.

## Open items

- Discussions remain disabled until the project has enough maintainers to moderate them; Issues and PRs are the canonical channels.
- The repository `docs/` directory is the documentation source of truth; disabling the GitHub Wiki is pending repository-admin access.
- Confirm the project copyright notice wording in `NOTICE` if the project adopts a formal legal entity or registered copyright holder.
- Configure repository rulesets / branch protection (required CI, required review, stale approval dismissal and blocked force-push/deletion) after confirming the maintainer/reviewer roster and GitHub plan capabilities.
- Repository description and topics are documented in `GOVERNANCE.md` but remain unapplied; repository administration access is required.
- Main branch protection policy is documented in `GOVERNANCE.md` but remains unenforced until a repository administrator applies and verifies the ruleset.
- Add commit-message enforcement only if maintainers want to require the current Conventional Commit-style convention.
