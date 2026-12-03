---
type: VerificationRecord
title: HYB-469 verification
description: Records the checks actually run for each HYB-469 step. Step 3a (signed-out and session-ended states) passed unit tests, typecheck, build, artifact verification and the design check after one correction pass on the design and code review findings. Rendered captures, re-review and owner screen verification are pending.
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
| Rendered captures of the signed-out and session-ended states (EN, KO, AR at 1440 px; KO at 390 px) | UNVERIFIED; root recaptures |
| A screen-level test of each screen switching from retry to sign-in | UNVERIFIED. The state is covered through the shared component and the readers; screen load effects do not run in static rendering. |
| A live session that is revoked mid-use against the gated API | UNVERIFIED |
| ui-designer and code re-review | Pending |
| Owner screen verification | Pending |
