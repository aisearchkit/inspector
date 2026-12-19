# Search Engine Compatibility Matrix

This matrix separates adapter implementation, fixture evidence and live-cluster certification. These are different evidence levels and must never be conflated.

## Evidence levels

- **Adapter implemented**: a product-specific factory is registered and returns its own adapter type. This proves routing and code structure only.
- **Fixture verified**: checked-in response samples are parsed by automated tests. Fixtures are synthetic or captured samples and do not prove a running product/version or security configuration works.
- **Live verified**: the read-only contract suite has passed against a real cluster, with product version, security configuration, identity and tested permissions recorded. No live verification is currently claimed.

## Current adapter status

| Distribution | Registered adapter | Fixture verified | Live verified |
| --- | --- | --- | --- |
| Elasticsearch | `engines/elasticsearch.Adapter` | Synthetic root identity fixture only | **No — no endpoint configured** |
| OpenSearch | `engines/opensearch.Adapter` | Synthetic root identity fixture only | **No — no endpoint configured** |
| Easysearch | `engines/easysearch.Adapter` | Synthetic root identity fixture only | **No — no endpoint configured** |

The three product adapters now have independent registration, constructors, endpoint-profile ownership, capability declarations and fixture test packages. The checked-in root fixtures are synthetic test samples, not captured production responses. They currently delegate the shared Elasticsearch-compatible REST operation set and normalized response conversion to `engines/compat`. Product-specific endpoint/field/permission overrides are not yet evidenced and must be implemented in the corresponding adapter when a real response or product contract demonstrates a difference. Do not describe the current wrappers as complete vendor-specific protocol implementations.

`Capabilities` describes operations implemented by an adapter, not a guarantee that the connected cluster version, role or security plugin permits the operation. A capability may fail at runtime due to API absence or insufficient privileges. Live certification remains a separate matrix.

## Feature evidence matrix

| Feature | Shared implementation | Per-product fixture evidence | Live permission/version evidence |
| --- | --- | --- | --- |
| Root identity | Yes | ES / OS / Easysearch | None |
| Cluster health and stats | Yes | Not yet product-specific | None |
| Node metrics | Yes | Not yet product-specific | None |
| Index inventory and details | Yes | Not yet product-specific | None |
| Shard inventory | Yes | Not yet product-specific | None |
| Allocation explain | Yes | Not yet product-specific | None |
| Recovery inventory | Yes | Not yet product-specific | None |
| Cluster settings | Yes | Not yet product-specific | None |
| Performance samples | Yes | Not yet product-specific | None |
| DevTools read-only execution | Yes | Not yet product-specific | None |

## Live read-only contract test

The optional integration test exercises the shared compatibility client against configured real distributions: root identity, cluster overview, index inventory/detail, node metrics, shard/recovery/settings inventory, one allocation explanation when an unassigned shard exists, performance samples, and a read-only DevTools request.

Configure endpoints and run:

```bash
INSPECTOR_TEST_ELASTICSEARCH_URL=http://127.0.0.1:9200 \
INSPECTOR_TEST_OPENSEARCH_URL=http://127.0.0.1:9201 \
INSPECTOR_TEST_EASYSEARCH_URL=http://127.0.0.1:9202 \
go test ./internal/engines/compat -run TestLiveEngineCompatibility -v
```

Optional per-target variables use the same prefix plus `_AUTH_TYPE`, `_USERNAME`, `_PASSWORD`, `_API_KEY`, and `_INSECURE_SKIP_VERIFY`. `AUTH_TYPE` accepts `none`, `basic` and `api_key`. Use disposable clusters and read-only credentials. The suite does not create indices or mutate cluster settings. A skipped target is **not verified**.

## Certification record template

For every product/version/security profile, record:

| Field | Required value |
| --- | --- |
| Product and exact version | Vendor root endpoint identity and version |
| Deployment | Distribution, image/build identifier, plugins |
| Security | TLS mode, authentication type, security plugin/configuration |
| Principal | Role name and effective privileges (never credentials) |
| Feature | Each operation in the feature evidence matrix |
| Result | Pass / denied / unsupported / parse mismatch / not run |
| Evidence | CI run, sanitized response fixture, timestamp |

Until a row has a real endpoint run and recorded evidence, its live status remains **not verified**.
