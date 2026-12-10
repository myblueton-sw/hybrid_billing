---
type: Design
title: Console design foundations
description: Records the HYB-488 console foundation design. It covers the audit of the current token layers, the owner decisions of 2026-12-08, the primitive, semantic and component token architecture, type roles, spacing, z-index, density, contrast, the shell specification, the component list and the step plan with acceptance criteria. Step 1 adds the semantic token layer, a per-category shrink-only guard and a contrast test, with no intended visual change. Step 2 adds the shared Button, Field and StatusBadge primitives and moves the shared pager to them; the console-wide button sweep and the tag and field replacement are step 7. Step 3 replaces the app shell with a one-row header, an account menu, a 240px sidebar with a Navigation toggle below 1024px and a page header with an action row, and records its external references and affected screens. Step 4 adds the shared DataTable on the console visual system, with priority columns, a fine-pointer-only compact density and a static skeleton, adopted on the users list and the received cost and usage rows. Step 5 adds one shared Dialog and one shared Toast, moves nine dialogs to the Dialog, and adds one-sentence empty, loading and error patterns to StateView. Step 6 replaces the KPI strip, the unused stats block and the unused money-summary layout with one KpiTile and KpiGroup on the console visual system and moves the operations overview, closing management and VM history summaries to it. Step 7 moves every module onto the semantic tokens and the shared Button and StatusBadge in three reviewed groups, empties the style-token debt baseline and adds print styles.
status: draft
ticket: HYB-488
updated: 2026-12-10
tags: [HYB-488, design-system, console]
sources:
  - resource: ../../../packages/design-system/styles/tokens.css
  - resource: ../../../packages/design-system/styles/console.css
  - resource: ../../../packages/design-system/styles/semantic.css
  - resource: ../../../packages/design-system/styles/visual.css
  - resource: ../../../apps/console/src/shared/visual.css
  - resource: ../../../apps/console/src/shared/styles.css
  - resource: ../../../apps/console/src/shared/style-tokens.test.ts
  - resource: ../../../apps/console/src/shared/style-token-baseline.ts
  - resource: ../../../apps/console/src/shared/contrast.test.ts
  - resource: ../../../apps/console/src/shared/controls/controls.css
  - resource: ../../../apps/console/src/shared/controls/controls-render.test.tsx
  - resource: ../../../apps/console/src/shared/list/ListParts.tsx
  - resource: ../../../apps/console/src/main.tsx
  - resource: ../../../apps/console/src/app/service-shell.css
  - resource: ../../../apps/console/src/app/AccountMenu.tsx
  - resource: ../../../apps/console/src/app/ServiceHeader.tsx
  - resource: ../../../apps/console/src/app/shell.test.tsx
  - resource: ../../../apps/console/src/shared/page-header/PageHeader.tsx
  - resource: ../../../apps/console/src/shared/dialog/Dialog.tsx
  - resource: ../../../apps/console/src/shared/toast/Toast.tsx
  - resource: ../../../apps/console/src/shared/state-view/vocabulary.ts
  - resource: ../../../apps/console/src/shared/kpi/KpiTile.tsx
  - resource: ../../../apps/console/src/shared/kpi/kpi-render.test.tsx
  - resource: ../../../apps/console/src/shared/boxes.css
  - resource: ../../../apps/console/THIRD_PARTY_NOTICES.md
  - resource: ../../../apps/console/src/shared/table/DataTable.tsx
  - resource: ../../../apps/console/src/shared/table/data-table-model.ts
  - resource: ../../../apps/console/src/shared/table/data-table.css
  - resource: ../../../apps/console/src/shared/table/data-table.test.tsx
  - resource: ../../design-system.md
  - resource: ../../../.agents/rules/service-screen-style.md
---

# Console design foundations

HYB-488 gives the console one token vocabulary and one set of shared components, then applies them module by module. Step 1 is this record, the semantic token layer, its guard and a contrast test. Step 1 changes no rendered value.

## Audit summary

This audit is from source inspection only, at `origin/main` 7acd4337. No rendered measurement was taken for this record.

### Facts

- There are three token layers:
  - `packages/design-system/styles/tokens.css` holds the supplied archive primitives and archive roles. It stays byte-identical (SHA-256 `3c4e5c6f5395c9012b796b4e47eeb6e993b287d5b02e72ad1e8a7939b8470bc7`, unchanged by this step).
  - `packages/design-system/styles/console.css` holds two kinds of token. The first is console primitives: `--space-*`, `--text-*`, `--control-h` and `--weight-*`. The second is console roles: `--surface-*`, `--border-*`, `--fill-primary` and `--focus-offset`. It also re-points some archive role names (`--surface-page`, `--border-row` and others) at the console roles.
  - `apps/console/src/shared/styles.css:1-35` holds the legacy aliases `--type-*-size`, `--navy`, `--teal`, `--line`, `--muted`, `--c-*` and `--ui-*`.
- The load order is `tokens.css`, then `console.css`, then the console stylesheets (`apps/console/src/main.tsx:13-16`). The design-module prototype also imports `console.css` (`docs/design-modules/00-scalable-console/r1/style.css:2`). Console-only tokens therefore must not go into `console.css`.
- Conflict 1:
  - The archive sets `--type-h1-size` to 30px (`tokens.css:38`), and `styles.css:2` sets it to `--text-24`.
  - The console `h1` rule uses `--text-24`, and `--text-20` below 768px (`styles.css:167-170`, `:1082-1084`).
  - No console CSS reads `--type-h1-size`.
- Conflict 2:
  - The archive sets `--hb-focus-offset` to 3px (`tokens.css:46`). `console.css` sets `--focus-offset` to 2px.
  - Every console focus rule uses `--focus-offset`. No console CSS reads `--hb-focus-offset`.
- The guard in this step measured 889 counted items in 82 console CSS files:
  - 149 references to `--hb-*` tokens.
  - 187 references to legacy aliases.
  - 531 references to duplicate archive role names.
  - 21 literal z-index values.
  - 1 non-zero radius (`999px`).
  - No colour literal in any CSS declaration value or TSX style value, and no box shadow other than `none`.
  - The largest `--hb-*` consumers are `--hb-font-mono` (47), `--hb-focus-w` (32) and `--hb-lh-arabic` (22).
- These `z-index` values are in use:
  - 1 (10 rules), 2 (5), 3, 5, 10 and 20.
  - 100 for the toast (`styles.css:1007`).
  - 1000 for the skip link (`styles.css:211`).
- These are the measured WCAG contrast ratios:
  - The archive success pair `#2e7d4f` on `#e8f3ec` is 4.44:1, below 4.5.
  - `--text-label` `#66717c` on `--surface-active` `#edf0f3` is 4.35:1.
  - The focus ring `#235b94` on the navy fill `#1b3a5c` is 1.66:1.
  - Every other pair checked by `contrast.test.ts` passes.

### Findings from the phase-1 audit, not re-measured here

- `h2` size drifts between 14, 16, 18 and 20px across 51 CSS files.
- There are 233 per-screen button rules, two KPI implementations and five tag variants.
- `.status.failed` uses warning colours.
- The shell cascade is stacked: base shell, service shell and remaining-shell rules override each other.

### Assumptions and unknowns

- The phase-1 counts above are taken from the audit as given. The step that removes each finding re-measures it.
- No external professional reference was consulted for this record. See open items.

## Owner and root decisions

Owner, 2026-12-08:

- Density: the default is 16px text with 44px rows and controls. A table may opt in to compact 14px text with 36px rows, only under a fine pointer with no coarse pointer.
- Header: one row, 56px high, with an account menu that holds workspace, user, environment and sign-out.
- Sidebar: persistent from 1024px, 240px wide. Below 1024px it is a drawer opened by the menu button. Refined before step 3: below 1024px a simple, accessible disclosure toggle; navigation text 14/20; items 40px under a fine pointer and 44px under a coarse pointer; the selected item shown by fill and weight 600 only.
- Header, refined before step 3: brand at inline-start, the environment label, a screen search affordance at inline-end, and workspace, user and sign-out merged into one account menu.
- Page header, set before step 3: breadcrumbs, then the title and status badges with up to three primary actions on one row, then the description, then optional tabs. The review cluster stays in review mode only.
- Dark mode is deferred. Semantic tokens must allow adding it later without touching component or module CSS.

Root:

- Navy (`--fill-primary`) is the only fill accent. Teal is not a fill or text colour in the console; no console CSS reads `--teal`. Its remaining role is inside the supplied colour logo artwork, which stays unchanged.
- IBM Plex is kept.
- Radius is 0. Elevation is a 1px border plus an opaque surface, with no shadow, blur, gradient or translucency.
- Weights are 400 and 600 only. Body text is 16px.

### IBM Plex licence check

This was checked on 2026-12-08 in this worktree.

- The console depends on `@fontsource/ibm-plex-sans`, `-sans-kr`, `-sans-arabic` and `-mono` at 5.3.0 (`apps/console/package.json`).
- Each installed package declares `"license": "OFL-1.1"`. Each ships a `LICENSE` file that contains the SIL Open Font License 1.1 text and IBM Corp. copyright lines.
- The repository does not track the font licence files themselves. `apps/console/license-notices.ts` copies each package `LICENSE` into the build's `licenses/` directory.
- `apps/console/THIRD_PARTY_NOTICES.md:3` states the OFL-1.1 terms, and the repository `THIRD_PARTY_NOTICES.md:7` records the design-preview copy.

Result: PASS for keeping IBM Plex under OFL-1.1 with the existing notice path. This is an engineering check, not legal advice.

## Token architecture

There are three layers, assigned by token name rather than by file. Each layer reads only the layer below it.

| Layer | Token names | Defined in | Read by |
| --- | --- | --- | --- |
| Primitive | `--hb-*` | `tokens.css` (archive, byte-identical) | semantic layer only |
| Primitive | `--space-4` to `--space-48`, `--text-12` to `--text-32` with `-lh`, `--text-mono-14`, `--weight-regular`, `--weight-strong`, `--control-h`, `--control-h-compact` | `console.css` | semantic layer; spacing, weight and control height also directly |
| Primitive | `#276b44` (success foreground) | `semantic.css` | `--status-success-fg` only |
| Semantic | text, surface, fill, border, status, focus, font, type role, z-index and density names in the table below | `tokens.css` roles, `console.css` roles, `semantic.css` | component and module CSS |
| Legacy alias | `--type-*-size`, `--navy`, `--teal`, `--line`, `--muted`, `--c-*`, `--ui-*` | `styles.css`, `tokens.css` | nothing new; shrink-only baseline |
| Duplicate role | `--surface-page`, `--surface-table-head`, `--surface-flow`, `--surface-disabled`, `--surface-hover`, `--surface-primary`, `--surface-brand`, `--border-control`, `--border-row`, `--border-nav`, `--border-section`, `--border-header`, `--indicator-active` | `tokens.css`, re-pointed in `console.css` | nothing new; shrink-only baseline |
| Component | `--button-*`, `--field-*`, `--badge-*`, `--table-*` where a component needs its own setting | shared component CSS from step 2 | that component |

Each duplicate role resolves to the same value as a semantic name:

- `--surface-page` and `--surface-primary` match `--surface-base` and `--fill-primary`.
- `--surface-table-head`, `--surface-flow` and `--surface-disabled` match `--surface-muted`.
- `--surface-hover` matches `--surface-active`.
- `--surface-brand` and `--indicator-active` match `--fill-primary` (`#1b3a5c`).
- `--border-control` matches `--border-input`.
- `--border-row` and `--border-nav` match `--border-divider`.
- `--border-section` and `--border-header` match `--border-container`.

Three archive role names are not duplicates and are not counted:

- `--accent-secondary` is teal and has no semantic equivalent. It is retired by the navy-only decision and is unread.
- `--type-brand-size` is the brand lockup size and is unread.
- `--border-total` (`--hb-line-strong`) is the strong total-row rule. It is kept as the semantic strong border; the step-1 draft name `--border-strong` was dropped as its duplicate.

`semantic.css` is loaded by the console only, after `console.css` (`apps/console/src/main.tsx:15`). Every value comes from an existing primitive, except two kinds of literal. The first is the z-index scale. The second is the success foreground, which has no darker archive primitive. Dark mode later overrides the semantic layer in one `[data-theme="dark"]` block. Components never read primitives, so they need no change.

### Semantic vocabulary for new CSS

| Group | Tokens |
| --- | --- |
| Text | `--text-body`, `--text-muted`, `--text-label`, `--text-link`, `--text-disabled`, `--text-on-primary` |
| Surface | `--surface-base`, `--surface-muted`, `--surface-active`, `--surface-overlay` (dialog, popover), `--surface-backdrop` (opaque modal backdrop) |
| Fill | `--fill-primary`, `--fill-primary-hover` |
| Border | `--border-divider`, `--border-container`, `--border-input`, `--border-total`, `--border-width`, `--radius` |
| Status | `--status-{neutral,info,success,warning,danger}-{fg,bg}` |
| Focus | `--focus-ring`, `--focus-offset` (2px), `--focus-ring-width` (3px) |
| Font | `--font-body`, `--font-mono`, `--font-arabic`, `--line-height-arabic` |
| Type roles | `--font-size-{role}`, `--line-height-{role}`, `--weight-regular`, `--weight-strong` |
| Spacing | `--space-4` to `--space-48`, `--space-section`, `--space-64` |
| Control | `--control-h`, `--control-h-compact` |
| Z-index | `--z-raised`, `--z-sticky`, `--z-popover`, `--z-toast`, `--z-skip-link` |
| Density | `--density-font-size`, `--density-line-height`, `--density-row-h` |

Status pairs always carry text next to the colour; colour never carries state alone. The neutral pair is body text on the muted surface.

### Conflict resolution

- Page title: the `page-title` role is 24/32, and 20/28 below 768px, which matches the rendered `h1` today. The archive 30px `--type-h1-size` is not adopted. `--type-h1-size` is a legacy alias that new CSS may not read.
- Focus offset: `--focus-offset` at 2px is the only offset. The archive `--hb-focus-offset` at 3px stays in the unchanged archive file and is unread. New CSS may not read any `--hb-*` token.

### Contrast

`apps/console/src/shared/contrast.test.ts` resolves the `:root` tokens of `tokens.css`, `console.css` and `semantic.css` and computes WCAG 2 contrast ratios. It requires these minimums:

- Every status foreground: 4.5:1 on its own background and on `--surface-base`.
- `--text-body`, `--text-muted`, `--text-link` and `--text-disabled`: 4.5:1 on the base, muted and active surfaces.
- `--text-label`: 4.5:1 on the base and muted surfaces.
- `--text-on-primary`: 4.5:1 on the primary fill and its hover.
- `--focus-ring`: 3:1 on the base and muted surfaces.

The following contrast decisions and changes apply:

- Success foreground: the archive pair is 4.44:1, which fails for 12px/600 badge text. `--status-success-fg` is therefore `#276b44`, which gives 5.64:1 on the success background and 6.42:1 on white. No current rule reads the token. The rendered change arrives with StatusBadge in step 2 and is listed there.
- Label on the active surface was 4.35:1 under the archive values. Under the 2026-12-08 visual system `--text-label` and `--text-muted` are both `#4b5560` and `--surface-active` is `#eef2f5` (6.74:1), but table rules still never read `--text-label`. Since step 4, `contrast.test.ts` asserts that `table.css`, `data-table.css` and `list-pattern.css` never read `--text-label`, and that every text colour those files draw reaches 4.5:1 on `--surface-active`, `--surface-muted` (hover) and `--int-fill` (selected).
- Focus on fill: the ring on the navy fill is 1.66:1. Buttons keep the 2px `--focus-offset`, so the ring is drawn on the page surface outside the button, where it reaches 7.01:1 on white. Step 2 asserts that no fill component uses a zero or negative offset. A `--focus-ring-on-fill` token is planned for focus drawn inside a fill and for dark mode. It is added with dark mode, or earlier if a component needs an inset ring.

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
- Z-index: the scale has five levels. Native dialogs use the top layer and need no z-index.
  - raised, 1: sticky cells.
  - sticky, 2: sticky header corner.
  - popover, 20: menus and disclosures. The current 3, 5 and 10 values map here in step 7.
  - toast, 100.
  - skip link, 1000.
- Density: `--density-*` defaults to body 16/24 and a 44px row.
  - An element with `data-density="compact"` gets 14/20 and `--control-h-compact` (36px) under a fine pointer with no coarse pointer.
  - Under a coarse pointer it keeps 44px.
  - No element uses the attribute yet. Step 4 introduces it on DataTable.

## Shell specification (step 3)

The owner refined this specification on 2026-12-08, before step 3 started. The refined form below replaces the step 1 draft, which had a drawer with a backdrop below 1024px.

- Header: one row, 56px high from 768px, on `--surface-base` with a bottom `--border-divider`.
  - Inline-start: the Navigation toggle (below 1024px), the canonical brand lockup with unchanged clear space, and the environment label, truncated at 32ch.
  - Inline-end: the menu search affordance ("Search menu", which moves focus to the sidebar's search field), My work, Help, the language control and the account menu button. Below 1024px, My work and Help move into the opened navigation panel, whose search field replaces the header button. Below 768px the language control moves there too, and the environment label takes a second header row.
  - The customer portal has no sidebar. Below 1024px its My work and Help items move into the account menu, so the header keeps one row with the language control and the account menu.
  - The account menu holds workspace, user, environment and sign-out. It follows the menu button pattern:
    - Enter, Space and Down Arrow open it on the first item, and Up Arrow opens it on the last.
    - Arrow keys wrap, and Home and End jump to the first and last item.
    - Escape closes it and returns focus to the button. Tab closes it and moves on.
    - Items are 44px.
- Sidebar: from 1024px it is persistent at 240px with an inline-end `--border-divider`. Navigation text is 14/20. Items are 40px under a fine pointer and 44px under any coarse pointer.
  - The selected item uses `--surface-active`, weight 600 and `aria-current="page"`, with no accent strip.
  - Below 1024px a Navigation toggle shows the same panel in the page flow above the content. The toggle is a disclosure button with `aria-expanded` and `aria-controls`.
  - Escape inside the panel closes it and returns focus to the toggle. Choosing a screen closes it.
  - It is an in-flow disclosure, not a modal drawer, so there is no backdrop and no focus trap.
- Page header: breadcrumbs 14/20, then one row with the title and status badges at inline-start and up to three primary actions at inline-end, then the description 16/24 at most 72ch, then optional tabs. The review cluster renders only in review mode (`?review=1`), on its own row below the title row.
- Content uses the full remaining width with no centred maximum width. Gutters are 32px from 1024px, 24px from 768 to 1023px and 16px below 768px.
- `.shell-grid` gives a 12-column grid with 24px gaps for later steps; a child sets `--span`.
- One shell stylesheet replaces the stacked base, service and remaining-shell cascade.
- RTL mirroring:
  - The shell uses logical properties only. In Arabic the sidebar, drawer and menu button sit at inline-start, on the right.
  - Directional chevrons and breadcrumb separators mirror.
  - The logo, IDs, dates, codes, money and the progress direction of numbers do not mirror.

## Components and cross-cutting patterns

| Item | Step | Notes |
| --- | --- | --- |
| Button (primary, secondary, quiet) | 2 | navy fill for primary only; `aria-disabled` blocked style |
| Field (input, select, textarea, label, hint, error) | 2 | 44px; error stated in text, not by colour alone |
| StatusBadge | 2 | five tones from the status pairs; replaces five tag variants; fixes `.status.failed` |
| aria-disabled contract | 2 | focusable, `aria-describedby` reason (`usability.md`) |
| Breadcrumb and page header component | 3 | one component with title, status, review cluster and actions; replaces per-screen markup |
| App shell (header, account menu, sidebar, drawer) | 3 | RTL mirroring rules above |
| DataTable, list, skeleton | 4 | density opt-in |
| Numeric, date and currency cells | 4 | tabular figures, end alignment, no wrapping; locale formatting of digits and separators only, never changing jurisdiction, currency or precision; ISO currency shown with each amount |
| Narrow-table behaviour | 4 | priority columns per table, horizontal scroll inside the table region, sticky first column (row header), row-list fallback at 640px kept |
| Empty, loading and error copy patterns | 5 | one sentence pattern per state, glossary terms, unknown kept distinct from empty and zero (`usability.md`) |
| Dialog, Toast, StateView | 5 | |
| KPI tile | 6 | one implementation |
| Print styles | 7 | shell hidden, tables unclipped, black text on white, URLs of evidence links printed |
| Global search and command palette | deferred | not in HYB-488; recorded as a later need |
| Keyboard shortcuts | deferred | candidate list for later: focus search, next and previous row, open row, close dialog; none are added in HYB-488 |

## Step plan and acceptance criteria

All steps pass `npx tsc --noEmit`, `npm test` (including `style-tokens.test.ts` and `contrast.test.ts`) and `npm run build`. The baseline never grows, and `tokens.css` is unchanged. Steps 2 to 7 change rendered screens. Each lists the affected screens and marks them for renewed owner review under `screen-review.md`, and each records external reference evidence before implementation.

1. **Foundations (this step).** The design record, `semantic.css`, the per-category guard and the contrast test are in place. No computed style changes.
2. **Primitives.**
   - Button has primary, secondary, ghost and destructive variants, blocked and busy states and the supplied icons, and the shared pager renders through it.
   - Field covers input, select and textarea with label, hint and error.
   - StatusBadge has five tones on the status pairs. `.status.failed` reads danger.
   - Blocked controls use `aria-disabled` with a described reason. A test asserts no native `disabled` on these components.
   - No fill component uses a focus offset of zero or less.
   - The success colour change is listed as a visual change.
3. **App shell.**
   - The header is one 56px row at every width from 768px.
   - The account menu holds workspace, user, environment and sign-out.
   - The sidebar is persistent at 240px from 1024px. Below 1024px it is an in-flow disclosure opened by a Navigation toggle, and Escape returns focus to the toggle; this replaces the drawer with a focus trap, per the owner's 2026-12-08 refinement.
   - One shell stylesheet remains, and the shell's z-index values come from `--z-*`.
   - The breadcrumb and page header component is used on every screen.
   - RTL mirroring is checked in Arabic.
4. **DataTable, list and skeleton.**
   - One table component is used for the shared table rules.
   - `data-density="compact"` works only under a fine pointer.
   - Numeric, date and currency cells follow the formatting rule.
   - Narrow-table behaviour is applied, with priority columns declared per table.
   - The skeleton is static.
   - Label-coloured text is not drawn on `--surface-active`.
5. **Dialog, Toast and StateView.**
   - One dialog with an opaque backdrop and a container border.
   - One toast in a live region at `--z-toast`.
   - StateView uses the empty, loading and error copy patterns, keeping unknown distinct from empty and zero.
6. **KPI tile.**
   - One KPI implementation replaces both.
   - The value uses the kpi-value role with tabular figures.
   - Column counts avoid single orphan cells.
7. **Per-module application.**
   - Module CSS moves to the semantic vocabulary module by module.
   - All console buttons render through the shared Button, and per-screen button rules drop from 233 to the remaining layout-only rules, each listed.
   - StatusBadge replaces the five tag variants, and per-screen field markup moves to Field.
   - The baseline reaches zero for archive, legacy, duplicate, colour, shadow, radius and z-index.
   - `h2` uses the section role everywhere.
   - Print styles are added.

## Guard

`apps/console/src/shared/style-tokens.test.ts` counts the following items per console CSS file, in separate categories:

- `archive`: references to `--hb-*` tokens.
- `legacy`: references to legacy aliases.
- `duplicate`: references to duplicate archive role names.
- `colour`: colour literals in any declaration value. Colour literals in style values of non-test TS and TSX files count here too.
- `shadow`: box shadows other than `none`.
- `radius`: non-zero radii.
- `zIndex`: literal z-index values other than `0`.

`apps/console/src/shared/style-token-baseline.ts` lists the allowed count per file and category. The guard fails in these cases:

- A count exceeds its entry. A missing entry allows none, so moving debt from one category to another also fails.
- An entry exceeds the current count, so the baseline is lowered whenever debt is removed and can only shrink.

The existing checks for type, weight, spacing and undefined properties also accept the semantic type roles and read `semantic.css` as a foundation.

## Open items

- External reference evidence (`service-screen-style.md`, "Full viewport and external reference evidence"): before step 2 and each later visual step, record:
  - the exact professional service screens or official design guides consulted;
  - the observed pattern;
  - what is adopted and what is rejected, and why.

  This was not done for step 1, which changes no layout. Step 3 records its references below.
- Visual design lead: steps 2 to 7 need the ui-designer role under `service-screen-style.md`.
- Dark mode values and `--focus-ring-on-fill` are deferred. Only the token structure is prepared.

## Review

- ui-designer review of 43feae4c: PASS WITH CONDITIONS. Correction commit:
  - success contrast and the contrast test;
  - focus on fill;
  - `--border-strong` dropped in favour of `--border-total`;
  - `--font-family-mono` and `--font-family-arabic` renamed to `--font-mono` and `--font-arabic`;
  - the per-category guard with duplicate roles, shadow, radius, z-index and TSX colour checks;
  - layers by token name, added plan items and acceptance criteria;
  - the teal role in `docs/design-system.md`.

## Verification (step 1)

These were run in `apps/console` on the branch `feat/HYB-488-foundation-tokens`, on macOS with Node 22, after the correction commit:

- `npx tsc --noEmit`: PASS.
- `npm test`: PASS, 2,117 tests, 2,112 pass, 0 fail, 5 skipped.
- `npm run build`: PASS.
- `tokens.css` SHA-256 unchanged: PASS.
- No name defined in `semantic.css` was previously defined or read by console CSS, and no element sets `data-density`: PASS by source scan, so no computed style changes.
- Rendered screen comparison: UNVERIFIED. Owner screen verification is separate.

## Step 2: shared control primitives

Step 2 adds three shared components under `apps/console/src/shared/controls/` and moves the shared pager to them. It does not sweep module button, tag or field rules; that is step 7.

### External reference evidence

These pages were read on 2026-12-08 for this step:

- GOV.UK Design System, Error message (`design-system.service.gov.uk/components/error-message/`). Observed: the message sits after the label and hint and before the input, it is linked through `aria-describedby` with the hint, and it carries an "Error:" prefix. Adopted: the order, the linking and the prefix, here visible in weight 600 rather than visually hidden. Rejected: marking the field by a red border alone; the border changes only together with the worded message.
- GOV.UK Design System, Button (`design-system.service.gov.uk/components/button/`). Observed: disabled buttons have poor contrast and confuse users; warning buttons are rare and never rely on red alone; double submission is prevented. Adopted: blocked buttons stay focusable with a described reason, the destructive variant is outlined and its label states the action, and a busy button ignores presses. Rejected: native `disabled`.
- GOV.UK Design System, Tag (`design-system.service.gov.uk/components/tag/`). Observed: the text states the status, colour never carries it alone, colours stay consistent and tags are not interactive. Adopted: StatusBadge is a non-interactive word with a square dot on one fixed pair per tone.
- Carbon Design System, Button usage (`carbondesignsystem.com/components/button/usage/`). Observed: primary, secondary, tertiary, ghost and danger variants; 16 or 20px icons in the label colour; danger is not used icon-only. Adopted: four variants, a 20px icon in `currentColor`. Rejected: a danger fill (the console keeps navy as the only fill) and Carbon's rounded or elevated treatments.

An Atlassian Lozenge page was requested and returned no content, so it is not cited.

### Components

- **Button** (`Button.tsx`): variants `primary` (navy fill), `secondary` (outlined, default), `ghost` (no border or fill) and `destructive` (danger-coloured outline and text on the base surface, danger background on hover, no fill). The default height is `--density-row-h` (44px, 36px inside `data-density="compact"` under a fine pointer); `size="compact"` gives 36px only under a fine pointer with no coarse pointer. `blocked` sets `aria-disabled="true"`, keeps the button focusable, turns presses (including a form submit) into no-ops and adds `reasonId` to `aria-describedby`. `busy` sets `aria-busy="true"` and also ignores presses. With `busyLabel`, a busy button shows an 8px outlined square marker and the busy label in place of its content, and a polite live region next to the button (rendered empty while idle, so it exists before the change) announces the label; without `busyLabel` no live region is rendered. `icon` takes only a supplied SVG (`chevron-down`, `close`), drawn as a `currentColor` mask and hidden from assistive technology. Focus uses `--focus-ring-width` and the 2px `--focus-offset`, so the ring sits on the page surface. The props type omits `disabled`.
- **Field** (`Field.tsx`): label, then hint, then error, then the control, which a render function receives as `id`, `aria-describedby` (error, then hint), `aria-invalid` and `aria-required`. It works for input, select and textarea. The error is a square danger marker, the word "Error:" in 600 and the message in the danger colour, with the danger border added only alongside that text. The required marker is the copy "(required)", "(필수)" or "(مطلوب)"; native `required` is not set, so browser validation bubbles do not replace the field error.
- **StatusBadge** (`StatusBadge.tsx`): tones `success`, `warning`, `danger`, `info` and `neutral`, each reading its `--status-*-fg` and `--status-*-bg` pair through `--badge-fg` and `--badge-bg`. It is badge type 12/16 600 with an 8px square dot and 4/8px padding, no border and no radius.
- **Shared pager** (`ListParts.tsx` `ListPager`): First, Previous and Next render through Button. A blocked page control keeps focus and names its reason in a visually hidden sentence ("This is the first page.", "The previous page position was not kept. Use First." or "There is no later page.", with Korean and Arabic candidates in `list-copy.ts`). The pager buttons carry only the primitive classes; the legacy `live-secondary` class is dropped, so module rules on `.live-secondary` no longer reach them. The dead `.list-pager-nav button:disabled` rule is removed.

### Visual changes

These change rendered output and need renewed owner review under `screen-review.md` where the affected screens are fixed:

- Success status text moves from `#2e7d4f` to `#276b44` (`--status-success-fg`) wherever `.status.ready`, `.status.completed` or a success StatusBadge renders.
- `.status.failed` moves from the warning pair to the danger pair (`--status-danger-fg` on `--status-danger-bg`).
- `.status.pending` and `.status.processing` read the info pair, and `.tag` and the `.status` base read semantic tokens of identical value; neither changes a computed colour.
- Shared pager buttons on screens that use `ListPager` (identity access, service accounts, my-security sessions, preservation lists and the list pattern screens): a blocked page button no longer leaves the tab order. Its blocked appearance is the existing shared blocked style (no fill, divider border, muted text). The pager buttons now take the secondary Button style (16px inline padding) instead of any module `.live-secondary` rule; seven module stylesheets define `.live-secondary` rules. Module rules that select `button` by element inside a screen container (for example `.remaining-security` rules) can still reach the pager and are left for step 7. No module rule selects the pager buttons through `.list-pager`; `service-accounts.css:20` targets only the pager container.
- No current screen renders Button, Field or StatusBadge apart from the pager, so their own styling is visible only where later steps adopt them.

Source scan found no TSX that renders the `.status` class, so the `.status` changes may have no rendered consumer in the current console. This was not checked in a browser.

### Debt

`shared/styles.css` falls from 23 to 15 archive references and from 90 to 86 legacy references; the baseline is lowered to match. `controls.css` adds no debt.

### Not done in step 2

The module sweep belongs to step 7: all console buttons rendering through Button (233 per-screen rules), replacing the five tag variants and the per-screen field markup. `.tag` and the page-header cue tags keep their current look. The supplied icon set has no alert icon, so the field error uses a square marker; an alert icon needs an owner-supplied asset.

### Verification (step 2)

Run in `apps/console` on `feat/HYB-488-primitives`, macOS, Node 22:

- `npx tsc --noEmit`: PASS.
- `npm test`: PASS, 2,128 tests, 2,123 pass, 0 fail, 5 skipped (before the review correction).
- After the ui-designer review correction (busy label, pager classes, copy): `npx tsc --noEmit` PASS; `npm test` PASS, 2,129 tests, 2,124 pass, 0 fail, 5 skipped; `npm run build` PASS.
- ui-designer review of f97ce318: PASS WITH CONDITIONS; the correction commit addresses the busy announcement, the pager's legacy class, the step 2 and step 7 wording and the Korean pager copy.
- `npm run build`: PASS; the two icons are emitted as hashed assets.
- `--radius` resolves to `--hb-radius`, which is `0` in `tokens.css`.
- Rendered screens, Arabic and Korean layout of the field and badge, and the blocked pager in a browser: UNVERIFIED. Owner screen verification is separate, and the ui-designer review of this step has not run.

## External references (step 3)

These public pages were fetched on 2026-12-08. "Fact" is what the page states, and "adopted" and "rejected" are our reading. The patterns are assumed current on that date and suited to an operations console. None was tested with our users. No third-party asset or dependency is taken.

| Source | Fact | Adopted | Rejected, and why |
| --- | --- | --- | --- |
| IBM Carbon, [UI shell header usage](https://carbondesignsystem.com/components/UI-shell-header/usage/) | The header spans the full width at the top. The menu button and product name sit at the start. Utilities sit at the end: search first, then help, notifications and account. Header links collapse into the left-panel menu as the header narrows. A skip link comes first. No height is given. | Start and end groups, search first and account last, utilities moving into the navigation panel at narrow widths, the existing skip link. | Icon-only utilities: only two icons are supplied, and text labels are clearer in three languages. The product switcher: there is one product. |
| Atlassian, [navigation system layout](https://atlassian.design/components/navigation-system/layout/examples) | The top navigation is 56px by default, with start, middle and end slots. The side navigation has a 240px minimum. At 1,023px and below it collapses and opens as an overlay from a toggle. | The 56px header, the 240px sidebar and the 1024px toggle breakpoint. | The overlay and the resizable splitter: the owner chose a simple disclosure, and resizing adds state with no stated need. |
| GitHub Primer, [PageHeader](https://primer.style/product/components/page-header/) | Context, such as breadcrumbs, comes before the title area. Actions are a group after the title, the description follows, and navigation tabs come last. No action limit is given. | The order: breadcrumbs, title with actions, description, tabs. | Actions hidden on narrow widths: ours wrap below the title below 768px. The three-action limit is the owner's. |
| W3C WAI-ARIA APG, [menu button](https://www.w3.org/WAI/ARIA/apg/patterns/menu-button/) and [menu](https://www.w3.org/WAI/ARIA/apg/patterns/menubar/) | The button has `aria-haspopup="menu"`, `aria-expanded` and an optional `aria-controls`. Enter, Space and Down Arrow open the menu on its first item, and Up Arrow on its last. Escape closes it and returns focus. Tab leaves and closes it. Arrows may wrap. Enter activates an item and closes the menu. | All of these, for the account menu. Workspace, user and environment are plain text outside the `role="menu"` list, because a menu holds only menu items. | Letter typeahead: it is optional, and the menu has at most four items. |
| W3C WAI-ARIA APG, [disclosure navigation](https://www.w3.org/WAI/ARIA/apg/patterns/disclosure/examples/disclosure-navigation/) | Site navigation uses disclosure buttons with `aria-expanded` and `aria-controls`, not the menu role. The current link has `aria-current="page"`. Escape closes and returns focus to the button. | The Navigation toggle and `aria-current="page"` in the navigation. | None. |

## Step 3 record

### Changes

- The header, toggle and menu:
  - `app/ServiceHeader.tsx` renders the one-row header and the Navigation toggle.
  - The Navigation toggle and the account menu button use the step 2 `Button` (ghost variant, chevron icon at the end). The shell keeps its 14px header text and 16px icon size over the Button defaults. My work and Help stay `<details>` summaries, and the language control keeps its own button; moving them to `Button` is step 7.
  - `app/AccountMenu.tsx` renders the account menu.
  - `app/shell-keys.ts` holds the key and breakpoint logic, and `app/shell-copy.ts` the shell labels.
  - New labels, with Korean and Arabic drafts that need terminology review: "Navigation" ("내비게이션", "التنقل"), "Search menu" ("메뉴 검색", "البحث في القائمة") and "Signed in as" ("로그인 사용자", "تم تسجيل الدخول باسم").
- One shell stylesheet: `app/service-shell.css`.
  - The shell rules in `planning/planning.css` are removed: header, layout, sidebar, menu dialog, preview strip, portal navigation and review tools. The session-strip and menu-identity rules are removed too.
  - `app/header.css` keeps only the language control. Its dead `.top-actions` rules are removed.
  - Shell z-index values read `--z-*`.
  - The baseline for `header.css`, `service-shell.css`, `page-header.css` and `planning.css` drops by 22 archive, legacy, duplicate and z-index items.
- Icons: the supplied `chevron-down.svg` replaces the Unicode carets in the data-source summary, the rotated-border breadcrumb separators and the browser marker on navigation sections.
  - It is drawn as a CSS mask, so it takes the text colour.
  - The breadcrumb chevron points to inline-end and turns the other way in Arabic.
- `PageHeader` places up to three actions at the end of the title row; the type allows no more. The review cluster moves to its own row. No production screen passes actions yet.
- Moved controls:
  - The developer-only example workspace selector moves from the header to the review tools bar.
  - The sidebar search field, now labelled "Search menu", is shown to every user, not only in review mode. Its header button has no `aria-controls`, because it moves focus rather than showing content.
  - The sidebar panel is a `div`, so the primary `nav` inside it is not announced as a complementary landmark.
  - The account menu shows "Exit developer mode" and "Open sign-in preview" only in review mode, the same condition that shows the review tools. Outside review mode the account menu has no developer entry; review mode is entered with `?review=1` (root decision).
  - The AI Assistant button moves into My work.
  - Demo data generation, where available, sits in a strip below the header.
- The prelogin entry shell (L01 to L03) keeps its own header and session cluster. Only the shared page header and breadcrumb rules reach it.

### Affected screens

Every console screen changes visually and is marked for renewed owner review under `screen-review.md`:

- Service shell (header, account menu, sidebar, toggle and page header): U01 to U04, O01 to O03, S01 to S06, B01 to B11, I01 to I04, R01, R02, A01, M01 to M05 and P01 to P07.
- Customer portal shell (header, account menu and page header, with no sidebar): C01 to C03, and U03 and M05 in the portal audience. Below 1024px its My work and Help items are in the account menu, and the header keeps one row from 768px. The portal navigation wraps instead of overflowing at 768px.
- Entry shell, in review mode only, where the review cluster takes its own row: L01 to L03.

Only B03 is FIX'd (`docs/ui/acceptance/index.md`), so only B03 needs a bounded owner re-check.

- Its record gains a HYB-488 step 3 change-pending section. The section lists the shell changes and the bounded re-check: B03 in three languages at 1440, 1024, 900 and 390px.
- FIX stays on `43a675fd` and is not carried forward.

### Visual changes

- Header: two rows, 113 to 117px high from 768px, become one 56px row. Workspace, user and the Sign out button move from the header into the account menu.
- Sidebar: it was 256px at 1280px and wider, with a menu dialog below 1280px. It is now 240px from 1024px, with a toggle below. Items under a fine pointer go from 44px to 40px.
- Below 1024px the navigation opens in the page flow instead of a full-height dialog.
- The content gutter from 768 to 1023px goes from 32px to 24px.
- Header controls are borderless. The language and account controls lose their border.
- The breadcrumb separator is a 16px chevron icon instead of a 6px rotated border.

### Verification (step 3)

These were run in `apps/console` on `feat/HYB-488-shell`, on macOS with Node 22:

- `npx tsc --noEmit`: PASS.
- `npm test`: PASS, 2,141 tests, 2,136 pass, 0 fail, 5 skipped, after the rebase onto step 2 (2155ddd7) and the design review correction.
- `npm run build`: PASS.
- `src/app/shell.test.tsx` is registered in `npm test`. It checks:
  - the account menu's key handling and markup, with workspace, user, environment and sign-out;
  - the breakpoint mode logic;
  - the toggle's `aria-expanded` and `aria-controls`;
  - header order and one `aria-current="page"` in the navigation;
  - no physical left, right, top, bottom, width or height properties in the shell CSS;
  - z-index from `--z-*` only, and no Unicode carets;
  - the 56px header, 240px sidebar, 40 and 44px items and the selected-item rule.
- `page-header.test.tsx` covers the action row, the review row and the mirrored chevron.
- Local measurement: Vite on 127.0.0.1:8847 with headless Chromium 1243, `#/users`, in EN, KO and AR at 1440, 1280, 1024, 900, 768 and 390px. No captures were kept.
  - The header was 56px at every width from 768px, and 101px at 390px.
  - The sidebar was 240px from 1024px, and on the right in Arabic.
  - The selected item was 40px. There was one `aria-current`, no horizontal overflow and no page error.
  - Down Arrow opened the account menu on a menu item. Up Arrow wrapped to the last item. Escape closed the menu with focus on the button.
  - At 900px the toggle opened the panel. Escape from the search field closed it with focus on the toggle.
- Not verified: coarse-pointer heights, screen readers, other screens and states, the portal audience, review mode, and owner screen acceptance.

### Residuals

- Step 7 cleanup:
  - the dead `.top`, `.tnb` and `.rail` rules and their `--ui-*` aliases in `shared/styles.css`, which step 2 owns;
  - the unused `app/AccountPicker.tsx` and its `.header-account-picker` rules;
  - the entry shell's separate session cluster (`session-cluster.css`).
- Playwright QA scripts outside `npm test`:
  - `tools/menu-draft-qa.mjs`, `tools/planning-qa.mjs` and `tools/reflow-qa.mjs` now expect the one-row header, the Navigation panel and the account menu.
  - The sign-out steps in `admin-read-order-qa.mjs`, `service-accounts-qa.mjs` and `tools/financial-final-request-screen-qa.mjs` now open the account menu first.
  - `menu-draft-qa.mjs` was run against Vite on port 8847. Its shell checks passed in EN, KO and AR at 1440, 900 and 390px, including the 390px Navigation panel. It then stopped at `#/connections?service=local`, which needs the local backend service that was not running.
  - `planning-qa.mjs` cannot start: its input `docs/features/HB-72/screen-registry.json` is missing from the tree.
  - `reflow-qa.mjs` and the sign-out scripts need a signed-in local service and were not run.
- ui-designer review of 2d101540 and 92e1de64: PASS WITH CONDITIONS. The correction commit addresses the portal header below 1024px, the Search menu button, the sidebar landmark, the developer entry and the Navigation and Signed in as labels.
- Correction check: headless Chromium on Vite port 8847, `#/portal/overview` in EN, KO and AR at 390, 768, 1023 and 1440px. The header was 56px at 768px and wider (101px at 390px, with the environment row). The logo kept 155px (135px below 768px, the existing narrow rule). There was no overlap, no horizontal overflow and no page error. Below 1024px the account menu listed My work and notifications, Background jobs, Contribution and support and My security. `menu-draft-qa.mjs` shell checks passed again.
- Technical-writing review of the Korean and Arabic drafts is pending.

## Visual system (2026-12-08)

The owner rejected the austere archive look on 2026-12-08 and decided that the console must visibly look like an enterprise cloud console. That decision overrides the archive rules of zero radius, no shadows, weights 400/600 only and square chips. The binding rules that remain (logo geometry, local IBM Plex, no source comments, at most 1,500 lines per file, no decorative coloured borders or accent edge strips, full viewport width, WCAG 2.2 AA, EN/KO/AR with RTL) are listed in [design-system.md](../../design-system.md#binding-rules). The ui-designer spec values were applied as given except one contrast correction: the top-bar search border `#50657b` measured 2.68:1 against the bar, so it is `#5a7088` (3.15:1).

### References

- Cloudscape Design System (AWS): foundations for colour, typography and spacing, and the app layout, top navigation, side navigation, container, header, table, key-value pairs, status indicator, flashbar, alert, breadcrumb group, tabs and button components. <https://cloudscape.design/>
- Fluent 2 (Microsoft): elevation, shapes, colour and typography. <https://fluent2.microsoft.design/>

No asset, icon, logo or code from either system is used. The status, menu and search icons are drawn in-house in the supplied 24-grid, 1.75-stroke line style.

### Adopted

- A dark navy 48 px top bar with the reverse lockup, a centred menu search and ghost utility buttons; a white 240 px side navigation with group labels and a tinted current item; a grey canvas with white containers (8 px radius, hairline border, light elevation).
- 4 px radius on controls, 14/20 body and control text, 32 px controls under a fine pointer (44 px under a coarse pointer), 600-weight button labels, weight 700 for page titles and KPI values.
- An interactive blue for primary buttons, links, focus and the current navigation item; neutral 2 px underline for the selected tab; tinted alerts without borders; status badges on tinted pairs; supplied-chevron selects and disclosures.
- Below 1024 px an overlay navigation drawer with focus moved to the search on open and Escape, scrim or close returning focus to the toggle.
- A centred sign-in card with full-width primary submit and full-width demo-account buttons.

### Rejected

- A blue selected-tab indicator (the tab underline stays neutral).
- Coloured alert borders and left edge strips; a left indicator bar on the current navigation item.
- Pill-shaped buttons.
- Vendor icons, logos, fonts or component code.

### Implementation

- Tokens: `packages/design-system/styles/visual.css`, loaded after `semantic.css`; it redefines the semantic and the used archive role tokens, so `tokens.css` stays byte-identical.
- Global restyle: base element rules in `apps/console/src/shared/styles.css`, the Button and Field primitives in `shared/controls/controls.css`, and component overrides in `shared/visual.css`, loaded last. A sweep replaced fixed 44 px control heights with `var(--control-h)`, `border-radius: 0` with `var(--radius-sm)`, 16 px body text with the body token, 18 px section headings with 16 px, ink borders with the control border, and removed CSS-triangle summary markers in four module files.
- Shell: `app/ServiceHeader.tsx`, `app/App.tsx` and `app/service-shell.css`. The sidebar menu search was removed in favour of the top-bar search (root decision); below 1024 px the same search moves into the drawer.
- Sign-in: `service/Service.tsx` and `service/service.css`.
- Guards: `style-tokens.test.ts` allows `var(--radius-*)`, `var(--elev-1|2|3)`, weight 700 and the 15 and 28 px text tokens; `contrast.test.ts` reads `visual.css` and checks the top bar, canvas and control-boundary pairs; the debt baseline shrank where references were removed. Playwright QA scripts that asserted zero radius, no shadow, 16 px control text or a 56 px header now assert the token radii, the elevation shadows, 14 px and 48 px; they were not run.

### Design review corrections (2026-12-08)

The ui-designer review of the first visual-system commit found two blocking amount-visibility defects and seven layout findings; all were corrected in one pass.

- Amounts: the home money KPI no longer scrolls inside its card; it is 24/32 700 tabular and wraps between currency and value. Provider names in the provider table are at least 12 ch and wrap; exact amounts never break mid-number. Below 480 px the account and source-detail cards use two equal columns and give each amount a full-width row.
- Demo data: the control is an info alert at the top of the content area with normal buttons; its steps list is a popover with the medium radius and the second elevation.
- Containers: users, source data and billing runs show each section as its own container with a 16/24 600 heading; the billing-runs vertical divider and the connections dividers that stopped at the prose measure were removed. With a selection at 1280 px and wider, users is 2fr/1fr with the detail in a sticky side container. The users workspace line is a key-value item and the search input is at most 360 px.
- Toolbar and navigation: the home "Reset scope" and "Refresh query" actions are normal buttons grouped at the toolbar's inline end; side-navigation group headers are 14/20 600 body text; the language selector no longer reserves empty space before its chevron.
- Guards: `contrast.test.ts` pins the top-bar values (`#ffffff` and `#b6c2cf` on `#0f2236`, the top-bar focus colour on brand 900), the interactive tint pair and the control border on white, and records disabled text as exempt. The shared override layer no longer uses `!important`; it raises specificity instead, because a cascade layer would lose to the unlayered module styles it must override.

### Residuals

- Screens other than home, users, source data, billing runs and connections keep their own inner layouts: inner sections still use divider rules inside the one content container, several module headings stay 20 px, and some module-specific controls keep local sizes. The home KPI row is not yet 4/2/1 columns.
- Very long exact amounts can still make the narrow home provider table scroll horizontally below about 1300 px; the values never wrap mid-number and are never rounded.
- The flashbar, drawer (400 px), key-value and status-indicator components are specified but not yet built as shared components.
- Owner screen acceptance, native-language review and coarse-pointer and screen-reader checks are pending.

### Shell polish (2026-12-08 re-review)

- Side navigation: 256 px column, 16 px top and 24 px bottom padding, sticky with its own scroll and `scrollbar-gutter: stable`. Top-level items and group headers 32 px, 14/20 600, text at 16 px; children 28 px (`--nav-child-h`, 44 coarse), 14/20 400, text at 32 px. Fills run from 8 px (top level) or 16 px (children) to 8 px before the border. Rhythm 2 px between children, 4 px between closed headers and top-level items, 12 px after an open group; the data/administration block follows a 1 px divider inset 16 px with 16 px above and below. Group hover keeps the body text colour; focus is a 2 px outline at -2 px offset; the chevron is a 16 px box with a 12 px muted glyph.
- The literal re-review figure "fills start at x=16" was applied to children only: top-level rows keep the fill at 8 px so their 16 px text is not flush with the fill edge.
- Drawer: utility rows (My work, Help, language) use the group-header anatomy with the chevron at inline-end; their menu entries use the child anatomy.
- Pre-launch notice: one 32 px line with an ellipsis and a "Details" disclosure when clipped. Demo alert: 40 px. "Related work" moved into the page-header action area as a disclosure menu (`app/RelatedWork.tsx`) that closes on Escape or an outside pointer.
- Residuals: the breadcrumb baseline, title-to-description (4 px) and description-to-tabs (16 px) spacing live in `shared/page-header/page-header.css` and are handed to the shared-files owner. Below 768 px the related-work button sits between the title and the description because the page header stacks its action row there.

## Step 4: DataTable, list and skeleton

Step 4 was first written on `feat/HYB-488-datatable` against the archive look. That branch was not merged. It is rebuilt here on the 2026-12-08 visual system and the table polish of PR #901. The component structure is unchanged, and the styles now reuse the shared table rules.

### External reference evidence

These public pages were read on 2026-12-08 for the first version of this step and were not fetched again for the rebuild. "Fact" is what the page states. "Adopted" and "rejected" are our reading. None was tested with our users, and no third-party asset, code or dependency is taken.

| Source | Fact | Adopted | Rejected, and why |
| --- | --- | --- | --- |
| W3C WAI-ARIA APG, [sortable table example](https://www.w3.org/WAI/ARIA/apg/patterns/table/examples/sortable-table/) | A `button` in the header cell sorts the column. `aria-sort` is set only on the sorted column. The direction mark is `aria-hidden`. | The header button, `aria-sort` on the sorted column only, and an `aria-hidden` icon. | Unicode arrows: the supplied `chevron-down.svg` is used instead, turned for ascending. |
| IBM Carbon, [data table usage](https://carbondesignsystem.com/components/data-table/usage/) | Several row heights, with 40px the default. Sorting has unsorted, ascending and descending states. A batch action bar appears when rows are selected. Skeletons are preferred to spinners. | Three sort states, the third returning to the source order. The bulk bar only with a selection. A static skeleton. | More than two row heights: no stated need. |
| GOV.UK Design System, [table](https://design-system.service.gov.uk/components/table/) | Numbers being compared are right-aligned, with numeric header and cell classes. | End-aligned numeric headers and cells, which mirror in Arabic. | Smaller text on small screens: priority columns and horizontal scroll are used instead. |
| GitHub Primer, [DataTable](https://primer.style/product/components/data-table/) | Condensed and normal densities. Numeric columns are end-aligned. The identifying column is marked as the row header. | A declared row header (`rowHeader`), which is also the sticky column. | Always having a sorted column: the paged pilots keep the server order. |
| Cloudscape Design System (the visual-system reference above), table component | Tables sit in a container with a distinct header row and scroll sideways for wide content. | The container shape, header fill and horizontal scroll that the visual system already gives `.table-wrap`. | Vendor code, icons and preference panels. |

### Components

- `shared/table/DataTable.tsx`, with pure logic in `data-table-model.ts` and styles in `data-table.css`.
  - It renders `.table-wrap` around a `.data-table`. The 8px container, hairline border, horizontal scroll, thin scrollbar and edge fade from PR #901 (`table.css`, `visual.css`) therefore apply unchanged. `data-table.css` holds only what is specific to the component: priority columns, compact density, the selected-row and sticky-column surfaces, the sort button, the bulk bar, the density switch, the scroll hint and the count line. It does not redeclare the header, cell, border or radius rules.
  - Typed columns declare a key, header, row-list label, kind (`text`, `num`, `amount`, `id`, `date`), optional width class, priority (`show`: `always`, `wide` or `narrow`), row-header or sticky flag and an optional compare function.
  - Kinds map to the shared cell classes. `num` and `amount` are end-aligned with tabular figures and do not wrap. `date` is tabular and does not wrap. `id` is mono. Amount cells are wrapped in a left-to-right isolate (`.dt-ltr`), so money reads left to right in Arabic and stays end-aligned. Amounts stay the exact strings the service returned, with the ISO currency beside each value. `compareDecimal` compares decimal strings without floating point.
  - Sorting is offered only when the caller sets `complete` and the column has a compare function. The cycle is ascending, descending, then the source order. The sort is stable.
  - Priority columns: below an 880px container, `wide` cells are hidden, and from 880px `narrow` cells are hidden. The rules only hide cells and never set a display value, so module layouts that turn cells into blocks keep working.
  - When the table is wider than its region, the region becomes a focusable named `region` with the visible hint "Scroll sideways to see every column.", and the row header (and the select column) stick at inline-start with a divider.
  - Selected rows (`isSelected`) take `--int-fill`, the visual-system selection tint, and keep it while hovered. Sticky cells repeat the base, hover and selection surfaces.
  - Compact density: the switch is a pair of pressed-state buttons, "Standard" and "Compact". The pressed one has the interactive tint. The compact rule (`--density-row-h`, 4px block padding, `--density-font-size`) is inside `@media (pointer: fine) and (not (any-pointer: coarse))`, and the switch is hidden under any coarse pointer. The rule has `:where()` specificity, so module rules that restyle cells for narrow screens still win. The choice is stored per table under `hb.table-density.<table id>` in `localStorage`.
  - Skeleton: with `loading` and no rows, the body is a static `aria-hidden` set of bars shaped by kind, with `aria-busy` on the table. The bars (`.skeleton-bar`) share the existing StateView skeleton rule in `state-view.css`, which now uses `--status-neutral-bg` and the small radius. There is no animation or transition.
- Labels (Korean and Arabic drafts need terminology review): "Row spacing", "Standard", "Compact", "Scroll sideways to see every column.", "{n} selected", "Actions for selected rows", "{n} shown; more may exist", "{n} shown; end of list", "No items shown."
- Contrast: no table stylesheet reads `--text-label`. `contrast.test.ts` asserts this and that every text colour drawn by `table.css`, `data-table.css` and `list-pattern.css` reaches 4.5:1 on `--surface-active`, `--surface-muted` and `--int-fill`.

### Visual changes

- M01 users list (`identity/pages/users/Live.tsx`, `bulk.css`), all tabs:
  - The table renders through DataTable. Priority columns replace the `m01-l` and `m01-m` container rules. The merged "Role and period" column is `narrow`, and the columns it replaces are `wide`.
  - The density switch appears above the table.
  - Selected rows use the blue selection tint, which no longer turns grey on hover.
  - A skeleton follows the loading sentence while the first page loads.
  - Notes under a value in the status and role cells ("Installation administrator") now start on their own line. Before, they ran into the value ("AdministratorInstallation administrator").
  - The select column is 48px. The checkbox hit area fills it, and "You" is centred in it.
- S04 received cost and usage rows (`sources/pages/source-data/Screen.tsx`, `style.css`), full row table:
  - The module's own header and cell overrides (16px padding, 1,100px minimum width, position-based end alignment) are removed. The table uses the shared header, 40px rows and 8/12 padding.
  - Quantity, Billed and Effective are end-aligned by kind. Amounts are isolated left to right.
  - All six columns are declared `always`. The narrow view of this data is the existing mobile row cards. The table keeps every column and scrolls sideways with a sticky row number, a scroll hint and the edge fade.
  - The density switch and a loading skeleton are added.
- `table.css`: the sticky header reads `--z-raised` and `.cell-id` reads `--font-mono`. These resolve to the previous values.

### Affected screens

These are marked for renewed owner review under `screen-review.md`: M01 users list (Users, Invitations and Membership tabs) and S04 local inspection (full row table and loading state). Neither is FIX'd. Other tables are not migrated in this step.

### Verification (step 4)

These were run in `apps/console` on `feat/HYB-488-datatable-v2`, on macOS with Node 25:

- `npx tsc --noEmit`: PASS.
- `npm test`: PASS, 0 failures. It includes `shared/table/data-table.test.tsx`, which covers the sort cycle, stability, exact decimals, sort only for complete data, numeric classes and the money isolate, density persistence and fallback, the fine-pointer media guard, the static skeleton, the absence of `--surface-active` in the component styles, the shared wrapper classes, count wording, the bulk bar and the users priority columns.
- `npm run build`: PASS.
- Rendered check: Vite with headless Chromium (Playwright 1.59), EN, KO and AR at 1440 and 390px.
  - S04 used Playwright route stubs for the local source service (60 synthetic rows).
  - M01 used a local `hb-api` with `--seed sample`, signed in with a synthetic sample account.
  - S04 at 1440px: the table fit its region (1,084px) with no sideways scroll. The 8px radius and container border came from `.table-wrap`. Amount cells were `text-align: end`, tabular and `direction: ltr`. Compact made the two-line rows 57 to 49px (Arabic 63 to 51px).
  - S04 at 390px: the table (907px, Arabic 972px) scrolled inside its region with the hint, a sticky row column and the edge fade, mirrored in Arabic. The page did not scroll sideways.
  - S04 loading: the skeleton showed six cells per row with no animation.
  - Emulated touch pointer with a stored compact choice: the rows kept standard height and the switch was hidden.
  - M01 at 1440px: only the wide columns showed above 880px. The selected row was `rgb(232, 241, 251)` both hovered and not hovered. Muted notes on it were `#4b5560` (6.65:1).
  - M01 at 390px: the card layout showed only the narrow "Role and period" column.
  - No page errors were seen.
- Not verified: real coarse-pointer devices, screen readers, keyboard sorting in a browser (no pilot exposes sort), other screens, ui-designer review of this rebuild, and owner screen acceptance.

### Residuals

- Other tables still use `.table-wrap` markup directly. They move to DataTable module by module in step 7.
- S04 module rules keep mono sizes on values, so compact density only removes padding there.
- No pilot exposes sorting. Sorting is covered by unit and render tests only.
- ui-designer review of this rebuild and technical-writing review of the Korean and Arabic labels are pending.
- ui-designer findings 6 and 9 on 290357d7 were deferred by root and are not addressed in this step.
- The users skeleton assumes the select column on the Users and Membership tabs, because bulk-revoke permission is known only after the first page loads. A user without that permission sees the column disappear once. The select and User columns keep their width on load (48 and 284px at 1440px). The content-sized middle columns still shift by up to 29px.

### Design review corrections (step 4)

The ui-designer review of 290357d7 passed with non-blocking findings. Findings 1 to 5, 7 and 10 were handled in one pass:

1. The pressed density button keeps the interactive tint on hover. Its selector carries `[data-variant]` and covers the Button hover state. Measured hovered: `rgb(232, 241, 251)` background with `rgb(11, 92, 173)` text, for both Standard and Compact.
2. Users list: notes in non-user cells are block lines with no generated separator, in `bulk.css`. This removes the " · " before a second role note and the blank line that a line break would add after a block period line. It applies at every width. Rendered: "Administrator / No end date / Installation administrator" on three lines, both in the narrowed desktop table and on 390px cards.
3. The users loading table renders the select column and the same column classes as the loaded table.
4. Source data below 640px: the loading state shows three card-shaped skeletons inside `.source-mobile`, and the table skeleton is hidden. Measured in EN, KO and AR at 390px: cards `display: grid`, table `display: none`.
5. Arabic source data at 1440px: the Quantity header and value are both `text-align: end`, and their text runs share the end edge (left edge 457px for both). No change was needed.
7. Source data hierarchy: the service-name line (`small.source-secondary`) is IBM Plex Sans in `--text-muted`, under the mono account ID. Column headers take only the numeric classes from their kind (`headerKind`), so the Row header no longer takes `cell-id` mono.
10. The header select-all checkbox is vertically centred, with both centres measured at 859px. In the card layout below 768px, the users `.table-wrap` drops its border, radius and fill and keeps a top divider, as `.row-list` does.

## Step 5: Dialog, Toast and StateView

### External reference evidence (2026-12-10)

- WAI-ARIA APG, Dialog (Modal) pattern, <https://www.w3.org/WAI/ARIA/apg/patterns/dialog-modal/>.
  - Observed: Tab and Shift+Tab wrap inside the dialog, and Escape closes it. Initial focus goes to the first focusable element, or to a static element at the start (`tabindex="-1"`) for long or structured content. Focus returns to the opener, or to another logical element when the opener is gone. The dialog uses `aria-modal="true"` and a visible title through `aria-labelledby`.
  - Adopted: all of these.
- Fluent 2, Dialog usage, <https://fluent2.microsoft.design/components/web/react/core/dialog/usage>.
  - Observed: the anatomy is a mandatory title, an optional body and a footer with up to three actions. A modal dialog dims the page and traps focus, and focus returns to the trigger on close. An alert-type dialog cannot be closed with Escape.
  - Adopted: the header, body and footer anatomy and the dimmed page. An Escape hold is allowed only for a busy state, and it states its reason.
  - Rejected: closing on an outside click, which no existing dialog does.
- Fluent 2, Toast usage, <https://fluent2.microsoft.design/components/web/react/core/toast/usage>.
  - Observed: toasts are for non-critical information. A toast without an action times out after 7 s, and hovering pauses the timer. Toasts stay in one consistent corner. A toaster shows at most four. All intents except info use assertive live regions.
  - Adopted: one corner (bottom inline-end), a pausable timeout for success and info only (8 s), and a bounded stack (five).
  - Rejected: assertive announcements. The brief requires one polite region, and errors that need action stay on screen until dismissed.
- Cloudscape Modal and Flashbar, <https://cloudscape.design/components/modal/> and <https://cloudscape.design/components/flashbar/>.
  - Observed from the fetched text: a modal blocks the page but keeps it visible, and the flashbar types are error, success, in-progress and info. The rest of both pages is rendered by script, and the fetch returned only the introductions, so anatomy, colour and dismissal details were not observed in this step.
  - Adopted: the flashbar fill colours already in `visual.css` (`--flash-*`), which were taken from the 2026-12-08 visual-system review. No Cloudscape code, icon or asset is used.

### Components

- `shared/dialog/Dialog.tsx` with `dialog-focus.ts` (pure focus helpers), `copy.ts` and `dialog.css`.
  - Rendering: a native `<dialog>` opened with `showModal()` on mount, with `aria-modal="true"`, `aria-labelledby` set to the title and an optional `aria-describedby`.
  - Layout: a header with the title and an optional header action, a scrolling body, and an optional footer action row. An optional `onSubmit` wraps the three parts in one form.
  - Sizes: small, medium, large and side.
  - Focus: the opener is captured at first render. If focus was lost with the dialog, it returns to the opener on unmount, provided the opener is still connected. Tab and Shift+Tab wrap at both ends. The title is a focus target (`tabindex="-1"`) only when the caller passes `titleRef`.
  - Escape is handled on keydown. It calls `onClose`, unless `closeBlocked` is set; the dialog then stays open and shows the reason as a status line.
  - Scroll lock: `:root:has(dialog.modal-dialog[open]) { overflow: hidden }`.
  - Layer: the top layer, so the dialog needs no z-index (see the z-index scale above).
- `shared/toast/Toast.tsx` with `toast-model.ts`, `copy.ts` and `toast.css`.
  - `ToastProvider` is mounted once in `app/App.tsx` and renders a single polite `role="status"` region at `--z-toast`. `useToast()` returns `show`, `dismiss` and `clear`.
  - Tones are success, info, warning and error. Each states its tone as a word and has a dismiss button.
  - Errors and warnings never dismiss themselves.
  - No screen showed a visible transient success message before this step: the only timed message is the screen-reader-only `useLive` region in onboarding setup. The Toast therefore ships with tests and the mounted region only, and no screen calls it yet.
- StateView (`shared/state-view/`).
  - Already in place and unchanged: the thirteen state kinds, including verified zero, none, not received and outcome unknown kept apart, with titles, guidance and missing-fact wording.
  - Gap closed: a one-sentence pattern (`stateSentence`) for loading, empty (`none`), error (`failure`), not received and verified zero. It names the given scope or object verbatim and says whether the value is unknown, not zero or empty.
  - `state-view.css` now reads semantic tokens instead of archive and duplicate names, with identical computed values. The baseline drops by 7 archive and 9 duplicate items.

### Migrated dialogs

All of these keep their commands, permissions, refusal handling and billing semantics. Only the frame, the focus handling and the Escape-hold notice changed.

| Dialog | File | Size | Notes |
| --- | --- | --- | --- |
| Background jobs | `app/App.tsx` | small | now mounted on open instead of always present; actions use the shared Button |
| Candidate detail | `planning/CandidateDetail.tsx` | side | header action uses the shared Button |
| Closing detail | `modules/operations/pages/core-index-close/Detail.tsx` | side | the period, state and stage line moves from the header to the first body line |
| Upload reception review | `modules/sources/pages/live-imports/UploadReview.tsx` | medium | footer uses the shared Button |
| Input confirmation | `modules/sources/pages/input-review/Screen.tsx` | large | now mounted on intent; Escape held while sending |
| End sessions | `modules/identity/pages/my-security/SessionSelection.tsx` | medium | Close moves to the footer |
| Bulk revocation confirmation | `modules/identity/pages/users/BulkPrepare.tsx` | large | form wraps the dialog; Escape held while sending |
| Trust policy confirmation | `modules/identity/pages/authentication/TrustConfirm.tsx` | large | form wraps the dialog; Escape held while sending |
| Re-authentication | `service/Reauthenticate.tsx` | medium | actions stay inside the password form in the body; Escape held while confirming |

In the command dialogs (input confirmation, end sessions, bulk revocation, trust policy, re-authentication), the buttons keep their existing native `disabled` busy states and screen classes, and footers list the secondary action before the primary one. Moving them to the shared Button belongs to the step 7 button sweep.

Not migrated: `shared/ReviewPanel.tsx`. It is the developer-mode owner screen-review instrument (`screen-review.md`), not a product screen. It opens imperatively, pins the reviewed scope on open, and is styled by `review-panel.css`. It keeps the native dialog, which already has the shared backdrop and frame from `visual.css`.

### Visual changes

- All migrated dialogs:
  - The frame has a 12 px radius, a container border and the third elevation, as before from `visual.css`.
  - New: a divided header, a scrolling body and a divided footer.
  - The title is 18/24 700 in every dialog. Before, it was 16 to 24 px depending on the screen.
  - Below 768 px, the trust, bulk-revocation and session dialogs are no longer full-screen; they fill the width less 8 px on each side, and footer buttons stretch.
- Side sheets (candidate detail, closing detail): the header is pinned and only the body scrolls.
- Background jobs: 480 px instead of 520 px, with the Close button in a footer row.
- StateView: the loading, empty, error, not-received and verified-zero states show one more sentence under the title.
- Backdrop: unchanged at `--surface-backdrop` (navy at 40% opacity, from `visual.css`). The step plan's "opaque backdrop" predates the 2026-12-08 visual-system decision, which redefined this token as translucent. Root decision (2026-12-10, ui-designer concurring): the backdrop stays translucent under the 2026-12-08 visual system.

### Affected screens marked for renewed owner review

- Planning candidate screens with Inspect (for example S06 reconciliation).
- U02 closing management.
- Live imports reception review.
- Source input review (S06 input).
- M05 my security, end sessions.
- M01 users, bulk revocation confirmation.
- M02 authentication policy, confirmation.
- Re-authentication.
- The background jobs dialog in the shell.
- The candidate workbench state view.

### Verification (step 5)

All commands ran in `apps/console` on the MacBook Pro.

- `npx tsc --noEmit`: passed.
- `npm test`: 2,163 tests, 2,158 passed, 0 failed and 5 skipped. The test script adds `shared/dialog/dialog-render.test.tsx` and `shared/toast/toast-render.test.tsx`. `contrast.test.ts` adds dialog and toast pairs, `style-tokens.test.ts` passed on the shrunk baseline, and the StateView tests cover the sentences.
- `npm run build`: passed.
- Rendered check: a scratch Playwright script against `vite` dev ran on candidate detail, closing detail, background jobs and an injected toast, in EN, KO and AR at 1440 and 390 px. 193 checks passed and 0 failed, with no page error.
  - Dialog checks: modal state, aria-modal, title label, container border, white surface, scroll lock and release, Tab and Shift+Tab containment, Escape close, focus return to the opener, and no horizontal overflow.
  - Toast checks: one polite status region at z-index 100, and status words.
  - This is not owner screen acceptance.
- Not rendered: the six dialogs that need the signed-in API service (upload reception, input confirmation, end sessions, bulk revocation, trust confirmation and re-authentication). They are checked by type checks and the existing render tests only.

### Residuals

- Toast has no adopter yet. When one is added, a toast is shown only after any open dialog closes. A modal dialog makes the page inert and sits above the `--z-toast` layer, so a toast raised under it would be neither visible nor operable.
- The command-dialog buttons move to the shared Button in step 7.
- `ReviewPanel` is not migrated.
- The dead `#toast` rules in `shared/styles.css` and `shared/visual.css` remain. They are outside this step's permitted files.
- The Korean and Arabic sentence and toast wording needs native-language review.
- Coarse-pointer and screen-reader checks are pending.

### Design review corrections (2026-12-10)

The ui-designer review of `b28a63d1` found one blocking item and nine further findings. All were corrected in one pass.

1. Blocking, background jobs. Opening the dialog now closes the My work disclosure and the navigation drawer first, so nothing renders above the backdrop. Focus returns to the disclosure `summary`, to the Navigation toggle when the drawer was open, or to the account menu button. It is returned by the Dialog's `returnFocusTo`; the manual focus call was removed.
2. A native `close` event that the dialog did not request reopens the dialog and shows the hold reason while a busy state holds it. Otherwise it calls `onClose`. Examples are an Android back gesture and a repeated close request that skips `cancel`. Intended closes go through `closeDialog`, which marks them; the trust, bulk-revocation and re-authentication dialogs now call it instead of `dialog.close()`.
3. The hold `role="status"` element is always mounted and stays empty until a hold.
4. A toast is shown only after a dialog closes (see Residuals).
5. The warning toast has a 1 px `--border-container` border.
6. Closing detail terms are muted 14 px, with a 12 px gap between pairs (a 4 px term-to-value gap below 768 px).
7. Footers list secondary then primary at inline-end, all inside the footer.
   - The trust and bulk-revocation dialogs are reordered.
   - End sessions moves its primary action into the footer.
   - Input confirmation draws Confirm as primary; Reject stays secondary.
   - Re-authentication keeps its actions in the password form, so Enter still submits.
   - Below 768 px the footer buttons stretch.
8. `:root` reserves a stable scrollbar gutter, so locking page scroll does not shift the layout.
9. The toast region is a plain `div` with no empty named landmark. Its polite status list stays mounted.
10. StateView copy:
    - Loading: "Loading. Values appear when loading finishes."
    - Verified zero: "The value is zero, and this zero has been checked."
    - Korean empty: "아직 기록된 {x}이(가) 없습니다." The Korean particle is chosen from the last syllable, or written as the paired form for non-Hangul text.
    - The Arabic sentences were updated to match.
    - Terminology review is still needed.

Verification of the corrections, after rebasing onto `origin/main` with step 4:

- `npx tsc --noEmit`: passed.
- `npm test`: 2,178 tests, 2,173 passed, 0 failed and 5 skipped.
- `npm run build`: passed.
- Scratch Playwright script: 23 checks passed and 0 failed, with no page error.
  - Background jobs in EN 1440, AR 390 and KO 1440, each opened with the menu or drawer open first: no element outside the dialog was hit above the backdrop, the menu and drawer were closed, focus went into the dialog, and focus returned to the summary or the Navigation toggle.
  - Closing detail in KO 390: 14 px terms and a stable gutter.
  - End sessions in EN 1440 and AR 390, against a local `hb-api --seed sample` on a scratch port, signed in as the sample member with two sessions: the footer is secondary then primary, the status element is mounted, focus is inside, and Escape closes.
  - The trust and bulk-revocation dialogs were not rendered, because the sample seed's activation file names only the member account.

## Step 6: KPI tile

This revision rebuilds the unmerged step 6 branch (`feat/HYB-488-kpi`, 5287f53d) on the console visual system of 2026-12-08. That branch drew tiles with hairline dividers in the archive look; this one draws them as console containers and keeps the amount behaviour that the visual-system corrections fixed.

### External reference evidence (step 6)

The first four rows were fetched for 5287f53d on 2026-12-08 and were not re-fetched for this revision. The Cloudscape and Fluent references of the visual system above also apply. None was tested with our users, and no third-party asset or dependency is taken.

| Source | Fact | Adopted | Rejected, and why |
| --- | --- | --- | --- |
| IBM Carbon, [dashboards](https://carbondesignsystem.com/data-visualization/dashboards/) | Presentation dashboards show the current status of KPIs; the most important data has the highest contrast and the largest area, at the top. | The value as the largest, highest-contrast text in a tile; tiles above the analysis; one shared tile layout. | Colour per data set: tiles carry no series colour. |
| AWS Cloudscape, [dashboard items](https://cloudscape.design/patterns/general/service-dashboard/dashboard-items/) | A small item suits content scanned quickly; the header carries the title and may link to the full view; items become one column at small breakpoints. | One fact per tile in a white container, an optional link to the detail view, one column in a narrow container. | Fixed 3, 6, 9 or 12 of 12 spans: tile columns follow the container width instead. |
| GOV.UK Design System, [summary list](https://design-system.service.gov.uk/components/summary-list/) | Each row has a key and a value; missing information is shown in the value place, not hidden. | Label then value; the unknown or missing state worded in the value place. | The `dl` element: a tile is a named group, so the value is announced once with its label. |
| GitHub Primer, [data visualization](https://primer.style/product/ui-patterns/data-visualization/) | Text needs 4.5:1 against its background; sparklines are not supported for new work. | Existing 4.5:1 text pairs; no sparkline, since no screen supplies a series for a tile. | None. |

### Component

- `shared/kpi/KpiTile.tsx` renders one tile as `role="group"` named by its label. The label is 14/20 600 muted. The value uses the kpi-value role (`--font-size-kpi-value`, 28/36 in the visual system, weight 700, tabular figures) and is rendered exactly as supplied; the tile never formats, rounds or parses it. An optional unit, note, delta and StatusBadge follow.
- States: `ready`, `loading` (static skeleton, visually hidden "Loading", `aria-busy`), `empty` (the caller's sentence), `unavailable` ("Not available" or the caller's sentence, never 0) and `error` ("Error:" lead). Non-ready states use 16/24 600 text. A delta is shown only when supplied and ready, with the direction in words. No screen supplies a delta yet.
- A tile is a console container: `--border-container` hairline, `--radius-md`, `--surface-base`, `--elev-1`, 16/20 padding, `--container-gap` between tiles. No accent strip or coloured border.
- A linked tile makes its label the link and covers the tile with the hit area; focus draws the 2px ring outside the tile.
- `KpiGroup` is a size container. `shared/kpi/columns.ts` balances the tile count per column step so that no row holds a single orphan tile (six tiles in five possible columns become three plus three). Standard groups step one column per 160px of container width, from one column below 320px to six from 960px. Wide groups (`width="wide"`, used for money) step per 320px, from one column below 640px to six from 1,920px.
- Amounts are never clipped, split or rounded. Tiles are flex items with their automatic minimum size, so a tile never becomes narrower than its value. The value does not wrap while the group is at least 480px wide; below that it may wrap only at the space between currency and amount, and the amount itself (`.focus-exact`) stays on one line. If an amount is wider than its column share, that tile widens and the next tile moves to a new row; this can leave a single tile on the last row, because an unclipped amount takes precedence over the orphan rule. Below a 768px viewport, tiles may shrink to the group width and an amount wider than the tile scrolls inside the tile instead, with a visible cue (see the corrections below).
- KO and AR state and delta words are drafts that need technical-writing review: 불러오는 중, 확인 불가, 확인하지 못함, 오류:, 증가, 감소, 변동 없음; جارٍ التحميل, غير متاح, تعذّرت القراءة, خطأ:, زيادة, انخفاض, دون تغيير.

### Migration and removal

- Operations overview (U01, `#/home`, settlement view): one wide tile per currency, using the existing `Sum` amount component as on main, beside the selected-scope facts container as on main. A null sum is the unavailable state with "No values present", not 0. Money tiles keep 24/32 through a local `.focus-amounts .kpi-value` rule, the size the owner reviewed in the visual-system corrections. The `.focus-amounts`, `data-focus-rows`, `data-u01-sum` and `data-u01-missing` hooks are kept.
- Closing management (U02, `#/closing`): five state counts and the overdue count; `data-state-count` is kept on the value.
- VM history (B02, `#/meters`): the four work-summary cells keep their counts, "None" at zero, "Not available" with its reason, and the link to their tab.
- Removed: `.kpi-strip`, `.kpi-label` and `.kpi-value` in `boxes.css`; the KPI and stats overrides in `shared/visual.css`; the unused `.stats` and `.stat` rules in `styles.css` and `.stat .setup-stat-value` in `onboarding.css`; the per-screen strip rules in `focus.css`, `closing.css` and `vm.css`; and the unused `AmountSummary.tsx` with its `.unified-summary`, `.overview-amounts`, `.unified-money`, `.overview-cost-heading` and `.overview-unknown` rules in `overview.css` and `commercial.css`, a money-tile layout that no screen rendered.
- The `shared/styles.css` legacy baseline drops from 71 to 70. No colour pair is added.

### Visual changes and affected screens

- U01: the tile label is 14/20 instead of the 16px heading, and the rows note is 14/20. The label is no longer an `h2`; each tile is a named group. The money tile stretches to the height of the scope facts beside it. "No values present" and "No matching rows" are 16/24 messages. With several currencies, columns follow the wide steps and avoid orphans unless an amount needs the room.
- U02: unchanged at 1440px (six in one row) and 390px (two columns). Between, the columns follow the container (three plus three from 480px, six from 960px) instead of viewport breakpoints.
- B02: the label is the link, in link colour, instead of an unstyled link around the whole tile. "Not available" is a 16/24 message. Columns are one below 320px, two from 320px and four from 640px of container width, where they were one below 640px, two below 1024px and four above.
- Marked for renewed owner review in EN, KO and AR at 390 and 1440px: U01, U02 and B02.

### Verification (step 6)

Run in `apps/console` on `feat/HYB-488-kpi-v2`, macOS, Node 25:

- `npx tsc --noEmit`: PASS.
- `npm test`: PASS, 2,154 tests, 2,149 pass, 0 fail, 5 skipped. `src/shared/kpi/kpi-render.test.tsx` checks the exact value and unit, 0 versus Not available, the error lead, the delta wording, the static skeleton, one group per tile with the value announced once, orphan-free column counts, the kpi-value role with weight 700, tabular figures, no wrap above 480px, no `overflow`, `overflow-wrap` or `minmax(0` in the KPI rules, the container border, radius and elevation, and the standard and wide column steps.
- `npm run build`: PASS.
- Rendered: headless Chromium against Vite with a local sample `hb-api` and the `hb-demo-load` FOCUS fixture; U01 and U02 in EN, KO and AR at 1440 and 390px, compared with an `origin/main` build of the same data. The values had the same type as on main (U01 24/32 700, U02 28/36 700, tabular), the same rows (U01 one tile; U02 six, and two by three at 390px), no clipped value, the amount on one line and no horizontal page overflow.
- Stress check: the U01 tile was cloned into three currencies with a 36-digit amount at 1440, 1024, 768 and 390px in EN and AR. On this branch the amount stayed on one line inside its tile at 768px and wider (two plus one at 1440px, one column below). On `origin/main` the same amount overflowed its tile at 1440, 1024 and 768px. At 390px both builds overflowed the page horizontally in b9a4ba1c; the review correction below removes that.
- `tools/closing-qa.mjs`: the state-count assertions passed; the script then stops at a border-colour assertion (line 193) that fails identically on `origin/main`.
- Not verified: the linked-tile hover border and B02 in a browser (the sample workspace has no VM history source, so the summary does not render; it is covered by `render.test.tsx`), `tools/overview-qa.mjs`, screen readers, coarse pointers, the ui-designer review of this revision and owner screen acceptance.

### Design review corrections (step 6)

The ui-designer review of b9a4ba1c failed one blocking item (a long amount ran off the page at 390px) and raised three further findings; money logic was confirmed unchanged. All four were corrected in one pass after rebasing onto the step 4 merge (ce523ca4).

- Blocking, narrow amounts: below a 480px group a tile may shrink to the group width (`min-inline-size: 0`) and its figure is limited to the tile and scrolls horizontally (`overflow-x: auto`). The amount is still never clipped, split or rounded. From 480px the tile keeps its automatic minimum width, so wide screens keep the visual-system rule that the home money value does not scroll inside its card. In the same narrow range the overview money value steps down to 20/28. While a figure actually overflows, `KpiTile` makes it a focusable `region` named by the tile label (`tabindex="0"`, `aria-labelledby`), with the focus ring; it is not focusable otherwise. In Arabic an overflowing figure runs left to right, so the scroll starts at the first digit.
- Lone last tile: a last tile in an odd position, other than the only tile, does not grow, so a tile moved to its own row by a wide amount keeps its column share instead of spanning the row.
- Closing values: in closing management the figure sits at the bottom of each tile (`margin-block-start: auto`), so values align when a label wraps.
- Linked tiles: hovering a tile with a link shows the neutral control border (`--border-input`; the suggested `--border-strong` token does not exist). The B02 link copy and selection are unchanged and remain a residual for that screen's review.

Correction check, headless Chromium against Vite with a fresh local sample `hb-api` and `hb-demo-load`:

- `npx tsc --noEmit` PASS; `npm test` PASS, 2,168 tests, 2,163 pass, 0 fail, 5 skipped; `npm run build` PASS.
- U01 and U02 in EN, KO and AR at 1440 and 390px: no horizontal page overflow and no clipped value. U01 money is 24/32 at 1440px and 20/28 at 390px; U02 is six in a row at 1440px and three rows of two at 390px, with values aligned when "Overdue · unfinished" wraps.
- Stress (three currencies, one 36-digit amount) in EN, KO and AR at 1440, 1024, 768, 390 and 320px: no horizontal page overflow at any width. At 390 and 320px the long figure scrolls inside its tile and is a focusable region; the other figures are not focusable. At 1440px the third tile keeps its 368px column share on its own row.

Second correction pass, after the re-review of a1abee83 found the scroll cut at 320px could land at the decimal point and make a partial amount read as a whole one, and that 480 to 640px groups could still overflow:

- Visible overflow cue: while a figure overflows (`.kpi-figure[role="region"]`) it shows a thin scrollbar (`overflow-x: scroll`, `scrollbar-width: thin`, the table scroller colours) and a 32px fade at its trailing edge, using the scroll-driven pattern of the table scroller (`kpi-edge-fade` on `scroll(self inline)`); the fade drops when the figure is scrolled to the end. A muted line under the value says "Scroll to see the full amount" (KO 전체 금액을 보려면 스크롤하세요, AR مرّر لرؤية المبلغ كاملاً, drafts for technical-writing review) and describes the region (`aria-describedby`). Because the fade mask would also clip an outline on the figure, the focus ring is drawn on the tile while the figure has keyboard focus.
- Threshold: shrinking tiles, the scrolling figure and the 20/28 overview money now apply below a 768px viewport instead of below a 480px container. A container query could not be used for this: at 1440px the single money tile shares its row with the scope facts in a 560px group, so a container threshold of 640px also shrank and scrolled desktop amounts. Currency and amount still wrap apart only below a 480px group.
- Check, after rebasing onto the step 5 merge (e7cfa03a): `npx tsc --noEmit` PASS; `npm test` PASS, 2,188 tests, 2,183 pass, 0 fail, 5 skipped; `npm run build` PASS. Stress in EN, KO and AR at 1440, 1024, 768, 640, 560, 390 and 320px: no horizontal page overflow at any width; at 1440, 1024 and 768px the amount is 24/32 on one line in its tile with no scrolling; at 640 and 560px it is 20/28 and fits; at 390 and 320px the long figure scrolls, is a focusable region with the hint line, starts with the 32px fade (`--kpi-fade-end`) and ends with none when scrolled to the end, and focus draws a 2px solid ring on the tile. U01 and U02 at 1440 and 390px are unchanged from the first pass.
- Not verified: the scrollbar itself. Headless Chromium hides scrollbars (measured scrollbar height 0), and with macOS overlay scrollbars it may show only while scrolling; the fade and the hint line are the cues that were verified.

## Step 7: per-module application

Step 7 moved every console module onto the semantic vocabulary and the shared controls in three presentation-only groups, each reviewed independently and merged separately. The style-token debt baseline (`apps/console/src/shared/style-token-baseline.ts`) is now empty.

| Group | Pull request | Debt removed | Buttons on the shared Button |
|---|---|---|---|
| sources, onboarding, operations, planning, service, app, shared stylesheets | #905 | about 266 (`shared/styles.css` 84, `app/entry.css` 46, sources 36, onboarding 38, operations 12, small shared files about 50) | about 183 |
| calculation, history, issuance, pricing | #906 | 188 | 203 |
| identity, organizations, administration | #907 | 196 | about 517 |

### Rules applied

- Token swaps use names that resolve to the same value under `visual.css`; the only intended computed change is every module `h2` moving to the section role (16/24).
- Native `disabled` became `blocked` (or `busy` where it meant in progress) with the same expression. Buttons that had only `aria-disabled` moved to `blocked` only where their handler already returned on the same condition. Untyped buttons inside forms received an explicit `type="submit"`. Reviews paired every button tag before and after per file and found no handler, payload, command, permission or enablement change.
- Charge capture "Read review" (`Capture.tsx`), two `requeryBlock` buttons in sources and operations, the sign-in submits, and two onboarding buttons with unguarded clicks stay native, because the shared Button would change what they do.
- Generic element rules that overrode the shared Button (`.work-domain` controls, identity `security.css`, result-authority) now select `button:where(:not(.button))`.
- The shared Button now announces a passed `aria-busy` without blocking the click (`controls-render.test.tsx`).
- Status tags in sources, organizations and administration render as neutral StatusBadges; the billing group had none.
- `shared/print.css` adds one print block: shell chrome, toolbars and pagers hidden, content full width, table scrollers unclipped with repeated headers, amounts and LTR-marked `bdi` printed left to right, external planning links printed with their URL.

### Visual changes for renewed owner review

- Module section headings are 16/24 everywhere (previously 14, 18, 20 or 24 depending on the screen).
- Secondary button labels are weight 600; busy buttons are no longer greyed out; blocked buttons stay focusable with the shared blocked style; link-style row buttons take the ghost hover.
- Approval inbox, claim history and credits request-table rows are about 2px taller.
- State tags on O02, O03, P01 to P05 and the sources tags are filled neutral badges with a dot.
- Fields moved to Field (vm-history forms, imports upload) show the hint above the control and errors start with "Error:".
- The home and closing title-to-description gap is 4px tighter; M01 "Open jobs" loses its underline.

### Verification (step 7)

- Per group: `npx tsc --noEmit`, `npm test` and `npm run build` passed on the merged revision. After #907 on main (9c78064a): 2,189 tests, 2,184 pass, 0 fail, 5 skipped; build passes.
- Before and after renders in EN, KO and AR at 1440 and 390px: 10 screens for sources-shared, 18 screens or tabs for billing, 14 screens for identity-org-admin. There were no page errors and no horizontal page overflow. The billing renders were pixel-identical on 11 screens, apart from the label weight elsewhere.
- Not verified: dialogs, wizard steps and command flows beyond the default tabs; the work-group primary buttons after the `.work-domain` fix (checked by selector specificity only); screen readers and coarse pointers; owner screen acceptance.

### Residuals

- Field markup is not migrated in most modules (about 125 identity, organization and administration blocks and about 71 billing labels), because it reorders label, hint, error and control and needs per-field review.
- `ButtonVariant` lacks the `link` variant that `controls.css` already styles; about 60 identity/organization and many sources link-style, row, tab and chip buttons stay native until it exists.
- Blocked approval and four-eyes actions still have no stated reason; the copy needs a terminology decision.
- Hash-route evidence links do not print a URL.
- Korean and Arabic copy added in steps 4 to 7 needs technical-writing review.
