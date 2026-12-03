---
type: ImplementationPlan
title: Console visual consistency
description: Plans HYB-469 in four PRs and one behaviour PR (3a). It covers shared tokens, one page header with one review cluster, shared table, box and state-view rules, the signed-out state and per-screen layout fixes. It records the token mapping and counts measured at f540dced, the external references, the expected visual changes, the effect on screen review status and the verification plan, revised after the ui-designer plan review.
status: draft
ticket: HYB-469
updated: 2026-12-03
tags: [HYB-469, design-system, console]
sources:
  - resource: ../../../packages/design-system/styles/tokens.css
  - resource: ../../../packages/design-system/styles/console.css
  - resource: ../../../apps/console/src/shared/styles.css
  - resource: ../../../apps/console/src/app/service-shell.css
  - resource: ../../../apps/console/src/app/remaining-shell.css
  - resource: ../../design-system.md
  - resource: ../../ui/acceptance/B03.md
  - resource: step1-deltas.md
---

# Console visual consistency

## 1. Facts

Read on 2026-12-03 in `/private/tmp/hyb469` (branch `feat/HYB-469-visual-tokens`, main `f540dced`).

- **Ticket.** HYB-469 has four steps, each with its own PR and ui-designer review, and owner screen verification at the end. Amounts keep their exact displayed precision. Repository rules take precedence over the external dense-dashboard lens: no accent edge strips, zero radius and 16 px body text.
- **Audit (ticket evidence).** A read-only ui-designer audit reviewed 88 captures: 22 routes in EN, KO and AR at 1440 px, plus KO at 390 px. Cross-screen consistency **FAILED**. The captures are local to the root session and are not in the repository.
- **Foundation lock.**
  - `packages/design-system/styles/tokens.css` is hash-locked (`packages/design-system/provenance.json:41-43`). `apps/console/vite.config.ts:23-25` and `tools/design/check-design.mjs:10-13` fail the build if it changes. **No HYB-469 change touches it.**
  - `packages/design-system/styles/console.css` is loaded after it, by the console (`apps/console/src/main.tsx:13-14`) and also by the design-module prototype (`docs/design-modules/00-scalable-console/r1/style.css:1-2`). The prototype uses `--type-body-size` and `--type-h1-size`.
- **App-level token layer.** `apps/console/src/shared/styles.css` loads only in the console.
  - `:1-28` defines `--c-*`, `--ui-*`, `--navy`, `--line` and `--muted`.
  - `:35-40` makes the RTL body 15 px.
  - `:64-79` sets the default button: a 36 px minimum (44 px on coarse pointers, `:29-33`) and weight 500.
  - `:602-616` sets the primary fill.
- **Fonts.** `apps/console/src/main.tsx:6-12` loads only weights 400 and 600.
- **Page header and review controls in two places.**
  - Business screens use `PageHeader` (`apps/console/src/app/App.tsx:774-783`). `ReviewPanel` sits below the related-work disclosure (`App.tsx:830`).
  - The remaining-screen shell puts `ReviewPanel` in its footer (`apps/console/src/app/RemainingEntryShell.tsx:105`, `remaining-shell.css:24-26`).
  - Shell overrides restyle the header and review chrome: `service-shell.css:79-110`, `remaining-shell.css:128-142`, `planning/planning.css:120` and `:173`. `operations/pages/overview/commercial.css:2-3` redefines `--ui-size` and `--ui-small`.
  - The service session row (workspace, user, sign out) is a separate strip above the app (`apps/console/src/service/Service.tsx:373-378`), which adds chrome height.
- **Tabs.** Three tab class families: `.planning-tabs` (four variants), `.entry-tabs` and `.sd-tabs`.
- **State views.** `shared/state-view/StateView.tsx` has one consumer (`planning/CandidateWorkbench.tsx`). Other screens build their own panels, for example `operations/pages/overview/Screen.tsx:339-364`.
- **Screen revision.** One source revision covers all of `apps/console/src` plus the foundation (`apps/console/vite.config.ts:26-45`). Any HYB-469 PR changes the review revision of every screen.
- **Owner FIX.**
  - `docs/ui/acceptance/index.md` lists one owner confirmation: B03, FIX at `43a675fd` for the Korean policy-editor scope. Its newer candidate is already **Change pending** (`docs/ui/acceptance/B03.md:34-52`).
  - Owner acceptance is pending for every other screen (`docs/ui/screen-binding-register.md:87`).
- **Height checks.** 28 QA scripts under `apps/console/tools/` assert that controls are at least 44 px high. One also asserts review-control text of at least 16 px.
- **`docs/design-system.md:33` conflicts with step 1.** It currently says common spacing uses the supplied exact tokens with no automatic rounding to a new grid, and that desktop content gaps are 24 px.

## 2. External references (gate)

`.agents/rules/service-screen-style.md:17` requires external references. Step 1 does not merge, and step 2 does not start, until this section covers their topics. Pages were fetched on 2026-12-03. A reference informs a choice; it does not override owner rules or the existing IA.

| Source | Observed pattern | Adopted | Rejected and why |
| --- | --- | --- | --- |
| IBM Carbon, spacing (`carbondesignsystem.com/elements/spacing/overview/`) | Scale 2, 4, 8, 12, 16, 24, 32, 40, 48, 64, 80, 96, 160 px. The same tokens serve inside components and between them for layout. | The 4 to 48 subset as the only console spacing values; one scale for components and layout. | 2 px: hairlines are border widths, not spacing. 40 px: one fewer step keeps the section rhythm to 24/32. 64 px and above: no current consumer. |
| IBM Carbon, type sets (`carbondesignsystem.com/elements/typography/type-sets/`) | body-01 14/20; heading-compact-01 14/18 600; heading-01 14/20 600; heading-03 20/28; heading-04 28/36; heading-05 32/40; label and code 12/16. | Size and line-height pairs as tokens (14/20, 20/28, 32/40); 600 for headings and labels; a separate mono role. | 14 px body and 12 px labels (the repository body is 16, `docs/design-system.md:31`); 300 and 400 large headings (only 400 and 600 are loaded); 28 and 42 px steps. |
| IBM Carbon, data table style (`carbondesignsystem.com/components/data-table/style/`) | Row sizes 24, 32, 40, 48, 64; at least 16 px between columns; header 14 px 600 on an accent layer; header row size matches body rows. | Header 14/20 600 on a muted surface; header row and body rows share one size; at least 24 px of combined inline padding between columns (12 + 12). | Rows under 44 px (repository target and the existing 28 height checks). |
| IBM Carbon, tabs style (`carbondesignsystem.com/components/tabs/style/`) | Line tabs 32 or 40 px; label padding 16 inline; selected tab has a 2 px bottom border; unselected 14 px 400 secondary colour, selected 14 px 600 primary colour; overflowing tabs scroll. | 16 px inline padding; 2 px underline on the selected tab only; unselected muted, selected body colour and 600; scroll, not wrap, on narrow screens. | Interactive accent colour for the indicator (it must be neutral, `service-screen-style.md:5-6`); 32/40 px height (44 is used); a gradient on the scroll button (no gradients, `docs/design-system.md:22`). |
| IBM Carbon, UI shell header (`carbondesignsystem.com/components/UI-shell-header/usage/`) | Full-width header. Product items at the start; global utilities, account and switcher at the end. Side navigation is a separate optional panel. | Workspace, user, language and sign out move into the header's inline-end cluster (step 2), which removes the separate session strip. | Icon-only utilities: labels stay visible text, per the usability rules. |
| IBM Carbon, colour tokens (`carbondesignsystem.com/elements/color/tokens/`) | A base background with layers stacked as containers (layer-01/02/03, each with accent, hover and active variants). `border-subtle` marks low-emphasis dividers paired with a layer. `border-strong` gives medium-contrast (3:1) field borders. `border-interactive` marks selected and active states. | Three neutral surfaces: base, muted and active (hover and selected). Three border roles: divider for low emphasis; container for a panel, table frame or header; input at 3:1 or more for field and button outlines, checked against the actual parent in 8.7. | Nested layers beyond one level (no box in a box); a blue interactive border for selection (selection is shown by weight, an underline or a control, never a coloured outline, `service-screen-style.md:5-6`); filled fields with only a bottom border (inputs keep a full 1 px outline on the base surface). |
| Atlassian spacing (`atlassian.design/foundations/spacing`) | Base unit 8. 0 to 8 px inside compact components (table cell, input padding); 12 to 24 px inside larger components; 32 px and above between layout sections. | The three-band rule for choosing values: in-component 4/8, component 12 to 24, page sections 24/32. | The 2, 6 and 20 px steps, so the console has no off-grid values. |
| GitHub Primer, PageHeader (`primer.style/product/components/page-header/`) | Context area (parent link, breadcrumbs) above a title row. Leading and trailing actions sit at the edges of the title row; a description sits below it; there is an optional navigation slot. Slots hide or rearrange per viewport. | Context row (breadcrumbs) above the title row. Title and status at inline-start, the review cluster pinned at inline-end. Screen actions go in a second row or the section toolbar. Below 1024 px the cluster becomes its own row. | Hiding actions on narrow viewports: the review control must stay reachable (`screen-review.md:14`). |
| GitHub Primer, DataTable (`primer.style/product/components/data-table/`) | Column widths grow, growCollapse, auto or fixed; condensed, normal and spacious padding; numeric columns right-aligned (`align: end`). | A width class per column kind; one normal density; numeric and amount columns aligned to the end with tabular numbers. | Three densities: one density keeps the 44 px row target. |
| Stripe Dashboard basics (`docs.stripe.com/dashboard/basics`) | List pages (payments, customers) with filters and export; clicking a row opens the object's detail page. Account settings are reached from the account and settings menus. | List first with detail on selection (B09 and P01 in step 4); account and settings live in the header, not on the page. | Nothing rejected. The page documents navigation, not pixel layout, so it is used only for the list-to-detail and account-placement patterns. |

**Not consulted:** the Linear app. It has no public design guide, and the gate does not need it because Stripe covers the dense admin-console role.

## 3. Step 1: tokens

### 3.1 Approach

1. **New tokens first.** Add the token layer to `packages/design-system/styles/console.css`. The new names do not exist in the prototype, so the prototype is unaffected.
2. **Alias role-named tokens.**
   - In `console.css`: `--surface-*` and `--border-*`. The prototype CSS uses neither family.
   - In the console-only `shared/styles.css`: `--type-*`, `--c-*`, `--ui-*`, `--navy`, `--line` and `--muted`. `--type-*` goes here rather than in `console.css` so the prototype's `--type-body-size` and `--type-h1-size` keep their values.
3. **Do not alias value-named tokens.** A codemod rewrites the 427 references to `--hb-sp-*`, `--hb-fs-*` and `--hb-line-*` in console CSS. Redefining a name such as `--hb-sp-10` would make it lie.
4. **Replace literals.** Map hard-coded values with the tables in 3.4 and 3.5 and the rhythm rules in 3.3. [step1-deltas.md](step1-deltas.md) lists every resulting change of 4 px or more. Checkboxes and radio buttons are excluded from the control-height rule; their 44 px hit area comes from the label or cell.
5. **Remove page overrides.** Delete page-level redefinitions of h1, buttons, the primary fill, control heights and local `--ui-*` values. Pages keep layout-only rules.
6. **Add a guard.** Add `apps/console/src/shared/style-tokens.test.ts` to `npm test`. It parses declaration **values only, never selectors**; for example, `label:has(#b06-search)` at `commitment-benefits/screen.css:413` is a selector, not a colour. It fails on:
   - hex, `rgb` or `hsl` literals in values;
   - `font-size` or `font-weight` that is not a token or `inherit`;
   - spacing that is not a token, `0`, `auto`, a negative layout offset or a whitelisted hairline;
   - references to undefined custom properties.
7. **Amend the design system document.** In the same PR, update `docs/design-system.md:33`: the 4/8 spacing scale replaces "no automatic rounding", the rounding rule (3.3) and the section rhythm, which replaces the single 24 px desktop gap.

### 3.2 Measured counts

Measured over 81 console CSS files under `apps/console/src` at f540dced, with a Node scan of declarations, comments removed. The scripts are local to the session.

| Property group | Declarations | Already tokens or neutral | Hard-coded | Distinct values |
| --- | ---: | ---: | ---: | ---: |
| `font-size` | 983 | 83 | 900 | 28 |
| `font-weight` | 527 | 2 | 525 (400 ×100, 500 ×18, 600 ×406, 700 ×1) | 6 |
| `line-height` | 215 | 5 | 210 | 22 |
| padding, margin and gap components | 5,036 | 1,512 (`0`, `auto`) + 211 `--hb-sp-*` + 17 other vars | 3,296 (on scale 2,586, off scale 710) | 88 |
| `background` | 379 | 68 + 295 vars | 16 colour literals | 44 |
| border shorthand and colours | 974 | 224 `0` + 714 vars | 36 colour literals | 50 |
| `color` | 604 | 585 vars | 19 literals | 29 |
| Colour literals in declaration values, including `var()` fallbacks | 76 | | 76 | 24 |
| Control heights (button, input, select, summary, tab selectors) | 214 | | 44 px ×140, 40 ×9, 36 ×4, 32 ×9, others ×7; the rest are icons and text areas | 43 |
| `max-height` with overflow on non-dialog boxes | 9 | | 330, 352 ×2, 360, 440, 600, 640, 680 px, `calc(100vh - 220px)` | |
| Dark fills used as a primary action | 19 | | 7 colours | 7 |
| Referenced but undefined custom properties | 33 | | 12 names | 12 |

The first plan counted 77 literals because the `#b06-search` selector was read as a colour; the correct count is 76.

The undefined names are `--border-subtle` ×10, `--hb-text` ×4, `--text-primary` ×4, `--surface` ×4, `--font-mono` ×2, `--c-focus` ×2, `--hb-text-primary` ×2, and one each of `--text-secondary`, `--surface-selected`, `--hb-surface`, `--surface-table-header` and `--surface-subtle`. The ten `--border-subtle` borders in `shared/domain-screen-ui/work/screen.css` currently draw nothing and become visible dividers.

### 3.3 New tokens and fixed rhythm

| Group | Token | Value |
| --- | --- | --- |
| Spacing | `--space-4` … `--space-48` | 4, 8, 12, 16, 24, 32, 48 px |
| Surfaces | `--surface-base` | `#fff` |
| | `--surface-muted` | `#f3f5f7` |
| | `--surface-active` | `#edf0f3`, for hover and selected only, always with a non-colour cue |
| Borders | `--border-divider` | `#dce1e5` |
| | `--border-container` | `#c3cbd3` |
| | `--border-input` | `#8d949c`; contrast against its actual parent is checked in verification (8.6) |
| Type, size/line height | `--text-12` | 12/16 |
| | `--text-13` | 13/18 |
| | `--text-14` | 14/20 |
| | `--text-16` | 16/24 |
| | `--text-18` | 18/24 |
| | `--text-20` | 20/28 |
| | `--text-24` | 24/32 |
| | `--text-32` | 32/40 |
| Mono | `--text-mono-14` | `--hb-font-mono` 14/20, for every ID, revision and code |
| Weight | `--weight-regular`, `--weight-strong` | 400, 600 |
| Controls | `--control-h` | 44 px |
| | `--control-h-compact` | 36 px, only under `@media (pointer: fine) and (not (any-pointer: coarse))`; never for review controls, tabs, inputs or selects |
| Primary | `--fill-primary`, `--fill-primary-hover` | `#1b3a5c` (brand-700), `#16304b` (brand-800) |

**Arabic.** Body text is 16 px. Line height 1.8 applies to running text only; table cells and control labels use 24 px.

**Primary button.**
- The focus ring is `--hb-focus-w` with a 2 px offset.
- A blocked primary uses the base fill, `--border-input` and `--text-muted`, with no opacity. Blocked controls keep `aria-disabled` as the usability rules require.

**Type roles.**
- Page title and KPI value: 24/32 600. The 32/40 size is used only for the single headline figure (`.ops-billing-summary`).
- KPI label: 14/20 600.
- Amounts never wrap: `white-space: nowrap` on the amount `bdi`.

**Fixed rhythm.** These values do not follow the tie rule.

| Relationship | Value |
| --- | --- |
| Control to control, chip to chip | 8 |
| Label to field | 4 |
| Between fields; between toolbar items | 16 |
| Heading to its content | 12 |
| Between sections | 32 at ≥1024 px, otherwise 24 |
| Page header to content | 24 |
| Page gutters | 32 / 24 / 16 at the existing breakpoints |

**Ties inside components** go to the smaller step. Page-level 20 and 28 px values map up to the section gap.

### 3.4 Mapping of existing tokens

| Existing | Target | Mechanism |
| --- | --- | --- |
| `--hb-sp-2`, `-5` | `--space-4` | codemod |
| `--hb-sp-7`, `-9`, `-10` | `--space-8` | codemod |
| `--hb-sp-12`, `-14` | `--space-12` | codemod |
| `--hb-sp-15`, `-16`, `-18`, `-20` | `--space-16`; page-level 20 maps to the section gap | codemod |
| `--hb-sp-22`, `-24`, `-26`, `-28` | `--space-24`; page-level 28 maps to the section gap | codemod |
| `--hb-sp-30`, `-32` | `--space-32` | codemod |
| `--ui-gutter` 32/24/16 | `--space-32` / `--space-24` / `--space-16` | alias |
| `--hb-fs-10`, `-11`, `-12` | `--text-12` | codemod |
| `--hb-fs-13` | `--text-13` | codemod |
| `--hb-fs-14` | `--text-14` | codemod |
| `--hb-fs-15`, `-16`, `-17` | `--text-16` | codemod |
| `--hb-fs-18` | `--text-18` | codemod |
| `--hb-fs-25`, `-28` | `--text-24` | codemod |
| `--hb-fs-30` | `--text-32` | codemod |
| `--type-h1-size`, `--type-metric-size` | `--text-24` | alias in `shared/styles.css` only |
| `--type-h2-size` | `--text-18` | alias in `shared/styles.css` only |
| `--type-h3-size` | `--text-16` | alias in `shared/styles.css` only |
| `--type-label-size` | `--text-14` | alias in `shared/styles.css` only |
| `--type-small-size`, `--type-footer-size` | `--text-12` | alias in `shared/styles.css` only |
| `--ui-size` LTR and RTL | `--text-16` | alias |
| `--ui-small` | `--text-14` | alias |
| `--ui-caption` | `--text-12` | alias |
| `--hb-fw-regular` | `--weight-regular` | codemod |
| `--hb-fw-medium` (550), `--hb-fw-semibold`, `--hb-fw-bold` | `--weight-strong` | codemod |
| `--hb-lh-h1`, `--hb-lh-metric` | line height paired with the `--text-*` size | codemod |
| `--surface-page`, `--c-surface`, `--hb-white` (as a background) | `--surface-base` | alias or codemod |
| `--c-page` | **unchanged in step 1**; becomes `--surface-base` in step 3 | step 3 |
| `--surface-nav` | `--surface-base`; the rail gets an inline-end divider in step 2 | step 2 |
| `--surface-table-head`, `--surface-flow`, `--surface-disabled`, `--c-subtle`, `--hb-rail`, `--hb-th`, `--hb-flow`, `--hb-disabled` | `--surface-muted` | alias or codemod |
| `--surface-hover`, `--c-hover`, `--hb-hover`, `--surface-selected` | `--surface-active` | alias or codemod |
| `--border-row`, `--c-divider`, `--line`, `--c-border`, `--border-nav`, `--border-subtle`, `--hb-line-row`, `-facts`, `-cell`, `-th-top`, `-nav`, `-rail` | `--border-divider` | alias or codemod |
| `--border-section`, `--border-header`, `--hb-line-panel`, `-details`, `-note`, `-header`, `-flow`, `-footer`, `-tabs`, `-metrics`, `-th` | `--border-container` | alias or codemod |
| `--border-control`, `--hb-line-control`, `--hb-disabled-line` | `--border-input` | alias or codemod |
| `--border-total`, `--hb-line-strong` | unchanged; the typographic total rule is the one exception | |
| `--surface-primary`, `--navy`, `--hb-ink-primary`, `--hb-brand-700`, `--hb-ink`, `#182b3c`, `#243b4d` as an action fill | `--fill-primary` | alias or codemod |
| `--hb-brand-600` as the primary hover | `--fill-primary-hover` | codemod |
| `--ui-control-h`, `--ui-row-h`, `--ui-tabs-h` | `--control-h` | alias |
| `--ui-header-h`, `--ui-rail-w`, `--ui-strip-h` | unchanged; these are layout dimensions | |
| Undefined `--hb-text`, `--text-primary`, `--hb-text-primary` | `--text-body` | codemod |
| Undefined `--text-secondary` | `--text-muted` | codemod |
| Undefined `--surface`, `--hb-surface` | `--surface-base` | codemod |
| Undefined `--surface-table-header`, `--surface-subtle` | `--surface-muted` | codemod |
| Undefined `--font-mono` | `--hb-font-mono` | codemod |
| Undefined `--c-focus` | `--focus-ring` | codemod |
| `--hb-muted-2` … `-5`, `--muted`, `--text-label`, `#56616a`, `#5f6368`, `#5b6470` | `--text-muted` | codemod |
| `#202124`, `#161616`, `#18232d`, `#202a35` used as text | `--text-body` | codemod |

### 3.5 Mapping of hard-coded values

| Hard-coded value (count) | Target |
| --- | --- |
| font-size 10, 11, 12 px (34) | `--text-12` |
| 13 px, .8125rem, .8rem (26) | `--text-13` |
| 14 px, .875rem (441) | `--text-14`; IDs and revisions use `--text-mono-14` |
| 15 px, 16 px, 1rem (288) | `--text-16` |
| 18 px, 1.125rem (24) | `--text-18` |
| 20 px, 1.25rem (62) | `--text-20` |
| 22, 24, 26, 28 px (24) | `--text-24` |
| 32 px (1) | `--text-32` |
| weight 400, 500 (118) | `--weight-regular`. The 500 face is not loaded, so these already render with the 400 face. |
| weight 600, 700 (407) | `--weight-strong` |
| line height (210 literals) | The line height paired with the size token. Arabic running text keeps 1.8; Arabic table cells and control labels use 24 px. |
| spacing on scale (2,586) | the matching `--space-*` |
| spacing off scale (710) | the rhythm in 3.3 first, then the nearest step with ties going down; see [step1-deltas.md](step1-deltas.md) |
| negative offsets, 1 px hairlines, `%`, `ch`, `vw`, `clamp()` (about 40) | unchanged; whitelisted in the guard |
| background `#fff`, `#f0f1f2`, `#f0f2f4` | `--surface-base` / `--surface-muted` |
| `rgba(0,0,0,.04)`, `rgba(0,0,0,.05)` fallbacks | `--surface-active`; this removes the translucent fill |
| modal backdrop `rgb(0 0 0 / 45%)` | an opaque `--hb-ink` backdrop (`docs/design-system.md:22`) |
| `#2f3b48`, `#202a35` as tooltip or chip fills | `--hb-ink` |
| border `#d5d7da`, `#d3d8dc`, `#d7dbdf`, `#cbd0d4` | `--border-divider` |
| border `#d5d9dc`, `#b9bec3`, `#b8bdc2` | `--border-container` |
| border `#8c959c` | `--border-input` |
| control heights 40, 42, 48, 52 px | `--control-h` (44) |
| control heights 28, 32, 36 px | `--control-h` by default. `--control-h-compact` only for in-row actions and toolbar chips, under the fine-pointer media query. |
| focus outline widths (17 variants) | `--hb-focus-w` with `--focus-ring` |

### 3.6 Changes of 4 px or more

[step1-deltas.md](step1-deltas.md) lists all 279 declarations whose computed value changes by 4 px or more, including 20 → 16. Each row gives file:line, selector, property, the current value and the target. Rows marked `*` follow the section rhythm: 32 at ≥1024 px, 24 below. The designer reviews that list. The step 1 PR regenerates it from the final codemod and records any deviation.

### 3.7 Expected visual changes by screen group

| Group (screens) | Expected change after step 1 |
| --- | --- |
| Shell, every screen | Page title 24 instead of 28; breadcrumb 14 instead of 13; primary is navy everywhere; IDs and revisions in mono 14/20. The canvas stays grey until step 3. |
| Overview (U01, U04) | Local `--ui-size` and `--ui-small` overrides removed; KPI values 24/32 600; KPI labels 14/20 600; ink action fills become navy. |
| Costs and allocation (S04, B01, B02, B03, B06, B07, S05) | B03 controls 44 instead of 40; B03 primary ink becomes navy; section gaps 32 (24 below 1024) instead of 20; sales-pricing dark fills become navy. |
| Settlement (B08, B10, U02, B09, S06, I02, I03) | B09 final-request money 24 instead of 22; U02 closing counts 24 instead of 26; section rhythm as above. |
| Billing (I01, I04, B11) | Spacing snaps to the scale. |
| Organizations and contracts (O01, O02, O03, B04, B05) | Undefined fallbacks resolve to tokens. |
| Reports (R01, R02) | Shell changes only. |
| Data collection (S01, S02, S03) | Live-upload h2 24 instead of 22; onboarding ink fills become navy. |
| Administration and identity (M01–M05, P01–P07) | Service text 16 instead of 15. |
| Domain work screens | Ten invisible `--border-subtle` borders become visible dividers. |
| Arabic, all screens | Body 16 instead of 15; line height 24 px in table cells and control labels. |

Amounts keep their digits, precision, currency and format.

## 4. Step 2: one page header, chrome and tabs

1. **Page header layout.** `PageHeader` becomes the only page header for every shell.
   - Row 0, the context row: breadcrumbs.
   - Row 1: title and status tags at inline-start; the review cluster pinned at inline-end. The cluster never wraps before the title.
   - Screen actions go in row 2 or in the section toolbar.
   - Below 1024 px the review cluster takes its own row under the title.
2. **Review cluster.**
   - Contents: screen ID and revision in `bdi` mono 14/20, the review status, and the `검수 확인` / `Confirm screen review` control, 8 px apart.
   - The control is the outlined default button at 44 px, never navy and never compact.
   - `ReviewPanel` keeps its storage and item list. The item list opens as a disclosure under the header.
3. **Remove the old overrides.**
   - `service-shell.css:79-110`;
   - `remaining-shell.css:24-26` and `:128-142`;
   - `planning.css` h1 (`:120`, `:591`) and the `#confirm-review` and `#review-status` rules;
   - the `commercial.css` header h1 rule;
   - `RemainingEntryShell.tsx:105` stops rendering review in the footer.
4. **Chrome height.** Workspace, user and sign out move from the separate `service-session` strip (`Service.tsx:373-378`) into the header's inline-end cluster, beside language, account and jobs. The strip is removed.
5. **Rail.** The rail background is `--surface-base` with an inline-end `--border-divider`. The selected nav item uses `--surface-active`, weight 600 and `aria-current="page"`.
6. **One tab style** replaces `.planning-tabs` (four variants), `.entry-tabs` and `.sd-tabs`:
   - 44 px high, text 16/24, 16 px inline padding;
   - unselected tabs in `--text-muted`;
   - the selected tab in `--text-body` 600 with a 2 px underline that overlaps the 1 px divider;
   - the bold width is reserved, so selection does not shift the layout;
   - tabs scroll rather than wrap on narrow screens;
   - `aria-current` or `aria-selected` stays the state source, and no colour border is used.
7. **Tests.** Extend `page-header.test.tsx` for row order and the cluster. Run `review-flow-qa`, `shell-qa` and `accessibility-qa`.

## 5. Step 3a: signed-out state (behaviour PR)

**What happens.** Opening the console without a session (for example `http://127.0.0.1:8851/?lang=ko#/home`) renders the full shell. Reader-backed screens then show 수집 데이터 조회 불가 and `service_unavailable` with a retry button.

**Trace.**
- `main.tsx:21` renders `App` without `ServiceRoot` unless `serviceMode` (`service/helpers.ts:4-6`), so `useService()` is null (`App.tsx:52`).
- `live-screens.ts:67` still mounts U01 for an admin audience.
- U01 calls `loadOverview` (`collected-focus/api.ts:300-313`), which calls the shared `request()` (`modules/sources/pages/live-imports/api.ts:41-70`). `request()` is imported by 33 non-test files, B03 included.
- The gated Go reader refuses with `failCode(w, commands.Unauthenticated, …)` (`apps/api/server/readers.go:111-114`), and the error body carries `code` (`apps/api/server/errors.go:31-32`).
- `request()` reads only `body.error` (`live-imports/api.ts:66-68`), so the refusal becomes `service_unavailable`.
- Ungated, the Vite proxy forwards to `127.0.0.1:8806` (`apps/console/proxy-config.ts:24`). Network failure and non-JSON replies (`live-imports/api.ts:55-63`) stay `service_unavailable`.

**Fix.**
1. `request()` maps HTTP 401, or `code` / `error` equal to `unauthenticated`, to `ServiceError("unauthenticated")`. All other mappings are unchanged.
2. A shared signed-out state shows a title, a reason and a sign-in link. The link opens `?service=api` with the current language and route. There is no retry.
3. U01 and every reader-backed screen that shows the generic unavailable alert send `unauthenticated` to that state.
4. Outside service mode, the header shows a neutral text label, "Preview, not signed in", in `--text-muted` 14/20.

**Boundary.** No permission, tenant, API contract or Go change.

**Tests.** Mapping: 401 with `code`, 401 without a body, 403 and 503 unchanged. Rendering: the signed-out state, and U01 showing sign-in instead of retry.

## 6. Step 3: tables, boxes, state views and canvas

1. **Canvas.** `--c-page` changes from `#f3f5f7` to `--surface-base`, together with the box rules. The utility bar becomes `--surface-base` with a bottom `--border-divider`. Inputs never sit on muted surfaces.
2. **Table spec** (`shared/table/table.css`):
   - `table-layout: fixed`, with a `<colgroup>` width class per column kind;
   - cell padding 12 inline and 8 block; minimum row height 44;
   - header 14/20 600 on `--surface-muted` with a `--border-container` rule, clamped to two lines, with the full label kept in the accessible name;
   - secondary line in a cell 14/20 `--text-muted`;
   - IDs as `bdi` mono 14/20 with no mid-token wrap;
   - numeric and amount columns end-aligned, `tabular-nums`, no wrapping;
   - selected and hovered rows use `--surface-active` plus a non-colour cue (`aria-selected` or `aria-current` with weight 600, or a checked control);
   - overflow stays in the labelled `TableRegion`.

   **Before removing each of the nine `max-height` wrappers**, confirm that the table uses bounded paging, or specify a page size in the PR. Dialog `max-block-size` stays.
3. **Box rules.** These four replace the 28 panel, card and notice classes; no box may sit inside another box.
   - **Section rule:** a top 1 px `--border-divider`, padding-top 16, h2 18/24 600.
   - **Panel:** a 1 px `--border-container` border, padding 16 (24 at ≥1280 px), no fill.
   - **Notice:** `--surface-muted` fill or the existing status background, a leading status word, no edge strip, padding 12/16, no inputs inside.
   - **KPI strip:** a grid separated by divider rules, with no leading rule at the start of a row. Cell padding 16/12; label 14/20 600; value 24/32 600.
4. **Prose width.** `max-inline-size: 72ch`, about 60ch in Arabic.
5. **One StateView.** It covers loading, empty, not received, denied, failure and signed out (from 3a).
   - Loading shows a static skeleton of `--surface-muted` blocks with no animation, plus the existing text and `SlowReadHint`.
   - Unknown, empty, zero and error stay distinct.

## 7. Step 4: per-screen fixes

| Screen | Change |
| --- | --- |
| B09 approvals | Dense list (requester, object, amount, due date, state). Detail beside the list at ≥1280 px and below it on narrower screens. Decision rules and two-person flows unchanged; selection by stable ID. |
| P01 installation proposals | A table using the step 3 spec, with detail on selection. |
| U02 closing | Resolve the duplicate List and Calendar tabs: one list, with calendar as a view of the same query or the duplicate tab removed. Item IDs preserved. |
| I01 invoices | Table and aside stack where both would overflow; the table takes the full width first. |
| U01 home | Heading order: the related-work link moves after the heading, into the section toolbar. |
| Mobile 390 and 320 px | The pre-launch banner becomes one line with a disclosure. B09, U02, I01 and P01 tables become labelled row lists at ≤640 px. |

## 8. Verification plan (each step)

Run from `apps/console` unless noted, and record the commands and results in `docs/features/HYB-469/verification.md`.

1. `npm test`, including the `style-tokens.test.ts` guard.
2. `npm run typecheck`, `npm run build`, then `node tools/verify-build.mjs`.
3. `npm run check --prefix tools/design` from the repository root. This proves `tokens.css` is unchanged and that the prototype still passes.
4. `python3 -m unittest discover -s tests/docs_format -v` and `git diff --check`.
5. **Page captures.** 22 routes × EN/KO/AR at 1440 px and KO at 390 px, before and after. Add a reflow capture at 320 px.
6. **State captures,** EN/KO/AR at 1440 px plus KO at 390 px for each:
   - selected tab;
   - hovered row and selected row;
   - selected nav item;
   - info notice and error notice;
   - focus ring on the primary button and on an input;
   - skeleton, empty, failure and signed-out states;
   - the open review cluster.
7. **Computed checks:**
   - the contrast of `--border-input` against its actual parent background, measured per capture with at least 3:1 required;
   - `document.fonts` check that IBM Plex Sans Arabic and IBM Plex Sans KR faces are loaded on AR and KO;
   - `colour-qa.mjs` for edge strips and colour-only marks;
   - the 44 px checks in `accessibility-qa`, `review-flow-qa` and `shell-qa`;
   - `reflow-qa` at 390 and 320 px;
   - WCAG 1.4.12 text spacing in Arabic in step 3 (line height 1.5, paragraph spacing 2, letter spacing 0.12 and word spacing 0.16, applied with injected CSS), checking for no clipping or overlap.
8. ui-designer review of each step. The owner verifies the screens after step 4.
9. Line counts: `shared/styles.css` is 1,287 lines. New shared CSS goes in its own files.

## 9. Effect on screen review

- **Revision.** Every PR changes every screen's revision, so browser-local review records become stale. None is carried forward.
- **B03.** B03 is the only owner FIX, and its current candidate is already Change pending. Steps 1 to 3a change accepted items: `B03:form:fixed-percentages` and `B03:table:recipient-manifest` in steps 1 and 3, and the error state in 3a.
  - Each PR adds a "Further change pending after HYB-469 step N" section to `docs/ui/acceptance/B03.md` and updates `docs/ui/acceptance/index.md`.
  - FIX stays on `43a675fd`.
- **All other screens.** They have no FIX to invalidate. Each changed screen returns to Ready for review on the new revision, and the final PR lists the affected screens and variants.
- Nothing is marked FIX by tests, builds, designer review or the assistant (`screen-review.md:15`).

## 10. Decisions

Root and the ui-designer settled these on 2026-12-03, replacing the open questions in the first plan.

| # | Decision |
| --- | --- |
| D1 | **White canvas,** moved to step 3 together with the box rules. The utility bar becomes `--surface-base` with a bottom divider. |
| D2 | **Arabic body 16 px.** Line height 1.8 for running text only; 24 px for table cells and control labels. |
| D3 | **44 px is the default height.** The 36 px compact size applies only under `(pointer: fine) and (not (any-pointer: coarse))`, and never to review controls, tabs, inputs or selects. |
| D4 | **Value-named tokens are rewritten, not aliased.** `--type-*` aliases live in the console-only `shared/styles.css`, because the prototype loads `console.css` and uses `--type-body-size` and `--type-h1-size`. |
| D5 | **Ties go down inside components.** Page and section rhythm is fixed (3.3), and page-level 20 and 28 px map up to the section gap. |
| D6 | **Step 3a is its own PR,** before step 3. |
| D7 | **32 px only for the headline figure.** Titles and KPI values are 24/32 600. |
| D8 | **Closed:** `#b06` is a selector, not a colour. |
| D9 | **`--hb-fw-medium` maps to 600.** |

## 11. Not covered or deferred

- Rejected from the external dense-dashboard lens: 13–14 px body, rounded corners, an accent edge on the selected row and translucent tints.
- Steps 3 and 4 need their own references for state views, box patterns and list-detail layout. They are added to section 2 before those steps start.
- The `docs/design-modules` prototype is out of scope. Its `console.css` inputs are kept unchanged by decision D4.
- No deployment.

# Step 3a review carry-forwards

Design review PASS WITH NOTES and code review APPROVE after one correction pass. Step 1 defines one blocked style for every blocked control (base fill, `--border-input`, `--text-muted`), so the shared and overview rules converge. Step 3 gives a 403 its own denied StateView instead of the generic unavailable text with a raw `service_unavailable` code, and brings a blocked requery control visually near the state that explains it.

# Step 1 review carry-forwards

Design review PASS WITH NOTES. Accepted deviations: page fills, borders and colours kept but resolved to tokens; unitless line-height ratios; selected fills to `--surface-active` and control borders to `--border-input`; six controls grow to 44 px; mobile h1 20 px from one shared rule; one blocked rule; Arabic 24 px line height on cells and controls. The close-button reservation stays 112 px. The B03 totals grid no longer lets a long value squeeze its label.

- **Step 2.** Delete the page button and primary fills when the generic planning rules are replaced; confirm h1 20/28 below 768 px for every shell; remove the review-control residue (`service-shell.css` link-style control and 12 px status, `planning.css` 12 px review control at the narrow breakpoint, the minified rules in `remaining-shell.css` and `source-data/style.css`); capture the sign-in and installation entry layout, whose large gaps were capped at 48 px.
- **Step 3.** Blocked controls use `--border-divider` with `--text-muted` so they read as inactive, and blocked link-style buttons on muted surfaces get no white patch; row hover paints the whole row including the row header; Arabic secondary lines in cells use a 20 px line height or the 24 px rule applies to the cell only.
- **Also.** Step 2 sets the focus-ring offset to the planned 2 px (it renders 3 px today). Step 3 aligns the narrow-breakpoint B03 totals rule (`allocation-policies/screen.css`, `minmax(0, 1fr) auto`) with the new track definition.
- **Guard.** Later tighten the style-tokens guard: custom-property values, `calc`/`clamp` with px literals, off-scale negative values, named colours, line heights and control heights (literal 44 px remains in four files).

# Step 2 review carry-forwards

Design review and code review CHANGES REQUIRED; one correction pass applied the blocking findings (header wrap keeps the brand at inline-start, entry header reflow at 320 px, selected tab scrolled into view with a visible scrollbar, the session cluster in the entry shell, keyboard order on narrow screens, the `--focus-offset` role token, dialog text size).

- **Step 3.** Delete the page primary fills together with the page box and control rules. Replace `--surface-nav` in `commitment-benefits/screen.css` (two rules) and `live-imports/service.css` (one rule). Make rail hover distinguishable from the selected item. Fix the table overlaps seen in the captures: the Arabic integrations `evidence_preservation` mono value and the English imports document ID running over the State column. Rename the `Mfa` tab label to `MFA`. Set a row gap for the entry footer at 320 px.
- **Accepted deviations.**
  - The review item list stays in the confirmation dialog instead of a disclosure under the header (deviation from 4.2).
  - The tab focus ring is drawn inside the tab at -3 px; it is the only exception to the 2 px focus offset.
  - Wizard steps are horizontal numbered tabs.
  - The visible review label is removed; the region keeps it as its accessible name.
  - L01–L03 show the review cluster in their page header.
- **Tab scrollbar.** The always-visible thumb sits under the selected underline at 320 px and can read as a second underline; step 3 adds block spacing or a `--border-divider` thumb at rest.

# Step 3 review carry-forwards

Design review and code review CHANGES REQUIRED; one correction pass fixed the S03 checks-column breaks, the P02 unknown-code wrapping, the service header composition (a step 2 defect), the table media-query order, the QA border masking and the denied state on the screens that can now receive `permission_denied`.

- **Step 4.**
  - Migrate the remaining tables to `.data-table` with colgroup width classes; only the S03 files table is migrated.
  - Replace the 28 page panel, card and notice classes with the box rules: U02's panel around a bordered table (a box in a box) and its KPI grid as a `.kpi-strip`; add a leading status word to state notices.
  - Extend the denied state beyond U01, B01, B03, B04, B05, B06, B07, B08 and S04 collected source data; give a read denial a concrete action and target instead of the "Not available" facts.
  - Unify dialog backdrops; `docs/design-system.md` requires an opaque backdrop and three values are in use today (`--hb-ink`, `--surface-muted` and the browser default).
  - Delete the remaining page primary rules (`users/live.css` live-primary sizing and narrow order, `release-evidence/live.css` `.p05-live .live-primary`, `reconcile.css` `.rs-service .live-primary`) so that the shared primary no longer needs `!important`.
  - Decide whether destructive confirmations use a danger or secondary style: `.live-primary` now fills every `CommandPanel` confirm button, including destructive commands such as `preservation.purge`.
  - Rail hover (`--surface-muted` with an underline) against the selected item (`--surface-active`, 600) needs capture review.
  - Put disclosures on their own row where the 72ch prose limit wraps them beside a paragraph.
  - Captures owed: the StateView skeleton with the shell mounted, B09 with the review dialog open, M01 selection.
