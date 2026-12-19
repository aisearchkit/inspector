# Performance First Architecture

> Status: architecture decision and implementation plan  
> Scope: Inspect frontend responsiveness, cluster inspection orchestration, incremental results, and large-dataset rendering.

## 1. Product principle

Inspect is an operational inspection tool. Its primary experience requirement is **fast time-to-first-useful-result**, not merely a fast initial page load or a visually polished dashboard.

The application must remain responsive as cluster size grows. A cluster with tens of thousands of indices or shards must not freeze navigation, filtering, scrolling, or unrelated interactions. Inspection must return useful health information early and continue collecting and analyzing evidence without making the user wait for every slow or expensive operation.

The design therefore optimizes three separate budgets:

1. **Cluster impact:** bounded requests, concurrency, payload size, and collection duration.
2. **Backend time:** fast collection, incremental publication, and separately scheduled deep analysis.
3. **Browser time:** small initial bundle, route-level loading, bounded DOM, low-cost state updates, and non-blocking data processing.

A faster UI must never be achieved by increasing uncontrolled load on the monitored cluster.

## 2. Target architecture

```mermaid
flowchart TB
  UI[React + TanStack + shadcn/ui]
  ROUTER[TanStack Router\nURL state + lazy routes]
  QUERY[TanStack Query\ncache + dedupe + refresh]
  STREAM[Snapshot & Result Stream\nsequence + timestamps + status]
  COORD[Inspection Coordinator\nconcurrency + timeout + cancellation]
  FAST[Fast Scan\ncore health indicators]
  DEEP[Deep Scan\nJVM + shards + indices + pools]
  ANALYSIS[Analysis\ncorrelation + root cause]
  TARGET[(Elasticsearch-compatible cluster)]
  SNAP[(Snapshot / inspection history)]

  UI --> ROUTER
  UI --> QUERY
  QUERY <--> STREAM
  STREAM <--> COORD
  COORD --> FAST
  COORD --> DEEP
  COORD --> ANALYSIS
  FAST --> TARGET
  DEEP --> TARGET
  ANALYSIS --> SNAP
  FAST --> STREAM
  DEEP --> STREAM
  ANALYSIS --> STREAM
```

### 2.1 Inspection Coordinator

The Go backend owns a single inspection orchestration boundary per cluster. The coordinator is responsible for:

- scheduling inspection stages and their dependencies;
- enforcing per-cluster and per-endpoint concurrency budgets;
- applying request deadlines, stage timeouts, and cancellation;
- coalescing equivalent in-flight collection work where safe;
- preventing expensive deep-analysis requests from starving fast health checks;
- recording per-task start/end time, outcome, error, and data freshness;
- publishing each completed result without waiting for unrelated tasks.

The coordinator must not issue an unbounded goroutine or request fan-out. Limits must be configurable, have conservative defaults, and be covered by tests. Cancellation must propagate to downstream HTTP requests. A timed-out optional task must not fail the entire inspection.

### 2.2 Fast Scan

Fast Scan gathers the smallest useful set of low-cost signals, for example cluster health, cluster identity/version, node membership, and essential shard counters. It should avoid broad high-cardinality stats payloads when a narrower API can answer the question.

Fast Scan results are published as soon as each required unit is complete. The UI can show cluster health and actionable warnings while other stages are still running.

### 2.3 Deep Scan

Deep Scan collects richer signals such as JVM/GC, thread pools, node and index statistics, shard allocation details, and index sizing. Collection is bounded and staged. Expensive or potentially high-payload APIs must be opt-in, sampled, filtered, or deferred where possible.

Deep Scan is allowed to finish after the first useful result has been shown. It must expose partial, unavailable, timed-out, and stale states instead of silently presenting missing data as zero.

### 2.4 Analysis

Analysis correlates collected evidence, calculates derived metrics, evaluates rules, and performs root-cause reasoning. It consumes a consistent snapshot or explicitly time-aligned samples. It must not block Fast Scan publication.

Observational correlation must not be described as proven causation. Every finding should retain evidence references, sample timestamps, and quality/coverage information.

### 2.5 Snapshot & Result Stream

Every inspection is a sequence of independently completed result events associated with an inspection ID and cluster ID. The transport can be SSE initially; WebSocket is not required unless bidirectional real-time interaction becomes necessary.

Each event should include, at minimum:

- `inspection_id`, `cluster_id`, and monotonically increasing sequence/version;
- stage and task identifier;
- result type and payload/schema version;
- collection start/end timestamps and server publication timestamp;
- status (`running`, `completed`, `partial`, `failed`, `timed_out`, `cancelled`, `stale`);
- source API or evidence provenance where applicable;
- freshness and quality metadata.

The stream must support reconnect/resume or a final snapshot fetch so transient disconnects do not lose results. Events must be idempotently applicable by sequence/version. The frontend should retain the last good result while showing that a refresh is in progress or failed.

## 3. Frontend platform

### 3.1 Target stack

| Responsibility | Standard |
|---|---|
| Application/build | React + TypeScript + Vite |
| Routing and URL state | TanStack Router |
| Server state | TanStack Query |
| Data-grid model | TanStack Table |
| Virtualized rows/columns | TanStack Virtual |
| UI primitives | Project-owned shadcn-style components + Base UI (Radix removed) |
| Styling and design tokens | Tailwind CSS 4 + CSS variables |
| Icons | Lucide React |
| Package manager | pnpm 10.32.1 with `web/pnpm-lock.yaml` and frozen-lockfile CI/release installs |
| Internationalization | i18next + react-i18next (`zh-CN`, `en-US`), browser-local language preference, lazy feature catalogs |
| Local UI state | React state/context; URL for shareable state |

Umi and Ant Design are not part of the target architecture. Zustand should be removed after its three current responsibilities have been migrated:

- workspace cluster/page selection → typed route parameters and search state;
- theme, density, and sidebar preference → a small settings provider backed by localStorage;
- imported GC analysis session → a dedicated analysis-session provider, keyed by cluster ID.

TanStack Query is for remote/server state. It must not become a dumping ground for transient UI state. TanStack Router remains the only router; do not introduce a second routing system.

### 3.1.1 Diagnostic message contract

Diagnostic, root-cause, recommendation, inspection and performance responses expose stable `message_code` identifiers and structured `message_params`. The frontend resolves these identifiers against the lazy-loaded `features` locale catalog (`zh-CN` / `en-US`) and interpolates values such as node name, index name, CPU/heap percentage, shard counts and allocation deciders. It must never use backend English prose as a translation key. Existing `title`, `summary`, `root_cause`, `recommendation`, `description`, `action`, `risk` and `verification` fields remain populated for older clients and historical records; the new fields are additive. CI validates that both locale catalogs contain every required semantic message template.

### 3.2 shadcn-style primitives and Base UI

shadcn/ui components are project-owned source code, not a runtime framework. Use a small, consistent set of primitives and compose product-specific components from them. Base UI is the behavioral foundation for complex popup interactions (currently Dialog); keep simple layout and data presentation as semantic HTML with project-owned Tailwind styling. Adopt additional Base UI components when a real feature needs them rather than creating a broad compatibility layer. Base UI is unstyled and composable, so it fits the project's Tailwind token system. The design system should define:

- semantic color tokens for light/dark themes;
- typography, spacing, border, radius, and elevation tokens;
- compact and comfortable density;
- button, input, select, checkbox, switch, badge, tooltip, dialog, drawer/sheet, tabs, dropdown, table, skeleton, alert, and empty-state patterns;
- accessible keyboard behavior, focus management, labels, and screen-reader descriptions.

Avoid adding a large component abstraction layer before there are repeated use cases. Keep domain components in their feature modules and shared primitives in `web/src/components/ui`.

### 3.3 Route-level code splitting

The initial application entry should contain only the shell, router, query provider, theme/settings provider, and lightweight route metadata. Every substantial feature page must be loaded through a lazy route boundary.

Required behavior:

- Overview is the only feature eagerly loaded by default (and should itself be split from rarely used panels where practical).
- Diagnostics, Performance Analyzer, DevTools, Offline Analysis, and detailed Index/Shard views load on navigation.
- Charts, editors, parsers, and other heavy dependencies are imported only by the routes/components that use them.
- Route transitions show a small local skeleton; they must not blank or block the whole application shell.
- Prefetch on intent only for likely next routes, and avoid prefetching every feature at startup.

The Vite build must report chunk sizes. A warning must not be hidden by simply increasing `chunkSizeWarningLimit`; oversized chunks require analysis and an explicit exception.

## 4. Large index and shard datasets

### 4.1 Table architecture

Use TanStack Table for row/column models, sorting, visibility, selection, and controlled table state. Use TanStack Virtual for row virtualization (and column virtualization only when a wide table warrants it). shadcn/ui supplies the visual table primitives.

The table implementation must:

- use stable row IDs (index name or shard identity), never array position;
- preserve sorting/filtering/selection while new result pages arrive;
- support compact density and sticky headers where useful;
- avoid rendering hidden columns or off-screen rows;
- keep row components cheap and avoid creating expensive inline objects/functions for every row;
- display loading, partial, stale, empty, and error states distinctly;
- provide keyboard-accessible row actions and usable small-screen fallbacks.

### 4.2 Do not confuse virtualization with data scalability

Virtualization limits DOM work; it does not make an expensive 50,000-row filter or sort free. Data access must be chosen deliberately:

- Prefer backend pagination, filtering, and sorting for datasets that can grow beyond practical browser memory/CPU budgets.
- Use cursor/keyset pagination for deep result sets where offset pagination becomes expensive.
- Use client-side filtering/sorting only when benchmarks show it remains within the interaction budget.
- For expensive client-side transforms, evaluate a Web Worker rather than blocking the main thread.
- Do not fetch full document contents or mappings merely to populate an index list.
- Keep summary rows and detailed records as separate queries so the Overview page does not download every shard.

### 4.3 Rendering acceptance datasets

Automated rendering tests must generate deterministic fixtures with:

- 10,000 indices;
- 50,000 indices;
- 10,000 shard rows;
- 50,000 shard rows;
- long index names, mixed health states, missing optional fields, and uneven shard distributions.

Tests must verify correctness as well as speed: stable row identity, sorting/filtering, row selection, page/route transitions, and correct handling of partial data.

## 5. Performance budgets and measurement

The following are initial engineering budgets for a controlled CI/browser benchmark, not promises for every user's hardware. Capture a baseline before enforcing them, then tighten based on repeatable measurements.

| Metric | Initial target |
|---|---:|
| Shell initial JS (gzip) | ≤ 150 KB, excluding feature chunks |
| First useful Overview content with cached API | ≤ 1.0 s after route mount |
| Route navigation to interactive shell | ≤ 200 ms, excluding network-bound feature data |
| Filter input feedback | ≤ 100 ms p95 |
| Main-thread long task during scroll/filter | No task > 50 ms attributable to table rendering |
| Virtualized row DOM count | Bounded by viewport + overscan, not total row count |
| 10k/50k scroll | No material growth in rendered row count with dataset size |

Measure separately:

- initial JS/CSS transfer and parse/evaluate time;
- route chunk size and route navigation time;
- API time-to-first-result and inspection completion time;
- time-to-first-useful-result (TTFV);
- table filter/sort latency;
- scroll frame stability and long tasks;
- DOM node count and heap growth;
- browser CPU and memory under 10k/50k fixtures.

A benchmark report must record browser version, machine/runner class, build mode, fixture size, warm/cold cache, and sample count. Avoid claiming performance improvements from a single noisy run.

## 6. Migration plan

Migration is incremental. Existing user workflows and API contracts must remain intact at every phase. Each phase ends with typecheck, focused tests, production build, Go tests/build (including embedded assets), and GitHub Actions CI.

### Phase 0 — Architecture baseline

- Record current bundle/chunk sizes and route startup behavior.
- Inventory all Ant Design, Ant Design Icons, and Zustand usage.
- Define the design tokens and shared primitive API.
- Add a deterministic large-data benchmark fixture and baseline measurements.

### Phase 1 — Application shell

- Replace Ant Design Layout/Menu/Breadcrumb/Modal/Message/Tooltip and icons in the shell with project-owned primitives, Base UI where interaction primitives are needed, and Lucide.
- Preserve responsive sidebar, cluster switcher, theme, density, and keyboard behavior.
- Keep shell rendering independent from feature data loading.

### Phase 2 — Feature component migration

Migrate one feature at a time: Settings, Inspections, Explorer, Indices, Diagnostics, Performance, Offline Analysis, and DevTools. Replace tables, forms, alerts, drawers, dialogs, tabs, upload, and feedback components with project-owned primitives. Remove Ant Design Less overrides as each feature is completed.

### Phase 3 — Table and virtualization

- Add reusable data-table infrastructure based on TanStack Table + Virtual.
- Migrate index and shard tables first, then other large tables.
- Implement server-side query parameters where backend APIs support them; add backend pagination/filter endpoints where needed.
- Add 10k/50k regression tests and browser performance measurements.

### Phase 4 — Route splitting and state cleanup

- Lazy-load every major feature route and heavy visualization/editor dependency.
- Move cluster/page/filter state into TanStack Router path/search state.
- Move settings to a small settings provider with localStorage persistence.
- Move imported GC analyses to a cluster-scoped analysis-session provider.
- Remove Zustand once all imports and behavior are migrated.

### Phase 5 — Dependency and build cleanup

Remove `antd`, `@ant-design/icons`, `@umijs/max`, `zustand`, unused Less dependencies/configuration, and obsolete scripts/configuration. Keep only dependencies used by the final implementation. Confirm no Umi/Ant Design/Zustand references remain in source, build config, lockfile, or documentation except this migration record.

## 7. Test and CI requirements

The CI pipeline must include:

1. TypeScript typecheck and lint/format checks.
2. Unit tests for table state, row identity, filtering, sorting, and state providers.
3. Deterministic 10k/50k table virtualization tests.
4. Browser-level performance smoke tests for initial route, route switching, filtering, and scrolling.
5. Bundle analysis/budget checks for initial and feature chunks.
6. Existing GC parser tests.
7. Go race tests, vet, and single-binary build with embedded Vite assets.

Performance tests should avoid brittle absolute timing assertions on shared CI runners. Enforce deterministic structural budgets (bounded rendered rows, no accidental eager feature imports, chunk budgets) in CI, and run repeatable timing benchmarks on a controlled runner. Store benchmark artifacts so regressions can be compared over time.

## 8. Non-goals and guardrails

- Do not migrate to TanStack Start or add SSR solely for technology uniformity; Inspect is a self-hosted SPA backed by Go.
- Do not replace every UI component with a custom abstraction when a small project-owned or Base UI primitive is sufficient.
- Do not virtualize tiny tables where it adds complexity without measurable benefit.
- Do not load all cluster data into the browser just to make client-side tables convenient.
- Do not run all inspection APIs concurrently without budgets.
- Do not delay Fast Scan results until Deep Scan or Analysis finishes.
- Do not mix metrics from different collection times without explicit alignment/quality metadata.
- Do not treat UI framework migration as proof of runtime performance; benchmark the real workflows.

## 9. Current implementation status

Status updated 2026-12-12. This is an implementation snapshot; completed frontend migration work is distinguished from remaining scalability and browser-performance work.

- Umi has been replaced by Vite; Go continues to embed `web/.public` for single-binary deployment.
- TanStack Router/Query, Tailwind CSS 4, and the project-owned shadcn-style primitive foundation are present.
- All eight remaining Ant Design-backed feature modules have been migrated: Performance, DevTools, Offline Analysis, Diagnostics, Index Storage Map, Index Detail, Inspections, and Explorer. Settings and the application shell were migrated earlier.
- `antd`, `@ant-design/icons`, and every `@radix-ui/*` package have been removed from dependencies and the lockfile. Source, styles, and Vite configuration contain no remaining Ant Design/Radix references. CI runs `check:no-legacy-ui` to prevent regressions.
- Base UI 1.9 is installed. Dialog interactions in the application shell, Index Storage Map, and DevTools confirmations use Base UI. Simple layout, table, input, and status presentation use native semantic HTML and project-owned Tailwind components. This is a deliberate incremental Base UI adoption, not a blanket wrapper layer.
- DevTools retains its operation-mode gate, separate confirmation for every mutating request, and SQLite audit logging. A regression test covers the read-only POST allowlist and mutating methods.
- Offline Analysis retains the 50 MiB compressed-file and 64 MiB decompressed-file limits, local-only GC log parsing, gzip support, and AI evidence export. GC parser regression tests remain enabled.
- The HTML entry and its module-preloaded JavaScript total **144.06 KiB gzip**, below the 150 KiB initial-JavaScript budget. No Ant Design chunk is emitted. Feature chunks are loaded on demand; their sizes are reported in the Vite build output.
- Zustand has been removed from dependencies and source. Settings use a small `useSyncExternalStore`-based localStorage store; imported GC analyses use a lightweight in-memory external store.
- Index rendering uses TanStack Table v8 + TanStack Virtual with bounded overscan. Structural tests verify 10k/50k index fixtures render no more than 40 rows. Index Storage Map uses byte-proportional treemap areas and has dedicated area-share tests.
- Explorer now has a server-side summary endpoint and a server-side shard query endpoint with state/text filtering, stable sorting, and bounded pagination (maximum 200 rows). A 15-second per-cluster snapshot cache plus per-cluster request serialization lets summary and page requests share one `_cat/shards` collection. The shard page itself is rendered with TanStack Table + TanStack Virtual; tests cover 200-row and 10k-row fixtures with bounded DOM rows.
- The current Elasticsearch `_cat/shards` API still returns the complete shard snapshot to the Go service; server-side filtering/pagination bounds browser payload and rendering but does not yet make Elasticsearch return only one page. A future index-scoped/streaming collection strategy is needed to reduce upstream response volume for very large clusters.
- CI/release validation runs TypeScript checks, legacy UI guards, migration and explorer API tests, 200/10k shard virtualization tests, GC parser tests, 10k/50k index virtualization tests, state-store tests, the initial-JS budget, Go tests/vet, and the embedded single-binary build.
- A first real Chrome Headless run against a synthetic 20k-shard cluster is recorded in `docs/performance/shard-explorer-browser-benchmark-2026-12-12.md`. It confirms bounded DOM rows and gives an initial filter/scroll measurement, but it is not yet a repeated controlled-runner benchmark. Reducing the upstream `_cat/shards` full-snapshot response volume also remains outstanding.

The implementation must continue to distinguish initial-shell size from feature-on-demand size. The absence of Ant Design removes its feature chunk from the dependency graph; it does not mean all feature code is part of the initial entry. A lazy feature chunk is still downloaded when that feature is opened.

## 10. Decision

Adopt **Performance First Architecture** as the frontend and inspection design direction:

**Inspection Coordinator → Fast Scan / Deep Scan / Analysis → Snapshot & Result Stream → React + TanStack + shadcn/ui.**

The success criterion is not the number of adopted libraries. It is that users receive useful inspection results early, cluster load remains controlled, and navigation, filtering, and scrolling remain responsive as index and shard counts grow.
