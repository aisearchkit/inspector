# Inspect Data Grid architecture

Inspect uses one shared data-interaction contract across standard and virtualized tables. The implementation is intentionally dependency-light and uses React state, TanStack Table/Virtual where already present, and TanStack Query for remote data fetching.

## Shared state

`web/src/components/ui/data-grid-state.ts` defines `DataGridState`:

- `sorting`: one sort field and direction (`asc` / `desc`).
- `pageIndex` / `pageSize`: zero-based client page index and requested page size.
- `globalFilter`: the shared free-text query.
- `filters`: named feature filters, represented as string values.
- `columnVisibility`: per-column visibility preferences.

`useDataGridState` owns the state and optionally persists it under a namespaced, versioned key (`inspect:data-grid:v1:<feature-key>`). Storage is best-effort: disabled/full storage does not prevent the table from working. Give each independent table a stable key; do not reuse a key for unrelated datasets.

## Server pagination protocol

`dataGridQueryParams` translates shared state into the API contract:

| Shared state | Query parameter |
| --- | --- |
| `pageIndex` | `page` (one-based) |
| `pageSize` | `page_size` |
| `sorting.id` | `sort` |
| `sorting.direction` | `order` |
| `globalFilter` | `q` |
| named filters | same key, e.g. `state=UNASSIGNED` |

`dataGridQueryKey` produces a deterministic query-key fragment, sorting filter keys to avoid cache fragmentation caused by object insertion order. Remote endpoints return `DataGridPage<T>` (`items`, `total`, `page`, `page_size`). Keep the query state in the TanStack Query key and pass the returned page to a table in manual mode. Do not client-sort, client-filter, or client-slice an already paginated server response.

`DataGrid` supports `manualPagination`, `manualSorting`, `manualFiltering`, `totalRows`, and controlled `state` / `onStateChange` for server-driven views. Its default mode remains client-side for bounded datasets.

## Virtualized views

- `VirtualIndexTable` now uses the same state and persistence model for search, sorting, and column visibility. It retains TanStack Virtual and bounded DOM rendering.
- `ExplorerPanel` uses the shared state for shard search, state filter, sort, page, and page size. Its TanStack Query key continues to include the complete server request, and the backend remains responsible for filtering, sorting, and pagination.
- `VirtualShardTable` uses shared persisted column visibility while retaining the virtualized row renderer.

Virtualization and server pagination solve different problems: server pagination bounds transferred data; virtualization bounds rendered DOM nodes. Keep both when datasets are large.

## Usage rules

1. Use `DataGrid` for bounded feature tables; provide stable row IDs and localized labels.
2. Use `useDataGridState` when a feature needs custom controls or a virtualized renderer but must share the same data contract.
3. Use `dataGridQueryParams` and `dataGridQueryKey` rather than hand-building query state serialization.
4. Treat page indices as zero-based in React state and convert to one-based only at the API boundary.
5. Debounce/defer free-text search before issuing network requests; reset page index when search, filters, sorting, or page size changes.
6. Scope persisted preferences by feature and cluster/dataset where appropriate.
7. Keep server totals authoritative. Never infer total rows from the current page length.
8. Do not use client pagination as a substitute for server pagination on large datasets.
