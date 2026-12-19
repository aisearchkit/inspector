# Inspect Frontend Design System

This document defines the product-level interaction and visual rules for the Inspect web application. New pages and changes to existing features should follow these rules instead of introducing isolated visual patterns.

## Product principles

1. **Operational clarity first.** A user should be able to identify cluster state, resource pressure, and the next useful action without interpreting decorative UI.
2. **Dense data, calm presentation.** Keep tables and metrics information-rich, but establish clear grouping, alignment, labels, and whitespace. Avoid turning every value into a separate oversized card.
3. **Consistent interaction grammar.** The same action must look and behave the same way across pages. Refresh is icon-only; primary actions are explicit; destructive actions are visually distinct and confirmed.
4. **Progressive disclosure.** Put the most useful summary first. Move raw evidence, advanced settings, and detailed JSON into tabs, drawers, expandable sections, or dedicated tools.
5. **Honest states.** Distinguish zero, unavailable, loading, stale, partial, and failed data. Never render missing measurements as zero or imply that a failed collection is a healthy result.
6. **Theme and language parity.** Light/dark themes and English/Chinese locales are first-class product modes, not afterthoughts.

## Application shell and navigation

- Desktop first-run navigation is expanded at 248 px so feature names are discoverable. Users may collapse it to a 72 px icon rail.
- Navigation is grouped by user intent: Monitor, Analyze, Tools, and Preferences. Keep group names localized and preserve the same item order across locales.
- At widths up to 640 px, use a 64 px icon rail with accessible labels/tooltips. Hide decorative group captions, not accessible names.
- Keep the top bar sticky and focused on location, current cluster context, refresh, and the primary connection action.
- Breadcrumbs communicate hierarchy; page titles communicate the current task. Do not repeat the engine/distribution as a page subtitle when it adds no information.
- Provide a keyboard skip link to the main content. Navigation controls must expose an accessible name and `aria-current="page"` for the active destination.

## Layout and spacing

- Use a centered content region with a maximum width around 1,540 px. Preserve flexible side gutters; do not hard-code one desktop canvas width.
- Use a consistent spacing rhythm: 4, 8, 12, 16, 20, 24, 32, and 40 px. Align card headers, toolbars, and content edges.
- Use 12–16 px corner radii for normal cards and 18–22 px for major onboarding/hero surfaces. Avoid mixing many radii within one view.
- Prefer subtle borders and restrained shadows. Elevation should communicate layering (popover, drawer, dialog), not decorate every container.
- Use tabular numerals for counters, percentages, bytes, durations, and timestamps. Align numeric table columns consistently.
- Use a responsive grid that reduces columns before text or controls become cramped. Tables may scroll horizontally; the application shell must not.

## Typography and color

- Use the platform system sans-serif stack with Chinese fallbacks; do not require an external font download for offline deployments.
- Page title: 22–24 px, semibold/bold, tight tracking. Body: 12–14 px with comfortable line height. Metadata: 10–11 px, but never use low contrast to fit more content.
- Primary blue is reserved for the main action, selected navigation, focus, and interactive links.
- Semantic status colors are stable: green = healthy/success, amber = warning/degraded, red = critical/error, blue = informational/active. Always pair color with text, shape, or accessible state.
- Categorical visualizations (for example, index storage maps) use distinct categorical colors. Do not encode unrelated categories with a barely perceptible single-color gradient.
- Keep dark mode surfaces layered by luminance, not by swapping every surface to pure black. Borders and muted text must remain visible.

## Component patterns

### Page header

- One clear task-oriented title and one concise description.
- Keep page actions adjacent to the title or in a consistent toolbar. Avoid duplicating actions in both the page header and top bar.

### Metric cards

- Show a short label, a prominent value, and a concise contextual hint or comparison.
- Reserve strong color for meaningful state, not every metric.
- Missing values use an explicit unavailable marker; zero remains a real numeric zero.

### Toolbars

- Keep search, filters, sort, column settings, and refresh in a predictable order.
- Refresh uses an icon-only ghost button with localized `aria-label` and tooltip.
- Column settings use a compact settings icon; do not use a large text button for a secondary table preference.
- At narrow widths, wrap or stack controls without clipping labels or making touch targets too small.

### Tables and data grids

- Headers remain visually distinct and sticky when appropriate. Header and cell geometry must align exactly.
- Sorting must be reflected in the visible row order and exposed with `aria-sort`.
- Keep null/unavailable values distinguishable from zero and place them consistently.
- Use row virtualization for large datasets and preserve keyboard access to row actions.
- Empty, loading, error, and partial-result states must be distinct and provide a useful next action where possible.

### Tabs, drawers, dialogs, and disclosure

- Tabs switch between peer views; drawers show contextual details without losing the current page; dialogs are reserved for focused tasks or confirmation.
- A modal must not cover its own input controls with nested overlays. Keep the form surface above the backdrop and preserve visible focus.
- Outside-click behavior must be intentional. Destructive or in-progress actions should not disappear because of an accidental backdrop press.
- Drawers and dialogs inherit the active theme, trap/restore focus where applicable, and support Escape when safe.

### Forms and actions

- Labels are always visible; placeholders are examples, not labels.
- Group related fields, explain security-sensitive settings, and show inline validation near the affected field.
- Primary action is visually dominant; secondary action is quiet; destructive action is explicit and confirmed.
- Password visibility controls belong inside the input shell and must not change focus unexpectedly.

## Data visualization

- Charts and maps must have a clear title, units, and a short explanation of what the visual encodes.
- Area encodings must be proportional to the stated metric. Color must communicate a separate dimension, not contradict the legend.
- Avoid gradients that obscure categorical boundaries. Ensure small categories remain selectable or discoverable through a searchable list/detail view.
- Tooltips and detail panels must inherit theme tokens and remain usable at narrow viewport widths.

## Accessibility and motion

- All interactive controls must be keyboard reachable with a visible focus indicator.
- Icon-only controls require localized accessible names and tooltips.
- Use semantic headings, landmarks, button elements for actions, and links for navigation.
- Do not communicate health or severity through color alone.
- Respect `prefers-reduced-motion`; animation should clarify state transitions, never delay an action.
- Keep touch targets around 36–44 px where practical.

## Localization and offline operation

- All user-visible strings must come from the locale catalogs. Do not embed English labels in JSX, status text, tooltips, or canvas legends.
- Check both English and Simplified Chinese after changing layouts; allow for longer translations and mixed Latin/Chinese text.
- Avoid dependencies on externally hosted fonts, icons, images, or editor assets. The UI must remain usable in disconnected environments.
- Dates, numbers, bytes, durations, and percentages use shared formatters rather than ad hoc formatting.

## Quality gates

Before merging a frontend change, run:

```bash
cd web
pnpm typecheck
pnpm check:i18n
pnpm check:diagnostics-i18n
pnpm check:ui-quality
pnpm check:no-legacy-ui
pnpm exec vitest run --config vitest.config.ts --maxWorkers=1
pnpm build
pnpm check:bundle
pnpm test:e2e
```

The browser suite should cover both themes, both locales where relevant, desktop and narrow layouts, keyboard interaction, loading/error/empty states, and the actual visible result of important actions. Keep the initial JavaScript bundle within the configured budget and lazy-load feature modules that are not needed on first paint.
