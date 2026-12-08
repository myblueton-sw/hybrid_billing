---
type: Design
title: Console design foundations
description: Records the HYB-488 console foundation design. It covers the audit of the current token layers, the owner decisions of 2026-12-08, the primitive, semantic and component token architecture, type roles, spacing, z-index, density, the shell specification, the component list and the step plan. Step 1 adds the semantic token layer and a shrink-only guard with no intended visual change.
status: draft
ticket: HYB-488
updated: 2026-12-08
tags: [HYB-488, design-system, console]
sources:
  - resource: ../../../packages/design-system/styles/tokens.css
  - resource: ../../../packages/design-system/styles/console.css
  - resource: ../../../packages/design-system/styles/semantic.css
  - resource: ../../../apps/console/src/shared/styles.css
  - resource: ../../../apps/console/src/shared/style-tokens.test.ts
  - resource: ../../../apps/console/src/shared/style-token-baseline.ts
  - resource: ../../../apps/console/src/main.tsx
  - resource: ../../../apps/console/THIRD_PARTY_NOTICES.md
  - resource: ../../design-system.md
  - resource: ../../../.agents/rules/service-screen-style.md
---

# Console design foundations

HYB-488 gives the console one token vocabulary and one set of shared components, then applies them module by module. Step 1 is this record plus the semantic token layer and its guard. It changes no rendered value.

## Audit summary

Source inspection only, at `origin/main` 7acd4337. No rendered measurement was taken for this record.

### Facts

- Three token layers exist. `packages/design-system/styles/tokens.css` holds the supplied archive primitives and archive roles and stays byte-identical (SHA-256 `3c4e5c6f5395c9012b796b4e47eeb6e993b287d5b02e72ad1e8a7939b8470bc7`, unchanged by this step). `packages/design-system/styles/console.css` holds the console role tokens: `--space-4` to `--space-48`, `--text-12` to `--text-32`, `--control-h` 44px, `--surface-*`, `--border-*`, `--fill-primary` and `--focus-offset`. `apps/console/src/shared/styles.css:1-35` holds the legacy aliases `--type-*-size`, `--navy`, `--teal`, `--line`, `--muted`, `--c-*` and `--ui-*`.
- Load order is `tokens.css`, `console.css`, then the console stylesheets (`apps/console/src/main.tsx:13-16`). The design-module prototype also imports `console.css` (`docs/design-modules/00-scalable-console/r1/style.css:2`), so console-only tokens must not go into `console.css` where they could change the prototype.
- Conflict 1: the archive sets `--type-h1-size` to 30px (`tokens.css:38`); `styles.css:2` sets it to `--text-24`, and the console `h1` rule uses `--text-24`, with `--text-20` below 768px (`styles.css:167-170`, `:1082-1084`). No console CSS reads `--type-h1-size`.
- Conflict 2: the archive sets `--hb-focus-offset` to 3px (`tokens.css:46`); `console.css` sets `--focus-offset` to 2px, and every console focus rule uses `--focus-offset`. No console CSS reads `--hb-focus-offset`.
- Archive and alias debt measured by the guard in this step: 336 references in 56 console CSS files, 149 to `--hb-*` tokens and 187 to legacy aliases. No colour literal appears in any declaration value. The largest `--hb-*` consumers are `--hb-font-mono` (47), `--hb-focus-w` (32) and `--hb-lh-arabic` (22).
- `z-index` values in use: 1 (10 rules), 2 (5), 3, 5, 10, 20, 100 (toast, `styles.css:1007`) and 1000 (skip link, `styles.css:211`).

### Findings from the phase-1 audit, not re-measured here

- `h2` size drifts between 14, 16, 18 and 20px across 51 CSS files.
- There are 233 per-screen button rules, two KPI implementations and five tag variants.
- `.status.failed` uses warning colours.
- The shell cascade is stacked: base shell, service shell and remaining-shell rules override each other.

### Assumptions and unknowns

- The phase-1 counts above are taken from the audit as given; they are re-measured by the step that removes each finding.
- No external professional reference was consulted for this record. See open items.

## Owner and root decisions

Owner, 2026-12-08:

- Density: the default is 16px text with 44px rows and controls. A table may opt in to compact 14px text with 36px rows, only under a fine pointer with no coarse pointer.
- Header: one row, 56px, with an account menu holding workspace, user, environment and sign-out.
- Sidebar: persistent from 1024px, 240px wide; below 1024px it is a menu-button drawer.
- Dark mode is deferred. Semantic tokens must allow adding it later without touching component or module CSS.

Root:

- Navy (`--fill-primary`) is the only fill accent. Teal is not used as a fill.
- IBM Plex is kept.
- Radius is 0. Elevation is a 1px border plus an opaque surface; no shadow, blur, gradient or translucency.
- Weights are 400 and 600 only. Body text is 16px.

### IBM Plex licence check

Checked on 2026-12-08 in this worktree. The console depends on `@fontsource/ibm-plex-sans`, `-sans-kr`, `-sans-arabic` and `-mono` at 5.3.0 (`apps/console/package.json`). Each installed package declares `"license": "OFL-1.1"` and ships a `LICENSE` file that contains the SIL Open Font License 1.1 text and IBM Corp. copyright lines. The repository does not track the font licence files themselves. `apps/console/license-notices.ts` copies each package `LICENSE` into the build's `licenses/` directory, `apps/console/THIRD_PARTY_NOTICES.md:3` states the OFL-1.1 terms and the repository `THIRD_PARTY_NOTICES.md:7` records the design-preview copy. Result: PASS for keeping IBM Plex under OFL-1.1 with the existing notice path. This is an engineering check, not legal advice.

## Token architecture

Three layers. Each layer reads only the layer below it.

| Layer | Files | Contents | Who may read it |
| --- | --- | --- | --- |
| Primitive | `tokens.css` (archive, byte-identical), `console.css` | raw colours `--hb-*`, `--text-12` to `--text-32`, `--space-*`, `--control-h`, `--weight-*` | semantic layer only, for new work |
| Semantic | `console.css` roles, `semantic.css` | text, surface, border, status, focus, type roles, z-index, density | component and module CSS |
| Component | shared component CSS from step 2 | `--button-*`, `--field-*`, `--badge-*`, `--table-*` where a component needs its own knob | that component |

`semantic.css` is loaded by the console only, after `console.css` (`apps/console/src/main.tsx:15`). It defines every value from an existing primitive; the only literal numbers are the z-index scale. Dark mode later overrides the semantic layer in one `[data-theme="dark"]` block; components never read primitives, so they need no change.

### Semantic vocabulary for new CSS

Existing names that are already semantic stay; `semantic.css` adds only names that were missing.

| Group | Tokens | Defined in |
| --- | --- | --- |
| Text | `--text-body`, `--text-muted`, `--text-label`, `--text-link`, `--text-disabled`, `--text-on-primary` | `tokens.css` roles |
| Surface | `--surface-base`, `--surface-muted`, `--surface-active` | `console.css` |
| Surface | `--surface-overlay` (dialog, popover), `--surface-backdrop` (opaque modal backdrop) | `semantic.css` |
| Fill | `--fill-primary`, `--fill-primary-hover` | `console.css` |
| Border | `--border-divider`, `--border-container`, `--border-input` | `console.css` |
| Border | `--border-strong`, `--border-width`, `--radius` | `semantic.css` |
| Status | `--status-{neutral,info,success,warning,danger}-{fg,bg}` | `semantic.css` |
| Focus | `--focus-ring`, `--focus-offset` (2px), `--focus-ring-width` (3px) | `tokens.css`, `console.css`, `semantic.css` |
| Font | `--font-body`, `--font-family-mono`, `--font-family-arabic`, `--line-height-arabic` | `tokens.css`, `semantic.css` |
| Type roles | `--font-size-{role}`, `--line-height-{role}`, `--weight-regular`, `--weight-strong` | `semantic.css`, `console.css` |
| Spacing | `--space-4` to `--space-48`, `--space-section`, `--space-64` | `console.css`, `semantic.css` |
| Control | `--control-h`, `--control-h-compact` | `console.css` |
| Z-index | `--z-raised`, `--z-sticky`, `--z-popover`, `--z-toast`, `--z-skip-link` | `semantic.css` |
| Density | `--density-font-size`, `--density-line-height`, `--density-row-h` | `semantic.css` |

Status pairs carry text next to colour; colour never carries state alone. The neutral pair is body text on the muted surface.

### Conflict resolution

- Page title: the `page-title` role is 24/32, 20/28 below 768px, which matches the rendered `h1` today. The archive 30px `--type-h1-size` is not adopted; `--type-h1-size` is a legacy alias that new CSS may not read.
- Focus offset: `--focus-offset` 2px is the only offset. The archive `--hb-focus-offset` 3px stays in the unchanged archive file, is unread, and new CSS may not read any `--hb-*` token.

Neither resolution changes a rendered value, so no value is listed as a pending rendering change.

## Type roles

Weights are 400 (`--weight-regular`) and 600 (`--weight-strong`) only.

| Role | Size / line height | Weight | Note |
| --- | --- | --- | --- |
| page-title | 24/32, 20/28 below 768px | 600 | one per page |
| section | 18/24 | 600 | `h2` |
| subsection | 16/24 | 600 | `h3` |
| body | 16/24 | 400 | Arabic running text 16 with line height 1.8 |
| label | 14/20 | 600 or 400 | field labels |
| table-header | 14/20 | 600 | |
| meta | 14/20 | 400 | secondary lines, breadcrumbs |
| badge | 12/16 | 600 | status badge |
| kpi-value | 24/32 | 600 | tabular figures |
| mono | 14/20 | 400 | IDs, revisions, codes |

## Spacing, z-index and density

- Spacing: 4, 8, 12, 16, 24, 32, 48 and 64px. The rhythm in `docs/design-system.md` is unchanged.
- Z-index: raised 1 (sticky cells), sticky 2 (sticky header corner), popover 20 (menus and disclosures; current 3, 5 and 10 map here in step 7), toast 100, skip link 1000. Native dialogs use the top layer and need no z-index.
- Density: `--density-*` defaults to body 16/24 and a 44px row. An element with `data-density="compact"` gets 14/20 and `--control-h-compact` (36px) under a fine pointer with no coarse pointer; under a coarse pointer it keeps 44px. No element uses the attribute yet; step 4 introduces it on DataTable.

## Shell specification (step 3)

- Header: one row, 56px high, `--surface-base` with a bottom `--border-divider`. Inline-start: menu button (below 1024px), brand lockup, environment label truncated at 32ch. Inline-end: language control and the account menu button. The account menu holds workspace, user, environment and sign-out, with 44px items.
- Sidebar: from 1024px, persistent at 240px with an inline-end `--border-divider`; the selected item uses `--surface-active`, 600 and `aria-current="page"`. Below 1024px it is a drawer opened by the menu button, on `--surface-overlay` with a container border and an opaque backdrop.
- Content uses the full remaining width with 32/24/16px gutters; no centred maximum width.
- One shell stylesheet replaces the stacked base, service and remaining-shell cascade.

## Components

| Component | Step | Notes |
| --- | --- | --- |
| Button (primary, secondary, quiet) | 2 | navy fill for primary only; `aria-disabled` blocked style |
| Field (input, select, textarea, label, hint, error) | 2 | 44px; error text, not colour alone |
| StatusBadge | 2 | five tones from the status pairs; replaces five tag variants and fixes `.status.failed` |
| aria-disabled contract | 2 | focusable, `aria-describedby` reason (`usability.md`) |
| App shell (header, account menu, sidebar, drawer) | 3 | |
| DataTable, list, skeleton | 4 | density opt-in |
| Dialog, Toast, StateView | 5 | |
| KPI tile | 6 | one implementation |

## Step plan

1. Design record, semantic layer and guard (this step). No visual change.
2. Primitives: Button, Field, StatusBadge and the `aria-disabled` contract.
3. App shell.
4. DataTable, list and skeleton.
5. Dialog, Toast and StateView.
6. KPI tile.
7. Per-module application: move module CSS to the semantic vocabulary and shrink the baseline to zero.

Steps 2 to 7 change rendered screens. Each lists the affected screens for renewed owner review under `screen-review.md`.

## Guard

`apps/console/src/shared/style-tokens.test.ts` counts, per console CSS file, references to `--hb-*` tokens, references to the legacy aliases and colour literals in any declaration value. A file may not exceed its entry in `apps/console/src/shared/style-token-baseline.ts`; a file without an entry is allowed none. An entry above the current count fails too, so the baseline is lowered whenever debt is removed and can only shrink. The existing checks for type, weight, spacing and undefined properties now also accept the semantic type roles and read `semantic.css` as a foundation.

## Open items

- External reference evidence (`service-screen-style.md`, "Full viewport and external reference evidence"): before step 3 and each later visual step, record exact professional service screens or official design guides, the observed pattern, what is adopted and rejected and why. Not done for step 1, which changes no layout.
- Visual design lead: steps 2 to 7 need the ui-designer role under `service-screen-style.md`.
- Dark mode values are deferred; only the token structure is prepared.

## Verification (step 1)

Run in `apps/console` on the branch `feat/HYB-488-foundation-tokens`, macOS, Node 22:

- `npx tsc --noEmit`: PASS.
- `npm test`: PASS, 2,113 tests, 2,108 pass, 0 fail, 5 skipped.
- `npm run build`: PASS.
- `tokens.css` SHA-256 unchanged: PASS.
- No name defined in `semantic.css` was previously defined or read by console CSS, and no element sets `data-density`: PASS by source scan, so no computed style changes.
- Rendered screen comparison: UNVERIFIED; owner screen verification is separate.
