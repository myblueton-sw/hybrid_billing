---
type: DesignSystem
title: Hybrid Billing active design foundations
description: Defines the adopted brand assets and visual rules, explicit console overrides and boundaries of the supplied design-system reference.
status: draft
---

# Active scope and source

The owner's supplied hybrid_billing-design-system.zip is the source of the Fusion AI logo, navy/teal palette, IBM Plex family, square geometry and line-icon rules. HB-63 adopts a static foundation subset in [packages/design-system](../packages/design-system/README.md) for the [scalable console](design-modules/00-scalable-console/r1/README.md). The original archive remains untouched. Its setup instructions do not select a production stack or approve every React component.

The canonical paths are `packages/design-system/assets`, `packages/design-system/styles/tokens.css` and the explicit `console.css` overrides. [Provenance](../packages/design-system/provenance.json) records source paths and SHA-256 for unchanged supplied assets. New screens must use these sources rather than copying a palette or inventing a replacement mark. [Work rules](../.agents/rules/design-system.md) and [build procedures](design-build-guide.md) connect this guide to actual execution.

## Brand and visual rules

| Concern | Active rule |
| --- | --- |
| Logo | Supplied Fusion AI: subscription/usage halves with four-point joining spark. Use hb-lockup-color.svg on light header; supplied reverse/mono variants only for their appropriate surfaces. |
| Orientation | Logo remains LTR and is placed at inline-start, including the right side of an RTL header. Do not mirror its geometry or translate/re-typeset its wordmark. |
| Size and space | Mark minimum 16px; horizontal lockup minimum 20px mark height. Clear space on every side is half the mark height. Current header uses a 48px source viewBox height and 24px clear space. |
| Color | Brand navy #1b3a5c and teal #0f7c86; slate neutrals and semantic status tokens from tokens.css. Application CSS references variables, not color literals. |
| Shape | Zero-radius controls, panels, tables and chips; hairline borders. No shadows, gradients, blur, glass or translucent overlays. The modal backdrop is opaque. Logo geometry is not altered to match control shape. |
| Icons | Supplied 24px-grid, 1.75-stroke line SVGs. No emoji, Unicode symbol icons, generic currency glyphs, flags, religious/national symbols or decorative photography. |
| Fonts | Locally built IBM Plex Sans, Sans Arabic, Sans KR and Mono. No runtime CDN. Browser system fallback remains available on a load failure, which must be reported rather than certified as the intended font. |
| States | Status text accompanies color. Empty, not loaded, error and confirmed zero remain distinct. Visible focus uses the supplied focus token. No animated decorative motion. |

Do not automatically apply the original archive's React components. Its Money implementation uses binary numbers/implicit rounding and does not validate missing currency; Icon interpolates titles into SVG; Rail/LinkTabs keyboard/default navigation, responsive grids and Field typing need review. These are recorded source observations, not fixes implemented by this static adoption.

## Explicit console overrides

The supplied base tokens remain byte-identical. `styles/console.css` sets the current console's body/table type to 16px and Arabic line-height to 1.8. These retain the earlier UAE-informed legibility decision instead of silently adopting the archive's 14px body and 12px table defaults. Six TNB domains and searchable secondary navigation remain the current design proposal; they are not a claim of owner-final acceptance of every screen.

The console uses responsive content/sidebar/table/picker dimensions instead of the supplied fixed 205px rail and 76px header. Its breakpoints are 640/768/1024/1280/1536px. Component-specific maximum heights and mobile wrapping remain local layout values. These layout overrides do not permit a new color palette, round controls or shadow effects.

Since [HYB-469](features/HYB-469/plan.md) step 1, console spacing, type and control heights use the role tokens in `styles/console.css`; the supplied `tokens.css` stays byte-identical.

- **Spacing scale.** Console CSS uses only 4, 8, 12, 16, 24, 32 and 48 px (`--space-*`). An off-scale value rounds to the nearest step, and a tie inside a component goes to the smaller step. Zero, auto, negative layout offsets, 1 px hairlines and relative units stay as written; two re-derived alignment values are whitelisted in the guard test.
- **Rhythm.** Control to control 8; label to field 4; between fields and toolbar items 16; heading to its content 12; page header to content 24; page gutters 32/24/16. Sections are 32 px apart at 1024 px and wider and 24 px below (`--space-section`), replacing the earlier single 24 px desktop gap; page-level 20 and 28 px gaps map to it.
- **Type.** Size and line height pairs 12/16, 13/18, 14/20, 16/24, 18/24, 20/28, 24/32 and 32/40 (`--text-*`), weights 400 and 600 only, and mono 14/20 for IDs, revisions and codes. Arabic body text is 16 px with line height 1.8 for running text and 24 px in table cells and control labels.
- **Controls.** Controls are 44 px high (`--control-h`). The 36 px compact height applies only to in-row actions and toolbar chips under a fine pointer with no coarse pointer, and never to review controls, tabs, inputs or selects. Every blocked control uses one style: no fill, a divider-colour border and muted text, with `aria-disabled` kept (since step 3; step 1 used the base fill and the input border).
- **Guard.** `apps/console/src/shared/style-tokens.test.ts` fails on colour literals, untokenized font sizes, weights or spacing, and undefined custom properties in console CSS declaration values.

Since step 2, every console shell uses one page header and one tab style.

- **Page header** (`shared/page-header`). Breadcrumbs, then a title row with the title and status tags at inline-start and the review cluster at inline-end, then screen actions. The review cluster follows the title in source order and takes its own row below 1024 px. The page title is 24/32, and 20/28 below 768 px.
- **Review cluster** (`shared/ReviewPanel.tsx`, `shared/review-panel.css`). Since step 4c it renders only in review mode (`?review=1` in the route query, the shell's developer flag), on every reviewable screen including the sign-in and entry screens; normal service mode shows no review cluster, so owner screen review opens a screen with `review=1`. The screen ID and revision in mono 14/20, the review status and the `검수 확인` / `Confirm screen review` control, 8 px apart. The control is the outlined default button, 44 px and 16 px text; it is never filled or compact.
- **Tabs** (`shared/tabs/tabs.css`, `.tab-list`). 44 px, 16/24, 16 px inline padding; unselected tabs muted; the selected tab in body colour and 600 with a 2 px underline in place of the 1 px divider; the bold width is reserved through `data-label`; below 1024 px tabs scroll; from 1024 px they wrap, with one 1 px divider under the whole bar and no per-tab rules. `aria-current` or `aria-selected` marks the selection.
- **Header and rail.** Workspace, user and sign out sit in the header's inline-end cluster; there is no separate session strip. The selected rail item uses `--surface-active`, weight 600 and `aria-current="page"`. Rail hover is an underline without a fill (since step 4), so only the selected item is filled. Focus rings use a 2 px offset.

Since step 4, the service header has explicit rows. At 1280 px and wider, row 1 holds the brand and the environment label at inline-start and the header actions at inline-end, and row 2 holds the session cluster (or the preview label) at inline-end, so every route has the same header height. From 768 to 1279 px, row 1 holds the menu button, the brand and the environment label, and row 2 the header actions followed by the session cluster at inline-end; the workspace label is visually hidden there. The environment label is truncated at 32ch; its full text stays in the element and its `title`, and since step 4c it is also shown in the account menu for touch users. Since step 4c, from 768 to 1023 px the language control shows only its code chip (its accessible name keeps the full language name), and from 768 to 1279 px the session cluster stacks the workspace and user (each at most 20ch with an ellipsis) beside Sign out, so the header is 113 px in English and 117 px in Arabic at every width from 768 px. Below 768 px the pre-launch notice is one line with a disclosure for its text.

Since step 3, the console canvas is white and shared boxes follow four rules.

- **Canvas.** `--c-page` is `--surface-base`. The developer preview strip and the service review-tools bar are `--surface-base` with a bottom `--border-divider`.
- **Tables** (`shared/table/table.css`). Header and body cells are at least 44 px with 12 px inline and 8 px block padding. The header is 14/20 600 in body colour on `--surface-muted` with a `--border-container` rule; `thead` headers stick to the top and may wrap (`.th-label` clamps to two lines). Hovered, selected (`aria-selected`, `aria-current`) and checked rows paint every cell, the row header included, with `--surface-active`; selected rows are also 600. `.cell-secondary` is a 14/20 muted line (20 px line height in Arabic cells); `.cell-id` is mono 14/20 without mid-token wrapping; `.cell-num` is end-aligned with tabular figures and never wraps. `.data-table` opts a table into fixed layout with `<colgroup>` width classes (`col-select`, `col-id`, `col-name`, `col-detail`, `col-text`, `col-state`, `col-date`, `col-count`, `col-amount`); in it an over-long token breaks inside its cell instead of overlapping the next column. A table with `.row-list` inside a `.table-wrap` becomes a labelled row list at 640 px and narrower: the header row is hidden, each row is a two-column grid of cells, each cell shows its `data-label` above its value, and the row header and cells marked `data-row-wide` span both columns (one column below 360 px); the wrap loses its scroll height and side borders.
- **Boxes** (`shared/boxes.css`). Section rule (`.section-rule`): a top 1 px `--border-divider`, 16 px above the content, h2 18/24 600. Panel (`.panel`, `.box-panel`; since step 4 also `.ops-panel`, `.ir-actions` and `.approval-card`; since step 4c also `.infra-source-notice`): a 1 px `--border-container` border, 16 px padding (24 px at 1280 px and wider), no fill; a panel inside a panel loses its border and padding. Notice (`.notice`, `.box-notice`; since step 4 also `.service-status`, `.connection-notice`, `.evidence-notice`, `.ir-notice`, `.rs-state`, `.ops-status` and `.p07-state`; since step 4c also `.fin-note`, `.b11-note`, `.p05-notice`, `.live-note-rule` and `.infra-feedback`): `--surface-muted` fill, no border or edge strip, 12/16 padding, body-colour text. KPI strip (`.kpi-strip`, `.stats`): a grid divided by `--border-divider` rules with no rule at the start of a row; cells 16/12 padding, label 14/20 600, value 24/32 600 without wrapping. When the number of cells is known, a page sets explicit column counts on `.kpi-strip` (for example U02: six columns, three at 1023 px and narrower, two at 639 px and narrower) instead of the auto-fit default, so a row never ends with a single orphan cell. U01's cost summary sets its count from the number of currencies plus two (`--kpi-columns`), two columns below 1200 px and one at 639 px and narrower.
- **Prose width.** Paragraphs are at most 72ch, 60ch in Arabic, unless a page rule sets their width; paragraphs inside table cells, definitions, list items and labels are not limited.
- **States.** `StateView` has no fill and a container border; loading shows a static `--surface-muted` skeleton (no animation) above its existing text. A refused permission (`permission_denied` or `scope_denied`) has its own denied state without a raw code (`Denied`, with read-only guidance and `role="alert"`). Since step 4 it names the missing action (View) and the target (the screen title, or the list title inside a section) instead of "Not available". It is used by U01, B01, B03 to B08, S01, S02, S04 (collected source data and the local source rows), S05 and S06, and by every preserved-evidence list (`ReadState`, S03 received files and waiting approvals included), which shows it without repeating the section heading.
- **Primary.** `.primary` and `.live-primary` take `--fill-primary` (hover `--fill-primary-hover`) over any page button rule; page primary fills and sizes are removed. The blocked style still overrides a primary. The shared rule keeps `!important`, because page base button rules of the form `.page button` (for example B05 to B11, the identity screens and the shared domain screens) still outrank a single class.
- **Destructive confirmations.** A `CommandPanel` confirmation of a permanent removal (`preservation.purge`, `preservation.delete_artifact`, `intake.source_abandon`) uses the outlined secondary button, not the navy primary; its label states the action. No danger fill is used, so state stays in words and weight.
- **Dialogs.** Every dialog backdrop is opaque `--surface-muted` (one shared `dialog::backdrop` rule; page backdrops are removed). Dialogs and side sheets carry `1px solid var(--border-container)`; a dialog that fills the whole small-screen viewport (`mysec-end` below 768 px) has no border.
- **Button text.** Buttons use the shared 16 px control text; the shell-wide `.planning-app button` 14 px rule is removed (since the step 4a correction pass). Header controls keep their own 14 px rules.

## Locale and data meaning

English US, Arabic UAE and Korean are first-class screen variants. Arabic uses RTL layout and its own IBM Plex family; Korean uses keep-all. Identifiers, ISO dates, codes and financial representations stay directionally isolated. Preserve exact amounts with explicit ISO currency and source precision; currency is never inferred and unconverted currencies are never aggregated. The current prototype shows unavailable values where a financial contract is absent and implements no money calculation.

Country-specific wording follows the [HB-61 terminology evidence](https://github.com/myblueton-sw/hybrid_billing/blob/2694eab/docs/ui/design-system/terminology.md), currently a separate PR. Translation alone is insufficient: validate the concept against local CSP, IT operations and billing usage, record the source and have local practitioners review candidate copy. Arabic Saudi and UAE conventions must not be treated as interchangeable by default. Native-language acceptance remains pending.

Large-data design requires bounded pages, searchable account selection, snapshot/filter-bound bulk selection and explicit count certainty. The prototype's 100,000-account and 1,000,000-record populations are synthetic frontend models. They do not establish production throughput, persistence, authorization or tenant isolation.

## Acceptance boundary

The owner requested application of the supplied design rules and logo. This guide records that adoption for current work; it does not supersede accepted v10 artifacts or certify UAE regulatory/federal-brand conformity. Review English/Arabic/Korean screenshots, focus behavior, local fonts, logo geometry/spacing, overflow and data states. [Verification](design-modules/00-scalable-console/r1/verification.md) distinguishes actual checks from pending business/API/native-language acceptance.


## Owner screen-review decision (2026-11-01)

Under [HB-63](https://linear.app/hybrid-billing/issue/HB-63/implement-multilingual-whole-product-scalable-screen-redesign), the owner requested individual screen designs with implementation-item IDs, followed by a review-confirmation control on every screen. Confirmed screens become FIX for the accepted revision and declared variants. The [screen-review rule](../.agents/rules/screen-review.md) defines stable IDs, owner evidence, scope, storage honesty and change/re-review handling.

Design FIX and implementation completion are separate. An owner-authorized change creates a new candidate without overwriting the prior acceptance. Common-component changes identify every affected fixed screen. Screen acceptance does not authorize merge, deployment or financial operations.

The console now exposes a per-screen review control and stable IDs for the currently displayed implementation items. Confirmation stores scoped local evidence and supports JSON export; a canonical authenticated acceptance store is not implemented. No screen is declared owner-fixed by implementation or QA. See the [frontend design record](design-modules/00-scalable-console/r1/frontend-design.md).


## OS-independent installation and operation

The owner requires installation and operation without dependence on a particular OS. The [platform rule](../.agents/rules/platform-independence.md) governs all designs. Frontend preview tooling uses portable Node/npm commands and standard browser APIs, with local fonts/assets and explicit storage capability failures. macOS execution evidence does not certify Windows, Linux, every browser or production installations; those combinations remain unverified until tested.
