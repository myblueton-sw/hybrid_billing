---
type: VerificationRecord
title: HYB-469 verification
description: Records the checks actually run for each HYB-469 step. Step 3a (signed-out and session-ended states) passed unit tests, typecheck, build, artifact verification and the design check after one correction pass on the design and code review findings. Step 1 (shared tokens) passed unit tests with the new style guard, typecheck, build, artifact verification and the design check. Rendered captures, reviews and owner screen verification are pending.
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
| ui-designer and code re-review | Pending |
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
