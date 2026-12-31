---
type: DesignSystem
title: Hybrid Billing active design foundations
description: Defines the adopted brand assets, the console visual system the owner chose on 2026-12-08 (enterprise cloud console style), its tokens, shell and component rules, and the boundaries of the supplied design-system reference.
status: draft
updated: 2026-12-31
---

# Active scope and source

The owner's supplied hybrid_billing-design-system.zip is the source of the Fusion AI logo, the IBM Plex family and the line-icon style. HB-63 adopted a static foundation subset in [packages/design-system](../packages/design-system/README.md). The original archive remains untouched and its `tokens.css` copy stays byte-identical as archive evidence; its setup instructions do not select a production stack or approve every React component.

On 2026-12-08 the owner rejected the austere archive look (zero radius, no shadows, weights 400/600 only, square chips) and chose an enterprise cloud console style in the manner of the AWS Management Console (Cloudscape) and Azure (Fluent 2). That decision supersedes the archive's visual rules for the console. The design record is [HYB-488 Visual system (2026-12-08)](features/HYB-488/design.md#visual-system-2026-12-08).

The canonical paths are `packages/design-system/assets`, `styles/tokens.css` (archive, unchanged), `styles/console.css`, `styles/semantic.css` and `styles/visual.css`, which the console loads last and which holds the 2026-12-08 values. Console component rules are in `apps/console/src/shared/styles.css`, `shared/controls/controls.css`, `shared/visual.css` (loaded last) and the shell in `app/service-shell.css`. [Provenance](../packages/design-system/provenance.json) records source paths and SHA-256 for unchanged supplied assets. [Work rules](../.agents/rules/design-system.md) and [build procedures](design-build-guide.md) connect this guide to execution.

## Binding rules

These rules are unchanged by the owner decision:

| Concern | Rule |
| --- | --- |
| Logo | Supplied Fusion AI lockups only. `hb-lockup-reverse.svg` on the dark top bar (24 px high), `hb-lockup-color.svg` on light surfaces (32 px on sign-in). Never redraw, recolor, mirror, translate or re-typeset it. It stays LTR at inline-start with its clear space. |
| Fonts | Local IBM Plex Sans, Sans Arabic, Sans KR and Mono from locked `@fontsource` packages, weights 400, 600 and 700. No runtime CDN. |
| Icons | 24-grid, 1.75-stroke line SVGs in `packages/design-system/assets/icons`. The status, menu and search icons are drawn in-house in that style. No AWS, Microsoft or other vendor logos, icons or assets; no emoji or Unicode symbol icons. |
| Colour emphasis | No decorative coloured borders or accent edge strips. Selection is shown by fill, weight and explicit controls (`aria-current`, checkboxes). |
| Layout | Content uses the full viewport width (no max-width). Logical properties only, so Arabic mirrors. |
| Accessibility | WCAG 2.2 AA. Text 4.5:1, control boundaries and focus 3:1, checked by `contrast.test.ts`. Status is always stated in words, never by colour alone. |
| Source | No source comments; files at most 1,500 lines. |

## Visual system tokens (2026-12-08)

Neutrals: page canvas `#f4f6f8` (`--surface-canvas`), container `#ffffff` (`--surface-base`), subtle `#f8fafb` (table head, row hover), hover `#eef2f5`, divider `#e3e8ec`, container border `#d9dfe5`, control border `#7d8791` (hover `#4b5560`), text `#16191d`, secondary text `#4b5560`, placeholder `#66707a`, disabled text `#8c96a0` on `#eef1f4`.

Brand and interaction: top bar `#0f2236`; interactive blue `#0b5cad` (hover `#094a8c`, active `#073a6e`, tint `#e8f1fb`). Primary buttons, links, focus rings and the selected navigation item use the interactive blue. Top bar text is white with `#b6c2cf` secondary text; its search field is `#1c3149` with a `#5a7088` border (the spec's `#50657b` measured 2.68:1 against the bar and was raised to 3.15:1).

Status foreground/background: success `#1d7a3e`/`#ebf6ee`, warning `#8a4b00`/`#fff4e0` (icon `#c26a00`), error `#c4281c`/`#fdeceb`, info `#0b5cad`/`#e8f1fb`, neutral `#4b5560`/`#eef1f4`.

Shape and depth: `--radius-xs` 2 (checkbox), `--radius-sm` 4 (controls, buttons, badges, navigation items), `--radius-md` 8 (containers, menus, alerts, tables), `--radius-lg` 12 (sign-in card, dialogs), `--radius-full`. `--elev-1` for containers, `--elev-2` for menus and the sign-in card, `--elev-3` for dialogs and the navigation drawer.

Spacing 2, 4, 8, 12, 16, 20, 24, 32, 40, 48 (`--space-*`); page inline padding 24 (32 from 1536 px, 16 below 768 px); container gap 16.

Type: body, controls and tables 14/20 400; labels and badges 12/16 600; container headings 16/24 600; page title 24/32 700 (20/28 below 768 px); KPI values and the sign-in title 28/36 700; numbers use tabular figures. Arabic body is 15/24 and headings use line height 1.5.

Controls are 32 px under a fine pointer and 44 px under a coarse pointer (`--control-h`); sign-in fields and submit 40; navigation items 32 (44 coarse); table rows 40. Focus is a 2 px `--int` outline at 2 px offset (white on the top bar).

## Shell

- **Top bar.** 48 px, `#0f2236`, sticky. Inline-start: the menu (hamburger) toggle below 1024 px, the reverse lockup and the data-source badge. Centre: the menu search, at most 480 px, from 1024 px. Inline-end: My work, Help, language and the account menu as 48 px ghost buttons.
- **Side navigation.** 256 px, white, a 1 px container border at inline-end, sticky with its own scroll and a stable scrollbar gutter; 16 px top and 24 px bottom padding so the first row aligns with the first content element. Top-level items and clickable group headers are 32 px, 14/20 600 body text at 16 px from the column start; group headers carry a 16 px chevron box with a 12 px muted glyph at inline-end that rotates when open, and the whole row toggles. Child items are 28 px (44 coarse), 14/20 400 at 32 px. Fills start at 8 px (top level) or 16 px (children) and end 8 px before the border; 2 px between child rows, 4 px between closed headers and top-level items, 12 px after an open group. The business and data/administration blocks are separated by a 1 px divider inset 16 px with 16 px above and below. Hover is the `#eef2f5` fill with unchanged text colour; the current item has the blue tint, blue 600 text and `aria-current="page"`, with no indicator bar; focus is a 2 px outline drawn inside the row. The group holding the current page opens on load. The sidebar search was removed because it duplicated the top-bar search (root decision).
- **Below 1024 px.** The navigation is an overlay drawer opened by the hamburger. It is 320 px and holds a close button, the menu search (16 px inline margin), the moved utilities and the menu. Utility rows use the group-header anatomy (text at 16 px, start-aligned, chevron at inline-end) and are separated from the menu by the same inset divider. Opening focuses the search; Escape, the close button or the scrim closes it and returns focus to the toggle.
- **Pre-launch notice and demo alert.** The pre-launch notice is one 32 px line, truncated with an ellipsis; when the text does not fit, a "Details" (자세히, التفاصيل) button expands it in place. The demo-data alert is 40 px.
- **Content.** Grey canvas, full width. The page header (breadcrumbs, title and description, tabs) sits on the canvas; "Related work" is a disclosure button in the header action area at inline-end that opens a menu of related screens. The screen body is a stack of white containers, one per section, 16 px apart: filters and toolbars in their own container (or in the owning container header), each list, form, detail or evidence group in its own container with a 16/24 600 heading. Sections are never split by divider rules inside one long container.
- **Container layout hook.** The screen root sets `data-layout="containers"`. The shell (`app/service-shell.css`) then drops the legacy single white frame around `#content` and renders every `h2` inside the screen at 16/24 600; the screen's own CSS styles its direct sections as containers. Modules do not override `#content` themselves. Screens without the attribute still sit in one white `#content` frame until converted. The planning workbench (`planning-body`), the finance screens (`.fin-screen`) and the sign-in-adjacent entry screens follow the same pattern; the entry screens (activation, recovery) use the sign-in card shape at up to 960 px wide.

## Components

- **Buttons.** 14/20 600, 32 px, 16 px inline padding, 4 px radius. Primary: blue fill, white text. Normal: white with the control border; hover canvas fill and darker border. Ghost and link variants have no border. Destructive is a normal button with an explicit label and danger text. Disabled uses the disabled fill and text.
- **Inputs and selects.** 32 px, 8 px padding, 4 px radius, control border, darker on hover, blue border plus focus ring on focus, danger border with an error line and icon when invalid. Selects draw no native arrow; the supplied chevron sits 8 px from inline-end. Checkboxes and radios are 16 px in the interactive blue.
- **Tabs.** 40 px, 14/20; secondary text when inactive; the active tab is 600 with a 2 px neutral underline; one divider under the list.
- **Containers.** White, container border, 8 px radius, `--elev-1`. Panels, cards, KPI cells, tables (`.table-wrap`), state views and dialogs follow this shape.
- **Tables.** Header row on the subtle fill, 14/20 600 secondary, sticky; 40 px rows with 8/12 padding and divider rules; hover subtle; selected and checked rows take the blue tint; numbers end-aligned and tabular.
- **DataTable** (`shared/table/DataTable.tsx`, [HYB-488](features/HYB-488/design.md#step-4-datatable-list-and-skeleton) step 4). One typed component over the table rules above: it renders `.table-wrap` and `.data-table`, so the container shape, horizontal scroll and edge fade come from the shared table styles. Cell kinds map to the cell classes; amount cells are end-aligned, tabular and isolated left-to-right. Sorting is offered only for fully loaded data. Each table declares its priority columns (`show: "wide"`, `"narrow"` or `"always"`); below an 880 px container the wide columns hide and the narrow ones appear, and wide data keeps scrolling sideways with a sticky row column and a scroll hint. Selected rows take the blue tint. A bulk bar appears only with a selection. The loading skeleton is static. An opt-in density switch gives 32 px rows under a fine pointer only and is hidden under a coarse pointer.
- **Badges and status.** 20 px, 4 px radius, 12/16 600 on the status pairs. Status indicators use the in-house 16 px icons with text.
- **Alerts and notices.** Tinted status background, 8 px radius, no border or edge strip.
- **Details.** A supplied chevron in link colour replaces the native marker and rotates when open.
- **Empty and signed-out states.** Centred in a container with a title, a secondary body of at most 60ch and a normal button, instead of outlined boxes.
- **Dialog** (`apps/console/src/shared/dialog/`). Native `<dialog>` opened with `showModal`, so it sits in the top layer with no z-index. White overlay surface, container border, 12 px radius and `--elev-3`, on the `--surface-backdrop` scrim. A header holds the 18/24 700 title, which names the dialog through `aria-labelledby`. The body scrolls, and a footer row holds the actions at inline-end, secondary before primary. Widths are small 480, medium 640 and large 720 px, and a 600 px side sheet sits at inline-end. Below 768 px the dialog fills the width less 8 px on each side. Focus moves in on open, Tab and Shift+Tab wrap, and focus returns to the opener on close. Escape closes the dialog unless a busy state holds it; the hold reason then appears as a status line. Page scroll is locked while a dialog is open, and `:root` keeps a stable scrollbar gutter so the lock does not shift the layout. A close that the dialog did not request reopens it while held.
- **Toast** (`apps/console/src/shared/toast/`). `ToastProvider` mounts one polite `role="status"` region at `--z-toast`, bottom inline-end. `useToast().show({ tone, message })` adds a message. Success, info and error use the flash fills with white text, and warning uses the warning status pair with a container border. Each message starts with its status word ("Success:", "Error:") and a supplied status icon, and has a named dismiss button. Errors and warnings never dismiss themselves. Success and info messages dismiss after 8 s, and the timer pauses while the region is hovered or focused. At most five messages show at once. The region is a plain container, not a named landmark. A toast is shown only after any open dialog closes.
- **State sentences.** StateView states for loading, empty (`none`), error (`failure`), not received and verified zero each carry one sentence under the title. The sentence keeps unknown apart from empty and zero, for example "Nothing is recorded yet. This is not a zero value." or "This could not be read. The value is unknown, not zero or empty."

## Sign-in

Grey canvas with the pre-launch notice, the colour lockup 32 px high and 48 px above a 400 px card (12 px radius, `--elev-2`, 32 px padding). The card holds the status line, the 28/36 700 title, the lead, the error summary, Workspace, Email and Password (labels 14/600, 40 px fields), a full-width primary submit and a centred "Can't sign in?" link. Below a divider: the demo accounts heading, its hint and one full-width 36 px normal button per account, with the local preview button in the same group. The help aside follows the card. The footer row holds the help links at inline-start and the language switch at inline-end.

## Guard

`apps/console/src/shared/style-tokens.test.ts` fails on colour literals, untokenized font sizes, weights (400, 600 and 700 tokens) or spacing, and undefined custom properties in console CSS. Its per-file debt counter, with the shrink-only `style-token-baseline.ts`, counts archive tokens, legacy aliases, duplicate role names, colour literals, shadows other than `var(--elev-1|2|3)`, radii other than `0` and `var(--radius*)`, and literal z-index values. `contrast.test.ts` reads all four foundation files and checks the status pairs, text on surfaces, the top bar, the canvas and control boundaries.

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

## S04 cost assistant

The [S04 assistant](features/HYB-558/plan.md) follows the source table with a neutral divider. Keep its prompt and action together, use logical alignment and isolate amounts LTR. The result list collapses at 820px.

The synthetic upload uses S04:schedule:scenario-upload. The comparison fields belong to S04:schedule:scenario. Preserve a full-width summary and align LTR dollar values by the decimal point in each locale. Label each month in the stacked mobile view. Express losses with text and a sign.

## Connection management

[HYB-574](features/HYB-574/design.md) uses one horizontally scrollable row of links for related connection views. Keep the active underline neutral and the focused link visible. A draft action is distinct from opening account details. Separate the AWS and synthetic choices into sibling containers without a shared outer card. Stack those choices below 1024 px and keep catalog actions at content width.
