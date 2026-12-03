---
type: VerificationRecord
title: HYB-469 verification
description: Records the checks actually run for each HYB-469 step. Step 3a (signed-out and session-ended states) passed unit tests, typecheck, build, artifact verification and the design check after one correction pass on the design and code review findings. Step 1 (shared tokens) passed unit tests with the new style guard, typecheck, build, artifact verification and the design check. Step 2 (one page header with a review cluster, one tab style, header session cluster) passed unit tests, typecheck, build, artifact verification and the design check. Rendered captures, reviews and owner screen verification are pending.
status: draft
ticket: HYB-469
updated: 2026-12-03
tags: [HYB-469, console]
sources:
  - resource: plan.md
---

# HYB-469 verification

## Step 3a: signed-out state

Run in `/private/tmp/hyb469` on branch `feat/HYB-469-visual-tokens`, on the MacBook Pro (`machine:macbook_pro`), on 2026-12-03. `apps/console/node_modules` was linked entry by entry to the main checkout's installed packages for each run, then removed.

### Changes

- **Shared reader request.** `modules/sources/pages/live-imports/api.ts` maps a missing session to `ServiceError("unauthenticated")`.
  - It maps any HTTP 401, whether the body is JSON, empty, `null` or HTML.
  - It also maps a body whose `code` or `error` is `unauthenticated`.
  - The gated Go reader sends its refusal in `code` (`apps/api/server/errors.go:31-32`). The local Python readers send `error`, which is where codes such as `scope_denied` come from.
  - All other mappings are unchanged.
  - A successful `null` body no longer throws on `delete body.request_id`.
- **Own-transport readers.** These now refuse a 401 as `unauthenticated` **before** parsing or validating the body, so the code never becomes `invalid_response` or `response_invalid`:
  - claim history, credits and cases, and approval inbox (`api.ts`; their `safeFailure` also maps `code`/`error` `unauthenticated`);
  - retained connections (`api.ts`);
  - import review (`api.ts` and `status-api.ts`).
- **Two states, chosen by whether a service session exists.**
  - **No service session (preview mode):**
    - kind `signed-out`: "Signed out" / 로그인되지 않음 / لم يتم تسجيل الدخول, with the reason;
    - a `Sign in` link built as a relative reference `?…service=api&lang=…#route`. It never uses the pathname, so a protocol-relative path cannot redirect off-site.
  - **Inside a service session (session revoked or expired):**
    - kind `session-ended`: "Your session ended" / 세션이 종료됨 / انتهت جلستك, with the reason;
    - a `Sign in again` button. It calls the new `ServiceContext.endSession`, which runs the shell's existing `retireAuthentication(session)`, so the shell drops the session and shows its "ended" sign-in. If `endSession` is absent, it calls `signOut`.
  - In both states there is no retry, and `StateView` shows the reason alongside the action.
- **Screens.** These modules render the state instead of their generic alert when the code is `unauthenticated`:
  - overview;
  - infrastructure cost, allocation policies (B03), sales pricing, FX and rounding, commitment benefits, marketplace;
  - billing runs, claim history, approval inbox, credits and cases;
  - onboarding, connections, retained connections (S01 collected connections);
  - import review (receipts; a collection-summary 401 is passed to the screen), live imports, source data, collected source data, evidence, local reconciliation.
- **Requery controls.** While a screen is signed out, its toolbar requery button carries `aria-disabled="true"` and `aria-describedby="signed-out-title"`, uses the blocked style and does nothing when pressed. The button is "Refresh query" / 새로 조회 or "New query" / 새 조회 in overview, collected source data, claim history, billing runs, approval inbox, credits and cases, sales pricing, infrastructure cost, marketplace, FX and rounding, allocation policies and commitment benefits. Filters, Search and Reset scope are unchanged.
- **Action style.** The sign-in action in both states is the outlined default button: inline-flex, 44 px minimum height, 16 px inline padding, `--border-control` border on `--surface-page`, 16/24 weight 600, no underline, square, a standard focus-visible ring with a 2 px offset. It sits at inline-start, and at a container width of 600 px or less it keeps its own width. The bordered box itself is unchanged (step 3).
- **Header.** "Preview, not signed in" (미리보기 · 로그인하지 않음 / معاينة، لم يتم تسجيل الدخول) in `--text-muted` 14/20 when there is no service session.
- **Styles loading.** No explicit global import was added, and the first-pass `main.tsx` import was removed. `state-view.css` is in the bundle through the static import chain `App.tsx` → `planning/CandidateWorkbench.tsx`. The built CSS contains the new rules.
- **Records.** `docs/ui/acceptance/B03.md` and `docs/ui/acceptance/index.md` record the further change pending on B03.
- **Not changed.** Nothing in Go, permissions, tenant handling or the API contract.

### Results (after the correction pass)

| Check | Command (from `apps/console` unless noted) | Result |
| --- | --- | --- |
| Unit tests | `npm test` | PASS: 1,778 tests, 1,773 passed, 0 failed, 5 skipped |
| Typecheck | `npx tsc --noEmit` | PASS |
| Build | `npm run build` | PASS; the existing chunk-size warning only |
| Artifact hashes | `node tools/verify-build.mjs` | PASS: 440 hashes verified |
| Design foundations | `npm run check --prefix tools/design` (repository root) | PASS: 8 immutable foundations |

The new unit tests cover:
- the shared request: 401 with `code`, empty, `null` and HTML bodies; 403, 502 and 503 and a network failure unchanged;
- claim history, credits and cases, and approval inbox: 401 with and without a body, `code`/`error` `unauthenticated` at another status, 403 still `permission_denied`, 503 still `service_unavailable`;
- import review, retained connections and collection status: 401 before validation; 403 `scope_denied` and malformed 403 unchanged;
- the sign-in link, including a `//evil.example` pathname that stays same-origin;
- both states in EN/KO/AR: the preview link with no button and no retry, and the session button with no link;
- the requery-block attributes;
- the thirteen-kind vocabulary.

### Review findings and dispositions

| Finding | Disposition |
| --- | --- |
| Code B1: inside a session, the sign-in link reloaded the same URL | Fixed: the `session-ended` state hands the loss to `retireAuthentication` |
| Code B2: protocol-relative pathname could redirect off-site | Fixed: relative reference; tested |
| Code C1: claim history, credits and cases, and approval inbox never reached signed-out | Fixed in each `load` and `safeFailure`; tested |
| Code C1: the verification record claimed a global CSS import and misattributed the body field | Corrected above |
| Design B1: S01 showed `invalid_response` | Fixed: own-transport readers check 401 before validation (retained connections, import review, collection status) |
| Design B2: action style | Applied |
| Design B3: requery controls while signed out | `aria-disabled` with the reason |

### Not yet verified

| Item | Status |
| --- | --- |
| Rendered captures of the signed-out and session-ended states | Root captured signed-out on home EN/KO/AR 1440, KO 390 and 320, connections, imports, approvals and cost-pools; session-ended on home KO and AR 1440 (EN raced a real 403 for a member account); "Sign in again" reaches the sign-in page. Reviewed by the ui-designer. |
| A screen-level test of each screen switching from retry to sign-in | UNVERIFIED. The state is covered through the shared component and the readers; screen load effects do not run in static rendering. |
| A live session that is revoked mid-use against the gated API | UNVERIFIED |
| ui-designer and code re-review | Passed before merge in PR #718 |
| Owner screen verification | Pending |

## Step 1: tokens

Run in `/private/tmp/hyb4691` on branch `feat/HYB-469-step1-tokens` from `c274ee23`, on the MacBook Pro (`machine:macbook_pro`), on 2026-12-03. `apps/console/node_modules` was linked entry by entry to the main checkout's installed packages for the runs, then removed.

### Changes

- **Token layer** in `packages/design-system/styles/console.css`; `tokens.css` is unchanged.
  - `--space-4` … `--space-48` and `--space-section` (24 px, 32 px at 1024 px and wider).
  - `--surface-base`, `--surface-muted`, `--surface-active`; `--border-divider`, `--border-container`, `--border-input`. Each refers to the existing `tokens.css` colour of the same value, so the file holds no colour literal.
  - `--text-12` … `--text-32` with `--text-N-lh` line heights, written as unitless ratios (`calc(20 / 14)`) so that descendants with another size do not inherit a fixed pixel line height; `--text-mono-14`; `--weight-regular`, `--weight-strong`.
  - `--control-h` 44 px; `--control-h-compact` 44 px, and 36 px only under `(pointer: fine) and (not (any-pointer: coarse))`.
  - `--fill-primary`, `--fill-primary-hover` (brand 700 and 800).
  - Role aliases for the `tokens.css` names the console uses: `--surface-page`, `--surface-table-head`, `--surface-flow`, `--surface-disabled`, `--surface-hover`, `--surface-primary`, `--border-control`, `--border-row`, `--border-nav`, `--border-section`, `--border-header`. `--surface-nav` is unchanged until step 2. The design-module prototype uses none of these names except `--surface-page`, whose value is unchanged.
- **Console aliases** in `apps/console/src/shared/styles.css`: `--type-h1-size`, `--type-metric-size` (24), `--type-h2-size` (18), `--type-h3-size` (16), `--type-label-size` (14), `--type-small-size`, `--type-footer-size` (12); `--ui-size`, `--ui-small`, `--ui-caption`; `--ui-control-h`, `--ui-row-h`, `--ui-tabs-h` (`--control-h`); `--ui-gutter` (32/24/16 from the spacing tokens); `--navy`, `--line`, `--muted`, `--c-*` (`--c-page` unchanged until step 3).
- **Arabic.** The Arabic body is 16 px with line height 1.8; table cells, buttons, inputs, selects, summaries, labels and tabs are 24 px. The one page rule that gave Arabic table cells 1.8 (`import-review/screen.css`) now leaves them to the shared rule.
- **Codemod** over the 80 changed CSS files (the codemod script is local to the session):

  | Group | Declarations changed |
  | --- | ---: |
  | Spacing (padding, margin, gap) | 2,989 |
  | `font-size` | 911 |
  | `font-weight` | 524 |
  | `line-height` (paired with the rule's size token, or `--hb-lh-arabic` in Arabic rules) | 191 |
  | Colours, borders and other `var()` references | 632, including all 76 colour literals |
  | Control heights | 90 |
  | Focus outlines (`--hb-focus-w` with `--focus-ring`) | 30 |
  | Removed: page h1 size, weight and line height | 16 |
  | Removed: page control heights equal to the shared 44 px | 60 |
  | Removed: page blocked-state fills, borders, colours and opacity | 49 |
  | Removed: the overview's local `--ui-size` and `--ui-small` | 2 |

  Remaining literals that the guard allows: 7 one-pixel hairlines, 11 negative offsets, 6 relative or `calc()`/`clamp()` values, and the two whitelisted values (the unchanged 112 px close-button reservation and the 60 px declaration-row alignment). Eighteen line heights in rules without a font size keep their literal value.
- **One blocked style.** `:is(button, input, select, textarea, [role="button"]):is(:disabled, [aria-disabled="true"])` and the hover of an `aria-disabled` button use the base fill, `--border-input` and `--text-muted`, with opacity 1. The four declarations are `!important` so that page fills, including primary fills, cannot override a blocked state. The shared, overview, state-view and every page `:disabled` colour rule converge on it; the `.primary:disabled` rule is removed.
- **Primary.** The shared `.primary` and every page primary (`allocation-primary`, `infra-primary`, `pricing-primary`, `b05-primary`, `authority-primary`, `live-primary`, the security action) use `--fill-primary` with `--fill-primary-hover`.
- **Type roles.** Page h1 rules are removed, so the shared h1 is 24/32 600. Overview KPI labels are 14/20 600 and KPI values 24/32 600. `.ops-billing-summary` keeps 32/40. Amount values (`.amount-value`, the overview money `bdi`) do not wrap.
- **Guard.** `apps/console/src/shared/style-tokens.test.ts`, added to `npm test`, parses declaration values only and fails on colour literals, untokenized `font-size` or `font-weight`, spacing outside the tokens and allowed forms, and undefined custom properties (names set from TSX inline styles count as defined). Its last case checks that `label:has(#b06-search)` is read as a selector. Appending a rule with a hex colour, a 15 px size, 10 px padding and an undefined name to a screen file made four of its five cases fail; the file was restored.
- **Documents.** `docs/design-system.md` (the spacing scale, rhythm, type, control and guard rules replace "no automatic rounding" and the single 24 px gap), [step1-deltas.md](step1-deltas.md) regenerated from the final codemod with its deviations, and `docs/ui/acceptance/B03.md` and `index.md`.
- **Not changed.** `tokens.css`, the review-revision mechanics in `vite.config.ts`, the canvas (`--c-page`) and the utility bar, which move in step 3, and every TSX file.

### Deviations from the plan

- **Page overrides are reduced, not all deleted.** Page h1 type, page control heights, page blocked colours and the local `--ui-*` values are deleted. Page button and primary fills, borders and colours are kept but now resolve to the same tokens as the shared rules. Deleting them would let generic rules such as `.planning-app button` (14 px) and `.planning-tabs button` (no border) win where the page rules override them today.
- **Line-height tokens are ratios.** `--text-N-lh` gives the paired pixel height for its size without fixing that height for descendants.
- **Selected rows with `#f0f1f2`** map to `--surface-active` (selected), not `--surface-muted`; control borders with `#b9bec3` or `#b8bdc2` map to `--border-input`, not `--border-container`, so that field outlines keep their contrast.
- **Fixed rhythm by selector.** The shared label (4 px to its field) and h2 (12 px to its content) rules already match; no page selector was changed for those roles beyond the scale mapping.
- **The control-height and close-button deviations** are listed in [step1-deltas.md](step1-deltas.md).

### Results

| Check | Command (from `apps/console` unless noted) | Result |
| --- | --- | --- |
| Unit tests | `npm test` | PASS: 1,783 tests, 1,778 passed, 0 failed, 5 skipped |
| Style guard alone | `npx tsx --test src/shared/style-tokens.test.ts` | PASS: 5 tests |
| Typecheck | `npx tsc --noEmit` | PASS |
| Build | `npm run build` | PASS; the existing chunk-size warning only. The built CSS keeps the fine-pointer query and the blocked rule. |
| Artifact hashes | `node tools/verify-build.mjs` | PASS: 440 hashes verified |
| Design foundations | `npm run check --prefix tools/design` (repository root) | PASS: 8 immutable foundations |
| Docs format | `python3 -m unittest discover -s tests/docs_format -v` (repository root) | FAIL, not from this change: the OKF status test flags seven `docs/features/HYB-341/` files that this change does not touch |
| Whitespace | `git diff --check` | PASS |
| Comments | added lines scanned for `/*` and `//` | none |

### Not yet verified

| Item | Status |
| --- | --- |
| Page and state captures (plan section 8, items 5 and 6) | Root captured 22 routes × EN/KO/AR at 1440 px and KO at 390 px before (main f540dced) and after, signed in with sample data and readers; row hover and input focus on home EN/KO/AR; primary-button focus reached by keyboard on users EN/KO/AR (3 px solid ring); home, closing and reconciliation at 320 px. The ui-designer reviewed a subset (see the step 1 review notes in the plan); the remaining routes were captured but not individually reviewed. Selected tab, notices, skeleton and empty states and the open review cluster were not captured separately. |
| Computed checks | Select border rgb(141, 148, 156) on white 3.07:1; select height 44 px on a desktop pointer; `document.fonts` shows IBM Plex Sans, Sans KR and Sans Arabic 400/600 and Plex Mono loaded on EN, KO and AR; document scroll width 320 at 320 px on home, closing and reconciliation; no dt/dd overlap in the B03 totals on EN, KO and AR. `colour-qa`, `accessibility-qa`, `review-flow-qa`, `shell-qa` and `reflow-qa` were not run. |
| The close-button reservation | Kept at the existing 112 px; not changed by step 1 |
| ui-designer and code review | Pending |
| Owner screen verification | Pending, after step 4 |

## Step 2: page header, tabs and chrome

Run in `/private/tmp/hyb4692` on branch `feat/HYB-469-step2-header` from `6e07806d`, on the MacBook Pro (`machine:macbook_pro`), on 2026-12-03. `apps/console/node_modules` was linked entry by entry to the main checkout's installed packages for the runs, then removed.

### Changes

- **One page header** (`shared/page-header/PageHeader.tsx`, `page-header.css`). Rows: breadcrumbs (14/20), then the title row with the title and tags at inline-start and a new `review` slot at inline-end, then an optional description and the `actions` row. The title row is a two-column grid, so the review cluster follows the title in source order and can never wrap before it; below 1024 px it is one column and the cluster takes its own row. A header with no crumbs renders no breadcrumb. The class is `page-header` only; the `planning-page-header` hook is retired.
  - Consumers: the service shell (every business screen), the screen directory tool page (its hand-made header is replaced) and the remaining entry shell (`RemainingEntryShell.tsx`), which gains a page title and the review cluster in the header; its footer no longer renders the review.
- **Review cluster** (`shared/ReviewPanel.tsx`, new `shared/review-panel.css`). The visible "Screen design review" label is removed; the region keeps it as `aria-label`. The cluster shows the screen ID and revision in a `bdi dir="ltr"` mono 14/20, `#review-status` at 14/20 and `#confirm-review` as the outlined default button: 44 px, 16/24, 16 px inline padding, base fill with the input border, never filled or compact. Items are 8 px apart and do not wrap at 1024 px and wider. Storage, revision hashing, the dialog and its item list, the IDs `#confirm-review`, `#review-status`, `#save-review`, `#owner-ack` and the classes `.review-heading`, `.review-screen-id`, `.review-source-revision` are unchanged. The trigger gains `type="button"`.
- **One tab style** (new `shared/tabs/tabs.css`, `.tab-list`). 44 px, 16/24, 16 px inline padding; unselected `--text-muted` with a 1 px `--border-divider` bottom edge; the selected tab (`aria-current` or `aria-selected`) in `--text-body` and 600 with a 2 px `--text-body` bottom edge in place of the divider, so the underline sits over the divider line and the tab height stays 44; a flex filler continues the divider to the end of the row. The bold width is reserved by a hidden `::after` with `content: attr(data-label)`, so selection does not shift the row. Tabs never wrap; the row scrolls horizontally with a thin visible scrollbar, and a cut-off tab at the edge shows that more exist. The focus ring is drawn inside the tab (offset -3 px) because the scrolling row clips outside outlines. `ScreenTabLabel.tsx` now exports `screenTabText()` so the label string feeds both the text and `data-label`. The App tab buttons gain `type="button"`.
  - The App nav and the entry-shell nav use `class="tab-list planning-tabs"`; `.planning-tabs` remains only as a hook for QA scripts and has no styles.
  - The wizard step column (`.planning-wizard-layout`) is removed; wizard steps render as the same horizontal tabs, still prefixed `1.`, `2.` ….
- **Header session cluster** (new `app/SessionCluster.tsx`, `app/session-cluster.css`). In service mode the header's inline-end shows the workspace (label and value), the user and Sign out after language, account and jobs. The `service-session` strip in `Service.tsx` is removed (`SessionStrip` deleted); the pre-launch notice that shared it still renders above the app. The service header may wrap, and a wrapped cluster aligns to inline-end. Below 768 px the cluster is a full-width row with the workspace label visually hidden, as the strip was. The class names `service-session`, `service-session-item`, `service-session-user` and `service-signout` are kept on the new elements.
- **Rail.** The rail keeps `--surface-base` with its inline-end `--border-divider`; the selected service navigation item changes from `--surface-muted` to `--surface-active`, with 600 and `aria-current="page"` as before.
- **Type and focus.** The shared h1 below 768 px is 20/28 (it was 20 px with the 24 px line-height ratio). Every console `outline-offset` of 3 px and the one `var(--hb-focus-offset)` are 2 px.
- **Overrides removed.** A script removed every rule or selector naming `.planning-tabs`, `.planning-wizard-layout`, `#confirm-review`, `#review-status`, `.review-heading`, `.design-review`, `.review-source-revision`, `.review-screen-id`, `.planning-page-header`, `.entry-tabs` or `.sd-tabs` outside the new files:
  - `app/service-shell.css` (page-header crumb, link-style review control, 12 px status and label, narrow review rules, page h1 margin);
  - `app/remaining-shell.css` (entry tab variant, footer review, 14/16 px review rules and the minified review rule);
  - `planning/planning.css` (header, tab, wizard and the narrow-breakpoint 12 px review control);
  - `modules/operations/pages/overview/commercial.css` (the header/review grid on `.planning-main`, review, crumb-hiding and tab rules);
  - `modules/sources/pages/source-data/style.css` (including the minified rules), `evidence/style.css`, `onboarding/pages/connections/style.css`, `onboarding/pages/onboarding/style.css`, `retained-connections/screen.css` (review font rules);
  - the narrow two-column tab grids in contracts, service accounts, authentication trust, claim history, approval inbox and its drafts, credits and cases, retention, integrations, recovery, installation, release evidence, FX and rounding, and commitment benefits;
  - the unused `.entry-tabs` (`app/entry.css`) and `.sd-tabs` (`shared/screen-layout.css`; the design-module prototype keeps its own copy);
  - the shared `.design-review` and `.review-heading` rules in `shared/styles.css`, and `service/service.css`'s session-strip rules.
- **Tests.** `page-header.test.tsx` adds row order (crumbs, title row, heading, review, actions) and the exact title-row markup, and a header without crumbs or review with a description.
- **QA scripts.** No selector change was needed: `.service-session`, `.service-session-item bdi`, `.service-session-user`, `.service-signout`, `.service-session button`, `#confirm-review`, `.review-source-revision`, `.review-heading`, `.planning-tabs button` and `.planning-tabs [aria-current="page"]` all still match. The review control keeps the 16 px and 44 px that `remaining-qa`, `retained-connections-qa`, `collection-status-qa`, `receipt-reader-qa`, `evidence-qa` and `connections-qa` assert.
- **Not changed.** Go, permissions, tenant handling, API contracts, `tokens.css`, the review-revision mechanics in `vite.config.ts`.

### Deviations from the plan

- **Page button and primary fills are kept.** The step 1 carry-forward asked to delete them when the generic planning rules are replaced. The generic `.planning-tabs button` rule is replaced, but `.planning-app button { font-size: 14 }` and the per-page base button rules remain. Most page primary classes (`allocation-primary`, `infra-primary`, `pricing-primary`, `b05-primary`, `authority-primary`, `live-primary`, the first security action) are not combined with `.primary`, and page base rules such as `.allocation-screen button` (base fill) outrank `.primary` where they are. Deleting the page fills now would leave those actions unfilled. Carried to step 3, where the page box and control rules are replaced.
- **The review item list stays in the confirmation dialog.** It already lists the item IDs and has an "Implementation item IDs" disclosure; no second list was added under the header, to keep the review mechanics unchanged.
- **Tab focus ring offset is -3 px,** not 2 px, because the scrolling tab row clips outlines drawn outside the tab.
- **The selected tab is not scrolled into view automatically** on narrow screens.
- **`--surface-nav`** is still used by three page rules (commitment benefits, live imports) for pressed or selected fills that are not the rail; left for step 3.

### Results

| Check | Command (from `apps/console` unless noted) | Result |
| --- | --- | --- |
| Unit tests | `npm test` | PASS: 1,785 tests, 1,780 passed, 0 failed, 5 skipped |
| Typecheck | `npx tsc --noEmit` | PASS |
| Build | `npm run build` | PASS; the existing chunk-size warning only |
| Artifact hashes | `node tools/verify-build.mjs` | PASS: 440 hashes verified |
| Design foundations | `npm run check --prefix tools/design` (repository root) | PASS: 8 immutable foundations |
| Docs format | `python3 -m unittest discover -s tests/docs_format` (repository root) | FAIL, not from this change: the same seven `docs/features/HYB-341/` status findings as step 1 |
| Whitespace | `git diff --check` | PASS |
| Comments | added lines scanned for `/*` and `//` | none |

**Spot render (not the capture set).** The production build served by `vite preview`, without a service session, was opened with Playwright 1.65.1 headless Chromium on `/home`, `/invoices`, `/cost-pools`, `/login` and `/users` in EN, KO and AR at 1440 px, KO at 900 and 390 px and EN at 320 px. Every page had one h1, 24/32 at 900 px and wider and 20/28 below 768 px; `#confirm-review` was 44 px high with 16 px text on a white fill, at inline-end of the title row at 1440 px (left in Arabic) and on its own row at 900 px and below; the selected tab was 44 px, 16 px 600 with a 2 px body-colour bottom edge; no page errors. Document width matched the viewport everywhere except `/login` at 320 px, 10 px wider, where the entry header's language select is clipped. The entry header is not changed in this step; this was not compared against main. The header session cluster was not rendered, because it needs a service session.

### Not yet verified

| Item | Status |
| --- | --- |
| Page and state captures (plan section 8, items 5 and 6) | Pending root capture: 22 routes × EN/KO/AR at 1440 px and KO at 390 px, 320 px reflow; signed-in header with the session cluster at 1440, 1280, 1024, 900, 768, 390 and 320 px; the review cluster at 1024 and 1023 px; selected tab, tab overflow scrolling at 390 and 320 px, selected rail item; primary-button and tab focus rings; the sign-in (`?service=api`) and entry (`#/login`, `#/activate`, `#/recover`) layouts in EN/KO/AR |
| `review-flow-qa`, `shell-qa`, `accessibility-qa`, `colour-qa`, `reflow-qa`, `entry-qa` and the scripts that assert the review control size | Not run |
| ui-designer and code review | First pass CHANGES REQUIRED from both; after the correction pass the design re-review is PASS WITH NOTES and the code re-review PASS |
| Owner screen verification | Pending, after step 4 |

### Correction pass after the first reviews

The ui-designer and code reviews both returned CHANGES REQUIRED. One correction pass, same branch and machine, 2026-12-03:

- **Design B1, header wrap.** `justify-content: flex-end` is removed from the service header, so the brand stays at inline-start when the header wraps. Header actions and the session cluster now share one `.planning-header-end` group (`flex: 1 1 0`, `min-inline-size: min(100%, 36rem)`, `margin-inline-start: auto`, inner `justify-content: flex-end`). The brand row keeps the actions when they fit, and the session cluster wraps to inline-end inside the group. `.header-session` has `margin-inline-start: auto`. The environment label (`.planning-installation`) may shrink and wrap.
- **Design B2, entry header at 320 px.** The entry header wraps (row gap 8, block padding 8). At 400 px and narrower, the language control hides its code chip, drops its 150 px minimum and ellipsizes the label. The language control sits at inline-end and, when signed in, the session cluster follows it.
- **Design B3, tab overflow.** New `shared/tabs/selected-tab.ts` (`useSelectedTabInView`) scrolls the tab row so that the selected tab is fully visible, on mount, on tab, screen or language change, and again after fonts load. It adjusts only the row's `scrollLeft`, never the page scroll, and works in RTL. The row shows an always-visible 4 px scrollbar (`::-webkit-scrollbar` with an `--border-input` thumb), or `scrollbar-width: thin` where WebKit scrollbar styling is unsupported.
- **Design notes.** The truncated workspace and user carry a `title` with the full value.
- **Code 1.** `RemainingEntryShell` renders `SessionCluster` in its header when `useService()` has a session (`#/login`, `#/activate`, `#/recover`, the `entry-*` hashes, the sign-in preview). The shell is not statically renderable (`ReviewPanel` reads `innerWidth`), so the new `app/session-cluster.test.tsx` (added to `npm test`) covers the cluster's markup, the full-value titles and the class hooks in EN, KO and AR.
- **Code 2.** Below 768 px the session cluster comes after the My account button in the DOM; `order` is removed, so visual and keyboard order match.
- **Code 3.** `tokens.css` is untouched; `--hb-focus-offset` stays 3 px and no console rule uses it now. New role token `--focus-offset: 2px` in `packages/design-system/styles/console.css`. All 37 console `outline-offset` declarations that were 2 px use it, including the shared focus rule. The tab ring (-3 px) and the existing negative and zero offsets are unchanged.
- **Code 4.** The "No screen available" h1 gets `margin-block: 8px 16px` again through `.planning-unavailable`.
- **Code 5.** The review dialog's buttons and owner-acknowledgement label are 16/24. The "Implementation item IDs" disclosure has 12 px below it, before "Export review evidence".
- **Code 6.** The empty wrapper `div` around the tabs and content is removed. `.service-signout` sets `cursor: pointer` explicitly; the shared `button` rule already does.
- **Plan.** `plan.md` gains "Step 2 review carry-forwards" for step 3 and the accepted deviations.

| Check | Command (from `apps/console` unless noted) | Result |
| --- | --- | --- |
| Unit tests | `npm test` | PASS: 1,786 tests, 1,781 passed, 0 failed, 5 skipped |
| Typecheck | `npx tsc --noEmit` | PASS |
| Build | `npm run build` | PASS; the existing chunk-size warning only |
| Artifact hashes | `node tools/verify-build.mjs` | PASS: 440 hashes verified |
| Design foundations | `npm run check --prefix tools/design` (repository root) | PASS: 8 immutable foundations |
| Whitespace and comments | `git diff --check`; added lines scanned | PASS; none |

**Spot render (not the capture set).** The production build was served by `vite preview` and opened in Playwright headless Chromium. The service-session read (`/api/v1/session`) was answered by a stub, and every other API call returned 503.
- **Service header.** `/allocations` and `/users` at EN 1440, 1023 and 900, AR 900, KO 390, and EN and AR 320. No document overflow anywhere. The brand stays at inline-start (right in Arabic) on the first row, and the header actions share that row at 1440 px. The session cluster is at inline-end below 1440 px with a long user name, and is a full row below 768 px.
- **Entry pages.** `/login`, `/activate` and `/recover` at 320 px in EN, KO and AR, signed out, had a document width equal to the viewport.
- **Entry header, signed in.** `/login` at EN and AR 1440, KO 390, and EN and AR 320 shows the session cluster after the language control, with no overflow.
- **Tabs.** On `/allocations?view=comparison` at KO 390 and AR and EN 320, the last, selected tab is scrolled fully into view. With the default `--hide-scrollbars` launch flag removed, the tab row has a 4 px scrollbar.

### Step 2 rendered checks by root

Captured with the step 2 bundle against the sample workspace and readers (signed in), headless Chromium with visible scrollbars:

- Allocations header at EN, KO and AR 1440, 1023, 900, 390 and 320 px: brand at inline-start (mirrored in AR), the review cluster at inline-end from 1024 px and on its own row below, review control 44 px with 16 px text, document width equal to the viewport, session items never off-screen.
- Entry pages L01–L03 in preview mode at EN, KO and AR 1440, 1024, 390 and 320 px: one h1, the review cluster in the header, no horizontal overflow (main overflowed by 10 px in EN and 21 px in AR at 320 px).
- Signed-in entry route at EN, KO and AR 1440, 390 and 320 px: session cluster and Sign out shown, no overflow.
- Users tabs at 320 px: the row scrolls with a visible thumb; with the last tab selected and the page reloaded, the selected tab is inside the row in EN and AR without page scroll.
- Keyboard focus on a tab: 3 px solid ring at -3 px. Review dialog: 16/24 controls and the 12 px gap.

Not run: `review-flow-qa`, `shell-qa`, `accessibility-qa`, `colour-qa`, `reflow-qa`, `entry-qa`.
