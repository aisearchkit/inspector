# Inspect 1.2.0 Release Readiness

This is the release gate for 1.2.0. Do not create or publish `v1.2.0` until every required gate has reproducible evidence. A local pass is not a GitHub Actions pass, and a build is not a live engine certification.

## Scope

- Structured shard filter expressions with server-side field/operator/type validation.
- Shared virtualized table column visibility, order, and width preferences.
- Shared request lifecycle feedback across Performance, Offline Analysis, and Inspection.
- AbortSignal propagation through read-query functions so stale requests can be cancelled.
- Preserve server pagination, virtualized DOM bounds, and the initial JavaScript budget.

## Release gates

- [ ] All filter operators have positive and negative tests, including invalid fields, unsupported operators, invalid numeric values, and excessive `in` values.
- [ ] HTTP handler rejects malformed filter expressions with 400 and does not contact the upstream cluster.
- [ ] Index and Shard virtual tables restore visibility, order, and sizing independently; resizing and reordering work with virtualization.
- [ ] Performance, Offline Analysis, and Inspection show loading, refresh, error, retry, empty, and stale/partial states without discarding usable cached data.
- [ ] Read query functions consume TanStack Query AbortSignal.
- [ ] Frontend typecheck, i18n checks, all tests, production build, and bundle budget pass.
- [ ] Go tests, race tests, vet, single-binary smoke test pass.
- [ ] Five release targets build and archive checksums verify.
- [ ] GitHub Actions passes from the exact release source commit.
- [ ] Release assets and checksums are downloaded and verified after publication.

## Known boundaries to verify / disclose

- Structured filtering is currently implemented for Cluster Explorer shard inventory. Other feature endpoints must not be described as supporting these operators until they expose matching server-side contracts.
- Shard numeric filters compare the numeric values represented by the CAT response fields. Missing or non-numeric values do not match numeric comparisons.
- Column preferences are local browser preferences, not synchronized across devices.
- Cancellation is effective only where the request implementation and upstream transport honor the AbortSignal/context.
- Live Elasticsearch, OpenSearch, and Easysearch compatibility remains a separate certification activity; synthetic fixtures do not constitute live certification.

## Evidence

Record exact commit, CI run URL, test totals, bundle size, release archive names, and SHA256 results here before tagging.
