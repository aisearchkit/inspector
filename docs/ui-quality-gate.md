# UI Quality Gate

The UI quality gate is required in both pull-request CI and release validation. It is intended to catch repeatable regressions before a release, not to replace product review.

## Automated checks

- TypeScript type checking and the complete Vitest suite.
- Translation catalog parity and source-key checks for Simplified Chinese and English.
- A dedicated UI quality contract check for unique navigation icon assignments, synchronized switch state, scroll/resize-aware select positioning, accessible settings tabs, right-aligned settings actions, readable dialog surfaces, and localized workspace headings.
- Legacy component-library dependency checks, production build, and the initial JavaScript gzip budget.
- Go race tests, vet, and the packaged single-binary smoke test.

## Required manual release review

A green CI run does not certify visual quality. Before publishing a release, review the built application in a real browser at desktop and narrow viewport sizes, in light and dark themes, and with reduced motion/transparency preferences where available.

The review must exercise:

1. Cluster connection dialog: focus and type into every field, change engine and authentication selects, reveal/hide passwords, click inside the form without dismissing it, submit invalid and valid data, and close via Cancel/Escape/backdrop.
2. Select and popover: open near all viewport edges, scroll the page and nested containers, resize the viewport, use keyboard navigation, and confirm the popup remains attached to its trigger.
3. Switch: toggle on/off and verify both the thumb position and track color as well as the accessible checked state; verify persistence after navigation/reload where applicable.
4. Sidebar: inspect icon distinction/color, selected/hover/focus states, collapsed/expanded behavior, logo alignment, and the visual separation of brand rail, navigation, and top bar.
5. Settings: navigate all horizontal tabs, change language/theme/density, verify proxy configuration status and redaction behavior, and confirm action alignment.
6. Responsive layout, overflow, focus visibility, keyboard-only operation, reduced motion, empty/loading/error states, and Chinese/English copy consistency.

Record the browser, viewport, theme, scenarios exercised, defects found, and evidence in the release review. Do not describe manual review as passed unless a human or browser automation actually completed it.

## Known boundary

The current automated UI contract script is a source-level regression guard. It cannot measure visual balance, actual popup geometry, pointer/focus behavior in a browser, or Apple-platform rendering. Those remain explicit browser acceptance requirements until dedicated end-to-end and visual-regression coverage is added.
