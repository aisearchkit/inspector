# Project Governance

## Current project status

Inspect is maintained in the `sdevit/esinspector` repository. The initial repository maintainer is `@sdevit`, the repository owner. `.github/CODEOWNERS` records current review ownership. Additional maintainers may be appointed as the project grows.

## Contributions and decisions

- Changes are proposed through GitHub issues and pull requests.
- Maintainers review scope, correctness, security, maintainability, compatibility and test evidence before merging. Code-owner review is requested for all changes; required-review enforcement depends on repository rulesets / branch protection being enabled.
- Significant architectural or compatibility changes should be discussed in an issue before implementation.
- Maintainers may request revisions, defer work or close proposals that do not fit project goals or available maintenance capacity.

## Releases

- Releases are published from version tags after the release workflow and documented release gates pass.
- Release notes and known limitations must describe what was actually tested.
- A successful build or synthetic fixture does not establish live compatibility with Elasticsearch, OpenSearch or Easysearch.

## Maintainer roles

Maintainer membership and additional decision-making roles are assigned by the repository owner. This document will be updated if the project adopts a broader maintainer team or formal voting process.

## Community channels and repository settings

- **Issues:** enabled and used for bug reports, feature proposals and support triage through the issue forms.
- **Discussions:** currently disabled. Issues and pull requests remain the canonical public channels until there are enough active maintainers to moderate a separate forum.
- **Wiki:** repository Markdown under `docs/` is the source of truth. The GitHub Wiki should not be used for project documentation; disabling it is a pending repository-admin action.
- **Repository description and topics:** the intended description is “Inspect — local-first cluster inspection and operations console for Elasticsearch, OpenSearch and Easysearch”. Suggested topics are `inspect`, `elasticsearch`, `opensearch`, `easysearch`, `cluster-observability`, `go` and `react`. These settings are not yet applied.

## Main branch protection policy

The intended `main` ruleset is: pull-request-only changes, at least one approving maintainer review, required CI and security checks, dismissal of stale approvals after new commits, required conversation resolution, and no force pushes or branch deletion. These rules are not currently confirmed as enabled; repository administration access is required to configure and verify them.
