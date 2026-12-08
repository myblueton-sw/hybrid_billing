---
type: Design
title: Console design foundations
description: Records the HYB-488 console foundation design. It covers the audit of the current token layers, the owner decisions of 2026-12-08, the primitive, semantic and component token architecture, type roles, spacing, z-index, density, contrast, the shell specification, the component list and the step plan with acceptance criteria. Step 1 adds the semantic token layer, a per-category shrink-only guard and a contrast test, with no intended visual change. Step 2 adds the shared Button, Field and StatusBadge primitives and moves the shared pager to them; the console-wide button sweep and the tag and field replacement are step 7.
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
  - resource: ../../../apps/console/src/shared/contrast.test.ts
  - resource: ../../../apps/console/src/shared/controls/controls.css
  - resource: ../../../apps/console/src/shared/controls/controls-render.test.tsx
  - resource: ../../../apps/console/src/shared/list/ListParts.tsx
  - resource: ../../../apps/console/src/main.tsx
  - resource: ../../../apps/console/THIRD_PARTY_NOTICES.md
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
- Sidebar: persistent from 1024px, 240px wide. Below 1024px it is a drawer opened by the menu button.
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
- Label on the active surface is 4.35:1. Labels do not sit on selected rows today. Step 4 keeps label-coloured text off `--surface-active` or switches it to `--text-muted`.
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

- Header: one row, 56px high, on `--surface-base` with a bottom `--border-divider`.
  - Inline-start: the menu button (below 1024px), the brand lockup and the environment label, truncated at 32ch.
  - Inline-end: the language control and the account menu button.
  - The account menu holds workspace, user, environment and sign-out, with 44px items.
- Sidebar: from 1024px it is persistent at 240px with an inline-end `--border-divider`.
  - The selected item uses `--surface-active`, weight 600 and `aria-current="page"`.
  - Below 1024px it is a drawer opened by the menu button, on `--surface-overlay` with a container border and an opaque backdrop.
- Content uses the full remaining width with 32/24/16px gutters and no centred maximum width.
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
   - The sidebar is persistent at 240px from 1024px and a drawer below, and the drawer's keyboard focus is trapped and restored.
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

  This was not done for step 1, which changes no layout.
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
