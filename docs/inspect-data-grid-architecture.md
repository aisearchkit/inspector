# Inspect Data Interaction Contract

## State and persistence

`DataGridState` is the common model for sorting, zero-based page index, page size, free-text search, named filters, column visibility, column order, and column sizing. `useDataGridState` persists feature preferences under `inspect:data-grid:v1:<key>`. Persistence is best-effort and isolated by stable feature/dataset keys.

Column order is changed through the shared column chooser; column widths are resized from the table header and stored in the same preference record. URL state is opt-in (`urlSync`) and serializes page, size, sort, order, search, and named filters with a feature prefix. Column visibility/order/width stay local because they are personal presentation preferences, not query semantics. Browser Back/Forward restores URL-backed state.

## Filter registry

Feature pages declare `FilterDefinition[]` (`id`, label, control type, allowed operators, and optional select options). `DataGridFilters` renders select, text, number, and date controls from those definitions and updates the named filter state. Operators are explicit metadata for future structured filter endpoints; current shard endpoint supports the registered state equality filter and global query. Do not send unsupported operators to an endpoint.

## Request lifecycle

`DataGridRequestStatus` standardizes initial loading, refresh/placeholder state, empty results, partial cached results, retry, and refresh affordances. TanStack Query owns request state and cache lifecycle. Query functions must consume the supplied `AbortSignal`; stale requests are cancelled when query keys change or observers unmount. Keep stale/placeholder data distinguishable from a fresh result.

## Server query contract

`dataGridQueryParams` maps state to `page` (one-based), `page_size`, `sort`, `order`, `q`, and named filter parameters. `dataGridQueryKey` sorts filter keys for deterministic cache identity. Server responses use `{items,total,page,page_size}`. Manual DataGrid mode must not client-slice, client-sort, or client-filter the returned page.

The shard endpoint's server-side sortable fields are explicitly allowlisted in `explorerShardSortableFields`: `index`, `shard`, `primary`, `state`, `node`, `ip`, `docs`, `store`, and `unassigned_reason`. Unknown values safely fall back to `index`. Never interpolate a client-provided field into SQL or an upstream query without an allowlist. Keep frontend sort options aligned with the backend allowlist.

## Usage rules

- Use a unique storage key per feature and dataset/cluster.
- Enable URL sync only for views intended to be shareable; avoid putting sensitive filter values in URLs.
- Keep query state and personal column preferences separate.
- Use `AbortSignal` in every remote query function.
- Keep server totals authoritative and reset page index when query semantics change.
- Virtualization bounds rendered DOM; server pagination bounds transferred rows. Large views generally need both.


## Structured filter expressions (1.2.0)

Shard Explorer accepts repeated/named query expressions using `filter.<field>.<operator>=<value>`, for example `filter.docs.gte=100&filter.index.contains=logs`. Supported operators are `eq`, `neq`, `contains`, `gt`, `gte`, `lt`, `lte`, and `in`. Fields and operator/type combinations are allowlisted by the backend. Numeric comparisons are restricted to numeric CAT fields (`docs`, `store`, `shard`) and reject non-numeric operands. `contains` is restricted to textual fields. `in` accepts at most 20 comma-separated values. Invalid expressions return HTTP 400. The legacy `state` and `q` parameters remain supported for compatibility during migration.
