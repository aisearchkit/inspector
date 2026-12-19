# Inspect UI Development Standards

This document is the implementation contract for all Inspect frontend pages and components. New UI and changes to existing UI must follow these rules. The goal is a coherent, bilingual, accessible operations console rather than a collection of independently styled feature pages.

## 1. Architecture and ownership

- Keep application UI in `web/src`; organize substantial features under `web/src/features/<feature>/` with separate components, hooks, types and tests.
- Shared primitives belong in `web/src/components/ui/`. Feature code must reuse shared Button, Dialog, Popover, Select, Switch, DataGrid, toast and form controls instead of creating visually divergent copies.
- Shared formatting, state, API and localization utilities belong under `web/src/shared/` and `web/src/services/`.
- Keep page composition in `web/src/pages/`; do not move feature-specific business logic into the application shell.
- Avoid introducing a second design system or bringing back a broad component framework for isolated controls.

## 2. Visual language

- Use semantic theme tokens (`bg-card`, `bg-background`, `text-foreground`, `text-muted-foreground`, `border-border`, `bg-muted`, `text-primary`, destructive/warning/success tokens). Do not hardcode light-only colors in reusable components.
- Support both light and dark themes in the same change. Verify hover, focus, disabled, selected, loading, empty, error and popover states in both themes.
- Prefer subtle surfaces, restrained gradients, soft elevation and clear hierarchy. Avoid excessive borders, nested cards, heavy shadows and large explanatory paragraphs.
- Use color with meaning: red for critical/destructive, amber for warning, green for healthy/success, blue/primary for neutral emphasis. Do not color every data item identically when the color scale should communicate magnitude.
- Keep spacing, radius, typography and icon sizing consistent. Use tabular numerals for metrics and align numeric columns. Prefer a compact icon-only gear for column configuration; do not add explanatory copy when a familiar icon plus tooltip/accessible name is sufficient.
- Avoid repeated titles and duplicate descriptions. A page heading should establish context once; sections should describe their own content.

## 3. Controls and interaction

- Buttons must use the shared Button primitive and an intentional variant (`default`, `secondary`, `outline`, `ghost`, `destructive`, `soft`, `glass`). Do not hand-roll button appearance in feature pages.
- Icon-only actions are preferred for compact, familiar utility actions such as column settings, refresh and close. Every icon-only control must have localized `aria-label` and a useful `title`.
- Use a gear/settings icon for column visibility and ordering. Do not use a text-heavy “Columns” button where a compact settings affordance is sufficient.
- Inputs and their accessory controls (password visibility, clear, search) must form one visual control. Accessories sit inside the input boundary and remain keyboard accessible.
- Dropdown labels must remain on one line unless the option is deliberately designed as a multi-line description. Use truncation for long values and preserve the trigger width and chevron alignment.
- Popovers must be anchored to their trigger, stay within the viewport, have clear focus behavior and close on Escape/outside click unless the interaction explicitly requires modal-like protection.
- Every clickable number, badge or summary metric must have a real destination or action. If its value is zero or no destination exists, do not style it as an active link.
- Loading must be local to the operation. Do not reuse a page-wide loading flag for a feature request; unrelated navigation and controls must remain responsive. Long-running inspection must avoid optional heavyweight enrichment (for example, fetching all index mappings when only CAT index inventory is required), enforce a bounded server-side context and remain cancellable.
- Long-running requests need cancellation or a bounded timeout, visible progress, duplicate-submit protection and an actionable error state. Never leave a button or page in a permanent busy state.

## 3.1 Elasticsearch Dev Tools Console

- The DevTools request surface follows Kibana Console conventions. Use Monaco Editor (the editor used by modern Kibana Console), not a collection of separate method/path/body text fields or a home-grown textarea editor.
- Use the Console request line format (`GET /_cluster/health`, followed by an optional JSON body). Keep the request editor and response viewer as adjacent panes on desktop and stack them only on narrow screens.
- Provide context-aware completion for HTTP methods, Elasticsearch REST endpoints, URL parameters, live cluster index names, and Elasticsearch Query DSL / aggregation structures. Completion must use the active cluster's data and must not eagerly fetch every mapping. If mapped-field completion is added, load only the explicitly referenced concrete index and bound the returned field count.
- Highlight HTTP verbs, request paths, JSON keys, strings, numbers, booleans, comments and brackets. Support JSON body formatting and keyboard execution (`Ctrl/⌘ + Enter`) and formatting (`Ctrl/⌘ + I`).
- Keep Monaco assets self-hosted and included in the application build. The product must work in offline/restricted environments; never depend on a public CDN at runtime. Load the editor only with the DevTools feature so it does not affect the initial JavaScript budget.
- Preserve Inspect's request allowlist, operation-mode confirmation, audit log, request history and cluster-scoped transport. Kibana-style editor behavior does not imply Kibana backend/API access or bypass the safety policy.
- Verify completion in both request-line and JSON-body contexts, including dynamic index names, keyboard execution, formatting, dark/light themes, and no external network requests for editor assets.

## 4. Tables and large datasets

- Use shared DataGrid patterns for ordinary tables. Use virtualization only when row counts justify it.
- Column controls must be a compact icon-only settings trigger with localized accessible text. Put visibility/order controls in a consistent popover.
- Define explicit widths/min-widths for dense operational columns. Header and body cells must share exactly the same sizing model; test horizontal scrolling and resizing.
- Keep row heights predictable in virtualized tables. Do not mix native table layout and flex layout without explicitly synchronizing widths.
- Long identifiers should truncate visually but remain available through title, copy or detail affordances.
- Loading, refreshing, cached/partial, empty and error states must be distinct and localized. Cached/refreshing status should be compact and secondary; avoid repeating paragraphs or implementation wording. Do not display raw implementation strings such as “Showing cached results while updating” directly in JSX.

## 5. Localization rules

- Every user-visible string must be a translation key. No raw English or Chinese JSX text, hardcoded placeholders, button labels, titles, tooltips, status strings or accessible labels.
- Maintain complete, semantically equivalent catalogs for `zh-CN` and `en-US`. A language switch must never leave text from the previous language or fall back to English unintentionally in Chinese mode.
- Use `useTranslation` in React components. Avoid module-level fixed translators in components whose language can change while mounted; if a fixed translator is necessary, subscribe to language changes or use the hook.
- Backend findings must be rendered from stable semantic message codes and localized catalogs. English fallback strings are only a compatibility fallback for old records and must not be the normal path.
- Keep technical identifiers, API paths, field names and product terms untranslated where appropriate; translate the surrounding explanation.
- Run `pnpm check:i18n` and `pnpm test:i18n` after any copy/catalog change. Extend the checker when a new source of user-visible strings is introduced.

## 6. Localization isolation and runtime fallback

- Locale catalogs must have identical key sets, but key parity alone is not sufficient: every visible string must be reviewed in both languages for meaning, length, punctuation and terminology.
- React components must use `useTranslation()` (or an equivalent subscribed hook). Do not keep `i18n.getFixedT()` at module scope: it can retain the language active when the lazy module was first evaluated.
- Backend/API text is untrusted display content. Prefer stable message codes plus localized templates. Do not render server-provided English/Chinese prose directly into the opposite locale.
- When a legacy record has no translation for its message code, show a localized neutral fallback (for example, “Diagnostic details unavailable” / “诊断详情暂不可用”). Do not silently fall back to the other language.
- Technical identifiers may remain in a secondary details view, but must not be presented as user-facing titles or descriptions. Preserve them for copy/export/debugging where useful.
- Error details may be shown in a dedicated expandable technical section; the primary status and action must remain localized.
- Verify language switching while lazy-loaded pages are already mounted, not only after a full reload. Verify both directions: zh-CN → en-US and en-US → zh-CN.

## 7. Metrics and formatting

- Never render raw floating-point telemetry directly. Use shared formatters for percentages, bytes, counts, dates and durations.
- Percentages must have a bounded precision (normally at most one decimal place), locale-aware decimal separators and a `%` sign. Convert percent values correctly when using `Intl.NumberFormat` with `style: 'percent'`.
- Use `formatBytes`, `formatNumber`, `formatDateTime` and `formatPercent` rather than inline formatting.
- Missing or invalid values render as an em dash, not `NaN`, `Infinity`, `undefined` or an empty misleading zero.
- Do not imply precision that the source data does not provide.

## 8. Findings, status and context

- Separate actionable findings from normal status and supporting context. Do not expose internal enum/message codes (such as `INSPECTION_HISTORY_CONTEXT`) in normal user-facing cards.
- “No threshold findings” is a successful baseline outcome, not an alert or finding card. Show it as a calm success/information state.
- Historical inspection context is supporting evidence, not a current fault. Present it separately from current findings and explain that it does not prove recurrence.
- Summary counts greater than zero should navigate to the corresponding filtered finding list. Zero counts are not clickable.
- Severity labels, recommendations, root causes and evidence must be localized; preserve raw machine codes only as secondary diagnostic metadata.
- Never inflate actionable finding counts with metadata records or normal-state records.

## 9. Accessibility and responsive behavior

- Use semantic buttons, links, headings, tables, dialogs and tab roles. Do not make a `div` clickable when a button is appropriate.
- All icon-only controls need accessible names. Preserve visible keyboard focus and logical tab order.
- Provide `aria-live` or status semantics for meaningful asynchronous state changes without announcing every background refresh.
- Respect reduced-motion preferences. Avoid layout-shifting transitions on large navigation or data surfaces.
- Test narrow layouts, long translations, long identifiers and large text. Use wrapping for page-level toolbars but prevent awkward wrapping inside compact controls.
- Sticky navigation and sidebars must remain visible while the main content scrolls; scroll containers must not trap keyboard users.

## 10. Performance and request lifecycle

- Keep expensive features lazy-loaded and preserve the initial bundle budget.
- Use React Query for server state; provide stable query keys, cancellation signals and sensible stale/placeholder behavior. For node-level telemetry with many thread pools, select the node first and show a compact sortable table/summary; never render every pool as a wall of repeated text cards.
- Never block the main thread with large synchronous transforms. Paginate or virtualize large result sets and move expensive parsing off the render path where necessary.
- A pending request must not disable the whole application. Disable only the initiating action or the controls that would conflict with that operation.
- Handle timeout, abort, partial/cached data and retry distinctly. Do not hide errors behind indefinite spinners.

## 11. Required verification before merge

For UI changes, run the relevant feature tests plus:

```bash
corepack pnpm typecheck
corepack pnpm check:i18n
corepack pnpm test:i18n
corepack pnpm check:ui-quality
corepack pnpm check:no-legacy-ui
corepack pnpm check:bundle
corepack pnpm build
corepack pnpm test:e2e
```

Add regression tests for every reported visual/interaction defect. For data tables, cover language switching, column settings, resizing, overflow and virtualized row bounds. For async actions, cover pending, success, timeout/error and retry. Verify both themes and both supported languages. CI must remain green; do not create a release unless explicitly requested.
