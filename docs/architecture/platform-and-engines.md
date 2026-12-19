# Platform and Search Engine Adapters

## Goals

Inspector is a multi-distribution search-cluster operations platform. Business modules should consume normalized cluster observations and capabilities instead of assuming that every target is Elasticsearch.

The architecture is split into three responsibilities:

- `internal/platform`: process configuration, outbound HTTP transport/proxy policy, HTTP server lifecycle, and engine identity/capability metadata. These packages must not contain Elasticsearch-specific business rules.
- `internal/engines`: product adapters. `elasticsearch`, `opensearch` and `easysearch` now register independent adapter types and own endpoint profiles/capability declarations. They currently delegate the shared Elasticsearch-compatible REST implementation and normalized response conversion to `compat`; product-specific route and field deviations must be added only with fixture or live evidence.
- `internal/application`, `internal/diagnostics`, and `internal/inspection`: use cases and analysis. Diagnostic snapshots remain transport-independent; future application ports should prevent use cases from depending directly on an adapter's concrete DTOs.

## Current platform packages

| Package | Responsibility |
| --- | --- |
| `platform/config` | Product-neutral environment configuration with explicit defaults |
| `platform/httpclient` | Shared HTTP transport creation, proxy configuration, authentication-aware request execution, bounded response reads and connection pools |
| `platform/httpserver` | Fiber runtime, middleware and frontend/API routing |
| `platform/engine` | Distribution identity, version and explicit engine override |

The default executable is `inspect` (`BINARY ?= inspect`). Runtime configuration uses the `INSPECTOR_*` environment namespace only. The default data root is the operating-system user config directory plus `inspect`; `-data-dir` / `INSPECTOR_DATA_DIR` selects another root, with `data.db` and `performance-metrics/` beneath it by default. `-db` / `INSPECTOR_DB` and `-metrics-dir` / `INSPECTOR_METRICS_DIR` independently override the stores.

## Engine identification

The connection test reads the root endpoint's version metadata. It recognizes explicit `version.distribution` values for Elasticsearch, OpenSearch and Easysearch, and OpenSearch's product marker. Users can explicitly select the engine when automatic detection is ambiguous.

This override matters for Easysearch: its Elasticsearch API compatibility mode can return an Elasticsearch-compatible version identity (for example, 7.10.2) instead of the native Easysearch distribution marker. In that mode select **Easysearch** in the connection form. See the [Easysearch compatibility configuration](https://docs.infinilabs.com/easysearch/v2.5.0/docs/faq/) and [installation guide](https://docs.infinilabs.com/easysearch/v2.5.0/docs/deployment/install-guide/).

## Compatibility boundary and limitations

`internal/engines/compat` currently owns the shared REST request semantics and normalized response conversion. Each product adapter passes its own `compat.Endpoints` profile, currently initialized to the shared baseline. `platform/httpclient.Requester` now centralizes URL resolution, Basic/API-key authentication, HTTP execution, response-size limits and elapsed-time capture. Product adapters should own endpoint selection and response conversion; the platform requester must remain unaware of vendor API semantics. Current collection uses common endpoints such as `/_cluster/health`, `/_cluster/stats`, `/_nodes/stats`, and `_cat` APIs. This is a compatibility baseline, not a claim that every endpoint, permission, field or version behaves identically across all distributions.

The application consumes the normalized `platform/engine.EngineAdapter` contract. Elasticsearch, OpenSearch and Easysearch now have independently registered adapter types and endpoint-profile ownership. The remaining work is to move product-specific endpoint selection, response DTO conversion and permission/error classification into those adapters. Today, the adapters still delegate common operations and normalized response conversion to `compat`; do not describe them as fully independent wire-protocol implementations. Product-specific capabilities should be advertised explicitly; unsupported operations should return a typed unsupported-capability result rather than silently failing or fabricating data.

No live Elasticsearch/OpenSearch/Easysearch integration matrix is claimed by the unit tests. Before declaring a distribution/version supported, run the same contract suite against real instances and record endpoint coverage, permissions, response differences and unsupported features.

## Versioned adapter contract and capabilities

`internal/platform/engine` owns the `Adapter` interface, normalized transport models, `Capabilities` and the adapter registry. Application services now obtain adapters through `engine.NewAdapter` and consume platform models rather than importing the compatibility client's concrete DTOs. `internal/engines/elasticsearch`, `internal/engines/opensearch` and `internal/engines/easysearch` register their own adapter factories. `internal/engines/compat` registers only the `Unknown` fallback for legacy clusters whose product identity was not persisted. Product adapters still delegate common operations to `compat`; they are independent extension points, not yet fully independent wire-protocol implementations.

Capabilities describe the operations an adapter supports (health, node metrics, index/shard inventory, allocation explain, recovery, settings, performance samples and DevTools). They are explicit metadata; a registered adapter must not advertise a capability unless its implementation can perform it. The current compatibility adapter advertises the common API baseline for all three distributions. This registration is not a live compatibility certification.

## Diagnostic rule manifest

`internal/diagnostics/rules.json` is the single source of truth for diagnostic rule codes, rule schema versions, message parameter names/types/required flags and configurable thresholds. Go embeds and serves this manifest as the diagnostic rule catalog. The frontend catalog checker reads the same file directly and validates locale coverage and summary placeholders; the API test verifies schema version metadata. Adding a rule therefore requires a manifest entry and translations, rather than editing parallel hard-coded lists.
